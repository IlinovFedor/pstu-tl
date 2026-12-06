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
	// TODO: изменения FileExports и FileReports не попадают в ответ: в LogEntityType спеки нет их типов.
	// changesCount ленты (GetLogSets) их считает, поэтому может быть больше длины changes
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
			changes, err = appendLogChanges(changes, c.YearTeachers, func(l models.Log[models.YearTeacherData]) (api.YearTeacherLogChange, error) {
				return yearTeacherLogChange(ctx, r, l)
			}, api.NewYearTeacherLogChangeLogChange)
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

// logSetFeedItem операция в ленте: LogSetSummary и число изменений
func logSetFeedItem(ctx context.Context, r *refs, item models.LogSetFeedItem) (api.LogSetFeedItem, error) {
	summary, err := logSetSummary(ctx, r, item.LogSet)
	if err != nil {
		return api.LogSetFeedItem{}, err
	}
	return api.LogSetFeedItem{
		ID:              summary.ID,
		Author:          summary.Author,
		Kind:            summary.Kind,
		YearId:          summary.YearId,
		RevertsLogSetId: summary.RevertsLogSetId,
		ChangesCount:    item.ChangesCount(),
	}, nil
}

// GetLogSets лента операций года от новых к старым; без yearId - лента справочников.
// Неизвестный год не проверяется: в спеке у ленты нет 404, его лента просто пуста
func (h *Handler) GetLogSets(ctx context.Context, params api.GetLogSetsParams) (api.GetLogSetsRes, error) {
	var yearID *uuid.UUID
	if id, ok := params.YearId.Get(); ok {
		yearID = &id
	}
	items, err := h.s.LogSets.GetLogSets(ctx, yearID)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(items, func(item models.LogSetFeedItem) (api.LogSetFeedItem, error) {
		return logSetFeedItem(ctx, r, item)
	})
	if err != nil {
		return nil, err
	}
	feed := api.GetLogSetsOKApplicationJSON(res)
	return &feed, nil
}

// GetLogSet операция со всеми изменениями
func (h *Handler) GetLogSet(ctx context.Context, params api.GetLogSetParams) (api.GetLogSetRes, error) {
	return h.logSetResult(ctx, params.LogSetId)
}

// RevertLogSet откатывает операцию и возвращает операцию отката со всеми изменениями
func (h *Handler) RevertLogSet(ctx context.Context, params api.RevertLogSetParams) (api.RevertLogSetRes, error) {
	logSet, err := h.s.LogSets.Revert(ctx, params.LogSetId)
	if err != nil {
		return nil, err
	}
	return h.logSetResult(ctx, logSet.ID())
}
