package usecases

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

func (e *testEnv) users() *UserService {
	return NewUserService(e.f.tx, e.f.users, e.f.departments, e.f.records, fakeHasher{})
}

// teacherData ассистент; пустой login - сгенерировать
func teacherData(login, name string, dep uuid.UUID, wage models.TeacherWage) models.UserData {
	return models.NewUserData(login, name, models.UserRoleAssistant, &dep, &wage, nil)
}

func dispatcherData(login, name string, dep uuid.UUID) models.UserData {
	return models.NewUserData(login, name, models.UserRoleDispatcher, &dep, nil, nil)
}

func TestUser_CreateValidatesRoleFields(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	us := e.users()
	dep := e.f.departments.seed()
	wage := models.WageFull

	for name, data := range map[string]models.UserData{
		"admin":                  models.NewUserData("root", "Админ", models.UserRoleAdmin, nil, nil, nil),
		"no role":                models.NewUserData("x", "Икс", 0, &dep, nil, nil),
		"bad login":              dispatcherData("Иванов", "Иванов", dep),
		"dispatcher without dep": models.NewUserData("", "Диспетчер", models.UserRoleDispatcher, nil, nil, nil),
		"dispatcher with wage":   models.NewUserData("", "Диспетчер", models.UserRoleDispatcher, &dep, &wage, nil),
		"teacher without wage":   models.NewUserData("", "Иванов И. И.", models.UserRoleProfessor, &dep, nil, nil),
		"unknown wage":           teacherData("", "Иванов И. И.", dep, 0.75),
		"empty name":             teacherData("", "  ", dep, models.WageFull),
	} {
		if _, err := us.CreateUser(ctx, data, ""); !errors.Is(err, models.ErrBadRequest) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if sets, _ := e.logSets.GetLogSets(ctx, nil); len(sets) != 0 {
		t.Fatal("invalid users must not write a log set")
	}

	d, err := us.CreateUser(ctx, dispatcherData(" Disp ", "Диспетчер ЭТФ", dep), "secret")
	must(t, err)
	if d.Login() != "disp" || d.PasswordHash() != "hash:secret" || d.IsTeacher() {
		t.Fatalf("dispatcher: %q %q", d.Login(), d.PasswordHash())
	}
	if _, err := us.CreateUser(ctx, dispatcherData("DISP", "Другой", dep), ""); !errors.Is(err, models.ErrDuplicateLogin) {
		t.Fatalf("duplicate login: %v", err)
	}
}

func TestUser_GeneratedLogins(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	us := e.users()
	dep := e.f.departments.seed()

	var logins []string
	for _, name := range []string{"Архипов А. В.", "архипов  а.в.", "Архипов А. В.", "Диспетчер ЭТФ", "Щукина Ю. Ё."} {
		u, err := us.CreateUser(ctx, teacherData("", name, dep, models.WageFull), "")
		must(t, err)
		logins = append(logins, u.Login())
	}
	want := []string{"arkhipov.av", "arkhipov.av2", "arkhipov.av3", "dispetcher.etf", "shchukina.iue"}
	for i := range want {
		if logins[i] != want[i] {
			t.Fatalf("logins: %q, want %q", logins, want)
		}
	}

	// удалённый пользователь держит свой login
	first, _ := us.GetUsers(ctx, UserFilter{})
	must(t, us.DeleteUser(ctx, first[0].ID()))
	u, err := us.CreateUser(ctx, teacherData("", "Архипов А. В.", dep, models.WageFull), "")
	must(t, err)
	if u.Login() != "arkhipov.av4" {
		t.Fatalf("login after delete: %q", u.Login())
	}
}

func TestUser_RoleChangeWithHours(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	us := e.users()
	dep := e.f.departments.seed()
	teacher, err := us.CreateUser(ctx, teacherData("t", "Иванов И. И.", dep, models.WageFull), "")
	must(t, err)

	// без часов преподаватель становится диспетчером и обратно
	_, err = us.UpdateUser(ctx, teacher.ID(), dispatcherData("t", "Иванов И. И.", dep))
	must(t, err)
	if _, err := us.UpdateUser(ctx, teacher.ID(), models.NewUserData("t", "Иванов И. И.", models.UserRoleProfessor, &dep, nil, nil)); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("teacher without wage: %v", err)
	}
	_, err = us.UpdateUser(ctx, teacher.ID(), teacherData("t", "Иванов И. И.", dep, models.WageHalf))
	must(t, err)

	// часы на удалённой записи тоже держат роль
	r := e.create(t, 10)
	_, err = e.records.UpdateRecord(ctx, r.ID(), withTeachers(r, false, models.NewTeacherHours(teacher.ID(), 10, false)))
	must(t, err)
	_, err = e.records.DeleteRecord(ctx, r.ID())
	must(t, err)
	if _, err := us.UpdateUser(ctx, teacher.ID(), dispatcherData("t", "Иванов И. И.", dep)); !errors.Is(err, models.ErrTeacherHasHours) {
		t.Fatalf("role change with hours: %v", err)
	}
	// смена должности часы не трогает
	prof := models.NewUserData("t", "Иванов И. И.", models.UserRoleProfessor, &dep, ptrTo(models.WageFull), nil)
	_, err = us.UpdateUser(ctx, teacher.ID(), prof)
	must(t, err)

	// назначить admin нельзя
	admin := models.NewUserData("t", "Иванов И. И.", models.UserRoleAdmin, nil, nil, nil)
	if _, err := us.UpdateUser(ctx, teacher.ID(), admin); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("assign admin: %v", err)
	}
}

func TestUser_RevertKeepsHoursOnTeachers(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	us := e.users()
	dep := e.f.departments.seed()
	teacher, err := us.CreateUser(ctx, teacherData("t", "Иванов И. И.", dep, models.WageFull), "")
	must(t, err)
	r := e.create(t, 10)

	// назначение, снятие, смена роли; откат снятия вернул бы часы диспетчеру
	_, err = e.records.UpdateRecord(ctx, r.ID(), withTeachers(r, false, models.NewTeacherHours(teacher.ID(), 10, false)))
	must(t, err)
	clear, err := e.records.BatchEdit(ctx, RecordBatch{RecordIDs: []uuid.UUID{r.ID()}, ClearTeachers: true})
	must(t, err)
	_, err = us.UpdateUser(ctx, teacher.ID(), dispatcherData("t", "Иванов И. И.", dep))
	must(t, err)
	n := len(e.yearLogSets(t))
	if _, err := e.logSets.Revert(ctx, clear.ID()); !errors.Is(err, models.ErrTeacherHasHours) {
		t.Fatalf("revert that puts hours on a dispatcher: %v", err)
	}
	if got, _ := e.records.GetRecord(ctx, r.ID()); len(got.Teachers()) != 0 || len(e.yearLogSets(t)) != n {
		t.Fatal("failed revert must change nothing")
	}

	// вернуть роль преподавателя, назначить часы; откат возврата роли сделал бы его диспетчером с часами
	back, err := us.UpdateUser(ctx, teacher.ID(), teacherData("t", "Иванов И. И.", dep, models.WageFull))
	must(t, err)
	_, err = e.records.BatchEdit(ctx, RecordBatch{RecordIDs: []uuid.UUID{r.ID()}, AssignTeacher: ptrTo(back.ID())})
	must(t, err)
	history, _ := us.GetHistory(ctx, teacher.ID())
	if _, err := e.logSets.Revert(ctx, history[len(history)-1].LogSet.ID()); !errors.Is(err, models.ErrTeacherHasHours) {
		t.Fatalf("revert of role change with hours: %v", err)
	}
	if got, _ := us.GetUser(ctx, teacher.ID()); !got.IsTeacher() {
		t.Fatal("failed revert must keep the role")
	}
}

func TestUser_Passwords(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	us := e.users()
	dep := e.f.departments.seed()
	a, err := us.CreateUser(ctx, teacherData("", "Архипов А. В.", dep, models.WageFull), "")
	must(t, err)
	b, err := us.CreateUser(ctx, dispatcherData("", "Диспетчер", dep), "")
	must(t, err)
	c, err := us.CreateUser(ctx, teacherData("", "Сидоров С. С.", dep, models.WageFull), "old")
	must(t, err)

	without, err := us.GetUsers(ctx, UserFilter{HasPassword: ptrTo(false)})
	must(t, err)
	if len(without) != 2 {
		t.Fatalf("users without password: %d", len(without))
	}
	teachers, _ := us.GetUsers(ctx, UserFilter{TeachersOnly: true})
	if len(teachers) != 2 {
		t.Fatalf("teachers only: %d", len(teachers))
	}

	issued, err := us.ResetPasswords(ctx, []uuid.UUID{b.ID(), a.ID(), b.ID()})
	must(t, err)
	if len(issued) != 2 || issued[0].User.ID() != b.ID() || issued[1].User.Login() != "arkhipov.av" ||
		len(issued[0].Password) != 12 || issued[0].Password == issued[1].Password {
		t.Fatalf("issued: %+v", issued)
	}
	if got, _ := us.GetUser(ctx, a.ID()); got.PasswordHash() != "hash:"+issued[1].Password {
		t.Fatal("password must be stored")
	}

	// ошибка в одном - пароли не меняются ни у кого
	must(t, us.DeleteUser(ctx, c.ID()))
	if _, err := us.ResetPasswords(ctx, []uuid.UUID{a.ID(), c.ID()}); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("reset of a deleted user: %v", err)
	}
	if _, err := us.ResetPasswords(ctx, []uuid.UUID{a.ID(), uuid.NewV7()}); !errors.Is(err, models.ErrUnknownUser) {
		t.Fatalf("reset of an unknown user: %v", err)
	}
	if got, _ := us.GetUser(ctx, a.ID()); got.PasswordHash() != "hash:"+issued[1].Password {
		t.Fatal("failed reset must not change passwords")
	}
	if _, err := us.ResetPasswords(ctx, nil); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("empty reset: %v", err)
	}

	changed, err := us.ChangePassword(ctx, b.ID(), "new")
	must(t, err)
	if changed.PasswordHash() != "hash:new" {
		t.Fatal("change password")
	}
	// смена пароля видна в истории операцией password_change, данные пользователя в ней не меняются
	h, _ := us.GetHistory(ctx, b.ID())
	last := h[len(h)-1]
	if prev, ok := last.Prev(); last.LogSet.Kind() != models.LogSetKindPasswordChange || !ok || !reflect.DeepEqual(prev, last.New()) {
		t.Fatalf("password change log: %+v", last)
	}
}

// системного пользователя сервис не меняет никак и LogSet не пишет
func TestUser_SystemUserIsReadOnly(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	us := e.users()
	dep := e.f.departments.seed()
	sys := models.SystemUserID

	_, errUpdate := us.UpdateUser(ctx, sys, dispatcherData("robot", "Робот", dep))
	_, errChange := us.ChangePassword(ctx, sys, "secret")
	_, errReset := us.ResetPasswords(ctx, []uuid.UUID{sys})
	_, errRestore := us.RestoreUser(ctx, sys)
	for name, err := range map[string]error{
		"update":          errUpdate,
		"delete":          us.DeleteUser(ctx, sys),
		"restore":         errRestore,
		"change password": errChange,
		"reset passwords": errReset,
	} {
		if !errors.Is(err, models.ErrBadRequest) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if sets, _ := e.logSets.GetLogSets(ctx, nil); len(sets) != 0 {
		t.Fatal("rejected changes must not write a log set")
	}
}

func TestUser_ListHidesService(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	us := e.users()
	admin := e.f.users.seed(models.UserRoleAdmin)
	teacher := e.f.users.seedTeacher()
	ids := func(filter UserFilter) []uuid.UUID {
		users, err := us.GetUsers(ctx, filter)
		must(t, err)
		var res []uuid.UUID
		for _, u := range users {
			res = append(res, u.ID())
		}
		return res
	}
	if got := ids(UserFilter{ShowDeleted: true}); slices.Contains(got, admin) || !slices.Contains(got, teacher) {
		t.Fatalf("list: %v", got)
	}
	if got := ids(UserFilter{ShowDeleted: true, WithService: true}); !slices.Contains(got, admin) {
		t.Fatalf("with service: %v", got)
	}
}
