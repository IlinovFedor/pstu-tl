package repository

import (
	"context"
	"fmt"
	"slices"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

var _ usecases.UserRepository = (*UserRepository)(nil)

// UserRepository пользователи, в том числе преподаватели (ADR 0003). Нет пароля - password_hash NULL,
// в модели пустая строка. Хеша нет в снимке лога, поэтому SetStates его не трогает
type UserRepository struct {
	logStore[models.UserData]
	db *DB
}

func NewUserRepository(db *DB) *UserRepository {
	return &UserRepository{
		logStore: logStore[models.UserData]{db: db, domain: sqlcgen.LogDomainUser, decode: decodeSnapshot(userData)},
		db:       db,
	}
}

// teacherRoles роли-должности в PG (models.UserRole.IsTeacher). Массивы enum в запросы идут как text[]:
// pgx не знает OID user_role[]
var teacherRoles = func() []string {
	var res []string
	for g, p := range userRoles.toPG {
		if g.IsTeacher() {
			res = append(res, string(p))
		}
	}
	slices.Sort(res)
	return res
}()

func userData(r sqlcgen.User) (models.UserData, error) {
	role, err := userRoles.goValue(r.Role)
	if err != nil {
		return models.UserData{}, err
	}
	var wage *models.TeacherWage
	if r.Wage != nil {
		w, err := teacherWages.goValue(*r.Wage)
		if err != nil {
			return models.UserData{}, err
		}
		wage = &w
	}
	return models.NewUserData(r.Login, r.Name, role, r.DepartmentID, wage, r.DeletedAt), nil
}

func toUser(r sqlcgen.User) (models.User, error) {
	d, err := userData(r)
	if err != nil {
		return models.User{}, err
	}
	var hash string
	if r.PasswordHash != nil {
		hash = *r.PasswordHash
	}
	return *models.NewUser(r.ID, d, hash), nil
}

// userRow строка без password_hash
func userRow(id uuid.UUID, d models.UserData) (sqlcgen.User, error) {
	role, err := userRoles.pg(d.Role())
	if err != nil {
		return sqlcgen.User{}, err
	}
	var wage *sqlcgen.TeacherWage
	if w := d.Wage(); w != nil {
		p, err := teacherWages.pg(*w)
		if err != nil {
			return sqlcgen.User{}, err
		}
		wage = &p
	}
	return sqlcgen.User{
		ID: id, Login: d.Login(), Name: d.Name(), Role: role, DepartmentID: d.DepartmentID(), Wage: wage,
		DeletedAt: d.DeletedAt(),
	}, nil
}

func (r *UserRepository) InsertUser(ctx context.Context, user *models.User) error {
	row, err := userRow(user.ID(), user.Data())
	if err != nil {
		return err
	}
	if user.HasPassword() {
		row.PasswordHash = new(user.PasswordHash())
	}
	return mapErr(r.db.q(ctx).InsertUser(ctx, sqlcgen.InsertUserParams(row)))
}

func (r *UserRepository) UpsertTeachers(ctx context.Context, teachers []*models.User) ([]models.User, error) {
	if len(teachers) == 0 {
		return nil, nil
	}
	params := sqlcgen.UpsertTeachersParams{
		Ids:           make([]uuid.UUID, 0, len(teachers)),
		Logins:        make([]string, 0, len(teachers)),
		Names:         make([]string, 0, len(teachers)),
		Roles:         make([]string, 0, len(teachers)),
		DepartmentIds: make([]uuid.UUID, 0, len(teachers)),
		Wages:         make([]string, 0, len(teachers)),
	}
	for _, t := range teachers {
		row, err := userRow(t.ID(), t.Data())
		if err != nil {
			return nil, err
		}
		if row.DepartmentID == nil || row.Wage == nil {
			return nil, fmt.Errorf("%w: teacher %q without department or wage", models.ErrBadRequest, t.Name())
		}
		params.Ids = append(params.Ids, row.ID)
		params.Logins = append(params.Logins, row.Login)
		params.Names = append(params.Names, row.Name)
		params.Roles = append(params.Roles, string(row.Role))
		params.DepartmentIds = append(params.DepartmentIds, *row.DepartmentID)
		params.Wages = append(params.Wages, string(*row.Wage))
	}
	rows, err := r.db.q(ctx).UpsertTeachers(ctx, params)
	if err != nil {
		return nil, mapErr(err)
	}
	return mapSlice(rows, func(row sqlcgen.UpsertTeachersRow) (models.User, error) {
		return toUser(sqlcgen.User(row))
	})
}

func (r *UserRepository) GetUser(ctx context.Context, id uuid.UUID) (*models.User, error) {
	row, err := r.db.q(ctx).GetUser(ctx, id)
	if err != nil {
		return nil, notFound(err, models.ErrUnknownUser)
	}
	u, err := toUser(row)
	return &u, err
}

func (r *UserRepository) GetUserByLogin(ctx context.Context, login string) (*models.User, error) {
	row, err := r.db.q(ctx).GetUserByLogin(ctx, login)
	if err != nil {
		return nil, notFound(err, models.ErrUnknownUser)
	}
	u, err := toUser(row)
	return &u, err
}

func (r *UserRepository) GetUsers(ctx context.Context, filter usecases.UserFilter) ([]models.User, error) {
	rows, err := r.db.q(ctx).GetUsers(ctx, sqlcgen.GetUsersParams{
		ShowDeleted:  filter.ShowDeleted,
		TeachersOnly: filter.TeachersOnly,
		TeacherRoles: teacherRoles,
		HasPassword:  filter.HasPassword,
	})
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toUser)
}

func (r *UserRepository) GetUsersByIDs(ctx context.Context, ids []uuid.UUID) ([]models.User, error) {
	rows, err := r.db.q(ctx).GetUsersByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toUser)
}

func (r *UserRepository) GetTeachersByYear(ctx context.Context, yearID uuid.UUID) ([]models.User, error) {
	rows, err := r.db.q(ctx).GetTeachersByYear(ctx, sqlcgen.GetTeachersByYearParams{TeacherRoles: teacherRoles, YearID: yearID})
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toUser)
}

func (r *UserRepository) GetTakenLogins(ctx context.Context, base string) ([]string, error) {
	return r.db.q(ctx).GetTakenLogins(ctx, base)
}

// SetPasswordHashes пустой хеш снимает пароль. Несуществующий пользователь - models.ErrUnknownUser
func (r *UserRepository) SetPasswordHashes(ctx context.Context, hashes map[uuid.UUID]string) error {
	if len(hashes) == 0 {
		return nil
	}
	params := sqlcgen.SetPasswordHashesParams{
		Ids:    make([]uuid.UUID, 0, len(hashes)),
		Hashes: make([]string, 0, len(hashes)),
	}
	for id, h := range hashes {
		params.Ids = append(params.Ids, id)
		params.Hashes = append(params.Hashes, h)
	}
	n, err := r.db.q(ctx).SetPasswordHashes(ctx, params)
	if err != nil {
		return err
	}
	if n != int64(len(hashes)) {
		return fmt.Errorf("%w: %d of %d users", models.ErrUnknownUser, len(hashes)-int(n), len(hashes))
	}
	return nil
}

func (r *UserRepository) GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.UserData, error) {
	rows, err := r.db.q(ctx).GetUserStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]models.UserData, len(rows))
	for _, row := range rows {
		if res[row.ID], err = userData(row); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (r *UserRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.UserData) error {
	if len(states) == 0 {
		return nil
	}
	data, err := statesJSON(states, userRow)
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetUserStates(ctx, data))
}
