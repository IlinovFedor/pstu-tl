package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool пул соединений с зарегистрированными массивами enum (RegisterTypes). Пул для DB создаётся только им
func NewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, err
	}
	cfg.AfterConnect = RegisterTypes
	return pgxpool.NewWithConfig(ctx, cfg)
}

// RegisterTypes регистрирует в соединении массивы всех enum схемы public (record.requirements,
// file_import.zero_forms, массивы-параметры). Без неё pgx не знает их OID: не кодирует их в COPY и параметрах
// и не читает в Scan. Одиночные enum работают и так. Типы элементов LoadTypes подтягивает сам
func RegisterTypes(ctx context.Context, c *pgx.Conn) error {
	rows, err := c.Query(ctx, `SELECT '_' || typname FROM pg_type
		WHERE typtype = 'e' AND typnamespace = 'public'::regnamespace ORDER BY typname`)
	if err != nil {
		return fmt.Errorf("list enum types: %w", err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("list enum types: %w", err)
	}
	types, err := c.LoadTypes(ctx, names)
	if err != nil {
		return fmt.Errorf("load enum array types: %w", err)
	}
	c.TypeMap().RegisterTypes(types)
	return nil
}
