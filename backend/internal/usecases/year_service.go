package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// YearService CRUD учебных годов. Каждое изменение года (создание, правка ставок, удаление,
// восстановление) это одна операция этого года (yearID = id года) под мьютексом года, поэтому она
// попадает и в ленту года. Откат через HistoryService.Revert
type YearService struct {
	ops  catalogOps
	repo YearRepository
}

func NewYearService(transactor Transactor, locks *Locks, operationRepo OperationRepository, repo YearRepository) *YearService {
	return &YearService{ops: newCatalogOps(transactor, locks, operationRepo), repo: repo}
}

func (t *YearService) GetYears(ctx context.Context, showDeleted bool) ([]models.Year, error) {
	return t.repo.GetYears(ctx, showDeleted)
}

func (t *YearService) CreateYear(ctx context.Context,
	name int, wageNormalHours int, extHourlyWageTier1 int, extHourlyWageTier2 int, extHourlyWageTier3 int, wageTolerance int,
) (*models.Year, error) {
	year := models.NewYear(uuid.NewV7(), name, wageNormalHours, extHourlyWageTier1, extHourlyWageTier2, extHourlyWageTier3, wageTolerance, nil)
	return insertEntity(ctx, t.ops.forYear(year.Id()), func(ctx context.Context, operationID uuid.UUID) (*models.Year, error) {
		return t.repo.InsertYear(ctx, year, operationID)
	})
}

func (t *YearService) GetYear(ctx context.Context, id uuid.UUID) (*models.Year, error) {
	return t.repo.GetYear(ctx, id)
}

// UpdateYear правка ставок года; номер года не меняется
func (t *YearService) UpdateYear(ctx context.Context,
	id uuid.UUID, wageNormalHours int, extHourlyWageTier1 int, extHourlyWageTier2 int, extHourlyWageTier3 int, wageTolerance int,
) (*models.Year, error) {
	return t.change(ctx, id, update(func(y *models.Year) {
		y.SetWageNormalHours(wageNormalHours)
		y.SetExtHourlyWageTier1(extHourlyWageTier1)
		y.SetExtHourlyWageTier2(extHourlyWageTier2)
		y.SetExtHourlyWageTier3(extHourlyWageTier3)
		y.SetWageTolerance(wageTolerance)
	}))
}

func (t *YearService) DeleteYear(ctx context.Context, id uuid.UUID) error {
	_, err := t.change(ctx, id, func(y *models.Year) error { return setDeleted(y.DeletedAt(), true, y.SetDeletedAt) })
	return err
}

func (t *YearService) RestoreYear(ctx context.Context, id uuid.UUID) error {
	_, err := t.change(ctx, id, func(y *models.Year) error { return setDeleted(y.DeletedAt(), false, y.SetDeletedAt) })
	return err
}

// change одна операция года с одним действием над годом
func (t *YearService) change(ctx context.Context, id uuid.UUID, change func(*models.Year) error) (*models.Year, error) {
	return changeEntity(ctx, t.ops.forYear(id),
		func(ctx context.Context) (*models.Year, error) { return t.repo.GetYear(ctx, id) },
		change,
		func(actionID, operationID uuid.UUID, y *models.Year) *models.YearAction {
			return models.NewYearActionOf(actionID, operationID, nil, *y)
		},
		t.repo.ApplyYearActions)
}
