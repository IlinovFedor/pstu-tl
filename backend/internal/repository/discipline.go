package repository

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

// DisciplineRepository дисциплины
type DisciplineRepository struct {
	logStore[models.DisciplineData]
	db *DB
}

var _ usecases.DisciplineRepository = (*DisciplineRepository)(nil)

func NewDisciplineRepository(db *DB) *DisciplineRepository {
	return &DisciplineRepository{
		logStore: logStore[models.DisciplineData]{db: db, domain: sqlcgen.LogDomainDiscipline, decode: decodeSnapshot(disciplineData)},
		db:       db,
	}
}

func disciplineData(r sqlcgen.Discipline) (models.DisciplineData, error) {
	return models.NewDisciplineData(r.Name, r.DeletedAt), nil
}

func toDiscipline(r sqlcgen.Discipline) (models.Discipline, error) {
	d, err := disciplineData(r)
	if err != nil {
		return models.Discipline{}, err
	}
	return *models.NewDiscipline(r.ID, d), nil
}

func disciplineRow(id uuid.UUID, d models.DisciplineData) (sqlcgen.Discipline, error) {
	return sqlcgen.Discipline{ID: id, Name: d.Name(), DeletedAt: d.DeletedAt()}, nil
}

func (r *DisciplineRepository) InsertDiscipline(ctx context.Context, discipline *models.Discipline) error {
	err := r.db.q(ctx).InsertDiscipline(ctx, sqlcgen.InsertDisciplineParams{
		ID: discipline.ID(), Name: discipline.Name(), DeletedAt: discipline.DeletedAt(),
	})
	return mapErr(err)
}

func (r *DisciplineRepository) UpsertDisciplines(ctx context.Context, disciplines []*models.Discipline) ([]models.Discipline, error) {
	if len(disciplines) == 0 {
		return nil, nil
	}
	params := sqlcgen.UpsertDisciplinesParams{
		Ids:   make([]uuid.UUID, 0, len(disciplines)),
		Names: make([]string, 0, len(disciplines)),
	}
	for _, f := range disciplines {
		params.Ids = append(params.Ids, f.ID())
		params.Names = append(params.Names, f.Name())
	}
	rows, err := r.db.q(ctx).UpsertDisciplines(ctx, params)
	if err != nil {
		return nil, mapErr(err)
	}
	return mapSlice(rows, func(row sqlcgen.UpsertDisciplinesRow) (models.Discipline, error) {
		return toDiscipline(sqlcgen.Discipline(row))
	})
}

func (r *DisciplineRepository) GetDiscipline(ctx context.Context, id uuid.UUID) (*models.Discipline, error) {
	row, err := r.db.q(ctx).GetDiscipline(ctx, id)
	if err != nil {
		return nil, notFound(err, models.ErrUnknownDiscipline)
	}
	f, err := toDiscipline(row)
	return &f, err
}

func (r *DisciplineRepository) GetDisciplines(ctx context.Context, showDeleted bool) ([]models.Discipline, error) {
	rows, err := r.db.q(ctx).GetDisciplines(ctx, showDeleted)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toDiscipline)
}

func (r *DisciplineRepository) GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.DisciplineData, error) {
	rows, err := r.db.q(ctx).GetDisciplineStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]models.DisciplineData, len(rows))
	for _, row := range rows {
		if res[row.ID], err = disciplineData(row); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (r *DisciplineRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.DisciplineData) error {
	if len(states) == 0 {
		return nil
	}
	data, err := statesJSON(states, disciplineRow)
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetDisciplineStates(ctx, data))
}

func (r *DisciplineRepository) GetDisciplinesByIDs(ctx context.Context, ids []uuid.UUID, showDeleted bool) ([]models.Discipline, error) {
	rows, err := r.db.q(ctx).GetDisciplinesByIDs(ctx, sqlcgen.GetDisciplinesByIDsParams{Ids: ids, ShowDeleted: showDeleted})
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toDiscipline)
}

func (r *DisciplineRepository) GetDisciplinesByYear(ctx context.Context, yearID uuid.UUID) ([]models.Discipline, error) {
	rows, err := r.db.q(ctx).GetDisciplinesByYear(ctx, yearID)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toDiscipline)
}
