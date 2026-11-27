package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// YearService CRUD учебных годов. Каждое изменение это одна операция без года (год как сущность
// не принадлежит году), откат через HistoryService.Revert
type YearService struct {
	ops  catalogOps
	repo YearRepository
}

func NewYearService(transactor Transactor, operationRepo OperationRepository, repo YearRepository) *YearService {
	return &YearService{ops: catalogOps{transactor: transactor, operationRepo: operationRepo}, repo: repo}
}

func (t *YearService) GetYears(ctx context.Context, showDeleted bool) ([]models.Year, error) {
	return t.repo.GetYears(ctx, showDeleted)
}

func (t *YearService) CreateYear(ctx context.Context,
	name int, wageNormalHours int, extHourlyWageTier1 int, extHourlyWageTier2 int, extHourlyWageTier3 int, wageTolerance int,
) (*models.Year, error) {
	year := models.NewYear(name, wageNormalHours, extHourlyWageTier1, extHourlyWageTier2, extHourlyWageTier3, wageTolerance, nil)
	return insertEntity(ctx, t.ops, func(ctx context.Context, operationID uuid.UUID) (*models.Year, error) {
		return t.repo.InsertYear(ctx, year, operationID)
	})
}

func (t *YearService) GetYear(ctx context.Context, name int) (*models.Year, error) {
	return t.repo.GetYear(ctx, name)
}

func (t *YearService) UpdateYear(ctx context.Context,
	name int, wageNormalHours int, extHourlyWageTier1 int, extHourlyWageTier2 int, extHourlyWageTier3 int, wageTolerance int,
) (*models.Year, error) {
	return t.change(ctx, name, func(y *models.Year) {
		y.SetWageNormalHours(wageNormalHours)
		y.SetExtHourlyWageTier1(extHourlyWageTier1)
		y.SetExtHourlyWageTier2(extHourlyWageTier2)
		y.SetExtHourlyWageTier3(extHourlyWageTier3)
		y.SetWageTolerance(wageTolerance)
	})
}

func (t *YearService) DeleteYear(ctx context.Context, name int) error {
	_, err := t.change(ctx, name, func(y *models.Year) { y.SetDeletedAt(deletedNow()) })
	return err
}

func (t *YearService) RestoreYear(ctx context.Context, name int) error {
	_, err := t.change(ctx, name, func(y *models.Year) { y.SetDeletedAt(nil) })
	return err
}

func (t *YearService) GetHistory(ctx context.Context) ([]models.YearAction, error) {
	return t.repo.GetYearsActions(ctx)
}

func (t *YearService) GetHistoryByName(ctx context.Context, name int) ([]models.YearAction, error) {
	return t.repo.GetYearActions(ctx, name)
}

// change одна операция с одним действием над годом
func (t *YearService) change(ctx context.Context, name int, change func(*models.Year)) (*models.Year, error) {
	return changeEntity(ctx, t.ops,
		func(ctx context.Context) (*models.Year, error) { return t.repo.GetYear(ctx, name) },
		change,
		func(actionID, operationID uuid.UUID, y *models.Year) *models.YearAction {
			return models.NewYearActionOf(actionID, operationID, nil, *y)
		},
		t.repo.ApplyYearActions)
}
