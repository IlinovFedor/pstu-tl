package httptransport

import (
	"context"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

// jobs должности в API и models
var jobs = newEnumMap(map[api.Job]models.Job{
	api.JobDispatcher:         models.JobDispatcher,
	api.JobAssistant:          models.JobAssistant,
	api.JobAssociateProfessor: models.JobAssociateProfessor,
	api.JobDepartmentHead:     models.JobDepartmentHead,
	api.JobProfessor:          models.JobProfessor,
	api.JobSeniorLecturer:     models.JobSeniorLecturer,
	api.JobDean:               models.JobDean,
})

func apiTeacherWage(w *models.TeacherWage) api.NilTeacherWage {
	if w == nil {
		return api.NilTeacherWage{Null: true}
	}
	return api.NewNilTeacherWage(api.TeacherWage(*w))
}

func modelTeacherWage(w api.NilTeacherWage) *models.TeacherWage {
	v, ok := w.Get()
	if !ok {
		return nil
	}
	res := models.TeacherWage(v)
	return &res
}

func yearTeacherData(d models.YearTeacherData) (api.YearTeacherData, error) {
	job, err := jobs.api(d.Job())
	if err != nil {
		return api.YearTeacherData{}, err
	}
	return api.YearTeacherData{
		Job:       job,
		Wage:      apiTeacherWage(d.Wage()),
		YearId:    d.YearID(),
		UserId:    d.UserID(),
		DeletedAt: api.NewNilDateTimeFromPtr(d.DeletedAt()),
	}, nil
}

// yearTeacherResponse строка состава года с пользователем (имя и удалённость пользователя)
func yearTeacherResponse(ctx context.Context, r *refs, t *models.YearTeacher) (api.YearTeacherResponse, error) {
	d, err := yearTeacherData(t.Data())
	if err != nil {
		return api.YearTeacherResponse{}, err
	}
	user, err := r.user(ctx, t.UserID())
	if err != nil {
		return api.YearTeacherResponse{}, err
	}
	return api.YearTeacherResponse{
		ID:        t.ID(),
		Job:       d.Job,
		Wage:      d.Wage,
		YearId:    d.YearId,
		UserId:    d.UserId,
		User:      user,
		DeletedAt: d.DeletedAt,
	}, nil
}

// yearTeacherResult ответ по одной строке состава года
func (h *Handler) yearTeacherResult(ctx context.Context, t *models.YearTeacher) (*api.YearTeacherResponse, error) {
	res, err := yearTeacherResponse(ctx, h.refs(), t)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (h *Handler) GetYearUsers(ctx context.Context, params api.GetYearUsersParams) (api.GetYearUsersRes, error) {
	items, err := h.s.YearTeachers.GetYearTeachers(ctx, params.YearId, showDeleted(params.ShowDeleted))
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(items, func(item models.YearTeacher) (api.YearTeacherResponse, error) {
		return yearTeacherResponse(ctx, r, &item)
	})
	if err != nil {
		return nil, err
	}
	out := api.GetYearUsersOKApplicationJSON(res)
	return &out, nil
}

func (h *Handler) GetYearUser(ctx context.Context, params api.GetYearUserParams) (api.GetYearUserRes, error) {
	item, err := h.s.YearTeachers.GetYearTeacher(ctx, params.YearId, params.UserId)
	if err != nil {
		return nil, err
	}
	return h.yearTeacherResult(ctx, item)
}

// CreateYearUser добавляет человека в состав года; не заданные должность и ставка - из его последней строки
// в других годах (usecases.YearTeacherService.CreateYearTeacher)
func (h *Handler) CreateYearUser(ctx context.Context, req *api.YearTeacherCreateRequest, params api.CreateYearUserParams) (api.CreateYearUserRes, error) {
	var job *models.Job
	if v, ok := req.Job.Get(); ok {
		j, err := jobs.model(v)
		if err != nil {
			return nil, err
		}
		job = &j
	}
	var wage *models.TeacherWage
	if v, ok := req.Wage.Get(); ok {
		w := models.TeacherWage(v)
		wage = &w
	}
	item, err := h.s.YearTeachers.CreateYearTeacher(ctx, params.YearId, req.UserId, job, wage)
	if err != nil {
		return nil, err
	}
	return h.yearTeacherResult(ctx, item)
}

func (h *Handler) UpdateYearUser(ctx context.Context, req *api.YearTeacherRequest, params api.UpdateYearUserParams) (api.UpdateYearUserRes, error) {
	job, err := jobs.model(req.Job)
	if err != nil {
		return nil, err
	}
	item, err := h.s.YearTeachers.UpdateYearTeacher(ctx, params.YearId, params.UserId, job, modelTeacherWage(req.Wage))
	if err != nil {
		return nil, err
	}
	return h.yearTeacherResult(ctx, item)
}

func (h *Handler) DeleteYearUser(ctx context.Context, params api.DeleteYearUserParams) (api.DeleteYearUserRes, error) {
	if err := h.s.YearTeachers.DeleteYearTeacher(ctx, params.YearId, params.UserId); err != nil {
		return nil, err
	}
	return &api.DeleteYearUserNoContent{}, nil
}

func (h *Handler) RestoreYearUser(ctx context.Context, params api.RestoreYearUserParams) (api.RestoreYearUserRes, error) {
	item, err := h.s.YearTeachers.RestoreYearTeacher(ctx, params.YearId, params.UserId)
	if err != nil {
		return nil, err
	}
	return h.yearTeacherResult(ctx, item)
}

// yearTeacherLogChange изменение строки состава года: entity.name - имя пользователя
func yearTeacherLogChange(ctx context.Context, r *refs, l models.Log[models.YearTeacherData]) (api.YearTeacherLogChange, error) {
	user, err := r.user(ctx, l.New().UserID())
	if err != nil {
		return api.YearTeacherLogChange{}, err
	}
	newData, err := yearTeacherData(l.New())
	if err != nil {
		return api.YearTeacherLogChange{}, err
	}
	res := api.YearTeacherLogChange{
		EntityType: api.LogEntityTypeYearTeacher,
		Entity:     entityRef(l.EntityID(), user.Name, l.New().DeletedAt()),
		Prev:       api.NilYearTeacherData{Null: true},
		New:        newData,
	}
	if prev, ok := l.Prev(); ok {
		prevData, err := yearTeacherData(prev)
		if err != nil {
			return api.YearTeacherLogChange{}, err
		}
		res.Prev = api.NewNilYearTeacherData(prevData)
	}
	return res, nil
}

func (h *Handler) GetYearUserHistory(ctx context.Context, params api.GetYearUserHistoryParams) (api.GetYearUserHistoryRes, error) {
	entries, err := h.s.YearTeachers.GetHistory(ctx, params.YearId, params.UserId)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(entries, func(e models.LogEntry[models.YearTeacherData]) (api.YearTeacherLogEntry, error) {
		ls, err := logSetSummary(ctx, r, e.LogSet)
		if err != nil {
			return api.YearTeacherLogEntry{}, err
		}
		c, err := yearTeacherLogChange(ctx, r, e.Log)
		return api.YearTeacherLogEntry{LogSet: ls, EntityType: c.EntityType, Entity: c.Entity, Prev: c.Prev, New: c.New}, err
	})
	if err != nil {
		return nil, err
	}
	out := api.GetYearUserHistoryOKApplicationJSON(res)
	return &out, nil
}
