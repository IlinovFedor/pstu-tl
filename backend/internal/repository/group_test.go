package repository_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
)

// groupRefs справочники под внешние ключи групп
type groupRefs struct {
	faculty, faculty2 uuid.UUID
	spec, spec2       uuid.UUID
	department        uuid.UUID
}

func seedGroupRefs(t *testing.T, db *repository.DB) groupRefs {
	t.Helper()
	r := groupRefs{uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()}
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		var errs []error
		for i, id := range []uuid.UUID{r.faculty, r.faculty2} {
			errs = append(errs, repository.ExecForTest(ctx, db, "INSERT INTO faculty (id, name) VALUES ($1, $2)", id, "Ф"+string(rune('1'+i))))
		}
		for i, id := range []uuid.UUID{r.spec, r.spec2} {
			errs = append(errs, repository.ExecForTest(ctx, db, "INSERT INTO specialization (id, name) VALUES ($1, $2)", id, "С"+string(rune('1'+i))))
		}
		errs = append(errs, repository.ExecForTest(ctx, db, "INSERT INTO department (id, name) VALUES ($1, 'К1')", r.department))
		return errors.Join(errs...)
	})
	return r
}

func studentGroup(t *testing.T, spec, faculty uuid.UUID, year int, typ models.GroupType, seq int) *models.Group {
	t.Helper()
	d, err := models.NewStudentGroupData(spec, year, typ, models.NewStudentGroupFields(faculty, seq), nil)
	mustNoErr(t, err)
	return models.NewGroup(uuid.NewV7(), d)
}

func postgradGroup(spec, dept uuid.UUID, year int, snr string) *models.Group {
	return models.NewGroup(uuid.NewV7(),
		models.NewPostgraduateGroupData(spec, year, models.NewPostgraduateGroupFields(dept, snr), nil))
}

func deletedGroup(g *models.Group) *models.Group {
	d := g.Data()
	d.SetDeletedAt(ptr(now()))
	return models.NewGroup(g.ID(), d)
}

func sameGroupKey(t *testing.T, got models.Group, want *models.Group) {
	t.Helper()
	g, w := got.Data(), want.Data()
	if g.SpecializationID() != w.SpecializationID() || g.YearOfEnrollment() != w.YearOfEnrollment() || g.GroupType() != w.GroupType() {
		t.Fatalf("group %+v, want %+v", g, w)
	}
	gs, gok := g.Student()
	ws, wok := w.Student()
	if gok != wok || gs != ws {
		t.Fatalf("student %+v %v, want %+v %v", gs, gok, ws, wok)
	}
	gp, gok := g.Postgraduate()
	wp, wok := w.Postgraduate()
	if gok != wok || gp != wp {
		t.Fatalf("postgraduate %+v %v, want %+v %v", gp, gok, wp, wok)
	}
}

func TestGroupInsertGet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewGroupRepository(db)
	r := seedGroupRefs(t, db)
	st := studentGroup(t, r.spec, r.faculty, 2021, models.GroupTypeBachelorPartTime, 3)
	pg := postgradGroup(r.spec, r.department, 2022, " 2.3.1 ")

	lsID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertGroup(ctx, st), repo.InsertGroup(ctx, pg))
	})

	got, err := repo.GetGroup(t.Context(), st.ID())
	mustNoErr(t, err)
	sameGroupKey(t, *got, st)
	got, err = repo.GetGroup(t.Context(), pg.ID())
	mustNoErr(t, err)
	sameGroupKey(t, *got, pg)
	if p, _ := got.Postgraduate(); p.Snr() != "2.3.1" {
		t.Fatalf("snr = %q", p.Snr())
	}
	_, err = repo.GetGroup(t.Context(), uuid.NewV7())
	wantErr(t, err, models.ErrUnknownGroup)

	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	if len(logs) != 2 {
		t.Fatalf("logs = %+v", logs)
	}
}

func TestGroupDuplicateKey(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewGroupRepository(db)
	r := seedGroupRefs(t, db)
	st := deletedGroup(studentGroup(t, r.spec, r.faculty, 2021, models.GroupTypeBachelor, 1))
	pg := postgradGroup(r.spec, r.department, 2022, "1")
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertGroup(ctx, st), repo.InsertGroup(ctx, pg))
	})

	insert := func(g *models.Group) error {
		_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
			func(ctx context.Context) error { return repo.InsertGroup(ctx, g) })
		return err
	}
	// ключ занят удалённой группой
	wantErr(t, insert(studentGroup(t, r.spec, r.faculty, 2021, models.GroupTypeBachelor, 1)), models.ErrDuplicateName)
	wantErr(t, insert(postgradGroup(r.spec, r.department, 2022, "1")), models.ErrDuplicateName)

	// отличие в любом поле ключа - другая группа
	mustNoErr(t, insert(studentGroup(t, r.spec, r.faculty, 2021, models.GroupTypeBachelor, 2)))
	mustNoErr(t, insert(studentGroup(t, r.spec, r.faculty2, 2021, models.GroupTypeBachelor, 1)))
	mustNoErr(t, insert(postgradGroup(r.spec2, r.department, 2022, "1")))
	mustNoErr(t, insert(postgradGroup(r.spec, r.department, 2023, "1")))
}

func TestGroupGetGroups(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewGroupRepository(db)
	r := seedGroupRefs(t, db)
	live := studentGroup(t, r.spec, r.faculty, 2021, models.GroupTypeMaster, 1)
	pg := postgradGroup(r.spec, r.department, 2022, "1")
	gone := deletedGroup(studentGroup(t, r.spec, r.faculty, 2021, models.GroupTypeMaster, 2))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertGroup(ctx, live), repo.InsertGroup(ctx, pg), repo.InsertGroup(ctx, gone))
	})

	got, err := repo.GetGroups(t.Context(), false)
	mustNoErr(t, err)
	if len(got) != 2 {
		t.Fatalf("live = %+v", got)
	}
	got, err = repo.GetGroups(t.Context(), true)
	mustNoErr(t, err)
	if len(got) != 3 {
		t.Fatalf("all = %+v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].ID().String() >= got[i].ID().String() {
			t.Fatalf("not ordered by id: %+v", got)
		}
	}

	ids := []uuid.UUID{live.ID(), gone.ID(), uuid.NewV7()}
	got, err = repo.GetGroupsByIDs(t.Context(), ids, false)
	mustNoErr(t, err)
	if len(got) != 1 || got[0].ID() != live.ID() {
		t.Fatalf("by ids = %+v", got)
	}
	got, err = repo.GetGroupsByIDs(t.Context(), ids, true)
	mustNoErr(t, err)
	if len(got) != 2 {
		t.Fatalf("by ids with deleted = %+v", got)
	}
}

func TestGroupUpsert(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewGroupRepository(db)
	r := seedGroupRefs(t, db)
	liveSt := studentGroup(t, r.spec, r.faculty, 2021, models.GroupTypeBachelor, 1)
	liveSt2 := studentGroup(t, r.spec, r.faculty, 2021, models.GroupTypeBachelor, 1)
	livePg := postgradGroup(r.spec, r.department, 2022, "1")
	goneSt := deletedGroup(studentGroup(t, r.spec, r.faculty, 2020, models.GroupTypeMaster, 1))
	gonePg := deletedGroup(postgradGroup(r.spec, r.department, 2020, "2"))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertGroup(ctx, liveSt), repo.InsertGroup(ctx, livePg),
			repo.InsertGroup(ctx, goneSt), repo.InsertGroup(ctx, gonePg))
	})

	newSt := studentGroup(t, r.spec, r.faculty, 2023, models.GroupTypeBachelorPartTime, 1)
	newPg := postgradGroup(r.spec2, r.department, 2023, "9")
	input := []*models.Group{
		newSt,
		liveSt2, // найденная живая студенческая
		newPg,
		studentGroup(t, r.spec, r.faculty, 2023, models.GroupTypeBachelorPartTime, 1), // вариант первой
		livePg2(livePg), // найденная живая аспирантская
		studentGroup(t, r.spec, r.faculty, 2020, models.GroupTypeMaster, 1), // найденная удалённая студенческая
		postgradGroup(r.spec, r.department, 2020, "2"),                      // найденная удалённая аспирантская
		postgradGroup(r.spec2, r.department, 2023, "9"),                     // вариант новой аспирантской
	}
	var got []models.Group
	lsID := inLogSet(t, db, models.LogSetKindImport, nil, func(ctx context.Context) error {
		var err error
		got, err = repo.UpsertGroups(ctx, input)
		return err
	})

	if len(got) != len(input) {
		t.Fatalf("got %d results", len(got))
	}
	wantIDs := []uuid.UUID{newSt.ID(), liveSt.ID(), newPg.ID(), newSt.ID(), livePg.ID(), goneSt.ID(), gonePg.ID(), newPg.ID()}
	for i, id := range wantIDs {
		if got[i].ID() != id || got[i].DeletedAt() != nil {
			t.Errorf("[%d] = %v deleted %v, want %v", i, got[i].ID(), got[i].DeletedAt(), id)
		}
		sameGroupKey(t, got[i], input[i])
	}

	// лог: две созданные и две восстановленные, найденные живые без лога
	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	byEntity := map[uuid.UUID]models.Log[models.GroupData]{}
	for _, l := range logs {
		byEntity[l.EntityID()] = l
	}
	if len(logs) != 4 || len(byEntity) != 4 {
		t.Fatalf("logs = %+v", logs)
	}
	for _, id := range []uuid.UUID{liveSt.ID(), livePg.ID()} {
		if _, ok := byEntity[id]; ok {
			t.Errorf("untouched group %v has a log", id)
		}
	}
	for _, id := range []uuid.UUID{goneSt.ID(), gonePg.ID()} {
		l := byEntity[id]
		prev, ok := l.Prev()
		if !ok || prev.DeletedAt() == nil || l.New().DeletedAt() != nil {
			t.Errorf("restore log = %+v", l)
		}
	}
	for _, id := range []uuid.UUID{newSt.ID(), newPg.ID()} {
		if _, ok := byEntity[id].Prev(); ok {
			t.Errorf("create log of %v has prev", id)
		}
	}

	empty, err := repo.UpsertGroups(t.Context(), nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty upsert = %v, %v", empty, err)
	}
}

// livePg2 группа с тем же ключом, что у g, но новым id
func livePg2(g *models.Group) *models.Group {
	p, _ := g.Postgraduate()
	return postgradGroup(g.SpecializationID(), p.DepartmentID(), g.YearOfEnrollment(), p.Snr())
}

func TestGroupStatesAndHistory(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewGroupRepository(db)
	r := seedGroupRefs(t, db)
	st := studentGroup(t, r.spec, r.faculty, 2021, models.GroupTypeBachelor, 1)
	pg := postgradGroup(r.spec, r.department, 2022, "1")
	createID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertGroup(ctx, st), repo.InsertGroup(ctx, pg))
	})

	deletedAt := now()
	newSt, err := models.NewStudentGroupData(r.spec2, 2022, models.GroupTypeSpecialist, models.NewStudentGroupFields(r.faculty2, 5), &deletedAt)
	mustNoErr(t, err)
	newPg := models.NewPostgraduateGroupData(r.spec2, 2023, models.NewPostgraduateGroupFields(r.department, "7"), nil)
	updateID := inLogSet(t, db, models.LogSetKindUpdate, nil, func(ctx context.Context) error {
		states, err := repo.GetStates(ctx, []uuid.UUID{st.ID(), pg.ID(), uuid.NewV7()})
		if err != nil {
			return err
		}
		if len(states) != 2 {
			t.Fatalf("states = %+v", states)
		}
		sameGroupKey(t, *models.NewGroup(st.ID(), states[st.ID()]), st)
		sameGroupKey(t, *models.NewGroup(pg.ID(), states[pg.ID()]), pg)
		return repo.SetStates(ctx, map[uuid.UUID]models.GroupData{st.ID(): newSt, pg.ID(): newPg})
	})

	got, err := repo.GetGroup(t.Context(), st.ID())
	mustNoErr(t, err)
	sameGroupKey(t, *got, models.NewGroup(st.ID(), newSt))
	if !sameTime(got.DeletedAt(), &deletedAt) {
		t.Fatalf("deletedAt = %v", got.DeletedAt())
	}
	got, err = repo.GetGroup(t.Context(), pg.ID())
	mustNoErr(t, err)
	sameGroupKey(t, *got, models.NewGroup(pg.ID(), newPg))

	// оба вида группы разбираются из снимков лога
	for _, c := range []struct {
		g          *models.Group
		prev, next models.GroupData
	}{{st, st.Data(), newSt}, {pg, pg.Data(), newPg}} {
		history, err := repo.GetEntityLogs(t.Context(), c.g.ID())
		mustNoErr(t, err)
		if len(history) != 2 || history[0].LogSet.ID() != createID || history[1].LogSet.ID() != updateID {
			t.Fatalf("history = %+v", history)
		}
		if _, ok := history[0].Prev(); ok {
			t.Fatal("create log has prev")
		}
		sameGroupKey(t, *models.NewGroup(c.g.ID(), history[0].New()), models.NewGroup(c.g.ID(), c.prev))
		prev, ok := history[1].Prev()
		if !ok {
			t.Fatal("update log without prev")
		}
		sameGroupKey(t, *models.NewGroup(c.g.ID(), prev), models.NewGroup(c.g.ID(), c.prev))
		sameGroupKey(t, *models.NewGroup(c.g.ID(), history[1].New()), models.NewGroup(c.g.ID(), c.next))
	}
}

func TestGroupDuplicateOnSetStates(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewGroupRepository(db)
	r := seedGroupRefs(t, db)
	a := studentGroup(t, r.spec, r.faculty, 2021, models.GroupTypeBachelor, 1)
	b := studentGroup(t, r.spec, r.faculty, 2021, models.GroupTypeBachelor, 2)
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertGroup(ctx, a), repo.InsertGroup(ctx, b))
	})
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindUpdate, nil, nil),
		func(ctx context.Context) error {
			return repo.SetStates(ctx, map[uuid.UUID]models.GroupData{b.ID(): a.Data()})
		})
	wantErr(t, err, models.ErrDuplicateName)
}
