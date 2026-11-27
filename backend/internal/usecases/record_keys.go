package usecases

import (
	"context"
	"fmt"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// recordWriter Write-точка записей: через неё идут все изменения записей (создание, правка, импорт,
// откат). Единственную жёсткую проверку (уникальность ключа в году) держит репозиторий
// (models.ErrDuplicateRecordKey), сервис её не дублирует
type recordWriter struct {
	repo RecordsRepository
}

// write применяет actions и создаёт записи created (действия создания в операции operationID).
// Сначала правки, потом вставки: вставка может занять ключ, который освободила правка.
// Занятый ключ: models.ErrDuplicateRecordKey, транзакция откатывается
func (w recordWriter) write(ctx context.Context, operationID uuid.UUID, created []*models.Record, actions []*models.RecordAction) error {
	if len(actions) > 0 {
		if err := w.repo.ApplyRecordActions(ctx, actions); err != nil {
			return fmt.Errorf("failed to apply record actions: %w", err)
		}
	}
	if len(created) > 0 {
		if err := w.repo.InsertRecords(ctx, created, operationID); err != nil {
			return fmt.Errorf("failed to insert records: %w", err)
		}
	}
	return nil
}
