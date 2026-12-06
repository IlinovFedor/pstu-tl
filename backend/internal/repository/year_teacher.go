package repository

import (
	"context"
	"encoding/json"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

var _ usecases.YearTeacherRepository = (*YearTeacherRepository)(nil)

// YearTeacherRepository состав года: пользователь в учебном году с должностью и ставкой
type YearTeacherRepository struct {
	logStore[models.YearTeacherData]
	db *DB
}

func NewYearTeacherRepository(db *DB) *YearTeacherRepository {
	return &YearTeacherRepository{
		logStore: logStore[models.YearTeacherData]{db: db, domain: sqlcgen.LogDomainYearTeacher, decode: decodeSnapshot(yearTeacherData)},
		db:       db,
	}
}

func yearTeacherData(r sqlcgen.YearTeacher) (models.YearTeacherData, error) {
	job, err := jobs.goValue(r.Job)
	if err != nil {
		return models.YearTeacherData{}, err
	}
	var wage *models.TeacherWage
	if r.Wage != nil {
		wage = new(models.TeacherWage(*r.Wage))
	}
	return models.NewYearTeacherData(r.YearID, r.UserID, job, wage, r.DeletedAt), nil
}

func toYearTeacher(r sqlcgen.YearTeacher) (models.YearTeacher, error) {
	d, err := yearTeacherData(r)
	if err != nil {
		return models.YearTeacher{}, err
	}
	return *models.NewYearTeacher(r.ID, d), nil
}

func yearTeacherRow(id uuid.UUID, d models.YearTeacherData) (sqlcgen.YearTeacher, error) {
	job, err := jobs.pg(d.Job())
	if err != nil {
		return sqlcgen.YearTeacher{}, err
	}
	var wage *float32
	if w := d.Wage(); w != nil {
		wage = new(float32(*w))
	}
	return sqlcgen.YearTeacher{
		ID: id, YearID: d.YearID(), UserID: d.UserID(), Job: job, Wage: wage, DeletedAt: d.DeletedAt(),
	}, nil
}

func (r *YearTeacherRepository) InsertYearTeachers(ctx context.Context, teachers []*models.YearTeacher) error {
	if len(teachers) == 0 {
		return nil
	}
	rows := make([]sqlcgen.YearTeacher, 0, len(teachers))
	for _, t := range teachers {
		row, err := yearTeacherRow(t.ID(), t.Data())
		if err != nil {
			return err
		}
		rows = append(rows, row)
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).InsertYearTeachers(ctx, data))
}

func (r *YearTeacherRepository) GetYearTeacher(ctx context.Context, yearID, userID uuid.UUID) (*models.YearTeacher, error) {
	row, err := r.db.q(ctx).GetYearTeacher(ctx, sqlcgen.GetYearTeacherParams{YearID: yearID, UserID: userID})
	if err != nil {
		return nil, notFound(err, models.ErrUnknownYearTeacher)
	}
	t, err := toYearTeacher(row)
	return &t, err
}

func (r *YearTeacherRepository) GetYearTeachers(ctx context.Context, yearID uuid.UUID) ([]models.YearTeacher, error) {
	rows, err := r.db.q(ctx).GetYearTeachers(ctx, yearID)
	if err != nil {
		return nil, err
	}
	if err := ensureYearIfEmpty(ctx, r.db, yearID, rows); err != nil {
		return nil, err
	}
	return mapSlice(rows, toYearTeacher)
}

func (r *YearTeacherRepository) GetLatestYearTeachers(ctx context.Context, userIDs []uuid.UUID, exceptYearID uuid.UUID) (map[uuid.UUID]models.YearTeacherData, error) {
	res := map[uuid.UUID]models.YearTeacherData{}
	if len(userIDs) == 0 {
		return res, nil
	}
	rows, err := r.db.q(ctx).GetLatestYearTeachers(ctx, sqlcgen.GetLatestYearTeachersParams{UserIds: userIDs, ExceptYearID: exceptYearID})
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if res[row.UserID], err = yearTeacherData(row); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (r *YearTeacherRepository) GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.YearTeacherData, error) {
	rows, err := r.db.q(ctx).GetYearTeacherStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]models.YearTeacherData, len(rows))
	for _, row := range rows {
		if res[row.ID], err = yearTeacherData(row); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (r *YearTeacherRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.YearTeacherData) error {
	if len(states) == 0 {
		return nil
	}
	data, err := statesJSON(states, yearTeacherRow)
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetYearTeacherStates(ctx, data))
}
