package usecases

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// RecordService правки записей (строк РНК) человеком: создание, изменение, удаление, восстановление.
// Каждый вызов это одна Operation, запись идёт через recordWriter; откат через HistoryService.Revert.
// Права (IsAdminOrEditor) проверяет вызывающий слой.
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

// CreateRecord создаёт запись в году. Занятый ключ: models.ErrDuplicateRecordKey; deletedAt данных игнорируется
func (s *RecordService) CreateRecord(ctx context.Context, yearName int, data models.RecordData) (*models.Record, error) {
	data.SetDeletedAt(nil)
	record := models.NewRecord(uuid.NewV7(), yearName, data)

	err := s.transactor.WithTx(ctx, func(ctx context.Context) error {
		if _, err := s.yearRepo.GetYear(ctx, yearName); err != nil {
			return err
		}
		op, err := s.insertOperation(ctx, yearName)
		if err != nil {
			return err
		}
		return recordWriter{repo: s.recordsRepo}.write(ctx, yearName, op.Id(), []*models.Record{record}, nil)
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
		op, err := s.insertOperation(ctx, record.YearName())
		if err != nil {
			return err
		}
		action := models.NewRecordAction(uuid.NewV7(), op.Id(), id, nil, data)
		if err := (recordWriter{repo: s.recordsRepo}).write(ctx, record.YearName(), op.Id(), nil, []*models.RecordAction{action}); err != nil {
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

// insertOperation операция правки человеком в году
func (s *RecordService) insertOperation(ctx context.Context, yearName int) (*models.Operation, error) {
	return s.operationRepo.InsertOperation(ctx, models.NewOperation(uuid.NewV7(), &yearName, "", models.OperationKindEdit, nil, nil))
}
