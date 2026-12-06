package repository_test

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
)

func newYearTeacher(yearID, userID uuid.UUID, job models.Job, wage *models.TeacherWage, deletedAt *time.Time) *models.YearTeacher {
	return models.NewYearTeacher(uuid.NewV7(), models.NewYearTeacherData(yearID, userID, job, wage, deletedAt))
}

// sameYearTeacherData сравнение по значениям: в YearTeacherData указатели
func sameYearTeacherData(a, b models.YearTeacherData) bool {
	wa, wb := a.Wage(), b.Wage()
	return a.YearID() == b.YearID() && a.UserID() == b.UserID() && a.Job() == b.Job() &&
		(wa == nil) == (wb == nil) && (wa == nil || *wa == *wb) && sameTime(a.DeletedAt(), b.DeletedAt())
}

// staffWorld пользователи и годы для состава: годы вставлены не по порядку name
type staffWorld struct {
	users []uuid.UUID
	years map[int]uuid.UUID // по name
}

func newStaffWorld(t *testing.T, db *repository.DB, nUsers int, yearNames ...int) staffWorld {
	t.Helper()
	w := staffWorld{years: map[int]uuid.UUID{}}
	users := repository.NewUserRepository(db)
	years := repository.NewYearRepository(db)
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		var errs []error
		for i := range nUsers {
			u := newUser("user"+string(rune('a'+i)), "Пользователь "+string(rune('А'+i)), nil)
			w.users = append(w.users, u.ID())
			errs = append(errs, users.InsertUser(ctx, u))
		}
		for _, name := range yearNames {
			y := newYear(name)
			w.years[name] = y.ID()
			errs = append(errs, years.InsertYear(ctx, y))
		}
		return errors.Join(errs...)
	})
	return w
}

func TestYearTeacherInsertGet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewYearTeacherRepository(db)
	w := newStaffWorld(t, db, 3, 2025)
	year := w.years[2025]
	teacher := newYearTeacher(year, w.users[0], models.JobAssociateProfessor, ptr(models.TeacherWage(0.75)), nil)
	dispatcher := newYearTeacher(year, w.users[1], models.JobDispatcher, nil, nil)
	gone := newYearTeacher(year, w.users[2], models.JobDean, ptr(models.TeacherWage(0.1)), ptr(now()))

	lsID := inLogSet(t, db, models.LogSetKindCreate, &year, func(ctx context.Context) error {
		return repo.InsertYearTeachers(ctx, []*models.YearTeacher{teacher, dispatcher, gone})
	})

	for _, want := range []*models.YearTeacher{teacher, dispatcher, gone} {
		got, err := repo.GetYearTeacher(t.Context(), year, want.UserID())
		mustNoErr(t, err)
		if got.ID() != want.ID() || !sameYearTeacherData(got.Data(), want.Data()) {
			t.Errorf("got %+v, want %+v", got.Data(), want.Data())
		}
	}
	_, err := repo.GetYearTeacher(t.Context(), year, uuid.NewV7())
	wantErr(t, err, models.ErrUnknownYearTeacher)

	all, err := repo.GetYearTeachers(t.Context(), year)
	mustNoErr(t, err)
	if len(all) != 3 || all[0].ID() != teacher.ID() || all[2].DeletedAt() == nil {
		t.Fatalf("year staff = %+v", all)
	}

	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	byEntity := logByEntity(logs)
	if len(logs) != 3 || !sameYearTeacherData(byEntity[gone.ID()].New(), gone.Data()) {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := byEntity[teacher.ID()].Prev(); ok {
		t.Fatal("create log has prev")
	}
	mustNoErr(t, repo.InsertYearTeachers(t.Context(), nil))
}

func TestYearTeacherConstraints(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewYearTeacherRepository(db)
	w := newStaffWorld(t, db, 1, 2025)
	year := w.years[2025]
	gone := newYearTeacher(year, w.users[0], models.JobAssistant, ptr(models.TeacherWage(1)), ptr(now()))
	inLogSet(t, db, models.LogSetKindCreate, &year, func(ctx context.Context) error {
		return repo.InsertYearTeachers(ctx, []*models.YearTeacher{gone})
	})

	insert := func(yt *models.YearTeacher) error {
		_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, &year, nil),
			func(ctx context.Context) error { return repo.InsertYearTeachers(ctx, []*models.YearTeacher{yt}) })
		return err
	}
	// вторая строка человека в году, первая удалена
	wantErr(t, insert(newYearTeacher(year, w.users[0], models.JobProfessor, ptr(models.TeacherWage(1)), nil)), models.ErrAlreadyInYear)
	wantErr(t, insert(newYearTeacher(uuid.NewV7(), w.users[0], models.JobProfessor, ptr(models.TeacherWage(1)), nil)), models.ErrUnknownYear)
	wantErr(t, insert(newYearTeacher(year, uuid.NewV7(), models.JobProfessor, ptr(models.TeacherWage(1)), nil)), models.ErrUnknownUser)

	_, err := repo.GetYearTeachers(t.Context(), uuid.NewV7())
	wantErr(t, err, models.ErrUnknownYear)
}

func TestYearTeacherStatesAndHistory(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewYearTeacherRepository(db)
	w := newStaffWorld(t, db, 1, 2025, 2024)
	year := w.years[2025]
	yt := newYearTeacher(year, w.users[0], models.JobAssistant, ptr(models.TeacherWage(0.5)), nil)
	inLogSet(t, db, models.LogSetKindCreate, &year, func(ctx context.Context) error {
		return repo.InsertYearTeachers(ctx, []*models.YearTeacher{yt})
	})

	// год и пользователь не меняются, даже если их передать
	deletedAt := now()
	next := models.NewYearTeacherData(w.years[2024], uuid.NewV7(), models.JobDispatcher, nil, &deletedAt)
	updateID := inLogSet(t, db, models.LogSetKindUpdate, &year, func(ctx context.Context) error {
		states, err := repo.GetStates(ctx, []uuid.UUID{yt.ID(), uuid.NewV7()})
		if err != nil {
			return err
		}
		if len(states) != 1 || !sameYearTeacherData(states[yt.ID()], yt.Data()) {
			t.Fatalf("states = %+v", states)
		}
		return repo.SetStates(ctx, map[uuid.UUID]models.YearTeacherData{yt.ID(): next})
	})

	got, err := repo.GetYearTeacher(t.Context(), year, w.users[0])
	mustNoErr(t, err)
	want := models.NewYearTeacherData(year, w.users[0], models.JobDispatcher, nil, &deletedAt)
	if !sameYearTeacherData(got.Data(), want) {
		t.Fatalf("got %+v", got.Data())
	}
	history, err := repo.GetEntityLogs(t.Context(), yt.ID())
	mustNoErr(t, err)
	if len(history) != 2 || history[1].LogSet.ID() != updateID || *history[1].YearID() != year {
		t.Fatalf("history = %+v", history)
	}
	prev, ok := history[1].Prev()
	if !ok || !sameYearTeacherData(prev, yt.Data()) || !sameYearTeacherData(history[1].New(), want) {
		t.Fatalf("update log = %+v", history[1].Log)
	}
}

// последняя строка - по году начала (name), затем по id, кроме исключённого года; удалённые строки тоже
func TestYearTeacherLatest(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewYearTeacherRepository(db)
	w := newStaffWorld(t, db, 4, 2024, 2022, 2025)
	sameName := newYear(2024) // второй год с тем же name, вставлен позже: id больше
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repository.NewYearRepository(db).InsertYear(ctx, sameName)
	})
	a, b, c, none := w.users[0], w.users[1], w.users[2], w.users[3]
	wage := func(v float32) *models.TeacherWage { return ptr(models.TeacherWage(v)) }
	rows := []*models.YearTeacher{
		// a: 2024 вставлен раньше 2022 - последний всё равно 2024; 2025 исключён
		newYearTeacher(w.years[2024], a, models.JobAssociateProfessor, wage(0.75), nil),
		newYearTeacher(w.years[2022], a, models.JobProfessor, wage(0.25), nil),
		newYearTeacher(w.years[2025], a, models.JobDean, wage(1), nil),
		// b: два года 2024, последний - с большим id строки; удалённая строка считается
		newYearTeacher(w.years[2024], b, models.JobAssistant, wage(0.5), nil),
		newYearTeacher(sameName.ID(), b, models.JobDispatcher, nil, ptr(now())),
		// c: только в исключённом году
		newYearTeacher(w.years[2025], c, models.JobProfessor, wage(1), nil),
	}
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertYearTeachers(ctx, rows)
	})

	got, err := repo.GetLatestYearTeachers(t.Context(), []uuid.UUID{a, b, c, none}, w.years[2025])
	mustNoErr(t, err)
	if len(got) != 2 {
		t.Fatalf("got %d users: %+v", len(got), got)
	}
	if !sameYearTeacherData(got[a], rows[0].Data()) {
		t.Errorf("a: %+v", got[a])
	}
	if !sameYearTeacherData(got[b], rows[4].Data()) {
		t.Errorf("b: %+v", got[b])
	}
	got, err = repo.GetLatestYearTeachers(t.Context(), []uuid.UUID{a}, w.years[2024])
	mustNoErr(t, err)
	if !sameYearTeacherData(got[a], rows[2].Data()) {
		t.Errorf("a except 2024: %+v", got[a])
	}
	got, err = repo.GetLatestYearTeachers(t.Context(), nil, w.years[2024])
	if err != nil || len(got) != 0 {
		t.Fatalf("empty = %v, %v", got, err)
	}
}
