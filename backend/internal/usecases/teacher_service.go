package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// TeacherService CRUD преподавателей. Каждый вызов, который пишет, - один LogSet без года.
// Несуществующая кафедра - models.ErrUnknownDepartment; удалённая кафедра подходит
type TeacherService struct {
	transactor     Transactor
	repo           TeacherRepository
	departmentRepo DepartmentRepository
}

func NewTeacherService(transactor Transactor, repo TeacherRepository, departmentRepo DepartmentRepository) *TeacherService {
	return &TeacherService{transactor: transactor, repo: repo, departmentRepo: departmentRepo}
}

func (s *TeacherService) GetTeachers(ctx context.Context, showDeleted bool) ([]models.Teacher, error) {
	return s.repo.GetTeachers(ctx, showDeleted)
}

func (s *TeacherService) GetTeacher(ctx context.Context, id uuid.UUID) (*models.Teacher, error) {
	return s.repo.GetTeacher(ctx, id)
}

func (s *TeacherService) CreateTeacher(ctx context.Context, name string, departmentID uuid.UUID, job models.TeacherJob, wage models.TeacherWage) (*models.Teacher, error) {
	teacher := models.NewTeacher(uuid.NewV7(), models.NewTeacherData(name, departmentID, job, wage, nil))
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		if _, err := s.departmentRepo.GetDepartment(ctx, departmentID); err != nil {
			return err
		}
		return s.repo.InsertTeacher(ctx, teacher)
	})
	if err != nil {
		return nil, err
	}
	return teacher, nil
}

func (s *TeacherService) UpdateTeacher(ctx context.Context, id uuid.UUID, name string, departmentID uuid.UUID, job models.TeacherJob, wage models.TeacherWage) (*models.Teacher, error) {
	if _, err := s.departmentRepo.GetDepartment(ctx, departmentID); err != nil {
		return nil, err
	}
	data, err := changeState(ctx, s.transactor, s.repo, models.LogSetKindUpdate, nil, id, models.ErrTeacherNotFound,
		func(d models.TeacherData) (models.TeacherData, error) {
			d.SetName(name)
			d.SetDepartmentID(departmentID)
			d.SetJob(job)
			d.SetWage(wage)
			return d, nil
		})
	if err != nil {
		return nil, err
	}
	return models.NewTeacher(id, data), nil
}

func (s *TeacherService) DeleteTeacher(ctx context.Context, id uuid.UUID) error {
	_, err := softDelete(ctx, s.transactor, s.repo, nil, id, models.ErrTeacherNotFound)
	return err
}

func (s *TeacherService) RestoreTeacher(ctx context.Context, id uuid.UUID) error {
	_, err := restore(ctx, s.transactor, s.repo, nil, id, models.ErrTeacherNotFound)
	return err
}

// GetHistory история преподавателя
func (s *TeacherService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.TeacherData], error) {
	return s.repo.GetEntityLogs(ctx, id)
}
