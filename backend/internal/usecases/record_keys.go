package usecases

import (
	"context"
	"fmt"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// ensureUniqueKeys проверяет уникальность ключа (models.RecordKey) после записи changed: ключ каждой
// записи из changed не занят другой записью года, живой или удалённой, и не совпадает с ключом
// другой записи из changed. changed это новое состояние записей, в том числе ещё не созданных.
// Вызывается в транзакции до записи; при нарушении возвращает models.ErrDuplicateRecordKey
func ensureUniqueKeys(ctx context.Context, repo RecordsRepository, yearName int, changed []models.Record) error {
	if len(changed) == 0 {
		return nil
	}
	records, err := repo.GetRecordsByYear(ctx, yearName, true)
	if err != nil {
		return fmt.Errorf("failed to get records: %w", err)
	}

	keys := make(map[uuid.UUID]models.RecordKey, len(records)+len(changed))
	for _, r := range records {
		keys[r.Id()] = r.Key()
	}
	for _, r := range changed {
		keys[r.Id()] = r.Key()
	}
	owners := make(map[models.RecordKey][]uuid.UUID, len(keys))
	for id, k := range keys {
		owners[k] = append(owners[k], id)
	}

	for _, r := range changed {
		for _, other := range owners[r.Key()] {
			if other != r.Id() {
				return fmt.Errorf("%w: records %v and %v", models.ErrDuplicateRecordKey, r.Id(), other)
			}
		}
	}
	return nil
}
