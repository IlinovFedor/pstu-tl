package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// SpecializationService CRUD специальностей (и программ аспирантуры). Каждое изменение это одна операция без года,
// откат через HistoryService.Revert
type SpecializationService struct {
	ops  catalogOps
	repo SpecializationRepository
}

func NewSpecializationService(transactor Transactor, locks *Locks, operationRepo OperationRepository, repo SpecializationRepository) *SpecializationService {
	return &SpecializationService{ops: newCatalogOps(transactor, locks, operationRepo), repo: repo}
}

func (t *SpecializationService) GetSpecializations(ctx context.Context, showDeleted bool) ([]models.Specialization, error) {
	return t.repo.GetSpecializations(ctx, showDeleted)
}

func (t *SpecializationService) CreateSpecialization(ctx context.Context, name string) (*models.Specialization, error) {
	return insertEntity(ctx, t.ops, func(ctx context.Context, operationID uuid.UUID) (*models.Specialization, error) {
		return t.repo.InsertSpecialization(ctx, models.NewSpecialization(uuid.NewV7(), name, nil), operationID)
	})
}

func (t *SpecializationService) GetSpecialization(ctx context.Context, id uuid.UUID) (*models.Specialization, error) {
	return t.repo.GetSpecialization(ctx, id)
}

func (t *SpecializationService) UpdateSpecialization(ctx context.Context, id uuid.UUID, name string) (*models.Specialization, error) {
	return t.change(ctx, id, update(func(v *models.Specialization) { v.SetName(name) }))
}

func (t *SpecializationService) DeleteSpecialization(ctx context.Context, id uuid.UUID) error {
	_, err := t.change(ctx, id, func(v *models.Specialization) error { return setDeleted(v.DeletedAt(), true, v.SetDeletedAt) })
	return err
}

func (t *SpecializationService) RestoreSpecialization(ctx context.Context, id uuid.UUID) error {
	_, err := t.change(ctx, id, func(v *models.Specialization) error { return setDeleted(v.DeletedAt(), false, v.SetDeletedAt) })
	return err
}

// change одна операция с одним действием над сущностью
func (t *SpecializationService) change(ctx context.Context, id uuid.UUID, change func(*models.Specialization) error) (*models.Specialization, error) {
	return changeEntity(ctx, t.ops,
		func(ctx context.Context) (*models.Specialization, error) { return t.repo.GetSpecialization(ctx, id) },
		change,
		func(actionID, operationID uuid.UUID, v *models.Specialization) *models.SpecializationAction {
			return models.NewSpecializationAction(actionID, operationID, nil, v.Id(), v.Name(), v.DeletedAt())
		},
		t.repo.ApplySpecializationActions)
}
