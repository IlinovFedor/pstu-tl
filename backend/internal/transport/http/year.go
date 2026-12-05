package httptransport

import (
	"context"
	"strconv"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

func yearData(d models.YearData) api.YearData {
	return api.YearData{
		Name:               d.Name(),
		WageNormalHours:    d.WageNormalHours(),
		ExtHourlyWageTier1: d.ExtHourlyWageTier1(),
		ExtHourlyWageTier2: d.ExtHourlyWageTier2(),
		ExtHourlyWageTier3: d.ExtHourlyWageTier3(),
		WageTolerance:      d.WageTolerance(),
		DeletedAt:          api.NewNilDateTimeFromPtr(d.DeletedAt()),
	}
}

func yearResponse(y *models.Year) *api.YearResponse {
	d := yearData(y.Data())
	return &api.YearResponse{
		ID:                 y.ID(),
		Name:               d.Name,
		WageNormalHours:    d.WageNormalHours,
		ExtHourlyWageTier1: d.ExtHourlyWageTier1,
		ExtHourlyWageTier2: d.ExtHourlyWageTier2,
		ExtHourlyWageTier3: d.ExtHourlyWageTier3,
		WageTolerance:      d.WageTolerance,
		DeletedAt:          d.DeletedAt,
	}
}

func (h *Handler) GetYears(ctx context.Context, params api.GetYearsParams) (api.GetYearsRes, error) {
	items, err := h.s.Years.GetYears(ctx, showDeleted(params.ShowDeleted))
	if err != nil {
		return nil, err
	}
	res := make(api.GetYearsOKApplicationJSON, 0, len(items))
	for _, item := range items {
		res = append(res, *yearResponse(&item))
	}
	return &res, nil
}

func (h *Handler) GetYear(ctx context.Context, params api.GetYearParams) (api.GetYearRes, error) {
	item, err := h.s.Years.GetYear(ctx, params.YearId)
	if err != nil {
		return nil, err
	}
	return yearResponse(item), nil
}

func (h *Handler) CreateYear(ctx context.Context, req *api.YearRequest) (api.CreateYearRes, error) {
	item, err := h.s.Years.CreateYear(ctx, req.Name,
		req.WageNormalHours, req.ExtHourlyWageTier1, req.ExtHourlyWageTier2, req.ExtHourlyWageTier3, req.WageTolerance)
	if err != nil {
		return nil, err
	}
	return yearResponse(item), nil
}

// UpdateYear перезаписывает параметры года; номер года (name) не меняется
func (h *Handler) UpdateYear(ctx context.Context, req *api.YearParams, params api.UpdateYearParams) (api.UpdateYearRes, error) {
	item, err := h.s.Years.UpdateYear(ctx, params.YearId,
		req.WageNormalHours, req.ExtHourlyWageTier1, req.ExtHourlyWageTier2, req.ExtHourlyWageTier3, req.WageTolerance)
	if err != nil {
		return nil, err
	}
	return yearResponse(item), nil
}

func (h *Handler) DeleteYear(ctx context.Context, params api.DeleteYearParams) (api.DeleteYearRes, error) {
	if err := h.s.Years.DeleteYear(ctx, params.YearId); err != nil {
		return nil, err
	}
	return &api.DeleteYearNoContent{}, nil
}

func (h *Handler) RestoreYear(ctx context.Context, params api.RestoreYearParams) (api.RestoreYearRes, error) {
	item, err := h.s.Years.RestoreYear(ctx, params.YearId)
	if err != nil {
		return nil, err
	}
	return yearResponse(item), nil
}

// yearLogChange изменение года: entity.name - номер года строкой
func yearLogChange(l models.Log[models.YearData]) api.YearLogChange {
	res := api.YearLogChange{
		EntityType: api.LogEntityTypeYear,
		Entity:     api.EntityRef{ID: l.EntityID(), Name: strconv.Itoa(l.New().Name())},
		Prev:       api.NilYearData{Null: true},
		New:        yearData(l.New()),
	}
	if prev, ok := l.Prev(); ok {
		res.Prev = api.NewNilYearData(yearData(prev))
	}
	return res
}

func (h *Handler) GetYearHistory(ctx context.Context, params api.GetYearHistoryParams) (api.GetYearHistoryRes, error) {
	if _, err := h.s.Years.GetYear(ctx, params.YearId); err != nil {
		return nil, err
	}
	entries, err := h.s.Years.GetHistory(ctx, params.YearId)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(entries, func(e models.LogEntry[models.YearData]) (api.YearLogEntry, error) {
		ls, err := logSetSummary(ctx, r, e.LogSet)
		c := yearLogChange(e.Log)
		return api.YearLogEntry{LogSet: ls, EntityType: c.EntityType, Entity: c.Entity, Prev: c.Prev, New: c.New}, err
	})
	if err != nil {
		return nil, err
	}
	out := api.GetYearHistoryOKApplicationJSON(res)
	return &out, nil
}
