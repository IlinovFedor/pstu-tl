package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// BuildingService CRUD корпусов. Каждый вызов, который пишет, - один LogSet без года; откат через LogSetService
type BuildingService struct {
	transactor Transactor
	repo       BuildingRepository
}

func NewBuildingService(transactor Transactor, repo BuildingRepository) *BuildingService {
	return &BuildingService{transactor: transactor, repo: repo}
}

func (s *BuildingService) GetBuildings(ctx context.Context, showDeleted bool) ([]models.Building, error) {
	return s.repo.GetBuildings(ctx, showDeleted)
}

func (s *BuildingService) GetBuilding(ctx context.Context, id uuid.UUID) (*models.Building, error) {
	return s.repo.GetBuilding(ctx, id)
}

func (s *BuildingService) CreateBuilding(ctx context.Context, name string) (*models.Building, error) {
	item := models.NewBuilding(uuid.NewV7(), models.NewBuildingData(name, nil))
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return s.repo.InsertBuilding(ctx, item)
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

func (s *BuildingService) UpdateBuilding(ctx context.Context, id uuid.UUID, name string) (*models.Building, error) {
	data, err := changeState(ctx, s.transactor, s.repo, models.LogSetKindUpdate, nil, id, models.ErrUnknownBuilding,
		func(d models.BuildingData) (models.BuildingData, error) {
			d.SetName(name)
			return d, nil
		})
	if err != nil {
		return nil, err
	}
	return models.NewBuilding(id, data), nil
}

func (s *BuildingService) DeleteBuilding(ctx context.Context, id uuid.UUID) error {
	_, err := softDelete(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownBuilding)
	return err
}

func (s *BuildingService) RestoreBuilding(ctx context.Context, id uuid.UUID) (*models.Building, error) {
	data, err := restore(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownBuilding)
	if err != nil {
		return nil, err
	}
	return models.NewBuilding(id, data), nil
}

// GetHistory история корпуса
func (s *BuildingService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.BuildingData], error) {
	return entityHistory(ctx, s.repo, id, models.ErrUnknownBuilding)
}
