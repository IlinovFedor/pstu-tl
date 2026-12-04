package repository

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

// BuildingRepository корпуса
type BuildingRepository struct {
	logStore[models.BuildingData]
	db *DB
}

var _ usecases.BuildingRepository = (*BuildingRepository)(nil)

func NewBuildingRepository(db *DB) *BuildingRepository {
	return &BuildingRepository{
		logStore: logStore[models.BuildingData]{db: db, domain: sqlcgen.LogDomainBuilding, decode: decodeSnapshot(buildingData)},
		db:       db,
	}
}

func buildingData(r sqlcgen.Building) (models.BuildingData, error) {
	return models.NewBuildingData(r.Name, r.DeletedAt), nil
}

func toBuilding(r sqlcgen.Building) (models.Building, error) {
	d, err := buildingData(r)
	if err != nil {
		return models.Building{}, err
	}
	return *models.NewBuilding(r.ID, d), nil
}

func buildingRow(id uuid.UUID, d models.BuildingData) (sqlcgen.Building, error) {
	return sqlcgen.Building{ID: id, Name: d.Name(), DeletedAt: d.DeletedAt()}, nil
}

func (r *BuildingRepository) InsertBuilding(ctx context.Context, building *models.Building) error {
	err := r.db.q(ctx).InsertBuilding(ctx, sqlcgen.InsertBuildingParams{
		ID: building.ID(), Name: building.Name(), DeletedAt: building.DeletedAt(),
	})
	return mapErr(err)
}

func (r *BuildingRepository) UpsertBuildings(ctx context.Context, buildings []*models.Building) ([]models.Building, error) {
	if len(buildings) == 0 {
		return nil, nil
	}
	params := sqlcgen.UpsertBuildingsParams{
		Ids:   make([]uuid.UUID, 0, len(buildings)),
		Names: make([]string, 0, len(buildings)),
	}
	for _, f := range buildings {
		params.Ids = append(params.Ids, f.ID())
		params.Names = append(params.Names, f.Name())
	}
	rows, err := r.db.q(ctx).UpsertBuildings(ctx, params)
	if err != nil {
		return nil, mapErr(err)
	}
	return mapSlice(rows, func(row sqlcgen.UpsertBuildingsRow) (models.Building, error) {
		return toBuilding(sqlcgen.Building(row))
	})
}

func (r *BuildingRepository) GetBuilding(ctx context.Context, id uuid.UUID) (*models.Building, error) {
	row, err := r.db.q(ctx).GetBuilding(ctx, id)
	if err != nil {
		return nil, notFound(err, models.ErrUnknownBuilding)
	}
	f, err := toBuilding(row)
	return &f, err
}

func (r *BuildingRepository) GetBuildings(ctx context.Context, showDeleted bool) ([]models.Building, error) {
	rows, err := r.db.q(ctx).GetBuildings(ctx, showDeleted)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toBuilding)
}

func (r *BuildingRepository) GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.BuildingData, error) {
	rows, err := r.db.q(ctx).GetBuildingStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]models.BuildingData, len(rows))
	for _, row := range rows {
		if res[row.ID], err = buildingData(row); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (r *BuildingRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.BuildingData) error {
	if len(states) == 0 {
		return nil
	}
	data, err := statesJSON(states, buildingRow)
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetBuildingStates(ctx, data))
}
