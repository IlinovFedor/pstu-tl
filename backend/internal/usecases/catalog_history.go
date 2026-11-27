package usecases

import (
	"context"
	"encoding/binary"
	"fmt"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Адаптеры справочников, годов, экспортов и отчётов к ядру отката (HistoryService).
// Лог у них читается по id сущности, год не нужен. Жёстких проверок нет, поэтому Write-точка
// это просто Apply*Actions репозитория

// entityLog DomainLog поверх функций репозитория: лог по id сущности, откат через apply
type entityLog[A models.StackAction, S any] struct {
	name        string
	byOperation func(ctx context.Context, operationID uuid.UUID) ([]A, error)
	byEntity    func(ctx context.Context, id uuid.UUID) ([]A, error)
	entityID    func(a A) uuid.UUID
	operationID func(a A) uuid.UUID
	state       func(a A) S
	// removed состояние после отката создания: last с deletedAt = now
	removed func(last S, now time.Time) S
	// action откатное действие, которое приводит сущность entityID в state
	action func(id, operationID uuid.UUID, revertsActionID *uuid.UUID, entityID uuid.UUID, state S) *A
	apply  func(ctx context.Context, actions []*A) error
}

func (l entityLog[A, S]) ActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]A, error) {
	actions, err := l.byOperation(ctx, operationID)
	if err != nil {
		return nil, fmt.Errorf("failed to get %s actions: %w", l.name, err)
	}
	return actions, nil
}

func (l entityLog[A, S]) EntityActions(ctx context.Context, _ *models.Operation, ids []uuid.UUID) (map[uuid.UUID][]A, error) {
	res := make(map[uuid.UUID][]A, len(ids))
	for _, id := range ids {
		actions, err := l.byEntity(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("failed to get %s actions: %w", l.name, err)
		}
		res[id] = actions
	}
	return res, nil
}

func (l entityLog[A, S]) EntityID(a A) uuid.UUID    { return l.entityID(a) }
func (l entityLog[A, S]) OperationID(a A) uuid.UUID { return l.operationID(a) }
func (l entityLog[A, S]) State(a A) S               { return l.state(a) }

func (l entityLog[A, S]) Removed(_ uuid.UUID, last S, now time.Time) S {
	return l.removed(last, now)
}

func (l entityLog[A, S]) WriteReverts(ctx context.Context, op *models.Operation, reverts []RevertState[S]) error {
	actions := make([]*A, 0, len(reverts))
	for _, r := range reverts {
		actions = append(actions, l.action(uuid.NewV7(), op.Id(), &r.RevertsActionID, r.EntityID, r.State))
	}
	if err := l.apply(ctx, actions); err != nil {
		return fmt.Errorf("failed to apply %s actions: %w", l.name, err)
	}
	return nil
}

// --- Справочники с именем ---

// NewFacultyHistory домен факультетов
func NewFacultyHistory(repo FacultyRepository) HistoryDomain {
	return NewHistoryDomain[models.FacultyAction, models.Faculty](entityLog[models.FacultyAction, models.Faculty]{
		name:        "faculty",
		byOperation: repo.GetFacultyActionsByOperation,
		byEntity:    repo.GetFacultyActions,
		entityID:    models.FacultyAction.FacultyID,
		operationID: models.FacultyAction.OperationID,
		state:       models.FacultyAction.NewFaculty,
		removed: func(last models.Faculty, now time.Time) models.Faculty {
			last.SetDeletedAt(&now)
			return last
		},
		action: func(id, opID uuid.UUID, reverts *uuid.UUID, entityID uuid.UUID, s models.Faculty) *models.FacultyAction {
			return models.NewFacultyAction(id, opID, reverts, entityID, s.Name(), s.DeletedAt())
		},
		apply: repo.ApplyFacultyActions,
	})
}

// NewDepartmentHistory домен кафедр
func NewDepartmentHistory(repo DepartmentRepository) HistoryDomain {
	return NewHistoryDomain[models.DepartmentAction, models.Department](entityLog[models.DepartmentAction, models.Department]{
		name:        "department",
		byOperation: repo.GetDepartmentActionsByOperation,
		byEntity:    repo.GetDepartmentActions,
		entityID:    models.DepartmentAction.DepartmentID,
		operationID: models.DepartmentAction.OperationID,
		state:       models.DepartmentAction.NewDepartment,
		removed: func(last models.Department, now time.Time) models.Department {
			last.SetDeletedAt(&now)
			return last
		},
		action: func(id, opID uuid.UUID, reverts *uuid.UUID, entityID uuid.UUID, s models.Department) *models.DepartmentAction {
			return models.NewDepartmentAction(id, opID, reverts, entityID, s.Name(), s.DeletedAt())
		},
		apply: repo.ApplyDepartmentActions,
	})
}

// NewDisciplineHistory домен дисциплин
func NewDisciplineHistory(repo DisciplineRepository) HistoryDomain {
	return NewHistoryDomain[models.DisciplineAction, models.Discipline](entityLog[models.DisciplineAction, models.Discipline]{
		name:        "discipline",
		byOperation: repo.GetDisciplineActionsByOperation,
		byEntity:    repo.GetDisciplineActions,
		entityID:    models.DisciplineAction.DisciplineID,
		operationID: models.DisciplineAction.OperationID,
		state:       models.DisciplineAction.NewDiscipline,
		removed: func(last models.Discipline, now time.Time) models.Discipline {
			last.SetDeletedAt(&now)
			return last
		},
		action: func(id, opID uuid.UUID, reverts *uuid.UUID, entityID uuid.UUID, s models.Discipline) *models.DisciplineAction {
			return models.NewDisciplineAction(id, opID, reverts, entityID, s.Name(), s.DeletedAt())
		},
		apply: repo.ApplyDisciplineActions,
	})
}

// NewSpecializationHistory домен специальностей (и программ аспирантуры)
func NewSpecializationHistory(repo SpecializationRepository) HistoryDomain {
	return NewHistoryDomain[models.SpecializationAction, models.Specialization](entityLog[models.SpecializationAction, models.Specialization]{
		name:        "specialization",
		byOperation: repo.GetSpecializationActionsByOperation,
		byEntity:    repo.GetSpecializationActions,
		entityID:    models.SpecializationAction.SpecializationID,
		operationID: models.SpecializationAction.OperationID,
		state:       models.SpecializationAction.NewSpecialization,
		removed: func(last models.Specialization, now time.Time) models.Specialization {
			last.SetDeletedAt(&now)
			return last
		},
		action: func(id, opID uuid.UUID, reverts *uuid.UUID, entityID uuid.UUID, s models.Specialization) *models.SpecializationAction {
			return models.NewSpecializationAction(id, opID, reverts, entityID, s.Name(), s.DeletedAt())
		},
		apply: repo.ApplySpecializationActions,
	})
}

// --- Группы и преподаватели ---

// NewGroupHistory домен групп: состояние это *models.StudentGroup или *models.PostgraduateGroup
func NewGroupHistory(repo GroupRepository) HistoryDomain {
	return NewHistoryDomain[models.GroupAction, models.Group](entityLog[models.GroupAction, models.Group]{
		name:        "group",
		byOperation: repo.GetGroupActionsByOperation,
		byEntity:    repo.GetGroupActions,
		entityID:    models.GroupAction.GroupID,
		operationID: models.GroupAction.OperationID,
		state:       models.GroupAction.NewGroup,
		removed: func(last models.Group, now time.Time) models.Group {
			return models.GroupWithDeletedAt(last, &now)
		},
		action: func(id, opID uuid.UUID, reverts *uuid.UUID, _ uuid.UUID, s models.Group) *models.GroupAction {
			return models.NewGroupActionOf(id, opID, reverts, s)
		},
		apply: repo.ApplyGroupActions,
	})
}

// NewTeacherHistory домен преподавателей
func NewTeacherHistory(repo TeacherRepository) HistoryDomain {
	return NewHistoryDomain[models.TeacherAction, models.Teacher](entityLog[models.TeacherAction, models.Teacher]{
		name:        "teacher",
		byOperation: repo.GetTeacherActionsByOperation,
		byEntity:    repo.GetTeacherActions,
		entityID:    models.TeacherAction.TeacherID,
		operationID: models.TeacherAction.OperationID,
		state:       models.TeacherAction.NewTeacher,
		removed: func(last models.Teacher, now time.Time) models.Teacher {
			last.SetDeletedAt(&now)
			return last
		},
		action: func(id, opID uuid.UUID, reverts *uuid.UUID, entityID uuid.UUID, s models.Teacher) *models.TeacherAction {
			return models.NewTeacherAction(id, opID, reverts, entityID, s.Name(), s.Job(), s.Wage(), s.DeletedAt())
		},
		apply: repo.ApplyTeacherActions,
	})
}

// --- Годы ---

// yearEntityID id года для ядра отката: ядро ведёт сущности по uuid, а ключ года это его номер.
// Номер кладётся в последние 8 байт, остальные нули (не пересекается с v7)
func yearEntityID(name int) uuid.UUID {
	var id uuid.UUID
	binary.BigEndian.PutUint64(id[8:], uint64(name))
	return id
}

func yearNameOf(id uuid.UUID) int {
	return int(binary.BigEndian.Uint64(id[8:]))
}

// NewYearHistory домен учебных годов
func NewYearHistory(repo YearRepository) HistoryDomain {
	return NewHistoryDomain[models.YearAction, models.Year](entityLog[models.YearAction, models.Year]{
		name:        "year",
		byOperation: repo.GetYearActionsByOperation,
		byEntity: func(ctx context.Context, id uuid.UUID) ([]models.YearAction, error) {
			return repo.GetYearActions(ctx, yearNameOf(id))
		},
		entityID:    func(a models.YearAction) uuid.UUID { return yearEntityID(a.Name()) },
		operationID: models.YearAction.OperationID,
		state:       models.YearAction.NewYear,
		removed: func(last models.Year, now time.Time) models.Year {
			last.SetDeletedAt(&now)
			return last
		},
		action: func(id, opID uuid.UUID, reverts *uuid.UUID, _ uuid.UUID, s models.Year) *models.YearAction {
			return models.NewYearActionOf(id, opID, reverts, s)
		},
		apply: repo.ApplyYearActions,
	})
}

// --- Экспорты и отчёты ---

// NewFileExportHistory домен файлов экспорта: состояние файла это deletedAt
func NewFileExportHistory(repo FileExportRepository) HistoryDomain {
	return NewHistoryDomain[models.FileExportAction, *time.Time](entityLog[models.FileExportAction, *time.Time]{
		name:        "file export",
		byOperation: repo.GetFileExportActionsByOperation,
		byEntity:    repo.GetFileExportActions,
		entityID:    models.FileExportAction.FileExportID,
		operationID: models.FileExportAction.OperationID,
		state:       models.FileExportAction.NewDeletedAt,
		removed:     func(_ *time.Time, now time.Time) *time.Time { return &now },
		action: func(id, opID uuid.UUID, reverts *uuid.UUID, fileID uuid.UUID, s *time.Time) *models.FileExportAction {
			return models.NewFileExportAction(id, opID, fileID, reverts, s)
		},
		apply: repo.ApplyFileExportActions,
	})
}

// NewFileReportHistory домен файлов индивидуальной нагрузки: состояние файла это deletedAt
func NewFileReportHistory(repo FileReportRepository) HistoryDomain {
	return NewHistoryDomain[models.FileReportAction, *time.Time](entityLog[models.FileReportAction, *time.Time]{
		name:        "file report",
		byOperation: repo.GetFileReportActionsByOperation,
		byEntity:    repo.GetFileReportActions,
		entityID:    models.FileReportAction.FileReportID,
		operationID: models.FileReportAction.OperationID,
		state:       models.FileReportAction.NewDeletedAt,
		removed:     func(_ *time.Time, now time.Time) *time.Time { return &now },
		action: func(id, opID uuid.UUID, reverts *uuid.UUID, fileID uuid.UUID, s *time.Time) *models.FileReportAction {
			return models.NewFileReportAction(id, opID, fileID, reverts, s)
		},
		apply: repo.ApplyFileReportActions,
	})
}
