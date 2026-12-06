package usecases

// In-memory фейки репозиториев. fakeTable[D] ведёт себя как таблица состояния с триггером: каждая
// запись пишет Log в текущий LogSet из ctx, запись вне LogSet - ошибка (см. Transactor.WithLogSet).
// Повторная запись сущности в одном LogSet добавляет ещё один Log, а в БД лог сущности в LogSet один.
// Недостающие методы фейков объявляйте в своих _test.go

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

var fakeActorID = uuid.NewV7()

// errFakeEmptyLogSet откатывает пустой LogSet, как WithLogSet в БД
var errFakeEmptyLogSet = errors.New("fake: empty log set")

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
		if err := fn(context.WithValue(ctx, logSetKey{}, saved.ID())); err != nil {
			delete(f.logSets.sets, saved.ID())
			return err
		}
		if f.logSets.changes(saved.ID()) == 0 {
			delete(f.logSets.sets, saved.ID())
			return errFakeEmptyLogSet
		}
		return nil
	})
	if errors.Is(err, errFakeEmptyLogSet) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return saved, nil
}

// --- Таблица состояния с триггером ---

type fakeTable[D any] struct {
	sets     *fakeLogSetRepo
	notFound error
	rows     map[uuid.UUID]D
	logs     []models.Log[D]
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
	var prev *D
	if old, ok := t.rows[id]; ok {
		prev = &old
	}
	t.rows[id] = d
	t.logs = append(t.logs, models.NewLog(uuid.NewV7(), logSetID, id, prev, d))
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
		if _, ok := t.rows[id]; !ok {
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

type userRepoStub struct{ UserRepository }

// fakeUserRepo пользователи: login и имя (без учёта регистра) уникальны среди всех, как уникальные индексы
type fakeUserRepo struct {
	userRepoStub
	*fakeTable[models.UserData]
	hashes map[uuid.UUID]string
}

func (f *fakeUserRepo) snapshot() func() {
	restore, hashes := f.fakeTable.snapshot(), maps.Clone(f.hashes)
	return func() { restore(); f.hashes = hashes }
}

func (f *fakeUserRepo) loginTaken(id uuid.UUID, login string) bool {
	for other, d := range f.rows {
		if other != id && d.Login() == login {
			return true
		}
	}
	return false
}

func (f *fakeUserRepo) nameTaken(id uuid.UUID, name string) bool {
	for other, d := range f.rows {
		if other != id && strings.EqualFold(d.Name(), name) {
			return true
		}
	}
	return false
}

func (f *fakeUserRepo) InsertUser(ctx context.Context, u *models.User) error {
	if f.loginTaken(u.ID(), u.Login()) {
		return models.ErrDuplicateLogin
	}
	if f.nameTaken(u.ID(), u.Name()) {
		return models.ErrDuplicateName
	}
	if err := f.insert(ctx, u.ID(), u.Data()); err != nil {
		return err
	}
	f.hashes[u.ID()] = u.PasswordHash()
	return nil
}

func (f *fakeUserRepo) SetStates(ctx context.Context, states map[uuid.UUID]models.UserData) error {
	for id, d := range states {
		if f.loginTaken(id, d.Login()) {
			return models.ErrDuplicateLogin
		}
		if f.nameTaken(id, d.Name()) {
			return models.ErrDuplicateName
		}
	}
	return f.fakeTable.SetStates(ctx, states)
}

func (f *fakeUserRepo) GetUser(_ context.Context, id uuid.UUID) (*models.User, error) {
	d, err := f.get(id)
	if err != nil {
		return nil, err
	}
	return models.NewUser(id, d, f.hashes[id]), nil
}

func (f *fakeUserRepo) GetUsersByIDs(_ context.Context, ids []uuid.UUID) ([]models.User, error) {
	var res []models.User
	for _, id := range ids {
		if d, ok := f.rows[id]; ok {
			res = append(res, *models.NewUser(id, d, f.hashes[id]))
		}
	}
	return res, nil
}

func (f *fakeUserRepo) GetUsers(_ context.Context, filter UserFilter) ([]models.User, error) {
	var res []models.User
	for id, d := range f.rows {
		u := models.NewUser(id, d, f.hashes[id])
		if (!filter.ShowDeleted && d.DeletedAt() != nil) ||
			(filter.HasPassword != nil && u.HasPassword() != *filter.HasPassword) {
			continue
		}
		res = append(res, *u)
	}
	return sortByID(res), nil
}

func (f *fakeUserRepo) GetTakenLogins(_ context.Context, base string) ([]string, error) {
	var res []string
	for _, d := range f.rows {
		if rest, ok := strings.CutPrefix(d.Login(), base); ok && strings.Trim(rest, "0123456789") == "" {
			res = append(res, d.Login())
		}
	}
	return res, nil
}

// SetPasswordHashes пишет лог пользователя, как триггер: снимок без хеша, prev = new
func (f *fakeUserRepo) SetPasswordHashes(ctx context.Context, hashes map[uuid.UUID]string) error {
	if _, ok := ctx.Value(logSetKey{}).(uuid.UUID); !ok {
		return errors.New("fake: password change outside of a log set")
	}
	for id := range hashes {
		if _, ok := f.rows[id]; !ok {
			return models.ErrUnknownUser
		}
	}
	for _, id := range slices.SortedFunc(maps.Keys(hashes), compareUUID) {
		if err := f.write(ctx, id, f.rows[id]); err != nil {
			return err
		}
	}
	maps.Copy(f.hashes, hashes)
	return nil
}

// seed пользователь без LogSet, как будто он уже был; login и имя по id, чтобы не совпадали
func (f *fakeUserRepo) seed(role models.UserRole) uuid.UUID {
	id := uuid.NewV7()
	login := "u" + strings.ReplaceAll(id.String(), "-", "")
	f.rows[id] = models.NewUserData(login, login, role, nil)
	return id
}

// --- Состав года ---

type yearTeacherRepoStub struct{ YearTeacherRepository }

// fakeYearTeacherRepo состав года: пара (год, пользователь) уникальна, как уникальный ключ
type fakeYearTeacherRepo struct {
	yearTeacherRepoStub
	*fakeTable[models.YearTeacherData]
	years *fakeYearRepo
}

func (f *fakeYearTeacherRepo) find(yearID, userID uuid.UUID) (uuid.UUID, bool) {
	for id, d := range f.rows {
		if d.YearID() == yearID && d.UserID() == userID {
			return id, true
		}
	}
	return uuid.Nil(), false
}

func (f *fakeYearTeacherRepo) InsertYearTeachers(ctx context.Context, teachers []*models.YearTeacher) error {
	for _, t := range teachers {
		if _, ok := f.find(t.YearID(), t.UserID()); ok {
			return models.ErrAlreadyInYear
		}
		if err := f.insert(ctx, t.ID(), t.Data()); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeYearTeacherRepo) GetYearTeacher(_ context.Context, yearID, userID uuid.UUID) (*models.YearTeacher, error) {
	id, ok := f.find(yearID, userID)
	if !ok {
		return nil, models.ErrUnknownYearTeacher
	}
	return models.NewYearTeacher(id, f.rows[id]), nil
}

func (f *fakeYearTeacherRepo) GetYearTeachers(_ context.Context, yearID uuid.UUID) ([]models.YearTeacher, error) {
	var res []models.YearTeacher
	for id, d := range f.rows {
		if d.YearID() == yearID {
			res = append(res, *models.NewYearTeacher(id, d))
		}
	}
	return sortByID(res), nil
}

func (f *fakeYearTeacherRepo) GetLatestYearTeachers(_ context.Context, userIDs []uuid.UUID, exceptYearID uuid.UUID) (map[uuid.UUID]models.YearTeacherData, error) {
	res := map[uuid.UUID]models.YearTeacherData{}
	latestID := map[uuid.UUID]uuid.UUID{}
	later := func(a, b uuid.UUID) bool { // строка a позже строки b: по году начала, затем по id
		ya, yb := f.years.rows[f.rows[a].YearID()].Name(), f.years.rows[f.rows[b].YearID()].Name()
		return ya > yb || ya == yb && compareUUID(a, b) > 0
	}
	for id, d := range f.rows {
		if d.YearID() == exceptYearID || !slices.Contains(userIDs, d.UserID()) {
			continue
		}
		if cur, ok := latestID[d.UserID()]; !ok || later(id, cur) {
			latestID[d.UserID()] = id
			res[d.UserID()] = d
		}
	}
	return res, nil
}

// seed строка состава без LogSet; wage nil у преподавателя - полная ставка
func (f *fakeYearTeacherRepo) seed(yearID, userID uuid.UUID, job models.Job) uuid.UUID {
	id := uuid.NewV7()
	var wage *models.TeacherWage
	if job.IsTeacher() {
		wage = ptrTo(models.DefaultWage)
	}
	f.rows[id] = models.NewYearTeacherData(yearID, userID, job, wage, nil)
	return id
}

// fakeHasher «хеш» - пароль с префиксом
type fakeHasher struct{}

func (fakeHasher) Hash(password string) (string, error) {
	return "hash:" + password, nil
}

type departmentRepoStub struct{ DepartmentRepository }

type fakeDepartmentRepo struct {
	departmentRepoStub
	*fakeTable[models.DepartmentData]
}

func (f *fakeDepartmentRepo) InsertDepartment(ctx context.Context, d *models.Department) error {
	return f.insert(ctx, d.ID(), d.Data())
}

// seed кафедра без LogSet, как будто она уже была
func (f *fakeDepartmentRepo) seed() uuid.UUID {
	id := uuid.NewV7()
	f.rows[id] = models.NewDepartmentData("кафедра", nil)
	return id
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

// fakeRecordsRepo записи; назначение человеку не из состава года записи - models.ErrTeacherNotFound, как
// поиск строки состава в репозитории
type fakeRecordsRepo struct {
	recordsRepoStub
	*fakeTable[models.RecordData]
	years map[uuid.UUID]uuid.UUID
	staff *fakeYearTeacherRepo
}

func (f *fakeRecordsRepo) checkStaff(yearID uuid.UUID, d models.RecordData) error {
	for _, t := range d.Teachers() {
		if _, ok := f.staff.find(yearID, t.TeacherID()); !ok {
			return fmt.Errorf("fake: %w: %v", models.ErrTeacherNotFound, t.TeacherID())
		}
	}
	return nil
}

func (f *fakeRecordsRepo) SetStates(ctx context.Context, states map[uuid.UUID]models.RecordData) error {
	for id, d := range states {
		if err := f.checkStaff(f.years[id], d); err != nil {
			return err
		}
	}
	return f.fakeTable.SetStates(ctx, states)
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
	for _, r := range records {
		if err := f.checkStaff(r.YearID(), r.Data()); err != nil {
			return err
		}
		if err := f.insert(ctx, r.ID(), r.Data()); err != nil {
			return err
		}
		f.years[r.ID()] = r.YearID()
	}
	return nil
}

func (f *fakeRecordsRepo) GetUsersWithHours(_ context.Context, yearID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	var res []uuid.UUID
	for id, d := range f.rows {
		if f.years[id] != yearID {
			continue
		}
		for _, t := range d.Teachers() {
			if slices.Contains(userIDs, t.TeacherID()) && !slices.Contains(res, t.TeacherID()) {
				res = append(res, t.TeacherID())
			}
		}
	}
	return res, nil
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
	users           *fakeUserRepo
	yearTeachers    *fakeYearTeacherRepo
	records         *fakeRecordsRepo
	fileImports     *fakeFileImportRepo
	fileExports     *fakeTable[models.FileExportData]
	fileReports     *fakeTable[models.FileReportData]
}

func newFakes() *fakes {
	sets := newFakeLogSetRepo()
	years := &fakeYearRepo{fakeTable: newFakeTable[models.YearData](sets, models.ErrUnknownYear)}
	yearTeachers := &fakeYearTeacherRepo{fakeTable: newFakeTable[models.YearTeacherData](sets, models.ErrUnknownYearTeacher), years: years}
	records := &fakeRecordsRepo{fakeTable: newFakeTable[models.RecordData](sets, models.ErrUnknownRecord), years: map[uuid.UUID]uuid.UUID{}, staff: yearTeachers}
	f := &fakes{
		logSets:         sets,
		years:           years,
		faculties:       &fakeFacultyRepo{fakeTable: newFakeTable[models.FacultyData](sets, models.ErrUnknownFaculty)},
		departments:     &fakeDepartmentRepo{fakeTable: newFakeTable[models.DepartmentData](sets, models.ErrUnknownDepartment)},
		buildings:       &fakeBuildingRepo{fakeTable: newFakeTable[models.BuildingData](sets, models.ErrUnknownBuilding)},
		classrooms:      &fakeClassroomRepo{fakeTable: newFakeTable[models.ClassroomData](sets, models.ErrUnknownClassroom)},
		disciplines:     newFakeTable[models.DisciplineData](sets, models.ErrUnknownDiscipline),
		specializations: newFakeTable[models.SpecializationData](sets, models.ErrUnknownSpecialization),
		groups:          &fakeGroupRepo{fakeTable: newFakeTable[models.GroupData](sets, models.ErrUnknownGroup)},
		users:           &fakeUserRepo{fakeTable: newFakeTable[models.UserData](sets, models.ErrUnknownUser), hashes: map[uuid.UUID]string{}},
		yearTeachers:    yearTeachers,
		records:         records,
		fileImports:     &fakeFileImportRepo{fakeTable: newFakeTable[models.FileImportData](sets, models.ErrFileNotFound), years: map[uuid.UUID]uuid.UUID{}},
		fileExports:     newFakeTable[models.FileExportData](sets, models.ErrFileNotFound),
		fileReports:     newFakeTable[models.FileReportData](sets, models.ErrFileNotFound),
	}
	sets.changes = func(id uuid.UUID) int {
		return logCountIn(f.years.fakeTable, id) + logCountIn(f.faculties.fakeTable, id) +
			logCountIn(f.departments.fakeTable, id) + logCountIn(f.disciplines, id) +
			logCountIn(f.specializations, id) + logCountIn(f.groups.fakeTable, id) +
			logCountIn(f.users.fakeTable, id) + logCountIn(f.yearTeachers.fakeTable, id) +
			logCountIn(f.records.fakeTable, id) +
			logCountIn(f.fileImports.fakeTable, id) + logCountIn(f.fileExports, id) +
			logCountIn(f.fileReports, id) + logCountIn(f.buildings.fakeTable, id) +
			logCountIn(f.classrooms.fakeTable, id)
	}
	f.tx = &fakeTransactor{logSets: sets, repos: []txRepo{
		sets, f.years, f.faculties, f.departments, f.disciplines, f.specializations, f.groups,
		f.users, f.yearTeachers, f.records, f.fileImports, f.fileExports, f.fileReports, f.buildings, f.classrooms,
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
		Years:           f.years,
		Users:           f.users,
		YearTeachers:    f.yearTeachers,
		Records:         f.records,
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
	if err != nil || len(f.records.logs) != 2 {
		t.Fatalf("second write of one entity in a log set must add a log: err=%v logs=%d", err, len(f.records.logs))
	}
}
