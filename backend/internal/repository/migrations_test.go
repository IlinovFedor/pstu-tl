package repository_test

import (
	"context"
	"database/sql"
	"fmt"
	"testing"
	"time"

	"github.com/pressly/goose/v3"

	"github.com/IlinovFedor/pstu-tl/migrations"
)

// TestMigrationsDownUp все миграции откатываются и накатываются заново
func TestMigrationsDownUp(t *testing.T) {
	name := fmt.Sprintf("m_%d_%d", time.Now().UnixNano(), dbCounter.Add(1))
	if _, err := adminPool.Exec(t.Context(), fmt.Sprintf("CREATE DATABASE %s TEMPLATE %s OWNER migrator", name, templateDB)); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("pgx", baseDSN("migrator", name))
	mustNoErr(t, err)
	t.Cleanup(func() {
		_ = db.Close()
		_, _ = adminPool.Exec(context.Background(), fmt.Sprintf("DROP DATABASE %s WITH (FORCE)", name))
	})
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	mustNoErr(t, err)
	_, err = provider.DownTo(t.Context(), 0)
	mustNoErr(t, err)
	_, err = provider.Up(t.Context())
	mustNoErr(t, err)
}
