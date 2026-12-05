package storage_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/storage"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

func newFS(t *testing.T) (*storage.LocalFS, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "files", "nested")
	fs, err := storage.NewLocalFS(root)
	if err != nil {
		t.Fatal(err)
	}
	return fs, root
}

func TestLocalFSRoundTrip(t *testing.T) {
	fs, root := newFS(t)
	id := uuid.NewV7()
	data := []byte("шахматка")

	if err := fs.CreateFile(id, data); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, id.String())); err != nil {
		t.Fatalf("file is not named by id: %v", err)
	}
	got, err := fs.GetFile(id)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("GetFile = %q, %v", got, err)
	}

	// существующий не перезаписывается
	if err := fs.CreateFile(id, []byte("другое")); err == nil {
		t.Fatal("CreateFile over existing file: no error")
	}
	if got, _ := fs.GetFile(id); !bytes.Equal(got, data) {
		t.Fatalf("file overwritten: %q", got)
	}

	if err := fs.DeleteFile(id); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.GetFile(id); !errors.Is(err, models.ErrFileNotFound) {
		t.Fatalf("GetFile after delete: %v", err)
	}
	if err := fs.DeleteFile(id); err != nil {
		t.Fatalf("DeleteFile of missing file: %v", err)
	}
}

func TestLocalFSListFiles(t *testing.T) {
	fs, root := newFS(t)
	a, b := uuid.NewV7(), uuid.NewV7()
	for _, id := range []uuid.UUID{a, b} {
		if err := fs.CreateFile(id, nil); err != nil {
			t.Fatal(err)
		}
	}
	// не созданное хранилищем пропускается
	for _, name := range []string{"notes.txt", uuid.NewV7().String() + ".tmp", upper(a.String())} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, uuid.NewV7().String()), 0o750); err != nil {
		t.Fatal(err)
	}

	ids, err := fs.ListFiles()
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(ids, uuid.UUID.Compare)
	if want := []uuid.UUID{a, b}; !slices.Equal(ids, want) {
		t.Fatalf("ListFiles = %v, want %v", ids, want)
	}
}

// upper тот же uuid в верхнем регистре: uuid.Parse его примет, но такое имя хранилище не создаёт
func upper(s string) string {
	return string(bytes.ToUpper([]byte(s)))
}

func TestNewLocalFSNotWritable(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	root := t.TempDir()
	if err := os.Chmod(root, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o700) })
	if _, err := storage.NewLocalFS(root); err == nil {
		t.Fatal("no error for read-only dir")
	}
}

// fileIDs FileImportRepository, у которого есть только GetFileImportIDs
type fileIDs struct {
	usecases.FileImportRepository
	ids []uuid.UUID
}

func (f fileIDs) GetFileImportIDs(context.Context) ([]uuid.UUID, error) {
	return f.ids, nil
}

func TestRemoveOrphanFiles(t *testing.T) {
	fs, _ := newFS(t)
	kept, orphan, missing := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	for _, id := range []uuid.UUID{kept, orphan} {
		if err := fs.CreateFile(id, []byte(id.String())); err != nil {
			t.Fatal(err)
		}
	}

	// missing есть в БД, но не на диске: это не сирота, хранилище его не трогает
	removed, err := usecases.RemoveOrphanFiles(t.Context(), fs, fileIDs{ids: []uuid.UUID{missing, kept}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(removed, []uuid.UUID{orphan}) {
		t.Fatalf("removed %v, want %v", removed, orphan)
	}
	if _, err := fs.GetFile(kept); err != nil {
		t.Fatalf("kept file: %v", err)
	}
	if _, err := fs.GetFile(orphan); !errors.Is(err, models.ErrFileNotFound) {
		t.Fatalf("orphan file: %v", err)
	}
}
