package usecases

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// keysData запись, ключ которой задаёт труд
func keysData(labor int, discipline uuid.UUID) models.RecordData {
	plan := models.NewPlan(models.NewBudgetContract(10, 0), map[models.RecordType]int{models.RecordTypeLab: 10}, nil, nil, nil)
	return models.NewRecordData(models.TermFirst, discipline, nil, models.WorkTypeP, labor, plan, nil)
}

func TestEnsureUniqueKeys(t *testing.T) {
	ctx := context.Background()
	f := newFakes()
	year, otherYear := f.years.seed(2023), f.years.seed(2024)
	disc := uuid.NewV7()
	a := models.NewRecord(uuid.NewV7(), year, keysData(1, disc))
	b := models.NewRecord(uuid.NewV7(), year, keysData(2, disc))
	deleted := keysData(4, disc)
	deleted.SetDeletedAt(&impNow)
	d := models.NewRecord(uuid.NewV7(), year, deleted)
	other := models.NewRecord(uuid.NewV7(), otherYear, keysData(1, disc))
	_, err := inLogSet(ctx, f.tx, models.LogSetKindCreate, &year, func(ctx context.Context) error {
		return f.records.InsertRecords(ctx, []*models.Record{a, b, d, other})
	})
	must(t, err)
	rec := func(id uuid.UUID, labor int) models.Record {
		return *models.NewRecord(id, year, keysData(labor, disc))
	}

	tests := []struct {
		name    string
		changed []models.Record
		ok      bool
	}{
		{"пусто", nil, true},
		{"новая запись со свободным ключом", []models.Record{rec(uuid.NewV7(), 3)}, true},
		{"новая запись в занятый ключ", []models.Record{rec(uuid.NewV7(), 1)}, false},
		{"ключ удалённой записи занят", []models.Record{rec(uuid.NewV7(), 4)}, false},
		{"запись остаётся в своём ключе", []models.Record{rec(a.ID(), 1)}, true},
		{"запись в ключ другой", []models.Record{rec(a.ID(), 2)}, false},
		{"обмен ключами в одной пачке", []models.Record{rec(a.ID(), 2), rec(b.ID(), 1)}, true},
		{"две записи пачки в один ключ", []models.Record{rec(a.ID(), 3), rec(b.ID(), 3)}, false},
		{"освобождённый в пачке ключ", []models.Record{rec(a.ID(), 3), rec(uuid.NewV7(), 1)}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ensureUniqueKeys(ctx, f.records, year, tt.changed)
			if tt.ok && err != nil {
				t.Fatalf("want ok, got %v", err)
			}
			if !tt.ok && !errors.Is(err, models.ErrDuplicateRecordKey) {
				t.Fatalf("want ErrDuplicateRecordKey, got %v", err)
			}
		})
	}
}
