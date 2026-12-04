package repository_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
)

func newFileImport(yearID uuid.UUID, hash string, opts models.ImportOptions) *models.FileImport {
	return models.NewFileImport(uuid.NewV7(), yearID, models.NewFileImportData("РНК "+hash+".xlsx", hash, opts, nil))
}

func sameFileImport(t *testing.T, got, want models.FileImport) {
	t.Helper()
	if got.ID() != want.ID() || got.YearID() != want.YearID() || got.Name() != want.Name() || got.Hash() != want.Hash() ||
		got.Options().Mode() != want.Options().Mode() || !slices.Equal(got.Options().ZeroForms(), want.Options().ZeroForms()) ||
		!sameTime(got.DeletedAt(), want.DeletedAt()) {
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
	db := newTypedDB(t)
	repo := repository.NewFileImportRepository(db)
	year, other := fileImportYears(t, db)
	replace := newFileImport(year, "a", models.NewImportOptions(models.ImportModeReplace,
		[]models.StudyForm{models.StudyFormPostgraduate, models.StudyFormFullTime}))
	increment := newFileImport(year, "b", models.NewImportOptions(models.ImportModeIncrement, nil))
	gone := models.NewFileImport(uuid.NewV7(), year, models.NewFileImportData("old.xlsx", "c",
		models.NewImportOptions(models.ImportModeReplace, nil), ptr(now())))
	foreign := newFileImport(other, "a", models.NewImportOptions(models.ImportModeReplace, nil))

	lsID := inLogSet(t, db, models.LogSetKindImport, &year, func(ctx context.Context) error {
		return errors.Join(repo.InsertFileImport(ctx, replace), repo.InsertFileImport(ctx, increment),
			repo.InsertFileImport(ctx, gone), repo.InsertFileImport(ctx, foreign))
	})

	for _, want := range []*models.FileImport{replace, increment, gone, foreign} {
		got, err := repo.GetFileImport(t.Context(), want.ID())
		mustNoErr(t, err)
		sameFileImport(t, *got, *want)
	}
	_, err := repo.GetFileImport(t.Context(), uuid.NewV7())
	wantErr(t, err, models.ErrFileNotFound)

	got, err := repo.GetFileImportByHash(t.Context(), year, "c")
	mustNoErr(t, err)
	sameFileImport(t, *got, *gone)
	got, err = repo.GetFileImportByHash(t.Context(), other, "a")
	mustNoErr(t, err)
	sameFileImport(t, *got, *foreign)
	_, err = repo.GetFileImportByHash(t.Context(), other, "b")
	wantErr(t, err, models.ErrFileNotFound)

	list, err := repo.GetFileImportsByYear(t.Context(), year, false)
	mustNoErr(t, err)
	if len(list) != 2 {
		t.Fatalf("live = %+v", list)
	}
	sameFileImport(t, list[0], *replace)
	sameFileImport(t, list[1], *increment)
	list, err = repo.GetFileImportsByYear(t.Context(), year, true)
	mustNoErr(t, err)
	if len(list) != 3 || list[2].ID() != gone.ID() {
		t.Fatalf("all = %+v", list)
	}

	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	if len(logs) != 4 || logs[0].EntityID() != replace.ID() {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := logs[0].Prev(); ok {
		t.Error("create log has prev")
	}
	if zf := logs[0].New().Options().ZeroForms(); !slices.Equal(zf, replace.Options().ZeroForms()) {
		t.Errorf("snapshot zero forms = %v", zf)
	}

	_, err = repo.GetFileImportData(t.Context(), replace.ID())
	wantErr(t, err, errors.ErrUnsupported)
}

func TestFileImportDuplicateHash(t *testing.T) {
	db := newTypedDB(t)
	repo := repository.NewFileImportRepository(db)
	year, _ := fileImportYears(t, db)
	gone := models.NewFileImport(uuid.NewV7(), year, models.NewFileImportData("old.xlsx", "h",
		models.NewImportOptions(models.ImportModeReplace, nil), ptr(now())))
	inLogSet(t, db, models.LogSetKindImport, &year, func(ctx context.Context) error {
		return repo.InsertFileImport(ctx, gone)
	})
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindImport, &year, nil),
		func(ctx context.Context) error {
			return repo.InsertFileImport(ctx, newFileImport(year, "h", models.NewImportOptions(models.ImportModeIncrement, nil)))
		})
	wantErr(t, err, models.ErrDuplicateName)
}

func TestFileImportStates(t *testing.T) {
	db := newTypedDB(t)
	repo := repository.NewFileImportRepository(db)
	year, _ := fileImportYears(t, db)
	f := newFileImport(year, "h", models.NewImportOptions(models.ImportModeReplace, []models.StudyForm{models.StudyFormPartTime}))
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
	if !slices.Equal(history[1].New().Options().ZeroForms(), []models.StudyForm{models.StudyFormPartTime}) {
		t.Fatalf("snapshot options = %+v", history[1].New().Options())
	}

	mustNoErr(t, repo.SetStates(t.Context(), nil))
}
