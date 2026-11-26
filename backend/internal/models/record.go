package models

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"
)

// RecordType вид нагрузки, одна колонка часов РНК
type RecordType int

const (
	RecordTypeLecture            RecordType = iota // лекций
	RecordTypePractice                             // практик
	RecordTypeKsr                                  // КСР
	RecordTypeLab                                  // лаборат.
	RecordTypeExam                                 // экзамены
	RecordTypePass                                 // зачеты
	RecordTypeCourseWork                           // КР и КП
	RecordTypeControlWork                          // контр. раб.
	RecordTypeStudyPractice                        // уч. прак.
	RecordTypeThesis                               // ВКР
	RecordTypeGek                                  // ГЭК
	RecordTypeThesisReview                         // рец. ВКР
	RecordTypeResearchWork                         // НКР
	RecordTypeResearchWorkReview                   // рец. НКР
)

// RecordTypes все виды нагрузки в порядке колонок РНК
var RecordTypes = []RecordType{
	RecordTypeLecture, RecordTypePractice, RecordTypeKsr, RecordTypeLab, RecordTypeExam, RecordTypePass,
	RecordTypeCourseWork, RecordTypeControlWork, RecordTypeStudyPractice, RecordTypeThesis, RecordTypeGek,
	RecordTypeThesisReview, RecordTypeResearchWork, RecordTypeResearchWorkReview,
}

var recordTypeNames = map[RecordType]string{
	RecordTypeLecture:            "лекций",
	RecordTypePractice:           "практик",
	RecordTypeKsr:                "кср",
	RecordTypeLab:                "лаборат.",
	RecordTypeExam:               "экзамены",
	RecordTypePass:               "зачеты",
	RecordTypeCourseWork:         "кр и кп",
	RecordTypeControlWork:        "контр. раб.",
	RecordTypeStudyPractice:      "уч. прак.",
	RecordTypeThesis:             "вкр",
	RecordTypeGek:                "гэк",
	RecordTypeThesisReview:       "рец. вкр",
	RecordTypeResearchWork:       "нкр",
	RecordTypeResearchWorkReview: "рец. нкр",
}

// NewRecordType разбирает заголовок колонки часов РНК: регистр и повторные пробелы не важны
func NewRecordType(name string) (RecordType, error) {
	name = strings.Join(strings.Fields(strings.ToLower(name)), " ")
	for t, n := range recordTypeNames {
		if n == name {
			return t, nil
		}
	}
	return 0, ErrUnexpectedRecordType
}

// String заголовок колонки РНК в нижнем регистре
func (r RecordType) String() (string, error) {
	if n, ok := recordTypeNames[r]; ok {
		return n, nil
	}
	return "", ErrUnexpectedRecordType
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

var workTypeNames = map[WorkType]string{
	WorkTypeNone:         "",
	WorkTypeDisciplines:  "Дисциплины (модули)",
	WorkTypeDisciplinesV: "Дисциплины (модули)в",
	WorkTypeP:            "П",
	WorkTypePV:           "Пв",
	WorkTypeMiEN:         "МиЕН",
	WorkTypeMiENV:        "МиЕНв",
	WorkTypePiNIR:        "ПиНИР",
	WorkTypeM:            "М",
	WorkTypeU:            "У",
	WorkTypeResearch:     "Научные исследования",
	WorkTypePractices:    "Практики",
}

// NewWorkTypeFromString разбирает колонку «Тип»: регистр важен, повторные пробелы нет
func NewWorkTypeFromString(s string) (WorkType, error) {
	s = strings.Join(strings.Fields(s), " ")
	for t, n := range workTypeNames {
		if n == s {
			return t, nil
		}
	}
	return 0, ErrUnexpectedWorkType
}

// String значение колонки «Тип» как в РНК
func (w WorkType) String() (string, error) {
	if n, ok := workTypeNames[w]; ok {
		return n, nil
	}
	return "", ErrUnexpectedWorkType
}

// SubgroupType тип подгруппы: 0 - обе, 1 - первая, 2 - вторая
type SubgroupType int

const (
	SubgroupTypeBoth SubgroupType = iota
	SubgroupTypeFirst
	SubgroupTypeSecond
)

// GroupsSubgroups пара группа - номер подгруппы
type GroupsSubgroups struct {
	subgroupId             uuid.UUID
	subgroupSequenceNumber SubgroupType
}

func NewGroupsSubgroups(groupID uuid.UUID, subgroup SubgroupType) GroupsSubgroups {
	return GroupsSubgroups{subgroupId: groupID, subgroupSequenceNumber: subgroup}
}

func (g GroupsSubgroups) GroupID() uuid.UUID {
	return g.subgroupId
}

func (g GroupsSubgroups) Subgroup() SubgroupType {
	return g.subgroupSequenceNumber
}

// Term семестр. Строковое представление совпадает со строкой семестра в РНК
type Term int

const (
	TermFirst Term = iota + 1
	TermSecond
)

// NewTermFromString разбирает строку семестра РНК: `1й семестр`, `2й семестр`
func NewTermFromString(s string) (Term, error) {
	s = strings.Join(strings.Fields(strings.ToLower(s)), " ")
	switch s {
	case "1й семестр":
		return TermFirst, nil
	case "2й семестр":
		return TermSecond, nil
	default:
		return 0, ErrUnexpectedTerm
	}
}

func (t Term) String() string {
	switch t {
	case TermFirst:
		return "1й семестр"
	case TermSecond:
		return "2й семестр"
	default:
		return fmt.Sprintf("Term(%d)", int(t))
	}
}

// BudgetContract пара значений бюджет + контракт (студенты, ставки, почасовые часы)
type BudgetContract struct {
	budget   float64
	contract float64
}

func NewBudgetContract(budget float64, contract float64) BudgetContract {
	return BudgetContract{budget: budget, contract: contract}
}

func (b BudgetContract) Budget() float64 {
	return b.budget
}

func (b BudgetContract) Contract() float64 {
	return b.contract
}

func (b BudgetContract) Total() float64 {
	return b.budget + b.contract
}

func (b BudgetContract) Add(o BudgetContract) BudgetContract {
	return BudgetContract{budget: b.budget + o.budget, contract: b.contract + o.contract}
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
	students    BudgetContract
	hours       map[RecordType]int // только ненулевые
	rates       *BudgetContract    // nil в почасовом фонде и у заочников с рублями
	hourlyHours *BudgetContract    // только «ИГА (почасовой фонд)»
	costRub     *int               // прирост заочников с рублями
}

// NewPlan копирует hours и отбрасывает нулевые часы
func NewPlan(students BudgetContract, hours map[RecordType]int, rates *BudgetContract, hourlyHours *BudgetContract, costRub *int) Plan {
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

func (p Plan) Students() BudgetContract {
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

func (p Plan) Rates() *BudgetContract {
	return copyPtr(p.rates)
}

func (p Plan) HourlyHours() *BudgetContract {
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
		rates:       addOptional(p.rates, o.rates, BudgetContract.Add),
		hourlyHours: addOptional(p.hourlyHours, o.hourlyHours, BudgetContract.Add),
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

// RecordData состояние строки РНК. Целиком хранится в каждом RecordAction
type RecordData struct {
	term         Term
	section      string // подраздел РНК, часть ключа
	disciplineID uuid.UUID
	groups       []GroupsSubgroups // из РНК подгруппа всегда Both
	workType     WorkType
	laborHours   int
	plan         Plan
	deletedAt    *time.Time
}

func NewRecordData(term Term, section string, disciplineID uuid.UUID, groups []GroupsSubgroups, workType WorkType, laborHours int, plan Plan, deletedAt *time.Time) RecordData {
	return RecordData{
		term:         term,
		section:      strings.Join(strings.Fields(section), " "),
		disciplineID: disciplineID,
		groups:       slices.Clone(groups),
		workType:     workType,
		laborHours:   laborHours,
		plan:         plan,
		deletedAt:    copyPtr(deletedAt),
	}
}

func (r RecordData) Term() Term {
	return r.term
}

func (r RecordData) Section() string {
	return r.section
}

func (r RecordData) DisciplineID() uuid.UUID {
	return r.disciplineID
}

func (r RecordData) Groups() []GroupsSubgroups {
	return slices.Clone(r.groups)
}

func (r RecordData) WorkType() WorkType {
	return r.workType
}

func (r RecordData) LaborHours() int {
	return r.laborHours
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

func (r *RecordData) SetDeletedAt(deletedAt *time.Time) {
	r.deletedAt = copyPtr(deletedAt)
}

// RecordKey ключ записи: семестр + подраздел + дисциплина + набор групп + тип + труд.
// Уникален в учебном году среди живых и удалённых записей; год в ключ не входит. Студенты не входят:
// они меняются (прирост, новая версия РНК), а запись остаётся той же
type RecordKey struct {
	term         Term
	section      string // нижний регистр, повторные пробелы схлопнуты
	disciplineID uuid.UUID
	groups       string // отсортированные пары группа/подгруппа без повторов
	workType     WorkType
	laborHours   int
}

// Key ключ записи. Сравнимый, годится ключом map
func (r RecordData) Key() RecordKey {
	parts := make([]string, 0, len(r.groups))
	for _, g := range r.groups {
		parts = append(parts, g.GroupID().String()+"/"+strconv.Itoa(int(g.Subgroup())))
	}
	slices.Sort(parts)
	parts = slices.Compact(parts)
	return RecordKey{
		term:         r.term,
		section:      strings.ToLower(strings.Join(strings.Fields(r.section), " ")),
		disciplineID: r.disciplineID,
		groups:       strings.Join(parts, ","),
		workType:     r.workType,
		laborHours:   r.laborHours,
	}
}

// Record строка РНК в учебном году
type Record struct {
	id       uuid.UUID
	yearName int
	RecordData
}

func NewRecord(id uuid.UUID, yearName int, data RecordData) *Record {
	return &Record{id: id, yearName: yearName, RecordData: data}
}

func (r Record) Id() uuid.UUID {
	return r.id
}

func (r *Record) SetId(id uuid.UUID) {
	r.id = id
}

func (r Record) YearName() int {
	return r.yearName
}

// Data текущее состояние записи
func (r Record) Data() RecordData {
	return r.RecordData
}

func (r *Record) SetData(data RecordData) {
	r.RecordData = data
}

// OperationKind вид операции: всё, что меняет записи или распределение
type OperationKind int

const (
	OperationKindImport      OperationKind = iota // импорт файла
	OperationKindFileDelete                       // удаление файла
	OperationKindFileRestore                      // восстановление файла
	OperationKindEdit                             // правка человеком
	OperationKindBatchEdit                        // массовая правка
	OperationKindRevert                           // откат операции человека
)

// Operation одно изменение. Все его RecordAction и DistributionAction ссылаются на него,
// откат идёт по операции целиком
type Operation struct {
	id                 uuid.UUID // v7, задаёт порядок
	yearName           int
	actorName          string
	kind               OperationKind
	fileID             *uuid.UUID // импорт, удаление и восстановление файла
	revertsOperationID *uuid.UUID // откат, удаление и восстановление файла
}

// NewOperation создаёт операцию; actorName ставит репозиторий при вставке, сервисы передают пустую строку
func NewOperation(id uuid.UUID, yearName int, actorName string, kind OperationKind, fileID *uuid.UUID, revertsOperationID *uuid.UUID) *Operation {
	return &Operation{id: id, yearName: yearName, actorName: actorName, kind: kind, fileID: copyPtr(fileID), revertsOperationID: copyPtr(revertsOperationID)}
}

func (o Operation) Id() uuid.UUID {
	return o.id
}

func (o Operation) YearName() int {
	return o.yearName
}

func (o Operation) ActorName() string {
	return o.actorName
}

func (o Operation) Kind() OperationKind {
	return o.kind
}

func (o Operation) FileID() *uuid.UUID {
	return copyPtr(o.fileID)
}

func (o Operation) RevertsOperationID() *uuid.UUID {
	return copyPtr(o.revertsOperationID)
}

// IsHuman операция человека: её можно откатить через RecordService / DistributionService
func (o Operation) IsHuman() bool {
	return o.kind == OperationKindEdit || o.kind == OperationKindBatchEdit || o.kind == OperationKindRevert
}

// RecordAction изменение записи, состояние после изменения целиком. Append-only.
// revertsActionID задан у действий, которые откатывают другое действие этой же записи
type RecordAction struct {
	id              uuid.UUID
	operationID     uuid.UUID
	recordID        uuid.UUID
	revertsActionID *uuid.UUID
	newData         RecordData
}

func NewRecordAction(id uuid.UUID, operationID uuid.UUID, recordID uuid.UUID, revertsActionID *uuid.UUID, newData RecordData) *RecordAction {
	return &RecordAction{id: id, operationID: operationID, recordID: recordID, revertsActionID: copyPtr(revertsActionID), newData: newData}
}

func (r RecordAction) Id() uuid.UUID {
	return r.id
}

func (r RecordAction) OperationID() uuid.UUID {
	return r.operationID
}

func (r RecordAction) RecordID() uuid.UUID {
	return r.recordID
}

func (r RecordAction) RevertsActionID() *uuid.UUID {
	return copyPtr(r.revertsActionID)
}

func (r RecordAction) NewData() RecordData {
	return r.newData
}
