package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"uuid"

	"github.com/jackc/pgx/v5"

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

// InsertRecords три COPY: record, record_group, record_teacher. Каждый COPY - один statement, поэтому
// у новой записи три лога (ADR 0004); пустой COPY не выполняется
func (r *RecordsRepository) InsertRecords(ctx context.Context, records []*models.Record) error {
	if len(records) == 0 {
		return nil
	}
	rows := make([]sqlcgen.InsertRecordsParams, 0, len(records))
	var links recordLinks
	for _, rec := range records {
		row, err := recordRow(rec.ID(), rec.YearID(), rec.Data())
		if err != nil {
			return err
		}
		rows = append(rows, sqlcgen.InsertRecordsParams(row))
		if err := links.add(rec.ID(), rec.Data()); err != nil {
			return err
		}
	}
	q := r.db.q(ctx)
	if _, err := q.InsertRecords(ctx, rows); err != nil {
		return mapErr(fmt.Errorf("copy record: %w", err))
	}
	if len(links.groups) > 0 {
		params := make([]sqlcgen.InsertRecordGroupsParams, 0, len(links.groups))
		for _, g := range links.groups {
			params = append(params, sqlcgen.InsertRecordGroupsParams(g))
		}
		if _, err := q.InsertRecordGroups(ctx, params); err != nil {
			return mapErr(fmt.Errorf("copy record_group: %w", err))
		}
	}
	if len(links.teachers) > 0 {
		params := make([]sqlcgen.InsertRecordTeachersParams, 0, len(links.teachers))
		for _, t := range links.teachers {
			params = append(params, sqlcgen.InsertRecordTeachersParams(t))
		}
		if _, err := q.InsertRecordTeachers(ctx, params); err != nil {
			return mapErr(fmt.Errorf("copy record_teacher: %w", err))
		}
	}
	return nil
}

// Запросы SetStates в Go: sqlc не разбирает MERGE с параметрами, а UPDATE идёт с MERGE одной пачкой
const (
	// $1 - jsonb-массив строк record. public.record: просто record - псевдотип PG
	setRecordStates = `UPDATE record t
SET term = s.term, discipline_id = s.discipline_id, students = s.students, record_type = s.record_type,
    hours = s.hours, stream = s.stream, classroom_id = s.classroom_id, requirements = s.requirements,
    comment = s.comment, before_week1 = s.before_week1, before_week2 = s.before_week2,
    after_week1 = s.after_week1, after_week2 = s.after_week2, flagged = s.flagged, deleted_at = s.deleted_at
FROM jsonb_populate_recordset(NULL::public.record, $1::jsonb) s
WHERE t.id = s.id`

	// $1 - записи, чьи группы заменяются; $2..$4 - новые строки record_group этих записей. Неизменённая
	// связка не трогается и лога не даёт. NOT MATCHED BY SOURCE читает всю таблицу связки (full join)
	mergeRecordGroups = `MERGE INTO record_group t
USING (SELECT unnest($2::uuid[]) AS record_id, unnest($3::uuid[]) AS group_id,
              unnest($4::text[])::subgroup AS subgroup) s
ON t.record_id = s.record_id AND t.group_id = s.group_id
WHEN MATCHED AND t.subgroup <> s.subgroup THEN UPDATE SET subgroup = s.subgroup
WHEN NOT MATCHED THEN INSERT (record_id, group_id, subgroup) VALUES (s.record_id, s.group_id, s.subgroup)
WHEN NOT MATCHED BY SOURCE AND t.record_id = ANY($1::uuid[]) THEN DELETE`

	// $1 - записи, чьи преподаватели заменяются; $2..$5 - новые строки record_teacher этих записей
	mergeRecordTeachers = `MERGE INTO record_teacher t
USING (SELECT unnest($2::uuid[]) AS record_id, unnest($3::uuid[]) AS teacher_id,
              unnest($4::bool[]) AS is_extra, unnest($5::int[]) AS hours) s
ON t.record_id = s.record_id AND t.teacher_id = s.teacher_id AND t.is_extra = s.is_extra
WHEN MATCHED AND t.hours <> s.hours THEN UPDATE SET hours = s.hours
WHEN NOT MATCHED THEN INSERT (record_id, teacher_id, is_extra, hours)
    VALUES (s.record_id, s.teacher_id, s.is_extra, s.hours)
WHEN NOT MATCHED BY SOURCE AND t.record_id = ANY($1::uuid[]) THEN DELETE`
)

// SetStates одним round trip: UPDATE record и по MERGE на связку. Лог у записи - на каждый statement,
// который её задел: UPDATE задевает все, MERGE - только записи с изменёнными связками
func (r *RecordsRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.RecordData) error {
	if len(states) == 0 {
		return nil
	}
	ids := slices.SortedFunc(maps.Keys(states), uuid.UUID.Compare)
	rows := make([]sqlcgen.Record, 0, len(ids))
	var links recordLinks
	for _, id := range ids {
		d := states[id]
		row, err := recordRow(id, uuid.Nil(), d)
		if err != nil {
			return err
		}
		rows = append(rows, row)
		if err := links.add(id, d); err != nil {
			return err
		}
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}

	var (
		gRecords, gGroups = make([]uuid.UUID, 0, len(links.groups)), make([]uuid.UUID, 0, len(links.groups))
		gSubgroups        = make([]string, 0, len(links.groups))
	)
	for _, g := range links.groups {
		gRecords, gGroups, gSubgroups = append(gRecords, g.RecordID), append(gGroups, g.GroupID), append(gSubgroups, string(g.Subgroup))
	}
	var (
		tRecords, tTeachers = make([]uuid.UUID, 0, len(links.teachers)), make([]uuid.UUID, 0, len(links.teachers))
		tExtra              = make([]bool, 0, len(links.teachers))
		tHours              = make([]int32, 0, len(links.teachers))
	)
	for _, t := range links.teachers {
		tRecords, tTeachers = append(tRecords, t.RecordID), append(tTeachers, t.TeacherID)
		tExtra, tHours = append(tExtra, t.IsExtra), append(tHours, t.Hours)
	}

	b := &pgx.Batch{}
	b.Queue(setRecordStates, data)
	b.Queue(mergeRecordGroups, ids, gRecords, gGroups, gSubgroups)
	b.Queue(mergeRecordTeachers, ids, tRecords, tTeachers, tExtra, tHours)
	br := r.db.conn(ctx).SendBatch(ctx, b)
	for _, name := range []string{"update record", "merge record_group", "merge record_teacher"} {
		if _, err := br.Exec(); err != nil {
			_ = br.Close()
			return mapErr(fmt.Errorf("%s: %w", name, err))
		}
	}
	return br.Close()
}

func (r *RecordsRepository) GetUsersWithHours(ctx context.Context, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	return r.db.q(ctx).GetUsersWithHours(ctx, userIDs)
}
