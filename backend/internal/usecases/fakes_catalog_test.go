package usecases

// Фейки справочников, годов, экспортов и отчётов: состояние сущностей и их лог

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

var (
	errFakeUnknownFaculty        = errors.New("fake: faculty not found")
	errFakeUnknownSpecialization = errors.New("fake: specialization not found")
	errFakeUnknownTeacher        = errors.New("fake: teacher not found")
)

// fakeEntityLog состояние сущностей и их лог: состояние всегда равно состоянию после последнего действия
type fakeEntityLog[S any, A models.VersionedAction] struct {
	unknown error
	items   map[uuid.UUID]S
	actions []A
	// byIDsCalls число загрузок журнала по списку id
	byIDsCalls  int
	entityID    func(A) uuid.UUID
	operationID func(A) uuid.UUID
	// next состояние после действия a; cur нулевое, если сущности ещё нет
	next func(cur S, a A) S
}

func newFakeEntityLog[S any, A models.VersionedAction](unknown error, entityID, operationID func(A) uuid.UUID, next func(S, A) S) *fakeEntityLog[S, A] {
	return &fakeEntityLog[S, A]{unknown: unknown, items: map[uuid.UUID]S{}, entityID: entityID, operationID: operationID, next: next}
}

func (l *fakeEntityLog[S, A]) snapshot() func() {
	items, actions := maps.Clone(l.items), slices.Clone(l.actions)
	return func() { l.items, l.actions = items, actions }
}

func (l *fakeEntityLog[S, A]) get(id uuid.UUID) (*S, error) {
	s, ok := l.items[id]
	if !ok {
		return nil, l.unknown
	}
	return &s, nil
}

// insert новая сущность с действием создания a
func (l *fakeEntityLog[S, A]) insert(a A) (S, error) {
	id := l.entityID(a)
	if _, ok := l.items[id]; ok {
		var zero S
		return zero, fmt.Errorf("fake: entity %v already exists", id)
	}
	var zero S
	l.items[id] = l.next(zero, a)
	l.actions = append(l.actions, a)
	return l.items[id], nil
}

func (l *fakeEntityLog[S, A]) apply(actions []*A) error {
	for _, a := range actions {
		id := l.entityID(*a)
		cur, ok := l.items[id]
		if !ok {
			return fmt.Errorf("%w: %v", l.unknown, id)
		}
		l.items[id] = l.next(cur, *a)
		l.actions = append(l.actions, *a)
	}
	return nil
}

func (l *fakeEntityLog[S, A]) list(showDeleted bool, deletedAt func(S) *time.Time) []S {
	var res []S
	for _, s := range l.items {
		if showDeleted || deletedAt(s) == nil {
			res = append(res, s)
		}
	}
	return res
}

func (l *fakeEntityLog[S, A]) filter(keep func(A) bool) []A {
	var res []A
	for _, a := range l.actions {
		if keep(a) {
			res = append(res, a)
		}
	}
	return sortByID(res)
}

func (l *fakeEntityLog[S, A]) byEntities(ids []uuid.UUID) []A {
	l.byIDsCalls++
	return l.filter(func(a A) bool { return slices.Contains(ids, l.entityID(a)) })
}

func (l *fakeEntityLog[S, A]) byOperations(operationIDs []uuid.UUID) []A {
	return l.filter(func(a A) bool { return slices.Contains(operationIDs, l.operationID(a)) })
}

// fakeNamed справочник по имени: upsert находит существующий (nameIDs) или создаёт новый с действием
type fakeNamed[S any, A models.VersionedAction] struct {
	nameIDs
	*fakeEntityLog[S, A]
	name      func(S) string
	deletedAt func(S) *time.Time
	// created действие создания (и восстановления при upsert): имя и deletedAt = nil
	created func(id, operationID uuid.UUID, name string) A
}

func newFakeNamed[S any, A models.VersionedAction](unknown error, entityID, operationID func(A) uuid.UUID, state func(A) S,
	name func(S) string, deletedAt func(S) *time.Time, created func(id, operationID uuid.UUID, name string) A,
) fakeNamed[S, A] {
	return fakeNamed[S, A]{
		nameIDs:       newNameIDs(),
		fakeEntityLog: newFakeEntityLog(unknown, entityID, operationID, func(_ S, a A) S { return state(a) }),
		name:          name,
		deletedAt:     deletedAt,
		created:       created,
	}
}

func (f *fakeNamed[S, A]) snapshot() func() {
	restoreIDs, restoreLog := f.nameIDs.snapshot(), f.fakeEntityLog.snapshot()
	return func() { restoreIDs(); restoreLog() }
}

// upsert отсутствующие создаёт, удалённые восстанавливает (тот же id); операцию берёт, только если пишет
func (f *fakeNamed[S, A]) upsert(ctx context.Context, items []*S, operation LazyOperation) ([]S, error) {
	f.calls++
	res := make([]S, 0, len(items))
	for _, item := range items {
		name := f.name(*item)
		id := f.id(name)
		cur, ok := f.items[id]
		if !ok || f.deletedAt(cur) != nil {
			opID, err := operation(ctx)
			if err != nil {
				return nil, err
			}
			a := f.created(id, opID, name)
			if !ok {
				if _, err := f.insert(a); err != nil {
					return nil, err
				}
			} else if err := f.apply([]*A{&a}); err != nil {
				return nil, err
			}
		}
		res = append(res, f.items[id])
	}
	return res, nil
}

func (f *fakeNamed[S, A]) insertNamed(id uuid.UUID, name string, operationID uuid.UUID) (*S, error) {
	f.ids[name] = id
	s, err := f.insert(f.created(id, operationID, name))
	if err != nil {
		return nil, err
	}
	return &s, nil
}

// --- Факультеты ---

type fakeFacultyRepo struct {
	FacultyRepository
	fakeNamed[models.Faculty, models.FacultyAction]
}

func newFakeFacultyRepo() *fakeFacultyRepo {
	return &fakeFacultyRepo{fakeNamed: newFakeNamed(errFakeUnknownFaculty,
		models.FacultyAction.FacultyID, models.FacultyAction.OperationID, models.FacultyAction.NewFaculty,
		models.Faculty.Name, func(v models.Faculty) *time.Time { return v.DeletedAt() }, func(id, opID uuid.UUID, name string) models.FacultyAction {
			return *models.NewFacultyAction(uuid.NewV7(), opID, nil, id, name, nil)
		})}
}

func (f *fakeFacultyRepo) UpsertFaculties(ctx context.Context, items []*models.Faculty, operation LazyOperation) ([]models.Faculty, error) {
	return f.upsert(ctx, items, operation)
}

func (f *fakeFacultyRepo) InsertFaculty(_ context.Context, v *models.Faculty, opID uuid.UUID) (*models.Faculty, error) {
	return f.insertNamed(v.Id(), v.Name(), opID)
}

func (f *fakeFacultyRepo) GetFaculty(_ context.Context, id uuid.UUID) (*models.Faculty, error) {
	return f.get(id)
}

func (f *fakeFacultyRepo) GetFaculties(_ context.Context, showDeleted bool) ([]models.Faculty, error) {
	return f.list(showDeleted, func(v models.Faculty) *time.Time { return v.DeletedAt() }), nil
}

func (f *fakeFacultyRepo) ApplyFacultyActions(_ context.Context, actions []*models.FacultyAction) error {
	return f.apply(actions)
}

func (f *fakeFacultyRepo) GetFacultyActionsByIDs(_ context.Context, ids []uuid.UUID) ([]models.FacultyAction, error) {
	return f.byEntities(ids), nil
}

func (f *fakeFacultyRepo) GetFacultyActionsByOperations(_ context.Context, opIDs []uuid.UUID) ([]models.FacultyAction, error) {
	return f.byOperations(opIDs), nil
}

// --- Кафедры ---

type fakeDepartmentRepo struct {
	DepartmentRepository
	fakeNamed[models.Department, models.DepartmentAction]
}

func newFakeDepartmentRepo() *fakeDepartmentRepo {
	return &fakeDepartmentRepo{fakeNamed: newFakeNamed(models.ErrUnknownDepartment,
		models.DepartmentAction.DepartmentID, models.DepartmentAction.OperationID, models.DepartmentAction.NewDepartment,
		models.Department.Name, func(v models.Department) *time.Time { return v.DeletedAt() }, func(id, opID uuid.UUID, name string) models.DepartmentAction {
			return *models.NewDepartmentAction(uuid.NewV7(), opID, nil, id, name, nil)
		})}
}

func (f *fakeDepartmentRepo) UpsertDepartments(ctx context.Context, items []*models.Department, operation LazyOperation) ([]models.Department, error) {
	return f.upsert(ctx, items, operation)
}

func (f *fakeDepartmentRepo) InsertDepartment(_ context.Context, v *models.Department, opID uuid.UUID) (*models.Department, error) {
	return f.insertNamed(v.Id(), v.Name(), opID)
}

func (f *fakeDepartmentRepo) GetDepartment(_ context.Context, id uuid.UUID) (*models.Department, error) {
	return f.get(id)
}

func (f *fakeDepartmentRepo) GetDepartments(_ context.Context, showDeleted bool) ([]models.Department, error) {
	return f.list(showDeleted, func(v models.Department) *time.Time { return v.DeletedAt() }), nil
}

func (f *fakeDepartmentRepo) ApplyDepartmentActions(_ context.Context, actions []*models.DepartmentAction) error {
	return f.apply(actions)
}

func (f *fakeDepartmentRepo) GetDepartmentActionsByIDs(_ context.Context, ids []uuid.UUID) ([]models.DepartmentAction, error) {
	return f.byEntities(ids), nil
}

func (f *fakeDepartmentRepo) GetDepartmentActionsByOperations(_ context.Context, opIDs []uuid.UUID) ([]models.DepartmentAction, error) {
	return f.byOperations(opIDs), nil
}

// --- Дисциплины ---

type fakeDisciplineRepo struct {
	DisciplineRepository
	fakeNamed[models.Discipline, models.DisciplineAction]
}

func newFakeDisciplineRepo() *fakeDisciplineRepo {
	return &fakeDisciplineRepo{fakeNamed: newFakeNamed(models.ErrUnknownDiscipline,
		models.DisciplineAction.DisciplineID, models.DisciplineAction.OperationID, models.DisciplineAction.NewDiscipline,
		models.Discipline.Name, func(v models.Discipline) *time.Time { return v.DeletedAt() }, func(id, opID uuid.UUID, name string) models.DisciplineAction {
			return *models.NewDisciplineAction(uuid.NewV7(), opID, nil, id, name, nil)
		})}
}

func (f *fakeDisciplineRepo) UpsertDisciplines(ctx context.Context, items []*models.Discipline, operation LazyOperation) ([]models.Discipline, error) {
	return f.upsert(ctx, items, operation)
}

func (f *fakeDisciplineRepo) InsertDiscipline(_ context.Context, v *models.Discipline, opID uuid.UUID) (*models.Discipline, error) {
	return f.insertNamed(v.Id(), v.Name(), opID)
}

func (f *fakeDisciplineRepo) GetDiscipline(_ context.Context, id uuid.UUID) (*models.Discipline, error) {
	return f.get(id)
}

func (f *fakeDisciplineRepo) GetDisciplines(_ context.Context, showDeleted bool) ([]models.Discipline, error) {
	return f.list(showDeleted, func(v models.Discipline) *time.Time { return v.DeletedAt() }), nil
}

func (f *fakeDisciplineRepo) ApplyDisciplineActions(_ context.Context, actions []*models.DisciplineAction) error {
	return f.apply(actions)
}

func (f *fakeDisciplineRepo) GetDisciplineActionsByIDs(_ context.Context, ids []uuid.UUID) ([]models.DisciplineAction, error) {
	return f.byEntities(ids), nil
}

func (f *fakeDisciplineRepo) GetDisciplineActionsByOperations(_ context.Context, opIDs []uuid.UUID) ([]models.DisciplineAction, error) {
	return f.byOperations(opIDs), nil
}

// --- Специальности ---

type fakeSpecializationRepo struct {
	SpecializationRepository
	fakeNamed[models.Specialization, models.SpecializationAction]
}

func newFakeSpecializationRepo() *fakeSpecializationRepo {
	return &fakeSpecializationRepo{fakeNamed: newFakeNamed(errFakeUnknownSpecialization,
		models.SpecializationAction.SpecializationID, models.SpecializationAction.OperationID, models.SpecializationAction.NewSpecialization,
		models.Specialization.Name, func(v models.Specialization) *time.Time { return v.DeletedAt() }, func(id, opID uuid.UUID, name string) models.SpecializationAction {
			return *models.NewSpecializationAction(uuid.NewV7(), opID, nil, id, name, nil)
		})}
}

func (f *fakeSpecializationRepo) UpsertSpecializations(ctx context.Context, items []*models.Specialization, operation LazyOperation) ([]models.Specialization, error) {
	return f.upsert(ctx, items, operation)
}

func (f *fakeSpecializationRepo) InsertSpecialization(_ context.Context, v *models.Specialization, opID uuid.UUID) (*models.Specialization, error) {
	return f.insertNamed(v.Id(), v.Name(), opID)
}

func (f *fakeSpecializationRepo) GetSpecialization(_ context.Context, id uuid.UUID) (*models.Specialization, error) {
	return f.get(id)
}

func (f *fakeSpecializationRepo) GetSpecializations(_ context.Context, showDeleted bool) ([]models.Specialization, error) {
	return f.list(showDeleted, func(v models.Specialization) *time.Time { return v.DeletedAt() }), nil
}

func (f *fakeSpecializationRepo) ApplySpecializationActions(_ context.Context, actions []*models.SpecializationAction) error {
	return f.apply(actions)
}

func (f *fakeSpecializationRepo) GetSpecializationActionsByIDs(_ context.Context, ids []uuid.UUID) ([]models.SpecializationAction, error) {
	return f.byEntities(ids), nil
}

func (f *fakeSpecializationRepo) GetSpecializationActionsByOperations(_ context.Context, opIDs []uuid.UUID) ([]models.SpecializationAction, error) {
	return f.byOperations(opIDs), nil
}

// --- Преподаватели ---

type fakeTeacherRepo struct {
	TeacherRepository
	*fakeEntityLog[models.Teacher, models.TeacherAction]
}

func newFakeTeacherRepo() *fakeTeacherRepo {
	return &fakeTeacherRepo{fakeEntityLog: newFakeEntityLog(errFakeUnknownTeacher,
		models.TeacherAction.TeacherID, models.TeacherAction.OperationID,
		func(_ models.Teacher, a models.TeacherAction) models.Teacher { return a.NewTeacher() })}
}

func (f *fakeTeacherRepo) InsertTeacher(_ context.Context, v *models.Teacher, opID uuid.UUID) (*models.Teacher, error) {
	s, err := f.insert(*models.NewTeacherAction(uuid.NewV7(), opID, nil, v.Id(), v.Name(), v.Job(), v.Wage(), nil))
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (f *fakeTeacherRepo) GetTeacher(_ context.Context, id uuid.UUID) (*models.Teacher, error) {
	return f.get(id)
}

func (f *fakeTeacherRepo) GetTeachers(_ context.Context, showDeleted bool) ([]models.Teacher, error) {
	return f.list(showDeleted, func(v models.Teacher) *time.Time { return v.DeletedAt() }), nil
}

func (f *fakeTeacherRepo) ApplyTeacherActions(_ context.Context, actions []*models.TeacherAction) error {
	return f.apply(actions)
}

func (f *fakeTeacherRepo) GetTeacherActionsByIDs(_ context.Context, ids []uuid.UUID) ([]models.TeacherAction, error) {
	return f.byEntities(ids), nil
}

func (f *fakeTeacherRepo) GetTeacherActionsByOperations(_ context.Context, opIDs []uuid.UUID) ([]models.TeacherAction, error) {
	return f.byOperations(opIDs), nil
}

// --- Файлы экспорта и отчёта ---

type fakeFileExportRepo struct {
	FileExportRepository
	*fakeEntityLog[models.FileExport, models.FileExportAction]
}

func newFakeFileExportRepo() *fakeFileExportRepo {
	return &fakeFileExportRepo{fakeEntityLog: newFakeEntityLog(models.ErrFileNotFound,
		models.FileExportAction.FileExportID, models.FileExportAction.OperationID,
		func(cur models.FileExport, a models.FileExportAction) models.FileExport {
			cur.SetDeletedAt(a.NewDeletedAt())
			return cur
		})}
}

func (f *fakeFileExportRepo) InsertFileExport(_ context.Context, file models.FileExport) error {
	f.items[file.Id()] = file
	return nil
}

func (f *fakeFileExportRepo) GetFileExport(_ context.Context, id uuid.UUID) (*models.FileExport, error) {
	return f.get(id)
}

func (f *fakeFileExportRepo) ApplyFileExportActions(_ context.Context, actions []*models.FileExportAction) error {
	return f.apply(actions)
}

func (f *fakeFileExportRepo) GetFileExportActionsByIDs(_ context.Context, ids []uuid.UUID) ([]models.FileExportAction, error) {
	return f.byEntities(ids), nil
}

func (f *fakeFileExportRepo) GetFileExportActionsByOperations(_ context.Context, opIDs []uuid.UUID) ([]models.FileExportAction, error) {
	return f.byOperations(opIDs), nil
}

type fakeFileReportRepo struct {
	FileReportRepository
	*fakeEntityLog[models.FileReport, models.FileReportAction]
}

func newFakeFileReportRepo() *fakeFileReportRepo {
	return &fakeFileReportRepo{fakeEntityLog: newFakeEntityLog(models.ErrFileNotFound,
		models.FileReportAction.FileReportID, models.FileReportAction.OperationID,
		func(cur models.FileReport, a models.FileReportAction) models.FileReport {
			cur.SetDeletedAt(a.NewDeletedAt())
			return cur
		})}
}

func (f *fakeFileReportRepo) InsertFileReport(_ context.Context, file models.FileReport) error {
	f.items[file.Id()] = file
	return nil
}

func (f *fakeFileReportRepo) GetFileReport(_ context.Context, id uuid.UUID) (*models.FileReport, error) {
	return f.get(id)
}

func (f *fakeFileReportRepo) ApplyFileReportActions(_ context.Context, actions []*models.FileReportAction) error {
	return f.apply(actions)
}

func (f *fakeFileReportRepo) GetFileReportActionsByIDs(_ context.Context, ids []uuid.UUID) ([]models.FileReportAction, error) {
	return f.byEntities(ids), nil
}

func (f *fakeFileReportRepo) GetFileReportActionsByOperations(_ context.Context, opIDs []uuid.UUID) ([]models.FileReportAction, error) {
	return f.byOperations(opIDs), nil
}
