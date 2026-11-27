package usecases

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

func keysData(section string, discipline uuid.UUID) models.RecordData {
	plan := models.NewPlan(models.NewBudgetContract(10, 0), map[models.RecordType]int{models.RecordTypeLab: 10}, nil, nil, nil)
	return models.NewRecordData(models.TermFirst, section, discipline, nil, models.WorkTypeP, 144, plan, nil)
}

// Уникальность ключа держит репозиторий (фейк эмулирует индекс по итоговому состоянию вызова),
// recordWriter её не дублирует: сначала правки, потом вставки
func TestRecordKeyIndex(t *testing.T) {
	ctx := context.Background()
	year, otherYear := uuid.NewV7(), uuid.NewV7()
	f := newFakes(year, otherYear)
	disc := uuid.NewV7()
	a := models.NewRecord(uuid.NewV7(), year, keysData("a", disc))
	b := models.NewRecord(uuid.NewV7(), year, keysData("b", disc))
	deleted := keysData("d", disc)
	now := fakeNow
	deleted.SetDeletedAt(&now)
	d := models.NewRecord(uuid.NewV7(), year, deleted)
	if err := f.records.InsertRecords(ctx, []*models.Record{a, b, d}, uuid.NewV7()); err != nil {
		t.Fatal(err)
	}
	other := models.NewRecord(uuid.NewV7(), otherYear, keysData("a", disc))
	if err := f.records.InsertRecords(ctx, []*models.Record{other}, uuid.NewV7()); err != nil {
		t.Fatal(err)
	}
	rec := func(id uuid.UUID, section string) models.Record {
		return *models.NewRecord(id, year, keysData(section, disc))
	}

	tests := []struct {
		name    string
		changed []models.Record
		ok      bool
	}{
		{"пусто", nil, true},
		{"новая запись со свободным ключом", []models.Record{rec(uuid.NewV7(), "c")}, true},
		{"новая запись в занятый ключ", []models.Record{rec(uuid.NewV7(), " A ")}, false},
		{"ключ удалённой записи занят", []models.Record{rec(uuid.NewV7(), "d")}, false},
		{"запись остаётся в своём ключе", []models.Record{rec(a.Id(), "a")}, true},
		{"запись в ключ другой", []models.Record{rec(a.Id(), "b")}, false},
		{"обмен ключами в одной пачке", []models.Record{rec(a.Id(), "b"), rec(b.Id(), "a")}, true},
		{"две записи пачки в один ключ", []models.Record{rec(a.Id(), "c"), rec(b.Id(), "c")}, false},
		{"освобождённый в пачке ключ", []models.Record{rec(a.Id(), "c"), rec(uuid.NewV7(), "a")}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errRollback := errors.New("rollback")
			err := f.tx.WithTx(ctx, func(ctx context.Context) error {
				var created []*models.Record
				var actions []*models.RecordAction
				for _, r := range tt.changed {
					if _, ok := f.records.records[r.Id()]; ok {
						actions = append(actions, models.NewRecordAction(uuid.NewV7(), uuid.NewV7(), r.Id(), nil, r.Data()))
					} else {
						created = append(created, &r)
					}
				}
				if err := (recordWriter{repo: f.records}).write(ctx, uuid.NewV7(), created, actions); err != nil {
					return err
				}
				return errRollback
			})
			if errors.Is(err, errRollback) {
				err = nil
			}
			if tt.ok && err != nil {
				t.Fatalf("want ok, got %v", err)
			}
			if !tt.ok && !errors.Is(err, models.ErrDuplicateRecordKey) {
				t.Fatalf("want ErrDuplicateRecordKey, got %v", err)
			}
		})
	}
}

// Импорт меняет запись, человек потом переносит её в другой ключ, а прежний ключ занимает новая запись.
// Удаление файла вернуло бы запись в занятый ключ: отказ целиком
func TestDeleteFile_RevertIntoTakenKey(t *testing.T) {
	e := newImpEnv()
	e.impMustImport(t, "общий", impReplace,
		impRow(1, "Изменяемая", impFullTimeGroup, [2]float64{20, 0}, models.RecordTypeLab, 36))
	second := e.impMustImport(t, "прирост", impIncrement,
		impRow(1, "Изменяемая", impFullTimeGroup, [2]float64{0, 0}, models.RecordTypeLab, 18))

	r := e.impRecordOf(t, "Изменяемая")
	oldData := r.Data()
	op, err := e.f.operations.InsertOperation(e.ctx, models.NewOperation(uuid.NewV7(), testYear(impYear), "", models.OperationKindEdit, nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	moved := models.NewRecordData(oldData.Term(), "Другой подраздел", oldData.DisciplineID(), oldData.Groups(),
		oldData.WorkType(), oldData.LaborHours(), oldData.Plan(), nil)
	if err := e.f.records.ApplyRecordActions(e.ctx, []*models.RecordAction{models.NewRecordAction(uuid.NewV7(), op.Id(), r.Id(), nil, moved)}); err != nil {
		t.Fatal(err)
	}
	taker := models.NewRecord(uuid.NewV7(), impYear, oldData)
	if err := e.f.records.InsertRecords(e.ctx, []*models.Record{taker}, op.Id()); err != nil {
		t.Fatal(err)
	}

	_, err = e.svc.DeleteFile(e.ctx, second.Id(), true)
	if !errors.Is(err, models.ErrDuplicateRecordKey) {
		t.Fatalf("want ErrDuplicateRecordKey, got %v", err)
	}
	got, _ := e.f.records.GetRecord(e.ctx, r.Id())
	if got.Section() != "Другой подраздел" || got.Plan().HoursOf(models.RecordTypeLab) != 54 {
		t.Fatalf("record must stay unchanged, got %q %d", got.Section(), got.Plan().HoursOf(models.RecordTypeLab))
	}
	if fi, _ := e.f.files.GetFileImport(e.ctx, second.Id()); fi.DeletedAt() != nil {
		t.Fatal("file must stay active")
	}
}
