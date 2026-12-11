package repository

import (
	"context"
	"database/sql"
	"dropzone/internal/model"
	"errors"
	"time"
)

type PostgresDropRepo struct {
	db *sql.DB
}

func NewPostgresDropRepo(db *sql.DB) *PostgresDropRepo {
	return &PostgresDropRepo{db: db}
}

func (r *PostgresDropRepo) Create(ctx context.Context, drop *model.Drop) (*model.Drop, error) {
	err := r.db.QueryRowContext(ctx, "INSERT INTO drops (seller_id, product, description, price_cents, stock, remaining_stock, opens_at) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id, created_at", drop.SellerID, drop.Product, drop.Description, drop.PriceCents, drop.Stock, drop.RemainingStock, drop.OpensAt).Scan(&drop.ID, &drop.CreatedAt)
	if err != nil {
		return nil, err
	}

	drop.UpdateStatus(time.Now())
	return drop, nil
}

func (r *PostgresDropRepo) GetByID(ctx context.Context, id int64) (*model.Drop, error) {
	var drop model.Drop
	err := r.db.QueryRowContext(ctx, "SELECT id, seller_id, product, description, price_cents, stock, remaining_stock, opens_at, created_at FROM drops WHERE id = $1", id).Scan(&drop.ID, &drop.SellerID, &drop.Product, &drop.Description, &drop.PriceCents, &drop.Stock, &drop.RemainingStock, &drop.OpensAt, &drop.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}

	drop.UpdateStatus(time.Now())
	return &drop, nil
}

func (r *PostgresDropRepo) List(ctx context.Context, status model.DropStatus, offset, limit int) ([]model.Drop, error) {
	// Le statut n'est pas une colonne : on le traduit en conditions SQL
	// (mêmes règles que Drop.UpdateStatus).
	where := "TRUE" // pas de filtre
	switch status {
	case model.DropStatusUpcoming:
		where = "opens_at > NOW()"
	case model.DropStatusLive:
		where = "opens_at <= NOW() AND remaining_stock > 0"
	case model.DropStatusSoldOut:
		where = "opens_at <= NOW() AND remaining_stock = 0"
	case model.DropStatusClosed:
		where = "FALSE" // aucun drop n'est "closed" pour l'instant
	}

	rows, err := r.db.QueryContext(ctx, "SELECT id, seller_id, product, description, price_cents, stock, remaining_stock, opens_at, created_at FROM drops WHERE "+where+" ORDER BY opens_at, id LIMIT $1 OFFSET $2", limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanDrops(rows)
}


func (r *PostgresDropRepo) Update(ctx context.Context, drop *model.Drop) (*model.Drop, error) {
	err := r.db.QueryRowContext(ctx, "UPDATE drops SET product = $1, description = $2, price_cents = $3, stock = $4, remaining_stock = $5, opens_at = $6 WHERE id = $7 RETURNING seller_id, created_at", drop.Product, drop.Description, drop.PriceCents, drop.Stock, drop.RemainingStock, drop.OpensAt, drop.ID).Scan(&drop.SellerID, &drop.CreatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}

	drop.UpdateStatus(time.Now())
	return drop, nil
}

func (r *PostgresDropRepo) Delete(ctx context.Context, id int64) error {
	res, err := r.db.ExecContext(ctx, "DELETE FROM drops WHERE id = $1", id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

func (r *PostgresDropRepo) GetStats(ctx context.Context, dropID int64) (*model.DropStats, error) {
	const query = `
		SELECT
			d.stock,
			d.remaining_stock,
			COUNT(o.id) FILTER (WHERE o.status = 'reserved') AS reserved,
			COUNT(o.id) FILTER (WHERE o.status = 'payment_pending') AS payment_pending,
			COUNT(o.id) FILTER (WHERE o.status = 'paid') AS paid,
			COUNT(o.id) FILTER (WHERE o.status = 'payment_failed') AS payment_failed,
			COALESCE(COUNT(o.id) FILTER (WHERE o.status = 'paid') * d.price_cents, 0) AS revenue_cents
		FROM drops d
		LEFT JOIN orders o ON o.drop_id = d.id
		WHERE d.id = $1
		GROUP BY d.id, d.stock, d.remaining_stock, d.price_cents`

	var stats model.DropStats
	err := r.db.QueryRowContext(ctx, query, dropID).Scan(
		&stats.Stock,
		&stats.Remaining,
		&stats.Reserved,
		&stats.PaymentPending,
		&stats.Paid,
		&stats.PaymentFailed,
		&stats.RevenueCents,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	return &stats, nil
}

// scanDrops lit toutes les lignes d'un SELECT de drops (utilisé par List et ListBySeller).
func scanDrops(rows *sql.Rows) ([]model.Drop, error) {
	drops := []model.Drop{}
	now := time.Now()
	for rows.Next() {
		var drop model.Drop
		if err := rows.Scan(&drop.ID, &drop.SellerID, &drop.Product, &drop.Description, &drop.PriceCents, &drop.Stock, &drop.RemainingStock, &drop.OpensAt, &drop.CreatedAt); err != nil {
			return nil, err
		}
		drop.UpdateStatus(now)
		drops = append(drops, drop)
	}
	return drops, rows.Err()
}
