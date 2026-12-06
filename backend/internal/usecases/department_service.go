package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// DepartmentService CRUD кафедр: кафедры преподавателей и групп аспирантов. Каждый вызов, который пишет, - один LogSet без года; откат через LogSetService
type DepartmentService struct {
	transactor Transactor
	repo       DepartmentRepository
}

func NewDepartmentService(transactor Transactor, repo DepartmentRepository) *DepartmentService {
	return &DepartmentService{transactor: transactor, repo: repo}
}

func (s *DepartmentService) GetDepartments(ctx context.Context, showDeleted bool) ([]models.Department, error) {
	return s.repo.GetDepartments(ctx, showDeleted)
}

func (s *DepartmentService) GetDepartment(ctx context.Context, id uuid.UUID) (*models.Department, error) {
	return s.repo.GetDepartment(ctx, id)
}

func (s *DepartmentService) CreateDepartment(ctx context.Context, name string) (*models.Department, error) {
	item := models.NewDepartment(uuid.NewV7(), models.NewDepartmentData(name, nil))
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return s.repo.InsertDepartment(ctx, item)
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

func (s *DepartmentService) UpdateDepartment(ctx context.Context, id uuid.UUID, name string) (*models.Department, error) {
	data, err := changeState(ctx, s.transactor, s.repo, models.LogSetKindUpdate, nil, id, models.ErrUnknownDepartment,
		func(d models.DepartmentData) (models.DepartmentData, error) {
			d.SetName(name)
			return d, nil
		})
	if err != nil {
		return nil, err
	}
	return models.NewDepartment(id, data), nil
}

func (s *DepartmentService) DeleteDepartment(ctx context.Context, id uuid.UUID) error {
	_, err := softDelete(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownDepartment)
	return err
}

func (s *DepartmentService) RestoreDepartment(ctx context.Context, id uuid.UUID) (*models.Department, error) {
	data, err := restore(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownDepartment)
	if err != nil {
		return nil, err
	}
	return models.NewDepartment(id, data), nil
}

// GetHistory история кафедры
func (s *DepartmentService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.DepartmentData], error) {
	return entityHistory(ctx, s.repo, id, models.ErrUnknownDepartment)
}
