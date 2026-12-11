package model
import "time"

type DropStatus string

const (
	DropStatusUpcoming   DropStatus = "upcoming"
	DropStatusLive 	    DropStatus = "live"
	DropStatusSoldOut   DropStatus = "sold_out"
	DropStatusClosed    DropStatus = "closed"
)

type Drop struct {
	ID          int64     `json:"id"`
	Product     string   `json:"product"`
	Description string   `json:"description"`
	PriceCents  int64    `json:"price_cents"`
	Stock       int      `json:"stock"`
	RemainingStock int      `json:"remaining_stock"`
	OpensAt     time.Time `json:"opens_at"`
	SellerID    int64     `json:"seller_id"`
	CreatedAt   time.Time `json:"created_at"`
	Status      DropStatus `json:"status"`
}

func (d *Drop) UpdateStatus(now time.Time) {
	if now.Before(d.OpensAt) {
		d.Status = DropStatusUpcoming

	} else if d.RemainingStock <= 0 {
		d.Status = DropStatusSoldOut

	} else {
		d.Status = DropStatusLive
	}
}

// DropStats regroupe les statistiques d'un drop pour son vendeur (GET /drops/{id}/stats).
type DropStats struct {
	Stock          int   `json:"stock"`
	Reserved       int   `json:"reserved"`
	PaymentPending int   `json:"payment_pending"`
	Paid           int   `json:"paid"`
	PaymentFailed  int   `json:"payment_failed"`
	Remaining      int   `json:"remaining"`
	RevenueCents   int64 `json:"revenue_cents"`
}