package repository

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

// DepartmentRepository кафедры
type DepartmentRepository struct {
	logStore[models.DepartmentData]
	db *DB
}

var _ usecases.DepartmentRepository = (*DepartmentRepository)(nil)

func NewDepartmentRepository(db *DB) *DepartmentRepository {
	return &DepartmentRepository{
		logStore: logStore[models.DepartmentData]{db: db, domain: sqlcgen.LogDomainDepartment, decode: decodeSnapshot(departmentData)},
		db:       db,
	}
}

func departmentData(r sqlcgen.Department) (models.DepartmentData, error) {
	return models.NewDepartmentData(r.Name, r.DeletedAt), nil
}

func toDepartment(r sqlcgen.Department) (models.Department, error) {
	d, err := departmentData(r)
	if err != nil {
		return models.Department{}, err
	}
	return *models.NewDepartment(r.ID, d), nil
}

func departmentRow(id uuid.UUID, d models.DepartmentData) (sqlcgen.Department, error) {
	return sqlcgen.Department{ID: id, Name: d.Name(), DeletedAt: d.DeletedAt()}, nil
}

func (r *DepartmentRepository) InsertDepartment(ctx context.Context, department *models.Department) error {
	err := r.db.q(ctx).InsertDepartment(ctx, sqlcgen.InsertDepartmentParams{
		ID: department.ID(), Name: department.Name(), DeletedAt: department.DeletedAt(),
	})
	return mapErr(err)
}

func (r *DepartmentRepository) UpsertDepartments(ctx context.Context, departments []*models.Department) ([]models.Department, error) {
	if len(departments) == 0 {
		return nil, nil
	}
	params := sqlcgen.UpsertDepartmentsParams{
		Ids:   make([]uuid.UUID, 0, len(departments)),
		Names: make([]string, 0, len(departments)),
	}
	for _, f := range departments {
		params.Ids = append(params.Ids, f.ID())
		params.Names = append(params.Names, f.Name())
	}
	rows, err := r.db.q(ctx).UpsertDepartments(ctx, params)
	if err != nil {
		return nil, mapErr(err)
	}
	return mapSlice(rows, func(row sqlcgen.UpsertDepartmentsRow) (models.Department, error) {
		return toDepartment(sqlcgen.Department(row))
	})
}

func (r *DepartmentRepository) GetDepartment(ctx context.Context, id uuid.UUID) (*models.Department, error) {
	row, err := r.db.q(ctx).GetDepartment(ctx, id)
	if err != nil {
		return nil, notFound(err, models.ErrUnknownDepartment)
	}
	f, err := toDepartment(row)
	return &f, err
}

func (r *DepartmentRepository) GetDepartments(ctx context.Context, showDeleted bool) ([]models.Department, error) {
	rows, err := r.db.q(ctx).GetDepartments(ctx, showDeleted)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toDepartment)
}

func (r *DepartmentRepository) GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.DepartmentData, error) {
	rows, err := r.db.q(ctx).GetDepartmentStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]models.DepartmentData, len(rows))
	for _, row := range rows {
		if res[row.ID], err = departmentData(row); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (r *DepartmentRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.DepartmentData) error {
	if len(states) == 0 {
		return nil
	}
	data, err := statesJSON(states, departmentRow)
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetDepartmentStates(ctx, data))
}
