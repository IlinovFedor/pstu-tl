package models

import (
	"maps"
	"slices"
	"time"
	"uuid"
)

// RecordType вид занятий, колонка «Виды занятий» шахматки
type RecordType int

const (
	RecordTypeLecture             RecordType = iota // Лек
	RecordTypePractice                              // Пр
	RecordTypeKsr                                   // КСР
	RecordTypeLab                                   // Лаб
	RecordTypeExam                                  // Экз
	RecordTypePass                                  // Зач
	RecordTypeDiffPass                              // ДифЗач
	RecordTypeCourseWork                            // КР
	RecordTypeCourseProject                         // КП
	RecordTypeControlWork                           // КонтрРаб
	RecordTypeStudyPractice                         // УчПр
	RecordTypeIndustrialPractice                    // ПрПр
	RecordTypePreGraduatePractice                   // ПредПр
	RecordTypeThesis                                // РукВКР
	RecordTypeGek                                   // ГЭК
	RecordTypeStateExam                             // ГосЭкз
	RecordTypeThesisReview                          // Рец
)

// RecordTypes все виды занятий в порядке объявления
var RecordTypes = []RecordType{
	RecordTypeLecture, RecordTypePractice, RecordTypeKsr, RecordTypeLab, RecordTypeExam, RecordTypePass,
	RecordTypeDiffPass, RecordTypeCourseWork, RecordTypeCourseProject, RecordTypeControlWork,
	RecordTypeStudyPractice, RecordTypeIndustrialPractice, RecordTypePreGraduatePractice, RecordTypeThesis,
	RecordTypeGek, RecordTypeStateExam, RecordTypeThesisReview,
}

// WorkType значение колонки «Тип» РНК. Сокращения не расшифровываются
type WorkType int

const (
	WorkTypeNone         WorkType = iota // пусто
	WorkTypeDisciplines                  // Дисциплины (модули)
	WorkTypeDisciplinesV                 // Дисциплины (модули)в
	WorkTypeP                            // П
	WorkTypePV                           // Пв
	WorkTypeMiEN                         // МиЕН
	WorkTypeMiENV                        // МиЕНв
	WorkTypePiNIR                        // ПиНИР
	WorkTypeM                            // М
	WorkTypeU                            // У
	WorkTypeResearch                     // Научные исследования
	WorkTypePractices                    // Практики
)

// SubgroupType тип подгруппы: 0 - обе, 1 - первая, 2 - вторая
type SubgroupType int

const (
	SubgroupTypeBoth SubgroupType = iota
	SubgroupTypeFirst
	SubgroupTypeSecond
)

// GroupSubgroup пара группа - номер подгруппы
type GroupSubgroup struct {
	groupID  uuid.UUID
	subgroup SubgroupType
}

func NewGroupSubgroup(groupID uuid.UUID, subgroup SubgroupType) GroupSubgroup {
	return GroupSubgroup{groupID: groupID, subgroup: subgroup}
}

func (g GroupSubgroup) GroupID() uuid.UUID {
	return g.groupID
}

func (g GroupSubgroup) Subgroup() SubgroupType {
	return g.subgroup
}

// Term семестр
type Term int

const (
	TermFirst Term = iota + 1
	TermSecond
)

type number interface{ ~int | ~float64 }

// BudgetContract пара значений бюджет + контракт (студенты, ставки, почасовые часы)
type BudgetContract[T number] struct {
	budget   T
	contract T
}

func NewBudgetContract[T number](budget, contract T) BudgetContract[T] {
	return BudgetContract[T]{budget: budget, contract: contract}
}

func (b BudgetContract[T]) Budget() T {
	return b.budget
}

func (b BudgetContract[T]) Contract() T {
	return b.contract
}

func (b BudgetContract[T]) Total() T {
	return b.budget + b.contract
}

func (b BudgetContract[T]) Add(o BudgetContract[T]) BudgetContract[T] {
	return BudgetContract[T]{budget: b.budget + o.budget, contract: b.contract + o.contract}
}

// addOptional складывает необязательные значения: nil считается нулём, но с обеих сторон nil остаётся nil
func addOptional[T any](a, b *T, add func(T, T) T) *T {
	var zero T
	switch {
	case a == nil && b == nil:
		return nil
	case a == nil:
		v := add(zero, *b)
		return &v
	case b == nil:
		v := add(*a, zero)
		return &v
	default:
		v := add(*a, *b)
		return &v
	}
}

// Plan план строки РНК: студенты, часы по видам и ставки. В приросте все значения со знаком
type Plan struct {
	students    BudgetContract[int]
	hours       map[RecordType]int       // только ненулевые
	rates       *BudgetContract[float64] // nil в почасовом фонде и у заочников с рублями
	hourlyHours *BudgetContract[int]     // только «ИГА (почасовой фонд)»
	costRub     *int                     // прирост заочников с рублями
}

// NewPlan копирует hours и отбрасывает нулевые часы
func NewPlan(students BudgetContract[int], hours map[RecordType]int, rates *BudgetContract[float64], hourlyHours *BudgetContract[int], costRub *int) Plan {
	h := make(map[RecordType]int, len(hours))
	for t, v := range hours {
		if v != 0 {
			h[t] = v
		}
	}
	return Plan{students: students, hours: h, rates: copyPtr(rates), hourlyHours: copyPtr(hourlyHours), costRub: copyPtr(costRub)}
}

func copyPtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func (p Plan) Students() BudgetContract[int] {
	return p.students
}

// Hours копия ненулевых часов по видам
func (p Plan) Hours() map[RecordType]int {
	return maps.Clone(p.hours)
}

// HoursOf часы одного вида, 0 если их нет
func (p Plan) HoursOf(t RecordType) int {
	return p.hours[t]
}

// TotalHours сумма часов всех видов (колонка «Итого»)
func (p Plan) TotalHours() int {
	var total int
	for _, v := range p.hours {
		total += v
	}
	return total
}

func (p Plan) Rates() *BudgetContract[float64] {
	return copyPtr(p.rates)
}

func (p Plan) HourlyHours() *BudgetContract[int] {
	return copyPtr(p.hourlyHours)
}

func (p Plan) CostRub() *int {
	return copyPtr(p.costRub)
}

// Add складывает планы (доп. нагрузка): студенты, часы, ставки, почасовые часы и рубли
func (p Plan) Add(o Plan) Plan {
	hours := maps.Clone(p.hours)
	if hours == nil {
		hours = map[RecordType]int{}
	}
	for t, v := range o.hours {
		hours[t] += v
		if hours[t] == 0 {
			delete(hours, t)
		}
	}
	return Plan{
		students:    p.students.Add(o.students),
		hours:       hours,
		rates:       addOptional(p.rates, o.rates, BudgetContract[float64].Add),
		hourlyHours: addOptional(p.hourlyHours, o.hourlyHours, BudgetContract[int].Add),
		costRub:     addOptional(p.costRub, o.costRub, func(a, b int) int { return a + b }),
	}
}

// NegativeHours виды, часы которых ниже нуля, в порядке RecordTypes. Пусто, если таких нет
func (p Plan) NegativeHours() []RecordType {
	var res []RecordType
	for _, t := range RecordTypes {
		if p.hours[t] < 0 {
			res = append(res, t)
		}
	}
	return res
}

// Equal точное сравнение планов
func (p Plan) Equal(o Plan) bool {
	return p.students == o.students &&
		maps.Equal(p.hours, o.hours) &&
		equalPtr(p.rates, o.rates) &&
		equalPtr(p.hourlyHours, o.hourlyHours) &&
		equalPtr(p.costRub, o.costRub)
}

func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// ClassroomRequirements требования к аудитории (колонка K шахматки), битовая маска
type ClassroomRequirements uint8

const (
	RequirementInteractiveBoard ClassroomRequirements = 1 << iota // ИД - интерактивная доска
	RequirementMultimedia                                         // МА - мультимедийная аудитория
	RequirementMarkerBoard                                        // МД - маркерная доска
)

// Has есть ли все требования r
func (c ClassroomRequirements) Has(r ClassroomRequirements) bool {
	return c&r == r
}

// RecordData состояние строки РНК
type RecordData struct {
	term         Term
	disciplineID uuid.UUID
	groups       []GroupSubgroup
	workType     WorkType
	plan         Plan
	stream       *int                  // № потока
	classroomID  *uuid.UUID            // аудитория
	requirements ClassroomRequirements // требования к аудитории
	comment      string                // комментарий
	beforeWeek1  int                   // часов в 1-ю неделю до смены расписания
	beforeWeek2  int                   // часов во 2-ю неделю до смены расписания
	afterWeek1   int                   // часов в 1-ю неделю после смены расписания
	afterWeek2   int                   // часов во 2-ю неделю после смены расписания
	deletedAt    *time.Time
}

func NewRecordData(term Term, disciplineID uuid.UUID, groups []GroupSubgroup, workType WorkType, plan Plan, deletedAt *time.Time) RecordData {
	return RecordData{
		term:         term,
		disciplineID: disciplineID,
		groups:       slices.Clone(groups),
		workType:     workType,
		plan:         plan,
		deletedAt:    copyPtr(deletedAt),
	}
}

func (r RecordData) Term() Term {
	return r.term
}

func (r RecordData) DisciplineID() uuid.UUID {
	return r.disciplineID
}

func (r RecordData) Groups() []GroupSubgroup {
	return slices.Clone(r.groups)
}

func (r RecordData) WorkType() WorkType {
	return r.workType
}

func (r RecordData) Plan() Plan {
	return r.plan
}

func (r RecordData) DeletedAt() *time.Time {
	return copyPtr(r.deletedAt)
}

func (r *RecordData) SetPlan(plan Plan) {
	r.plan = plan
}

func (r RecordData) Stream() *int {
	return copyPtr(r.stream)
}

func (r *RecordData) SetStream(stream *int) {
	r.stream = copyPtr(stream)
}

func (r RecordData) ClassroomID() *uuid.UUID {
	return copyPtr(r.classroomID)
}

func (r *RecordData) SetClassroomID(classroomID *uuid.UUID) {
	r.classroomID = copyPtr(classroomID)
}

func (r RecordData) Requirements() ClassroomRequirements {
	return r.requirements
}

func (r *RecordData) SetRequirements(requirements ClassroomRequirements) {
	r.requirements = requirements
}

func (r RecordData) Comment() string {
	return r.comment
}

func (r *RecordData) SetComment(comment string) {
	r.comment = comment
}

func (r RecordData) BeforeWeek1() int {
	return r.beforeWeek1
}

func (r RecordData) BeforeWeek2() int {
	return r.beforeWeek2
}

func (r RecordData) AfterWeek1() int {
	return r.afterWeek1
}

func (r RecordData) AfterWeek2() int {
	return r.afterWeek2
}

// SetWeeklyHours часы в неделю до и после смены расписания (колонки M-P)
func (r *RecordData) SetWeeklyHours(beforeWeek1, beforeWeek2, afterWeek1, afterWeek2 int) {
	r.beforeWeek1, r.beforeWeek2, r.afterWeek1, r.afterWeek2 = beforeWeek1, beforeWeek2, afterWeek1, afterWeek2
}

func (r *RecordData) SetDeletedAt(deletedAt *time.Time) {
	r.deletedAt = copyPtr(deletedAt)
}

// Record строка РНК в учебном году
type Record struct {
	id     uuid.UUID
	yearID uuid.UUID
	RecordData
}

func NewRecord(id uuid.UUID, yearID uuid.UUID, data RecordData) *Record {
	return &Record{id: id, yearID: yearID, RecordData: data}
}

func (r Record) ID() uuid.UUID {
	return r.id
}

func (r *Record) SetID(id uuid.UUID) {
	r.id = id
}

func (r Record) YearID() uuid.UUID {
	return r.yearID
}

// Data текущее состояние записи
func (r Record) Data() RecordData {
	return r.RecordData
}

func (r *Record) SetData(data RecordData) {
	r.RecordData = data
}
