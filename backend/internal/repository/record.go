package repository

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

var _ usecases.RecordsRepository = (*RecordsRepository)(nil)

// RecordsRepository записи (строки шахматки) со связками record_group и record_teacher. Связки - часть
// записи: их лог пишется в домен record снимком всей записи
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

// recordSnapshot снимок записи в логе: строка record и массивы связок (snapshot_record)
type recordSnapshot struct {
	sqlcgen.Record
	Groups   []sqlcgen.RecordGroup   `json:"groups"`
	Teachers []sqlcgen.RecordTeacher `json:"teachers"`
}

func recordSnapshotData(s recordSnapshot) (models.RecordData, error) {
	return recordData(s.Record, s.Groups, s.Teachers)
}

func recordData(r sqlcgen.Record, groups []sqlcgen.RecordGroup, teachers []sqlcgen.RecordTeacher) (models.RecordData, error) {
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
	gs, err := mapSlice(groups, func(g sqlcgen.RecordGroup) (models.GroupSubgroup, error) {
		sub, err := subgroups.goValue(g.Subgroup)
		return models.NewGroupSubgroup(g.GroupID, sub), err
	})
	if err != nil {
		return models.RecordData{}, err
	}
	ts := make([]models.TeacherHours, 0, len(teachers))
	for _, t := range teachers {
		ts = append(ts, models.NewTeacherHours(t.TeacherID, int(t.Hours), t.IsExtra))
	}
	d := models.NewRecordData(term, r.DisciplineID, gs, int(r.Students), recordType, int(r.Hours), r.DeletedAt)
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

// recordLinks строки связок записей
type recordLinks struct {
	groups   []sqlcgen.RecordGroup
	teachers []sqlcgen.RecordTeacher
}

func (l *recordLinks) add(id uuid.UUID, d models.RecordData) error {
	for _, g := range d.Groups() {
		sub, err := subgroups.pg(g.Subgroup())
		if err != nil {
			return err
		}
		l.groups = append(l.groups, sqlcgen.RecordGroup{RecordID: id, GroupID: g.GroupID(), Subgroup: sub})
	}
	for _, t := range d.Teachers() {
		l.teachers = append(l.teachers, sqlcgen.RecordTeacher{
			RecordID: id, TeacherID: t.TeacherID(), IsExtra: t.IsExtra(), Hours: int32(t.Hours()),
		})
	}
	return nil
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

func newRecordWrite(ids []uuid.UUID, yearOf func(uuid.UUID) uuid.UUID, dataOf func(uuid.UUID) models.RecordData) (recordWrite, error) {
	rows := make([]sqlcgen.Record, 0, len(ids))
	links := recordLinks{groups: []sqlcgen.RecordGroup{}, teachers: []sqlcgen.RecordTeacher{}}
	for _, id := range ids {
		d := dataOf(id)
		row, err := recordRow(id, yearOf(id), d)
		if err != nil {
			return recordWrite{}, err
		}
		rows = append(rows, row)
		if err := links.add(id, d); err != nil {
			return recordWrite{}, err
		}
	}
	var w recordWrite
	var err error
	if w.records, err = json.Marshal(rows); err != nil {
		return recordWrite{}, err
	}
	if w.groups, err = json.Marshal(links.groups); err != nil {
		return recordWrite{}, err
	}
	if w.teachers, err = json.Marshal(links.teachers); err != nil {
		return recordWrite{}, err
	}
	return w, nil
}

// InsertRecords вставляет записи со связками одним statement'ом: у новой записи один лог
func (r *RecordsRepository) InsertRecords(ctx context.Context, records []*models.Record) error {
	if len(records) == 0 {
		return nil
	}
	byID := make(map[uuid.UUID]*models.Record, len(records))
	ids := make([]uuid.UUID, 0, len(records))
	for _, rec := range records {
		byID[rec.ID()] = rec
		ids = append(ids, rec.ID())
	}
	w, err := newRecordWrite(ids,
		func(id uuid.UUID) uuid.UUID { return byID[id].YearID() },
		func(id uuid.UUID) models.RecordData { return byID[id].Data() })
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).InsertRecords(ctx, sqlcgen.InsertRecordsParams{
		Records: w.records, Groups: w.groups, Teachers: w.teachers,
	}))
}

// SetStates заменяет состояние записей вместе со связками одним statement'ом: у каждой записи один лог.
// Связки меняются только там, где есть разница с БД
func (r *RecordsRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.RecordData) error {
	if len(states) == 0 {
		return nil
	}
	ids := slices.SortedFunc(maps.Keys(states), uuid.UUID.Compare)
	// year_id не меняется (нет права на колонку), в строку идёт любой
	w, err := newRecordWrite(ids,
		func(uuid.UUID) uuid.UUID { return uuid.Nil() },
		func(id uuid.UUID) models.RecordData { return states[id] })
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetRecordStates(ctx, sqlcgen.SetRecordStatesParams{
		States: w.records, Groups: w.groups, Teachers: w.teachers,
	}))
}

func (r *RecordsRepository) GetUsersWithHours(ctx context.Context, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	return r.db.q(ctx).GetUsersWithHours(ctx, userIDs)
}
