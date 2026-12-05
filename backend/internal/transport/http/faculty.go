package httptransport

import (
	"context"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

func facultyData(d models.FacultyData) api.FacultyData {
	return api.FacultyData{Name: d.Name(), DeletedAt: api.NewNilDateTimeFromPtr(d.DeletedAt())}
}

func facultyResponse(f *models.Faculty) *api.FacultyResponse {
	return &api.FacultyResponse{ID: f.ID(), Name: f.Name(), DeletedAt: api.NewNilDateTimeFromPtr(f.DeletedAt())}
}

func (h *Handler) GetFaculties(ctx context.Context, params api.GetFacultiesParams) (api.GetFacultiesRes, error) {
	items, err := h.s.Faculties.GetFaculties(ctx, showDeleted(params.ShowDeleted))
	if err != nil {
		return nil, err
	}
	res := make(api.GetFacultiesOKApplicationJSON, 0, len(items))
	for _, item := range items {
		res = append(res, *facultyResponse(&item))
	}
	return &res, nil
}

func (h *Handler) GetFaculty(ctx context.Context, params api.GetFacultyParams) (api.GetFacultyRes, error) {
	item, err := h.s.Faculties.GetFaculty(ctx, params.FacultyId)
	if err != nil {
		return nil, err
	}
	return facultyResponse(item), nil
}

func (h *Handler) CreateFaculty(ctx context.Context, req *api.FacultyBase) (api.CreateFacultyRes, error) {
	item, err := h.s.Faculties.CreateFaculty(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	return facultyResponse(item), nil
}

func (h *Handler) UpdateFaculty(ctx context.Context, req *api.FacultyBase, params api.UpdateFacultyParams) (api.UpdateFacultyRes, error) {
	item, err := h.s.Faculties.UpdateFaculty(ctx, params.FacultyId, req.Name)
	if err != nil {
		return nil, err
	}
	return facultyResponse(item), nil
}

func (h *Handler) DeleteFaculty(ctx context.Context, params api.DeleteFacultyParams) (api.DeleteFacultyRes, error) {
	if err := h.s.Faculties.DeleteFaculty(ctx, params.FacultyId); err != nil {
		return nil, err
	}
	return &api.DeleteFacultyNoContent{}, nil
}

func (h *Handler) RestoreFaculty(ctx context.Context, params api.RestoreFacultyParams) (api.RestoreFacultyRes, error) {
	item, err := h.s.Faculties.RestoreFaculty(ctx, params.FacultyId)
	if err != nil {
		return nil, err
	}
	return facultyResponse(item), nil
}

// facultyLogChange изменение факультета: entity.name - имя после операции
func facultyLogChange(l models.Log[models.FacultyData]) api.FacultyLogChange {
	res := api.FacultyLogChange{
		EntityType: api.LogEntityTypeFaculty,
		Entity:     api.EntityRef{ID: l.EntityID(), Name: l.New().Name()},
		Prev:       api.NilFacultyData{Null: true},
		New:        facultyData(l.New()),
	}
	if prev, ok := l.Prev(); ok {
		res.Prev = api.NewNilFacultyData(facultyData(prev))
	}
	return res
}

func (h *Handler) GetFacultyHistory(ctx context.Context, params api.GetFacultyHistoryParams) (api.GetFacultyHistoryRes, error) {
	if _, err := h.s.Faculties.GetFaculty(ctx, params.FacultyId); err != nil {
		return nil, err
	}
	entries, err := h.s.Faculties.GetHistory(ctx, params.FacultyId)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(entries, func(e models.LogEntry[models.FacultyData]) (api.FacultyLogEntry, error) {
		ls, err := logSetSummary(ctx, r, e.LogSet)
		c := facultyLogChange(e.Log)
		return api.FacultyLogEntry{LogSet: ls, EntityType: c.EntityType, Entity: c.Entity, Prev: c.Prev, New: c.New}, err
	})
	if err != nil {
		return nil, err
	}
	out := api.GetFacultyHistoryOKApplicationJSON(res)
	return &out, nil
}
