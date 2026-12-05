package httptransport

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

// appendLogChanges добавляет к dst изменения одного домена: change - изменение домена, wrap - вариант LogChange
func appendLogChanges[D, C any](
	dst []api.LogChange,
	logs []models.Log[D],
	change func(models.Log[D]) (C, error),
	wrap func(C) api.LogChange,
) ([]api.LogChange, error) {
	for _, l := range logs {
		c, err := change(l)
		if err != nil {
			return nil, err
		}
		dst = append(dst, wrap(c))
	}
	return dst, nil
}

// noErr изменение домена, которое собирается без ошибок
func noErr[T, R any](f func(T) R) func(T) (R, error) {
	return func(v T) (R, error) { return f(v), nil }
}

// logSetResponse операция со всеми изменениями (LogSet): по одному изменению на сущность во всех доменах
func logSetResponse(ctx context.Context, r *refs, ls models.LogSet, c *usecases.LogSetChanges) (*api.LogSet, error) {
	summary, err := logSetSummary(ctx, r, ls)
	if err != nil {
		return nil, err
	}
	changes := []api.LogChange{}
	// TODO: изменения FileExports и FileReports не попадают в ответ: в LogEntityType спеки нет их типов
	for _, add := range []func() error{
		func() (err error) {
			changes, err = appendLogChanges(changes, c.Faculties, noErr(facultyLogChange), api.NewFacultyLogChangeLogChange)
			return err
		},
		func() (err error) {
			changes, err = appendLogChanges(changes, c.Departments, noErr(departmentLogChange), api.NewDepartmentLogChangeLogChange)
			return err
		},
		func() (err error) {
			changes, err = appendLogChanges(changes, c.Buildings, noErr(buildingLogChange), api.NewBuildingLogChangeLogChange)
			return err
		},
		func() (err error) {
			changes, err = appendLogChanges(changes, c.Classrooms, noErr(classroomLogChange), api.NewClassroomLogChangeLogChange)
			return err
		},
		func() (err error) {
			changes, err = appendLogChanges(changes, c.Disciplines, noErr(disciplineLogChange), api.NewDisciplineLogChangeLogChange)
			return err
		},
		func() (err error) {
			changes, err = appendLogChanges(changes, c.Specializations, noErr(specializationLogChange), api.NewSpecializationLogChangeLogChange)
			return err
		},
		func() (err error) {
			changes, err = appendLogChanges(changes, c.Groups, func(l models.Log[models.GroupData]) (api.GroupLogChange, error) {
				return groupLogChange(ctx, r, l)
			}, api.NewGroupLogChangeLogChange)
			return err
		},
		func() (err error) {
			changes, err = appendLogChanges(changes, c.Users, userLogChange, api.NewUserLogChangeLogChange)
			return err
		},
		func() (err error) {
			changes, err = appendLogChanges(changes, c.Years, noErr(yearLogChange), api.NewYearLogChangeLogChange)
			return err
		},
		func() (err error) {
			changes, err = appendLogChanges(changes, c.Records, func(l models.Log[models.RecordData]) (api.RecordLogChange, error) {
				return recordLogChange(ctx, r, l)
			}, api.NewRecordLogChangeLogChange)
			return err
		},
		func() (err error) {
			changes, err = appendLogChanges(changes, c.FileImports, noErr(fileImportLogChange), api.NewFileImportLogChangeLogChange)
			return err
		},
	} {
		if err := add(); err != nil {
			return nil, err
		}
	}
	return &api.LogSet{
		ID:              summary.ID,
		Author:          summary.Author,
		Kind:            summary.Kind,
		YearId:          summary.YearId,
		RevertsLogSetId: summary.RevertsLogSetId,
		Changes:         changes,
	}, nil
}

// logSetResult операция id со всеми изменениями
func (h *Handler) logSetResult(ctx context.Context, id uuid.UUID) (*api.LogSet, error) {
	ls, changes, err := h.s.LogSets.GetLogSet(ctx, id)
	if err != nil {
		return nil, err
	}
	return logSetResponse(ctx, h.refs(), *ls, changes)
}
