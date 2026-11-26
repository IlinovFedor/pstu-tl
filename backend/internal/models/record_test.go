package models

import (
	"errors"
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
			b:    NewPlan(NewBudgetContract(0, 0), nil, ptr(NewBudgetContract(1, 2)), ptr(NewBudgetContract(32, 0)), nil),
			check: func(t *testing.T, got Plan) {
				if r := got.Rates(); r == nil || *r != NewBudgetContract(1, 2) {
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
	got := p.Add(NewPlan(BudgetContract{}, map[RecordType]int{RecordTypeLab: -40, RecordTypeLecture: -20, RecordTypeKsr: 2}, nil, nil, nil)).NegativeHours()
	if !slices.Equal(got, []RecordType{RecordTypeLecture, RecordTypeLab}) {
		t.Errorf("want [lecture lab], got %v", got)
	}
}

func TestPlan_TotalAndCopies(t *testing.T) {
	hours := map[RecordType]int{RecordTypeLab: 36, RecordTypeExam: 0, RecordTypeGek: 8}
	p := NewPlan(BudgetContract{}, hours, nil, nil, nil)
	hours[RecordTypeLab] = 1000
	if p.TotalHours() != 44 || len(p.Hours()) != 2 {
		t.Errorf("plan must copy hours and drop zeros: total %d, hours %v", p.TotalHours(), p.Hours())
	}
	p.Hours()[RecordTypeLab] = 1
	if p.HoursOf(RecordTypeLab) != 36 {
		t.Errorf("Hours must return a copy")
	}
}

func TestNewRecordType(t *testing.T) {
	for _, rt := range RecordTypes {
		name, err := rt.String()
		if err != nil {
			t.Fatal(err)
		}
		got, err := NewRecordType("  " + name + " ")
		if err != nil || got != rt {
			t.Errorf("%q: want %d, got %d %v", name, rt, got, err)
		}
	}
	if got, err := NewRecordType("Рец.  ВКР"); err != nil || got != RecordTypeThesisReview {
		t.Errorf("case and spaces: got %d %v", got, err)
	}
	if _, err := NewRecordType("лек"); !errors.Is(err, ErrUnexpectedRecordType) {
		t.Errorf("old names must be rejected, got %v", err)
	}
}

func TestNewWorkTypeFromString(t *testing.T) {
	tests := map[string]WorkType{
		"":                      WorkTypeNone,
		"Дисциплины (модули)":   WorkTypeDisciplines,
		"Дисциплины  (модули)в": WorkTypeDisciplinesV,
		"П":                     WorkTypeP,
		"Пв":                    WorkTypePV,
		"МиЕН":                  WorkTypeMiEN,
		"МиЕНв":                 WorkTypeMiENV,
		"ПиНИР":                 WorkTypePiNIR,
		"М":                     WorkTypeM,
		"У":                     WorkTypeU,
		"Научные исследования": WorkTypeResearch,
		" Практики ":           WorkTypePractices,
	}
	for s, want := range tests {
		if got, err := NewWorkTypeFromString(s); err != nil || got != want {
			t.Errorf("%q: want %d, got %d %v", s, want, got, err)
		}
	}
	if _, err := NewWorkTypeFromString("п"); !errors.Is(err, ErrUnexpectedWorkType) {
		t.Errorf("case matters, got %v", err)
	}
}

func TestGroupType_StudyForm(t *testing.T) {
	tests := map[string]StudyForm{
		"б": StudyFormFullTime, "с": StudyFormFullTime, "м": StudyFormFullTime,
		"бз": StudyFormPartTime, "бзу": StudyFormPartTime, "сз": StudyFormPartTime,
		"сзу": StudyFormPartTime, "мз": StudyFormPartTime,
		"асп": StudyFormPostgraduate,
	}
	for s, want := range tests {
		gt, err := NewGroupTypeFromString(s)
		if err != nil {
			t.Fatalf("%q: %v", s, err)
		}
		back, _ := gt.String()
		if back != s {
			t.Errorf("%q: round trip gives %q", s, back)
		}
		if got, err := gt.StudyForm(); err != nil || got != want {
			t.Errorf("%q: want %d, got %d %v", s, want, got, err)
		}
	}
}

func TestImportOptions_Validate(t *testing.T) {
	tests := []struct {
		name string
		opts ImportOptions
		ok   bool
	}{
		{"перезапись без галочек", NewImportOptions(ImportModeReplace, nil), true},
		{"перезапись с галочками", NewImportOptions(ImportModeReplace, []StudyForm{StudyFormFullTime, StudyFormPostgraduate}), true},
		{"доп. нагрузка", NewImportOptions(ImportModeIncrement, nil), true},
		{"доп. нагрузка с галочкой", NewImportOptions(ImportModeIncrement, []StudyForm{StudyFormPartTime}), false},
		{"неизвестный режим", NewImportOptions(ImportMode(42), nil), false},
		{"неизвестная форма", NewImportOptions(ImportModeReplace, []StudyForm{StudyForm(42)}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.opts.Validate()
			if tt.ok && err != nil {
				t.Errorf("want ok, got %v", err)
			}
			if !tt.ok && !errors.Is(err, ErrInvalidImportOptions) {
				t.Errorf("want ErrInvalidImportOptions, got %v", err)
			}
		})
	}
}

func TestRecordData_Key(t *testing.T) {
	disc, g1, g2 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	plan := func(b float64, lab int) Plan {
		return NewPlan(NewBudgetContract(b, 0), map[RecordType]int{RecordTypeLab: lab}, nil, nil, nil)
	}
	groups := []GroupsSubgroups{NewGroupsSubgroups(g1, SubgroupTypeBoth), NewGroupsSubgroups(g2, SubgroupTypeBoth)}
	base := NewRecordData(TermSecond, "Практики", disc, groups, WorkTypeP, 216, plan(22, 96), nil)

	now := time.Now()
	same := NewRecordData(TermSecond, "  практики ", disc,
		[]GroupsSubgroups{groups[1], groups[0], groups[1]}, WorkTypeP, 216, plan(1, 48), &now)
	if base.Key() != same.Key() {
		t.Fatal("регистр, пробелы подраздела, порядок и повтор групп, план и deletedAt в ключ не входят")
	}

	for name, other := range map[string]RecordData{
		"семестр":    NewRecordData(TermFirst, "Практики", disc, groups, WorkTypeP, 216, plan(22, 96), nil),
		"подраздел":  NewRecordData(TermSecond, "ИГА", disc, groups, WorkTypeP, 216, plan(22, 96), nil),
		"дисциплина": NewRecordData(TermSecond, "Практики", uuid.NewV7(), groups, WorkTypeP, 216, plan(22, 96), nil),
		"группы":     NewRecordData(TermSecond, "Практики", disc, groups[:1], WorkTypeP, 216, plan(22, 96), nil),
		"подгруппа": NewRecordData(TermSecond, "Практики", disc,
			[]GroupsSubgroups{NewGroupsSubgroups(g1, SubgroupTypeFirst), groups[1]}, WorkTypeP, 216, plan(22, 96), nil),
		"тип":  NewRecordData(TermSecond, "Практики", disc, groups, WorkTypeU, 216, plan(22, 96), nil),
		"труд": NewRecordData(TermSecond, "Практики", disc, groups, WorkTypeP, 144, plan(22, 96), nil),
	} {
		if base.Key() == other.Key() {
			t.Errorf("%s должен входить в ключ", name)
		}
	}
}
