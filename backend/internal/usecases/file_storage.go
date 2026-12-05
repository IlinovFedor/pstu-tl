package usecases

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"uuid"
)

// RemoveOrphanFiles удаляет из хранилища файлы, у которых нет строки в БД, и возвращает их id. Сироты
// остаются, если процесс упал между записью байтов и COMMIT импорта. Вызывать при запуске, до приёма
// запросов: файл идущего импорта ещё без строки и был бы удалён.
//
// Хранилище общее для всех видов файлов: когда байты начнут хранить экспорт и отчёты, их id тоже
// должны попасть сюда, иначе их файлы будут удалены
func RemoveOrphanFiles(ctx context.Context, storage FileStorage, imports FileImportRepository) ([]uuid.UUID, error) {
	known, err := imports.GetFileImportIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get file import ids: %w", err)
	}
	stored, err := storage.ListFiles()
	if err != nil {
		return nil, fmt.Errorf("failed to list stored files: %w", err)
	}
	slices.SortFunc(known, uuid.UUID.Compare)
	var removed []uuid.UUID
	var errs []error
	for _, id := range stored {
		if _, found := slices.BinarySearchFunc(known, id, uuid.UUID.Compare); found {
			continue
		}
		if err := storage.DeleteFile(id); err != nil {
			errs = append(errs, fmt.Errorf("failed to remove orphan file %v: %w", id, err))
			continue
		}
		removed = append(removed, id)
	}
	return removed, errors.Join(errs...)
}
