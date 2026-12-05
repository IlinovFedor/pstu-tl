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

func newFileImport(yearID uuid.UUID, hash string, teacherHours bool, deletedAt *time.Time) *models.FileImport {
	return models.NewFileImport(uuid.NewV7(), yearID,
		models.NewFileImportData("Шахматка "+hash+".xlsm", hash, teacherHours, deletedAt))
}

func sameFileImport(t *testing.T, got, want models.FileImport) {
	t.Helper()
	if got.ID() != want.ID() || got.YearID() != want.YearID() || got.Name() != want.Name() || got.Hash() != want.Hash() ||
		got.TeacherHours() != want.TeacherHours() || !sameTime(got.DeletedAt(), want.DeletedAt()) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// fileImportYears два учебных года
func fileImportYears(t *testing.T, db *repository.DB) (uuid.UUID, uuid.UUID) {
	t.Helper()
	var y1, y2 uuid.UUID
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		var err1, err2 error
		y1, err1 = insertYear(ctx, db, nil)
		y2, err2 = insertYear(ctx, db, nil)
		return errors.Join(err1, err2)
	})
	return y1, y2
}

func TestFileImportInsertGet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewFileImportRepository(db)
	year, other := fileImportYears(t, db)
	live := newFileImport(year, "a", true, nil)
	gone := newFileImport(year, "a", false, ptr(now())) // тот же план среди удалённых - не помеха
	gone2 := newFileImport(year, "b", false, ptr(now()))
	foreign := newFileImport(other, "a", false, nil)

	lsID := inLogSet(t, db, models.LogSetKindImport, &year, func(ctx context.Context) error {
		return errors.Join(repo.InsertFileImport(ctx, gone), repo.InsertFileImport(ctx, gone2),
			repo.InsertFileImport(ctx, live), repo.InsertFileImport(ctx, foreign))
	})

	for _, want := range []*models.FileImport{live, gone, gone2, foreign} {
		got, err := repo.GetFileImport(t.Context(), want.ID())
		mustNoErr(t, err)
		sameFileImport(t, *got, *want)
	}
	_, err := repo.GetFileImport(t.Context(), uuid.NewV7())
	wantErr(t, err, models.ErrFileNotFound)

	got, err := repo.GetLiveFileImport(t.Context(), year)
	mustNoErr(t, err)
	sameFileImport(t, *got, *live)
	got, err = repo.GetLiveFileImport(t.Context(), other)
	mustNoErr(t, err)
	sameFileImport(t, *got, *foreign)

	list, err := repo.GetFileImportsByYear(t.Context(), year, false)
	mustNoErr(t, err)
	if len(list) != 1 {
		t.Fatalf("live = %+v", list)
	}
	sameFileImport(t, list[0], *live)
	list, err = repo.GetFileImportsByYear(t.Context(), year, true)
	mustNoErr(t, err)
	if len(list) != 3 || list[0].ID() != live.ID() || list[2].ID() != gone2.ID() {
		t.Fatalf("all = %+v", list)
	}

	ids, err := repo.GetFileImportIDs(t.Context())
	mustNoErr(t, err)
	want := []uuid.UUID{live.ID(), gone.ID(), gone2.ID(), foreign.ID()} // по id: в порядке создания
	if !slices.Equal(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}

	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	byEntity := logByEntity(logs)
	if len(logs) != 4 {
		t.Fatalf("logs = %+v", logs)
	}
	l := byEntity[live.ID()]
	if _, ok := l.Prev(); ok {
		t.Error("create log has prev")
	}
	if !l.New().TeacherHours() || l.New().Hash() != "a" {
		t.Errorf("snapshot = %+v", l.New())
	}
}

func TestFileImportNoLive(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewFileImportRepository(db)
	year, _ := fileImportYears(t, db)
	inLogSet(t, db, models.LogSetKindImport, &year, func(ctx context.Context) error {
		return repo.InsertFileImport(ctx, newFileImport(year, "a", false, ptr(now())))
	})
	_, err := repo.GetLiveFileImport(t.Context(), year)
	wantErr(t, err, models.ErrFileNotFound)
}

// в году одна живая шахматка: вторая живая - ErrLiveFileExists и при вставке, и при восстановлении
func TestFileImportOneLivePerYear(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewFileImportRepository(db)
	year, _ := fileImportYears(t, db)
	live := newFileImport(year, "a", false, nil)
	gone := newFileImport(year, "b", false, ptr(now()))
	inLogSet(t, db, models.LogSetKindImport, &year, func(ctx context.Context) error {
		return errors.Join(repo.InsertFileImport(ctx, live), repo.InsertFileImport(ctx, gone))
	})

	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindImport, &year, nil),
		func(ctx context.Context) error {
			return repo.InsertFileImport(ctx, newFileImport(year, "c", true, nil))
		})
	wantErr(t, err, models.ErrLiveFileExists)

	_, err = db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindFileRestore, &year, nil),
		func(ctx context.Context) error {
			d := gone.Data()
			d.SetDeletedAt(nil)
			return repo.SetStates(ctx, map[uuid.UUID]models.FileImportData{gone.ID(): d})
		})
	wantErr(t, err, models.ErrLiveFileExists)
}

func TestFileImportStates(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewFileImportRepository(db)
	year, _ := fileImportYears(t, db)
	f := newFileImport(year, "h", true, nil)
	createID := inLogSet(t, db, models.LogSetKindImport, &year, func(ctx context.Context) error {
		return repo.InsertFileImport(ctx, f)
	})

	deletedAt := now()
	deleteID := inLogSet(t, db, models.LogSetKindFileDelete, &year, func(ctx context.Context) error {
		states, err := repo.GetStates(ctx, []uuid.UUID{f.ID(), uuid.NewV7()})
		if err != nil {
			return err
		}
		if len(states) != 1 {
			t.Fatalf("states = %+v", states)
		}
		d := states[f.ID()]
		d.SetDeletedAt(&deletedAt)
		return repo.SetStates(ctx, map[uuid.UUID]models.FileImportData{f.ID(): d})
	})

	want := models.NewFileImport(f.ID(), year, f.Data())
	want.SetDeletedAt(&deletedAt)
	got, err := repo.GetFileImport(t.Context(), f.ID())
	mustNoErr(t, err)
	sameFileImport(t, *got, *want)

	history, err := repo.GetEntityLogs(t.Context(), f.ID())
	mustNoErr(t, err)
	if len(history) != 2 || history[0].LogSet.ID() != createID || history[1].LogSet.ID() != deleteID {
		t.Fatalf("history = %+v", history)
	}
	prev, ok := history[1].Prev()
	if !ok || prev.DeletedAt() != nil || !sameTime(history[1].New().DeletedAt(), &deletedAt) {
		t.Fatalf("delete log = %+v", history[1].Log)
	}
	if !history[1].New().TeacherHours() {
		t.Fatalf("snapshot = %+v", history[1].New())
	}

	mustNoErr(t, repo.SetStates(t.Context(), nil))
}
