// Package storage хранит байты файлов (импорт, позже экспорт и отчёты) на диске.
//
// Все файлы лежат плоско в одном каталоге под именем своего id (uuid), без расширения: исходное имя
// хранит БД, а одноимённые файлы с разным содержимым не мешают друг другу. В Docker каталог - volume.
// fsync не делается: если файл пропал после сбоя питания, импорт удаляют и загружают заново
package storage

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

var _ usecases.FileStorage = (*LocalFS)(nil)

// LocalFS файлы в каталоге root
type LocalFS struct {
	root string
}

// NewLocalFS создаёт каталог root, если его нет, и проверяет, что в него можно писать: ошибка прав
// на volume видна при запуске, а не на первом импорте
func NewLocalFS(root string) (*LocalFS, error) {
	if err := os.MkdirAll(root, 0o750); err != nil {
		return nil, fmt.Errorf("cannot create storage dir: %w", err)
	}
	probe, err := os.CreateTemp(root, ".probe-*")
	if err != nil {
		return nil, fmt.Errorf("storage dir is not writable: %w", err)
	}
	name := probe.Name()
	return &LocalFS{root: root}, errors.Join(probe.Close(), os.Remove(name))
}

func (l *LocalFS) path(id uuid.UUID) string {
	return filepath.Join(l.root, id.String())
}

// CreateFile пишет новый файл; существующий не перезаписывается. При ошибке записи недописанный
// файл удаляется
func (l *LocalFS) CreateFile(id uuid.UUID, data []byte) error {
	f, err := os.OpenFile(l.path(id), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if errClose := f.Close(); err == nil {
		err = errClose
	}
	if err != nil {
		return errors.Join(err, os.Remove(f.Name()))
	}
	return nil
}

// GetFile возвращает models.ErrFileNotFound, если файла нет
func (l *LocalFS) GetFile(id uuid.UUID) ([]byte, error) {
	data, err := os.ReadFile(l.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%w: %v", models.ErrFileNotFound, id)
	}
	return data, err
}

// DeleteFile удаляет файл; удаление отсутствующего не ошибка
func (l *LocalFS) DeleteFile(id uuid.UUID) error {
	err := os.Remove(l.path(id))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// ListFiles id всех файлов. Записи каталога, имя которых не uuid, пропускаются: их хранилище не создавало
func (l *LocalFS) ListFiles() ([]uuid.UUID, error) {
	entries, err := os.ReadDir(l.root)
	if err != nil {
		return nil, err
	}
	var ids []uuid.UUID
	for _, e := range entries {
		if !e.Type().IsRegular() {
			continue
		}
		if id, err := uuid.Parse(e.Name()); err == nil && id.String() == e.Name() {
			ids = append(ids, id)
		}
	}
	return ids, nil
}
