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
	logSets *LogSetService
}

// testDisciplineID дисциплина записей testRecordData, есть в каждом testEnv
var testDisciplineID = uuid.NewV7()

func newTestEnv() *testEnv {
	f := newFakes()
	f.disciplines.rows[testDisciplineID] = models.NewDisciplineData("Математика", nil)
	return &testEnv{
		f:      f,
		yearID: f.years.seed(2023),
		records: NewRecordService(f.tx, f.years, f.records, f.users, RecordRefs{
			Disciplines: f.disciplines, Groups: f.groups, Classrooms: f.classrooms,
		}),
		logSets: f.logSetService(),
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// testRecordData лекционная запись для тестов; hours задаёт её часы, по ним тесты различают состояния
func testRecordData(hours int) models.RecordData {
	return models.NewRecordData(models.TermFirst, testDisciplineID, nil, models.SubgroupTypeBoth, 10, models.RecordTypeLecture, hours, nil)
}

// lectureHours часы записи: метка состояния в тестах
func lectureHours(d models.RecordData) int {
	return d.Hours()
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
	return lectureHours(r.Data())
}

func TestRecord_CheckRefs(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	teacher := e.f.users.seedTeacher()
	withDiscipline := models.NewRecordData(models.TermFirst, uuid.NewV7(), nil, models.SubgroupTypeBoth, 10, models.RecordTypeLecture, 10, nil)
	withGroup := models.NewRecordData(models.TermFirst, testDisciplineID, []uuid.UUID{uuid.NewV7()}, models.SubgroupTypeBoth, 10, models.RecordTypeLecture, 10, nil)
	withClassroom := testRecordData(10)
	classroom := uuid.NewV7()
	withClassroom.SetClassroomID(&classroom)
	twice := testRecordData(10)
	twice.SetTeachers([]models.TeacherHours{models.NewTeacherHours(teacher, 5, false), models.NewTeacherHours(teacher, 5, false)})
	extra := testRecordData(10)
	extra.SetTeachers([]models.TeacherHours{models.NewTeacherHours(teacher, 5, false), models.NewTeacherHours(teacher, 5, true)})
	for name, tt := range map[string]struct {
		data models.RecordData
		want error
	}{
		"discipline":         {withDiscipline, models.ErrUnknownDiscipline},
		"group":              {withGroup, models.ErrUnknownGroup},
		"classroom":          {withClassroom, models.ErrUnknownClassroom},
		"teacher twice":      {twice, models.ErrBadRequest},
		"teacher with extra": {extra, nil},
	} {
		if _, err := e.records.CreateRecord(ctx, e.yearID, tt.data); !errors.Is(err, tt.want) {
			t.Errorf("%s: %v, want %v", name, err, tt.want)
		}
	}
	r := e.create(t, 10)
	if _, err := e.records.UpdateRecord(ctx, r.ID(), withGroup); !errors.Is(err, models.ErrUnknownGroup) {
		t.Errorf("update: %v", err)
	}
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
	if got.DeletedAt() == nil || lectureHours(got.Data()) != 30 {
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
	if prev, _ := h[1].Prev(); lectureHours(prev) != 10 || lectureHours(h[1].New()) != 20 {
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
	if got.DeletedAt() == nil || lectureHours(got.Data()) != 20 {
		t.Fatal("reverted creation must soft delete the current state")
	}
	_, err = e.logSets.Revert(ctx, rev.ID())
	must(t, err)
	got, _ = e.records.GetRecord(ctx, r.ID())
	if got.DeletedAt() != nil || lectureHours(got.Data()) != 20 {
		t.Fatal("redo must restore the record")
	}
}

// withTeachers данные записи r с назначениями teachers и пометкой flagged
func withTeachers(r *models.Record, flagged bool, teachers ...models.TeacherHours) models.RecordData {
	d := r.Data()
	d.SetTeachers(teachers)
	d.SetFlagged(flagged)
	return d
}

func TestRecord_TeachersBatchRevert(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	r1 := e.create(t, 10)
	r2 := e.create(t, 20)
	teacher := e.f.users.seedTeacher()

	// назначения на удалённой записи и часы больше часов записи разрешены
	_, err := e.records.DeleteRecord(ctx, r2.ID())
	must(t, err)
	r2, err = e.records.GetRecord(ctx, r2.ID())
	must(t, err)
	got, err := e.records.UpdateRecord(ctx, r2.ID(), withTeachers(r2, true, models.NewTeacherHours(teacher, 999, false)))
	must(t, err)
	if got.DistributedHours() != 999 || !got.IsFlagged() || got.DeletedAt() == nil {
		t.Fatal("teachers not saved")
	}

	before := len(e.yearLogSets(t))
	batch, err := e.records.BatchEdit(ctx, RecordBatch{
		RecordIDs:     []uuid.UUID{r1.ID(), r2.ID(), r1.ID()},
		AssignTeacher: &teacher,
	})
	must(t, err)
	if len(e.yearLogSets(t)) != before+1 || batch.Kind() != models.LogSetKindBatchEdit {
		t.Fatal("batch must be one log set")
	}
	// назначение берёт все часы записи и заменяет прежние назначения
	want1 := []models.TeacherHours{models.NewTeacherHours(teacher, 10, false)}
	if got, _ := e.records.GetRecord(ctx, r1.ID()); !slices.Equal(got.Teachers(), want1) {
		t.Fatalf("assign by record hours: %+v", got.Teachers())
	}
	if got, _ := e.records.GetRecord(ctx, r2.ID()); got.DistributedHours() != 20 || !got.IsFlagged() {
		t.Fatalf("assign must replace teachers and keep the flag: %+v", got.Teachers())
	}

	// откат батча возвращает прежние назначения
	_, err = e.logSets.Revert(ctx, batch.ID())
	must(t, err)
	if got, _ := e.records.GetRecord(ctx, r1.ID()); len(got.Teachers()) != 0 || got.IsFlagged() {
		t.Fatal("revert must leave r1 without teachers")
	}
	if got, _ := e.records.GetRecord(ctx, r2.ID()); got.DistributedHours() != 999 {
		t.Fatalf("revert must restore prev: %+v", got.Teachers())
	}

	n := len(e.yearLogSets(t))
	noop, err := e.records.BatchEdit(ctx, RecordBatch{RecordIDs: []uuid.UUID{r1.ID()}, ClearTeachers: true})
	if err != nil || noop != nil || len(e.yearLogSets(t)) != n {
		t.Fatal("no-op batch must not write a log set")
	}
	if _, err := e.records.BatchEdit(ctx, RecordBatch{}); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("empty batch: %v", err)
	}
	flag := true
	if _, err := e.records.BatchEdit(ctx, RecordBatch{RecordIDs: []uuid.UUID{r1.ID()}, SetFlagged: &flag}); err != nil {
		t.Fatal(err)
	}
	if got, _ := e.records.GetRecord(ctx, r1.ID()); !got.IsFlagged() {
		t.Fatal("batch must set the flag")
	}

	// несуществующий преподаватель - ErrTeacherNotFound, ничего не пишется
	unknown := uuid.NewV7()
	n = len(e.yearLogSets(t))
	if _, err := e.records.UpdateRecord(ctx, r1.ID(), withTeachers(r1, false, models.NewTeacherHours(unknown, 1, false))); !errors.Is(err, models.ErrTeacherNotFound) {
		t.Fatalf("update with unknown teacher: %v", err)
	}
	if _, err := e.records.CreateRecord(ctx, e.yearID, withTeachers(r1, false, models.NewTeacherHours(unknown, 1, false))); !errors.Is(err, models.ErrTeacherNotFound) {
		t.Fatalf("create with unknown teacher: %v", err)
	}
	if _, err := e.records.BatchEdit(ctx, RecordBatch{RecordIDs: []uuid.UUID{r1.ID()}, AssignTeacher: &unknown}); !errors.Is(err, models.ErrTeacherNotFound) {
		t.Fatalf("batch with unknown teacher: %v", err)
	}
	// пользователь не преподаватель - тоже ErrTeacherNotFound
	dispatcher := e.f.users.seed(models.UserRoleDispatcher)
	if _, err := e.records.UpdateRecord(ctx, r1.ID(), withTeachers(r1, false, models.NewTeacherHours(dispatcher, 1, false))); !errors.Is(err, models.ErrTeacherNotFound) {
		t.Fatalf("update with a dispatcher: %v", err)
	}
	if _, err := e.records.BatchEdit(ctx, RecordBatch{RecordIDs: []uuid.UUID{r1.ID()}, AssignTeacher: &dispatcher}); !errors.Is(err, models.ErrTeacherNotFound) {
		t.Fatalf("batch with a dispatcher: %v", err)
	}
	if len(e.yearLogSets(t)) != n {
		t.Fatal("unknown teacher must not write a log set")
	}

	// удалённый преподаватель разрешён
	must(t, e.users().DeleteUser(ctx, teacher))
	if _, err := e.records.UpdateRecord(ctx, r1.ID(), withTeachers(r1, false, models.NewTeacherHours(teacher, 1, true))); err != nil {
		t.Fatalf("deleted teacher must be allowed: %v", err)
	}
}

// importFile имитирует импорт: факультет в LogSet справочников без года, файл и запись в LogSet импорта
func (e *testEnv) importFile(t *testing.T) (file *models.FileImport, faculty *models.Faculty, record *models.Record) {
	t.Helper()
	file = models.NewFileImport(uuid.NewV7(), e.yearID, models.NewFileImportData("chess.xlsm", "hash", false, nil))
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
	if got.DeletedAt() == nil || lectureHours(got.Data()) != 20 || fi.DeletedAt() == nil {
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
	if res.Kind() != models.LogSetKindFileRestore || got.DeletedAt() != nil || lectureHours(got.Data()) != 20 || fi.DeletedAt() != nil {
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
	us := e.users()
	dep := e.f.departments.seed()
	if _, err := us.CreateUser(ctx, teacherData("", "Иванов", uuid.NewV7(), models.WageFull), ""); !errors.Is(err, models.ErrUnknownDepartment) {
		t.Fatalf("create with unknown department: %v", err)
	}
	teacher, err := us.CreateUser(ctx, teacherData("", " Иванов  И. ", dep, models.WageFull), "")
	must(t, err)
	if teacher.Name() != "Иванов И." || teacher.Login() != "ivanov.i" || teacher.HasPassword() {
		t.Fatalf("created teacher: %q %q", teacher.Name(), teacher.Login())
	}
	if _, err := us.UpdateUser(ctx, teacher.ID(), teacherData("ivanov.i", "петров", uuid.NewV7(), models.WageHalf)); !errors.Is(err, models.ErrUnknownDepartment) {
		t.Fatalf("update with unknown department: %v", err)
	}
	_, err = us.UpdateUser(ctx, teacher.ID(), teacherData("ivanov.i", "петров", dep, models.WageHalf))
	must(t, err)
	must(t, us.DeleteUser(ctx, teacher.ID()))
	if err := us.DeleteUser(ctx, teacher.ID()); !errors.Is(err, models.ErrBadRequest) {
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
	got, _ := us.GetUser(ctx, teacher.ID())
	if got.Name() != "Иванов И." || *got.Wage() != models.WageFull || got.DeletedAt() != nil {
		t.Fatalf("revert must put prev: %+v", got.Data())
	}
	h, _ := us.GetHistory(ctx, teacher.ID())
	if len(h) != 4 || h[3].Kind() != models.LogSetKindRevert {
		t.Fatalf("history: %d", len(h))
	}

	ys := NewYearService(e.f.tx, e.f.years)
	year, err := ys.CreateYear(ctx, 2024, 1, 2, 3, 4, 5)
	must(t, err)
	sets, err := e.logSets.GetLogSets(ctx, ptrTo(year.ID()))
	must(t, err)
	if len(sets) != 0 {
		t.Fatal("year creation must not belong to the year: log_set.year_id FK is checked before the year exists")
	}
	_, err = ys.UpdateYear(ctx, year.ID(), 2, 3, 4, 5, 6)
	must(t, err)
	sets, err = e.logSets.GetLogSets(ctx, ptrTo(year.ID()))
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
	_, err = ds.RestoreDepartment(ctx, d.ID())
	must(t, err)
	if list, _ := ds.GetDepartments(ctx, false); len(list) != 1 {
		t.Fatal("restored department must be listed")
	}

	gs := NewGroupService(e.f.tx, e.f.groups, e.f.faculties, e.f.specializations, e.f.departments)
	spec := uuid.NewV7()
	e.f.specializations.rows[spec] = models.NewSpecializationData("ИИС", nil)
	if _, err := gs.CreatePostgraduateGroup(ctx, uuid.NewV7(), d.ID(), "снр", 2021); !errors.Is(err, models.ErrUnknownSpecialization) {
		t.Fatalf("unknown specialization: %v", err)
	}
	if _, err := gs.CreatePostgraduateGroup(ctx, spec, uuid.NewV7(), "снр", 2021); !errors.Is(err, models.ErrUnknownDepartment) {
		t.Fatalf("unknown department: %v", err)
	}
	if _, err := gs.CreateStudentGroup(ctx, uuid.NewV7(), spec, 2021, 1, models.GroupTypeBachelor); !errors.Is(err, models.ErrUnknownFaculty) {
		t.Fatalf("unknown faculty: %v", err)
	}
	g, err := gs.CreatePostgraduateGroup(ctx, spec, d.ID(), "снр", 2021)
	must(t, err)
	g2, err := gs.UpdatePostgraduateGroup(ctx, g.ID(), g.SpecializationID(), d.ID(), "снр2", 2022)
	must(t, err)
	if p, ok := g2.Postgraduate(); !ok || p.Snr() != "снр2" {
		t.Fatal("update failed")
	}
	if _, err := gs.UpdateStudentGroup(ctx, g.ID(), uuid.NewV7(), spec, 2021, 1, models.GroupTypeBachelor); !errors.Is(err, models.ErrUnknownFaculty) {
		t.Fatalf("update to unknown faculty: %v", err)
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
	b, err := bs.CreateBuilding(ctx, "  Главный   корпус ")
	must(t, err)
	if b.Name() != "Главный корпус" {
		t.Fatalf("building name must be trimmed with case kept: %q", b.Name())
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
	_, err = cs.RestoreClassroom(ctx, c.ID())
	must(t, err)
	if list, _ := cs.GetClassrooms(ctx, false); len(list) != 1 {
		t.Fatal("restored classroom must be listed")
	}

	// откат правки возвращает аудиторию в прежний корпус
	history, err := cs.GetHistory(ctx, c.ID())
	must(t, err)
	if len(history) != 4 {
		t.Fatalf("classroom history: %d entries", len(history))
	}
	_, err = e.logSets.Revert(ctx, history[1].LogSet.ID())
	must(t, err)
	got, err := cs.GetClassroom(ctx, c.ID())
	must(t, err)
	if got.Name() != "101" || got.BuildingID() != b.ID() {
		t.Fatal("revert of classroom update failed")
	}
}

func ptrTo[T any](v T) *T { return &v }
