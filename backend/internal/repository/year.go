package repository

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

var _ usecases.YearRepository = (*YearRepository)(nil)

// YearRepository учебные годы
type YearRepository struct {
	logStore[models.YearData]
	db *DB
}

func NewYearRepository(db *DB) *YearRepository {
	return &YearRepository{
		logStore: logStore[models.YearData]{db: db, domain: sqlcgen.LogDomainYear, decode: decodeSnapshot(yearData)},
		db:       db,
	}
}

func yearData(r sqlcgen.Year) (models.YearData, error) {
	return models.NewYearData(int(r.Name), int(r.WageNormalHours), int(r.ExtHourlyWageTier1), int(r.ExtHourlyWageTier2),
		int(r.ExtHourlyWageTier3), int(r.WageTolerance), r.DeletedAt), nil
}

func toYear(r sqlcgen.Year) (models.Year, error) {
	d, err := yearData(r)
	if err != nil {
		return models.Year{}, err
	}
	return *models.NewYear(r.ID, d), nil
}

func yearRow(id uuid.UUID, d models.YearData) (sqlcgen.Year, error) {
	return sqlcgen.Year{
		ID:                 id,
		Name:               int32(d.Name()),
		WageNormalHours:    int32(d.WageNormalHours()),
		ExtHourlyWageTier1: int32(d.ExtHourlyWageTier1()),
		ExtHourlyWageTier2: int32(d.ExtHourlyWageTier2()),
		ExtHourlyWageTier3: int32(d.ExtHourlyWageTier3()),
		WageTolerance:      int32(d.WageTolerance()),
		DeletedAt:          d.DeletedAt(),
	}, nil
}

func (r *YearRepository) InsertYear(ctx context.Context, year *models.Year) error {
	row, err := yearRow(year.ID(), year.Data())
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).InsertYear(ctx, sqlcgen.InsertYearParams(row)))
}

func (r *YearRepository) GetYear(ctx context.Context, id uuid.UUID) (*models.Year, error) {
	row, err := r.db.q(ctx).GetYear(ctx, id)
	if err != nil {
		return nil, notFound(err, models.ErrUnknownYear)
	}
	y, err := toYear(row)
	return &y, err
}

func (r *YearRepository) GetYears(ctx context.Context, showDeleted bool) ([]models.Year, error) {
	rows, err := r.db.q(ctx).GetYears(ctx, showDeleted)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toYear)
}

func (r *YearRepository) GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.YearData, error) {
	rows, err := r.db.q(ctx).GetYearStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]models.YearData, len(rows))
	for _, row := range rows {
		if res[row.ID], err = yearData(row); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (r *YearRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.YearData) error {
	if len(states) == 0 {
		return nil
	}
	data, err := statesJSON(states, yearRow)
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetYearStates(ctx, data))
}
