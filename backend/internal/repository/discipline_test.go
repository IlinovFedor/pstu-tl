package repository_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
)

func newDiscipline(name string) *models.Discipline {
	return models.NewDiscipline(uuid.NewV7(), models.NewDisciplineData(name, nil))
}

func TestDisciplineInsertGet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDisciplineRepository(db)
	f := newDiscipline("  Электротехнический   факультет ")

	lsID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertDiscipline(ctx, f)
	})

	got, err := repo.GetDiscipline(t.Context(), f.ID())
	mustNoErr(t, err)
	if got.Name() != "Электротехнический факультет" || got.DeletedAt() != nil {
		t.Fatalf("got %q deleted %v", got.Name(), got.DeletedAt())
	}
	_, err = repo.GetDiscipline(t.Context(), uuid.NewV7())
	wantErr(t, err, models.ErrUnknownDiscipline)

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

func TestDisciplineDuplicateName(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDisciplineRepository(db)
	deleted := models.NewDiscipline(uuid.NewV7(), models.NewDisciplineData("ЭТФ", ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertDiscipline(ctx, deleted)
	})

	// имя занято удалённым, регистр не важен
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
		func(ctx context.Context) error { return repo.InsertDiscipline(ctx, newDiscipline("этф")) })
	wantErr(t, err, models.ErrDuplicateName)

	// ё равно е
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertDiscipline(ctx, newDiscipline("Ёлка"))
	})
	_, err = db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
		func(ctx context.Context) error { return repo.InsertDiscipline(ctx, newDiscipline("Елка")) })
	wantErr(t, err, models.ErrDuplicateName)
}

func TestDisciplineWriteOutsideLogSet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDisciplineRepository(db)
	if err := repo.InsertDiscipline(t.Context(), newDiscipline("ЭТФ")); err == nil {
		t.Fatal("insert outside LogSet succeeded")
	}
	err := db.WithTx(t.Context(), func(ctx context.Context) error { return repo.InsertDiscipline(ctx, newDiscipline("ЭТФ")) })
	if err == nil {
		t.Fatal("insert in WithTx without LogSet succeeded")
	}
}

func TestDisciplineGetDisciplines(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDisciplineRepository(db)
	live, gone := newDiscipline("А"), models.NewDiscipline(uuid.NewV7(), models.NewDisciplineData("Б", ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertDiscipline(ctx, live), repo.InsertDiscipline(ctx, gone))
	})

	got, err := repo.GetDisciplines(t.Context(), false)
	mustNoErr(t, err)
	if len(got) != 1 || got[0].ID() != live.ID() {
		t.Fatalf("live = %+v", got)
	}
	got, err = repo.GetDisciplines(t.Context(), true)
	mustNoErr(t, err)
	if len(got) != 2 {
		t.Fatalf("all = %+v", got)
	}
}

func TestDisciplineUpsert(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDisciplineRepository(db)
	live := newDiscipline("ЭТФ")
	gone := models.NewDiscipline(uuid.NewV7(), models.NewDisciplineData("ГНФ", ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertDiscipline(ctx, live), repo.InsertDiscipline(ctx, gone))
	})

	input := []*models.Discipline{
		newDiscipline("Итас"), // новая, первое написание
		newDiscipline("этф"),  // найденная живая
		newDiscipline("ИТАС"), // вариант первой
		newDiscipline("гнф"),  // найденная удалённая
	}
	var got []models.Discipline
	lsID := inLogSet(t, db, models.LogSetKindImport, nil, func(ctx context.Context) error {
		var err error
		got, err = repo.UpsertDisciplines(ctx, input)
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
	byEntity := map[uuid.UUID]models.Log[models.DisciplineData]{}
	for _, l := range logs {
		byEntity[l.EntityID()] = l
	}
	if len(logs) != 2 || len(byEntity) != 2 {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := byEntity[input[0].ID()].Prev(); ok {
		t.Error("created discipline log has prev")
	}
	prev, ok := byEntity[gone.ID()].Prev()
	if !ok || prev.DeletedAt() == nil || byEntity[gone.ID()].New().DeletedAt() != nil {
		t.Errorf("restore log = %+v", byEntity[gone.ID()])
	}

	empty, err := repo.UpsertDisciplines(t.Context(), nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty upsert = %v, %v", empty, err)
	}
}

func TestDisciplineStatesAndHistory(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDisciplineRepository(db)
	f := newDiscipline("ЭТФ")
	createID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertDiscipline(ctx, f)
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
		return repo.SetStates(ctx, map[uuid.UUID]models.DisciplineData{f.ID(): d})
	})

	got, err := repo.GetDiscipline(t.Context(), f.ID())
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

func TestDisciplineDuplicateOnSetStates(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDisciplineRepository(db)
	a, b := newDiscipline("А"), newDiscipline("Б")
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertDiscipline(ctx, a), repo.InsertDiscipline(ctx, b))
	})
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindUpdate, nil, nil),
		func(ctx context.Context) error {
			return repo.SetStates(ctx, map[uuid.UUID]models.DisciplineData{b.ID(): models.NewDisciplineData("а", nil)})
		})
	wantErr(t, err, models.ErrDuplicateName)
}

func TestDisciplineGetByIDs(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDisciplineRepository(db)
	live, gone, other := newDiscipline("А"), models.NewDiscipline(uuid.NewV7(), models.NewDisciplineData("Б", ptr(now()))), newDiscipline("В")
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertDiscipline(ctx, live), repo.InsertDiscipline(ctx, gone), repo.InsertDiscipline(ctx, other))
	})
	ids := []uuid.UUID{gone.ID(), live.ID(), uuid.NewV7()}

	got, err := repo.GetDisciplinesByIDs(t.Context(), ids, false)
	mustNoErr(t, err)
	if len(got) != 1 || got[0].ID() != live.ID() {
		t.Fatalf("live = %+v", got)
	}
	got, err = repo.GetDisciplinesByIDs(t.Context(), ids, true)
	mustNoErr(t, err)
	if len(got) != 2 {
		t.Fatalf("all = %+v", got)
	}
	got, err = repo.GetDisciplinesByIDs(t.Context(), nil, true)
	mustNoErr(t, err)
	if len(got) != 0 {
		t.Fatalf("empty = %+v", got)
	}
}

func TestDisciplineGetByYear(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewDisciplineRepository(db)
	used, usedTwice, gone, unused, onlyDeletedRecord, otherYear :=
		newDiscipline("А"), newDiscipline("Б"), models.NewDiscipline(uuid.NewV7(), models.NewDisciplineData("В", ptr(now()))),
		newDiscipline("Г"), newDiscipline("Д"), newDiscipline("Е")
	year, year2 := uuid.NewV7(), uuid.NewV7()
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		for _, d := range []*models.Discipline{used, usedTwice, gone, unused, onlyDeletedRecord, otherYear} {
			if err := repo.InsertDiscipline(ctx, d); err != nil {
				return err
			}
		}
		for _, y := range []uuid.UUID{year, year2} {
			if err := execInTx(ctx, db, `INSERT INTO year (id, name, wage_normal_hours, ext_hourly_wage_tier1,
				ext_hourly_wage_tier2, ext_hourly_wage_tier3, wage_tolerance) VALUES ($1, 2026, 1, 1, 1, 1, 1)`, y); err != nil {
				return err
			}
		}
		rec := func(y uuid.UUID, d *models.Discipline, deleted *time.Time) error {
			return execInTx(ctx, db, `INSERT INTO record (id, year_id, term, discipline_id, subgroup, students, record_type, hours, deleted_at)
				VALUES ($1, $2, 'first', $3, 'both', 1, 'lecture', 1, $4)`, uuid.NewV7(), y, d.ID(), deleted)
		}
		return errors.Join(rec(year, used, nil), rec(year, usedTwice, nil), rec(year, usedTwice, nil), rec(year, gone, nil),
			rec(year, onlyDeletedRecord, ptr(now())), rec(year2, otherYear, nil))
	})

	got, err := repo.GetDisciplinesByYear(t.Context(), year)
	mustNoErr(t, err)
	want := []uuid.UUID{used.ID(), usedTwice.ID(), gone.ID()}
	slices.SortFunc(want, uuid.UUID.Compare)
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i].ID() != want[i] {
			t.Fatalf("[%d] = %v, want %v", i, got[i].ID(), want[i])
		}
	}
}
