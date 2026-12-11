package handler

import (
	"context"
	"dropzone/internal/model"
	"dropzone/internal/service"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// stubOrderRepo implémente repository.OrderRepository en mémoire pour tester les handlers HTTP.
type stubOrderRepo struct {
	stock  int
	nextID int64
	orders map[int64]*model.Order
	bought map[int64]bool
}

func newStubOrderRepo(stock int) *stubOrderRepo {
	return &stubOrderRepo{
		stock:  stock,
		orders: make(map[int64]*model.Order),
		bought: make(map[int64]bool),
	}
}

func (s *stubOrderRepo) Reserve(_ context.Context, dropID, buyerID int64) (*model.Order, error) {
	if s.bought[buyerID] {
		return nil, model.ErrAlreadyOrdered
	}
	if s.stock <= 0 {
		return nil, model.ErrOutOfStock
	}
	s.stock--
	s.nextID++
	s.bought[buyerID] = true
	o := &model.Order{
		ID:         s.nextID,
		DropID:     dropID,
		BuyerID:    buyerID,
		Status:     model.OrderStatusReserved,
		ReservedAt: time.Now(),
	}
	s.orders[o.ID] = o
	return o, nil
}

func (s *stubOrderRepo) GetByID(_ context.Context, id int64) (*model.Order, error) {
	o, ok := s.orders[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	cp := *o
	return &cp, nil
}

func (s *stubOrderRepo) ListByBuyer(_ context.Context, buyerID int64, offset, limit int) ([]model.Order, error) {
	res := make([]model.Order, 0)
	for _, o := range s.orders {
		if o.BuyerID == buyerID {
			res = append(res, *o)
		}
	}
	return res, nil
}

func (s *stubOrderRepo) StartPayment(_ context.Context, orderID int64) (*model.Order, error) {
	o, ok := s.orders[orderID]
	if !ok || o.Status != model.OrderStatusReserved {
		return nil, model.ErrInvalidStatus
	}
	o.Status = model.OrderStatusPaymentPending
	cp := *o
	return &cp, nil
}

func (s *stubOrderRepo) CompletePayment(_ context.Context, _ int64, _ bool) error { return nil }

func (s *stubOrderRepo) Cancel(_ context.Context, orderID int64) (*model.Order, error) {
	o, ok := s.orders[orderID]
	if !ok || o.Status != model.OrderStatusReserved {
		return nil, model.ErrInvalidStatus
	}
	o.Status = model.OrderStatusCancelled
	s.stock++
	delete(s.bought, o.BuyerID)
	cp := *o
	return &cp, nil
}

func (s *stubOrderRepo) ExpireOldReservations(_ context.Context, _ time.Time) (int, error) {
	return 0, nil
}

func TestOrderHandlers_HTTP(t *testing.T) {
	repo := newStubOrderRepo(2)
	paymentCh := make(chan int64, 10)
	svc := service.NewOrderService(repo, paymentCh)
	mux := NewRouter(NewOrderHandler(svc))

	// 1. GET /health -> 200
	t.Run("GET /health", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("attendu 200, obtenu %d", rec.Code)
		}
	})

	// 2. POST /drops/abc/orders -> 400 (ID invalide)
	t.Run("POST /drops/abc/orders -> 400", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/drops/abc/orders", nil)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("attendu 400, obtenu %d", rec.Code)
		}
	})

	// 3. POST /drops/1/orders -> 201 Created
	t.Run("POST /drops/1/orders -> 201", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/drops/1/orders", nil)
		req.Header.Set("X-Buyer-ID", "1")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("attendu 201, obtenu %d (%s)", rec.Code, rec.Body.String())
		}
		var o model.Order
		if err := json.NewDecoder(rec.Body).Decode(&o); err != nil {
			t.Fatalf("JSON invalide : %v", err)
		}
		if o.Status != model.OrderStatusReserved {
			t.Fatalf("statut attendu reserved, obtenu %s", o.Status)
		}
	})

	// 4. Même acheteur recommande -> 409 Conflict
	t.Run("POST /drops/1/orders doublon -> 409", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/drops/1/orders", nil)
		req.Header.Set("X-Buyer-ID", "1")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("attendu 409, obtenu %d", rec.Code)
		}
	})

	// 5. GET /orders/1 par un autre acheteur -> 403 Forbidden
	t.Run("GET /orders/1 mauvais acheteur -> 403", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/orders/1", nil)
		req.Header.Set("X-Buyer-ID", "2")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("attendu 403, obtenu %d", rec.Code)
		}
	})

	// 6. GET /orders/999 -> 404 Not Found
	t.Run("GET /orders/999 -> 404", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/orders/999", nil)
		req.Header.Set("X-Buyer-ID", "1")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("attendu 404, obtenu %d", rec.Code)
		}
	})

	// 7. GET /me/orders -> 200 OK
	t.Run("GET /me/orders -> 200", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/me/orders?page=1&limit=10", nil)
		req.Header.Set("X-Buyer-ID", "1")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("attendu 200, obtenu %d", rec.Code)
		}
	})

	// 8. POST /orders/1/pay -> 202 Accepted
	t.Run("POST /orders/1/pay -> 202", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/orders/1/pay", nil)
		req.Header.Set("X-Buyer-ID", "1")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusAccepted {
			t.Fatalf("attendu 202, obtenu %d", rec.Code)
		}
	})

	// 9. POST /orders/1/cancel après /pay -> 409 Conflict
	t.Run("POST /orders/1/cancel après pay -> 409", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/orders/1/cancel", nil)
		req.Header.Set("X-Buyer-ID", "1")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict {
			t.Fatalf("attendu 409, obtenu %d", rec.Code)
		}
	})
}
