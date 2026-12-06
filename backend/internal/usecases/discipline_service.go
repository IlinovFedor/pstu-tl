package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// DisciplineService CRUD дисциплин. Каждый вызов, который пишет, - один LogSet без года; откат через LogSetService
type DisciplineService struct {
	transactor Transactor
	repo       DisciplineRepository
}

func NewDisciplineService(transactor Transactor, repo DisciplineRepository) *DisciplineService {
	return &DisciplineService{transactor: transactor, repo: repo}
}

func (s *DisciplineService) GetDisciplines(ctx context.Context, showDeleted bool) ([]models.Discipline, error) {
	return s.repo.GetDisciplines(ctx, showDeleted)
}

func (s *DisciplineService) GetDiscipline(ctx context.Context, id uuid.UUID) (*models.Discipline, error) {
	return s.repo.GetDiscipline(ctx, id)
}

func (s *DisciplineService) CreateDiscipline(ctx context.Context, name string) (*models.Discipline, error) {
	item := models.NewDiscipline(uuid.NewV7(), models.NewDisciplineData(name, nil))
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return s.repo.InsertDiscipline(ctx, item)
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

func (s *DisciplineService) UpdateDiscipline(ctx context.Context, id uuid.UUID, name string) (*models.Discipline, error) {
	data, err := changeState(ctx, s.transactor, s.repo, models.LogSetKindUpdate, nil, id, models.ErrUnknownDiscipline,
		func(d models.DisciplineData) (models.DisciplineData, error) {
			d.SetName(name)
			return d, nil
		})
	if err != nil {
		return nil, err
	}
	return models.NewDiscipline(id, data), nil
}

func (s *DisciplineService) DeleteDiscipline(ctx context.Context, id uuid.UUID) error {
	_, err := softDelete(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownDiscipline)
	return err
}

func (s *DisciplineService) RestoreDiscipline(ctx context.Context, id uuid.UUID) (*models.Discipline, error) {
	data, err := restore(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownDiscipline)
	if err != nil {
		return nil, err
	}
	return models.NewDiscipline(id, data), nil
}

// GetHistory история дисциплины
func (s *DisciplineService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.DisciplineData], error) {
	return entityHistory(ctx, s.repo, id, models.ErrUnknownDiscipline)
}
