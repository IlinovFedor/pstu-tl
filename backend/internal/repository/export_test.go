package repository

import "context"

// ExecForTest сырой SQL в транзакции из ctx или в пуле: тесты готовят данные доменов без репозитория
func ExecForTest(ctx context.Context, db *DB, sql string, args ...any) error {
	_, err := db.conn(ctx).Exec(ctx, sql, args...)
	return err
}
