package httptransport

import (
	"context"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

func specializationData(d models.SpecializationData) api.SpecializationData {
	return api.SpecializationData{Name: d.Name(), DeletedAt: api.NewNilDateTimeFromPtr(d.DeletedAt())}
}

func specializationResponse(f *models.Specialization) *api.SpecializationResponse {
	return &api.SpecializationResponse{ID: f.ID(), Name: f.Name(), DeletedAt: api.NewNilDateTimeFromPtr(f.DeletedAt())}
}

func (h *Handler) GetSpecializations(ctx context.Context, params api.GetSpecializationsParams) (api.GetSpecializationsRes, error) {
	items, err := h.s.Specializations.GetSpecializations(ctx, showDeleted(params.ShowDeleted))
	if err != nil {
		return nil, err
	}
	res := make(api.GetSpecializationsOKApplicationJSON, 0, len(items))
	for _, item := range items {
		res = append(res, *specializationResponse(&item))
	}
	return &res, nil
}

func (h *Handler) GetSpecialization(ctx context.Context, params api.GetSpecializationParams) (api.GetSpecializationRes, error) {
	item, err := h.s.Specializations.GetSpecialization(ctx, params.SpecializationId)
	if err != nil {
		return nil, err
	}
	return specializationResponse(item), nil
}

func (h *Handler) CreateSpecialization(ctx context.Context, req *api.SpecializationBase) (api.CreateSpecializationRes, error) {
	item, err := h.s.Specializations.CreateSpecialization(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	return specializationResponse(item), nil
}

func (h *Handler) UpdateSpecialization(ctx context.Context, req *api.SpecializationBase, params api.UpdateSpecializationParams) (api.UpdateSpecializationRes, error) {
	item, err := h.s.Specializations.UpdateSpecialization(ctx, params.SpecializationId, req.Name)
	if err != nil {
		return nil, err
	}
	return specializationResponse(item), nil
}

func (h *Handler) DeleteSpecialization(ctx context.Context, params api.DeleteSpecializationParams) (api.DeleteSpecializationRes, error) {
	if err := h.s.Specializations.DeleteSpecialization(ctx, params.SpecializationId); err != nil {
		return nil, err
	}
	return &api.DeleteSpecializationNoContent{}, nil
}

func (h *Handler) RestoreSpecialization(ctx context.Context, params api.RestoreSpecializationParams) (api.RestoreSpecializationRes, error) {
	item, err := h.s.Specializations.RestoreSpecialization(ctx, params.SpecializationId)
	if err != nil {
		return nil, err
	}
	return specializationResponse(item), nil
}

// specializationLogChange изменение специальности: entity.name - имя после операции
func specializationLogChange(l models.Log[models.SpecializationData]) api.SpecializationLogChange {
	res := api.SpecializationLogChange{
		EntityType: api.LogEntityTypeSpecialization,
		Entity:     api.EntityRef{ID: l.EntityID(), Name: l.New().Name()},
		Prev:       api.NilSpecializationData{Null: true},
		New:        specializationData(l.New()),
	}
	if prev, ok := l.Prev(); ok {
		res.Prev = api.NewNilSpecializationData(specializationData(prev))
	}
	return res
}

func (h *Handler) GetSpecializationHistory(ctx context.Context, params api.GetSpecializationHistoryParams) (api.GetSpecializationHistoryRes, error) {
	if _, err := h.s.Specializations.GetSpecialization(ctx, params.SpecializationId); err != nil {
		return nil, err
	}
	entries, err := h.s.Specializations.GetHistory(ctx, params.SpecializationId)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(entries, func(e models.LogEntry[models.SpecializationData]) (api.SpecializationLogEntry, error) {
		ls, err := logSetSummary(ctx, r, e.LogSet)
		c := specializationLogChange(e.Log)
		return api.SpecializationLogEntry{LogSet: ls, EntityType: c.EntityType, Entity: c.Entity, Prev: c.Prev, New: c.New}, err
	})
	if err != nil {
		return nil, err
	}
	out := api.GetSpecializationHistoryOKApplicationJSON(res)
	return &out, nil
}
