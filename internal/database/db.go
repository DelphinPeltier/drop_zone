package database

import (
	"database/sql"
	_ "github.com/jackc/pgx/v5/stdlib"
	"context"
	_ "embed"
)

//go:embed schema.sql
var schemaSQL string

func Open(ctx context.Context, databaseURL string) (*sql.DB, error){
	db , err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, err
	}
	if err = db.PingContext(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if _, err = db.ExecContext(ctx, schemaSQL); err != nil {
        db.Close()
        return nil, err
    }
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)

return db, nil
}