package repository_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

func newUser(login, name string, deletedAt *time.Time) *models.User {
	return models.NewUser(uuid.NewV7(), models.NewUserData(login, name, models.UserRoleUser, deletedAt), "")
}

// sameUserData сравнение по значениям: в UserData указатели
func sameUserData(a, b models.UserData) bool {
	return a.Login() == b.Login() && a.Name() == b.Name() && a.Role() == b.Role() && sameTime(a.DeletedAt(), b.DeletedAt())
}

func userIDs(users []models.User) []uuid.UUID {
	res := make([]uuid.UUID, 0, len(users))
	for _, u := range users {
		res = append(res, u.ID())
	}
	return res
}

// hashInLogs число снимков пользователей в LogSet с ключом password_hash
func hashInLogs(t *testing.T, pool *pgxpool.Pool, logSetID uuid.UUID) int {
	t.Helper()
	var n int
	err := pool.QueryRow(t.Context(),
		"SELECT count(*) FROM log WHERE log_set_id = $1 AND (prev ? 'password_hash' OR new ? 'password_hash')",
		logSetID).Scan(&n)
	mustNoErr(t, err)
	return n
}

func TestUserInsertGet(t *testing.T) {
	db, pool := newDB(t)
	repo := repository.NewUserRepository(db)
	u := newUser("arkhipov.av", "Архипов  А. В.", nil)
	u.SetPasswordHash("hash")
	admin := models.NewUser(uuid.NewV7(), models.NewUserData("root", "Админ", models.UserRoleAdmin, nil), "")

	lsID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertUser(ctx, u), repo.InsertUser(ctx, admin))
	})

	got, err := repo.GetUser(t.Context(), u.ID())
	mustNoErr(t, err)
	if got.Name() != "Архипов А. В." || got.Login() != "arkhipov.av" || got.Role() != models.UserRoleUser ||
		got.PasswordHash() != "hash" || got.DeletedAt() != nil {
		t.Fatalf("got %+v", got)
	}
	got, err = repo.GetUser(t.Context(), admin.ID())
	mustNoErr(t, err)
	if got.HasPassword() || got.Role() != models.UserRoleAdmin {
		t.Fatalf("admin %+v", got)
	}

	got, err = repo.GetUserByLogin(t.Context(), "ARKHIPOV.AV")
	mustNoErr(t, err)
	if got.ID() != u.ID() {
		t.Fatalf("by login = %v", got.ID())
	}
	_, err = repo.GetUserByLogin(t.Context(), "arkhipov")
	wantErr(t, err, models.ErrUnknownUser)
	_, err = repo.GetUser(t.Context(), uuid.NewV7())
	wantErr(t, err, models.ErrUnknownUser)

	sys, err := repo.GetUser(t.Context(), models.SystemUserID)
	mustNoErr(t, err)
	if sys.Role() != models.UserRoleSystem || sys.HasPassword() {
		t.Fatalf("system %+v", sys)
	}

	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	if len(logs) != 2 {
		t.Fatalf("logs = %+v", logs)
	}
	for _, l := range logs {
		if l.EntityID() == u.ID() && !sameUserData(l.New(), u.Data()) {
			t.Fatalf("new = %+v", l.New())
		}
	}
	if n := hashInLogs(t, pool, lsID); n != 0 {
		t.Fatalf("password_hash in %d snapshots", n)
	}
}

func TestUserDuplicates(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewUserRepository(db)
	gone := newUser("ivanov", "Иванов И. И.", ptr(now()))
	live := newUser("sidorov", "Сидоров С. С.", nil)
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		if err := errors.Join(repo.InsertUser(ctx, gone), repo.InsertUser(ctx, live)); err != nil {
			return err
		}
		// login в другом регистре в обход нормализации модели
		return repository.ExecForTest(ctx, db,
			"INSERT INTO users (id, login, name, role) VALUES ($1, 'Petrov', 'Петров', 'admin')", uuid.NewV7())
	})

	insert := func(u *models.User) error {
		_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
			func(ctx context.Context) error { return repo.InsertUser(ctx, u) })
		return err
	}
	// login занят удалённым
	wantErr(t, insert(newUser("ivanov", "Другой", nil)), models.ErrDuplicateLogin)
	// login в другом регистре
	wantErr(t, insert(newUser("petrov", "Петров П.", nil)), models.ErrDuplicateLogin)
	// имя занято удалённым, регистр не важен
	wantErr(t, insert(newUser("ivanov2", "ИВАНОВ и. и.", nil)), models.ErrDuplicateName)
	// имя служебного пользователя тоже занято
	wantErr(t, insert(newUser("petrov2", "петров", nil)), models.ErrDuplicateName)

	update := func(d models.UserData) error {
		_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindUpdate, nil, nil),
			func(ctx context.Context) error {
				return repo.SetStates(ctx, map[uuid.UUID]models.UserData{live.ID(): d})
			})
		return err
	}
	d := live.Data()
	d.SetLogin("ivanov")
	wantErr(t, update(d), models.ErrDuplicateLogin)
	d = live.Data()
	d.SetName("иванов И. И.")
	wantErr(t, update(d), models.ErrDuplicateName)
}

func TestUserGetUsers(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewUserRepository(db)
	teacher := newUser("t1", "Преподаватель", nil)
	withPass := newUser("t2", "С паролем", nil)
	withPass.SetPasswordHash("hash")
	disp := newUser("d1", "Диспетчер", nil)
	gone := newUser("t3", "Удалённый", ptr(now()))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertUser(ctx, teacher), repo.InsertUser(ctx, withPass), repo.InsertUser(ctx, disp),
			repo.InsertUser(ctx, gone))
	})
	sys := models.SystemUserID

	cases := []struct {
		name   string
		filter usecases.UserFilter
		want   []uuid.UUID
	}{
		{"live", usecases.UserFilter{}, []uuid.UUID{sys, teacher.ID(), withPass.ID(), disp.ID()}},
		{"all", usecases.UserFilter{ShowDeleted: true}, []uuid.UUID{sys, teacher.ID(), withPass.ID(), disp.ID(), gone.ID()}},
		{"with password", usecases.UserFilter{HasPassword: ptr(true)}, []uuid.UUID{withPass.ID()}},
		{"without password", usecases.UserFilter{HasPassword: ptr(false)}, []uuid.UUID{sys, teacher.ID(), disp.ID()}},
		{"all without password", usecases.UserFilter{ShowDeleted: true, HasPassword: ptr(false)}, []uuid.UUID{sys, teacher.ID(), disp.ID(), gone.ID()}},
	}
	for _, c := range cases {
		got, err := repo.GetUsers(t.Context(), c.filter)
		mustNoErr(t, err)
		if !slices.Equal(userIDs(got), c.want) {
			t.Errorf("%s: got %v, want %v", c.name, userIDs(got), c.want)
		}
	}

	got, err := repo.GetUsersByIDs(t.Context(), []uuid.UUID{gone.ID(), uuid.NewV7(), teacher.ID()})
	mustNoErr(t, err)
	if !slices.Equal(userIDs(got), []uuid.UUID{teacher.ID(), gone.ID()}) {
		t.Fatalf("by ids = %v", userIDs(got))
	}
	if got[1].DeletedAt() == nil {
		t.Fatal("deleted user lost deletedAt")
	}
}

func TestUserUpsertUsersByName(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewUserRepository(db)
	live := newUser("petrov", "Петров П. П.", nil)
	live.SetPasswordHash("hash")
	gone := newUser("sidorov", "Сидоров С. С.", ptr(now()))
	admin := models.NewUser(uuid.NewV7(), models.NewUserData("root", "Админ", models.UserRoleAdmin, nil), "")
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertUser(ctx, live), repo.InsertUser(ctx, gone), repo.InsertUser(ctx, admin))
	})

	input := []*models.User{
		newUser("ivanov", "Иванов И. И.", nil), // новый, первое написание
		newUser("x1", "ПЕТРОВ п. п.", nil),     // найденный живой не меняется
		newUser("x2", "ИВАНОВ И. И.", nil),     // вариант первого
		newUser("x3", "сидоров с. с.", nil),    // найденный удалённый остаётся удалённым
		newUser("x4", "админ", nil),            // найденный служебный
	}
	var got []models.User
	lsID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		var err error
		got, err = repo.UpsertUsersByName(ctx, input)
		return err
	})

	if len(got) != len(input) {
		t.Fatalf("got %d results", len(got))
	}
	want := []struct {
		id      uuid.UUID
		name    string
		login   string
		role    models.UserRole
		deleted bool
	}{
		{input[0].ID(), "Иванов И. И.", "ivanov", models.UserRoleUser, false},
		{live.ID(), "Петров П. П.", "petrov", models.UserRoleUser, false},
		{input[0].ID(), "Иванов И. И.", "ivanov", models.UserRoleUser, false},
		{gone.ID(), "Сидоров С. С.", "sidorov", models.UserRoleUser, true},
		{admin.ID(), "Админ", "root", models.UserRoleAdmin, false},
	}
	for i, w := range want {
		if got[i].ID() != w.id || got[i].Name() != w.name || got[i].Login() != w.login || got[i].Role() != w.role ||
			(got[i].DeletedAt() != nil) != w.deleted {
			t.Errorf("[%d] = %v %q %q %v %v, want %+v", i, got[i].ID(), got[i].Name(), got[i].Login(), got[i].Role(), got[i].DeletedAt(), w)
		}
	}
	if got[1].PasswordHash() != "hash" || got[0].HasPassword() {
		t.Errorf("passwords: %+v, %+v", got[1], got[0])
	}
	if _, err := repo.GetUserByLogin(t.Context(), "x2"); !errors.Is(err, models.ErrUnknownUser) {
		t.Errorf("variant created a user: %v", err)
	}

	// лог только у созданного
	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	if len(logs) != 1 || logs[0].EntityID() != input[0].ID() {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := logs[0].Prev(); ok {
		t.Error("created user log has prev")
	}

	empty, err := repo.UpsertUsersByName(t.Context(), nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty upsert = %v, %v", empty, err)
	}
}

func TestUserGetTakenLogins(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewUserRepository(db)
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		var errs []error
		for i, l := range []string{"base", "base2", "basex", "base.2", "bas", "ba.e", "xbase"} {
			errs = append(errs, repo.InsertUser(ctx, newUser(l, "Имя "+string(rune('А'+i)), nil)))
		}
		errs = append(errs, repo.InsertUser(ctx, newUser("base3", "Удалённый", ptr(now()))))
		// login в верхнем регистре в обход нормализации модели
		errs = append(errs, repository.ExecForTest(ctx, db,
			"INSERT INTO users (id, login, name, role) VALUES ($1, 'BASE10', 'Админ', 'admin')", uuid.NewV7()))
		return errors.Join(errs...)
	})

	got, err := repo.GetTakenLogins(t.Context(), "base")
	mustNoErr(t, err)
	if want := []string{"base", "base10", "base2", "base3"}; !slices.Equal(got, want) {
		t.Fatalf("base: got %v, want %v", got, want)
	}
	// точка в base - не метасимвол
	got, err = repo.GetTakenLogins(t.Context(), "ba.e")
	mustNoErr(t, err)
	if want := []string{"ba.e"}; !slices.Equal(got, want) {
		t.Fatalf("ba.e: got %v, want %v", got, want)
	}
	got, err = repo.GetTakenLogins(t.Context(), "free")
	mustNoErr(t, err)
	if len(got) != 0 {
		t.Fatalf("free: got %v", got)
	}
}

func TestUserSetPasswordHashes(t *testing.T) {
	db, pool := newDB(t)
	repo := repository.NewUserRepository(db)
	a, b := newUser("a", "А", nil), newUser("b", "Б", nil)
	b.SetPasswordHash("old")
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertUser(ctx, a), repo.InsertUser(ctx, b))
	})

	lsID := inLogSet(t, db, models.LogSetKindPasswordChange, nil, func(ctx context.Context) error {
		return repo.SetPasswordHashes(ctx, map[uuid.UUID]string{a.ID(): "new", b.ID(): ""})
	})
	gotA, err := repo.GetUser(t.Context(), a.ID())
	mustNoErr(t, err)
	gotB, err := repo.GetUser(t.Context(), b.ID())
	mustNoErr(t, err)
	if gotA.PasswordHash() != "new" || gotB.HasPassword() {
		t.Fatalf("hashes = %q, %q", gotA.PasswordHash(), gotB.PasswordHash())
	}
	without, err := repo.GetUsers(t.Context(), usecases.UserFilter{HasPassword: ptr(false)})
	mustNoErr(t, err)
	if !slices.Equal(userIDs(without), []uuid.UUID{models.SystemUserID, b.ID()}) {
		t.Fatalf("empty hash must be NULL: %v", userIDs(without))
	}

	// лог на каждого, без видимых изменений и без хеша
	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	if len(logs) != 2 {
		t.Fatalf("logs = %+v", logs)
	}
	for _, l := range logs {
		if prev, ok := l.Prev(); !ok || !sameUserData(prev, l.New()) {
			t.Errorf("password log changes data: %+v", l)
		}
	}
	if n := hashInLogs(t, pool, lsID); n != 0 {
		t.Fatalf("password_hash in %d snapshots", n)
	}
	ls, err := repository.NewLogSetRepository(db).GetLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	if ls.Kind() != models.LogSetKindPasswordChange {
		t.Fatalf("kind = %v", ls.Kind())
	}

	// несуществующий - ошибка, ничего не меняется
	_, err = db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindPasswordChange, nil, nil),
		func(ctx context.Context) error {
			return repo.SetPasswordHashes(ctx, map[uuid.UUID]string{a.ID(): "other", uuid.NewV7(): "x"})
		})
	wantErr(t, err, models.ErrUnknownUser)
	if got, _ := repo.GetUser(t.Context(), a.ID()); got.PasswordHash() != "new" {
		t.Fatal("failed change must not change passwords")
	}
	// вне LogSet запись запрещена
	if err := repo.SetPasswordHashes(t.Context(), map[uuid.UUID]string{a.ID(): "other"}); err == nil {
		t.Fatal("password change outside LogSet succeeded")
	}
}

// SetStates пишет login, имя и deletedAt; роль и пароль не меняются
func TestUserStatesKeepPasswordAndRole(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewUserRepository(db)
	u := newUser("a", "А", nil)
	u.SetPasswordHash("hash")
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertUser(ctx, u)
	})

	deletedAt := now()
	updateID := inLogSet(t, db, models.LogSetKindUpdate, nil, func(ctx context.Context) error {
		states, err := repo.GetStates(ctx, []uuid.UUID{u.ID(), uuid.NewV7()})
		if err != nil {
			return err
		}
		if len(states) != 1 {
			t.Fatalf("states = %+v", states)
		}
		d := models.NewUserData("b", "Б", models.UserRoleAdmin, &deletedAt)
		return repo.SetStates(ctx, map[uuid.UUID]models.UserData{u.ID(): d})
	})

	got, err := repo.GetUser(t.Context(), u.ID())
	mustNoErr(t, err)
	if got.Login() != "b" || got.Name() != "Б" || got.Role() != models.UserRoleUser ||
		!sameTime(got.DeletedAt(), &deletedAt) || got.PasswordHash() != "hash" {
		t.Fatalf("got %+v", got)
	}
	history, err := repo.GetEntityLogs(t.Context(), u.ID())
	mustNoErr(t, err)
	if len(history) != 2 || history[1].LogSet.ID() != updateID {
		t.Fatalf("history = %+v", history)
	}
	prev, ok := history[1].Prev()
	if !ok || prev.Login() != "a" || history[1].New().Login() != "b" || history[1].New().Role() != models.UserRoleUser {
		t.Fatalf("update log = %+v", history[1].Log)
	}
}
