package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
)

// inLogSet выполняет fn в новом LogSet и валит тест при ошибке; возвращает id LogSet
func inLogSet(t *testing.T, db *repository.DB, kind models.LogSetKind, yearID *uuid.UUID, fn func(ctx context.Context) error) uuid.UUID {
	t.Helper()
	ls, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), kind, yearID, nil), fn)
	if err != nil {
		t.Fatalf("WithLogSet: %v", err)
	}
	return ls.ID()
}

func mustNoErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func wantErr(t *testing.T, err, target error) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Fatalf("err = %v, want %v", err, target)
	}
}

func ptr[T any](v T) *T {
	return &v
}

// now время с точностью PG (микросекунды) в UTC, чтобы сравнивать с прочитанным из БД
func now() time.Time {
	return time.Now().UTC().Truncate(time.Microsecond)
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}
