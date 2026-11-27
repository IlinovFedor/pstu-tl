package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// DisciplineService CRUD дисциплин. Каждое изменение это одна операция без года,
// откат через HistoryService.Revert
type DisciplineService struct {
	ops  catalogOps
	repo DisciplineRepository
}

func NewDisciplineService(transactor Transactor, operationRepo OperationRepository, repo DisciplineRepository) *DisciplineService {
	return &DisciplineService{ops: catalogOps{transactor: transactor, operationRepo: operationRepo}, repo: repo}
}

func (t *DisciplineService) GetDisciplines(ctx context.Context, showDeleted bool) ([]models.Discipline, error) {
	return t.repo.GetDisciplines(ctx, showDeleted)
}

func (t *DisciplineService) CreateDiscipline(ctx context.Context, name string) (*models.Discipline, error) {
	return insertEntity(ctx, t.ops, func(ctx context.Context, operationID uuid.UUID) (*models.Discipline, error) {
		return t.repo.InsertDiscipline(ctx, models.NewDiscipline(uuid.NewV7(), name, nil), operationID)
	})
}

func (t *DisciplineService) GetDiscipline(ctx context.Context, id uuid.UUID) (*models.Discipline, error) {
	return t.repo.GetDiscipline(ctx, id)
}

func (t *DisciplineService) UpdateDiscipline(ctx context.Context, id uuid.UUID, name string) (*models.Discipline, error) {
	return t.change(ctx, id, func(v *models.Discipline) { v.SetName(name) })
}

func (t *DisciplineService) DeleteDiscipline(ctx context.Context, id uuid.UUID) error {
	_, err := t.change(ctx, id, func(v *models.Discipline) { v.SetDeletedAt(deletedNow()) })
	return err
}

func (t *DisciplineService) RestoreDiscipline(ctx context.Context, id uuid.UUID) error {
	_, err := t.change(ctx, id, func(v *models.Discipline) { v.SetDeletedAt(nil) })
	return err
}

func (t *DisciplineService) GetHistory(ctx context.Context) ([]models.DisciplineAction, error) {
	return t.repo.GetDisciplinesActions(ctx)
}

func (t *DisciplineService) GetHistoryByID(ctx context.Context, id uuid.UUID) ([]models.DisciplineAction, error) {
	return t.repo.GetDisciplineActions(ctx, id)
}

// change одна операция с одним действием над сущностью
func (t *DisciplineService) change(ctx context.Context, id uuid.UUID, change func(*models.Discipline)) (*models.Discipline, error) {
	return changeEntity(ctx, t.ops,
		func(ctx context.Context) (*models.Discipline, error) { return t.repo.GetDiscipline(ctx, id) },
		change,
		func(actionID, operationID uuid.UUID, v *models.Discipline) *models.DisciplineAction {
			return models.NewDisciplineAction(actionID, operationID, nil, v.Id(), v.Name(), v.DeletedAt())
		},
		t.repo.ApplyDisciplineActions)
}
