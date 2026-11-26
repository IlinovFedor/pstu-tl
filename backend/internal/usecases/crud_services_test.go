package usecases

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

const crudYear = 2023

type crudEnv struct {
	f       *fakes
	records *RecordService
	dist    *DistributionService
}

func newCrudEnv() *crudEnv {
	f := newFakes(crudYear)
	return &crudEnv{
		f:       f,
		records: NewRecordService(f.tx, f.years, f.records, f.operations),
		dist:    NewDistributionService(f.tx, f.records, f.distributions, f.operations),
	}
}

func crudNotNil(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func crudOps(t *testing.T, e *crudEnv) int {
	ops, err := e.records.GetOperations(context.Background(), crudYear)
	crudNotNil(t, err)
	return len(ops)
}

func crudCreate(t *testing.T, e *crudEnv, section string, hours int) *models.Record {
	r, err := e.records.CreateRecord(context.Background(), crudYear, crudRecordData(section, hours))
	crudNotNil(t, err)
	return r
}

func TestCrudRecord_OneOperationPerCall(t *testing.T) {
	ctx := context.Background()
	e := newCrudEnv()
	r := crudCreate(t, e, "a", 10)
	if crudOps(t, e) != 1 {
		t.Fatal("create must write one operation")
	}
	_, err := e.records.UpdateRecord(ctx, r.Id(), crudRecordData("b", 20))
	crudNotNil(t, err)
	_, err = e.records.DeleteRecord(ctx, r.Id())
	crudNotNil(t, err)
	if _, err = e.records.DeleteRecord(ctx, r.Id()); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("double delete: %v", err)
	}
	_, err = e.records.UpdateRecord(ctx, r.Id(), crudRecordData("c", 30))
	crudNotNil(t, err)
	got, _ := e.records.GetRecord(ctx, r.Id())
	if got.DeletedAt() == nil || got.Section() != "c" {
		t.Fatal("update of deleted record must keep it deleted")
	}
	_, err = e.records.RestoreRecord(ctx, r.Id())
	crudNotNil(t, err)
	if crudOps(t, e) != 5 {
		t.Fatalf("want 5 operations, got %d", crudOps(t, e))
	}
	h, _ := e.records.GetHistory(ctx, r.Id())
	if len(h) != 5 {
		t.Fatalf("want 5 actions, got %d", len(h))
	}
	if _, err := e.records.CreateRecord(ctx, 1999, crudRecordData("x", 1)); !errors.Is(err, models.ErrUnknownYear) {
		t.Fatalf("unknown year: %v", err)
	}
}

func TestCrudRecord_RevertLIFOAndRedo(t *testing.T) {
	ctx := context.Background()
	e := newCrudEnv()
	r := crudCreate(t, e, "a", 10)
	opsBefore, _ := e.records.GetOperations(ctx, crudYear)
	createOp := opsBefore[0].Id()

	_, err := e.records.UpdateRecord(ctx, r.Id(), crudRecordData("b", 20))
	crudNotNil(t, err)
	_, err = e.records.UpdateRecord(ctx, r.Id(), crudRecordData("c", 30))
	crudNotNil(t, err)
	ops, _ := e.records.GetOperations(ctx, crudYear)
	op1, op2 := ops[1].Id(), ops[2].Id()

	if _, err := e.records.RevertOperation(ctx, op1); !errors.Is(err, models.ErrCannotRevertAction) {
		t.Fatalf("not on top: %v", err)
	}
	if _, err := e.records.RevertOperation(ctx, createOp); !errors.Is(err, models.ErrCannotRevertAction) {
		t.Fatalf("not on top: %v", err)
	}

	revOp, err := e.records.RevertOperation(ctx, op2)
	crudNotNil(t, err)
	got, _ := e.records.GetRecord(ctx, r.Id())
	if got.Section() != "b" {
		t.Fatalf("want b, got %s", got.Section())
	}
	// повторный откат того же: уже не на вершине
	if _, err := e.records.RevertOperation(ctx, op2); !errors.Is(err, models.ErrCannotRevertAction) {
		t.Fatalf("double revert: %v", err)
	}
	// откат отката: redo
	_, err = e.records.RevertOperation(ctx, revOp.Id())
	crudNotNil(t, err)
	got, _ = e.records.GetRecord(ctx, r.Id())
	if got.Section() != "c" {
		t.Fatalf("redo: want c, got %s", got.Section())
	}
	if _, err := e.records.RevertOperation(ctx, op1); !errors.Is(err, models.ErrCannotRevertAction) {
		t.Fatalf("op1 under redo: %v", err)
	}
}

func TestCrudRecord_RevertCreationDeletesRecord(t *testing.T) {
	ctx := context.Background()
	e := newCrudEnv()
	r := crudCreate(t, e, "a", 10)
	ops, _ := e.records.GetOperations(ctx, crudYear)
	rev, err := e.records.RevertOperation(ctx, ops[0].Id())
	crudNotNil(t, err)
	got, _ := e.records.GetRecord(ctx, r.Id())
	if got.DeletedAt() == nil {
		t.Fatal("reverted creation must delete the record")
	}
	_, err = e.records.RevertOperation(ctx, rev.Id())
	crudNotNil(t, err)
	got, _ = e.records.GetRecord(ctx, r.Id())
	if got.DeletedAt() != nil {
		t.Fatal("redo must restore the record")
	}
}

func TestCrudRecord_CannotRevertImport(t *testing.T) {
	ctx := context.Background()
	e := newCrudEnv()
	rec := models.NewRecord(uuid.NewV7(), crudYear, crudRecordData("imp", 10))
	op, err := e.f.operations.InsertOperation(ctx, models.NewOperation(uuid.NewV7(), crudYear, "", models.OperationKindImport, nil, nil))
	crudNotNil(t, err)
	crudNotNil(t, e.f.records.InsertRecords(ctx, []*models.Record{rec}, op.Id()))
	if _, err := e.records.RevertOperation(ctx, op.Id()); !errors.Is(err, models.ErrCannotRevertAction) {
		t.Fatalf("import revert: %v", err)
	}
	if _, err := e.dist.RevertOperation(ctx, op.Id()); !errors.Is(err, models.ErrCannotRevertAction) {
		t.Fatalf("import revert via distribution: %v", err)
	}
}

func TestCrudDistribution_SetBatchRevert(t *testing.T) {
	ctx := context.Background()
	e := newCrudEnv()
	r1 := crudCreate(t, e, "a", 10)
	r2 := crudCreate(t, e, "b", 20)
	teacher := uuid.NewV7()
	recordsBefore, _ := e.f.records.GetRecordActions(ctx, r1.Id())

	// распределение на удалённой записи и часы больше плана разрешены
	_, err := e.records.DeleteRecord(ctx, r2.Id())
	crudNotNil(t, err)
	d, err := e.dist.SetDistribution(ctx, r2.Id(), map[models.RecordType][]models.TeacherHours{
		models.RecordTypeLecture: {models.NewTeacherHours(teacher, 999, false)},
	}, true)
	crudNotNil(t, err)
	if d.HoursOf(models.RecordTypeLecture) != 999 || !d.IsError() {
		t.Fatal("distribution not saved")
	}
	// правка записи не трогает распределение
	_, err = e.records.RestoreRecord(ctx, r2.Id())
	crudNotNil(t, err)
	if got, _ := e.dist.GetDistribution(ctx, r2.Id()); got.HoursOf(models.RecordTypeLecture) != 999 {
		t.Fatal("record edit changed distribution")
	}

	// массовая правка: одна операция на две записи
	opsBefore := crudOps(t, e)
	batchOp, err := e.dist.BatchEdit(ctx, DistributionBatch{
		Targets: []DistributionTarget{
			{r1.Id(), models.RecordTypeLecture}, {r1.Id(), models.RecordTypeLab}, {r2.Id(), models.RecordTypeLab},
		},
		AssignTeacher: &teacher,
	})
	crudNotNil(t, err)
	if crudOps(t, e) != opsBefore+1 {
		t.Fatal("batch must be one operation")
	}
	d1, _ := e.dist.GetDistribution(ctx, r1.Id())
	if d1.HoursOf(models.RecordTypeLecture) != 10 || d1.HoursOf(models.RecordTypeLab) != 5 {
		t.Fatalf("assign by plan hours: %+v", d1.TeachersHours())
	}

	// записи при этом не менялись
	if after, _ := e.f.records.GetRecordActions(ctx, r1.Id()); len(after) != len(recordsBefore) {
		t.Fatal("distribution change wrote record actions")
	}

	// правка распределения r2 после батча: батч откатить нельзя целиком
	_, err = e.dist.SetDistribution(ctx, r2.Id(), nil, false)
	crudNotNil(t, err)
	if _, err := e.dist.RevertOperation(ctx, batchOp.Id()); !errors.Is(err, models.ErrCannotRevertAction) {
		t.Fatalf("batch with changed record: %v", err)
	}
	if d1, _ := e.dist.GetDistribution(ctx, r1.Id()); d1.HoursOf(models.RecordTypeLecture) != 10 {
		t.Fatal("refused revert must not change anything")
	}
}

func TestCrudDistribution_RevertBatchAndRedo(t *testing.T) {
	ctx := context.Background()
	e := newCrudEnv()
	r1 := crudCreate(t, e, "a", 10)
	teacher := uuid.NewV7()
	yes := true
	op, err := e.dist.BatchEdit(ctx, DistributionBatch{
		Targets: []DistributionTarget{{r1.Id(), models.RecordTypeLecture}}, AssignTeacher: &teacher, SetIsError: &yes,
	})
	crudNotNil(t, err)
	rev, err := e.dist.RevertOperation(ctx, op.Id())
	crudNotNil(t, err)
	d, _ := e.dist.GetDistribution(ctx, r1.Id())
	if len(d.TeachersHours()) != 0 || d.IsError() {
		t.Fatal("revert must restore the empty distribution")
	}
	_, err = e.dist.RevertOperation(ctx, rev.Id())
	crudNotNil(t, err)
	d, _ = e.dist.GetDistribution(ctx, r1.Id())
	if d.HoursOf(models.RecordTypeLecture) != 10 || !d.IsError() {
		t.Fatal("redo failed")
	}
	_, err = e.dist.BatchEdit(ctx, DistributionBatch{Targets: []DistributionTarget{{r1.Id(), models.RecordTypeLecture}}, ClearAssignments: true})
	crudNotNil(t, err)
	n := crudOps(t, e)
	noop, err := e.dist.BatchEdit(ctx, DistributionBatch{Targets: []DistributionTarget{{r1.Id(), models.RecordTypeLecture}}, ClearAssignments: true})
	if err != nil || noop != nil || crudOps(t, e) != n {
		t.Fatal("no-op batch must not write an operation")
	}
	if _, err := e.dist.BatchEdit(ctx, DistributionBatch{}); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("empty batch: %v", err)
	}
}

func TestCrudDepartmentAndGroupServices(t *testing.T) {
	ctx := context.Background()
	ds := NewDepartmentService(newCrudDepartmentRepo())
	d, err := ds.CreateDepartment(ctx, "Кафедра")
	crudNotNil(t, err)
	crudNotNil(t, ds.DeleteDepartment(ctx, d.Id()))
	if list, _ := ds.GetDepartments(ctx, false); len(list) != 0 {
		t.Fatal("deleted department must be hidden")
	}
	crudNotNil(t, ds.RestoreDepartment(ctx, d.Id()))
	if list, _ := ds.GetDepartments(ctx, false); len(list) != 1 {
		t.Fatal("restored department must be listed")
	}

	gs := NewGroupService(newFakeGroupRepo())
	g, err := gs.CreatePostgraduateGroup(ctx, uuid.NewV7(), d.Id(), "снр", 2021)
	crudNotNil(t, err)
	g2, err := gs.UpdatePostgraduateGroup(ctx, g.Id(), g.SpecializationID(), d.Id(), "снр2", 2022)
	crudNotNil(t, err)
	if g2.Snr() != "снр2" {
		t.Fatal("update failed")
	}
	if _, err := gs.GetPostgraduateGroup(ctx, g.Id()); err != nil {
		t.Fatal(err)
	}
	crudNotNil(t, gs.DeleteGroup(ctx, g.Id()))
	if _, err := gs.GetGroup(ctx, g.Id()); !errors.Is(err, models.ErrUnknownGroup) {
		t.Fatal("deleted group must be gone in fake")
	}
}

func TestCrudRecord_UniqueKey(t *testing.T) {
	ctx := context.Background()
	e := newCrudEnv()
	base := crudRecordData("Практики", 96)
	first, err := e.records.CreateRecord(ctx, crudYear, base)
	crudNotNil(t, err)

	// тот же ключ, другие студенты и часы
	same := models.NewRecordData(base.Term(), " практики ", base.DisciplineID(), base.Groups(), base.WorkType(), base.LaborHours(),
		models.NewPlan(models.NewBudgetContract(1, 0), map[models.RecordType]int{models.RecordTypeLab: 48}, nil, nil, nil), nil)
	if _, err := e.records.CreateRecord(ctx, crudYear, same); !errors.Is(err, models.ErrDuplicateRecordKey) {
		t.Fatalf("create with taken key: %v", err)
	}

	other, err := e.records.CreateRecord(ctx, crudYear, crudRecordData("Практики", 10))
	crudNotNil(t, err)
	if _, err := e.records.UpdateRecord(ctx, other.Id(), same); !errors.Is(err, models.ErrDuplicateRecordKey) {
		t.Fatalf("update to taken key: %v", err)
	}

	// удалённая запись ключ не освобождает
	_, err = e.records.DeleteRecord(ctx, first.Id())
	crudNotNil(t, err)
	if _, err := e.records.CreateRecord(ctx, crudYear, same); !errors.Is(err, models.ErrDuplicateRecordKey) {
		t.Fatalf("deleted record must keep its key: %v", err)
	}

	// правка своей записи без смены ключа разрешена
	if _, err := e.records.UpdateRecord(ctx, first.Id(), same); err != nil {
		t.Fatalf("update of own record: %v", err)
	}
}

func TestCrudRecord_RevertIntoTakenKey(t *testing.T) {
	ctx := context.Background()
	e := newCrudEnv()
	k1 := crudRecordData("Практики", 96)
	a, err := e.records.CreateRecord(ctx, crudYear, k1)
	crudNotNil(t, err)

	// A уходит из ключа k1, B занимает k1
	moved := models.NewRecordData(k1.Term(), "Дисциплины", k1.DisciplineID(), k1.Groups(), k1.WorkType(), k1.LaborHours(), k1.Plan(), nil)
	_, err = e.records.UpdateRecord(ctx, a.Id(), moved)
	crudNotNil(t, err)
	history, _ := e.records.GetHistory(ctx, a.Id())
	moveOp := history[len(history)-1].OperationID()
	b, err := e.records.CreateRecord(ctx, crudYear, k1)
	crudNotNil(t, err)

	ops := crudOps(t, e)
	_, err = e.records.RevertOperation(ctx, moveOp)
	if !errors.Is(err, models.ErrCannotRevertAction) || !errors.Is(err, models.ErrDuplicateRecordKey) {
		t.Fatalf("revert into taken key: %v", err)
	}
	if crudOps(t, e) != ops {
		t.Fatal("failed revert must not write an operation")
	}
	got, _ := e.records.GetRecord(ctx, a.Id())
	if got.Section() != "Дисциплины" {
		t.Fatalf("record must keep its key, got section %q", got.Section())
	}

	// ключ освободился: откат проходит
	_, err = e.records.UpdateRecord(ctx, b.Id(), crudRecordData("Другое", 1))
	crudNotNil(t, err)
	if _, err := e.records.RevertOperation(ctx, moveOp); err != nil {
		t.Fatalf("revert after key is free: %v", err)
	}
	got, _ = e.records.GetRecord(ctx, a.Id())
	if got.Section() != "Практики" {
		t.Fatalf("revert must restore the key, got section %q", got.Section())
	}
}
