// Command legacyimport разовый перенос данных старого приложения в пустую БД: итоговое состояние годов
// без истории правок. Единственный аргумент - каталог data старого приложения (подкаталоги годов с load.json
// и config.json). Годы в БД уже есть - отказ; повторный перенос - на пустую БД.
//
// Настройки из окружения:
//   - DATABASE_DSN - подключение роли service, обязательно;
//   - MIGRATOR_DSN - подключение роли migrator: если задано, сначала катятся миграции.
//
// Для разработки их задаёт .env в корне репозитория: task backend:legacyimport -- <каталог data>.
// Вывод - только числа, без имён людей
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/IlinovFedor/pstu-tl/internal/legacy"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
	"github.com/IlinovFedor/pstu-tl/migrations"
)

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if err := run(); err != nil {
		slog.Error("legacy import failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 {
		return errors.New("usage: legacyimport <legacy data directory>")
	}
	databaseDSN := os.Getenv("DATABASE_DSN")
	if databaseDSN == "" {
		return errors.New("DATABASE_DSN is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	data, err := legacy.Load(os.Args[1])
	if err != nil {
		return fmt.Errorf("load legacy data: %w", err)
	}

	if dsn := os.Getenv("MIGRATOR_DSN"); dsn != "" {
		if err := migrate(ctx, dsn); err != nil {
			return err
		}
		slog.Info("migrations applied")
	}
	pool, err := repository.NewPool(ctx, databaseDSN)
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()
	db := repository.NewDB(pool)

	service := usecases.NewLegacyImportService(db, usecases.LegacyImportRepos{
		Years:           repository.NewYearRepository(db),
		Faculties:       repository.NewFacultyRepository(db),
		Departments:     repository.NewDepartmentRepository(db),
		Specializations: repository.NewSpecializationRepository(db),
		Disciplines:     repository.NewDisciplineRepository(db),
		Groups:          repository.NewGroupRepository(db),
		Users:           repository.NewUserRepository(db),
		YearTeachers:    repository.NewYearTeacherRepository(db),
		Records:         repository.NewRecordsRepository(db),
	})
	summary, err := service.Import(ctx, data)
	if err != nil {
		return err
	}
	slog.Info("catalogs created",
		slog.Int("users", summary.Users), slog.Int("disciplines", summary.Disciplines),
		slog.Int("faculties", summary.Faculties), slog.Int("departments", summary.Departments),
		slog.Int("specializations", summary.Specializations), slog.Int("groups", summary.Groups))
	for _, y := range summary.Years {
		slog.Info("year imported", slog.Int("year", y.Name), slog.Int("teachers", y.Teachers),
			slog.Int("records", y.Records), slog.Int("skipped", y.Skipped))
	}
	return nil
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
