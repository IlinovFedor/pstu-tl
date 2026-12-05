package repository

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
)

// FacultyRepository факультеты. Эталон справочника с именем: остальные справочники устроены так же
type FacultyRepository struct {
	logStore[models.FacultyData]
	db *DB
}

func NewFacultyRepository(db *DB) *FacultyRepository {
	return &FacultyRepository{
		logStore: logStore[models.FacultyData]{db: db, domain: sqlcgen.LogDomainFaculty, decode: decodeSnapshot(facultyData)},
		db:       db,
	}
}

func facultyData(r sqlcgen.Faculty) (models.FacultyData, error) {
	return models.NewFacultyData(r.Name, r.DeletedAt), nil
}

func toFaculty(r sqlcgen.Faculty) (models.Faculty, error) {
	d, err := facultyData(r)
	if err != nil {
		return models.Faculty{}, err
	}
	return *models.NewFaculty(r.ID, d), nil
}

func facultyRow(id uuid.UUID, d models.FacultyData) (sqlcgen.Faculty, error) {
	return sqlcgen.Faculty{ID: id, Name: d.Name(), DeletedAt: d.DeletedAt()}, nil
}

func (r *FacultyRepository) InsertFaculty(ctx context.Context, faculty *models.Faculty) error {
	err := r.db.q(ctx).InsertFaculty(ctx, sqlcgen.InsertFacultyParams{
		ID: faculty.ID(), Name: faculty.Name(), DeletedAt: faculty.DeletedAt(),
	})
	return mapErr(err)
}

func (r *FacultyRepository) UpsertFaculties(ctx context.Context, faculties []*models.Faculty) ([]models.Faculty, error) {
	if len(faculties) == 0 {
		return nil, nil
	}
	params := sqlcgen.UpsertFacultiesParams{
		Ids:   make([]uuid.UUID, 0, len(faculties)),
		Names: make([]string, 0, len(faculties)),
	}
	for _, f := range faculties {
		params.Ids = append(params.Ids, f.ID())
		params.Names = append(params.Names, f.Name())
	}
	rows, err := r.db.q(ctx).UpsertFaculties(ctx, params)
	if err != nil {
		return nil, mapErr(err)
	}
	return mapSlice(rows, func(row sqlcgen.UpsertFacultiesRow) (models.Faculty, error) {
		return toFaculty(sqlcgen.Faculty(row))
	})
}

func (r *FacultyRepository) GetFaculty(ctx context.Context, id uuid.UUID) (*models.Faculty, error) {
	row, err := r.db.q(ctx).GetFaculty(ctx, id)
	if err != nil {
		return nil, notFound(err, models.ErrUnknownFaculty)
	}
	f, err := toFaculty(row)
	return &f, err
}

func (r *FacultyRepository) GetFaculties(ctx context.Context, showDeleted bool) ([]models.Faculty, error) {
	rows, err := r.db.q(ctx).GetFaculties(ctx, showDeleted)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toFaculty)
}

func (r *FacultyRepository) GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.FacultyData, error) {
	rows, err := r.db.q(ctx).GetFacultyStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]models.FacultyData, len(rows))
	for _, row := range rows {
		if res[row.ID], err = facultyData(row); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (r *FacultyRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.FacultyData) error {
	if len(states) == 0 {
		return nil
	}
	data, err := statesJSON(states, facultyRow)
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetFacultyStates(ctx, data))
}
