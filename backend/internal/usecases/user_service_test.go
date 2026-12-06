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
	return NewUserService(e.f.tx, e.f.users, fakeHasher{})
}

func TestUser_CreateValidates(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	us := e.users()

	for name, tt := range map[string]struct{ login, name string }{
		"bad login":  {"Иванов", "Иванов"},
		"empty name": {"", "  "},
	} {
		if _, err := us.CreateUser(ctx, tt.login, tt.name, ""); !errors.Is(err, models.ErrBadRequest) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if sets, _ := e.logSets.GetLogSets(ctx, nil); len(sets) != 0 {
		t.Fatal("invalid users must not write a log set")
	}

	d, err := us.CreateUser(ctx, " Disp ", "Диспетчер ЭТФ", "secret")
	must(t, err)
	if d.Login() != "disp" || d.PasswordHash() != "hash:secret" || d.Role() != models.UserRoleUser {
		t.Fatalf("user: %q %q %v", d.Login(), d.PasswordHash(), d.Role())
	}
	if _, err := us.CreateUser(ctx, "DISP", "Другой", ""); !errors.Is(err, models.ErrDuplicateLogin) {
		t.Fatalf("duplicate login: %v", err)
	}
	if _, err := us.CreateUser(ctx, "", "диспетчер этф", ""); !errors.Is(err, models.ErrDuplicateName) {
		t.Fatalf("duplicate name: %v", err)
	}
}

func TestUser_GeneratedLogins(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	us := e.users()

	var logins []string
	for _, name := range []string{"Архипов А. В.", "архипов  а.в.", "Диспетчер ЭТФ", "Щукина Ю. Ё."} {
		u, err := us.CreateUser(ctx, "", name, "")
		must(t, err)
		logins = append(logins, u.Login())
	}
	want := []string{"arkhipov.av", "arkhipov.av2", "dispetcher.etf", "shchukina.iue"}
	for i := range want {
		if logins[i] != want[i] {
			t.Fatalf("logins: %q, want %q", logins, want)
		}
	}

	// удалённый пользователь держит свой login: имя освободили переименованием, login остался занят
	first, _ := us.GetUsers(ctx, UserFilter{})
	must(t, us.DeleteUser(ctx, first[0].ID()))
	_, err := us.UpdateUser(ctx, first[0].ID(), first[0].Login(), "Архипов Андрей")
	must(t, err)
	u, err := us.CreateUser(ctx, "", "Архипов А. В.", "")
	must(t, err)
	if u.Login() != "arkhipov.av3" {
		t.Fatalf("login after delete: %q", u.Login())
	}
}

func TestUser_UpdateKeepsRole(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	us := e.users()
	admin := e.f.users.seed(models.UserRoleAdmin)

	got, err := us.UpdateUser(ctx, admin, "root", "Админ")
	must(t, err)
	if got.Role() != models.UserRoleAdmin || got.Login() != "root" || got.Name() != "Админ" {
		t.Fatalf("update: %+v", got.Data())
	}
	if _, err := us.UpdateUser(ctx, admin, "", "Админ"); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("empty login: %v", err)
	}
	if _, err := us.UpdateUser(ctx, uuid.NewV7(), "x", "Икс"); !errors.Is(err, models.ErrUnknownUser) {
		t.Fatalf("unknown user: %v", err)
	}
}

func TestUser_Passwords(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	us := e.users()
	a, err := us.CreateUser(ctx, "", "Архипов А. В.", "")
	must(t, err)
	b, err := us.CreateUser(ctx, "", "Диспетчер", "")
	must(t, err)
	c, err := us.CreateUser(ctx, "", "Сидоров С. С.", "old")
	must(t, err)

	without, err := us.GetUsers(ctx, UserFilter{HasPassword: ptrTo(false)})
	must(t, err)
	if len(without) != 2 {
		t.Fatalf("users without password: %d", len(without))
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
	if _, err := us.ResetPasswords(ctx, []uuid.UUID{e.f.users.seed(models.UserRoleAdmin)}); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("reset of an admin: %v", err)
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
	sys := models.SystemUserID

	_, errUpdate := us.UpdateUser(ctx, sys, "robot", "Робот")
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
	user := e.f.users.seed(models.UserRoleUser)
	ids := func(filter UserFilter) []uuid.UUID {
		users, err := us.GetUsers(ctx, filter)
		must(t, err)
		var res []uuid.UUID
		for _, u := range users {
			res = append(res, u.ID())
		}
		return res
	}
	if got := ids(UserFilter{ShowDeleted: true}); slices.Contains(got, admin) || !slices.Contains(got, user) {
		t.Fatalf("list: %v", got)
	}
	if got := ids(UserFilter{ShowDeleted: true, WithService: true}); !slices.Contains(got, admin) {
		t.Fatalf("with service: %v", got)
	}
}
