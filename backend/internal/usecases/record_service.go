package usecases

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// RecordService правки записей (строк РНК) человеком: создание, изменение, удаление, восстановление, откат.
// Каждый вызов это одна Operation. Права (IsAdminOrEditor) проверяет вызывающий слой.
// Распределение часов сервис не трогает
type RecordService struct {
	transactor    Transactor
	yearRepo      YearRepository
	recordsRepo   RecordsRepository
	operationRepo OperationRepository
}

func NewRecordService(transactor Transactor, yearRepo YearRepository, recordsRepo RecordsRepository, operationRepo OperationRepository) *RecordService {
	return &RecordService{transactor: transactor, yearRepo: yearRepo, recordsRepo: recordsRepo, operationRepo: operationRepo}
}

func (s *RecordService) GetRecords(ctx context.Context, yearName int, showDeleted bool) ([]models.Record, error) {
	return s.recordsRepo.GetRecordsByYear(ctx, yearName, showDeleted)
}

func (s *RecordService) GetRecord(ctx context.Context, id uuid.UUID) (*models.Record, error) {
	return s.recordsRepo.GetRecord(ctx, id)
}

// GetHistory лог одной записи
func (s *RecordService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.RecordAction, error) {
	return s.recordsRepo.GetRecordActions(ctx, id)
}

// GetHistoryByYear лог всех записей года
func (s *RecordService) GetHistoryByYear(ctx context.Context, yearName int) ([]models.RecordAction, error) {
	return s.recordsRepo.GetRecordsActionsByYear(ctx, yearName)
}

// GetOperations операции года (импорты, правки, откаты)
func (s *RecordService) GetOperations(ctx context.Context, yearName int) ([]models.Operation, error) {
	return s.operationRepo.GetOperationsByYear(ctx, yearName)
}

// CreateRecord создаёт запись в году. Повтор ключа разрешён; deletedAt данных игнорируется
func (s *RecordService) CreateRecord(ctx context.Context, yearName int, data models.RecordData) (*models.Record, error) {
	data.SetDeletedAt(nil)
	record := models.NewRecord(uuid.NewV7(), yearName, data)

	err := s.transactor.WithTx(ctx, func(ctx context.Context) error {
		if _, err := s.yearRepo.GetYear(ctx, yearName); err != nil {
			return err
		}
		if err := s.checkUniqueKey(ctx, yearName, data, uuid.Nil()); err != nil {
			return err
		}
		op, err := s.insertOperation(ctx, yearName, models.OperationKindEdit, nil)
		if err != nil {
			return err
		}
		return s.recordsRepo.InsertRecords(ctx, []*models.Record{record}, op.Id())
	})
	if err != nil {
		return nil, err
	}
	return record, nil
}

// UpdateRecord заменяет данные записи целиком. Удалённая запись остаётся удалённой
func (s *RecordService) UpdateRecord(ctx context.Context, id uuid.UUID, data models.RecordData) (*models.Record, error) {
	return s.change(ctx, id, func(current models.RecordData) (models.RecordData, error) {
		data.SetDeletedAt(current.DeletedAt())
		return data, nil
	})
}

// DeleteRecord мягко удаляет запись
func (s *RecordService) DeleteRecord(ctx context.Context, id uuid.UUID) (*models.Record, error) {
	return s.change(ctx, id, func(current models.RecordData) (models.RecordData, error) {
		if current.DeletedAt() != nil {
			return current, fmt.Errorf("%w: record %v is already deleted", models.ErrBadRequest, id)
		}
		now := time.Now()
		current.SetDeletedAt(&now)
		return current, nil
	})
}

// RestoreRecord восстанавливает удалённую запись
func (s *RecordService) RestoreRecord(ctx context.Context, id uuid.UUID) (*models.Record, error) {
	return s.change(ctx, id, func(current models.RecordData) (models.RecordData, error) {
		if current.DeletedAt() == nil {
			return current, fmt.Errorf("%w: record %v is not deleted", models.ErrBadRequest, id)
		}
		current.SetDeletedAt(nil)
		return current, nil
	})
}

// change одна операция с одним действием над записью
func (s *RecordService) change(ctx context.Context, id uuid.UUID, apply func(models.RecordData) (models.RecordData, error)) (*models.Record, error) {
	var res *models.Record
	err := s.transactor.WithTx(ctx, func(ctx context.Context) error {
		record, err := s.recordsRepo.GetRecord(ctx, id)
		if err != nil {
			return err
		}
		data, err := apply(record.Data())
		if err != nil {
			return err
		}
		if newImportKey(data) != newImportKey(record.Data()) {
			if err := s.checkUniqueKey(ctx, record.YearName(), data, id); err != nil {
				return err
			}
		}
		op, err := s.insertOperation(ctx, record.YearName(), models.OperationKindEdit, nil)
		if err != nil {
			return err
		}
		action := models.NewRecordAction(uuid.NewV7(), op.Id(), id, nil, data)
		if err := s.recordsRepo.ApplyRecordActions(ctx, []*models.RecordAction{action}); err != nil {
			return err
		}
		res = models.NewRecord(id, record.YearName(), data)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// checkUniqueKey ключ записи уникален в году среди живых и удалённых записей, кроме самой записи self.
// Ключ тот же, что у импорта (newImportKey)
func (s *RecordService) checkUniqueKey(ctx context.Context, yearName int, data models.RecordData, self uuid.UUID) error {
	records, err := s.recordsRepo.GetRecordsByYear(ctx, yearName, true)
	if err != nil {
		return err
	}
	key := newImportKey(data)
	for _, r := range records {
		if r.Id() != self && newImportKey(r.Data()) == key {
			return fmt.Errorf("%w: record %v", models.ErrDuplicateRecordKey, r.Id())
		}
	}
	return nil
}

func (s *RecordService) insertOperation(ctx context.Context, yearName int, kind models.OperationKind, reverts *uuid.UUID) (*models.Operation, error) {
	return s.operationRepo.InsertOperation(ctx, models.NewOperation(uuid.NewV7(), yearName, "", kind, nil, reverts))
}

// RevertOperation откатывает операцию человека (правку записей или откат). Откат разрешён, только если
// все действия операции над записями лежат на вершине стеков своих записей, иначе
// models.ErrCannotRevertAction и ничего не меняется. Операции импорта и файлов отсюда не откатываются.
// Откат отката возвращает изменение (redo)
func (s *RecordService) RevertOperation(ctx context.Context, operationID uuid.UUID) (*models.Operation, error) {
	var res *models.Operation
	err := s.transactor.WithTx(ctx, func(ctx context.Context) error {
		op, err := s.operationRepo.GetOperation(ctx, operationID)
		if err != nil {
			return err
		}
		if !op.IsHuman() {
			return fmt.Errorf("%w: operation %v is not a manual edit", models.ErrCannotRevertAction, operationID)
		}
		actions, err := s.recordsRepo.GetRecordActionsByOperation(ctx, operationID)
		if err != nil {
			return err
		}
		if len(actions) == 0 {
			return fmt.Errorf("%w: operation %v has no record actions", models.ErrCannotRevertAction, operationID)
		}

		reverts := make([]*models.RecordAction, 0, len(actions))
		revertOpID := uuid.NewV7()
		for _, a := range actions {
			history, err := s.recordsRepo.GetRecordActions(ctx, a.RecordID())
			if err != nil {
				return err
			}
			stack, err := models.NewRecordStack(history)
			if err != nil {
				return err
			}
			if !stack.IsOnTop(a.Id()) {
				return fmt.Errorf("%w: record %v was changed after operation %v", models.ErrCannotRevertAction, a.RecordID(), operationID)
			}
			data, ok, err := stack.StateBefore(a.Id())
			if err != nil {
				return err
			}
			if !ok {
				// стек стал пустым: запись удалена
				data = a.NewData()
				now := time.Now()
				data.SetDeletedAt(&now)
			}
			// откат правки, менявшей ключ, возвращает прежний ключ; за это время его могла занять другая запись
			if newImportKey(data) != newImportKey(a.NewData()) {
				if err := s.checkUniqueKey(ctx, op.YearName(), data, a.RecordID()); err != nil {
					return fmt.Errorf("%w: %w", models.ErrCannotRevertAction, err)
				}
			}
			id := a.Id()
			reverts = append(reverts, models.NewRecordAction(uuid.NewV7(), revertOpID, a.RecordID(), &id, data))
		}

		saved, err := s.operationRepo.InsertOperation(ctx, models.NewOperation(revertOpID, op.YearName(), "", models.OperationKindRevert, nil, &operationID))
		if err != nil {
			return err
		}
		if err := s.recordsRepo.ApplyRecordActions(ctx, reverts); err != nil {
			return err
		}
		res = saved
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
