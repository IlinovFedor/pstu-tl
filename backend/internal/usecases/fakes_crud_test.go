package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// crudDepartmentRepo простой in-memory CRUD кафедр
type crudDepartmentRepo struct {
	DepartmentRepository
	items map[uuid.UUID]models.Department
}

func newCrudDepartmentRepo() *crudDepartmentRepo {
	return &crudDepartmentRepo{items: map[uuid.UUID]models.Department{}}
}

func (f *crudDepartmentRepo) InsertDepartment(_ context.Context, d *models.Department) (*models.Department, error) {
	f.items[d.Id()] = *d
	return d, nil
}

func (f *crudDepartmentRepo) GetDepartment(_ context.Context, id uuid.UUID) (*models.Department, error) {
	d, ok := f.items[id]
	if !ok {
		return nil, models.ErrUnknownDepartment
	}
	return &d, nil
}

func (f *crudDepartmentRepo) EditDepartment(ctx context.Context, id uuid.UUID, name string) (*models.Department, error) {
	d, err := f.GetDepartment(ctx, id)
	if err != nil {
		return nil, err
	}
	d.SetName(name)
	f.items[id] = *d
	return d, nil
}

func (f *crudDepartmentRepo) SoftDeleteDepartment(_ context.Context, id uuid.UUID) error {
	d, ok := f.items[id]
	if !ok {
		return models.ErrUnknownDepartment
	}
	now := fakeNow
	d.SetDeletedAt(&now)
	f.items[id] = d
	return nil
}

func (f *crudDepartmentRepo) RestoreDepartment(_ context.Context, id uuid.UUID) error {
	d, ok := f.items[id]
	if !ok {
		return models.ErrUnknownDepartment
	}
	d.SetDeletedAt(nil)
	f.items[id] = d
	return nil
}

func (f *crudDepartmentRepo) GetDepartments(_ context.Context, showDeleted bool) ([]models.Department, error) {
	var res []models.Department
	for _, d := range f.items {
		if showDeleted || d.DeletedAt() == nil {
			res = append(res, d)
		}
	}
	return res, nil
}

// Недостающие методы fakeGroupRepo для CRUD групп

func (f *fakeGroupRepo) InsertStudentGroup(_ context.Context, g *models.StudentGroup) (*models.StudentGroup, error) {
	f.groups[g.Id()] = g
	return g, nil
}

func (f *fakeGroupRepo) InsertPostgraduateGroup(_ context.Context, g *models.PostgraduateGroup) (*models.PostgraduateGroup, error) {
	f.groups[g.Id()] = g
	return g, nil
}

func (f *fakeGroupRepo) GetPostgraduateGroup(_ context.Context, id uuid.UUID) (*models.PostgraduateGroup, error) {
	g, ok := f.groups[id].(*models.PostgraduateGroup)
	if !ok {
		return nil, models.ErrUnknownGroup
	}
	return g, nil
}

func (f *fakeGroupRepo) EditPostgraduateGroup(_ context.Context, id, specializationID, departmentID uuid.UUID, snr string, year int) (*models.PostgraduateGroup, error) {
	if _, ok := f.groups[id].(*models.PostgraduateGroup); !ok {
		return nil, models.ErrUnknownGroup
	}
	g := models.NewPostgraduateGroup(id, specializationID, departmentID, snr, year, nil)
	f.groups[id] = g
	return g, nil
}

func (f *fakeGroupRepo) SoftDeleteGroup(_ context.Context, id uuid.UUID) error {
	if _, ok := f.groups[id]; !ok {
		return models.ErrUnknownGroup
	}
	delete(f.groups, id)
	return nil
}

// crudRecordData данные записи для тестов; hours задаёт часы лекций
func crudRecordData(section string, hours int) models.RecordData {
	plan := models.NewPlan(models.NewBudgetContract(10, 0), map[models.RecordType]int{models.RecordTypeLecture: hours, models.RecordTypeLab: hours / 2}, nil, nil, nil)
	return models.NewRecordData(models.TermFirst, section, uuid.NewV7(), nil, models.WorkTypeP, 144, plan, nil)
}
