package db

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type DB struct {
	Pool *pgxpool.Pool
}

func New(databaseURL string) (*DB, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("failed to create connection pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	log.Println("connected to postgres")
	return &DB{Pool: pool}, nil
}

func (d *DB) InitSchema(ctx context.Context) error {
	_, err := d.Pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS orders (
			id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
			user_id             VARCHAR(100) NOT NULL DEFAULT 'anonymous',
			amount              BIGINT NOT NULL,
			currency            VARCHAR(10) DEFAULT 'INR',
			razorpay_order_id   VARCHAR(100) UNIQUE,
			razorpay_payment_id VARCHAR(100),
			status              VARCHAR(20) DEFAULT 'created',
			created_at          TIMESTAMP DEFAULT NOW(),
			updated_at          TIMESTAMP DEFAULT NOW()
		)
	`)
	if err != nil {
		return fmt.Errorf("failed to create orders table: %w", err)
	}

	// Add user_id column if upgrading from older schema without it
	_, _ = d.Pool.Exec(ctx, `
		ALTER TABLE orders ADD COLUMN IF NOT EXISTS user_id VARCHAR(100) NOT NULL DEFAULT 'anonymous'
	`)

	_, err = d.Pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS idempotency_keys (
			key        VARCHAR(255) PRIMARY KEY,
			order_id   UUID NOT NULL,
			created_at TIMESTAMP DEFAULT NOW()
		)
	`)
	if err != nil {
		return fmt.Errorf("failed to create idempotency_keys table: %w", err)
	}

	log.Println("database schema initialized")
	return nil
}

func (d *DB) Close() {
	d.Pool.Close()
	log.Println("database connection pool closed")
}

func (d *DB) HealthCheck(ctx context.Context) error {
	if err := d.Pool.Ping(ctx); err != nil {
		return fmt.Errorf("database health check failed: %w", err)
	}
	return nil
}
