package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// FacultyService CRUD факультетов. Каждый вызов, который пишет, - один LogSet без года; откат через LogSetService
type FacultyService struct {
	transactor Transactor
	repo       FacultyRepository
}

func NewFacultyService(transactor Transactor, repo FacultyRepository) *FacultyService {
	return &FacultyService{transactor: transactor, repo: repo}
}

func (s *FacultyService) GetFaculties(ctx context.Context, showDeleted bool) ([]models.Faculty, error) {
	return s.repo.GetFaculties(ctx, showDeleted)
}

func (s *FacultyService) GetFaculty(ctx context.Context, id uuid.UUID) (*models.Faculty, error) {
	return s.repo.GetFaculty(ctx, id)
}

func (s *FacultyService) CreateFaculty(ctx context.Context, name string) (*models.Faculty, error) {
	item := models.NewFaculty(uuid.NewV7(), models.NewFacultyData(name, nil))
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return s.repo.InsertFaculty(ctx, item)
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

func (s *FacultyService) UpdateFaculty(ctx context.Context, id uuid.UUID, name string) (*models.Faculty, error) {
	data, err := changeState(ctx, s.transactor, s.repo, models.LogSetKindUpdate, nil, id, models.ErrUnknownFaculty,
		func(d models.FacultyData) (models.FacultyData, error) {
			d.SetName(name)
			return d, nil
		})
	if err != nil {
		return nil, err
	}
	return models.NewFaculty(id, data), nil
}

func (s *FacultyService) DeleteFaculty(ctx context.Context, id uuid.UUID) error {
	_, err := softDelete(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownFaculty)
	return err
}

func (s *FacultyService) RestoreFaculty(ctx context.Context, id uuid.UUID) (*models.Faculty, error) {
	data, err := restore(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownFaculty)
	if err != nil {
		return nil, err
	}
	return models.NewFaculty(id, data), nil
}

// GetHistory история факультета
func (s *FacultyService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.FacultyData], error) {
	return entityHistory(ctx, s.repo, id, models.ErrUnknownFaculty)
}
