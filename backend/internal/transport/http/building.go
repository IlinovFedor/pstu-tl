package httptransport

import (
	"context"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

func buildingData(d models.BuildingData) api.BuildingData {
	return api.BuildingData{Name: d.Name(), DeletedAt: api.NewNilDateTimeFromPtr(d.DeletedAt())}
}

func buildingResponse(f *models.Building) *api.BuildingResponse {
	return &api.BuildingResponse{ID: f.ID(), Name: f.Name(), DeletedAt: api.NewNilDateTimeFromPtr(f.DeletedAt())}
}

func (h *Handler) GetBuildings(ctx context.Context, params api.GetBuildingsParams) (api.GetBuildingsRes, error) {
	items, err := h.s.Buildings.GetBuildings(ctx, showDeleted(params.ShowDeleted))
	if err != nil {
		return nil, err
	}
	res := make(api.GetBuildingsOKApplicationJSON, 0, len(items))
	for _, item := range items {
		res = append(res, *buildingResponse(&item))
	}
	return &res, nil
}

func (h *Handler) GetBuilding(ctx context.Context, params api.GetBuildingParams) (api.GetBuildingRes, error) {
	item, err := h.s.Buildings.GetBuilding(ctx, params.BuildingId)
	if err != nil {
		return nil, err
	}
	return buildingResponse(item), nil
}

func (h *Handler) CreateBuilding(ctx context.Context, req *api.BuildingBase) (api.CreateBuildingRes, error) {
	item, err := h.s.Buildings.CreateBuilding(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	return buildingResponse(item), nil
}

func (h *Handler) UpdateBuilding(ctx context.Context, req *api.BuildingBase, params api.UpdateBuildingParams) (api.UpdateBuildingRes, error) {
	item, err := h.s.Buildings.UpdateBuilding(ctx, params.BuildingId, req.Name)
	if err != nil {
		return nil, err
	}
	return buildingResponse(item), nil
}

func (h *Handler) DeleteBuilding(ctx context.Context, params api.DeleteBuildingParams) (api.DeleteBuildingRes, error) {
	if err := h.s.Buildings.DeleteBuilding(ctx, params.BuildingId); err != nil {
		return nil, err
	}
	return &api.DeleteBuildingNoContent{}, nil
}

func (h *Handler) RestoreBuilding(ctx context.Context, params api.RestoreBuildingParams) (api.RestoreBuildingRes, error) {
	item, err := h.s.Buildings.RestoreBuilding(ctx, params.BuildingId)
	if err != nil {
		return nil, err
	}
	return buildingResponse(item), nil
}

// buildingLogChange изменение корпуса: entity.name - имя после операции
func buildingLogChange(l models.Log[models.BuildingData]) api.BuildingLogChange {
	res := api.BuildingLogChange{
		EntityType: api.LogEntityTypeBuilding,
		Entity:     api.EntityRef{ID: l.EntityID(), Name: l.New().Name()},
		Prev:       api.NilBuildingData{Null: true},
		New:        buildingData(l.New()),
	}
	if prev, ok := l.Prev(); ok {
		res.Prev = api.NewNilBuildingData(buildingData(prev))
	}
	return res
}

func (h *Handler) GetBuildingHistory(ctx context.Context, params api.GetBuildingHistoryParams) (api.GetBuildingHistoryRes, error) {
	if _, err := h.s.Buildings.GetBuilding(ctx, params.BuildingId); err != nil {
		return nil, err
	}
	entries, err := h.s.Buildings.GetHistory(ctx, params.BuildingId)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(entries, func(e models.LogEntry[models.BuildingData]) (api.BuildingLogEntry, error) {
		ls, err := logSetSummary(ctx, r, e.LogSet)
		c := buildingLogChange(e.Log)
		return api.BuildingLogEntry{LogSet: ls, EntityType: c.EntityType, Entity: c.Entity, Prev: c.Prev, New: c.New}, err
	})
	if err != nil {
		return nil, err
	}
	out := api.GetBuildingHistoryOKApplicationJSON(res)
	return &out, nil
}
