package service

import (
	"context"
	"dropzone/internal/model"
	"dropzone/internal/repository"
	"sync"
)

type OrderService struct {
	repo      repository.OrderRepository
	mu        sync.Mutex
	paymentCh chan int64
}

func NewOrderService(repo repository.OrderRepository, paymentCh chan int64) *OrderService {
	return &OrderService{
		repo:      repo,
		paymentCh: paymentCh,
	}
}

func (s *OrderService) Reserve(ctx context.Context, dropID, buyerID int64) (*model.Order, error){
	s.mu.Lock()
    defer s.mu.Unlock()

    return s.repo.Reserve(ctx, dropID, buyerID)
}

func (s *OrderService) GetByID(ctx context.Context, orderID, buyerID int64) (*model.Order, error){
	order, err := s.repo.GetByID(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if order.BuyerID != buyerID {
		return nil, model.ErrForbidden
	}
	return order, nil
}

func (s *OrderService) ListByBuyer(ctx context.Context, buyerID int64, page, limit int) ([]model.Order, error){
	if page <1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	offset := (page - 1) * limit
	return s.repo.ListByBuyer(ctx, buyerID, offset, limit)
}
func (s *OrderService) Pay(ctx context.Context, orderID, buyerID int64) (*model.Order, error){
	if _, err := s.GetByID(ctx ,orderID,buyerID ); err != nil{ return nil, err	}
	order, err := s.repo.StartPayment(ctx, orderID)
	if err != nil { return nil, err }
	s.paymentCh <- orderID
	return order, nil
	
}	


func (s *OrderService) Cancel(ctx context.Context, orderID, buyerID int64) (*model.Order, error){
	if _,err := s.GetByID(ctx, orderID, buyerID); err != nil { return nil, err }
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repo.Cancel(ctx, orderID)
}