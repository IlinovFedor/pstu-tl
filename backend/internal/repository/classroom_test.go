package repository_test

import (
	"context"
	"errors"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
)

func newClassroom(buildingID uuid.UUID, name string) *models.Classroom {
	return models.NewClassroom(uuid.NewV7(), models.NewClassroomData(name, buildingID, nil))
}

// seedClassroomBuildings создаёт корпуса под внешний ключ аудиторий
func seedClassroomBuildings(t *testing.T, db *repository.DB, n int) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, n)
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		for i := range ids {
			ids[i] = uuid.NewV7()
			if err := repository.ExecForTest(ctx, db, "INSERT INTO building (id, name) VALUES ($1, $2)", ids[i], "Корпус "+ids[i].String()); err != nil {
				return err
			}
		}
		return nil
	})
	return ids
}

func TestClassroomInsertGet(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewClassroomRepository(db)
	b := seedClassroomBuildings(t, db, 1)[0]
	c := newClassroom(b, "  Г-  101 ")

	lsID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertClassroom(ctx, c)
	})

	got, err := repo.GetClassroom(t.Context(), c.ID())
	mustNoErr(t, err)
	if got.Name() != "Г- 101" || got.BuildingID() != b || got.DeletedAt() != nil {
		t.Fatalf("got %q %v %v", got.Name(), got.BuildingID(), got.DeletedAt())
	}
	_, err = repo.GetClassroom(t.Context(), uuid.NewV7())
	wantErr(t, err, models.ErrUnknownClassroom)

	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	if len(logs) != 1 || logs[0].EntityID() != c.ID() || logs[0].New().BuildingID() != b || logs[0].New().Name() != "Г- 101" {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := logs[0].Prev(); ok {
		t.Fatal("create log has prev")
	}
}

func TestClassroomDuplicateName(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewClassroomRepository(db)
	bs := seedClassroomBuildings(t, db, 2)
	gone := models.NewClassroom(uuid.NewV7(), models.NewClassroomData("А-1", bs[0], ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertClassroom(ctx, gone)
	})

	// то же имя без учёта регистра в том же корпусе, в том числе у удалённой
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil),
		func(ctx context.Context) error { return repo.InsertClassroom(ctx, newClassroom(bs[0], "а-1")) })
	wantErr(t, err, models.ErrDuplicateName)

	// в другом корпусе можно
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertClassroom(ctx, newClassroom(bs[1], "а-1"))
	})
}

func TestClassroomGetClassrooms(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewClassroomRepository(db)
	b := seedClassroomBuildings(t, db, 1)[0]
	live := newClassroom(b, "1")
	gone := models.NewClassroom(uuid.NewV7(), models.NewClassroomData("2", b, ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertClassroom(ctx, live), repo.InsertClassroom(ctx, gone))
	})

	got, err := repo.GetClassrooms(t.Context(), false)
	mustNoErr(t, err)
	if len(got) != 1 || got[0].ID() != live.ID() {
		t.Fatalf("live = %+v", got)
	}
	got, err = repo.GetClassrooms(t.Context(), true)
	mustNoErr(t, err)
	if len(got) != 2 || got[0].ID().String() > got[1].ID().String() {
		t.Fatalf("all = %+v", got)
	}
}

func TestClassroomUpsert(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewClassroomRepository(db)
	bs := seedClassroomBuildings(t, db, 2)
	live := newClassroom(bs[0], "А-1")
	gone := models.NewClassroom(uuid.NewV7(), models.NewClassroomData("А-2", bs[0], ptr(now())))
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertClassroom(ctx, live), repo.InsertClassroom(ctx, gone))
	})

	input := []*models.Classroom{
		newClassroom(bs[0], "Б-1"), // новая
		newClassroom(bs[0], "а-1"), // найденная живая
		newClassroom(bs[0], "б-1"), // вариант первой
		newClassroom(bs[0], "а-2"), // найденная удалённая
		newClassroom(bs[1], "А-1"), // то же имя в другом корпусе: новая
	}
	var got []models.Classroom
	lsID := inLogSet(t, db, models.LogSetKindImport, nil, func(ctx context.Context) error {
		var err error
		got, err = repo.UpsertClassrooms(ctx, input)
		return err
	})

	if len(got) != len(input) {
		t.Fatalf("got %d results", len(got))
	}
	want := []struct {
		id       uuid.UUID
		building uuid.UUID
		name     string
	}{
		{input[0].ID(), bs[0], "Б-1"}, {live.ID(), bs[0], "А-1"}, {input[0].ID(), bs[0], "Б-1"},
		{gone.ID(), bs[0], "А-2"}, {input[4].ID(), bs[1], "А-1"},
	}
	for i, w := range want {
		if got[i].ID() != w.id || got[i].BuildingID() != w.building || got[i].Name() != w.name || got[i].DeletedAt() != nil {
			t.Errorf("[%d] = %v %v %q %v, want %v %v %q", i, got[i].ID(), got[i].BuildingID(), got[i].Name(), got[i].DeletedAt(), w.id, w.building, w.name)
		}
	}

	// лог у двух созданных и восстановленной; найденная живая без лога
	logs, err := repo.GetLogsByLogSet(t.Context(), lsID)
	mustNoErr(t, err)
	byEntity := map[uuid.UUID]models.Log[models.ClassroomData]{}
	for _, l := range logs {
		byEntity[l.EntityID()] = l
	}
	if len(logs) != 3 || len(byEntity) != 3 {
		t.Fatalf("logs = %+v", logs)
	}
	if _, ok := byEntity[live.ID()]; ok {
		t.Error("untouched classroom has a log")
	}
	prev, ok := byEntity[gone.ID()].Prev()
	if !ok || prev.DeletedAt() == nil || byEntity[gone.ID()].New().DeletedAt() != nil {
		t.Errorf("restore log = %+v", byEntity[gone.ID()])
	}

	empty, err := repo.UpsertClassrooms(t.Context(), nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty upsert = %v, %v", empty, err)
	}
}

func TestClassroomStatesAndHistory(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewClassroomRepository(db)
	bs := seedClassroomBuildings(t, db, 2)
	c := newClassroom(bs[0], "А-1")
	createID := inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return repo.InsertClassroom(ctx, c)
	})

	deletedAt := now()
	updateID := inLogSet(t, db, models.LogSetKindUpdate, nil, func(ctx context.Context) error {
		states, err := repo.GetStates(ctx, []uuid.UUID{c.ID(), uuid.NewV7()})
		if err != nil {
			return err
		}
		if len(states) != 1 {
			t.Fatalf("states = %+v", states)
		}
		d := states[c.ID()]
		d.SetName("А-2")
		d.SetBuildingID(bs[1])
		d.SetDeletedAt(&deletedAt)
		return repo.SetStates(ctx, map[uuid.UUID]models.ClassroomData{c.ID(): d})
	})

	got, err := repo.GetClassroom(t.Context(), c.ID())
	mustNoErr(t, err)
	if got.Name() != "А-2" || got.BuildingID() != bs[1] || !sameTime(got.DeletedAt(), &deletedAt) {
		t.Fatalf("got %q %v %v", got.Name(), got.BuildingID(), got.DeletedAt())
	}

	history, err := repo.GetEntityLogs(t.Context(), c.ID())
	mustNoErr(t, err)
	if len(history) != 2 || history[0].LogSet.ID() != createID || history[1].LogSet.ID() != updateID {
		t.Fatalf("history = %+v", history)
	}
	prev, ok := history[1].Prev()
	if !ok || prev.Name() != "А-1" || prev.BuildingID() != bs[0] {
		t.Fatalf("prev = %+v", prev)
	}
	next := history[1].New()
	if next.Name() != "А-2" || next.BuildingID() != bs[1] || !sameTime(next.DeletedAt(), &deletedAt) {
		t.Fatalf("new = %+v", next)
	}
}

func TestClassroomDuplicateOnSetStates(t *testing.T) {
	db, _ := newDB(t)
	repo := repository.NewClassroomRepository(db)
	b := seedClassroomBuildings(t, db, 1)[0]
	a, c := newClassroom(b, "А"), newClassroom(b, "Б")
	inLogSet(t, db, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		return errors.Join(repo.InsertClassroom(ctx, a), repo.InsertClassroom(ctx, c))
	})
	_, err := db.WithLogSet(t.Context(), models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindUpdate, nil, nil),
		func(ctx context.Context) error {
			return repo.SetStates(ctx, map[uuid.UUID]models.ClassroomData{c.ID(): models.NewClassroomData("а", b, nil)})
		})
	wantErr(t, err, models.ErrDuplicateName)
}
