// Command migrate катит миграции схемы и выходит.
//
// Настройки из окружения:
//   - MIGRATOR_DSN - подключение роли migrator, обязательно.
//
// Для разработки его задаёт .env в корне репозитория
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/IlinovFedor/pstu-tl/migrations"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err := run(); err != nil {
		slog.Error("migrate failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run() error {
	dsn := os.Getenv("MIGRATOR_DSN")
	if dsn == "" {
		return errors.New("MIGRATOR_DSN is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := migrations.UpDSN(ctx, dsn); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	slog.Info("migrations applied")
	return nil
}
