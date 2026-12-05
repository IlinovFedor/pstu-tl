package repository_test

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/IlinovFedor/pstu-tl/internal/repository"
	"github.com/IlinovFedor/pstu-tl/migrations"
)

// Интеграционные тесты: один контейнер postgres:19 на пакет. Роли migrator и service создаёт prepareTemplate
// (как будущий init-скрипт), миграции катит migrator в базу-шаблон, каждый тест получает свою копию шаблона
// и работает от service, поэтому проверяются и права, и триггеры лога

const templateDB = "pstu_template"

var (
	adminPool *pgxpool.Pool // суперпользователь в базе postgres: создание баз
	baseDSN   func(user, db string) string
	dbCounter atomic.Int64
)

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	ctx := context.Background()
	ctr, err := tcpostgres.Run(ctx, "postgres:19",
		tcpostgres.WithDatabase("postgres"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		log.Printf("start postgres: %v", err)
		return 1
	}
	defer func() { _ = testcontainers.TerminateContainer(ctr) }()

	host, err := ctr.Host(ctx)
	if err != nil {
		log.Print(err)
		return 1
	}
	port, err := ctr.MappedPort(ctx, "5432/tcp")
	if err != nil {
		log.Print(err)
		return 1
	}
	baseDSN = func(user, db string) string {
		return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, user, host, port.Port(), db)
	}

	adminPool, err = pgxpool.New(ctx, baseDSN("postgres", "postgres"))
	if err != nil {
		log.Print(err)
		return 1
	}
	defer adminPool.Close()
	if err := prepareTemplate(ctx); err != nil {
		log.Printf("prepare template: %v", err)
		return 1
	}
	return m.Run()
}

// prepareTemplate создаёт роли и базу-шаблон с миграциями
func prepareTemplate(ctx context.Context) error {
	for _, stmt := range []string{
		"CREATE ROLE migrator LOGIN PASSWORD 'migrator'",
		"CREATE ROLE service LOGIN PASSWORD 'service'",
		"CREATE DATABASE " + templateDB + " OWNER migrator",
	} {
		if _, err := adminPool.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("%s: %w", stmt, err)
		}
	}
	db, err := sql.Open("pgx", baseDSN("migrator", templateDB))
	if err != nil {
		return err
	}
	defer db.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		return err
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("goose up: %w", err)
	}
	return db.Close()
}

// newDB чистая база из шаблона для одного теста, подключение от service
func newDB(t *testing.T) (*repository.DB, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	name := fmt.Sprintf("t_%d_%d", time.Now().UnixNano(), dbCounter.Add(1))
	if _, err := adminPool.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s OWNER migrator", name, templateDB)); err != nil {
		t.Fatalf("create database: %v", err)
	}
	pool, err := repository.NewPool(ctx, baseDSN("service", name))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = adminPool.Exec(context.Background(), fmt.Sprintf("DROP DATABASE %s WITH (FORCE)", name))
	})
	return repository.NewDB(pool), pool
}
