package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// FacultyService CRUD факультетов. Каждое изменение это одна операция без года,
// откат через HistoryService.Revert
type FacultyService struct {
	ops  catalogOps
	repo FacultyRepository
}

func NewFacultyService(transactor Transactor, operationRepo OperationRepository, repo FacultyRepository) *FacultyService {
	return &FacultyService{ops: catalogOps{transactor: transactor, operationRepo: operationRepo}, repo: repo}
}

func (t *FacultyService) GetFaculties(ctx context.Context, showDeleted bool) ([]models.Faculty, error) {
	return t.repo.GetFaculties(ctx, showDeleted)
}

func (t *FacultyService) CreateFaculty(ctx context.Context, name string) (*models.Faculty, error) {
	return insertEntity(ctx, t.ops, func(ctx context.Context, operationID uuid.UUID) (*models.Faculty, error) {
		return t.repo.InsertFaculty(ctx, models.NewFaculty(uuid.NewV7(), name, nil), operationID)
	})
}

func (t *FacultyService) GetFaculty(ctx context.Context, id uuid.UUID) (*models.Faculty, error) {
	return t.repo.GetFaculty(ctx, id)
}

func (t *FacultyService) UpdateFaculty(ctx context.Context, id uuid.UUID, name string) (*models.Faculty, error) {
	return t.change(ctx, id, func(v *models.Faculty) { v.SetName(name) })
}

func (t *FacultyService) DeleteFaculty(ctx context.Context, id uuid.UUID) error {
	_, err := t.change(ctx, id, func(v *models.Faculty) { v.SetDeletedAt(deletedNow()) })
	return err
}

func (t *FacultyService) RestoreFaculty(ctx context.Context, id uuid.UUID) error {
	_, err := t.change(ctx, id, func(v *models.Faculty) { v.SetDeletedAt(nil) })
	return err
}

func (t *FacultyService) GetHistory(ctx context.Context) ([]models.FacultyAction, error) {
	return t.repo.GetFacultiesActions(ctx)
}

func (t *FacultyService) GetHistoryByID(ctx context.Context, id uuid.UUID) ([]models.FacultyAction, error) {
	return t.repo.GetFacultyActions(ctx, id)
}

// change одна операция с одним действием над сущностью
func (t *FacultyService) change(ctx context.Context, id uuid.UUID, change func(*models.Faculty)) (*models.Faculty, error) {
	return changeEntity(ctx, t.ops,
		func(ctx context.Context) (*models.Faculty, error) { return t.repo.GetFaculty(ctx, id) },
		change,
		func(actionID, operationID uuid.UUID, v *models.Faculty) *models.FacultyAction {
			return models.NewFacultyAction(actionID, operationID, nil, v.Id(), v.Name(), v.DeletedAt())
		},
		t.repo.ApplyFacultyActions)
}
