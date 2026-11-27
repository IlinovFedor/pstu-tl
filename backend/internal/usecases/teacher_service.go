package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// TeacherService CRUD преподавателей. Каждое изменение это одна операция без года,
// откат через HistoryService.Revert
type TeacherService struct {
	ops  catalogOps
	repo TeacherRepository
}

func NewTeacherService(transactor Transactor, operationRepo OperationRepository, repo TeacherRepository) *TeacherService {
	return &TeacherService{ops: catalogOps{transactor: transactor, operationRepo: operationRepo}, repo: repo}
}

func (t *TeacherService) GetTeachers(ctx context.Context, showDeleted bool) ([]models.Teacher, error) {
	return t.repo.GetTeachers(ctx, showDeleted)
}

func (t *TeacherService) CreateTeacher(ctx context.Context,
	name string,
	job models.TeacherJob,
	wage models.TeacherWage) (*models.Teacher, error) {
	return insertEntity(ctx, t.ops, func(ctx context.Context, operationID uuid.UUID) (*models.Teacher, error) {
		return t.repo.InsertTeacher(ctx, models.NewTeacher(uuid.NewV7(), name, job, wage, nil), operationID)
	})
}

func (t *TeacherService) GetTeacher(ctx context.Context, id uuid.UUID) (*models.Teacher, error) {
	return t.repo.GetTeacher(ctx, id)
}

func (t *TeacherService) UpdateTeacher(ctx context.Context,
	id uuid.UUID,
	name string,
	job models.TeacherJob,
	wage models.TeacherWage) (*models.Teacher, error) {
	return t.change(ctx, id, func(v *models.Teacher) {
		v.SetName(name)
		v.SetJob(job)
		v.SetWage(wage)
	})
}

func (t *TeacherService) DeleteTeacher(ctx context.Context, id uuid.UUID) error {
	_, err := t.change(ctx, id, func(v *models.Teacher) { v.SetDeletedAt(deletedNow()) })
	return err
}

func (t *TeacherService) RestoreTeacher(ctx context.Context, id uuid.UUID) error {
	_, err := t.change(ctx, id, func(v *models.Teacher) { v.SetDeletedAt(nil) })
	return err
}

func (t *TeacherService) GetHistory(ctx context.Context) ([]models.TeacherAction, error) {
	return t.repo.GetTeachersActions(ctx)
}

func (t *TeacherService) GetHistoryByID(ctx context.Context, id uuid.UUID) ([]models.TeacherAction, error) {
	return t.repo.GetTeacherActions(ctx, id)
}

// change одна операция с одним действием над преподавателем
func (t *TeacherService) change(ctx context.Context, id uuid.UUID, change func(*models.Teacher)) (*models.Teacher, error) {
	return changeEntity(ctx, t.ops,
		func(ctx context.Context) (*models.Teacher, error) { return t.repo.GetTeacher(ctx, id) },
		change,
		func(actionID, operationID uuid.UUID, v *models.Teacher) *models.TeacherAction {
			return models.NewTeacherAction(actionID, operationID, nil, v.Id(), v.Name(), v.Job(), v.Wage(), v.DeletedAt())
		},
		t.repo.ApplyTeacherActions)
}
