package httptransport

import (
	"context"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

func departmentData(d models.DepartmentData) api.DepartmentData {
	return api.DepartmentData{Name: d.Name(), DeletedAt: api.NewNilDateTimeFromPtr(d.DeletedAt())}
}

func departmentResponse(f *models.Department) *api.DepartmentResponse {
	return &api.DepartmentResponse{ID: f.ID(), Name: f.Name(), DeletedAt: api.NewNilDateTimeFromPtr(f.DeletedAt())}
}

func (h *Handler) GetDepartments(ctx context.Context, params api.GetDepartmentsParams) (api.GetDepartmentsRes, error) {
	items, err := h.s.Departments.GetDepartments(ctx, showDeleted(params.ShowDeleted))
	if err != nil {
		return nil, err
	}
	res := make(api.GetDepartmentsOKApplicationJSON, 0, len(items))
	for _, item := range items {
		res = append(res, *departmentResponse(&item))
	}
	return &res, nil
}

func (h *Handler) GetDepartment(ctx context.Context, params api.GetDepartmentParams) (api.GetDepartmentRes, error) {
	item, err := h.s.Departments.GetDepartment(ctx, params.DepartmentId)
	if err != nil {
		return nil, err
	}
	return departmentResponse(item), nil
}

func (h *Handler) CreateDepartment(ctx context.Context, req *api.DepartmentBase) (api.CreateDepartmentRes, error) {
	item, err := h.s.Departments.CreateDepartment(ctx, req.Name)
	if err != nil {
		return nil, err
	}
	return departmentResponse(item), nil
}

func (h *Handler) UpdateDepartment(ctx context.Context, req *api.DepartmentBase, params api.UpdateDepartmentParams) (api.UpdateDepartmentRes, error) {
	item, err := h.s.Departments.UpdateDepartment(ctx, params.DepartmentId, req.Name)
	if err != nil {
		return nil, err
	}
	return departmentResponse(item), nil
}

func (h *Handler) DeleteDepartment(ctx context.Context, params api.DeleteDepartmentParams) (api.DeleteDepartmentRes, error) {
	if err := h.s.Departments.DeleteDepartment(ctx, params.DepartmentId); err != nil {
		return nil, err
	}
	return &api.DeleteDepartmentNoContent{}, nil
}

func (h *Handler) RestoreDepartment(ctx context.Context, params api.RestoreDepartmentParams) (api.RestoreDepartmentRes, error) {
	item, err := h.s.Departments.RestoreDepartment(ctx, params.DepartmentId)
	if err != nil {
		return nil, err
	}
	return departmentResponse(item), nil
}

// departmentLogChange изменение кафедры: entity.name - имя после операции
func departmentLogChange(l models.Log[models.DepartmentData]) api.DepartmentLogChange {
	res := api.DepartmentLogChange{
		EntityType: api.LogEntityTypeDepartment,
		Entity:     api.EntityRef{ID: l.EntityID(), Name: l.New().Name()},
		Prev:       api.NilDepartmentData{Null: true},
		New:        departmentData(l.New()),
	}
	if prev, ok := l.Prev(); ok {
		res.Prev = api.NewNilDepartmentData(departmentData(prev))
	}
	return res
}

func (h *Handler) GetDepartmentHistory(ctx context.Context, params api.GetDepartmentHistoryParams) (api.GetDepartmentHistoryRes, error) {
	if _, err := h.s.Departments.GetDepartment(ctx, params.DepartmentId); err != nil {
		return nil, err
	}
	entries, err := h.s.Departments.GetHistory(ctx, params.DepartmentId)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(entries, func(e models.LogEntry[models.DepartmentData]) (api.DepartmentLogEntry, error) {
		ls, err := logSetSummary(ctx, r, e.LogSet)
		c := departmentLogChange(e.Log)
		return api.DepartmentLogEntry{LogSet: ls, EntityType: c.EntityType, Entity: c.Entity, Prev: c.Prev, New: c.New}, err
	})
	if err != nil {
		return nil, err
	}
	out := api.GetDepartmentHistoryOKApplicationJSON(res)
	return &out, nil
}
