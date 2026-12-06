package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

var _ usecases.RecordsRepository = (*RecordsRepository)(nil)

// RecordsRepository записи (строки шахматки) со связками record_group и record_teacher. Связки - часть
// записи: их лог пишется в домен record снимком всей записи. Преподаватель назначения в модели - id
// пользователя, в record_teacher - строка состава года записи: запись находит её по (год записи, пользователь)
type RecordsRepository struct {
	logStore[models.RecordData]
	db *DB
}

func NewRecordsRepository(db *DB) *RecordsRepository {
	return &RecordsRepository{
		logStore: logStore[models.RecordData]{db: db, domain: sqlcgen.LogDomainRecord, decode: decodeSnapshot(recordSnapshotData)},
		db:       db,
	}
}

// recordTeacher назначение с id пользователя (teacher_id): строка GetRecordTeachers и элемент teachers снимка
type recordTeacher = sqlcgen.GetRecordTeachersRow

// recordSnapshot снимок записи в логе: строка record и массивы связок (snapshot_record)
type recordSnapshot struct {
	sqlcgen.Record
	Groups   []sqlcgen.RecordGroup `json:"groups"`
	Teachers []recordTeacher       `json:"teachers"`
}

func recordSnapshotData(s recordSnapshot) (models.RecordData, error) {
	return recordData(s.Record, s.Groups, s.Teachers)
}

func recordData(r sqlcgen.Record, groups []sqlcgen.RecordGroup, teachers []recordTeacher) (models.RecordData, error) {
	term, err := terms.goValue(r.Term)
	if err != nil {
		return models.RecordData{}, err
	}
	recordType, err := recordTypes.goValue(r.RecordType)
	if err != nil {
		return models.RecordData{}, err
	}
	requirements, err := requirementsFromPG(r.Requirements)
	if err != nil {
		return models.RecordData{}, err
	}
	subgroup, err := subgroups.goValue(r.Subgroup)
	if err != nil {
		return models.RecordData{}, err
	}
	gs := make([]uuid.UUID, 0, len(groups))
	for _, g := range groups {
		gs = append(gs, g.GroupID)
	}
	ts := make([]models.TeacherHours, 0, len(teachers))
	for _, t := range teachers {
		ts = append(ts, models.NewTeacherHours(t.TeacherID, int(t.Hours), t.IsExtra))
	}
	d := models.NewRecordData(term, r.DisciplineID, gs, subgroup, int(r.Students), recordType, int(r.Hours), r.DeletedAt)
	if r.Stream != nil {
		d.SetStream(new(int(*r.Stream)))
	}
	d.SetClassroomID(r.ClassroomID)
	d.SetRequirements(requirements)
	d.SetComment(r.Comment)
	d.SetWeeklyHours(int(r.BeforeWeek1), int(r.BeforeWeek2), int(r.AfterWeek1), int(r.AfterWeek2))
	d.SetTeachers(ts)
	d.SetFlagged(r.Flagged)
	return d, nil
}

// recordRow строка record без связок
func recordRow(id, yearID uuid.UUID, d models.RecordData) (sqlcgen.Record, error) {
	term, err := terms.pg(d.Term())
	if err != nil {
		return sqlcgen.Record{}, err
	}
	recordType, err := recordTypes.pg(d.RecordType())
	if err != nil {
		return sqlcgen.Record{}, err
	}
	subgroup, err := subgroups.pg(d.Subgroup())
	if err != nil {
		return sqlcgen.Record{}, err
	}
	requirements, err := requirementsToPG(d.Requirements())
	if err != nil {
		return sqlcgen.Record{}, err
	}
	var stream *int32
	if s := d.Stream(); s != nil {
		stream = new(int32(*s))
	}
	return sqlcgen.Record{
		ID:           id,
		YearID:       yearID,
		Term:         term,
		DisciplineID: d.DisciplineID(),
		Subgroup:     subgroup,
		Students:     int32(d.Students()),
		RecordType:   recordType,
		Hours:        int32(d.Hours()),
		Stream:       stream,
		ClassroomID:  d.ClassroomID(),
		Requirements: requirements,
		Comment:      d.Comment(),
		BeforeWeek1:  int32(d.BeforeWeek1()),
		BeforeWeek2:  int32(d.BeforeWeek2()),
		AfterWeek1:   int32(d.AfterWeek1()),
		AfterWeek2:   int32(d.AfterWeek2()),
		Flagged:      d.IsFlagged(),
		DeletedAt:    d.DeletedAt(),
	}, nil
}

// recordLinks строки связок записей при чтении
type recordLinks struct {
	groups   []sqlcgen.RecordGroup
	teachers []recordTeacher
}

// loadLinks связки записей ids, сгруппированные по записи
func (r *RecordsRepository) loadLinks(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]*recordLinks, error) {
	q := r.db.q(ctx)
	groups, err := q.GetRecordGroups(ctx, ids)
	if err != nil {
		return nil, err
	}
	teachers, err := q.GetRecordTeachers(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]*recordLinks, len(ids))
	get := func(id uuid.UUID) *recordLinks {
		l := res[id]
		if l == nil {
			l = &recordLinks{}
			res[id] = l
		}
		return l
	}
	for _, g := range groups {
		l := get(g.RecordID)
		l.groups = append(l.groups, g)
	}
	for _, t := range teachers {
		l := get(t.RecordID)
		l.teachers = append(l.teachers, t)
	}
	return res, nil
}

// withLinks дополняет строки record связками и переводит их через f
func withLinks[T any](ctx context.Context, r *RecordsRepository, rows []sqlcgen.Record, f func(sqlcgen.Record, models.RecordData) T) ([]T, error) {
	ids := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	links, err := r.loadLinks(ctx, ids)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, func(row sqlcgen.Record) (T, error) {
		l := links[row.ID]
		if l == nil {
			l = &recordLinks{}
		}
		d, err := recordData(row, l.groups, l.teachers)
		if err != nil {
			var zero T
			return zero, err
		}
		return f(row, d), nil
	})
}

func toRecord(row sqlcgen.Record, d models.RecordData) models.Record {
	return *models.NewRecord(row.ID, row.YearID, d)
}

func (r *RecordsRepository) GetRecord(ctx context.Context, id uuid.UUID) (*models.Record, error) {
	row, err := r.db.q(ctx).GetRecord(ctx, id)
	if err != nil {
		return nil, notFound(err, models.ErrUnknownRecord)
	}
	res, err := withLinks(ctx, r, []sqlcgen.Record{row}, toRecord)
	if err != nil {
		return nil, err
	}
	return &res[0], nil
}

func (r *RecordsRepository) GetRecordsByYear(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.Record, error) {
	rows, err := r.db.q(ctx).GetRecordsByYear(ctx, sqlcgen.GetRecordsByYearParams{YearID: yearID, ShowDeleted: showDeleted})
	if err != nil {
		return nil, err
	}
	if err := ensureYearIfEmpty(ctx, r.db, yearID, rows); err != nil {
		return nil, err
	}
	return withLinks(ctx, r, rows, toRecord)
}

func (r *RecordsRepository) GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.RecordData, error) {
	rows, err := r.db.q(ctx).GetRecordStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	type state struct {
		id uuid.UUID
		d  models.RecordData
	}
	states, err := withLinks(ctx, r, rows, func(row sqlcgen.Record, d models.RecordData) state { return state{row.ID, d} })
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]models.RecordData, len(states))
	for _, s := range states {
		res[s.id] = s.d
	}
	return res, nil
}

// recordWrite jsonb-массивы строк record, record_group и record_teacher для запросов записи
type recordWrite struct {
	records, groups, teachers []byte
}

// yearTeacherKey строка состава года по году и пользователю
type yearTeacherKey struct {
	yearID, userID uuid.UUID
}

// yearTeacherIDs строки состава (удалённые тоже) для назначений записей ids: id записи - её год.
// Человека нет в составе года записи - models.ErrTeacherNotFound
func (r *RecordsRepository) yearTeacherIDs(ctx context.Context, ids []uuid.UUID, yearOf map[uuid.UUID]uuid.UUID,
	dataOf func(uuid.UUID) models.RecordData,
) (map[yearTeacherKey]uuid.UUID, error) {
	var params sqlcgen.GetYearTeacherIDsParams
	for _, id := range ids {
		for _, t := range dataOf(id).Teachers() {
			params.YearIds = append(params.YearIds, yearOf[id])
			params.UserIds = append(params.UserIds, t.TeacherID())
		}
	}
	res := map[yearTeacherKey]uuid.UUID{}
	if len(params.UserIds) == 0 {
		return res, nil
	}
	rows, err := r.db.q(ctx).GetYearTeacherIDs(ctx, params)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		res[yearTeacherKey{row.YearID, row.UserID}] = row.ID
	}
	for i, userID := range params.UserIds {
		if _, ok := res[yearTeacherKey{params.YearIds[i], userID}]; !ok {
			return nil, fmt.Errorf("%w: user %v is not in the staff of year %v", models.ErrTeacherNotFound, userID, params.YearIds[i])
		}
	}
	return res, nil
}

func (r *RecordsRepository) newRecordWrite(ctx context.Context, ids []uuid.UUID, yearOf map[uuid.UUID]uuid.UUID,
	dataOf func(uuid.UUID) models.RecordData,
) (recordWrite, error) {
	yearTeachers, err := r.yearTeacherIDs(ctx, ids, yearOf, dataOf)
	if err != nil {
		return recordWrite{}, err
	}
	rows := make([]sqlcgen.Record, 0, len(ids))
	groups := []sqlcgen.RecordGroup{}
	teachers := []sqlcgen.RecordTeacher{}
	for _, id := range ids {
		d := dataOf(id)
		row, err := recordRow(id, yearOf[id], d)
		if err != nil {
			return recordWrite{}, err
		}
		rows = append(rows, row)
		for _, g := range d.Groups() {
			groups = append(groups, sqlcgen.RecordGroup{RecordID: id, GroupID: g})
		}
		for _, t := range d.Teachers() {
			teachers = append(teachers, sqlcgen.RecordTeacher{
				RecordID: id, YearTeacherID: yearTeachers[yearTeacherKey{yearOf[id], t.TeacherID()}],
				IsExtra: t.IsExtra(), Hours: int32(t.Hours()),
			})
		}
	}
	var w recordWrite
	if w.records, err = json.Marshal(rows); err != nil {
		return recordWrite{}, err
	}
	if w.groups, err = json.Marshal(groups); err != nil {
		return recordWrite{}, err
	}
	if w.teachers, err = json.Marshal(teachers); err != nil {
		return recordWrite{}, err
	}
	return w, nil
}

// InsertRecords вставляет записи со связками одним statement'ом
func (r *RecordsRepository) InsertRecords(ctx context.Context, records []*models.Record) error {
	if len(records) == 0 {
		return nil
	}
	byID := make(map[uuid.UUID]*models.Record, len(records))
	yearOf := make(map[uuid.UUID]uuid.UUID, len(records))
	ids := make([]uuid.UUID, 0, len(records))
	for _, rec := range records {
		byID[rec.ID()] = rec
		yearOf[rec.ID()] = rec.YearID()
		ids = append(ids, rec.ID())
	}
	w, err := r.newRecordWrite(ctx, ids, yearOf, func(id uuid.UUID) models.RecordData { return byID[id].Data() })
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).InsertRecords(ctx, sqlcgen.InsertRecordsParams{
		Records: w.records, Groups: w.groups, Teachers: w.teachers,
	}))
}

// SetStates заменяет состояние записей вместе со связками одним statement'ом. Связки меняются только там,
// где есть разница с БД. Записи нет - models.ErrUnknownRecord: без неё не найти год назначений
func (r *RecordsRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.RecordData) error {
	if len(states) == 0 {
		return nil
	}
	ids := slices.SortedFunc(maps.Keys(states), uuid.UUID.Compare)
	years, err := r.db.q(ctx).GetRecordYears(ctx, ids)
	if err != nil {
		return err
	}
	yearOf := make(map[uuid.UUID]uuid.UUID, len(years))
	for _, y := range years {
		yearOf[y.ID] = y.YearID
	}
	for _, id := range ids {
		if _, ok := yearOf[id]; !ok {
			return fmt.Errorf("%w: %v", models.ErrUnknownRecord, id)
		}
	}
	// year_id не меняется (нет права на колонку): в строку идёт год из БД
	w, err := r.newRecordWrite(ctx, ids, yearOf, func(id uuid.UUID) models.RecordData { return states[id] })
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetRecordStates(ctx, sqlcgen.SetRecordStatesParams{
		States: w.records, Groups: w.groups, Teachers: w.teachers,
	}))
}

func (r *RecordsRepository) GetUsersWithHours(ctx context.Context, yearID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	return r.db.q(ctx).GetUsersWithHours(ctx, sqlcgen.GetUsersWithHoursParams{YearID: yearID, UserIds: userIDs})
}
