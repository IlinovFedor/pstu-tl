package usecases

import (
	"context"
	"fmt"
	"slices"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// YearTeacherService состав года: человек в учебном году с должностью и ставкой этого года. Строку находят
// по (год, пользователь). Каждый вызов, который пишет, - один LogSet года строки; откат через LogSetService.
// Год и пользователь, которых нет, отсекают внешние ключи (models.ErrUnknownYear, models.ErrUnknownUser)
type YearTeacherService struct {
	transactor  Transactor
	repo        YearTeacherRepository
	recordsRepo RecordsRepository
}

func NewYearTeacherService(transactor Transactor, repo YearTeacherRepository, recordsRepo RecordsRepository) *YearTeacherService {
	return &YearTeacherService{transactor: transactor, repo: repo, recordsRepo: recordsRepo}
}

// GetYearTeachers состав года; showDeleted - и удалённые из состава строки. Года нет - models.ErrUnknownYear
func (s *YearTeacherService) GetYearTeachers(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.YearTeacher, error) {
	teachers, err := s.repo.GetYearTeachers(ctx, yearID)
	if err != nil || showDeleted {
		return teachers, err
	}
	return slices.DeleteFunc(teachers, func(t models.YearTeacher) bool { return t.DeletedAt() != nil }), nil
}

// GetYearTeacher строка состава года пользователя, удалённая тоже; нет - models.ErrUnknownYearTeacher
func (s *YearTeacherService) GetYearTeacher(ctx context.Context, yearID, userID uuid.UUID) (*models.YearTeacher, error) {
	return s.repo.GetYearTeacher(ctx, yearID, userID)
}

// CreateYearTeacher добавляет пользователя в состав года. Не заданные должность и ставка берутся из последней
// строки человека в других годах (models.YearTeacherDefaults; строк нет и должность не задана -
// models.ErrJobRequired). Строка в году уже есть, в том числе
// удалённая, - models.ErrAlreadyInYear
func (s *YearTeacherService) CreateYearTeacher(ctx context.Context, yearID, userID uuid.UUID, job *models.Job, wage *models.TeacherWage) (*models.YearTeacher, error) {
	var res *models.YearTeacher
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, &yearID, func(ctx context.Context) error {
		latest, err := s.repo.GetLatestYearTeachers(ctx, []uuid.UUID{userID}, yearID)
		if err != nil {
			return err
		}
		var prev *models.YearTeacherData
		if l, ok := latest[userID]; ok {
			prev = &l
		}
		j, w, err := models.YearTeacherDefaults(job, wage, prev)
		if err != nil {
			return err
		}
		data := models.NewYearTeacherData(yearID, userID, j, w, nil)
		if err := data.Validate(); err != nil {
			return err
		}
		res = models.NewYearTeacher(uuid.NewV7(), data)
		return s.repo.InsertYearTeachers(ctx, []*models.YearTeacher{res})
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// UpdateYearTeacher заменяет должность и ставку строки; удалённая остаётся удалённой. Ставка есть ровно
// у преподавателя (models.ErrBadRequest). Стать диспетчером, когда у человека есть часы в записях года
// (в том числе удалённых), - models.ErrTeacherHasHours
func (s *YearTeacherService) UpdateYearTeacher(ctx context.Context, yearID, userID uuid.UUID, job models.Job, wage *models.TeacherWage) (*models.YearTeacher, error) {
	row, err := s.repo.GetYearTeacher(ctx, yearID, userID)
	if err != nil {
		return nil, err
	}
	data, err := changeState(ctx, s.transactor, s.repo, models.LogSetKindUpdate, &yearID, row.ID(), models.ErrUnknownYearTeacher,
		func(cur models.YearTeacherData) (models.YearTeacherData, error) {
			next := cur
			next.SetJob(job)
			next.SetWage(wage)
			if err := next.Validate(); err != nil {
				return cur, err
			}
			if cur.IsTeacher() && !next.IsTeacher() {
				if err := ensureNoHours(ctx, s.recordsRepo, yearID, []uuid.UUID{userID}); err != nil {
					return cur, err
				}
			}
			return next, nil
		})
	if err != nil {
		return nil, err
	}
	return models.NewYearTeacher(row.ID(), data), nil
}

// DeleteYearTeacher удаляет человека из состава года (мягко). Часы в записях остаются: у записей появляется
// мягкая ошибка models.RecordIssueDeletedYearTeacher
func (s *YearTeacherService) DeleteYearTeacher(ctx context.Context, yearID, userID uuid.UUID) error {
	row, err := s.repo.GetYearTeacher(ctx, yearID, userID)
	if err != nil {
		return err
	}
	_, err = softDelete(ctx, s.transactor, s.repo, &yearID, row.ID(), models.ErrUnknownYearTeacher)
	return err
}

// RestoreYearTeacher восстанавливает человека в составе года
func (s *YearTeacherService) RestoreYearTeacher(ctx context.Context, yearID, userID uuid.UUID) (*models.YearTeacher, error) {
	row, err := s.repo.GetYearTeacher(ctx, yearID, userID)
	if err != nil {
		return nil, err
	}
	data, err := restore(ctx, s.transactor, s.repo, &yearID, row.ID(), models.ErrUnknownYearTeacher)
	if err != nil {
		return nil, err
	}
	return models.NewYearTeacher(row.ID(), data), nil
}

// GetHistory история строки состава года
func (s *YearTeacherService) GetHistory(ctx context.Context, yearID, userID uuid.UUID) ([]models.LogEntry[models.YearTeacherData], error) {
	row, err := s.repo.GetYearTeacher(ctx, yearID, userID)
	if err != nil {
		return nil, err
	}
	return entityHistory(ctx, s.repo, row.ID(), models.ErrUnknownYearTeacher)
}

// ensureNoHours у userIDs нет часов в записях года yearID, в том числе удалённых; иначе
// models.ErrTeacherHasHours
func ensureNoHours(ctx context.Context, records RecordsRepository, yearID uuid.UUID, userIDs []uuid.UUID) error {
	if len(userIDs) == 0 {
		return nil
	}
	withHours, err := records.GetUsersWithHours(ctx, yearID, userIDs)
	if err != nil {
		return err
	}
	if len(withHours) > 0 {
		return fmt.Errorf("%w: %v in year %v", models.ErrTeacherHasHours, withHours, yearID)
	}
	return nil
}
