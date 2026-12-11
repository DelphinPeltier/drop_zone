package model

import (
	"time"
)

type OrderStatus string

const (
	OrderStatusReserved           OrderStatus = "reserved"
	OrderStatusPaymentPending     OrderStatus = "payment_pending"
	OrderStatusExpired            OrderStatus = "expired"
	OrderStatusCancelled          OrderStatus = "cancelled"
	OrderStatusPaid               OrderStatus = "paid"
	OrderStatusPaymentFailed      OrderStatus = "payment_failed"
)

type Order struct {
	ID 			int64 `json:"id"`
    DropID 		int64 `json:"drop_id"`
    BuyerID 	int64 `json:"buyer_id"`
    Status 		OrderStatus `json:"status"`
    ReservedAt 	time.Time `json:"reserved_at"`
    PaidAt 		*time.Time `json:"paid_at,omitempty"`
}