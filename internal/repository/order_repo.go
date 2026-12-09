package repository

import (
	"context"
	"dropzone/internal/model"
	"database/sql"
	"errors"
	"time"
	"github.com/jackc/pgx/v5/pgconn"
)

type PostgresOrderRepo struct {
	db *sql.DB
}

func NewPostgresOrderRepo(db *sql.DB) *PostgresOrderRepo {
	return &PostgresOrderRepo{db: db}
}

func (r *PostgresOrderRepo)Reserve(ctx context.Context, dropID int64, buyerID int64) (*model.Order, error){
	tx ,err := r.db.BeginTx(ctx, nil)
	if err!=nil{
		return nil, err
	}
	defer tx.Rollback()
	
	var opensAt time.Time
	err = tx.QueryRowContext(ctx, "SELECT opens_at FROM drops WHERE id = $1", dropID).Scan(&opensAt)
	if err!=nil{
		if errors.Is(err, sql.ErrNoRows){
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	if opensAt.After(time.Now()){
		return nil, model.ErrDropNotOpen
	}

	res, err := tx.ExecContext(ctx, "UPDATE drops SET remaining_stock = remaining_stock - 1 WHERE id = $1 AND remaining_stock > 0", dropID)
	if err != nil {
		return nil, err
	}
	rowsAffected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if rowsAffected == 0 {
		return nil, model.ErrOutOfStock
	}
	
	var o model.Order
	err = tx.QueryRowContext(ctx, "INSERT INTO orders (drop_id, buyer_id, status) VALUES ($1, $2, $3) RETURNING id, drop_id, buyer_id, status, reserved_at, paid_at", dropID, buyerID, model.OrderStatusReserved).Scan(&o.ID, &o.DropID, &o.BuyerID, &o.Status, &o.ReservedAt, &o.PaidAt)
	if err!=nil{
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, model.ErrAlreadyOrdered
		}
		return nil, err
	}
	err = tx.Commit()
	if err!=nil{
		return nil, err
	}
	return &o, nil
}


func (r *PostgresOrderRepo)GetByID(ctx context.Context, id int64) (*model.Order, error){
	var o model.Order
	err := r.db.QueryRowContext(ctx,"SELECT id, drop_id, buyer_id, status, reserved_at, paid_at FROM orders WHERE id = $1",id).Scan(&o.ID, &o.DropID, &o.BuyerID, &o.Status, &o.ReservedAt, &o.PaidAt)
	if err!=nil{
		if err == sql.ErrNoRows {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	return &o, nil
}


func (r *PostgresOrderRepo)ListByBuyer(ctx context.Context, buyerID int64, offset, limit int) ([]model.Order, error){
	query := "SELECT id, drop_id, buyer_id, status, reserved_at, paid_at FROM orders WHERE buyer_id = $1 ORDER BY reserved_at DESC LIMIT $2 OFFSET $3"
	rows,err := r.db.QueryContext(ctx, query,buyerID,limit,offset)
	if err!=nil{
		return nil ,err
	}
	defer rows.Close()

	orders := make([]model.Order,0,limit)
	for rows.Next(){
	var o model.Order 
	if err := rows.Scan(&o.ID, &o.DropID, &o.BuyerID, &o.Status, &o.ReservedAt, &o.PaidAt); err!=nil{
		return nil, err
	}
	orders = append(orders,o)
	}
	err = rows.Err()
	if err!=nil{
		return nil, err
	}
	return orders,nil
}

func (r *PostgresOrderRepo)StartPayment(ctx context.Context, orderID int64) (*model.Order, error){
	var o model.Order
	query := " UPDATE orders SET status = $1 WHERE id = $2 AND status = $3 RETURNING id, drop_id, buyer_id, status, reserved_at, paid_at"
	err := r.db.QueryRowContext(ctx, query, model.OrderStatusPaymentPending, orderID, model.OrderStatusReserved).Scan(&o.ID, &o.DropID, &o.BuyerID, &o.Status, &o.ReservedAt, &o.PaidAt)
	if err!=nil{
		if err == sql.ErrNoRows {
			return nil, model.ErrInvalidStatus
		}
		return nil, err
	}
	return &o, nil
}

func (r *PostgresOrderRepo)CompletePayment(ctx context.Context, orderID int64, succeeded bool) error{
	if succeeded{
		query := " UPDATE orders SET status = $1, paid_at = NOW() WHERE id = $2 AND status = $3"
		if _,err := r.db.ExecContext(ctx, query, model.OrderStatusPaid, orderID, model.OrderStatusPaymentPending);err!=nil{
			return err
		}
	}else {
		tx ,err := r.db.BeginTx(ctx, nil)
		if err!=nil{
			return err
		}
		defer tx.Rollback()

		var dropID int64
		query := "UPDATE orders SET status = $1 WHERE id = $2 AND status = $3 RETURNING drop_id"
		err = tx.QueryRowContext(ctx, query, model.OrderStatusPaymentFailed, orderID, model.OrderStatusPaymentPending).Scan(&dropID)
		if err!=nil{
			if err==sql.ErrNoRows{
				return model.ErrInvalidStatus
			}
			return err
		}
		_,err = tx.ExecContext(ctx, "UPDATE drops SET remaining_stock = remaining_stock + 1 WHERE id = $1", dropID)
		if err!=nil{
			return err
		}
		err = tx.Commit()
		if err!=nil{
			return err
		}
	}
	return nil
}


func (r *PostgresOrderRepo)Cancel(ctx context.Context, orderID int64) (*model.Order, error){
	tx ,err := r.db.BeginTx(ctx, nil)
	if err!=nil{
		return nil,err
	}
	defer tx.Rollback()

	query := "UPDATE orders SET status = $1 WHERE id = $2 AND status = $3 RETURNING id, drop_id, buyer_id, status, reserved_at, paid_at" 
	var o model.Order
	err = tx.QueryRowContext(ctx, query, model.OrderStatusCancelled, orderID, model.OrderStatusReserved).Scan(&o.ID, &o.DropID, &o.BuyerID, &o.Status, &o.ReservedAt, &o.PaidAt)
	if err!=nil{
		if err==sql.ErrNoRows{
			return nil , model.ErrInvalidStatus
		}
		return nil , err
	}
	query = "UPDATE drops SET  remaining_stock = remaining_stock + 1 WHERE id = $1"
	if _, err := tx.ExecContext(ctx, query, o.DropID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &o, nil
	
}

func (r *PostgresOrderRepo)ExpireOldReservations(ctx context.Context, olderThan time.Time) (int, error){
	tx , err := r.db.BeginTx(ctx, nil)
	if err!=nil{
		return 0, err
	}
	defer tx.Rollback()

	query := "UPDATE orders SET status = $1 WHERE status = $2 AND reserved_at < $3 RETURNING drop_id"
	rows, err := tx.QueryContext(ctx, query, model.OrderStatusExpired, model.OrderStatusReserved, olderThan)
	if err!=nil{
		return 0, err
	}
	defer rows.Close()
	countsByDrop := make(map[int64]int)
	total := 0
	for rows.Next() {
		var dropID int64
		if err := rows.Scan(&dropID); err != nil {
			rows.Close()
			return 0, err
		}
		countsByDrop[dropID]++
		total++
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}

	for dropID, count := range countsByDrop {
		_, err = tx.ExecContext(ctx, "UPDATE drops SET remaining_stock = remaining_stock + $1 WHERE id = $2", count, dropID)
		if err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return total, nil
	
}