package usecases

// In-memory фейки репозиториев. fakeTable[D] ведёт себя как таблица состояния с триггером: каждая
// запись пишет Log в текущий LogSet из ctx, запись вне LogSet и повторная запись сущности в одном
// LogSet - ошибка (см. Transactor.WithLogSet). Недостающие методы фейков объявляйте в своих _test.go

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

var fakeActorID = uuid.NewV7()

func compareUUID(a, b uuid.UUID) int {
	return bytes.Compare(a[:], b[:])
}

func sortByID[T interface{ ID() uuid.UUID }](items []T) []T {
	slices.SortFunc(items, func(a, b T) int { return compareUUID(a.ID(), b.ID()) })
	return items
}

// txRepo репозиторий, состояние которого откатывается вместе с транзакцией
type txRepo interface {
	// snapshot запоминает состояние и возвращает функцию его восстановления
	snapshot() func()
}

// --- Операции ---

type logSetKey struct{}

type fakeLogSetRepo struct {
	sets map[uuid.UUID]models.LogSet
	// changes число логов операции во всех таблицах; ставит newFakes
	changes func(logSetID uuid.UUID) int
}

func newFakeLogSetRepo() *fakeLogSetRepo {
	return &fakeLogSetRepo{sets: map[uuid.UUID]models.LogSet{}}
}

func (f *fakeLogSetRepo) snapshot() func() {
	saved := maps.Clone(f.sets)
	return func() { f.sets = saved }
}

func (f *fakeLogSetRepo) GetLogSet(_ context.Context, id uuid.UUID) (*models.LogSet, error) {
	ls, ok := f.sets[id]
	if !ok {
		return nil, models.ErrUnknownLogSet
	}
	return &ls, nil
}

func (f *fakeLogSetRepo) GetLogSetsByYear(_ context.Context, yearID *uuid.UUID) ([]models.LogSetFeedItem, error) {
	var res []models.LogSetFeedItem
	for _, ls := range f.sets {
		y := ls.YearID()
		if (y == nil && yearID == nil) || (y != nil && yearID != nil && *y == *yearID) {
			res = append(res, models.NewLogSetFeedItem(ls, f.changes(ls.ID())))
		}
	}
	res = sortByID(res)
	slices.Reverse(res)
	return res, nil
}

// logCountIn число логов операции logSetID в таблице
func logCountIn[D any](t *fakeTable[D], logSetID uuid.UUID) int {
	var n int
	for _, l := range t.logs {
		if l.LogSetID() == logSetID {
			n++
		}
	}
	return n
}

// --- Транзакции ---

// fakeTransactor выполняет fn и при ошибке восстанавливает состояние всех repos
type fakeTransactor struct {
	calls   int
	logSets *fakeLogSetRepo
	repos   []txRepo
}

func (f *fakeTransactor) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	f.calls++
	restores := make([]func(), 0, len(f.repos))
	for _, r := range f.repos {
		restores = append(restores, r.snapshot())
	}
	if err := fn(ctx); err != nil {
		for _, restore := range restores {
			restore()
		}
		return err
	}
	return nil
}

func (f *fakeTransactor) WithLogSet(ctx context.Context, logSet *models.LogSet, fn func(ctx context.Context) error) (*models.LogSet, error) {
	saved := models.NewLogSet(logSet.ID(), fakeActorID, logSet.Kind(), logSet.YearID(), logSet.RevertsLogSetID())
	err := f.WithTx(ctx, func(ctx context.Context) error {
		if _, ok := f.logSets.sets[saved.ID()]; ok {
			return fmt.Errorf("fake: log set %v already exists", saved.ID())
		}
		f.logSets.sets[saved.ID()] = *saved
		return fn(context.WithValue(ctx, logSetKey{}, saved.ID()))
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

// --- Таблица состояния с триггером ---

type fakeTable[D any] struct {
	sets     *fakeLogSetRepo
	notFound error
	// upsert: SetStates создаёт отсутствующие сущности (распределение)
	upsert bool
	rows   map[uuid.UUID]D
	logs   []models.Log[D]
}

func newFakeTable[D any](sets *fakeLogSetRepo, notFound error) *fakeTable[D] {
	return &fakeTable[D]{sets: sets, notFound: notFound, rows: map[uuid.UUID]D{}}
}

func (t *fakeTable[D]) snapshot() func() {
	rows, logs := maps.Clone(t.rows), slices.Clone(t.logs)
	return func() { t.rows, t.logs = rows, logs }
}

// write запись в таблицу и лог, как делает триггер
func (t *fakeTable[D]) write(ctx context.Context, id uuid.UUID, d D) error {
	logSetID, ok := ctx.Value(logSetKey{}).(uuid.UUID)
	if !ok {
		return fmt.Errorf("fake: write of %v outside of a log set", id)
	}
	for _, l := range t.logs {
		if l.LogSetID() == logSetID && l.EntityID() == id {
			return fmt.Errorf("fake: %v written twice in log set %v", id, logSetID)
		}
	}
	var prev *D
	if old, ok := t.rows[id]; ok {
		prev = &old
	}
	t.rows[id] = d
	t.logs = append(t.logs, models.NewLog(logSetID, id, prev, d))
	return nil
}

func (t *fakeTable[D]) insert(ctx context.Context, id uuid.UUID, d D) error {
	if _, ok := t.rows[id]; ok {
		return fmt.Errorf("fake: %v already exists", id)
	}
	return t.write(ctx, id, d)
}

func (t *fakeTable[D]) get(id uuid.UUID) (D, error) {
	d, ok := t.rows[id]
	if !ok {
		return d, t.notFound
	}
	return d, nil
}

func (t *fakeTable[D]) GetLogsByLogSet(_ context.Context, logSetID uuid.UUID) ([]models.Log[D], error) {
	var res []models.Log[D]
	for _, l := range t.logs {
		if l.LogSetID() == logSetID {
			res = append(res, l)
		}
	}
	return res, nil
}

func (t *fakeTable[D]) GetEntityLogs(_ context.Context, entityID uuid.UUID) ([]models.LogEntry[D], error) {
	var res []models.LogEntry[D]
	for _, l := range t.logs {
		if l.EntityID() == entityID {
			res = append(res, models.NewLogEntry(t.sets.sets[l.LogSetID()], l))
		}
	}
	slices.SortFunc(res, func(a, b models.LogEntry[D]) int { return compareUUID(a.LogSetID(), b.LogSetID()) })
	return res, nil
}

func (t *fakeTable[D]) GetStates(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]D, error) {
	res := make(map[uuid.UUID]D, len(ids))
	for _, id := range ids {
		if d, ok := t.rows[id]; ok {
			res[id] = d
		}
	}
	return res, nil
}

func (t *fakeTable[D]) SetStates(ctx context.Context, states map[uuid.UUID]D) error {
	for id := range states {
		if _, ok := t.rows[id]; !ok && !t.upsert {
			return fmt.Errorf("fake: %w: %v", t.notFound, id)
		}
	}
	for id, d := range states {
		if err := t.write(ctx, id, d); err != nil {
			return err
		}
	}
	return nil
}

// --- Годы ---

type yearRepoStub struct{ YearRepository }

type fakeYearRepo struct {
	yearRepoStub
	*fakeTable[models.YearData]
}

func (f *fakeYearRepo) InsertYear(ctx context.Context, y *models.Year) error {
	return f.insert(ctx, y.ID(), y.Data())
}

func (f *fakeYearRepo) GetYear(_ context.Context, id uuid.UUID) (*models.Year, error) {
	d, err := f.get(id)
	if err != nil {
		return nil, err
	}
	return models.NewYear(id, d), nil
}

// seed год без лога: фикстура теста
func (f *fakeYearRepo) seed(name int) uuid.UUID {
	id := uuid.NewV7()
	f.rows[id] = models.NewYearData(name, 0, 0, 0, 0, 0, nil)
	return id
}

// --- Справочники ---

type teacherRepoStub struct{ TeacherRepository }

type fakeTeacherRepo struct {
	teacherRepoStub
	*fakeTable[models.TeacherData]
}

func (f *fakeTeacherRepo) InsertTeacher(ctx context.Context, t *models.Teacher) error {
	return f.insert(ctx, t.ID(), t.Data())
}

func (f *fakeTeacherRepo) GetTeachersByIDs(_ context.Context, ids []uuid.UUID, _ bool) ([]models.Teacher, error) {
	var res []models.Teacher
	for _, id := range ids {
		if d, ok := f.rows[id]; ok {
			res = append(res, *models.NewTeacher(id, d))
		}
	}
	return res, nil
}

// seed преподаватель без LogSet, как будто он уже был
func (f *fakeTeacherRepo) seed() uuid.UUID {
	id := uuid.NewV7()
	f.rows[id] = models.NewTeacherData("преподаватель", models.TeacherJobAssistant, models.WageFull, nil)
	return id
}

func (f *fakeTeacherRepo) GetTeacher(_ context.Context, id uuid.UUID) (*models.Teacher, error) {
	d, err := f.get(id)
	if err != nil {
		return nil, err
	}
	return models.NewTeacher(id, d), nil
}

type departmentRepoStub struct{ DepartmentRepository }

type fakeDepartmentRepo struct {
	departmentRepoStub
	*fakeTable[models.DepartmentData]
}

func (f *fakeDepartmentRepo) InsertDepartment(ctx context.Context, d *models.Department) error {
	return f.insert(ctx, d.ID(), d.Data())
}

func (f *fakeDepartmentRepo) GetDepartment(_ context.Context, id uuid.UUID) (*models.Department, error) {
	d, err := f.get(id)
	if err != nil {
		return nil, err
	}
	return models.NewDepartment(id, d), nil
}

func (f *fakeDepartmentRepo) GetDepartments(_ context.Context, showDeleted bool) ([]models.Department, error) {
	var res []models.Department
	for id, d := range f.rows {
		if showDeleted || d.DeletedAt() == nil {
			res = append(res, *models.NewDepartment(id, d))
		}
	}
	return sortByID(res), nil
}

type buildingRepoStub struct{ BuildingRepository }

type fakeBuildingRepo struct {
	buildingRepoStub
	*fakeTable[models.BuildingData]
}

func (f *fakeBuildingRepo) InsertBuilding(ctx context.Context, b *models.Building) error {
	return f.insert(ctx, b.ID(), b.Data())
}

func (f *fakeBuildingRepo) GetBuilding(_ context.Context, id uuid.UUID) (*models.Building, error) {
	d, err := f.get(id)
	if err != nil {
		return nil, err
	}
	return models.NewBuilding(id, d), nil
}

type classroomRepoStub struct{ ClassroomRepository }

type fakeClassroomRepo struct {
	classroomRepoStub
	*fakeTable[models.ClassroomData]
}

func (f *fakeClassroomRepo) InsertClassroom(ctx context.Context, c *models.Classroom) error {
	return f.insert(ctx, c.ID(), c.Data())
}

func (f *fakeClassroomRepo) GetClassroom(_ context.Context, id uuid.UUID) (*models.Classroom, error) {
	d, err := f.get(id)
	if err != nil {
		return nil, err
	}
	return models.NewClassroom(id, d), nil
}

func (f *fakeClassroomRepo) GetClassrooms(_ context.Context, showDeleted bool) ([]models.Classroom, error) {
	var res []models.Classroom
	for id, d := range f.rows {
		if showDeleted || d.DeletedAt() == nil {
			res = append(res, *models.NewClassroom(id, d))
		}
	}
	return sortByID(res), nil
}

type groupRepoStub struct{ GroupRepository }

type fakeGroupRepo struct {
	groupRepoStub
	*fakeTable[models.GroupData]
}

func (f *fakeGroupRepo) InsertGroup(ctx context.Context, g *models.Group) error {
	return f.insert(ctx, g.ID(), g.Data())
}

func (f *fakeGroupRepo) GetGroup(_ context.Context, id uuid.UUID) (*models.Group, error) {
	d, err := f.get(id)
	if err != nil {
		return nil, err
	}
	return models.NewGroup(id, d), nil
}

type facultyRepoStub struct{ FacultyRepository }

type fakeFacultyRepo struct {
	facultyRepoStub
	*fakeTable[models.FacultyData]
}

func (f *fakeFacultyRepo) InsertFaculty(ctx context.Context, fc *models.Faculty) error {
	return f.insert(ctx, fc.ID(), fc.Data())
}

// --- Файлы импорта ---

type fileImportRepoStub struct{ FileImportRepository }

type fakeFileImportRepo struct {
	fileImportRepoStub
	*fakeTable[models.FileImportData]
	years map[uuid.UUID]uuid.UUID
}

func (f *fakeFileImportRepo) snapshot() func() {
	restore, years := f.fakeTable.snapshot(), maps.Clone(f.years)
	return func() { restore(); f.years = years }
}

func (f *fakeFileImportRepo) InsertFileImport(ctx context.Context, fi *models.FileImport) error {
	if err := f.insert(ctx, fi.ID(), fi.Data()); err != nil {
		return err
	}
	f.years[fi.ID()] = fi.YearID()
	return nil
}

func (f *fakeFileImportRepo) GetFileImport(_ context.Context, id uuid.UUID) (*models.FileImport, error) {
	d, err := f.get(id)
	if err != nil {
		return nil, err
	}
	return models.NewFileImport(id, f.years[id], d), nil
}

// --- Записи ---

type recordsRepoStub struct{ RecordsRepository }

type fakeRecordsRepo struct {
	recordsRepoStub
	*fakeTable[models.RecordData]
	years map[uuid.UUID]uuid.UUID
}

func (f *fakeRecordsRepo) snapshot() func() {
	restore, years := f.fakeTable.snapshot(), maps.Clone(f.years)
	return func() { restore(); f.years = years }
}

func (f *fakeRecordsRepo) GetRecordsByYear(_ context.Context, yearID uuid.UUID, showDeleted bool) ([]models.Record, error) {
	var res []models.Record
	for id, d := range f.rows {
		if f.years[id] == yearID && (showDeleted || d.DeletedAt() == nil) {
			res = append(res, *models.NewRecord(id, yearID, d))
		}
	}
	return sortByID(res), nil
}

func (f *fakeRecordsRepo) GetRecord(_ context.Context, id uuid.UUID) (*models.Record, error) {
	d, err := f.get(id)
	if err != nil {
		return nil, err
	}
	return models.NewRecord(id, f.years[id], d), nil
}

func (f *fakeRecordsRepo) InsertRecords(ctx context.Context, records []*models.Record) error {
	changed := make(map[uuid.UUID]models.RecordData, len(records))
	years := maps.Clone(f.years)
	for _, r := range records {
		changed[r.ID()] = r.Data()
		years[r.ID()] = r.YearID()
	}
	if err := f.checkKeys(changed, years); err != nil {
		return err
	}
	for _, r := range records {
		if err := f.insert(ctx, r.ID(), r.Data()); err != nil {
			return err
		}
		f.years[r.ID()] = r.YearID()
	}
	return nil
}

// SetStates как у таблицы, но с unique-индексом ключа записи
func (f *fakeRecordsRepo) SetStates(ctx context.Context, states map[uuid.UUID]models.RecordData) error {
	if err := f.checkKeys(states, f.years); err != nil {
		return err
	}
	return f.fakeTable.SetStates(ctx, states)
}

// checkKeys unique-индекс (год, ключ записи) после записи changed, как в БД
func (f *fakeRecordsRepo) checkKeys(changed map[uuid.UUID]models.RecordData, years map[uuid.UUID]uuid.UUID) error {
	type yearKey struct {
		year uuid.UUID
		key  models.RecordKey
	}
	owners := map[yearKey]uuid.UUID{}
	rows := maps.Clone(f.rows)
	maps.Copy(rows, changed)
	for id, d := range rows {
		k := yearKey{years[id], d.Key()}
		if other, ok := owners[k]; ok {
			return fmt.Errorf("fake: %w: records %v and %v", models.ErrDuplicateRecordKey, id, other)
		}
		owners[k] = id
	}
	return nil
}

// --- Распределение ---

type distributionRepoStub struct{ DistributionRepository }

type fakeDistributionRepo struct {
	distributionRepoStub
	*fakeTable[models.DistributionData]
	records *fakeRecordsRepo
}

func (f *fakeDistributionRepo) GetDistribution(_ context.Context, recordID uuid.UUID) (*models.Distribution, error) {
	return models.NewDistribution(recordID, f.rows[recordID]), nil
}

func (f *fakeDistributionRepo) SetStates(ctx context.Context, states map[uuid.UUID]models.DistributionData) error {
	for id := range states {
		if _, ok := f.records.rows[id]; !ok {
			return fmt.Errorf("fake: %w: %v", models.ErrUnknownRecord, id)
		}
	}
	return f.fakeTable.SetStates(ctx, states)
}

// --- Набор фейков ---

// fakes все фейки, связанные одной транзакцией
type fakes struct {
	tx              *fakeTransactor
	logSets         *fakeLogSetRepo
	years           *fakeYearRepo
	faculties       *fakeFacultyRepo
	departments     *fakeDepartmentRepo
	buildings       *fakeBuildingRepo
	classrooms      *fakeClassroomRepo
	disciplines     *fakeTable[models.DisciplineData]
	specializations *fakeTable[models.SpecializationData]
	groups          *fakeGroupRepo
	teachers        *fakeTeacherRepo
	users           *fakeTable[models.UserData]
	records         *fakeRecordsRepo
	distributions   *fakeDistributionRepo
	fileImports     *fakeFileImportRepo
	fileExports     *fakeTable[models.FileExportData]
	fileReports     *fakeTable[models.FileReportData]
}

func newFakes() *fakes {
	sets := newFakeLogSetRepo()
	records := &fakeRecordsRepo{fakeTable: newFakeTable[models.RecordData](sets, models.ErrUnknownRecord), years: map[uuid.UUID]uuid.UUID{}}
	distributions := &fakeDistributionRepo{fakeTable: newFakeTable[models.DistributionData](sets, models.ErrUnknownRecord), records: records}
	distributions.upsert = true
	f := &fakes{
		logSets:         sets,
		years:           &fakeYearRepo{fakeTable: newFakeTable[models.YearData](sets, models.ErrUnknownYear)},
		faculties:       &fakeFacultyRepo{fakeTable: newFakeTable[models.FacultyData](sets, models.ErrUnknownFaculty)},
		departments:     &fakeDepartmentRepo{fakeTable: newFakeTable[models.DepartmentData](sets, models.ErrUnknownDepartment)},
		buildings:       &fakeBuildingRepo{fakeTable: newFakeTable[models.BuildingData](sets, models.ErrUnknownBuilding)},
		classrooms:      &fakeClassroomRepo{fakeTable: newFakeTable[models.ClassroomData](sets, models.ErrUnknownClassroom)},
		disciplines:     newFakeTable[models.DisciplineData](sets, models.ErrUnknownDiscipline),
		specializations: newFakeTable[models.SpecializationData](sets, models.ErrUnknownSpecialization),
		groups:          &fakeGroupRepo{fakeTable: newFakeTable[models.GroupData](sets, models.ErrUnknownGroup)},
		teachers:        &fakeTeacherRepo{fakeTable: newFakeTable[models.TeacherData](sets, models.ErrTeacherNotFound)},
		users:           newFakeTable[models.UserData](sets, models.ErrUnknownUser),
		records:         records,
		distributions:   distributions,
		fileImports:     &fakeFileImportRepo{fakeTable: newFakeTable[models.FileImportData](sets, models.ErrFileNotFound), years: map[uuid.UUID]uuid.UUID{}},
		fileExports:     newFakeTable[models.FileExportData](sets, models.ErrFileNotFound),
		fileReports:     newFakeTable[models.FileReportData](sets, models.ErrFileNotFound),
	}
	sets.changes = func(id uuid.UUID) int {
		return logCountIn(f.years.fakeTable, id) + logCountIn(f.faculties.fakeTable, id) +
			logCountIn(f.departments.fakeTable, id) + logCountIn(f.disciplines, id) +
			logCountIn(f.specializations, id) + logCountIn(f.groups.fakeTable, id) +
			logCountIn(f.teachers.fakeTable, id) + logCountIn(f.users, id) +
			logCountIn(f.records.fakeTable, id) + logCountIn(f.distributions.fakeTable, id) +
			logCountIn(f.fileImports.fakeTable, id) + logCountIn(f.fileExports, id) +
			logCountIn(f.fileReports, id) + logCountIn(f.buildings.fakeTable, id) +
			logCountIn(f.classrooms.fakeTable, id)
	}
	f.tx = &fakeTransactor{logSets: sets, repos: []txRepo{
		sets, f.years, f.faculties, f.departments, f.disciplines, f.specializations, f.groups, f.teachers,
		f.users, f.records, f.distributions, f.fileImports, f.fileExports, f.fileReports, f.buildings, f.classrooms,
	}}
	return f
}

func (f *fakes) logSetService() *LogSetService {
	return NewLogSetService(f.tx, f.logSets, LogStores{
		Faculties:       f.faculties,
		Departments:     f.departments,
		Buildings:       f.buildings,
		Classrooms:      f.classrooms,
		Disciplines:     f.disciplines,
		Specializations: f.specializations,
		Groups:          f.groups,
		Teachers:        f.teachers,
		Years:           f.years,
		Users:           f.users,
		Records:         f.records,
		Distributions:   f.distributions,
		FileImports:     f.fileImports,
		FileExports:     f.fileExports,
		FileReports:     f.fileReports,
	})
}

// --- Проверка самих фейков ---

func TestFakes_TriggerSemantics(t *testing.T) {
	f := newFakes()
	ctx := context.Background()
	yearID := f.years.seed(2023)
	record := models.NewRecord(uuid.NewV7(), yearID, testRecordData(10))

	if err := f.records.InsertRecords(ctx, []*models.Record{record}); err == nil {
		t.Fatal("write outside of a log set must fail")
	}

	errBoom := errors.New("boom")
	_, err := inLogSet(ctx, f.tx, models.LogSetKindCreate, &yearID, func(ctx context.Context) error {
		if err := f.records.InsertRecords(ctx, []*models.Record{record}); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) || len(f.records.rows) != 0 || len(f.records.logs) != 0 || len(f.logSets.sets) != 0 {
		t.Fatalf("transaction must roll back: err=%v", err)
	}

	_, err = inLogSet(ctx, f.tx, models.LogSetKindCreate, &yearID, func(ctx context.Context) error {
		if err := f.records.InsertRecords(ctx, []*models.Record{record}); err != nil {
			return err
		}
		return f.records.SetStates(ctx, map[uuid.UUID]models.RecordData{record.ID(): testRecordData(20)})
	})
	if err == nil {
		t.Fatal("second write of one entity in a log set must fail")
	}
}
