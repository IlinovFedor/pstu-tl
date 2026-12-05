package repository_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
)

func newFaculty(name string) *models.Faculty {
	return models.NewFaculty(uuid.NewV7(), models.NewFacultyData(name, nil))
}

func TestFacultyInsertGet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewFacultyRepository(db)
	f := newFaculty("  Электротехнический   факультет ")

	lsID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertFaculty(ctx, f)
	})

	got, err := repo.GetFaculty(t.Context(), f.ID())
	mustNoErr(t, err)
	if got.Name() != "Электротехнический факультет" || got.DeletedAt() != nil {
		t.Fatalf("got %q deleted %v", got.Name(), got.DeletedAt())
	}
	_, err = repo.GetFaculty(t.Context(), uuid.NewV7())
	wantErr(t, err, models.ErrUnknownFaculty)

	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	if len(logs) != 1 || logs[0].EntityID() != f.ID() {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := logs[0].Prev(); ok {
		t.Fatal("create log has prev")
	}
	if logs[0].New().Name() != f.Name() {
		t.Fatalf("new = %q", logs[0].New().Name())
	}
}

func TestFacultyDuplicateName(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewFacultyRepository(db)
	deleted := models.NewFaculty(uuid.NewV7(), models.NewFacultyData("ЭТФ", ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertFaculty(ctx, deleted)
	})

	// имя занято удалённым, регистр не важен
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
		func(ctx context.Context) error { return repo.InsertFaculty(ctx, newFaculty("этф")) })
	wantErr(t, err, models.ErrDuplicateName)

	// ё равно е в любом регистре
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertFaculty(ctx, newFaculty("Ёлка"))
	})
	for _, name := range []string{"Елка", "ЕЛКА", "ёлка"} {
		_, err = db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
			func(ctx context.Context) error { return repo.InsertFaculty(ctx, newFaculty(name)) })
		wantErr(t, err, models.ErrDuplicateName)
	}

	// прочая диакритика различается: й не равно и
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		if err := repo.InsertFaculty(ctx, newFaculty("Майский")); err != nil {
			return err
		}
		return repo.InsertFaculty(ctx, newFaculty("Маиский"))
	})
}

func TestFacultyWriteOutsideLogSet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewFacultyRepository(db)
	if err := repo.InsertFaculty(t.Context(), newFaculty("ЭТФ")); err == nil {
		t.Fatal("insert outside LogSet succeeded")
	}
	err := db.WithTx(t.Context(), func(ctx context.Context) error { return repo.InsertFaculty(ctx, newFaculty("ЭТФ")) })
	if err == nil {
		t.Fatal("insert in WithTx without LogSet succeeded")
	}
}

func TestFacultyGetFaculties(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewFacultyRepository(db)
	live, gone := newFaculty("А"), models.NewFaculty(uuid.NewV7(), models.NewFacultyData("Б", ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertFaculty(ctx, live), repo.InsertFaculty(ctx, gone))
	})

	got, err := repo.GetFaculties(t.Context(), false)
	mustNoErr(t, err)
	if len(got) != 1 || got[0].ID() != live.ID() {
		t.Fatalf("live = %+v", got)
	}
	got, err = repo.GetFaculties(t.Context(), true)
	mustNoErr(t, err)
	if len(got) != 2 {
		t.Fatalf("all = %+v", got)
	}
}

func TestFacultyUpsert(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewFacultyRepository(db)
	live := newFaculty("ЭТФ")
	gone := models.NewFaculty(uuid.NewV7(), models.NewFacultyData("ГНФ", ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertFaculty(ctx, live), repo.InsertFaculty(ctx, gone))
	})

	input := []*models.Faculty{
		newFaculty("Итас"), // новая, первое написание
		newFaculty("этф"),  // найденная живая
		newFaculty("ИТАС"), // вариант первой
		newFaculty("гнф"),  // найденная удалённая
		newFaculty("Ёлка"), // новая
		newFaculty("ЕЛКА"), // вариант через е
	}
	var got []models.Faculty
	lsID := inLogSet(t, db, models.LogSetKindImport, nil, func(ctx context.Context) error {
		var err error
		got, err = repo.UpsertFaculties(ctx, input)
		return err
	})

	if len(got) != len(input) {
		t.Fatalf("got %d results", len(got))
	}
	want := []struct {
		id   uuid.UUID
		name string
	}{{input[0].ID(), "Итас"}, {live.ID(), "ЭТФ"}, {input[0].ID(), "Итас"}, {gone.ID(), "ГНФ"},
		{input[4].ID(), "Ёлка"}, {input[4].ID(), "Ёлка"}}
	for i, w := range want {
		if got[i].ID() != w.id || got[i].Name() != w.name || got[i].DeletedAt() != nil {
			t.Errorf("[%d] = %v %q %v, want %v %q", i, got[i].ID(), got[i].Name(), got[i].DeletedAt(), w.id, w.name)
		}
	}

	// лог только у созданных и восстановленной, по одному
	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	byEntity := map[uuid.UUID]models.Log[models.FacultyData]{}
	for _, l := range logs {
		byEntity[l.EntityID()] = l
	}
	if len(logs) != 3 || len(byEntity) != 3 {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := byEntity[input[0].ID()].Prev(); ok {
		t.Error("created faculty log has prev")
	}
	prev, ok := byEntity[gone.ID()].Prev()
	if !ok || prev.DeletedAt() == nil || byEntity[gone.ID()].New().DeletedAt() != nil {
		t.Errorf("restore log = %+v", byEntity[gone.ID()])
	}

	empty, err := repo.UpsertFaculties(t.Context(), nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty upsert = %v, %v", empty, err)
	}
}

func TestFacultyStatesAndHistory(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewFacultyRepository(db)
	f := newFaculty("ЭТФ")
	createID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertFaculty(ctx, f)
	})

	deletedAt := now()
	updateID := inLogSet(t, db, models.LogSetKindUpdate, nil, func(ctx context.Context) error {
		states, err := repo.GetStates(ctx, []uuid.UUID{f.ID(), uuid.NewV7()})
		if err != nil {
			return err
		}
		if len(states) != 1 {
			t.Fatalf("states = %+v", states)
		}
		d := states[f.ID()]
		d.SetName("Электротехнический")
		d.SetDeletedAt(&deletedAt)
		return repo.SetStates(ctx, map[uuid.UUID]models.FacultyData{f.ID(): d})
	})

	got, err := repo.GetFaculty(t.Context(), f.ID())
	mustNoErr(t, err)
	if got.Name() != "Электротехнический" || !sameTime(got.DeletedAt(), &deletedAt) {
		t.Fatalf("got %q %v", got.Name(), got.DeletedAt())
	}

	history, err := repo.GetEntityLogs(t.Context(), f.ID())
	mustNoErr(t, err)
	if len(history) != 2 || history[0].LogSet.ID() != createID || history[1].LogSet.ID() != updateID {
		t.Fatalf("history = %+v", history)
	}
	if history[1].LogSet.Kind() != models.LogSetKindUpdate || history[1].ActorID() != models.SystemUserID {
		t.Fatalf("log set = %+v", history[1].LogSet)
	}
	prev, ok := history[1].Prev()
	if !ok || prev.Name() != "ЭТФ" || history[1].New().Name() != "Электротехнический" {
		t.Fatalf("update log = %+v", history[1].Log)
	}
	if !sameTime(history[1].New().DeletedAt(), &deletedAt) {
		t.Fatalf("snapshot deletedAt = %v, want %v", history[1].New().DeletedAt(), deletedAt)
	}
}

func TestFacultyDuplicateOnSetStates(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewFacultyRepository(db)
	a, b := newFaculty("А"), newFaculty("Б")
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertFaculty(ctx, a), repo.InsertFaculty(ctx, b))
	})
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindUpdate, nil, nil),
		func(ctx context.Context) error {
			return repo.SetStates(ctx, map[uuid.UUID]models.FacultyData{b.ID(): models.NewFacultyData("а", nil)})
		})
	wantErr(t, err, models.ErrDuplicateName)
}
