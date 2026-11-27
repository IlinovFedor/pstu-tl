package usecases

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Адаптеры доменов года к ядру отката (HistoryService)

// entityLogs раскладывает лог по сущностям
func entityLogs[A any](actions []A, entityID func(A) uuid.UUID) map[uuid.UUID][]A {
	res := map[uuid.UUID][]A{}
	for _, a := range actions {
		res[entityID(a)] = append(res[entityID(a)], a)
	}
	return res
}

// --- Записи ---

type recordHistory struct {
	repo RecordsRepository
}

// NewRecordHistory домен записей; откат пишет через Write-точку записей (ключ проверяет репозиторий)
func NewRecordHistory(repo RecordsRepository) HistoryDomain {
	return NewHistoryDomain[models.RecordAction, models.RecordData](models.DomainRecords, recordHistory{repo: repo})
}

func (h recordHistory) ActionsByOperations(ctx context.Context, operationIDs []uuid.UUID) ([]models.RecordAction, error) {
	return h.repo.GetRecordActionsByOperations(ctx, operationIDs)
}

func (h recordHistory) EntityActions(ctx context.Context, _ *models.Operation, ids []uuid.UUID) (map[uuid.UUID][]models.RecordAction, error) {
	actions, err := h.repo.GetRecordActionsByRecords(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to get record actions: %w", err)
	}
	return entityLogs(actions, models.RecordAction.RecordID), nil
}

func (recordHistory) EntityID(a models.RecordAction) uuid.UUID      { return a.RecordID() }
func (recordHistory) OperationID(a models.RecordAction) uuid.UUID   { return a.OperationID() }
func (recordHistory) State(a models.RecordAction) models.RecordData { return a.NewData() }

func (recordHistory) Removed(_ uuid.UUID, last models.RecordData, now time.Time) models.RecordData {
	last.SetDeletedAt(&now)
	return last
}

func (h recordHistory) WriteReverts(ctx context.Context, op *models.Operation, reverts []RevertState[models.RecordData]) error {
	actions := make([]*models.RecordAction, 0, len(reverts))
	for _, r := range reverts {
		actions = append(actions, models.NewRecordAction(uuid.NewV7(), op.Id(), r.EntityID, &r.RevertsActionID, r.State))
	}
	return recordWriter{repo: h.repo}.write(ctx, op.Id(), nil, actions)
}

// --- Распределение ---

type distributionHistory struct {
	repo DistributionRepository
}

// NewDistributionHistory домен распределения; пустой стек это пустое распределение записи
func NewDistributionHistory(repo DistributionRepository) HistoryDomain {
	return NewHistoryDomain[models.DistributionAction, models.Distribution](models.DomainDistribution, distributionHistory{repo: repo})
}

func (h distributionHistory) ActionsByOperations(ctx context.Context, operationIDs []uuid.UUID) ([]models.DistributionAction, error) {
	return h.repo.GetDistributionActionsByOperations(ctx, operationIDs)
}

func (h distributionHistory) EntityActions(ctx context.Context, _ *models.Operation, ids []uuid.UUID) (map[uuid.UUID][]models.DistributionAction, error) {
	actions, err := h.repo.GetDistributionActionsByRecords(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to get distribution actions: %w", err)
	}
	return entityLogs(actions, models.DistributionAction.RecordID), nil
}

func (distributionHistory) EntityID(a models.DistributionAction) uuid.UUID    { return a.RecordID() }
func (distributionHistory) OperationID(a models.DistributionAction) uuid.UUID { return a.OperationID() }
func (distributionHistory) State(a models.DistributionAction) models.Distribution {
	return a.NewDistribution()
}

func (distributionHistory) Removed(recordID uuid.UUID, _ models.Distribution, _ time.Time) models.Distribution {
	return *models.NewDistribution(recordID, nil, false)
}

func (h distributionHistory) WriteReverts(ctx context.Context, op *models.Operation, reverts []RevertState[models.Distribution]) error {
	actions := make([]*models.DistributionAction, 0, len(reverts))
	for _, r := range reverts {
		actions = append(actions, models.NewDistributionAction(uuid.NewV7(), op.Id(), r.EntityID, &r.RevertsActionID,
			r.State.TeachersHours(), r.State.IsError()))
	}
	if err := h.repo.ApplyDistributionActions(ctx, actions); err != nil {
		return fmt.Errorf("failed to apply distribution actions: %w", err)
	}
	return nil
}

// --- Файлы импорта ---

type fileImportHistory struct {
	repo FileImportRepository
}

// NewFileImportHistory домен файлов импорта: состояние файла это deletedAt. Откат создания
// (откат импорта) удаляет файл, откат этого отката восстанавливает
func NewFileImportHistory(repo FileImportRepository) HistoryDomain {
	return NewHistoryDomain[models.FileImportAction, *time.Time](models.DomainFileImports, fileImportHistory{repo: repo})
}

func (h fileImportHistory) ActionsByOperations(ctx context.Context, operationIDs []uuid.UUID) ([]models.FileImportAction, error) {
	return h.repo.GetFileImportActionsByOperations(ctx, operationIDs)
}

func (h fileImportHistory) EntityActions(ctx context.Context, _ *models.Operation, ids []uuid.UUID) (map[uuid.UUID][]models.FileImportAction, error) {
	res := make(map[uuid.UUID][]models.FileImportAction, len(ids))
	for _, id := range ids {
		actions, err := h.repo.GetFileImportActions(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("failed to get file actions: %w", err)
		}
		res[id] = actions
	}
	return res, nil
}

func (fileImportHistory) EntityID(a models.FileImportAction) uuid.UUID    { return a.FileImportID() }
func (fileImportHistory) OperationID(a models.FileImportAction) uuid.UUID { return a.OperationID() }
func (fileImportHistory) State(a models.FileImportAction) *time.Time      { return a.NewDeletedAt() }

func (fileImportHistory) Removed(_ uuid.UUID, _ *time.Time, now time.Time) *time.Time {
	return &now
}

func (h fileImportHistory) WriteReverts(ctx context.Context, op *models.Operation, reverts []RevertState[*time.Time]) error {
	actions := make([]*models.FileImportAction, 0, len(reverts))
	for _, r := range reverts {
		actions = append(actions, models.NewFileImportAction(uuid.NewV7(), op.Id(), r.EntityID, &r.RevertsActionID, r.State))
	}
	if err := h.repo.ApplyFileImportActions(ctx, actions); err != nil {
		return fmt.Errorf("failed to apply file actions: %w", err)
	}
	return nil
}
