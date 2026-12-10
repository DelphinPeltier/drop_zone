package repository

import (
    "context"
	"time"
    "dropzone/internal/model"
)

type OrderRepository interface {
	Reserve(ctx context.Context, dropID int64, buyerID int64) (*model.Order, error)
	GetByID(ctx context.Context, id int64) (*model.Order, error)
	ListByBuyer(ctx context.Context, buyerID int64, offset, limit int) ([]model.Order, error)
	StartPayment(ctx context.Context, orderID int64) (*model.Order, error)
	CompletePayment(ctx context.Context, orderID int64, succeeded bool) error
	Cancel(ctx context.Context, orderID int64) (*model.Order, error)
	ExpireOldReservations(ctx context.Context, olderThan time.Time) (int, error)
}

type UserRepository interface {
	Create(ctx context.Context, user *model.User) (*model.User, error)
	GetByEmail(ctx context.Context, email string) (*model.User, error)
	GetByID(ctx context.Context, id int64) (*model.User, error)
}
