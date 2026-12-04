package repository

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

var _ usecases.ClassroomRepository = (*ClassroomRepository)(nil)

// ClassroomRepository аудитории
type ClassroomRepository struct {
	logStore[models.ClassroomData]
	db *DB
}

func NewClassroomRepository(db *DB) *ClassroomRepository {
	return &ClassroomRepository{
		logStore: logStore[models.ClassroomData]{db: db, domain: sqlcgen.LogDomainClassroom, decode: decodeSnapshot(classroomData)},
		db:       db,
	}
}

func classroomData(r sqlcgen.Classroom) (models.ClassroomData, error) {
	return models.NewClassroomData(r.Name, r.BuildingID, r.DeletedAt), nil
}

func toClassroom(r sqlcgen.Classroom) (models.Classroom, error) {
	d, err := classroomData(r)
	if err != nil {
		return models.Classroom{}, err
	}
	return *models.NewClassroom(r.ID, d), nil
}

func classroomRow(id uuid.UUID, d models.ClassroomData) (sqlcgen.Classroom, error) {
	return sqlcgen.Classroom{ID: id, BuildingID: d.BuildingID(), Name: d.Name(), DeletedAt: d.DeletedAt()}, nil
}

func (r *ClassroomRepository) InsertClassroom(ctx context.Context, classroom *models.Classroom) error {
	err := r.db.q(ctx).InsertClassroom(ctx, sqlcgen.InsertClassroomParams{
		ID: classroom.ID(), BuildingID: classroom.BuildingID(), Name: classroom.Name(), DeletedAt: classroom.DeletedAt(),
	})
	return mapErr(err)
}

func (r *ClassroomRepository) UpsertClassrooms(ctx context.Context, classrooms []*models.Classroom) ([]models.Classroom, error) {
	if len(classrooms) == 0 {
		return nil, nil
	}
	params := sqlcgen.UpsertClassroomsParams{
		Ids:         make([]uuid.UUID, 0, len(classrooms)),
		BuildingIds: make([]uuid.UUID, 0, len(classrooms)),
		Names:       make([]string, 0, len(classrooms)),
	}
	for _, c := range classrooms {
		params.Ids = append(params.Ids, c.ID())
		params.BuildingIds = append(params.BuildingIds, c.BuildingID())
		params.Names = append(params.Names, c.Name())
	}
	rows, err := r.db.q(ctx).UpsertClassrooms(ctx, params)
	if err != nil {
		return nil, mapErr(err)
	}
	return mapSlice(rows, func(row sqlcgen.UpsertClassroomsRow) (models.Classroom, error) {
		return toClassroom(sqlcgen.Classroom(row))
	})
}

func (r *ClassroomRepository) GetClassroom(ctx context.Context, id uuid.UUID) (*models.Classroom, error) {
	row, err := r.db.q(ctx).GetClassroom(ctx, id)
	if err != nil {
		return nil, notFound(err, models.ErrUnknownClassroom)
	}
	c, err := toClassroom(row)
	return &c, err
}

func (r *ClassroomRepository) GetClassrooms(ctx context.Context, showDeleted bool) ([]models.Classroom, error) {
	rows, err := r.db.q(ctx).GetClassrooms(ctx, showDeleted)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toClassroom)
}

func (r *ClassroomRepository) GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.ClassroomData, error) {
	rows, err := r.db.q(ctx).GetClassroomStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]models.ClassroomData, len(rows))
	for _, row := range rows {
		if res[row.ID], err = classroomData(row); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (r *ClassroomRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.ClassroomData) error {
	if len(states) == 0 {
		return nil
	}
	data, err := statesJSON(states, classroomRow)
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetClassroomStates(ctx, data))
}
