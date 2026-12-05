package repository_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
)

// после вложенного WithLogSet запись вне LogSet снова ошибка: app.log_set_id возвращается к прежнему
func TestWithLogSetResetsCurrent(t *testing.T) {
	db, _ := newDB(t)
	faculties := repository.NewFacultyRepository(db)
	f := newFaculty("А")
	err := db.WithTx(t.Context(), func(ctx context.Context) error {
		if _, err := db.WithLogSet(ctx, models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
			func(ctx context.Context) error { return faculties.InsertFaculty(ctx, f) }); err != nil {
			t.Fatal(err)
		}
		return faculties.InsertFaculty(ctx, newFaculty("Б"))
	})
	if err == nil {
		t.Fatal("write outside LogSet succeeded")
	}
	_, err = faculties.GetFaculty(t.Context(), f.ID())
	wantErr(t, err, models.ErrUnknownFaculty)
}

func TestWithLogSetSavepointKeepsOthers(t *testing.T) {
	db, _ := newDB(t)
	faculties := repository.NewFacultyRepository(db)
	logSets := repository.NewLogSetRepository(db)
	ok1, bad, ok2 := newFaculty("А"), newFaculty("Б"), newFaculty("В")
	idBad := uuid.NewV7()
	var id1, id2 uuid.UUID

	mustNoErr(t, db.WithTx(t.Context(), func(ctx context.Context) error {
		ls, err := db.WithLogSet(ctx, models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
			func(ctx context.Context) error { return faculties.InsertFaculty(ctx, ok1) })
		if err != nil {
			return err
		}
		id1 = ls.ID()
		_, err = db.WithLogSet(ctx, models.NewLogSet(idBad, uuid.Nil(), models.LogSetKindCreate, nil, nil),
			func(ctx context.Context) error {
				if err := faculties.InsertFaculty(ctx, bad); err != nil {
					return err
				}
				return errors.New("boom")
			})
		if err == nil {
			t.Fatal("bad LogSet succeeded")
		}
		ls, err = db.WithLogSet(ctx, models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
			func(ctx context.Context) error { return faculties.InsertFaculty(ctx, ok2) })
		if err != nil {
			return err
		}
		id2 = ls.ID()
		return nil
	}))

	_, err := faculties.GetFaculty(t.Context(), bad.ID())
	wantErr(t, err, models.ErrUnknownFaculty)
	_, err = logSets.GetLogSet(t.Context(), idBad)
	wantErr(t, err, models.ErrUnknownLogSet)
	for id, f := range map[uuid.UUID]*models.Faculty{id1: ok1, id2: ok2} {
		logs, err := faculties.GetLogsByLogSet(t.Context(), id)
		mustNoErr(t, err)
		if len(logs) != 1 || logs[0].EntityID() != f.ID() {
			t.Errorf("logs of %v = %+v", id, logs)
		}
	}
}

func TestLogSetFeed(t *testing.T) {
	db, _ := newDB(t)
	faculties := repository.NewFacultyRepository(db)
	logSets := repository.NewLogSetRepository(db)

	// актор из ctx; пользователь вставляется в своём LogSet от system
	actor := uuid.NewV7()
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return execInTx(ctx, db, `INSERT INTO users (id, login, name, role) VALUES ($1, 'adm', 'Админ', 'admin')`, actor)
	})

	f := newFaculty("А")
	ctx := models.WithActor(t.Context(), actor)
	first, err := db.WithLogSet(ctx, models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
		func(ctx context.Context) error {
			if err := faculties.InsertFaculty(ctx, f); err != nil {
				return err
			}
			// вторая запись той же сущности: всё равно один лог со снимком в конце LogSet
			d := f.Data()
			d.SetName("Б")
			return faculties.SetStates(ctx, map[uuid.UUID]models.FacultyData{f.ID(): d})
		})
	mustNoErr(t, err)
	if first.ActorID() != actor {
		t.Fatalf("actor = %v", first.ActorID())
	}
	logs, err := faculties.GetLogsByLogSet(t.Context(), first.ID())
	mustNoErr(t, err)
	if len(logs) != 1 || logs[0].New().Name() != "Б" {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := logs[0].Prev(); ok {
		t.Fatal("prev of creation is not nil")
	}

	yearID := uuid.NewV7()
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return execInTx(ctx, db, `INSERT INTO year (id, name, wage_normal_hours, ext_hourly_wage_tier1,
			ext_hourly_wage_tier2, ext_hourly_wage_tier3, wage_tolerance) VALUES ($1, 2026, 1, 1, 1, 1, 1)`, yearID)
	})
	inYear := inLogSet(t, db, models.LogSetKindBatchEdit, &yearID, func(context.Context) error { return nil })

	feed, err := logSets.GetLogSetsByYear(t.Context(), nil)
	mustNoErr(t, err)
	// создание пользователя и системного пользователя (миграция)
	if len(feed) != 4 || feed[1].ID() != first.ID() || feed[1].ChangesCount() != 1 {
		t.Fatalf("feed = %+v", feed)
	}
	if feed[0].ID().Compare(feed[1].ID()) <= 0 {
		t.Fatal("feed is not newest first")
	}
	feed, err = logSets.GetLogSetsByYear(t.Context(), &yearID)
	mustNoErr(t, err)
	if len(feed) != 1 || feed[0].ID() != inYear || feed[0].ChangesCount() != 0 || *feed[0].YearID() != yearID {
		t.Fatalf("year feed = %+v", feed)
	}
}

// execInTx сырой SQL в транзакции из ctx: для подготовки данных доменов, у которых нет репозитория в тесте
func execInTx(ctx context.Context, db *repository.DB, sql string, args ...any) error {
	return repository.ExecForTest(ctx, db, sql, args...)
}

// два LogSet в одной транзакции меняют одну сущность: каждый закрывается в своём конце, а не при COMMIT
func TestWithLogSetClosesAtItsEnd(t *testing.T) {
	db, _ := newDB(t)
	faculties := repository.NewFacultyRepository(db)
	f := newFaculty("А")
	rename := func(ctx context.Context, name string) error {
		d := f.Data()
		d.SetName(name)
		return faculties.SetStates(ctx, map[uuid.UUID]models.FacultyData{f.ID(): d})
	}
	var ids []uuid.UUID
	mustNoErr(t, db.WithTx(t.Context(), func(ctx context.Context) error {
		for _, step := range []func(ctx context.Context) error{
			func(ctx context.Context) error { return faculties.InsertFaculty(ctx, f) },
			func(ctx context.Context) error { return rename(ctx, "Б") },
		} {
			ls, err := db.WithLogSet(ctx, models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil), step)
			if err != nil {
				return err
			}
			ids = append(ids, ls.ID())
		}
		return nil
	}))
	create, err := faculties.GetLogsByLogSet(t.Context(), ids[0])
	mustNoErr(t, err)
	update, err := faculties.GetLogsByLogSet(t.Context(), ids[1])
	mustNoErr(t, err)
	if len(create) != 1 || create[0].New().Name() != "А" {
		t.Fatalf("create logs = %+v", create)
	}
	prev, ok := update[0].Prev()
	if len(update) != 1 || !ok || prev.Name() != "А" || update[0].New().Name() != "Б" {
		t.Fatalf("update logs = %+v", update)
	}
}

// prev первой правки системного пользователя - его снимок из лога создания (миграция 00013), а не NULL
func TestSystemUserFirstUpdateHasPrev(t *testing.T) {
	db, _ := newDB(t)
	users := repository.NewUserRepository(db)
	states, err := users.GetStates(t.Context(), []uuid.UUID{models.SystemUserID})
	mustNoErr(t, err)
	d := states[models.SystemUserID]
	d.SetName("Робот")
	lsID := inLogSet(t, db, models.LogSetKindUpdate, nil, func(ctx context.Context) error {
		return users.SetStates(ctx, map[uuid.UUID]models.UserData{models.SystemUserID: d})
	})
	logs, err := users.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	if len(logs) != 1 {
		t.Fatalf("logs = %+v", logs)
	}
	prev, ok := logs[0].Prev()
	if !ok || prev.Name() != "Система" || logs[0].New().Name() != "Робот" {
		t.Fatalf("log = %+v", logs[0])
	}
}
