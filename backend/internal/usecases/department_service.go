package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// DepartmentService CRUD кафедр (аспирантура)
type DepartmentService struct {
	repo DepartmentRepository
}

func NewDepartmentService(repo DepartmentRepository) *DepartmentService {
	return &DepartmentService{repo: repo}
}

func (t *DepartmentService) GetDepartments(ctx context.Context, showDeleted bool) ([]models.Department, error) {
	return t.repo.GetDepartments(ctx, showDeleted)
}

func (t *DepartmentService) CreateDepartment(ctx context.Context,
	name string,
) (*models.Department, error) {
	department := models.NewDepartment(
		uuid.NewV7(),
		name,
		nil,
	)

	return t.repo.InsertDepartment(ctx, department)
}

func (t *DepartmentService) GetDepartment(ctx context.Context, id uuid.UUID) (*models.Department, error) {
	return t.repo.GetDepartment(ctx, id)
}

func (t *DepartmentService) UpdateDepartment(ctx context.Context,
	id uuid.UUID,
	name string,
) (*models.Department, error) {

	return t.repo.EditDepartment(ctx, id, name)
}

func (t *DepartmentService) DeleteDepartment(ctx context.Context, id uuid.UUID) error {
	return t.repo.SoftDeleteDepartment(ctx, id)
}

func (t *DepartmentService) RestoreDepartment(ctx context.Context, id uuid.UUID) error {
	return t.repo.RestoreDepartment(ctx, id)
}

func (t *DepartmentService) GetHistory(ctx context.Context) ([]models.DepartmentAction, error) {
	return t.repo.GetDepartmentsActions(ctx)
}

func (t *DepartmentService) GetHistoryByID(ctx context.Context, id uuid.UUID) ([]models.DepartmentAction, error) {
	return t.repo.GetDepartmentActions(ctx, id)
}

func (t *DepartmentService) RevertAction(ctx context.Context, id uuid.UUID) error {
	return t.repo.RevertDepartmentAction(ctx, id)
}
