// Command server - бэкенд: HTTP API по openapi/ на PostgreSQL.
//
// Настройки из окружения:
//   - DATABASE_DSN - подключение роли service, обязательно;
//   - MIGRATOR_DSN - подключение роли migrator: если задано, при запуске катятся миграции;
//   - STORAGE_DIR - каталог байтов загруженных файлов, обязательно;
//   - HTTP_PORT - порт HTTP-сервера, обязательно.
//
// Для разработки их задаёт .env в корне репозитория (task backend:dev)
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/IlinovFedor/pstu-tl/internal/app"
	"github.com/IlinovFedor/pstu-tl/internal/passwords"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
	"github.com/IlinovFedor/pstu-tl/internal/storage"
	httptransport "github.com/IlinovFedor/pstu-tl/internal/transport/http"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
	"github.com/IlinovFedor/pstu-tl/migrations"
)

type config struct {
	databaseDSN string
	migratorDSN string
	storageDir  string
	httpPort    string
}

func loadConfig() (config, error) {
	c := config{
		databaseDSN: os.Getenv("DATABASE_DSN"),
		migratorDSN: os.Getenv("MIGRATOR_DSN"),
		storageDir:  os.Getenv("STORAGE_DIR"),
		httpPort:    os.Getenv("HTTP_PORT"),
	}
	var errs []error
	if c.databaseDSN == "" {
		errs = append(errs, errors.New("DATABASE_DSN is required"))
	}
	if c.storageDir == "" {
		errs = append(errs, errors.New("STORAGE_DIR is required"))
	}
	if c.httpPort == "" {
		errs = append(errs, errors.New("HTTP_PORT is required"))
	} else if _, err := strconv.ParseUint(c.httpPort, 10, 16); err != nil {
		errs = append(errs, fmt.Errorf("HTTP_PORT %q is not a port", c.httpPort))
	}
	return c, errors.Join(errs...)
}

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("server failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.migratorDSN != "" {
		if err := migrate(ctx, cfg.migratorDSN); err != nil {
			return err
		}
		log.Info("migrations applied")
	}

	pool, err := repository.NewPool(ctx, cfg.databaseDSN)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()
	files, err := storage.NewLocalFS(cfg.storageDir)
	if err != nil {
		return err
	}
	db := repository.NewDB(pool)

	// до приёма запросов: файл идущего импорта ещё без строки в БД и был бы удалён
	removed, err := usecases.RemoveOrphanFiles(ctx, files, repository.NewFileImportRepository(db))
	if err != nil {
		return fmt.Errorf("remove orphan files: %w", err)
	}
	if len(removed) > 0 {
		log.Info("orphan files removed", slog.Int("count", len(removed)))
	}

	api, err := httptransport.NewServer(app.NewServices(db, files, passwords.Bcrypt{}), log)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle(httptransport.PathPrefix+"/", api)
	srv := &http.Server{
		Addr:              ":" + cfg.httpPort,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("listening", slog.String("port", cfg.httpPort))
		errc <- srv.ListenAndServe()
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func migrate(ctx context.Context, dsn string) error {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := migrations.Up(ctx, db); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	return nil
}
