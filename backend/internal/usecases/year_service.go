package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// YearService CRUD учебных годов. LogSet правки года относится к самому году, поэтому правка, удаление
// и восстановление сначала проверяют, что год есть (ensureYear): иначе LogSet ссылался бы на несуществующий год
type YearService struct {
	transactor Transactor
	repo       YearRepository
}

func NewYearService(transactor Transactor, repo YearRepository) *YearService {
	return &YearService{transactor: transactor, repo: repo}
}

func (s *YearService) GetYears(ctx context.Context, showDeleted bool) ([]models.Year, error) {
	return s.repo.GetYears(ctx, showDeleted)
}

func (s *YearService) GetYear(ctx context.Context, id uuid.UUID) (*models.Year, error) {
	return s.repo.GetYear(ctx, id)
}

func (s *YearService) CreateYear(ctx context.Context,
	name int, wageNormalHours int, extHourlyWageTier1 int, extHourlyWageTier2 int, extHourlyWageTier3 int, wageTolerance int,
) (*models.Year, error) {
	id := uuid.NewV7()
	year := models.NewYear(id, models.NewYearData(name, wageNormalHours, extHourlyWageTier1, extHourlyWageTier2, extHourlyWageTier3, wageTolerance, nil))
	// LogSet создания без года: FK log_set.year_id проверяется сразу, а года до вставки ещё нет.
	// Поэтому создание года видно в ленте справочников, а правки года - в ленте самого года
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return s.repo.InsertYear(ctx, year)
	})
	if err != nil {
		return nil, err
	}
	return year, nil
}

func (s *YearService) UpdateYear(ctx context.Context,
	id uuid.UUID, wageNormalHours int, extHourlyWageTier1 int, extHourlyWageTier2 int, extHourlyWageTier3 int, wageTolerance int,
) (*models.Year, error) {
	if err := s.ensureYear(ctx, id); err != nil {
		return nil, err
	}
	data, err := changeState(ctx, s.transactor, s.repo, models.LogSetKindUpdate, &id, id, models.ErrUnknownYear,
		func(d models.YearData) (models.YearData, error) {
			d.SetWageNormalHours(wageNormalHours)
			d.SetExtHourlyWageTier1(extHourlyWageTier1)
			d.SetExtHourlyWageTier2(extHourlyWageTier2)
			d.SetExtHourlyWageTier3(extHourlyWageTier3)
			d.SetWageTolerance(wageTolerance)
			return d, nil
		})
	if err != nil {
		return nil, err
	}
	return models.NewYear(id, data), nil
}

func (s *YearService) DeleteYear(ctx context.Context, id uuid.UUID) error {
	if err := s.ensureYear(ctx, id); err != nil {
		return err
	}
	_, err := softDelete(ctx, s.transactor, s.repo, &id, id, models.ErrUnknownYear)
	return err
}

func (s *YearService) RestoreYear(ctx context.Context, id uuid.UUID) (*models.Year, error) {
	if err := s.ensureYear(ctx, id); err != nil {
		return nil, err
	}
	data, err := restore(ctx, s.transactor, s.repo, &id, id, models.ErrUnknownYear)
	if err != nil {
		return nil, err
	}
	return models.NewYear(id, data), nil
}

// GetHistory история года
func (s *YearService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.YearData], error) {
	return entityHistory(ctx, s.repo, id, models.ErrUnknownYear)
}

// ensureYear models.ErrUnknownYear, если года нет; удалённый год есть. Годы удаляются только мягко,
// так что проверка до LogSet не устаревает
func (s *YearService) ensureYear(ctx context.Context, id uuid.UUID) error {
	return ensureExists(ctx, s.repo, id, models.ErrUnknownYear)
}
