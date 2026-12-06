package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// ClassroomService CRUD аудиторий. Каждый вызов, который пишет, - один LogSet без года; откат через LogSetService.
// Несуществующий корпус - models.ErrUnknownBuilding; удалённый корпус подходит
type ClassroomService struct {
	transactor   Transactor
	repo         ClassroomRepository
	buildingRepo BuildingRepository
}

func NewClassroomService(transactor Transactor, repo ClassroomRepository, buildingRepo BuildingRepository) *ClassroomService {
	return &ClassroomService{transactor: transactor, repo: repo, buildingRepo: buildingRepo}
}

func (s *ClassroomService) GetClassrooms(ctx context.Context, showDeleted bool) ([]models.Classroom, error) {
	return s.repo.GetClassrooms(ctx, showDeleted)
}

func (s *ClassroomService) GetClassroom(ctx context.Context, id uuid.UUID) (*models.Classroom, error) {
	return s.repo.GetClassroom(ctx, id)
}

func (s *ClassroomService) CreateClassroom(ctx context.Context, name string, buildingID uuid.UUID) (*models.Classroom, error) {
	item := models.NewClassroom(uuid.NewV7(), models.NewClassroomData(name, buildingID, nil))
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		if _, err := s.buildingRepo.GetBuilding(ctx, buildingID); err != nil {
			return err
		}
		return s.repo.InsertClassroom(ctx, item)
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

// UpdateClassroom меняет имя и корпус; удалённая аудитория остаётся удалённой
func (s *ClassroomService) UpdateClassroom(ctx context.Context, id uuid.UUID, name string, buildingID uuid.UUID) (*models.Classroom, error) {
	if _, err := s.buildingRepo.GetBuilding(ctx, buildingID); err != nil {
		return nil, err
	}
	data, err := changeState(ctx, s.transactor, s.repo, models.LogSetKindUpdate, nil, id, models.ErrUnknownClassroom,
		func(d models.ClassroomData) (models.ClassroomData, error) {
			d.SetName(name)
			d.SetBuildingID(buildingID)
			return d, nil
		})
	if err != nil {
		return nil, err
	}
	return models.NewClassroom(id, data), nil
}

func (s *ClassroomService) DeleteClassroom(ctx context.Context, id uuid.UUID) error {
	_, err := softDelete(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownClassroom)
	return err
}

func (s *ClassroomService) RestoreClassroom(ctx context.Context, id uuid.UUID) (*models.Classroom, error) {
	data, err := restore(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownClassroom)
	if err != nil {
		return nil, err
	}
	return models.NewClassroom(id, data), nil
}

// GetHistory история аудитории
func (s *ClassroomService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.ClassroomData], error) {
	return entityHistory(ctx, s.repo, id, models.ErrUnknownClassroom)
}
