package service

import (
	"context"
	"dropzone/internal/model"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// mockOrderRepo est un faux repository en mémoire (sans PostgreSQL).
// Il n'a volontairement PAS de sync.Mutex interne : si OrderService.mu ne protégeait
// pas correctement les appels concurrents, "go test -race" détecterait une data race.
type mockOrderRepo struct {
	stock  int
	nextID int64
	orders map[int64]*model.Order
	bought map[int64]map[int64]bool // dropID -> buyerID -> déjà commandé
}

func newMockOrderRepo(stock int) *mockOrderRepo {
	return &mockOrderRepo{
		stock:  stock,
		orders: make(map[int64]*model.Order),
		bought: make(map[int64]map[int64]bool),
	}
}

func (m *mockOrderRepo) Reserve(_ context.Context, dropID, buyerID int64) (*model.Order, error) {
	if m.bought[dropID] != nil && m.bought[dropID][buyerID] {
		return nil, model.ErrAlreadyOrdered
	}
	if m.stock <= 0 {
		return nil, model.ErrOutOfStock
	}

	m.stock--
	m.nextID++
	if m.bought[dropID] == nil {
		m.bought[dropID] = make(map[int64]bool)
	}
	m.bought[dropID][buyerID] = true

	order := &model.Order{
		ID:         m.nextID,
		DropID:     dropID,
		BuyerID:    buyerID,
		Status:     model.OrderStatusReserved,
		ReservedAt: time.Now(),
	}
	m.orders[order.ID] = order
	return order, nil
}

func (m *mockOrderRepo) GetByID(_ context.Context, id int64) (*model.Order, error) {
	o, ok := m.orders[id]
	if !ok {
		return nil, model.ErrNotFound
	}
	cp := *o
	return &cp, nil
}

func (m *mockOrderRepo) ListByBuyer(_ context.Context, buyerID int64, offset, limit int) ([]model.Order, error) {
	res := make([]model.Order, 0)
	for _, o := range m.orders {
		if o.BuyerID == buyerID {
			res = append(res, *o)
		}
	}
	if offset >= len(res) {
		return []model.Order{}, nil
	}
	end := offset + limit
	if end > len(res) {
		end = len(res)
	}
	return res[offset:end], nil
}

func (m *mockOrderRepo) StartPayment(_ context.Context, orderID int64) (*model.Order, error) {
	o, ok := m.orders[orderID]
	if !ok || o.Status != model.OrderStatusReserved {
		return nil, model.ErrInvalidStatus
	}
	o.Status = model.OrderStatusPaymentPending
	cp := *o
	return &cp, nil
}

func (m *mockOrderRepo) CompletePayment(_ context.Context, orderID int64, succeeded bool) error {
	o, ok := m.orders[orderID]
	if !ok || o.Status != model.OrderStatusPaymentPending {
		return model.ErrInvalidStatus
	}
	if succeeded {
		now := time.Now()
		o.Status = model.OrderStatusPaid
		o.PaidAt = &now
	} else {
		o.Status = model.OrderStatusPaymentFailed
		m.stock++
		delete(m.bought[o.DropID], o.BuyerID)
	}
	return nil
}

func (m *mockOrderRepo) Cancel(_ context.Context, orderID int64) (*model.Order, error) {
	o, ok := m.orders[orderID]
	if !ok || o.Status != model.OrderStatusReserved {
		return nil, model.ErrInvalidStatus
	}
	o.Status = model.OrderStatusCancelled
	m.stock++
	delete(m.bought[o.DropID], o.BuyerID)
	cp := *o
	return &cp, nil
}

func (m *mockOrderRepo) ExpireOldReservations(_ context.Context, olderThan time.Time) (int, error) {
	count := 0
	for _, o := range m.orders {
		if o.Status == model.OrderStatusReserved && o.ReservedAt.Before(olderThan) {
			o.Status = model.OrderStatusExpired
			m.stock++
			delete(m.bought[o.DropID], o.BuyerID)
			count++
		}
	}
	return count, nil
}

// Test unitaire en table : vérification de propriété et d'existence dans GetByID.
func TestOrderService_GetByID(t *testing.T) {
	repo := newMockOrderRepo(10)
	svc := NewOrderService(repo, make(chan int64, 10))

	created, err := svc.Reserve(context.Background(), 1, 10)
	if err != nil {
		t.Fatalf("Reserve inattendu : %v", err)
	}

	tests := []struct {
		name    string
		orderID int64
		buyerID int64
		wantErr error
	}{
		{"propriétaire autorisé", created.ID, 10, nil},
		{"autre acheteur interdit", created.ID, 99, model.ErrForbidden},
		{"commande introuvable", 999, 10, model.ErrNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.GetByID(context.Background(), tc.orderID, tc.buyerID)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("attendu %v, obtenu %v", tc.wantErr, err)
			}
		})
	}
}

// Test unitaire en table : Pay (envoi dans paymentCh + contrôle propriété/statut).
func TestOrderService_Pay(t *testing.T) {
	repo := newMockOrderRepo(10)
	paymentCh := make(chan int64, 10)
	svc := NewOrderService(repo, paymentCh)

	o1, _ := svc.Reserve(context.Background(), 1, 10)
	o2, _ := svc.Reserve(context.Background(), 1, 20)
	_, _ = svc.Cancel(context.Background(), o2.ID, 20)

	tests := []struct {
		name    string
		orderID int64
		buyerID int64
		wantErr error
	}{
		{"paiement accepté", o1.ID, 10, nil},
		{"déjà en paiement", o1.ID, 10, model.ErrInvalidStatus},
		{"autre acheteur interdit", o1.ID, 99, model.ErrForbidden},
		{"commande annulée", o2.ID, 20, model.ErrInvalidStatus},
		{"commande introuvable", 999, 10, model.ErrNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Pay(context.Background(), tc.orderID, tc.buyerID)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("attendu %v, obtenu %v", tc.wantErr, err)
			}
		})
	}

	// Vérifie que l'orderID de o1 a bien été poussé une seule fois dans le channel.
	select {
	case gotID := <-paymentCh:
		if gotID != o1.ID {
			t.Fatalf("orderID dans paymentCh = %d, attendu %d", gotID, o1.ID)
		}
	default:
		t.Fatal("aucun orderID reçu dans paymentCh")
	}
}

// Test unitaire en table : Cancel (annulation + restitution au stock).
func TestOrderService_Cancel(t *testing.T) {
	repo := newMockOrderRepo(1)
	svc := NewOrderService(repo, make(chan int64, 10))

	o1, _ := svc.Reserve(context.Background(), 1, 10)

	tests := []struct {
		name    string
		orderID int64
		buyerID int64
		wantErr error
	}{
		{"autre acheteur interdit", o1.ID, 99, model.ErrForbidden},
		{"annulation OK", o1.ID, 10, nil},
		{"déjà annulée", o1.ID, 10, model.ErrInvalidStatus},
		{"commande introuvable", 999, 10, model.ErrNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := svc.Cancel(context.Background(), tc.orderID, tc.buyerID)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("attendu %v, obtenu %v", tc.wantErr, err)
			}
		})
	}

	if repo.stock != 1 {
		t.Fatalf("le stock aurait dû remonter à 1 après annulation, obtenu %d", repo.stock)
	}
}

// Test de concurrence obligatoire (sujet) :
// 500 goroutines commandent en même temps sur un drop de 50 paires.
// Doit accepter exactement 50 commandes et refuser les 450 autres, sans data race (-race).
func TestOrderService_ReserveConcurrency(t *testing.T) {
	const (
		totalBuyers = 500
		initialStock = 50
	)

	repo := newMockOrderRepo(initialStock)
	svc := NewOrderService(repo, make(chan int64, 100))

	var (
		wg         sync.WaitGroup
		accepted   atomic.Int64
		outOfStock atomic.Int64
		unexpected atomic.Int64
	)

	start := make(chan struct{})
	for i := int64(1); i <= totalBuyers; i++ {
		wg.Add(1)
		go func(buyerID int64) {
			defer wg.Done()
			<-start // synchronise toutes les goroutines pour qu'elles partent en même temps
			_, err := svc.Reserve(context.Background(), 1, buyerID)
			switch {
			case err == nil:
				accepted.Add(1)
			case errors.Is(err, model.ErrOutOfStock):
				outOfStock.Add(1)
			default:
				unexpected.Add(1)
			}
		}(i)
	}

	close(start) // libère les 500 goroutines d'un coup
	wg.Wait()

	if accepted.Load() != initialStock {
		t.Fatalf("attendu exactement %d commandes acceptées, obtenu %d", initialStock, accepted.Load())
	}
	if outOfStock.Load() != totalBuyers-initialStock {
		t.Fatalf("attendu %d refus stock épuisé, obtenu %d", totalBuyers-initialStock, outOfStock.Load())
	}
	if unexpected.Load() != 0 {
		t.Fatalf("erreurs inattendues : %d", unexpected.Load())
	}
	if repo.stock != 0 {
		t.Fatalf("stock final attendu 0, obtenu %d", repo.stock)
	}
}

// Test de concurrence règle 2 : un même acheteur envoie 50 commandes simultanées → 1 seule acceptée.
func TestOrderService_SingleBuyerConcurrency(t *testing.T) {
	repo := newMockOrderRepo(100)
	svc := NewOrderService(repo, make(chan int64, 10))

	var (
		wg             sync.WaitGroup
		accepted       atomic.Int64
		alreadyOrdered atomic.Int64
	)

	start := make(chan struct{})
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := svc.Reserve(context.Background(), 1, 42)
			switch {
			case err == nil:
				accepted.Add(1)
			case errors.Is(err, model.ErrAlreadyOrdered):
				alreadyOrdered.Add(1)
			}
		}()
	}

	close(start)
	wg.Wait()

	if accepted.Load() != 1 {
		t.Fatalf("un même acheteur ne doit obtenir qu'1 commande, obtenu %d", accepted.Load())
	}
	if alreadyOrdered.Load() != 49 {
		t.Fatalf("attendu 49 ErrAlreadyOrdered, obtenu %d", alreadyOrdered.Load())
	}
}
