package models

import (
	"slices"
	"testing"
	"time"
	"uuid"
)

func ptr[T any](v T) *T { return &v }

func TestPlan_Add(t *testing.T) {
	base := NewPlan(NewBudgetContract(21, 1),
		map[RecordType]int{RecordTypeLab: 36, RecordTypeLecture: 18},
		ptr(NewBudgetContract(0.059518, 0.01)), nil, nil)

	tests := []struct {
		name  string
		a, b  Plan
		check func(t *testing.T, got Plan)
	}{
		{
			name: "прирост со знаком",
			a:    base,
			b: NewPlan(NewBudgetContract(-4, 0),
				map[RecordType]int{RecordTypeLab: 18, RecordTypeLecture: -18},
				ptr(NewBudgetContract(-0.01, 0)), nil, nil),
			check: func(t *testing.T, got Plan) {
				if got.Students() != NewBudgetContract(17, 1) {
					t.Errorf("students: %+v", got.Students())
				}
				if got.HoursOf(RecordTypeLab) != 54 {
					t.Errorf("lab: want 54, got %d", got.HoursOf(RecordTypeLab))
				}
				if _, ok := got.Hours()[RecordTypeLecture]; ok {
					t.Errorf("zero hours must be dropped: %v", got.Hours())
				}
				if r := got.Rates(); r == nil || r.Contract() != 0.01 || r.Budget() < 0.049517 || r.Budget() > 0.049519 {
					t.Errorf("rates: %+v", r)
				}
				if got.HourlyHours() != nil || got.CostRub() != nil {
					t.Errorf("nil + nil must stay nil")
				}
			},
		},
		{
			name: "nil считается нулём",
			a:    NewPlan(NewBudgetContract(0, 5), nil, nil, nil, ptr(-4620)),
			b:    NewPlan(NewBudgetContract(0, 0), nil, ptr(NewBudgetContract(1.0, 2.0)), ptr(NewBudgetContract(32, 0)), nil),
			check: func(t *testing.T, got Plan) {
				if r := got.Rates(); r == nil || *r != NewBudgetContract(1.0, 2.0) {
					t.Errorf("rates: %+v", r)
				}
				if h := got.HourlyHours(); h == nil || *h != NewBudgetContract(32, 0) {
					t.Errorf("hourly: %+v", h)
				}
				if c := got.CostRub(); c == nil || *c != -4620 {
					t.Errorf("cost: %v", c)
				}
			},
		},
		{
			name: "к пустому плану",
			a:    Plan{},
			b:    base,
			check: func(t *testing.T, got Plan) {
				if !got.Equal(base) {
					t.Errorf("want %+v, got %+v", base, got)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := tt.a.Hours()
			tt.check(t, tt.a.Add(tt.b))
			if !slices.Equal(sortedKeys(before), sortedKeys(tt.a.Hours())) {
				t.Errorf("Add must not change the receiver")
			}
		})
	}
}

func sortedKeys(m map[RecordType]int) []RecordType {
	var keys []RecordType
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func TestPlan_NegativeHours(t *testing.T) {
	p := NewPlan(NewBudgetContract(1, 0),
		map[RecordType]int{RecordTypeLab: 36, RecordTypeLecture: 18}, nil, nil, nil)

	if got := p.NegativeHours(); len(got) != 0 {
		t.Errorf("want none, got %v", got)
	}
	got := p.Add(NewPlan(BudgetContract[int]{}, map[RecordType]int{RecordTypeLab: -40, RecordTypeLecture: -20, RecordTypeKsr: 2}, nil, nil, nil)).NegativeHours()
	if !slices.Equal(got, []RecordType{RecordTypeLecture, RecordTypeLab}) {
		t.Errorf("want [lecture lab], got %v", got)
	}
}

func TestPlan_TotalAndCopies(t *testing.T) {
	hours := map[RecordType]int{RecordTypeLab: 36, RecordTypeExam: 0, RecordTypeGek: 8}
	p := NewPlan(BudgetContract[int]{}, hours, nil, nil, nil)
	hours[RecordTypeLab] = 1000
	if p.TotalHours() != 44 || len(p.Hours()) != 2 {
		t.Errorf("plan must copy hours and drop zeros: total %d, hours %v", p.TotalHours(), p.Hours())
	}
	p.Hours()[RecordTypeLab] = 1
	if p.HoursOf(RecordTypeLab) != 36 {
		t.Errorf("Hours must return a copy")
	}
}

func TestGroupType_StudyForm(t *testing.T) {
	tests := map[GroupType]StudyForm{
		GroupTypeBachelor: StudyFormFullTime, GroupTypeSpecialist: StudyFormFullTime, GroupTypeMaster: StudyFormFullTime,
		GroupTypeBachelorPartTime: StudyFormPartTime, GroupTypeBachelorPartTimeAccelerated: StudyFormPartTime,
		GroupTypeSpecialistPartTime: StudyFormPartTime, GroupTypeSpecialistPartTimeAccelerated: StudyFormPartTime,
		GroupTypeMasterPartTime: StudyFormPartTime,
		GroupTypePostgraduate:   StudyFormPostgraduate,
	}
	for gt, want := range tests {
		if got, err := gt.StudyForm(); err != nil || got != want {
			t.Errorf("%d: want %d, got %d %v", gt, want, got, err)
		}
	}
}

func TestRecordData_Key(t *testing.T) {
	disc, g1, g2 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	plan := func(b, lab int) Plan {
		return NewPlan(NewBudgetContract(b, 0), map[RecordType]int{RecordTypeLab: lab}, nil, nil, nil)
	}
	groups := []GroupSubgroup{NewGroupSubgroup(g1, SubgroupTypeBoth), NewGroupSubgroup(g2, SubgroupTypeBoth)}
	base := NewRecordData(TermSecond, disc, groups, WorkTypeP, 216, plan(22, 96), nil)

	now := time.Now()
	same := NewRecordData(TermSecond, disc, []GroupSubgroup{groups[1], groups[0], groups[1]}, WorkTypeP, 216, plan(1, 48), &now)
	if base.Key() != same.Key() {
		t.Fatal("порядок и повтор групп, план и deletedAt в ключ не входят")
	}

	for name, other := range map[string]RecordData{
		"семестр":    NewRecordData(TermFirst, disc, groups, WorkTypeP, 216, plan(22, 96), nil),
		"дисциплина": NewRecordData(TermSecond, uuid.NewV7(), groups, WorkTypeP, 216, plan(22, 96), nil),
		"группы":     NewRecordData(TermSecond, disc, groups[:1], WorkTypeP, 216, plan(22, 96), nil),
		"подгруппа": NewRecordData(TermSecond, disc,
			[]GroupSubgroup{NewGroupSubgroup(g1, SubgroupTypeFirst), groups[1]}, WorkTypeP, 216, plan(22, 96), nil),
		"тип":  NewRecordData(TermSecond, disc, groups, WorkTypeU, 216, plan(22, 96), nil),
		"труд": NewRecordData(TermSecond, disc, groups, WorkTypeP, 144, plan(22, 96), nil),
	} {
		if base.Key() == other.Key() {
			t.Errorf("%s должен входить в ключ", name)
		}
	}
}
