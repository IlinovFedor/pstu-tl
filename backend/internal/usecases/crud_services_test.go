package usecases

import (
	"context"
	"errors"
	"slices"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

type testEnv struct {
	f       *fakes
	yearID  uuid.UUID
	records *RecordService
	dist    *DistributionService
	logSets *LogSetService
}

func newTestEnv() *testEnv {
	f := newFakes()
	return &testEnv{
		f:       f,
		yearID:  f.years.seed(2023),
		records: NewRecordService(f.tx, f.years, f.records),
		dist:    NewDistributionService(f.tx, f.records, f.distributions, f.teachers),
		logSets: f.logSetService(),
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// testRecordData данные записи для тестов; hours задаёт часы лекций и трудоёмкость
func testRecordData(hours int) models.RecordData {
	plan := models.NewPlan(models.NewBudgetContract(10, 0), map[models.RecordType]int{models.RecordTypeLecture: hours, models.RecordTypeLab: hours / 2}, nil, nil, nil)
	return models.NewRecordData(models.TermFirst, uuid.NewV7(), nil, models.WorkTypeP, hours, plan, nil)
}

// yearLogSets операции года в порядке создания (лента идёт от новых к старым)
func (e *testEnv) yearLogSets(t *testing.T) []models.LogSetFeedItem {
	t.Helper()
	sets, err := e.logSets.GetLogSets(context.Background(), &e.yearID)
	must(t, err)
	slices.Reverse(sets)
	return sets
}

func (e *testEnv) create(t *testing.T, hours int) *models.Record {
	t.Helper()
	r, err := e.records.CreateRecord(context.Background(), e.yearID, testRecordData(hours))
	must(t, err)
	return r
}

func (e *testEnv) hours(t *testing.T, id uuid.UUID) int {
	t.Helper()
	r, err := e.records.GetRecord(context.Background(), id)
	must(t, err)
	return r.LaborHours()
}

func TestRecord_OneLogSetPerCall(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	r := e.create(t, 10)
	_, err := e.records.UpdateRecord(ctx, r.ID(), testRecordData(20))
	must(t, err)
	_, err = e.records.DeleteRecord(ctx, r.ID())
	must(t, err)
	if _, err = e.records.DeleteRecord(ctx, r.ID()); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("double delete: %v", err)
	}
	_, err = e.records.UpdateRecord(ctx, r.ID(), testRecordData(30))
	must(t, err)
	got, _ := e.records.GetRecord(ctx, r.ID())
	if got.DeletedAt() == nil || got.LaborHours() != 30 {
		t.Fatal("update of deleted record must keep it deleted")
	}
	_, err = e.records.RestoreRecord(ctx, r.ID())
	must(t, err)

	sets := e.yearLogSets(t)
	wantKinds := []models.LogSetKind{models.LogSetKindCreate, models.LogSetKindUpdate, models.LogSetKindDelete, models.LogSetKindUpdate, models.LogSetKindRestore}
	if len(sets) != len(wantKinds) {
		t.Fatalf("want %d log sets, got %d", len(wantKinds), len(sets))
	}
	for i, k := range wantKinds {
		if sets[i].Kind() != k || sets[i].ActorID() != fakeActorID {
			t.Fatalf("log set %d: kind %v actor %v", i, sets[i].Kind(), sets[i].ActorID())
		}
	}
	h, _ := e.records.GetHistory(ctx, r.ID())
	if len(h) != 5 {
		t.Fatalf("want 5 logs, got %d", len(h))
	}
	if _, ok := h[0].Prev(); ok {
		t.Fatal("creation log must have no prev")
	}
	if prev, _ := h[1].Prev(); prev.LaborHours() != 10 || h[1].New().LaborHours() != 20 {
		t.Fatal("update log must keep prev and new")
	}
	if _, err := e.records.CreateRecord(ctx, uuid.NewV7(), testRecordData(1)); !errors.Is(err, models.ErrUnknownYear) {
		t.Fatalf("unknown year: %v", err)
	}
}

func TestRevert_PutsPrevWithoutTopCheck(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	r := e.create(t, 10)
	_, err := e.records.UpdateRecord(ctx, r.ID(), testRecordData(20))
	must(t, err)
	_, err = e.records.UpdateRecord(ctx, r.ID(), testRecordData(30))
	must(t, err)
	sets := e.yearLogSets(t)
	a := sets[1]

	// A не на вершине: откат всё равно ставит его prev, правка B перезаписывается
	rev, err := e.logSets.Revert(ctx, a.ID())
	must(t, err)
	if e.hours(t, r.ID()) != 10 {
		t.Fatalf("want prev of A = 10, got %d", e.hours(t, r.ID()))
	}
	if rev.Kind() != models.LogSetKindRevert || rev.RevertsLogSetID() == nil || *rev.RevertsLogSetID() != a.ID() || *rev.YearID() != e.yearID {
		t.Fatalf("revert log set: %+v", rev)
	}
	// откат отката: состояние перед откатом
	_, err = e.logSets.Revert(ctx, rev.ID())
	must(t, err)
	if e.hours(t, r.ID()) != 30 {
		t.Fatalf("redo: want 30, got %d", e.hours(t, r.ID()))
	}
	if _, err := e.logSets.Revert(ctx, uuid.NewV7()); !errors.Is(err, models.ErrUnknownLogSet) {
		t.Fatalf("unknown log set: %v", err)
	}
}

func TestRevert_CreationSoftDeletesCurrentState(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	r := e.create(t, 10)
	_, err := e.records.UpdateRecord(ctx, r.ID(), testRecordData(20))
	must(t, err)
	rev, err := e.logSets.Revert(ctx, e.yearLogSets(t)[0].ID())
	must(t, err)
	got, _ := e.records.GetRecord(ctx, r.ID())
	if got.DeletedAt() == nil || got.LaborHours() != 20 {
		t.Fatal("reverted creation must soft delete the current state")
	}
	_, err = e.logSets.Revert(ctx, rev.ID())
	must(t, err)
	got, _ = e.records.GetRecord(ctx, r.ID())
	if got.DeletedAt() != nil || got.LaborHours() != 20 {
		t.Fatal("redo must restore the record")
	}
}

func TestDistribution_SetBatchRevert(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	r1 := e.create(t, 10)
	r2 := e.create(t, 20)
	teacher := e.f.teachers.seed()
	recordLogs := len(e.f.records.logs)

	// распределение на удалённой записи и часы больше плана разрешены
	_, err := e.records.DeleteRecord(ctx, r2.ID())
	must(t, err)
	d, err := e.dist.SetDistribution(ctx, r2.ID(), models.NewDistributionData(map[models.RecordType][]models.TeacherHours{
		models.RecordTypeLecture: {models.NewTeacherHours(teacher, 999, false)},
	}, true))
	must(t, err)
	if d.HoursOf(models.RecordTypeLecture) != 999 || !d.IsFlagged() {
		t.Fatal("distribution not saved")
	}

	before := len(e.yearLogSets(t))
	batch, err := e.dist.BatchEdit(ctx, DistributionBatch{
		Targets: []DistributionTarget{
			{r1.ID(), models.RecordTypeLecture}, {r1.ID(), models.RecordTypeLab}, {r2.ID(), models.RecordTypeLab},
		},
		AssignTeacher: &teacher,
	})
	must(t, err)
	if len(e.yearLogSets(t)) != before+1 || batch.Kind() != models.LogSetKindBatchEdit {
		t.Fatal("batch must be one log set")
	}
	d1, _ := e.dist.GetDistribution(ctx, r1.ID())
	if d1.HoursOf(models.RecordTypeLecture) != 10 || d1.HoursOf(models.RecordTypeLab) != 5 {
		t.Fatalf("assign by plan hours: %+v", d1.TeachersHours())
	}
	if len(e.f.records.logs) != recordLogs+1 {
		t.Fatal("distribution changes must not write record logs")
	}

	// откат батча: r1 получал распределение впервые - оно становится пустым, r2 - прежним
	_, err = e.logSets.Revert(ctx, batch.ID())
	must(t, err)
	if d1, _ := e.dist.GetDistribution(ctx, r1.ID()); len(d1.TeachersHours()) != 0 || d1.IsFlagged() {
		t.Fatal("revert of the first distribution must leave it empty")
	}
	if d2, _ := e.dist.GetDistribution(ctx, r2.ID()); d2.HoursOf(models.RecordTypeLecture) != 999 || d2.HoursOf(models.RecordTypeLab) != 0 {
		t.Fatalf("revert must restore prev: %+v", d2.TeachersHours())
	}

	n := len(e.yearLogSets(t))
	noop, err := e.dist.BatchEdit(ctx, DistributionBatch{Targets: []DistributionTarget{{r1.ID(), models.RecordTypeLecture}}, ClearAssignments: true})
	if err != nil || noop != nil || len(e.yearLogSets(t)) != n {
		t.Fatal("no-op batch must not write a log set")
	}
	if _, err := e.dist.BatchEdit(ctx, DistributionBatch{}); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("empty batch: %v", err)
	}

	// несуществующий преподаватель - ErrTeacherNotFound, ничего не пишется
	unknown := uuid.NewV7()
	n = len(e.yearLogSets(t))
	if _, err := e.dist.SetDistribution(ctx, r1.ID(), models.NewDistributionData(map[models.RecordType][]models.TeacherHours{
		models.RecordTypeLecture: {models.NewTeacherHours(unknown, 1, false)},
	}, false)); !errors.Is(err, models.ErrTeacherNotFound) {
		t.Fatalf("set with unknown teacher: %v", err)
	}
	if _, err := e.dist.BatchEdit(ctx, DistributionBatch{Targets: []DistributionTarget{{r1.ID(), models.RecordTypeLecture}}, AssignTeacher: &unknown}); !errors.Is(err, models.ErrTeacherNotFound) {
		t.Fatalf("batch with unknown teacher: %v", err)
	}
	if len(e.yearLogSets(t)) != n {
		t.Fatal("unknown teacher must not write a log set")
	}

	// удалённый преподаватель разрешён
	must(t, NewTeacherService(e.f.tx, e.f.teachers).DeleteTeacher(ctx, teacher))
	if _, err := e.dist.SetDistribution(ctx, r1.ID(), models.NewDistributionData(map[models.RecordType][]models.TeacherHours{
		models.RecordTypeLecture: {models.NewTeacherHours(teacher, 1, false)},
	}, false)); err != nil {
		t.Fatalf("deleted teacher must be allowed: %v", err)
	}
}

// importFile имитирует импорт: факультет в LogSet справочников без года, файл и запись в LogSet импорта
func (e *testEnv) importFile(t *testing.T) (file *models.FileImport, faculty *models.Faculty, record *models.Record) {
	t.Helper()
	file = models.NewFileImport(uuid.NewV7(), e.yearID, models.NewFileImportData("rnk.xlsx", "hash", models.NewImportOptions(models.ImportModeReplace, nil), nil))
	faculty = models.NewFaculty(uuid.NewV7(), models.NewFacultyData("этф", nil))
	record = models.NewRecord(uuid.NewV7(), e.yearID, testRecordData(10))
	_, err := inLogSet(context.Background(), e.f.tx, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return e.f.faculties.InsertFaculty(ctx, faculty)
	})
	must(t, err)
	_, err = inLogSet(context.Background(), e.f.tx, models.LogSetKindImport, &e.yearID, func(ctx context.Context) error {
		if err := e.f.fileImports.InsertFileImport(ctx, file); err != nil {
			return err
		}
		return e.f.records.InsertRecords(ctx, []*models.Record{record})
	})
	must(t, err)
	return file, faculty, record
}

func TestFile_DeleteAndRestore(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	file, faculty, record := e.importFile(t)
	_, err := e.records.UpdateRecord(ctx, record.ID(), testRecordData(20))
	must(t, err)

	del, err := e.logSets.DeleteFile(ctx, file.ID())
	must(t, err)
	if del.Kind() != models.LogSetKindFileDelete {
		t.Fatalf("kind: %v", del.Kind())
	}
	got, _ := e.records.GetRecord(ctx, record.ID())
	fi, _ := e.f.fileImports.GetFileImport(ctx, file.ID())
	if got.DeletedAt() == nil || got.LaborHours() != 20 || fi.DeletedAt() == nil {
		t.Fatal("file delete must soft delete the file and records it created, keeping later edits")
	}
	if e.f.faculties.rows[faculty.ID()].DeletedAt() != nil {
		t.Fatal("file delete must not touch catalogs: they are in their own log set")
	}
	if _, err := e.logSets.DeleteFile(ctx, file.ID()); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("double delete: %v", err)
	}

	res, err := e.logSets.RestoreFile(ctx, file.ID())
	must(t, err)
	got, _ = e.records.GetRecord(ctx, record.ID())
	fi, _ = e.f.fileImports.GetFileImport(ctx, file.ID())
	if res.Kind() != models.LogSetKindFileRestore || got.DeletedAt() != nil || got.LaborHours() != 20 || fi.DeletedAt() != nil {
		t.Fatal("restore must bring back the state before deletion")
	}
	if _, err := e.logSets.RestoreFile(ctx, file.ID()); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("restore of a live file: %v", err)
	}
}

func TestFile_RevertRedirects(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	file, _, _ := e.importFile(t)
	importSet := e.yearLogSets(t)[0]

	del, err := e.logSets.Revert(ctx, importSet.ID())
	must(t, err)
	if del.Kind() != models.LogSetKindFileDelete {
		t.Fatalf("revert of import must delete the file, got %v", del.Kind())
	}
	if _, err := e.logSets.Revert(ctx, importSet.ID()); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("import of a deleted file: %v", err)
	}
	res, err := e.logSets.Revert(ctx, del.ID())
	must(t, err)
	if res.Kind() != models.LogSetKindFileRestore {
		t.Fatalf("revert of file delete must restore the file, got %v", res.Kind())
	}
	del2, err := e.logSets.Revert(ctx, res.ID())
	must(t, err)
	if fi, _ := e.f.fileImports.GetFileImport(ctx, file.ID()); del2.Kind() != models.LogSetKindFileDelete || fi.DeletedAt() == nil {
		t.Fatal("revert of file restore must delete the file again")
	}
}

func TestCatalogs_LogSetsWithoutYear(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	ts := NewTeacherService(e.f.tx, e.f.teachers)
	teacher, err := ts.CreateTeacher(ctx, " Иванов ", models.TeacherJobAssistant, models.WageFull)
	must(t, err)
	_, err = ts.UpdateTeacher(ctx, teacher.ID(), "петров", models.TeacherJobAssistant, models.WageHalf)
	must(t, err)
	must(t, ts.DeleteTeacher(ctx, teacher.ID()))
	if err := ts.DeleteTeacher(ctx, teacher.ID()); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("double delete: %v", err)
	}
	catalog, err := e.logSets.GetLogSets(ctx, nil)
	must(t, err)
	if len(catalog) != 3 || len(e.yearLogSets(t)) != 0 {
		t.Fatalf("catalog edits must have no year: %d", len(catalog))
	}
	// откат правки имени при удалённом преподавателе: prev целиком, удаление тоже откатывается
	_, err = e.logSets.Revert(ctx, catalog[1].ID())
	must(t, err)
	got, _ := ts.GetTeacher(ctx, teacher.ID())
	if got.Name() != "иванов" || got.Wage() != models.WageFull || got.DeletedAt() != nil {
		t.Fatalf("revert must put prev: %+v", got.Data())
	}
	h, _ := ts.GetHistory(ctx, teacher.ID())
	if len(h) != 4 || h[3].Kind() != models.LogSetKindRevert {
		t.Fatalf("history: %d", len(h))
	}

	ys := NewYearService(e.f.tx, e.f.years)
	year, err := ys.CreateYear(ctx, 2024, 1, 2, 3, 4, 5)
	must(t, err)
	sets, err := e.logSets.GetLogSets(ctx, ptrTo(year.ID()))
	must(t, err)
	if len(sets) != 1 {
		t.Fatal("year edits must belong to the year itself")
	}
}

func TestDepartmentAndGroupServices(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	ds := NewDepartmentService(e.f.tx, e.f.departments)
	d, err := ds.CreateDepartment(ctx, "Кафедра")
	must(t, err)
	must(t, ds.DeleteDepartment(ctx, d.ID()))
	if list, _ := ds.GetDepartments(ctx, false); len(list) != 0 {
		t.Fatal("deleted department must be hidden")
	}
	must(t, ds.RestoreDepartment(ctx, d.ID()))
	if list, _ := ds.GetDepartments(ctx, false); len(list) != 1 {
		t.Fatal("restored department must be listed")
	}

	gs := NewGroupService(e.f.tx, e.f.groups)
	g, err := gs.CreatePostgraduateGroup(ctx, uuid.NewV7(), d.ID(), "снр", 2021)
	must(t, err)
	g2, err := gs.UpdatePostgraduateGroup(ctx, g.ID(), g.SpecializationID(), d.ID(), "снр2", 2022)
	must(t, err)
	if p, ok := g2.Postgraduate(); !ok || p.Snr() != "снр2" {
		t.Fatal("update failed")
	}
	if _, err := gs.CreateStudentGroup(ctx, uuid.NewV7(), uuid.NewV7(), 2021, 1, models.GroupTypePostgraduate); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("student group of postgraduate type: %v", err)
	}
	must(t, gs.DeleteGroup(ctx, g.ID()))
	if got, _ := gs.GetGroup(ctx, g.ID()); got.DeletedAt() == nil {
		t.Fatal("deleted group must be soft deleted")
	}
	if _, err := gs.GetGroup(ctx, uuid.NewV7()); !errors.Is(err, models.ErrUnknownGroup) {
		t.Fatalf("unknown group: %v", err)
	}
}

func TestBuildingAndClassroomServices(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	bs := NewBuildingService(e.f.tx, e.f.buildings)
	b, err := bs.CreateBuilding(ctx, "  Главный ")
	must(t, err)
	if b.Name() != "главный" {
		t.Fatalf("building name must be normalized: %q", b.Name())
	}
	b2, err := bs.CreateBuilding(ctx, "Второй")
	must(t, err)

	cs := NewClassroomService(e.f.tx, e.f.classrooms, e.f.buildings)
	if _, err := cs.CreateClassroom(ctx, "101", uuid.NewV7()); !errors.Is(err, models.ErrUnknownBuilding) {
		t.Fatalf("classroom in unknown building: %v", err)
	}
	c, err := cs.CreateClassroom(ctx, "101", b.ID())
	must(t, err)
	c2, err := cs.UpdateClassroom(ctx, c.ID(), "102", b2.ID())
	must(t, err)
	if c2.Name() != "102" || c2.BuildingID() != b2.ID() {
		t.Fatal("classroom update failed")
	}
	if _, err := cs.UpdateClassroom(ctx, c.ID(), "103", uuid.NewV7()); !errors.Is(err, models.ErrUnknownBuilding) {
		t.Fatalf("move classroom to unknown building: %v", err)
	}
	if _, err := cs.UpdateClassroom(ctx, uuid.NewV7(), "103", b.ID()); !errors.Is(err, models.ErrUnknownClassroom) {
		t.Fatalf("update unknown classroom: %v", err)
	}

	must(t, cs.DeleteClassroom(ctx, c.ID()))
	if list, _ := cs.GetClassrooms(ctx, false); len(list) != 0 {
		t.Fatal("deleted classroom must be hidden")
	}
	must(t, cs.RestoreClassroom(ctx, c.ID()))
	if list, _ := cs.GetClassrooms(ctx, false); len(list) != 1 {
		t.Fatal("restored classroom must be listed")
	}

	// откат правки возвращает аудиторию в прежний корпус
	history, err := cs.GetHistory(ctx, c.ID())
	must(t, err)
	if len(history) != 4 {
		t.Fatalf("classroom history: %d entries", len(history))
	}
	_, err = e.logSets.Revert(ctx, history[1].ID())
	must(t, err)
	got, err := cs.GetClassroom(ctx, c.ID())
	must(t, err)
	if got.Name() != "101" || got.BuildingID() != b.ID() {
		t.Fatal("revert of classroom update failed")
	}
}

func ptrTo[T any](v T) *T { return &v }

func TestRecord_UniqueKey(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	base := testRecordData(96)
	first, err := e.records.CreateRecord(ctx, e.yearID, base)
	must(t, err)

	// тот же ключ, другие студенты и часы
	same := models.NewRecordData(base.Term(), base.DisciplineID(), base.Groups(), base.WorkType(), base.LaborHours(),
		models.NewPlan(models.NewBudgetContract(1, 0), map[models.RecordType]int{models.RecordTypeLab: 48}, nil, nil, nil), nil)
	if _, err := e.records.CreateRecord(ctx, e.yearID, same); !errors.Is(err, models.ErrDuplicateRecordKey) {
		t.Fatalf("create with taken key: %v", err)
	}

	other := e.create(t, 10)
	if _, err := e.records.UpdateRecord(ctx, other.ID(), same); !errors.Is(err, models.ErrDuplicateRecordKey) {
		t.Fatalf("update to taken key: %v", err)
	}

	// удалённая запись ключ не освобождает
	_, err = e.records.DeleteRecord(ctx, first.ID())
	must(t, err)
	if _, err := e.records.CreateRecord(ctx, e.yearID, same); !errors.Is(err, models.ErrDuplicateRecordKey) {
		t.Fatalf("deleted record must keep its key: %v", err)
	}

	// правка своей записи без смены ключа разрешена
	if _, err := e.records.UpdateRecord(ctx, first.ID(), same); err != nil {
		t.Fatalf("update of own record: %v", err)
	}
}

// Откат ставит prev без проверок; если prev возвращает занятый ключ, unique-индекс отклоняет откат целиком
func TestRevert_IntoTakenKey(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	k1 := testRecordData(96)
	a, err := e.records.CreateRecord(ctx, e.yearID, k1)
	must(t, err)

	// A уходит из ключа k1, B занимает k1
	moved := models.NewRecordData(k1.Term(), k1.DisciplineID(), k1.Groups(), k1.WorkType(), 72, k1.Plan(), nil)
	_, err = e.records.UpdateRecord(ctx, a.ID(), moved)
	must(t, err)
	moveSet := e.yearLogSets(t)[1]
	b, err := e.records.CreateRecord(ctx, e.yearID, k1)
	must(t, err)

	sets := len(e.yearLogSets(t))
	if _, err := e.logSets.Revert(ctx, moveSet.ID()); !errors.Is(err, models.ErrDuplicateRecordKey) {
		t.Fatalf("revert into taken key: %v", err)
	}
	if len(e.yearLogSets(t)) != sets {
		t.Fatal("failed revert must not write a log set")
	}
	if e.hours(t, a.ID()) != 72 {
		t.Fatal("record must keep its key")
	}

	// ключ освободился: откат проходит
	_, err = e.records.UpdateRecord(ctx, b.ID(), testRecordData(1))
	must(t, err)
	_, err = e.logSets.Revert(ctx, moveSet.ID())
	must(t, err)
	if e.hours(t, a.ID()) != 96 {
		t.Fatal("revert must restore the key")
	}
}
