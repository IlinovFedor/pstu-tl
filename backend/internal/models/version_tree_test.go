package models

import (
	"errors"
	"testing"
	"time"
	"uuid"
)

type testAction struct {
	id      uuid.UUID
	reverts *uuid.UUID
	state   string
}

func (a testAction) Id() uuid.UUID               { return a.id }
func (a testAction) RevertsActionID() *uuid.UUID { return a.reverts }

func newIDs(n int) []uuid.UUID {
	ids := make([]uuid.UUID, n)
	for i := range ids {
		ids[i] = uuid.NewV7()
	}
	return ids
}

func push(id uuid.UUID, state string) testAction { return testAction{id: id, state: state} }
func revert(id, reverted uuid.UUID) testAction   { return testAction{id: id, reverts: &reverted} }

func build(t *testing.T, actions ...testAction) *VersionTree[string] {
	t.Helper()
	s, err := BuildVersionTree(actions, func(a testAction) string { return a.state })
	if err != nil {
		t.Fatalf("BuildVersionTree: %v", err)
	}
	return s
}

func assertState(t *testing.T, s *VersionTree[string], want string, wantOK bool) {
	t.Helper()
	got, ok := s.State()
	if got != want || ok != wantOK {
		t.Fatalf("state: want (%q, %v), got (%q, %v)", want, wantOK, got, ok)
	}
}

func TestVersionTree(t *testing.T) {
	id := newIDs(6)

	tests := []struct {
		name    string
		actions []testAction
		state   string
		ok      bool
		onTop   []int
		notTop  []int
	}{
		{
			name:    "пустой лог",
			actions: nil,
			state:   "", ok: false,
		},
		{
			name:    "обычные действия",
			actions: []testAction{push(id[0], "a"), push(id[1], "b")},
			state:   "b", ok: true,
			onTop: []int{1}, notTop: []int{0},
		},
		{
			name:    "откат действия на head",
			actions: []testAction{push(id[0], "a"), push(id[1], "b"), revert(id[2], id[1])},
			state:   "a", ok: true,
			// после отката B head указывает и на сам откат (redo), и на A
			onTop: []int{0, 2}, notTop: []int{1},
		},
		{
			name:    "откат отката (redo)",
			actions: []testAction{push(id[0], "a"), push(id[1], "b"), revert(id[2], id[1]), revert(id[3], id[2])},
			state:   "b", ok: true,
			onTop: []int{1, 3}, notTop: []int{0, 2},
		},
		{
			name:    "откат единственного действия: версии нет",
			actions: []testAction{push(id[0], "a"), revert(id[1], id[0])},
			state:   "", ok: false,
			onTop: []int{1}, notTop: []int{0},
		},
		{
			name: "откат не с head отменяет и более поздние действия",
			// импорт A, правка B, правка C; удаление файла откатывает A вместе с B и C
			actions: []testAction{push(id[0], "a"), push(id[1], "b"), push(id[2], "c"), revert(id[3], id[0])},
			state:   "", ok: false,
			onTop: []int{3}, notTop: []int{0, 1, 2},
		},
		{
			name: "восстановление файла возвращает и поздние правки",
			actions: []testAction{
				push(id[0], "a"), push(id[1], "b"), revert(id[2], id[0]), revert(id[3], id[2]),
			},
			state: "b", ok: true,
			onTop: []int{1, 3}, notTop: []int{0, 2},
		},
		{
			name: "правка после отката: откат больше не на head",
			actions: []testAction{
				push(id[0], "a"), push(id[1], "b"), revert(id[2], id[1]), push(id[3], "c"),
			},
			state: "c", ok: true,
			onTop: []int{3}, notTop: []int{0, 1, 2},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := build(t, tt.actions...)
			assertState(t, s, tt.state, tt.ok)
			for _, i := range tt.onTop {
				if !s.IsHead(id[i]) {
					t.Errorf("action %d must be on top", i)
				}
			}
			for _, i := range tt.notTop {
				if s.IsHead(id[i]) {
					t.Errorf("action %d must not be on top", i)
				}
			}
		})
	}
}

func TestVersionTree_BuildSortsByID(t *testing.T) {
	id := newIDs(3)
	s := build(t, revert(id[2], id[1]), push(id[1], "b"), push(id[0], "a"))
	assertState(t, s, "a", true)
}

func TestVersionTree_StateBefore(t *testing.T) {
	id := newIDs(3)
	s := build(t, push(id[0], "a"), push(id[1], "b"), push(id[2], "c"))

	if got, ok, err := s.StateBefore(id[2]); err != nil || !ok || got != "b" {
		t.Errorf("before c: want (b, true, nil), got (%q, %v, %v)", got, ok, err)
	}
	if got, ok, err := s.StateBefore(id[0]); err != nil || ok || got != "" {
		t.Errorf("before a: want empty, got (%q, %v, %v)", got, ok, err)
	}
	if _, _, err := s.StateBefore(uuid.NewV7()); !errors.Is(err, ErrUnknownAction) {
		t.Errorf("unknown action: want ErrUnknownAction, got %v", err)
	}
}

func TestVersionTree_Errors(t *testing.T) {
	id := newIDs(3)

	s := NewVersionTree[string]()
	if err := s.Revert(id[1], id[0]); !errors.Is(err, ErrUnknownAction) {
		t.Errorf("revert of unknown action: want ErrUnknownAction, got %v", err)
	}

	s = NewVersionTree[string]()
	if err := s.Push(id[1], "b"); err != nil {
		t.Fatal(err)
	}
	if err := s.Push(id[0], "a"); !errors.Is(err, ErrInvalidActionLog) {
		t.Errorf("out of order: want ErrInvalidActionLog, got %v", err)
	}
	if err := s.Push(id[1], "b"); !errors.Is(err, ErrInvalidActionLog) {
		t.Errorf("duplicate: want ErrInvalidActionLog, got %v", err)
	}
	if last, ok := s.LastActionID(); !ok || last != id[1] {
		t.Errorf("last action: want %v, got %v %v", id[1], last, ok)
	}
}

func TestRecordTree(t *testing.T) {
	ops := newIDs(2)
	recordID := uuid.NewV7()
	data := NewRecordData(TermFirst, "Дисциплины", uuid.NewV7(), nil, WorkTypeP, 144,
		NewPlan(NewBudgetContract(1, 0), map[RecordType]int{RecordTypeLab: 48}, nil, nil, nil), nil)

	create := *NewRecordAction(uuid.NewV7(), ops[0], recordID, nil, data)
	createID := create.Id()
	undo := *NewRecordAction(uuid.NewV7(), ops[1], recordID, &createID, data)

	s, err := NewRecordTree([]RecordAction{create, undo})
	if err != nil {
		t.Fatal(err)
	}
	deletedAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	got := RecordState(s, create.NewData(), deletedAt)
	if got.DeletedAt() == nil || !got.DeletedAt().Equal(deletedAt) {
		t.Fatalf("no version must mean deleted record, got deletedAt %v", got.DeletedAt())
	}
	if got.Plan().HoursOf(RecordTypeLab) != 48 {
		t.Errorf("deleted record keeps its last data")
	}
}

func TestDistributionTree(t *testing.T) {
	recordID := uuid.NewV7()
	teacher := uuid.NewV7()
	hours := map[RecordType][]TeacherHours{RecordTypeLab: {NewTeacherHours(teacher, 48, false)}}

	first := *NewDistributionAction(uuid.NewV7(), uuid.NewV7(), recordID, nil, hours, false)
	second := *NewDistributionAction(uuid.NewV7(), uuid.NewV7(), recordID, nil, nil, true)
	secondID := second.Id()
	undo := *NewDistributionAction(uuid.NewV7(), uuid.NewV7(), recordID, &secondID, nil, false)

	s, err := NewDistributionTree([]DistributionAction{first, second, undo})
	if err != nil {
		t.Fatal(err)
	}
	got, ok := s.State()
	if !ok || !got.Equal(*NewDistribution(recordID, hours, false)) {
		t.Fatalf("want first distribution, got %+v (%v)", got, ok)
	}
	if got.HoursOf(RecordTypeLab) != 48 {
		t.Errorf("hours: want 48, got %d", got.HoursOf(RecordTypeLab))
	}
}
