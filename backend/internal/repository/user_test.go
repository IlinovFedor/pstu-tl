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

// seedDepartment кафедра сырым SQL: репозитория кафедр здесь нет
func seedDepartment(t *testing.T, db *repository.DB, name string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repository.ExecForTest(ctx, db, "INSERT INTO department (id, name) VALUES ($1, $2)", id, name)
	})
	return id
}

func newTeacher(login, name string, dep uuid.UUID, deletedAt *time.Time) *models.User {
	return models.NewUser(uuid.NewV7(),
		models.NewUserData(login, name, models.UserRoleAssistant, &dep, ptr(models.WageFull), deletedAt), "")
}

func newDispatcher(login, name string, dep uuid.UUID) *models.User {
	return models.NewUser(uuid.NewV7(), models.NewUserData(login, name, models.UserRoleDispatcher, &dep, nil, nil), "")
}

// sameUserData сравнение по значениям: в UserData указатели
func sameUserData(a, b models.UserData) bool {
	eq := func(x, y *uuid.UUID) bool { return (x == nil && y == nil) || (x != nil && y != nil && *x == *y) }
	eqWage := func(x, y *models.TeacherWage) bool {
		return (x == nil && y == nil) || (x != nil && y != nil && *x == *y)
	}
	return a.Login() == b.Login() && a.Name() == b.Name() && a.Role() == b.Role() && eq(a.DepartmentID(), b.DepartmentID()) &&
		eqWage(a.Wage(), b.Wage()) && sameTime(a.DeletedAt(), b.DeletedAt())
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
	dep := seedDepartment(t, db, "ИТАС")
	u := newTeacher("arkhipov.av", "Архипов  А. В.", dep, nil)
	u.SetPasswordHash("hash")
	plain := newDispatcher("disp", "Диспетчер", dep)

	lsID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertUser(ctx, u), repo.InsertUser(ctx, plain))
	})

	got, err := repo.GetUser(t.Context(), u.ID())
	mustNoErr(t, err)
	if got.Name() != "Архипов А. В." || got.Login() != "arkhipov.av" || got.Role() != models.UserRoleAssistant ||
		*got.DepartmentID() != dep || *got.Wage() != models.WageFull || got.PasswordHash() != "hash" || got.DeletedAt() != nil {
		t.Fatalf("got %+v", got)
	}
	got, err = repo.GetUser(t.Context(), plain.ID())
	mustNoErr(t, err)
	if got.HasPassword() || got.Wage() != nil {
		t.Fatalf("dispatcher %+v", got)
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
	if sys.Role() != models.UserRoleSystem || sys.DepartmentID() != nil || sys.HasPassword() {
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
	dep, other := seedDepartment(t, db, "ИТАС"), seedDepartment(t, db, "АТП")
	gone := newTeacher("ivanov", "Иванов И. И.", dep, ptr(now()))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		if err := repo.InsertUser(ctx, gone); err != nil {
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
	wantErr(t, insert(newTeacher("ivanov", "Другой", dep, nil)), models.ErrDuplicateLogin)
	// login в другом регистре
	wantErr(t, insert(newTeacher("petrov", "Петров", dep, nil)), models.ErrDuplicateLogin)
	// (кафедра, имя) занята удалённым, регистр не важен
	wantErr(t, insert(newTeacher("ivanov2", "ИВАНОВ и. и.", dep, nil)), models.ErrDuplicateName)
	// то же имя на другой кафедре можно
	mustNoErr(t, insert(newTeacher("ivanov2", "Иванов И. И.", other, nil)))

	// SetStates: чужой login
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindUpdate, nil, nil),
		func(ctx context.Context) error {
			d := gone.Data()
			d.SetLogin("ivanov2")
			return repo.SetStates(ctx, map[uuid.UUID]models.UserData{gone.ID(): d})
		})
	wantErr(t, err, models.ErrDuplicateLogin)
}

func TestUserGetUsers(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewUserRepository(db)
	dep := seedDepartment(t, db, "ИТАС")
	teacher := newTeacher("t1", "Преподаватель", dep, nil)
	withPass := newTeacher("t2", "С паролем", dep, nil)
	withPass.SetPasswordHash("hash")
	disp := newDispatcher("d1", "Диспетчер", dep)
	gone := newTeacher("t3", "Удалённый", dep, ptr(now()))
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
		{"teachers", usecases.UserFilter{TeachersOnly: true}, []uuid.UUID{teacher.ID(), withPass.ID()}},
		{"all teachers", usecases.UserFilter{TeachersOnly: true, ShowDeleted: true}, []uuid.UUID{teacher.ID(), withPass.ID(), gone.ID()}},
		{"with password", usecases.UserFilter{HasPassword: ptr(true)}, []uuid.UUID{withPass.ID()}},
		{"without password", usecases.UserFilter{HasPassword: ptr(false)}, []uuid.UUID{sys, teacher.ID(), disp.ID()}},
		{"teachers without password", usecases.UserFilter{TeachersOnly: true, HasPassword: ptr(false)}, []uuid.UUID{teacher.ID()}},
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

func TestUserUpsertTeachers(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewUserRepository(db)
	dep, other := seedDepartment(t, db, "ИТАС"), seedDepartment(t, db, "АТП")
	live := models.NewUser(uuid.NewV7(),
		models.NewUserData("petrov", "Петров П. П.", models.UserRoleProfessor, &dep, ptr(models.WageHalf), nil), "hash")
	gone := newTeacher("sidorov", "Сидоров С. С.", dep, ptr(now()))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertUser(ctx, live), repo.InsertUser(ctx, gone))
	})

	input := []*models.User{
		newTeacher("ivanov", "Иванов И. И.", dep, nil),    // новый, первое написание
		newTeacher("x1", "ПЕТРОВ п. п.", dep, nil),        // найденный живой: роль и ставка не меняются
		newTeacher("x2", "ИВАНОВ И. И.", dep, nil),        // вариант первого
		newTeacher("x3", "сидоров с. с.", dep, nil),       // найденный удалённый
		newTeacher("ivanov2", "Иванов И. И.", other, nil), // то же имя на другой кафедре - другой
	}
	var got []models.User
	lsID := inLogSet(t, db, models.LogSetKindImport, nil, func(ctx context.Context) error {
		var err error
		got, err = repo.UpsertTeachers(ctx, input)
		return err
	})

	if len(got) != len(input) {
		t.Fatalf("got %d results", len(got))
	}
	want := []struct {
		id    uuid.UUID
		name  string
		login string
	}{
		{input[0].ID(), "Иванов И. И.", "ivanov"},
		{live.ID(), "Петров П. П.", "petrov"},
		{input[0].ID(), "Иванов И. И.", "ivanov"},
		{gone.ID(), "Сидоров С. С.", "sidorov"},
		{input[4].ID(), "Иванов И. И.", "ivanov2"},
	}
	for i, w := range want {
		if got[i].ID() != w.id || got[i].Name() != w.name || got[i].Login() != w.login || got[i].DeletedAt() != nil {
			t.Errorf("[%d] = %v %q %q %v, want %+v", i, got[i].ID(), got[i].Name(), got[i].Login(), got[i].DeletedAt(), w)
		}
	}
	if got[1].Role() != models.UserRoleProfessor || *got[1].Wage() != models.WageHalf || got[1].PasswordHash() != "hash" {
		t.Errorf("found live changed: %+v", got[1])
	}
	if got[0].HasPassword() || *got[0].DepartmentID() != dep || *got[4].DepartmentID() != other {
		t.Errorf("created: %+v, %+v", got[0], got[4])
	}
	if _, err := repo.GetUserByLogin(t.Context(), "x2"); !errors.Is(err, models.ErrUnknownUser) {
		t.Errorf("variant created a user: %v", err)
	}

	// лог только у созданных и восстановленного, по одному
	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	byEntity := map[uuid.UUID]models.Log[models.UserData]{}
	for _, l := range logs {
		byEntity[l.EntityID()] = l
	}
	if len(logs) != 3 || len(byEntity) != 3 {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := byEntity[input[0].ID()].Prev(); ok {
		t.Error("created teacher log has prev")
	}
	prev, ok := byEntity[gone.ID()].Prev()
	if !ok || prev.DeletedAt() == nil || byEntity[gone.ID()].New().DeletedAt() != nil {
		t.Errorf("restore log = %+v", byEntity[gone.ID()])
	}

	empty, err := repo.UpsertTeachers(t.Context(), nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty upsert = %v, %v", empty, err)
	}
}

func TestUserGetTakenLogins(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewUserRepository(db)
	dep := seedDepartment(t, db, "ИТАС")
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		var errs []error
		for i, l := range []string{"base", "base2", "basex", "base.2", "bas", "ba.e", "xbase"} {
			errs = append(errs, repo.InsertUser(ctx, newTeacher(l, "Имя "+string(rune('А'+i)), dep, nil)))
		}
		errs = append(errs, repo.InsertUser(ctx, newTeacher("base3", "Удалённый", dep, ptr(now()))))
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
	dep := seedDepartment(t, db, "ИТАС")
	a, b := newTeacher("a", "А", dep, nil), newTeacher("b", "Б", dep, nil)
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
	without, err := repo.GetUsers(t.Context(), usecases.UserFilter{TeachersOnly: true, HasPassword: ptr(false)})
	mustNoErr(t, err)
	if !slices.Equal(userIDs(without), []uuid.UUID{b.ID()}) {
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

func TestUserStatesKeepPassword(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewUserRepository(db)
	dep, other := seedDepartment(t, db, "ИТАС"), seedDepartment(t, db, "АТП")
	u := newTeacher("a", "А", dep, nil)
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
		d := states[u.ID()]
		d.SetLogin("b")
		d.SetName("Б")
		d.SetRole(models.UserRoleDispatcher)
		d.SetDepartmentID(&other)
		d.SetWage(nil)
		d.SetDeletedAt(&deletedAt)
		return repo.SetStates(ctx, map[uuid.UUID]models.UserData{u.ID(): d})
	})

	got, err := repo.GetUser(t.Context(), u.ID())
	mustNoErr(t, err)
	if got.Login() != "b" || got.Name() != "Б" || got.Role() != models.UserRoleDispatcher || *got.DepartmentID() != other ||
		got.Wage() != nil || !sameTime(got.DeletedAt(), &deletedAt) || got.PasswordHash() != "hash" {
		t.Fatalf("got %+v", got)
	}
	history, err := repo.GetEntityLogs(t.Context(), u.ID())
	mustNoErr(t, err)
	if len(history) != 2 || history[1].LogSet.ID() != updateID {
		t.Fatalf("history = %+v", history)
	}
	prev, ok := history[1].Prev()
	if !ok || prev.Login() != "a" || prev.Role() != models.UserRoleAssistant || *prev.Wage() != models.WageFull ||
		history[1].New().Login() != "b" || history[1].New().Wage() != nil {
		t.Fatalf("update log = %+v", history[1].Log)
	}
}

func TestUserGetTeachersByYear(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewUserRepository(db)
	years := repository.NewYearRepository(db)
	dep := seedDepartment(t, db, "ИТАС")
	year, otherYear := newYear(2025), newYear(2024)
	live := newTeacher("live", "Живой", dep, nil)
	goneLive := newTeacher("gone.live", "Удалён, часы в живой записи", dep, ptr(now()))
	goneDeleted := newTeacher("gone.deleted", "Удалён, часы в удалённой записи", dep, ptr(now()))
	goneOther := newTeacher("gone.other", "Удалён, часы в другом году", dep, ptr(now()))
	goneNone := newTeacher("gone.none", "Удалён без часов", dep, ptr(now()))
	disp := newDispatcher("disp", "Диспетчер", dep)
	discipline := uuid.NewV7()
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		var errs []error
		for _, u := range []*models.User{live, goneLive, goneDeleted, goneOther, goneNone, disp} {
			errs = append(errs, repo.InsertUser(ctx, u))
		}
		return errors.Join(append(errs,
			years.InsertYear(ctx, year), years.InsertYear(ctx, otherYear),
			repository.ExecForTest(ctx, db, "INSERT INTO discipline (id, name) VALUES ($1, 'Физика')", discipline))...)
	})

	// запись года с назначением; deleted - удалённая запись
	addRecord := func(yearID, teacherID uuid.UUID, deleted bool) {
		id := uuid.NewV7()
		inLogSet(t, db, models.LogSetKindCreate, &yearID, func(ctx context.Context) error {
			return errors.Join(
				repository.ExecForTest(ctx, db, `INSERT INTO record (id, year_id, term, discipline_id, subgroup, students, record_type, hours, deleted_at)
					VALUES ($1, $2, 'first', $3, 'both', 10, 'lecture', 36, CASE WHEN $4::bool THEN now() END)`,
					id, yearID, discipline, deleted),
				repository.ExecForTest(ctx, db,
					"INSERT INTO record_teacher (record_id, teacher_id, is_extra, hours) VALUES ($1, $2, false, 36)", id, teacherID))
		})
	}
	addRecord(year.ID(), live.ID(), false)
	addRecord(year.ID(), goneLive.ID(), false)
	addRecord(year.ID(), goneDeleted.ID(), true)
	addRecord(otherYear.ID(), goneOther.ID(), false)

	got, err := repo.GetTeachersByYear(t.Context(), year.ID())
	mustNoErr(t, err)
	if want := []uuid.UUID{live.ID(), goneLive.ID()}; !slices.Equal(userIDs(got), want) {
		t.Fatalf("year: got %v, want %v", userIDs(got), want)
	}
	got, err = repo.GetTeachersByYear(t.Context(), otherYear.ID())
	mustNoErr(t, err)
	if want := []uuid.UUID{live.ID(), goneOther.ID()}; !slices.Equal(userIDs(got), want) {
		t.Fatalf("other year: got %v, want %v", userIDs(got), want)
	}
}
