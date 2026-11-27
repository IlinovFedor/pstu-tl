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

// recordWriter Write-точка записей: через неё идут все изменения записей (создание, правка, импорт,
// откат). Проверяет итоговое состояние (уникальность ключа, единственная жёсткая проверка) и пишет
type recordWriter struct {
	repo RecordsRepository
}

// write создаёт записи created (действия создания в операции operationID) и применяет actions.
// Все записи из года yearName. Занятый ключ: models.ErrDuplicateRecordKey, ничего не пишется
func (w recordWriter) write(ctx context.Context, yearName int, operationID uuid.UUID, created []*models.Record, actions []*models.RecordAction) error {
	changed := make([]models.Record, 0, len(created)+len(actions))
	for _, r := range created {
		changed = append(changed, *r)
	}
	for _, a := range actions {
		changed = append(changed, *models.NewRecord(a.RecordID(), yearName, a.NewData()))
	}
	if err := ensureUniqueKeys(ctx, w.repo, yearName, changed); err != nil {
		return err
	}
	if len(created) > 0 {
		if err := w.repo.InsertRecords(ctx, created, operationID); err != nil {
			return fmt.Errorf("failed to insert records: %w", err)
		}
	}
	if len(actions) > 0 {
		if err := w.repo.ApplyRecordActions(ctx, actions); err != nil {
			return fmt.Errorf("failed to apply record actions: %w", err)
		}
	}
	return nil
}
