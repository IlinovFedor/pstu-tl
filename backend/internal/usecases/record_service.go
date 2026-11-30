package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// RecordService правки записей (строк РНК) человеком: создание, изменение, удаление, восстановление.
// Каждый вызов - один LogSet года записи; откат через LogSetService. Права (IsAdminOrEditor) проверяет
// вызывающий слой. Распределение часов сервис не трогает
type RecordService struct {
	transactor  Transactor
	yearRepo    YearRepository
	recordsRepo RecordsRepository
}

func NewRecordService(transactor Transactor, yearRepo YearRepository, recordsRepo RecordsRepository) *RecordService {
	return &RecordService{transactor: transactor, yearRepo: yearRepo, recordsRepo: recordsRepo}
}

func (s *RecordService) GetRecords(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.Record, error) {
	return s.recordsRepo.GetRecordsByYear(ctx, yearID, showDeleted)
}

func (s *RecordService) GetRecord(ctx context.Context, id uuid.UUID) (*models.Record, error) {
	return s.recordsRepo.GetRecord(ctx, id)
}

// GetHistory история одной записи
func (s *RecordService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.RecordData], error) {
	return s.recordsRepo.GetEntityLogs(ctx, id)
}

// CreateRecord создаёт запись в году; deletedAt данных игнорируется. Ключ занят другой записью года
// (живой или удалённой): models.ErrDuplicateRecordKey
func (s *RecordService) CreateRecord(ctx context.Context, yearID uuid.UUID, data models.RecordData) (*models.Record, error) {
	if _, err := s.yearRepo.GetYear(ctx, yearID); err != nil {
		return nil, err
	}
	data.SetDeletedAt(nil)
	record := models.NewRecord(uuid.NewV7(), yearID, data)
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, &yearID, func(ctx context.Context) error {
		if err := ensureUniqueKeys(ctx, s.recordsRepo, yearID, []models.Record{*record}); err != nil {
			return err
		}
		return s.recordsRepo.InsertRecords(ctx, []*models.Record{record})
	})
	if err != nil {
		return nil, err
	}
	return record, nil
}

// UpdateRecord заменяет данные записи целиком. Удалённая запись остаётся удалённой.
// Новый ключ занят другой записью года: models.ErrDuplicateRecordKey
func (s *RecordService) UpdateRecord(ctx context.Context, id uuid.UUID, data models.RecordData) (*models.Record, error) {
	record, err := s.recordsRepo.GetRecord(ctx, id)
	if err != nil {
		return nil, err
	}
	yearID := record.YearID()
	_, err = inLogSet(ctx, s.transactor, models.LogSetKindUpdate, &yearID, func(ctx context.Context) error {
		states, err := s.recordsRepo.GetStates(ctx, []uuid.UUID{id})
		if err != nil {
			return err
		}
		current, ok := states[id]
		if !ok {
			return models.ErrUnknownRecord
		}
		data.SetDeletedAt(current.DeletedAt())
		if data.Key() != current.Key() {
			if err := ensureUniqueKeys(ctx, s.recordsRepo, yearID, []models.Record{*models.NewRecord(id, yearID, data)}); err != nil {
				return err
			}
		}
		return s.recordsRepo.SetStates(ctx, map[uuid.UUID]models.RecordData{id: data})
	})
	if err != nil {
		return nil, err
	}
	return models.NewRecord(id, yearID, data), nil
}

// DeleteRecord мягко удаляет запись
func (s *RecordService) DeleteRecord(ctx context.Context, id uuid.UUID) (*models.Record, error) {
	record, err := s.recordsRepo.GetRecord(ctx, id)
	if err != nil {
		return nil, err
	}
	yearID := record.YearID()
	data, err := softDelete(ctx, s.transactor, s.recordsRepo, &yearID, id, models.ErrUnknownRecord)
	if err != nil {
		return nil, err
	}
	return models.NewRecord(id, yearID, data), nil
}

// RestoreRecord восстанавливает удалённую запись
func (s *RecordService) RestoreRecord(ctx context.Context, id uuid.UUID) (*models.Record, error) {
	record, err := s.recordsRepo.GetRecord(ctx, id)
	if err != nil {
		return nil, err
	}
	yearID := record.YearID()
	data, err := restore(ctx, s.transactor, s.recordsRepo, &yearID, id, models.ErrUnknownRecord)
	if err != nil {
		return nil, err
	}
	return models.NewRecord(id, yearID, data), nil
}
