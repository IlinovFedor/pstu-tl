package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// SpecializationService CRUD специальностей. Каждый вызов, который пишет, - один LogSet без года; откат через LogSetService
type SpecializationService struct {
	transactor Transactor
	repo       SpecializationRepository
}

func NewSpecializationService(transactor Transactor, repo SpecializationRepository) *SpecializationService {
	return &SpecializationService{transactor: transactor, repo: repo}
}

func (s *SpecializationService) GetSpecializations(ctx context.Context, showDeleted bool) ([]models.Specialization, error) {
	return s.repo.GetSpecializations(ctx, showDeleted)
}

func (s *SpecializationService) GetSpecialization(ctx context.Context, id uuid.UUID) (*models.Specialization, error) {
	return s.repo.GetSpecialization(ctx, id)
}

func (s *SpecializationService) CreateSpecialization(ctx context.Context, name string) (*models.Specialization, error) {
	item := models.NewSpecialization(uuid.NewV7(), models.NewSpecializationData(name, nil))
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return s.repo.InsertSpecialization(ctx, item)
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

func (s *SpecializationService) UpdateSpecialization(ctx context.Context, id uuid.UUID, name string) (*models.Specialization, error) {
	data, err := changeState(ctx, s.transactor, s.repo, models.LogSetKindUpdate, nil, id, models.ErrUnknownSpecialization,
		func(d models.SpecializationData) (models.SpecializationData, error) {
			d.SetName(name)
			return d, nil
		})
	if err != nil {
		return nil, err
	}
	return models.NewSpecialization(id, data), nil
}

func (s *SpecializationService) DeleteSpecialization(ctx context.Context, id uuid.UUID) error {
	_, err := softDelete(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownSpecialization)
	return err
}

func (s *SpecializationService) RestoreSpecialization(ctx context.Context, id uuid.UUID) (*models.Specialization, error) {
	data, err := restore(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownSpecialization)
	if err != nil {
		return nil, err
	}
	return models.NewSpecialization(id, data), nil
}

// GetHistory история специальности
func (s *SpecializationService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.SpecializationData], error) {
	return entityHistory(ctx, s.repo, id, models.ErrUnknownSpecialization)
}
