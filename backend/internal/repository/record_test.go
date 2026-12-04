package repository_test

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
)

// newTypedDB как newDB, но пул регистрирует массивы enum (repository.RegisterTypes в AfterConnect)
func newTypedDB(t *testing.T) *repository.DB {
	t.Helper()
	_, pool := newDB(t)
	cfg := pool.Config()
	cfg.AfterConnect = repository.RegisterTypes
	typed, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(typed.Close)
	return repository.NewDB(typed)
}

// recordWorld справочники для записей: год, дисциплина, группы, преподаватели, аудитория
type recordWorld struct {
	year       uuid.UUID
	discipline uuid.UUID
	groups     []uuid.UUID
	teachers   []uuid.UUID
	classroom  uuid.UUID
}

// insertYear вставляет учебный год сырым SQL внутри ctx с LogSet
func insertYear(ctx context.Context, db *repository.DB, deletedAt *time.Time) (uuid.UUID, error) {
	id := uuid.NewV7()
	err := repository.ExecForTest(ctx, db, `INSERT INTO year (id, name, wage_normal_hours, ext_hourly_wage_tier1,
		ext_hourly_wage_tier2, ext_hourly_wage_tier3, wage_tolerance, deleted_at) VALUES ($1, 2026, 900, 1, 2, 3, 10, $2)`,
		id, deletedAt)
	return id, err
}

// newRecordWorld nGroups групп и nTeachers преподавателей; справочники вставляются сырым SQL
func newRecordWorld(t *testing.T, db *repository.DB, nGroups, nTeachers int) recordWorld {
	t.Helper()
	w := recordWorld{discipline: uuid.NewV7(), classroom: uuid.NewV7()}
	spec, faculty, dep, building := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		exec := func(sql string, args ...any) error { return repository.ExecForTest(ctx, db, sql, args...) }
		var err error
		if w.year, err = insertYear(ctx, db, nil); err != nil {
			return err
		}
		for _, s := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO discipline (id, name) VALUES ($1, 'Физика')`, []any{w.discipline}},
			{`INSERT INTO specialization (id, name) VALUES ($1, 'Электроэнергетика')`, []any{spec}},
			{`INSERT INTO faculty (id, name) VALUES ($1, 'ЭТФ')`, []any{faculty}},
			{`INSERT INTO department (id, name) VALUES ($1, 'КЭС')`, []any{dep}},
			{`INSERT INTO building (id, name) VALUES ($1, 'Главный')`, []any{building}},
			{`INSERT INTO classroom (id, building_id, name) VALUES ($1, $2, '101')`, []any{w.classroom, building}},
		} {
			if err := exec(s.sql, s.args...); err != nil {
				return err
			}
		}
		for i := range nGroups {
			id := uuid.NewV7()
			if err := exec(`INSERT INTO "group" (id, specialization_id, year_of_enrollment, group_type, faculty_id,
				sequence_number) VALUES ($1, $2, 2024, 'bachelor', $3, $4)`, id, spec, faculty, i+1); err != nil {
				return err
			}
			w.groups = append(w.groups, id)
		}
		for i := range nTeachers {
			id := uuid.NewV7()
			if err := exec(`INSERT INTO users (id, login, name, role, department_id, wage)
				VALUES ($1, $2, $2, 'professor', $3, 'full')`, id, fmt.Sprintf("teacher%d", i), dep); err != nil {
				return err
			}
			w.teachers = append(w.teachers, id)
		}
		return nil
	})
	return w
}

// recordView все поля RecordData в сравнимом виде
type recordView struct {
	Term         models.Term
	Discipline   uuid.UUID
	Groups       []models.GroupSubgroup
	Students     int
	Type         models.RecordType
	Hours        int
	Stream       string
	Classroom    string
	Requirements models.ClassroomRequirements
	Comment      string
	Weeks        [4]int
	Teachers     []models.TeacherHours
	Flagged      bool
	DeletedAt    string
}

func viewOf(d models.RecordData) recordView {
	v := recordView{
		Term: d.Term(), Discipline: d.DisciplineID(), Groups: d.Groups(), Students: d.Students(),
		Type: d.RecordType(), Hours: d.Hours(), Requirements: d.Requirements(), Comment: d.Comment(),
		Weeks:    [4]int{d.BeforeWeek1(), d.BeforeWeek2(), d.AfterWeek1(), d.AfterWeek2()},
		Teachers: d.Teachers(), Flagged: d.IsFlagged(), Stream: "nil", Classroom: "nil", DeletedAt: "nil",
	}
	if len(v.Groups) == 0 {
		v.Groups = nil
	}
	if len(v.Teachers) == 0 {
		v.Teachers = nil
	}
	if s := d.Stream(); s != nil {
		v.Stream = fmt.Sprint(*s)
	}
	if c := d.ClassroomID(); c != nil {
		v.Classroom = c.String()
	}
	if t := d.DeletedAt(); t != nil {
		v.DeletedAt = t.UTC().Format(time.RFC3339Nano)
	}
	return v
}

func sameRecord(t *testing.T, what string, got, want models.RecordData) {
	t.Helper()
	if g, w := viewOf(got), viewOf(want); !reflect.DeepEqual(g, w) {
		t.Errorf("%s:\n got %+v\nwant %+v", what, g, w)
	}
}

func newRecord(w recordWorld, groups []models.GroupSubgroup, teachers []models.TeacherHours) *models.Record {
	d := models.NewRecordData(models.TermFirst, w.discipline, groups, 25, models.RecordTypeLab, 36, nil)
	d.SetTeachers(teachers)
	return models.NewRecord(uuid.NewV7(), w.year, d)
}

// fullRecord запись со всеми необязательными полями
func fullRecord(w recordWorld) *models.Record {
	r := newRecord(w,
		[]models.GroupSubgroup{
			models.NewGroupSubgroup(w.groups[0], models.SubgroupTypeFirst),
			models.NewGroupSubgroup(w.groups[1], models.SubgroupTypeBoth),
		},
		[]models.TeacherHours{
			models.NewTeacherHours(w.teachers[0], 20, false),
			models.NewTeacherHours(w.teachers[0], 4, true),
			models.NewTeacherHours(w.teachers[1], 12, false),
		})
	d := r.Data()
	d.SetStream(ptr(3))
	d.SetClassroomID(&w.classroom)
	d.SetRequirements(models.RequirementMultimedia | models.RequirementMarkerBoard)
	d.SetComment("ошибка УМУ")
	d.SetWeeklyHours(2, 4, 0, 1)
	d.SetFlagged(true)
	r.SetData(d)
	return r
}

func logsByEntity[D any](logs []models.Log[D]) map[uuid.UUID][]models.Log[D] {
	res := map[uuid.UUID][]models.Log[D]{}
	for _, l := range logs {
		res[l.EntityID()] = append(res[l.EntityID()], l)
	}
	return res
}

func TestRecordInsertGet(t *testing.T) {
	db := newTypedDB(t)
	repo := repository.NewRecordsRepository(db)
	w := newRecordWorld(t, db, 2, 2)
	full := fullRecord(w)
	bare := newRecord(w, nil, nil)
	gone := newRecord(w, []models.GroupSubgroup{models.NewGroupSubgroup(w.groups[1], models.SubgroupTypeSecond)}, nil)
	d := gone.Data()
	d.SetDeletedAt(ptr(now()))
	gone.SetData(d)

	lsID := inLogSet(t, db, models.LogSetKindCreate, &w.year, func(ctx context.Context) error {
		return repo.InsertRecords(ctx, []*models.Record{full, bare, gone})
	})

	for _, want := range []*models.Record{full, bare, gone} {
		got, err := repo.GetRecord(t.Context(), want.ID())
		mustNoErr(t, err)
		if got.ID() != want.ID() || got.YearID() != w.year {
			t.Errorf("got id %v year %v", got.ID(), got.YearID())
		}
		sameRecord(t, "GetRecord", got.Data(), want.Data())
	}
	_, err := repo.GetRecord(t.Context(), uuid.NewV7())
	wantErr(t, err, models.ErrUnknownRecord)

	// лог на каждый COPY: у full запись, группы и преподаватели, у bare только запись, у gone запись и группы
	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	byEntity := logsByEntity(logs)
	for rec, n := range map[*models.Record]int{full: 3, bare: 1, gone: 2} {
		ls := byEntity[rec.ID()]
		if len(ls) != n {
			t.Fatalf("record %v: %d logs, want %d", rec.ID(), len(ls), n)
		}
		if _, ok := ls[0].Prev(); ok {
			t.Errorf("record %v: create log has prev", rec.ID())
		}
		sameRecord(t, "last log", ls[len(ls)-1].New(), rec.Data())
	}
	if len(logs) != 6 {
		t.Fatalf("%d logs", len(logs))
	}

	mustNoErr(t, repo.InsertRecords(t.Context(), nil))
}

func TestRecordSetStates(t *testing.T) {
	db := newTypedDB(t)
	repo := repository.NewRecordsRepository(db)
	w := newRecordWorld(t, db, 3, 3)
	changed, cleared, same, untouched := fullRecord(w), fullRecord(w), fullRecord(w), fullRecord(w)
	inLogSet(t, db, models.LogSetKindCreate, &w.year, func(ctx context.Context) error {
		return repo.InsertRecords(ctx, []*models.Record{changed, cleared, same, untouched})
	})

	// changed: поля и связки: группа 0 удалена, у 1 другая подгруппа, 2 добавлена; доп. часы преподавателя 0
	// сняты, основные изменены, преподаватель 2 добавлен. cleared: связки сняты. same: без изменений
	deletedAt := now()
	next := changed.Data()
	next = models.NewRecordData(models.TermSecond, next.DisciplineID(), []models.GroupSubgroup{
		models.NewGroupSubgroup(w.groups[1], models.SubgroupTypeSecond),
		models.NewGroupSubgroup(w.groups[2], models.SubgroupTypeBoth),
	}, 30, models.RecordTypeExam, 40, &deletedAt)
	next.SetTeachers([]models.TeacherHours{
		models.NewTeacherHours(w.teachers[0], 10, false),
		models.NewTeacherHours(w.teachers[1], 12, false),
		models.NewTeacherHours(w.teachers[2], 18, true),
	})
	next.SetComment("")
	next.SetWeeklyHours(1, 1, 1, 1)
	clearedNext := cleared.Data()
	clearedNext = models.NewRecordData(clearedNext.Term(), clearedNext.DisciplineID(), nil, clearedNext.Students(),
		clearedNext.RecordType(), clearedNext.Hours(), nil)
	clearedNext.SetStream(ptr(7))

	lsID := inLogSet(t, db, models.LogSetKindUpdate, &w.year, func(ctx context.Context) error {
		states, err := repo.GetStates(ctx, []uuid.UUID{changed.ID(), cleared.ID(), same.ID(), uuid.NewV7()})
		if err != nil {
			return err
		}
		if len(states) != 3 {
			t.Fatalf("states = %d", len(states))
		}
		sameRecord(t, "GetStates", states[changed.ID()], changed.Data())
		return repo.SetStates(ctx, map[uuid.UUID]models.RecordData{
			changed.ID(): next, cleared.ID(): clearedNext, same.ID(): states[same.ID()],
		})
	})

	for rec, want := range map[*models.Record]models.RecordData{
		changed: next, cleared: clearedNext, same: same.Data(), untouched: untouched.Data(),
	} {
		got, err := repo.GetRecord(t.Context(), rec.ID())
		mustNoErr(t, err)
		sameRecord(t, "after SetStates", got.Data(), want)
	}

	// лог на statement, задевший запись: same только UPDATE, untouched ничего
	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	byEntity := logsByEntity(logs)
	for rec, c := range map[*models.Record]struct {
		n    int
		want models.RecordData
	}{changed: {3, next}, cleared: {3, clearedNext}, same: {1, same.Data()}} {
		ls := byEntity[rec.ID()]
		if len(ls) != c.n {
			t.Fatalf("record %v: %d logs, want %d", rec.ID(), len(ls), c.n)
		}
		prev, ok := ls[0].Prev()
		if !ok {
			t.Fatalf("record %v: no prev", rec.ID())
		}
		sameRecord(t, "earliest prev", prev, rec.Data())
		sameRecord(t, "last new", ls[len(ls)-1].New(), c.want)
		for i := 1; i < len(ls); i++ {
			p, _ := ls[i].Prev()
			sameRecord(t, "chain", p, ls[i-1].New())
		}
	}
	if len(byEntity) != 3 {
		t.Fatalf("logs of %d records", len(byEntity))
	}

	history, err := repo.GetEntityLogs(t.Context(), changed.ID())
	mustNoErr(t, err)
	if len(history) != 6 || history[5].LogSet.ID() != lsID {
		t.Fatalf("history = %d", len(history))
	}

	mustNoErr(t, repo.SetStates(t.Context(), nil))
}

func TestRecordsByYear(t *testing.T) {
	db := newTypedDB(t)
	repo := repository.NewRecordsRepository(db)
	w := newRecordWorld(t, db, 2, 2)
	other := w
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		var err error
		other.year, err = insertYear(ctx, db, nil)
		return err
	})
	live1, live2 := fullRecord(w), newRecord(w, nil, nil)
	gone := fullRecord(w)
	d := gone.Data()
	d.SetDeletedAt(ptr(now()))
	gone.SetData(d)
	foreign := fullRecord(other)
	inLogSet(t, db, models.LogSetKindCreate, &w.year, func(ctx context.Context) error {
		return repo.InsertRecords(ctx, []*models.Record{gone, live2, foreign, live1})
	})

	ids := func(rs []models.Record) []uuid.UUID {
		var res []uuid.UUID
		for _, r := range rs {
			res = append(res, r.ID())
		}
		return res
	}
	got, err := repo.GetRecordsByYear(t.Context(), w.year, false)
	mustNoErr(t, err)
	if want := []uuid.UUID{live1.ID(), live2.ID()}; !slices.Equal(ids(got), want) {
		t.Fatalf("live = %v, want %v", ids(got), want)
	}
	sameRecord(t, "by year", got[0].Data(), live1.Data())
	sameRecord(t, "by year", got[1].Data(), live2.Data())

	got, err = repo.GetRecordsByYear(t.Context(), w.year, true)
	mustNoErr(t, err)
	if want := []uuid.UUID{live1.ID(), live2.ID(), gone.ID()}; !slices.Equal(ids(got), want) {
		t.Fatalf("all = %v, want %v", ids(got), want)
	}
	sameRecord(t, "deleted by year", got[2].Data(), gone.Data())

	got, err = repo.GetRecordsByYear(t.Context(), uuid.NewV7(), true)
	if err != nil || len(got) != 0 {
		t.Fatalf("unknown year = %v, %v", got, err)
	}
}

func TestRecordUsersWithHours(t *testing.T) {
	db := newTypedDB(t)
	repo := repository.NewRecordsRepository(db)
	w := newRecordWorld(t, db, 1, 5)
	deletedYear := w
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		var err error
		deletedYear.year, err = insertYear(ctx, db, ptr(now()))
		return err
	})
	// 0 - живая запись, 1 - удалённая запись удалённого года, 2 - назначение с нулём часов, 3 - без записей
	live := newRecord(w, nil, []models.TeacherHours{models.NewTeacherHours(w.teachers[0], 10, false)})
	gone := newRecord(deletedYear, nil, []models.TeacherHours{models.NewTeacherHours(w.teachers[1], 5, true)})
	d := gone.Data()
	d.SetDeletedAt(ptr(now()))
	gone.SetData(d)
	zero := newRecord(w, nil, []models.TeacherHours{models.NewTeacherHours(w.teachers[2], 0, false)})
	inLogSet(t, db, models.LogSetKindCreate, &w.year, func(ctx context.Context) error {
		return repo.InsertRecords(ctx, []*models.Record{live, gone, zero})
	})

	got, err := repo.GetUsersWithHours(t.Context(), []uuid.UUID{w.teachers[3], w.teachers[2], w.teachers[1], w.teachers[0], uuid.NewV7()})
	mustNoErr(t, err)
	want := []uuid.UUID{w.teachers[0], w.teachers[1], w.teachers[2]}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	got, err = repo.GetUsersWithHours(t.Context(), nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty = %v, %v", got, err)
	}
}

// пачки COPY и MERGE на размере импорта: 2000 записей по 2 группы и 2 преподавателя
func TestRecordBulk(t *testing.T) {
	const n = 2000
	db := newTypedDB(t)
	repo := repository.NewRecordsRepository(db)
	w := newRecordWorld(t, db, 3, 3)
	records := make([]*models.Record, 0, n)
	for i := range n {
		r := newRecord(w,
			[]models.GroupSubgroup{
				models.NewGroupSubgroup(w.groups[0], models.SubgroupTypeBoth),
				models.NewGroupSubgroup(w.groups[1], models.SubgroupTypeFirst),
			},
			[]models.TeacherHours{
				models.NewTeacherHours(w.teachers[0], i%50, false),
				models.NewTeacherHours(w.teachers[1], 2, true),
			})
		d := r.Data()
		d.SetComment(fmt.Sprint(i))
		r.SetData(d)
		records = append(records, r)
	}

	start := time.Now()
	insertID := inLogSet(t, db, models.LogSetKindImport, &w.year, func(ctx context.Context) error {
		return repo.InsertRecords(ctx, records)
	})
	t.Logf("insert %d records: %v", n, time.Since(start))

	// у каждой записи: группа 0 удалена, у 1 другая подгруппа, 2 добавлена; часы преподавателя 0 изменены,
	// преподаватель 1 заменён на 2
	states := make(map[uuid.UUID]models.RecordData, n)
	for _, r := range records {
		d := r.Data()
		next := models.NewRecordData(d.Term(), d.DisciplineID(), []models.GroupSubgroup{
			models.NewGroupSubgroup(w.groups[1], models.SubgroupTypeSecond),
			models.NewGroupSubgroup(w.groups[2], models.SubgroupTypeBoth),
		}, d.Students(), d.RecordType(), d.Hours()+1, nil)
		next.SetComment(d.Comment())
		next.SetTeachers([]models.TeacherHours{
			models.NewTeacherHours(w.teachers[0], d.Teachers()[0].Hours()+1, false),
			models.NewTeacherHours(w.teachers[2], 3, false),
		})
		states[r.ID()] = next
	}
	start = time.Now()
	updateID := inLogSet(t, db, models.LogSetKindBatchEdit, &w.year, func(ctx context.Context) error {
		return repo.SetStates(ctx, states)
	})
	t.Logf("set states of %d records: %v", n, time.Since(start))

	got, err := repo.GetRecordsByYear(t.Context(), w.year, false)
	mustNoErr(t, err)
	if len(got) != n {
		t.Fatalf("%d records", len(got))
	}
	for _, r := range got {
		sameRecord(t, "bulk", r.Data(), states[r.ID()])
	}
	for _, lsID := range []uuid.UUID{insertID, updateID} {
		logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
		mustNoErr(t, err)
		if len(logs) != 3*n {
			t.Fatalf("log set %v: %d logs, want %d", lsID, len(logs), 3*n)
		}
	}
}
