// Package testdb PostgreSQL для интеграционных тестов: один контейнер postgres:19 на пакет тестов.
// Роли migrator и service создаются при старте, миграции катит migrator в базу-шаблон, каждый тест
// получает свою копию шаблона и работает от service, поэтому проверяются и права, и триггеры лога
package testdb

import (
	"context"
	"database/sql"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/IlinovFedor/pstu-tl/internal/repository"
	"github.com/IlinovFedor/pstu-tl/migrations"
)

const templateDB = "pstu_template"

// Postgres контейнер с базой-шаблоном
type Postgres struct {
	ctr     *tcpostgres.PostgresContainer
	admin   *pgxpool.Pool // суперпользователь в базе postgres: создание баз
	dsn     func(user, db string) string
	counter atomic.Int64
}

// Start поднимает контейнер, создаёт роли и базу-шаблон с миграциями. Close обязателен и при ошибке
func Start(ctx context.Context) (*Postgres, error) {
	ctr, err := tcpostgres.Run(ctx, "postgres:19",
		tcpostgres.WithDatabase("postgres"),
		tcpostgres.WithUsername("postgres"),
		tcpostgres.WithPassword("postgres"),
		tcpostgres.BasicWaitStrategies(),
	)
	p := &Postgres{ctr: ctr}
	if err != nil {
		return p, fmt.Errorf("start postgres: %w", err)
	}
	host, err := ctr.Host(ctx)
	if err != nil {
		return p, err
	}
	port, err := ctr.MappedPort(ctx, "5432/tcp")
	if err != nil {
		return p, err
	}
	p.dsn = func(user, db string) string {
		return fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, user, host, port.Port(), db)
	}
	if p.admin, err = pgxpool.New(ctx, p.dsn("postgres", "postgres")); err != nil {
		return p, err
	}
	if err := p.prepareTemplate(ctx); err != nil {
		return p, fmt.Errorf("prepare template: %w", err)
	}
	return p, nil
}

func (p *Postgres) prepareTemplate(ctx context.Context) error {
	for _, stmt := range []string{
		"CREATE ROLE migrator LOGIN PASSWORD 'migrator'",
		"CREATE ROLE service LOGIN PASSWORD 'service'",
		"CREATE DATABASE " + templateDB + " OWNER migrator",
	} {
		if _, err := p.admin.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("%s: %w", stmt, err)
		}
	}
	db, err := sql.Open("pgx", p.dsn("migrator", templateDB))
	if err != nil {
		return err
	}
	defer db.Close()
	if err := migrations.Up(ctx, db); err != nil {
		return err
	}
	return db.Close()
}

// Close останавливает контейнер
func (p *Postgres) Close() {
	if p.admin != nil {
		p.admin.Close()
	}
	if p.ctr != nil {
		_ = testcontainers.TerminateContainer(p.ctr)
	}
}

// NewDB чистая база из шаблона для одного теста, подключение от service. Пул ходит через
// repository.NewPool, база удаляется в t.Cleanup
func (p *Postgres) NewDB(t testing.TB) (*repository.DB, *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()
	name := fmt.Sprintf("t_%d_%d", time.Now().UnixNano(), p.counter.Add(1))
	if _, err := p.admin.Exec(ctx, fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s OWNER migrator", name, templateDB)); err != nil {
		t.Fatalf("create database: %v", err)
	}
	pool, err := repository.NewPool(ctx, p.dsn("service", name))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() {
		pool.Close()
		_, _ = p.admin.Exec(context.Background(), fmt.Sprintf("DROP DATABASE %s WITH (FORCE)", name))
	})
	return repository.NewDB(pool), pool
}
