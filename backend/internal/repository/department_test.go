package repository_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
)

func newDepartment(name string) *models.Department {
	return models.NewDepartment(uuid.NewV7(), models.NewDepartmentData(name, nil))
}

func TestDepartmentInsertGet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDepartmentRepository(db)
	f := newDepartment("  Электротехнический   факультет ")

	lsID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertDepartment(ctx, f)
	})

	got, err := repo.GetDepartment(t.Context(), f.ID())
	mustNoErr(t, err)
	if got.Name() != "Электротехнический факультет" || got.DeletedAt() != nil {
		t.Fatalf("got %q deleted %v", got.Name(), got.DeletedAt())
	}
	_, err = repo.GetDepartment(t.Context(), uuid.NewV7())
	wantErr(t, err, models.ErrUnknownDepartment)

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

func TestDepartmentDuplicateName(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDepartmentRepository(db)
	deleted := models.NewDepartment(uuid.NewV7(), models.NewDepartmentData("ЭТФ", ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertDepartment(ctx, deleted)
	})

	// имя занято удалённым, регистр не важен
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
		func(ctx context.Context) error { return repo.InsertDepartment(ctx, newDepartment("этф")) })
	wantErr(t, err, models.ErrDuplicateName)

	// ё равно е
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertDepartment(ctx, newDepartment("Ёлка"))
	})
	_, err = db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
		func(ctx context.Context) error { return repo.InsertDepartment(ctx, newDepartment("Елка")) })
	wantErr(t, err, models.ErrDuplicateName)
}

func TestDepartmentWriteOutsideLogSet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDepartmentRepository(db)
	if err := repo.InsertDepartment(t.Context(), newDepartment("ЭТФ")); err == nil {
		t.Fatal("insert outside LogSet succeeded")
	}
	err := db.WithTx(t.Context(), func(ctx context.Context) error { return repo.InsertDepartment(ctx, newDepartment("ЭТФ")) })
	if err == nil {
		t.Fatal("insert in WithTx without LogSet succeeded")
	}
}

func TestDepartmentGetDepartments(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDepartmentRepository(db)
	live, gone := newDepartment("А"), models.NewDepartment(uuid.NewV7(), models.NewDepartmentData("Б", ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertDepartment(ctx, live), repo.InsertDepartment(ctx, gone))
	})

	got, err := repo.GetDepartments(t.Context(), false)
	mustNoErr(t, err)
	if len(got) != 1 || got[0].ID() != live.ID() {
		t.Fatalf("live = %+v", got)
	}
	got, err = repo.GetDepartments(t.Context(), true)
	mustNoErr(t, err)
	if len(got) != 2 {
		t.Fatalf("all = %+v", got)
	}
}

func TestDepartmentUpsert(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDepartmentRepository(db)
	live := newDepartment("ЭТФ")
	gone := models.NewDepartment(uuid.NewV7(), models.NewDepartmentData("ГНФ", ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertDepartment(ctx, live), repo.InsertDepartment(ctx, gone))
	})

	input := []*models.Department{
		newDepartment("Итас"), // новая, первое написание
		newDepartment("этф"),  // найденная живая
		newDepartment("ИТАС"), // вариант первой
		newDepartment("гнф"),  // найденная удалённая
	}
	var got []models.Department
	lsID := inLogSet(t, db, models.LogSetKindImport, nil, func(ctx context.Context) error {
		var err error
		got, err = repo.UpsertDepartments(ctx, input)
		return err
	})

	if len(got) != len(input) {
		t.Fatalf("got %d results", len(got))
	}
	want := []struct {
		id   uuid.UUID
		name string
	}{{input[0].ID(), "Итас"}, {live.ID(), "ЭТФ"}, {input[0].ID(), "Итас"}, {gone.ID(), "ГНФ"}}
	for i, w := range want {
		if got[i].ID() != w.id || got[i].Name() != w.name || got[i].DeletedAt() != nil {
			t.Errorf("[%d] = %v %q %v, want %v %q", i, got[i].ID(), got[i].Name(), got[i].DeletedAt(), w.id, w.name)
		}
	}

	// лог только у созданной и восстановленной, по одному
	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	byEntity := map[uuid.UUID]models.Log[models.DepartmentData]{}
	for _, l := range logs {
		byEntity[l.EntityID()] = l
	}
	if len(logs) != 2 || len(byEntity) != 2 {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := byEntity[input[0].ID()].Prev(); ok {
		t.Error("created department log has prev")
	}
	prev, ok := byEntity[gone.ID()].Prev()
	if !ok || prev.DeletedAt() == nil || byEntity[gone.ID()].New().DeletedAt() != nil {
		t.Errorf("restore log = %+v", byEntity[gone.ID()])
	}

	empty, err := repo.UpsertDepartments(t.Context(), nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty upsert = %v, %v", empty, err)
	}
}

func TestDepartmentStatesAndHistory(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDepartmentRepository(db)
	f := newDepartment("ЭТФ")
	createID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertDepartment(ctx, f)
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
		return repo.SetStates(ctx, map[uuid.UUID]models.DepartmentData{f.ID(): d})
	})

	got, err := repo.GetDepartment(t.Context(), f.ID())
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

func TestDepartmentDuplicateOnSetStates(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDepartmentRepository(db)
	a, b := newDepartment("А"), newDepartment("Б")
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertDepartment(ctx, a), repo.InsertDepartment(ctx, b))
	})
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindUpdate, nil, nil),
		func(ctx context.Context) error {
			return repo.SetStates(ctx, map[uuid.UUID]models.DepartmentData{b.ID(): models.NewDepartmentData("а", nil)})
		})
	wantErr(t, err, models.ErrDuplicateName)
}
