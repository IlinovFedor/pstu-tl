package httptransport

import (
	"context"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

func classroomData(d models.ClassroomData) api.ClassroomData {
	return api.ClassroomData{Name: d.Name(), BuildingId: d.BuildingID(), DeletedAt: api.NewNilDateTimeFromPtr(d.DeletedAt())}
}

// classroomResponse ответ по аудитории; корпус приходит с именем
func classroomResponse(ctx context.Context, r *refs, c *models.Classroom) (*api.ClassroomResponse, error) {
	building, err := r.building(ctx, c.BuildingID())
	if err != nil {
		return nil, err
	}
	return &api.ClassroomResponse{ID: c.ID(), Name: c.Name(), Building: building, DeletedAt: api.NewNilDateTimeFromPtr(c.DeletedAt())}, nil
}

func (h *Handler) GetClassrooms(ctx context.Context, params api.GetClassroomsParams) (api.GetClassroomsRes, error) {
	items, err := h.s.Classrooms.GetClassrooms(ctx, showDeleted(params.ShowDeleted))
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(items, func(item models.Classroom) (api.ClassroomResponse, error) {
		v, err := classroomResponse(ctx, r, &item)
		if err != nil {
			return api.ClassroomResponse{}, err
		}
		return *v, nil
	})
	if err != nil {
		return nil, err
	}
	out := api.GetClassroomsOKApplicationJSON(res)
	return &out, nil
}

func (h *Handler) GetClassroom(ctx context.Context, params api.GetClassroomParams) (api.GetClassroomRes, error) {
	item, err := h.s.Classrooms.GetClassroom(ctx, params.ClassroomId)
	if err != nil {
		return nil, err
	}
	return classroomResponse(ctx, h.refs(), item)
}

func (h *Handler) CreateClassroom(ctx context.Context, req *api.ClassroomRequest) (api.CreateClassroomRes, error) {
	item, err := h.s.Classrooms.CreateClassroom(ctx, req.Name, req.BuildingId)
	if err != nil {
		return nil, err
	}
	return classroomResponse(ctx, h.refs(), item)
}

func (h *Handler) UpdateClassroom(ctx context.Context, req *api.ClassroomRequest, params api.UpdateClassroomParams) (api.UpdateClassroomRes, error) {
	item, err := h.s.Classrooms.UpdateClassroom(ctx, params.ClassroomId, req.Name, req.BuildingId)
	if err != nil {
		return nil, err
	}
	return classroomResponse(ctx, h.refs(), item)
}

func (h *Handler) DeleteClassroom(ctx context.Context, params api.DeleteClassroomParams) (api.DeleteClassroomRes, error) {
	if err := h.s.Classrooms.DeleteClassroom(ctx, params.ClassroomId); err != nil {
		return nil, err
	}
	return &api.DeleteClassroomNoContent{}, nil
}

func (h *Handler) RestoreClassroom(ctx context.Context, params api.RestoreClassroomParams) (api.RestoreClassroomRes, error) {
	item, err := h.s.Classrooms.RestoreClassroom(ctx, params.ClassroomId)
	if err != nil {
		return nil, err
	}
	return classroomResponse(ctx, h.refs(), item)
}

// classroomLogChange изменение аудитории: entity.name - имя после операции
func classroomLogChange(l models.Log[models.ClassroomData]) api.ClassroomLogChange {
	res := api.ClassroomLogChange{
		EntityType: api.LogEntityTypeClassroom,
		Entity:     api.EntityRef{ID: l.EntityID(), Name: l.New().Name()},
		Prev:       api.NilClassroomData{Null: true},
		New:        classroomData(l.New()),
	}
	if prev, ok := l.Prev(); ok {
		res.Prev = api.NewNilClassroomData(classroomData(prev))
	}
	return res
}

func (h *Handler) GetClassroomHistory(ctx context.Context, params api.GetClassroomHistoryParams) (api.GetClassroomHistoryRes, error) {
	if _, err := h.s.Classrooms.GetClassroom(ctx, params.ClassroomId); err != nil {
		return nil, err
	}
	entries, err := h.s.Classrooms.GetHistory(ctx, params.ClassroomId)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(entries, func(e models.LogEntry[models.ClassroomData]) (api.ClassroomLogEntry, error) {
		ls, err := logSetSummary(ctx, r, e.LogSet)
		c := classroomLogChange(e.Log)
		return api.ClassroomLogEntry{LogSet: ls, EntityType: c.EntityType, Entity: c.Entity, Prev: c.Prev, New: c.New}, err
	})
	if err != nil {
		return nil, err
	}
	out := api.GetClassroomHistoryOKApplicationJSON(res)
	return &out, nil
}
