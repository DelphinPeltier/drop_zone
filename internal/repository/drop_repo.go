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

func (r *PostgresDropRepo) ListBySeller(ctx context.Context, sellerID int64, offset, limit int) ([]model.Drop, error) {
	rows, err := r.db.QueryContext(ctx, "SELECT id, seller_id, product, description, price_cents, stock, remaining_stock, opens_at, created_at FROM drops WHERE seller_id = $1 ORDER BY opens_at, id LIMIT $2 OFFSET $3", sellerID, limit, offset)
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
