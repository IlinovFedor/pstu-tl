//go:build ignore

// Выключено: импорт РНК переписывается под шахматку

package usecases

// Фейки для импорта РНК: upsert справочников и групп, поиск файла по хешу, хранилище исходников

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// upsertNamed upsert справочника по имени в таблицу; calls считает вызовы
func upsertNamed[D interface{ Name() string }, M any](
	ctx context.Context, t *fakeTable[D], items []*M, calls *int,
	data func(*M) D, build func(uuid.UUID, D) M,
) ([]M, error) {
	*calls++
	byName := map[string]uuid.UUID{}
	for id, d := range t.rows {
		byName[d.Name()] = id
	}
	res := make([]M, 0, len(items))
	for _, item := range items {
		d := data(item)
		id, ok := byName[d.Name()]
		if ok {
			d = t.rows[id]
		} else {
			// лог пишется только для созданных, как INSERT ... ON CONFLICT DO NOTHING
			id = uuid.NewV7()
			byName[d.Name()] = id
			if err := t.write(ctx, id, d); err != nil {
				return nil, err
			}
		}
		res = append(res, build(id, d))
	}
	return res, nil
}

type disciplineRepoStub struct{ DisciplineRepository }

type fakeDisciplineRepo struct {
	disciplineRepoStub
	*fakeTable[models.DisciplineData]
	calls int
}

func (f *fakeDisciplineRepo) UpsertDisciplines(ctx context.Context, items []*models.Discipline) ([]models.Discipline, error) {
	return upsertNamed(ctx, f.fakeTable, items, &f.calls, (*models.Discipline).Data,
		func(id uuid.UUID, d models.DisciplineData) models.Discipline { return *models.NewDiscipline(id, d) })
}

// idByName id дисциплины по имени без учёта регистра
func (f *fakeDisciplineRepo) idByName(name string) (uuid.UUID, bool) {
	for id, d := range f.rows {
		if d.Name() == strings.ToLower(name) {
			return id, true
		}
	}
	return uuid.Nil(), false
}

type specializationRepoStub struct{ SpecializationRepository }

type fakeSpecializationRepo struct {
	specializationRepoStub
	*fakeTable[models.SpecializationData]
	calls int
}

func (f *fakeSpecializationRepo) UpsertSpecializations(ctx context.Context, items []*models.Specialization) ([]models.Specialization, error) {
	return upsertNamed(ctx, f.fakeTable, items, &f.calls, (*models.Specialization).Data,
		func(id uuid.UUID, d models.SpecializationData) models.Specialization {
			return *models.NewSpecialization(id, d)
		})
}

func (f *fakeFacultyRepo) UpsertFaculties(ctx context.Context, items []*models.Faculty) ([]models.Faculty, error) {
	var calls int
	return upsertNamed(ctx, f.fakeTable, items, &calls, (*models.Faculty).Data,
		func(id uuid.UUID, d models.FacultyData) models.Faculty { return *models.NewFaculty(id, d) })
}

func (f *fakeDepartmentRepo) UpsertDepartments(ctx context.Context, items []*models.Department) ([]models.Department, error) {
	var calls int
	return upsertNamed(ctx, f.fakeTable, items, &calls, (*models.Department).Data,
		func(id uuid.UUID, d models.DepartmentData) models.Department { return *models.NewDepartment(id, d) })
}

// fakeGroupKey ключ группы, как в контракте UpsertGroups
func fakeGroupKey(d models.GroupData) string {
	if pg, ok := d.Postgraduate(); ok {
		return fmt.Sprintf("pg|%v|%v|%s|%d", d.SpecializationID(), pg.DepartmentID(), pg.Snr(), d.YearOfEnrollment())
	}
	st, _ := d.Student()
	return fmt.Sprintf("st|%v|%v|%d|%d|%d", st.FacultyID(), d.SpecializationID(), d.YearOfEnrollment(), st.SequenceNumber(), d.GroupType())
}

// fakeImportGroupRepo фейк групп с upsert; calls считает вызовы UpsertGroups
type fakeImportGroupRepo struct {
	*fakeGroupRepo
	calls int
}

func (f *fakeImportGroupRepo) UpsertGroups(ctx context.Context, items []*models.Group) ([]models.Group, error) {
	f.calls++
	byKey := map[string]uuid.UUID{}
	for id, d := range f.rows {
		byKey[fakeGroupKey(d)] = id
	}
	res := make([]models.Group, 0, len(items))
	for _, g := range items {
		d := g.Data()
		id, ok := byKey[fakeGroupKey(d)]
		if ok {
			d = f.rows[id]
		} else {
			id = uuid.NewV7()
			byKey[fakeGroupKey(d)] = id
			if err := f.write(ctx, id, d); err != nil {
				return nil, err
			}
		}
		res = append(res, *models.NewGroup(id, d))
	}
	return res, nil
}

func (f *fakeGroupRepo) GetGroupsByIDs(_ context.Context, ids []uuid.UUID, showDeleted bool) ([]models.Group, error) {
	var res []models.Group
	for _, id := range ids {
		if d, ok := f.rows[id]; ok && (showDeleted || d.DeletedAt() == nil) {
			res = append(res, *models.NewGroup(id, d))
		}
	}
	return res, nil
}

func (f *fakeFileImportRepo) GetFileImportByHash(_ context.Context, yearID uuid.UUID, hash string) (*models.FileImport, error) {
	for id, d := range f.rows {
		if f.years[id] == yearID && d.Hash() == hash && d.DeletedAt() == nil {
			return models.NewFileImport(id, yearID, d), nil
		}
	}
	return nil, models.ErrFileNotFound
}

func (f *fakeFileImportRepo) GetFileImportsByYear(_ context.Context, yearID uuid.UUID, showDeleted bool) ([]models.FileImport, error) {
	var res []models.FileImport
	for id, d := range f.rows {
		if f.years[id] == yearID && (showDeleted || d.DeletedAt() == nil) {
			res = append(res, *models.NewFileImport(id, yearID, d))
		}
	}
	return sortByID(res), nil
}

// fakeStorage хранилище исходников в памяти; не откатывается транзакцией, как настоящий диск
type fakeStorage struct {
	files     map[uuid.UUID][]byte
	createErr error
}

func (s *fakeStorage) CreateFile(id uuid.UUID, data []byte) error {
	if s.createErr != nil {
		s.files[id] = data // хранилище может оставить файл и при ошибке
		return s.createErr
	}
	s.files[id] = data
	return nil
}

func (s *fakeStorage) GetFile(id uuid.UUID) ([]byte, error) {
	d, ok := s.files[id]
	if !ok {
		return nil, models.ErrFileNotFound
	}
	return d, nil
}

func (s *fakeStorage) DeleteFile(id uuid.UUID) error {
	delete(s.files, id)
	return nil
}

// importFakes фейки импорта поверх общих fakes
type importFakes struct {
	*fakes
	disciplines     *fakeDisciplineRepo
	specializations *fakeSpecializationRepo
	groups          *fakeImportGroupRepo
	storage         *fakeStorage
	logSets         *LogSetService
}

func newImportFakes() *importFakes {
	f := newFakes()
	return &importFakes{
		fakes:           f,
		disciplines:     &fakeDisciplineRepo{fakeTable: f.disciplines},
		specializations: &fakeSpecializationRepo{fakeTable: f.specializations},
		groups:          &fakeImportGroupRepo{fakeGroupRepo: f.groups},
		storage:         &fakeStorage{files: map[uuid.UUID][]byte{}},
		logSets:         f.logSetService(),
	}
}

func (f *importFakes) fileImportService() *FileImportService {
	return &FileImportService{
		transactor:          f.tx,
		yearRepo:            f.years,
		fileRepo:            f.fileImports,
		disciplineRepo:      f.disciplines,
		facultyRepo:         f.faculties,
		specializationsRepo: f.specializations,
		departmentRepo:      f.departments,
		groupRepo:           f.groups,
		recordsRepo:         f.records,
		logSets:             f.logSets,
		storage:             f.storage,
	}
}
