package repository

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

// SpecializationRepository специальности
type SpecializationRepository struct {
	logStore[models.SpecializationData]
	db *DB
}

var _ usecases.SpecializationRepository = (*SpecializationRepository)(nil)

func NewSpecializationRepository(db *DB) *SpecializationRepository {
	return &SpecializationRepository{
		logStore: logStore[models.SpecializationData]{db: db, domain: sqlcgen.LogDomainSpecialization, decode: decodeSnapshot(specializationData)},
		db:       db,
	}
}

func specializationData(r sqlcgen.Specialization) (models.SpecializationData, error) {
	return models.NewSpecializationData(r.Name, r.DeletedAt), nil
}

func toSpecialization(r sqlcgen.Specialization) (models.Specialization, error) {
	d, err := specializationData(r)
	if err != nil {
		return models.Specialization{}, err
	}
	return *models.NewSpecialization(r.ID, d), nil
}

func specializationRow(id uuid.UUID, d models.SpecializationData) (sqlcgen.Specialization, error) {
	return sqlcgen.Specialization{ID: id, Name: d.Name(), DeletedAt: d.DeletedAt()}, nil
}

func (r *SpecializationRepository) InsertSpecialization(ctx context.Context, specialization *models.Specialization) error {
	err := r.db.q(ctx).InsertSpecialization(ctx, sqlcgen.InsertSpecializationParams{
		ID: specialization.ID(), Name: specialization.Name(), DeletedAt: specialization.DeletedAt(),
	})
	return mapErr(err)
}

func (r *SpecializationRepository) UpsertSpecializations(ctx context.Context, specializations []*models.Specialization) ([]models.Specialization, error) {
	if len(specializations) == 0 {
		return nil, nil
	}
	params := sqlcgen.UpsertSpecializationsParams{
		Ids:   make([]uuid.UUID, 0, len(specializations)),
		Names: make([]string, 0, len(specializations)),
	}
	for _, f := range specializations {
		params.Ids = append(params.Ids, f.ID())
		params.Names = append(params.Names, f.Name())
	}
	rows, err := r.db.q(ctx).UpsertSpecializations(ctx, params)
	if err != nil {
		return nil, mapErr(err)
	}
	return mapSlice(rows, func(row sqlcgen.UpsertSpecializationsRow) (models.Specialization, error) {
		return toSpecialization(sqlcgen.Specialization(row))
	})
}

func (r *SpecializationRepository) GetSpecialization(ctx context.Context, id uuid.UUID) (*models.Specialization, error) {
	row, err := r.db.q(ctx).GetSpecialization(ctx, id)
	if err != nil {
		return nil, notFound(err, models.ErrUnknownSpecialization)
	}
	f, err := toSpecialization(row)
	return &f, err
}

func (r *SpecializationRepository) GetSpecializations(ctx context.Context, showDeleted bool) ([]models.Specialization, error) {
	rows, err := r.db.q(ctx).GetSpecializations(ctx, showDeleted)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toSpecialization)
}

func (r *SpecializationRepository) GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.SpecializationData, error) {
	rows, err := r.db.q(ctx).GetSpecializationStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]models.SpecializationData, len(rows))
	for _, row := range rows {
		if res[row.ID], err = specializationData(row); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (r *SpecializationRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.SpecializationData) error {
	if len(states) == 0 {
		return nil
	}
	data, err := statesJSON(states, specializationRow)
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetSpecializationStates(ctx, data))
}

func (r *SpecializationRepository) GetSpecializationsByIDs(ctx context.Context, ids []uuid.UUID, showDeleted bool) ([]models.Specialization, error) {
	rows, err := r.db.q(ctx).GetSpecializationsByIDs(ctx, sqlcgen.GetSpecializationsByIDsParams{Ids: ids, ShowDeleted: showDeleted})
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toSpecialization)
}

func (r *SpecializationRepository) GetSpecializationsByYear(ctx context.Context, yearID uuid.UUID) ([]models.Specialization, error) {
	rows, err := r.db.q(ctx).GetSpecializationsByYear(ctx, yearID)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toSpecialization)
}
