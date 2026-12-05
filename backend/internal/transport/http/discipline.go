package httptransport

import (
	"context"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

func disciplineData(d models.DisciplineData) api.DisciplineData {
	return api.DisciplineData{Name: d.Name(), DeletedAt: api.NewNilDateTimeFromPtr(d.DeletedAt())}
}

func disciplineResponse(f *models.Discipline) *api.DisciplineResponse {
	return &api.DisciplineResponse{ID: f.ID(), Name: f.Name(), DeletedAt: api.NewNilDateTimeFromPtr(f.DeletedAt())}
}

func (h *Handler) GetDisciplines(ctx context.Context, params api.GetDisciplinesParams) (api.GetDisciplinesRes, error) {
	items, err := h.s.Disciplines.GetDisciplines(ctx, showDeleted(params.ShowDeleted))
	if err != nil {
		return nil, err
	}
	res := make(api.GetDisciplinesOKApplicationJSON, 0, len(items))
	for _, item := range items {
		res = append(res, *disciplineResponse(&item))
	}
	return &res, nil
}

func (h *Handler) GetDiscipline(ctx context.Context, params api.GetDisciplineParams) (api.GetDisciplineRes, error) {
	item, err := h.s.Disciplines.GetDiscipline(ctx, params.DisciplineId)
	if err != nil {
		return nil, err
	}
	return disciplineResponse(item), nil
}

func (h *Handler) CreateDiscipline(ctx context.Context, req *api.DisciplineBase) (api.CreateDisciplineRes, error) {
	item, err := h.s.Disciplines.CreateDiscipline(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	return disciplineResponse(item), nil
}

func (h *Handler) UpdateDiscipline(ctx context.Context, req *api.DisciplineBase, params api.UpdateDisciplineParams) (api.UpdateDisciplineRes, error) {
	item, err := h.s.Disciplines.UpdateDiscipline(ctx, params.DisciplineId, req.Name)
	if err != nil {
		return nil, err
	}
	return disciplineResponse(item), nil
}

func (h *Handler) DeleteDiscipline(ctx context.Context, params api.DeleteDisciplineParams) (api.DeleteDisciplineRes, error) {
	if err := h.s.Disciplines.DeleteDiscipline(ctx, params.DisciplineId); err != nil {
		return nil, err
	}
	return &api.DeleteDisciplineNoContent{}, nil
}

func (h *Handler) RestoreDiscipline(ctx context.Context, params api.RestoreDisciplineParams) (api.RestoreDisciplineRes, error) {
	item, err := h.s.Disciplines.RestoreDiscipline(ctx, params.DisciplineId)
	if err != nil {
		return nil, err
	}
	return disciplineResponse(item), nil
}

// disciplineLogChange изменение дисциплины: entity.name - имя после операции
func disciplineLogChange(l models.Log[models.DisciplineData]) api.DisciplineLogChange {
	res := api.DisciplineLogChange{
		EntityType: api.LogEntityTypeDiscipline,
		Entity:     api.EntityRef{ID: l.EntityID(), Name: l.New().Name()},
		Prev:       api.NilDisciplineData{Null: true},
		New:        disciplineData(l.New()),
	}
	if prev, ok := l.Prev(); ok {
		res.Prev = api.NewNilDisciplineData(disciplineData(prev))
	}
	return res
}

func (h *Handler) GetDisciplineHistory(ctx context.Context, params api.GetDisciplineHistoryParams) (api.GetDisciplineHistoryRes, error) {
	if _, err := h.s.Disciplines.GetDiscipline(ctx, params.DisciplineId); err != nil {
		return nil, err
	}
	entries, err := h.s.Disciplines.GetHistory(ctx, params.DisciplineId)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(entries, func(e models.LogEntry[models.DisciplineData]) (api.DisciplineLogEntry, error) {
		ls, err := logSetSummary(ctx, r, e.LogSet)
		c := disciplineLogChange(e.Log)
		return api.DisciplineLogEntry{LogSet: ls, EntityType: c.EntityType, Entity: c.Entity, Prev: c.Prev, New: c.New}, err
	})
	if err != nil {
		return nil, err
	}
	out := api.GetDisciplineHistoryOKApplicationJSON(res)
	return &out, nil
}
