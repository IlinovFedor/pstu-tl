package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// DepartmentService CRUD кафедр (аспирантура). Каждое изменение это одна операция без года,
// откат через HistoryService.Revert
type DepartmentService struct {
	ops  catalogOps
	repo DepartmentRepository
}

func NewDepartmentService(transactor Transactor, locks *Locks, operationRepo OperationRepository, repo DepartmentRepository) *DepartmentService {
	return &DepartmentService{ops: newCatalogOps(transactor, locks, operationRepo), repo: repo}
}

func (t *DepartmentService) GetDepartments(ctx context.Context, showDeleted bool) ([]models.Department, error) {
	return t.repo.GetDepartments(ctx, showDeleted)
}

func (t *DepartmentService) CreateDepartment(ctx context.Context, name string) (*models.Department, error) {
	return insertEntity(ctx, t.ops, func(ctx context.Context, operationID uuid.UUID) (*models.Department, error) {
		return t.repo.InsertDepartment(ctx, models.NewDepartment(uuid.NewV7(), name, nil), operationID)
	})
}

func (t *DepartmentService) GetDepartment(ctx context.Context, id uuid.UUID) (*models.Department, error) {
	return t.repo.GetDepartment(ctx, id)
}

func (t *DepartmentService) UpdateDepartment(ctx context.Context, id uuid.UUID, name string) (*models.Department, error) {
	return t.change(ctx, id, update(func(v *models.Department) { v.SetName(name) }))
}

func (t *DepartmentService) DeleteDepartment(ctx context.Context, id uuid.UUID) error {
	_, err := t.change(ctx, id, func(v *models.Department) error { return setDeleted(v.DeletedAt(), true, v.SetDeletedAt) })
	return err
}

func (t *DepartmentService) RestoreDepartment(ctx context.Context, id uuid.UUID) error {
	_, err := t.change(ctx, id, func(v *models.Department) error { return setDeleted(v.DeletedAt(), false, v.SetDeletedAt) })
	return err
}

// change одна операция с одним действием над сущностью
func (t *DepartmentService) change(ctx context.Context, id uuid.UUID, change func(*models.Department) error) (*models.Department, error) {
	return changeEntity(ctx, t.ops,
		func(ctx context.Context) (*models.Department, error) { return t.repo.GetDepartment(ctx, id) },
		change,
		func(actionID, operationID uuid.UUID, v *models.Department) *models.DepartmentAction {
			return models.NewDepartmentAction(actionID, operationID, nil, v.Id(), v.Name(), v.DeletedAt())
		},
		t.repo.ApplyDepartmentActions)
}
