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

func newSpecialization(name string) *models.Specialization {
	return models.NewSpecialization(uuid.NewV7(), models.NewSpecializationData(name, nil))
}

func TestSpecializationInsertGet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewSpecializationRepository(db)
	f := newSpecialization("  Электротехнический   факультет ")

	lsID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertSpecialization(ctx, f)
	})

	got, err := repo.GetSpecialization(t.Context(), f.ID())
	mustNoErr(t, err)
	if got.Name() != "Электротехнический факультет" || got.DeletedAt() != nil {
		t.Fatalf("got %q deleted %v", got.Name(), got.DeletedAt())
	}
	_, err = repo.GetSpecialization(t.Context(), uuid.NewV7())
	wantErr(t, err, models.ErrUnknownSpecialization)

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

func TestSpecializationDuplicateName(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewSpecializationRepository(db)
	deleted := models.NewSpecialization(uuid.NewV7(), models.NewSpecializationData("ЭТФ", ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertSpecialization(ctx, deleted)
	})

	// имя занято удалённым, регистр не важен
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
		func(ctx context.Context) error { return repo.InsertSpecialization(ctx, newSpecialization("этф")) })
	wantErr(t, err, models.ErrDuplicateName)

	// ё равно е
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertSpecialization(ctx, newSpecialization("Ёлка"))
	})
	_, err = db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
		func(ctx context.Context) error { return repo.InsertSpecialization(ctx, newSpecialization("Елка")) })
	wantErr(t, err, models.ErrDuplicateName)
}

func TestSpecializationWriteOutsideLogSet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewSpecializationRepository(db)
	if err := repo.InsertSpecialization(t.Context(), newSpecialization("ЭТФ")); err == nil {
		t.Fatal("insert outside LogSet succeeded")
	}
	err := db.WithTx(t.Context(), func(ctx context.Context) error { return repo.InsertSpecialization(ctx, newSpecialization("ЭТФ")) })
	if err == nil {
		t.Fatal("insert in WithTx without LogSet succeeded")
	}
}

func TestSpecializationGetSpecializations(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewSpecializationRepository(db)
	live, gone := newSpecialization("А"), models.NewSpecialization(uuid.NewV7(), models.NewSpecializationData("Б", ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertSpecialization(ctx, live), repo.InsertSpecialization(ctx, gone))
	})

	got, err := repo.GetSpecializations(t.Context(), false)
	mustNoErr(t, err)
	if len(got) != 1 || got[0].ID() != live.ID() {
		t.Fatalf("live = %+v", got)
	}
	got, err = repo.GetSpecializations(t.Context(), true)
	mustNoErr(t, err)
	if len(got) != 2 {
		t.Fatalf("all = %+v", got)
	}
}

func TestSpecializationUpsert(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewSpecializationRepository(db)
	live := newSpecialization("ЭТФ")
	gone := models.NewSpecialization(uuid.NewV7(), models.NewSpecializationData("ГНФ", ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertSpecialization(ctx, live), repo.InsertSpecialization(ctx, gone))
	})

	input := []*models.Specialization{
		newSpecialization("Итас"), // новая, первое написание
		newSpecialization("этф"),  // найденная живая
		newSpecialization("ИТАС"), // вариант первой
		newSpecialization("гнф"),  // найденная удалённая
	}
	var got []models.Specialization
	lsID := inLogSet(t, db, models.LogSetKindImport, nil, func(ctx context.Context) error {
		var err error
		got, err = repo.UpsertSpecializations(ctx, input)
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
	byEntity := map[uuid.UUID]models.Log[models.SpecializationData]{}
	for _, l := range logs {
		byEntity[l.EntityID()] = l
	}
	if len(logs) != 2 || len(byEntity) != 2 {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := byEntity[input[0].ID()].Prev(); ok {
		t.Error("created specialization log has prev")
	}
	prev, ok := byEntity[gone.ID()].Prev()
	if !ok || prev.DeletedAt() == nil || byEntity[gone.ID()].New().DeletedAt() != nil {
		t.Errorf("restore log = %+v", byEntity[gone.ID()])
	}

	empty, err := repo.UpsertSpecializations(t.Context(), nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty upsert = %v, %v", empty, err)
	}
}

func TestSpecializationStatesAndHistory(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewSpecializationRepository(db)
	f := newSpecialization("ЭТФ")
	createID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertSpecialization(ctx, f)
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
		return repo.SetStates(ctx, map[uuid.UUID]models.SpecializationData{f.ID(): d})
	})

	got, err := repo.GetSpecialization(t.Context(), f.ID())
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

func TestSpecializationDuplicateOnSetStates(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewSpecializationRepository(db)
	a, b := newSpecialization("А"), newSpecialization("Б")
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertSpecialization(ctx, a), repo.InsertSpecialization(ctx, b))
	})
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindUpdate, nil, nil),
		func(ctx context.Context) error {
			return repo.SetStates(ctx, map[uuid.UUID]models.SpecializationData{b.ID(): models.NewSpecializationData("а", nil)})
		})
	wantErr(t, err, models.ErrDuplicateName)
}

func TestSpecializationGetByIDs(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewSpecializationRepository(db)
	live, gone, other := newSpecialization("А"), models.NewSpecialization(uuid.NewV7(), models.NewSpecializationData("Б", ptr(now()))), newSpecialization("В")
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertSpecialization(ctx, live), repo.InsertSpecialization(ctx, gone), repo.InsertSpecialization(ctx, other))
	})
	ids := []uuid.UUID{gone.ID(), live.ID(), uuid.NewV7()}

	got, err := repo.GetSpecializationsByIDs(t.Context(), ids, false)
	mustNoErr(t, err)
	if len(got) != 1 || got[0].ID() != live.ID() {
		t.Fatalf("live = %+v", got)
	}
	got, err = repo.GetSpecializationsByIDs(t.Context(), ids, true)
	mustNoErr(t, err)
	if len(got) != 2 {
		t.Fatalf("all = %+v", got)
	}
	got, err = repo.GetSpecializationsByIDs(t.Context(), nil, true)
	mustNoErr(t, err)
	if len(got) != 0 {
		t.Fatalf("empty = %+v", got)
	}
}

func TestSpecializationGetByYear(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewSpecializationRepository(db)
	used, gone, unused, onlyDeletedRecord, otherYear :=
		newSpecialization("А"), models.NewSpecialization(uuid.NewV7(), models.NewSpecializationData("Б", ptr(now()))),
		newSpecialization("В"), newSpecialization("Г"), newSpecialization("Д")
	year, year2, disc, faculty := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		for _, s := range []*models.Specialization{used, gone, unused, onlyDeletedRecord, otherYear} {
			if err := repo.InsertSpecialization(ctx, s); err != nil {
				return err
			}
		}
		for _, y := range []uuid.UUID{year, year2} {
			if err := execInTx(ctx, db, `INSERT INTO year (id, name, wage_normal_hours, ext_hourly_wage_tier1,
				ext_hourly_wage_tier2, ext_hourly_wage_tier3, wage_tolerance) VALUES ($1, 2026, 1, 1, 1, 1, 1)`, y); err != nil {
				return err
			}
		}
		if err := errors.Join(
			execInTx(ctx, db, `INSERT INTO discipline (id, name) VALUES ($1, 'Д')`, disc),
			execInTx(ctx, db, `INSERT INTO faculty (id, name) VALUES ($1, 'Ф')`, faculty)); err != nil {
			return err
		}
		n := 0
		// две группы у used дают одну специальность в результате
		rec := func(y uuid.UUID, s *models.Specialization, deleted *time.Time) error {
			n++
			recID, groupID := uuid.NewV7(), uuid.NewV7()
			return errors.Join(
				execInTx(ctx, db, `INSERT INTO "group" (id, specialization_id, year_of_enrollment, group_type, faculty_id, sequence_number)
					VALUES ($1, $2, 2026, 'bachelor', $3, $4)`, groupID, s.ID(), faculty, n),
				execInTx(ctx, db, `INSERT INTO record (id, year_id, term, discipline_id, students, record_type, hours, deleted_at)
					VALUES ($1, $2, 'first', $3, 1, 'lecture', 1, $4)`, recID, y, disc, deleted),
				execInTx(ctx, db, `INSERT INTO record_group (record_id, group_id, subgroup) VALUES ($1, $2, 'both')`, recID, groupID))
		}
		return errors.Join(rec(year, used, nil), rec(year, used, nil), rec(year, gone, nil),
			rec(year, onlyDeletedRecord, ptr(now())), rec(year2, otherYear, nil))
	})

	got, err := repo.GetSpecializationsByYear(t.Context(), year)
	mustNoErr(t, err)
	want := []uuid.UUID{used.ID(), gone.ID()}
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
