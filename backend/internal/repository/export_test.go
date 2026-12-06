package repository

import (
	"context"
	"maps"
	"slices"
)

// ExecForTest сырой SQL в транзакции из ctx или в пуле: тесты готовят данные доменов без репозитория
func ExecForTest(ctx context.Context, db *DB, sql string, args ...any) error {
	_, err := db.conn(ctx).Exec(ctx, sql, args...)
	return err
}

// FKMapped внешний ключ name переводится mapErr в ошибку домена
func FKMapped(name string) bool {
	_, ok := fkErrors[name]
	return ok
}

// FKNames внешние ключи, которые переводит mapErr
func FKNames() []string {
	return slices.Collect(maps.Keys(fkErrors))
}
