package usecases

import (
	"context"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Сценарий ADR 0001 целиком: импорт F1 → распределение → правка записи → удаление F1 (конфликт без force,
// успех с force, распределение не тронуто) → импорт F2 полной РНК (запись восстановлена по ключу с тем
// же id) → восстановление F1 даёт конфликт
func TestHistory_ADRScenario(t *testing.T) {
	e := newImpEnv()
	records := NewRecordService(e.f.tx, e.f.locks, e.f.years, e.f.records, e.f.operations)
	dist := NewDistributionService(e.f.tx, e.f.locks, e.f.records, e.f.distributions, e.f.operations)
	row := impRow(1, impPractice, impFullTimeGroup, [2]float64{10, 0}, models.RecordTypeStudyPractice, 48)
	other := impRow(2, "Лабораторные", impFullTimeGroup, [2]float64{10, 0}, models.RecordTypeLab, 36)

	f1 := e.impMustImport(t, "F1", impReplace, row, other)
	importOp := e.impImportOp(t, f1.Id())
	record := e.impRecordOf(t, impPractice)

	d, err := dist.SetDistribution(e.ctx, record.Id(), map[models.RecordType][]models.TeacherHours{
		models.RecordTypeStudyPractice: {models.NewTeacherHours(uuid.NewV7(), 48, false)},
	}, false)
	crudNotNil(t, err)

	data := record.Data()
	p := data.Plan()
	data.SetPlan(models.NewPlan(p.Students(), map[models.RecordType]int{models.RecordTypeStudyPractice: 60}, p.Rates(), p.HourlyHours(), p.CostRub()))
	_, err = records.UpdateRecord(e.ctx, record.Id(), data)
	crudNotNil(t, err)
	history, _ := e.f.records.GetRecordActions(e.ctx, record.Id())
	editOp := history[len(history)-1].OperationID()

	// без force: конфликт с правкой; распределение в другом домене и импорт его не трогал
	_, err = e.history.Revert(e.ctx, importOp, false)
	wantConflict(t, err, editOp)

	// удаление файла без force: тот же конфликт, ничего не меняется
	_, err = e.svc.DeleteFile(e.ctx, f1.Id(), false)
	wantConflict(t, err, editOp)
	if fi, _ := e.f.files.GetFileImport(e.ctx, f1.Id()); fi.DeletedAt() != nil {
		t.Fatal("refused deletion must keep F1 alive")
	}
	impCheckRecord(t, e.impRecordOf(t, impPractice), false, models.RecordTypeStudyPractice, 60)

	distApplies := e.f.distributions.applyCalls
	deleteOp, err := e.svc.DeleteFile(e.ctx, f1.Id(), true)
	crudNotNil(t, err)
	impCheckRecord(t, e.impRecordOf(t, impPractice), true, models.RecordTypeStudyPractice, 60)
	impCheckRecord(t, e.impRecordOf(t, "Лабораторные"), true, models.RecordTypeLab, 36)
	e.impCheckDistribution(t, record.Id(), *d)
	if e.f.distributions.applyCalls != distApplies {
		t.Fatal("file deletion must not touch distribution")
	}
	if fi, _ := e.f.files.GetFileImport(e.ctx, f1.Id()); fi.DeletedAt() == nil {
		t.Fatal("F1 must be deleted")
	}

	// F2 полная РНК: запись находится по ключу, id тот же, распределение на месте
	f2 := e.impMustImport(t, "F2", impReplace, impRow(1, impPractice, impFullTimeGroup, [2]float64{12, 0}, models.RecordTypeStudyPractice, 50))
	again := e.impRecordOf(t, impPractice)
	if again.Id() != record.Id() {
		t.Fatal("F2 must match the record by key")
	}
	impCheckRecord(t, again, false, models.RecordTypeStudyPractice, 50)
	e.impCheckDistribution(t, record.Id(), *d)

	// восстановление F1: запись после удаления меняла F2
	_, err = e.svc.RestoreFile(e.ctx, f1.Id(), false)
	wantConflict(t, err, e.impImportOp(t, f2.Id()))
	impCheckRecord(t, e.impRecordOf(t, impPractice), false, models.RecordTypeStudyPractice, 50)
	if fi, _ := e.f.files.GetFileImport(e.ctx, f1.Id()); fi.DeletedAt() == nil {
		t.Fatal("refused restore must keep F1 deleted")
	}

	// операция удаления видна как обычная операция с меткой
	if deleteOp.Kind() != models.OperationKindFileDelete || *deleteOp.FileID() != f1.Id() || deleteOp.ActorName() != fakeActorName {
		t.Fatalf("unexpected delete operation %+v", deleteOp)
	}
}

// Операция, которая трогает несколько доменов, откатывается во всех одной операцией
func TestHistory_RevertAcrossDomains(t *testing.T) {
	ctx := context.Background()
	e := newCrudEnv()
	r := crudCreate(t, e, "a", 10)
	op, err := e.f.operations.InsertOperation(ctx, models.NewOperation(uuid.NewV7(), testYear(crudYear), "", models.OperationKindBatchEdit, nil, nil))
	crudNotNil(t, err)
	changed := crudRecordData("b", 20)
	crudNotNil(t, e.f.records.ApplyRecordActions(ctx, []*models.RecordAction{models.NewRecordAction(uuid.NewV7(), op.Id(), r.Id(), nil, changed)}))
	th := map[models.RecordType][]models.TeacherHours{models.RecordTypeLecture: {models.NewTeacherHours(uuid.NewV7(), 5, false)}}
	crudNotNil(t, e.f.distributions.ApplyDistributionActions(ctx, []*models.DistributionAction{models.NewDistributionAction(uuid.NewV7(), op.Id(), r.Id(), nil, th, true)}))

	rev, err := e.history.Revert(ctx, op.Id(), false)
	crudNotNil(t, err)
	if got, _ := e.records.GetRecord(ctx, r.Id()); got.Section() != "a" {
		t.Fatalf("record must be reverted, got %q", got.Section())
	}
	if got, _ := e.dist.GetDistribution(ctx, r.Id()); len(got.TeachersHours()) != 0 || got.IsError() {
		t.Fatal("distribution must be reverted to empty")
	}
	recActions, _ := e.f.records.GetRecordActionsByOperations(ctx, []uuid.UUID{rev.Id()})
	distActions, _ := e.f.distributions.GetDistributionActionsByOperations(ctx, []uuid.UUID{rev.Id()})
	if len(recActions) != 1 || len(distActions) != 1 {
		t.Fatalf("one revert operation for both domains, got %d record and %d distribution actions", len(recActions), len(distActions))
	}
}
