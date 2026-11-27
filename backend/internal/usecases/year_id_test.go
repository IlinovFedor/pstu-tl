package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Ключ записи уникален в пределах yearID: два года с одним ключом не конфликтуют, повтор в году конфликтует
func TestYears_SameRecordKeyInTwoYears(t *testing.T) {
	e := newCrudEnv()
	ctx := context.Background()
	other, err := newCatEnvOn(e.f).years.CreateYear(ctx, 2030, 0, 0, 0, 0, 0)
	crudNotNil(t, err)
	data := crudRecordData("Дисциплины", 10)

	_, err = e.records.CreateRecord(ctx, crudYear, data)
	crudNotNil(t, err)
	if _, err := e.records.CreateRecord(ctx, other.Id(), data); err != nil {
		t.Fatalf("same key in another year must not conflict: %v", err)
	}
	if _, err := e.records.CreateRecord(ctx, crudYear, data); !errors.Is(err, models.ErrDuplicateRecordKey) {
		t.Fatalf("same key in the same year: want ErrDuplicateRecordKey, got %v", err)
	}
}

// Изменение года это операция этого года: лента ?year= содержит правку ставок года и не содержит
// операций другого года; ?domain=years&id= отдаёт те же операции года
func TestFeed_YearHoldsOwnYearChanges(t *testing.T) {
	e := newCrudEnv()
	ctx := context.Background()
	years := newCatEnvOn(e.f).years
	y1, err := years.CreateYear(ctx, 2030, 900, 1, 2, 3, 10)
	crudNotNil(t, err)
	y2, err := years.CreateYear(ctx, 2031, 900, 1, 2, 3, 10)
	crudNotNil(t, err)
	_, err = years.UpdateYear(ctx, y1.Id(), 850, 4, 5, 6, 20)
	crudNotNil(t, err)
	_, err = years.UpdateYear(ctx, y2.Id(), 800, 4, 5, 6, 20)
	crudNotNil(t, err)
	_, err = e.records.CreateRecord(ctx, crudYear, crudRecordData("x", 1))
	crudNotNil(t, err)

	y1ID := y1.Id()
	feed, err := e.history.GetOperations(ctx, OperationFilter{YearID: &y1ID})
	crudNotNil(t, err)
	if len(feed) != 2 {
		t.Fatalf("year feed must hold creation and rates edit of the year, got %d operations", len(feed))
	}
	for _, op := range feed {
		if y := op.Operation.YearID(); y == nil || *y != y1ID {
			t.Fatalf("year feed holds operation of another year: %+v", op.Operation)
		}
		if op.ActionsTotal != 1 || op.Actions[0].Domain != models.DomainYears || op.Actions[0].EntityID != y1ID {
			t.Fatalf("year operation must hold one action of the year, got %+v", op.Actions)
		}
	}
	edit := feed[0].Actions[0].Action.(models.YearAction)
	if edit.NewWageNormalHours() != 850 || edit.NewName() != 2030 {
		t.Fatalf("first operation must be the rates edit, got %+v", edit)
	}

	domain := models.DomainYears
	byEntity, err := e.history.GetOperations(ctx, OperationFilter{Domain: &domain, EntityID: &y1ID})
	crudNotNil(t, err)
	if len(byEntity) != 2 || byEntity[0].Operation.Id() != feed[0].Operation.Id() || byEntity[1].Operation.Id() != feed[1].Operation.Id() {
		t.Fatal("domain=years&id= must give the operations of the year")
	}

	// откат правки ставок тоже операция года
	undo, err := e.history.Revert(ctx, feed[0].Operation.Id(), false)
	crudNotNil(t, err)
	if y := undo.YearID(); y == nil || *y != y1ID {
		t.Fatalf("revert of a year change must be an operation of the year, got %+v", undo)
	}
	if got, _ := years.GetYear(ctx, y1ID); got.WageNormalHours() != 900 {
		t.Fatalf("revert must restore rates, got %d", got.WageNormalHours())
	}
}

// Страница ленты грузит действия одним запросом на домен: число вызовов не зависит от числа операций
func TestFeed_BatchLoadsActions(t *testing.T) {
	e := newCrudEnv()
	ctx := context.Background()
	years := newCatEnvOn(e.f).years
	for i := range 10 {
		_, err := e.records.CreateRecord(ctx, crudYear, crudRecordData("x", i+1))
		crudNotNil(t, err)
		_, err = years.UpdateYear(ctx, crudYear, 900+i, 1, 2, 3, 10)
		crudNotNil(t, err)
	}

	year := crudYear
	calls := func(limit int) (records, yearsCalls, ops int) {
		t.Helper()
		r0, y0 := e.f.records.byOperationsCalls, e.f.years.byOperationsCalls
		feed, err := e.history.GetOperations(ctx, OperationFilter{YearID: &year, Limit: limit})
		crudNotNil(t, err)
		return e.f.records.byOperationsCalls - r0, e.f.years.byOperationsCalls - y0, len(feed)
	}
	r1, y1, n1 := calls(1)
	r20, y20, n20 := calls(20)
	if n1 != 1 || n20 != 20 {
		t.Fatalf("pages must hold 1 and 20 operations, got %d and %d", n1, n20)
	}
	if r1 != 1 || y1 != 1 || r20 != 1 || y20 != 1 {
		t.Fatalf("one query per domain per page: records %d/%d, years %d/%d", r1, r20, y1, y20)
	}

	all, _ := e.f.operations.GetOperationsByYear(ctx, crudYear)
	r0, y0 := e.f.records.byOperationsCalls, e.f.years.byOperationsCalls
	_, err := e.history.GetOperation(ctx, all[0].Id(), nil, 0)
	crudNotNil(t, err)
	if e.f.records.byOperationsCalls-r0 != 1 || e.f.years.byOperationsCalls-y0 != 1 {
		t.Fatal("operation page must load actions with one query per domain")
	}
}
