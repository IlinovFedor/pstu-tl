package httptransport

import (
	"context"
	"fmt"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

// userRoles роли в API и models. admin и system в запросах разбираются: отказ даёт usecase (400)
var userRoles = map[api.UserRole]models.UserRole{
	api.UserRoleAdmin:              models.UserRoleAdmin,
	api.UserRoleDispatcher:         models.UserRoleDispatcher,
	api.UserRoleAssistant:          models.UserRoleAssistant,
	api.UserRoleAssociateProfessor: models.UserRoleAssociateProfessor,
	api.UserRoleDepartmentHead:     models.UserRoleDepartmentHead,
	api.UserRoleProfessor:          models.UserRoleProfessor,
	api.UserRoleSeniorLecturer:     models.UserRoleSeniorLecturer,
	api.UserRoleDean:               models.UserRoleDean,
	api.UserRoleSystem:             models.UserRoleSystem,
}

func apiUserRole(r models.UserRole) (api.UserRole, error) {
	for apiRole, modelRole := range userRoles {
		if modelRole == r {
			return apiRole, nil
		}
	}
	return "", fmt.Errorf("unexpected user role %d", r)
}

// teacherWages ставки в API и models
var teacherWages = map[api.TeacherWage]models.TeacherWage{
	api.TeacherWage025: models.WageQuarter,
	api.TeacherWage05:  models.WageHalf,
	api.TeacherWage1:   models.WageFull,
}

func apiTeacherWage(w *models.TeacherWage) (api.NilTeacherWage, error) {
	if w == nil {
		return api.NilTeacherWage{Null: true}, nil
	}
	for apiWage, modelWage := range teacherWages {
		if modelWage == *w {
			return api.NewNilTeacherWage(apiWage), nil
		}
	}
	return api.NilTeacherWage{}, fmt.Errorf("unexpected teacher wage %v", *w)
}

// newUserData данные пользователя из полей запроса; login пустой - сгенерировать (только при создании)
func newUserData(login, name string, role api.UserRole, departmentID api.NilUUID, wage api.NilTeacherWage) (models.UserData, error) {
	modelRole, ok := userRoles[role]
	if !ok {
		return models.UserData{}, fmt.Errorf("%w: unexpected role %q", models.ErrBadRequest, role)
	}
	var modelWage *models.TeacherWage
	if w, ok := wage.Get(); ok {
		v, ok := teacherWages[w]
		if !ok {
			return models.UserData{}, fmt.Errorf("%w: unexpected wage %v", models.ErrBadRequest, w)
		}
		modelWage = &v
	}
	return models.NewUserData(login, name, modelRole, departmentID.Ptr(), modelWage, nil), nil
}

func userData(d models.UserData) (api.UserData, error) {
	role, err := apiUserRole(d.Role())
	if err != nil {
		return api.UserData{}, err
	}
	wage, err := apiTeacherWage(d.Wage())
	if err != nil {
		return api.UserData{}, err
	}
	return api.UserData{
		Name:         d.Name(),
		Role:         role,
		DepartmentId: api.NewNilUUIDFromPtr(d.DepartmentID()),
		Wage:         wage,
		Login:        api.UserLogin(d.Login()),
		DeletedAt:    api.NewNilDateTimeFromPtr(d.DeletedAt()),
	}, nil
}

// userResponse ответ по пользователю: вместо хеша пароля только hasPassword
func userResponse(u *models.User) (*api.UserResponse, error) {
	d, err := userData(u.Data())
	if err != nil {
		return nil, err
	}
	return &api.UserResponse{
		ID:           u.ID(),
		Name:         d.Name,
		Role:         d.Role,
		DepartmentId: d.DepartmentId,
		Wage:         d.Wage,
		Login:        d.Login,
		DeletedAt:    d.DeletedAt,
		HasPassword:  u.HasPassword(),
	}, nil
}

func (h *Handler) GetUsers(ctx context.Context, params api.GetUsersParams) (api.GetUsersRes, error) {
	filter := usecases.UserFilter{
		ShowDeleted:  showDeleted(params.ShowDeleted),
		TeachersOnly: params.TeachersOnly.Or(false),
	}
	if v, ok := params.HasPassword.Get(); ok {
		filter.HasPassword = &v
	}
	items, err := h.s.Users.GetUsers(ctx, filter)
	if err != nil {
		return nil, err
	}
	res, err := mapSlice(items, func(item models.User) (api.UserResponse, error) {
		v, err := userResponse(&item)
		if err != nil {
			return api.UserResponse{}, err
		}
		return *v, nil
	})
	if err != nil {
		return nil, err
	}
	out := api.GetUsersOKApplicationJSON(res)
	return &out, nil
}

func (h *Handler) GetUser(ctx context.Context, params api.GetUserParams) (api.GetUserRes, error) {
	item, err := h.s.Users.GetUser(ctx, params.UserId)
	if err != nil {
		return nil, err
	}
	return userResponse(item)
}

// CreateUser создаёт пользователя; без login он генерируется из имени, без password пользователь создаётся без пароля
func (h *Handler) CreateUser(ctx context.Context, req *api.UserCreateRequest) (api.CreateUserRes, error) {
	data, err := newUserData(string(req.Login.Or("")), req.Name, req.Role, req.DepartmentId, req.Wage)
	if err != nil {
		return nil, err
	}
	item, err := h.s.Users.CreateUser(ctx, data, req.Password.Or(""))
	if err != nil {
		return nil, err
	}
	return userResponse(item)
}

func (h *Handler) UpdateUser(ctx context.Context, req *api.UserRequest, params api.UpdateUserParams) (api.UpdateUserRes, error) {
	data, err := newUserData(string(req.Login), req.Name, req.Role, req.DepartmentId, req.Wage)
	if err != nil {
		return nil, err
	}
	item, err := h.s.Users.UpdateUser(ctx, params.UserId, data)
	if err != nil {
		return nil, err
	}
	return userResponse(item)
}

func (h *Handler) DeleteUser(ctx context.Context, params api.DeleteUserParams) (api.DeleteUserRes, error) {
	if err := h.s.Users.DeleteUser(ctx, params.UserId); err != nil {
		return nil, err
	}
	return &api.DeleteUserNoContent{}, nil
}

func (h *Handler) RestoreUser(ctx context.Context, params api.RestoreUserParams) (api.RestoreUserRes, error) {
	item, err := h.s.Users.RestoreUser(ctx, params.UserId)
	if err != nil {
		return nil, err
	}
	return userResponse(item)
}

func (h *Handler) ChangeUserPassword(ctx context.Context, req *api.ChangeUserPasswordReq, params api.ChangeUserPasswordParams) (api.ChangeUserPasswordRes, error) {
	item, err := h.s.Users.ChangePassword(ctx, params.UserId, req.NewPassword)
	if err != nil {
		return nil, err
	}
	return userResponse(item)
}

// ResetPasswords временные пароли в порядке userIds без повторов (usecases.UserService.ResetPasswords)
func (h *Handler) ResetPasswords(ctx context.Context, req *api.ResetPasswordsReq) (api.ResetPasswordsRes, error) {
	issued, err := h.s.Users.ResetPasswords(ctx, req.UserIds)
	if err != nil {
		return nil, err
	}
	res, err := mapSlice(issued, func(p usecases.IssuedPassword) (api.IssuedPassword, error) {
		u, err := userResponse(&p.User)
		if err != nil {
			return api.IssuedPassword{}, err
		}
		return api.IssuedPassword{
			ID:           u.ID,
			Name:         u.Name,
			Role:         u.Role,
			DepartmentId: u.DepartmentId,
			Wage:         u.Wage,
			Login:        u.Login,
			DeletedAt:    u.DeletedAt,
			HasPassword:  u.HasPassword,
			Password:     p.Password,
		}, nil
	})
	if err != nil {
		return nil, err
	}
	out := api.ResetPasswordsOKApplicationJSON(res)
	return &out, nil
}

// userLogChange изменение пользователя: entity.name - имя после операции
func userLogChange(l models.Log[models.UserData]) (api.UserLogChange, error) {
	newData, err := userData(l.New())
	if err != nil {
		return api.UserLogChange{}, err
	}
	res := api.UserLogChange{
		EntityType: api.LogEntityTypeUser,
		Entity:     api.EntityRef{ID: l.EntityID(), Name: l.New().Name()},
		Prev:       api.NilUserData{Null: true},
		New:        newData,
	}
	if prev, ok := l.Prev(); ok {
		prevData, err := userData(prev)
		if err != nil {
			return api.UserLogChange{}, err
		}
		res.Prev = api.NewNilUserData(prevData)
	}
	return res, nil
}

func (h *Handler) GetUserHistory(ctx context.Context, params api.GetUserHistoryParams) (api.GetUserHistoryRes, error) {
	if _, err := h.s.Users.GetUser(ctx, params.UserId); err != nil {
		return nil, err
	}
	entries, err := h.s.Users.GetHistory(ctx, params.UserId)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(entries, func(e models.LogEntry[models.UserData]) (api.UserLogEntry, error) {
		ls, err := logSetSummary(ctx, r, e.LogSet)
		if err != nil {
			return api.UserLogEntry{}, err
		}
		c, err := userLogChange(e.Log)
		return api.UserLogEntry{LogSet: ls, EntityType: c.EntityType, Entity: c.Entity, Prev: c.Prev, New: c.New}, err
	})
	if err != nil {
		return nil, err
	}
	out := api.GetUserHistoryOKApplicationJSON(res)
	return &out, nil
}
