package repository_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
)

func newYear(name int) *models.Year {
	return models.NewYear(uuid.NewV7(), models.NewYearData(name, 900, 100, 200, 300, 50, nil))
}

func TestYearInsertGet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewYearRepository(db)
	y := newYear(2025)

	// LogSet создания без года: FK log_set.year_id не даёт сослаться на ещё не вставленный год
	lsID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertYear(ctx, y)
	})

	got, err := repo.GetYear(t.Context(), y.ID())
	mustNoErr(t, err)
	if got.Data() != y.Data() {
		t.Fatalf("got %+v, want %+v", got.Data(), y.Data())
	}
	_, err = repo.GetYear(t.Context(), uuid.NewV7())
	wantErr(t, err, models.ErrUnknownYear)

	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	if len(logs) != 1 || logs[0].EntityID() != y.ID() {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := logs[0].Prev(); ok {
		t.Fatal("create log has prev")
	}
	if logs[0].New() != y.Data() {
		t.Fatalf("new = %+v", logs[0].New())
	}
}

func TestYearGetYears(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewYearRepository(db)
	// имя не уникально
	live, same := newYear(2024), newYear(2024)
	gone := models.NewYear(uuid.NewV7(), models.NewYearData(2023, 0, 0, 0, 0, 0, ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertYear(ctx, live), repo.InsertYear(ctx, same), repo.InsertYear(ctx, gone))
	})

	got, err := repo.GetYears(t.Context(), false)
	mustNoErr(t, err)
	if len(got) != 2 || got[0].ID() != live.ID() || got[1].ID() != same.ID() {
		t.Fatalf("live = %+v", got)
	}
	got, err = repo.GetYears(t.Context(), true)
	mustNoErr(t, err)
	if len(got) != 3 || got[2].ID() != gone.ID() || !sameTime(got[2].DeletedAt(), gone.DeletedAt()) {
		t.Fatalf("all = %+v", got)
	}
}

func TestYearStatesAndHistory(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewYearRepository(db)
	y := newYear(2025)
	createID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertYear(ctx, y)
	})

	deletedAt := now()
	var want models.YearData
	updateID := inLogSet(t, db, models.LogSetKindUpdate, ptr(y.ID()), func(ctx context.Context) error {
		states, err := repo.GetStates(ctx, []uuid.UUID{y.ID(), uuid.NewV7()})
		if err != nil {
			return err
		}
		if len(states) != 1 {
			t.Fatalf("states = %+v", states)
		}
		d := states[y.ID()]
		d.SetName(2026)
		d.SetWageNormalHours(1)
		d.SetExtHourlyWageTier1(2)
		d.SetExtHourlyWageTier2(3)
		d.SetExtHourlyWageTier3(4)
		d.SetWageTolerance(5)
		d.SetDeletedAt(&deletedAt)
		want = d
		return repo.SetStates(ctx, map[uuid.UUID]models.YearData{y.ID(): d})
	})

	got, err := repo.GetYear(t.Context(), y.ID())
	mustNoErr(t, err)
	if got.Name() != 2026 || got.WageNormalHours() != 1 || got.ExtHourlyWageTier1() != 2 || got.ExtHourlyWageTier2() != 3 ||
		got.ExtHourlyWageTier3() != 4 || got.WageTolerance() != 5 || !sameTime(got.DeletedAt(), &deletedAt) {
		t.Fatalf("got %+v", got.Data())
	}

	history, err := repo.GetEntityLogs(t.Context(), y.ID())
	mustNoErr(t, err)
	if len(history) != 2 || history[0].LogSet.ID() != createID || history[1].LogSet.ID() != updateID {
		t.Fatalf("history = %+v", history)
	}
	if yid := history[1].LogSet.YearID(); yid == nil || *yid != y.ID() {
		t.Fatalf("log set year = %v", yid)
	}
	prev, ok := history[1].Prev()
	if !ok || prev != y.Data() {
		t.Fatalf("prev = %+v", prev)
	}
	next := history[1].New()
	if next.Name() != want.Name() || next.WageTolerance() != want.WageTolerance() || !sameTime(next.DeletedAt(), &deletedAt) {
		t.Fatalf("new = %+v", next)
	}
}
