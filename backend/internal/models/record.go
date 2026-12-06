package models

import (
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

// SubgroupType тип подгруппы: 0 - обе, 1 - первая, 2 - вторая
type SubgroupType int

const (
	SubgroupTypeBoth SubgroupType = iota
	SubgroupTypeFirst
	SubgroupTypeSecond
)

// Term семестр
type Term int

const (
	TermFirst Term = iota + 1
	TermSecond
)

func copyPtr[T any](p *T) *T {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// TeacherHours назначение преподавателя на часы записи (колонки преподавателей шахматки)
type TeacherHours struct {
	teacherID uuid.UUID
	hours     int
	isExtra   bool // доп. нагрузка; только в сервисе, в шахматке нет
}

func NewTeacherHours(teacherID uuid.UUID, hours int, isExtra bool) TeacherHours {
	return TeacherHours{teacherID: teacherID, hours: hours, isExtra: isExtra}
}

func (t TeacherHours) TeacherID() uuid.UUID {
	return t.teacherID
}

func (t TeacherHours) Hours() int {
	return t.hours
}

func (t TeacherHours) IsExtra() bool {
	return t.isExtra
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

// RecordData состояние строки шахматки
type RecordData struct {
	term         Term
	disciplineID uuid.UUID
	groups       []uuid.UUID           // группы записи, по возрастанию id без повторов
	subgroup     SubgroupType          // подгруппа, одна на все группы записи (колонка «Подгруппа» шахматки)
	students     int                   // кол. студ.
	recordType   RecordType            // вид занятий
	hours        int                   // кол-во часов
	stream       *int                  // № потока
	classroomID  *uuid.UUID            // аудитория
	requirements ClassroomRequirements // требования к аудитории
	comment      string                // комментарий
	beforeWeek1  int                   // часов в 1-ю неделю до смены расписания
	beforeWeek2  int                   // часов во 2-ю неделю до смены расписания
	afterWeek1   int                   // часов в 1-ю неделю после смены расписания
	afterWeek2   int                   // часов во 2-ю неделю после смены расписания
	teachers     []TeacherHours        // назначения преподавателей, по (teacherID, isExtra)
	// пользователь вручную отметил запись (например, ошибка в данных УМУ); только в сервисе, в шахматке нет
	flagged   bool
	deletedAt *time.Time
}

func NewRecordData(term Term, disciplineID uuid.UUID, groups []uuid.UUID, subgroup SubgroupType, students int, recordType RecordType, hours int, deletedAt *time.Time) RecordData {
	return RecordData{
		term:         term,
		disciplineID: disciplineID,
		groups:       sortedGroups(groups),
		subgroup:     subgroup,
		students:     students,
		recordType:   recordType,
		hours:        hours,
		deletedAt:    copyPtr(deletedAt),
	}
}

func (r RecordData) Term() Term {
	return r.term
}

func (r RecordData) DisciplineID() uuid.UUID {
	return r.disciplineID
}

// Groups копия групп записи по возрастанию id
func (r RecordData) Groups() []uuid.UUID {
	return slices.Clone(r.groups)
}

func (r RecordData) Subgroup() SubgroupType {
	return r.subgroup
}

func (r RecordData) Students() int {
	return r.students
}

func (r RecordData) RecordType() RecordType {
	return r.recordType
}

func (r RecordData) Hours() int {
	return r.hours
}

func (r RecordData) DeletedAt() *time.Time {
	return copyPtr(r.deletedAt)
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

// Teachers копия назначений преподавателей
func (r RecordData) Teachers() []TeacherHours {
	return slices.Clone(r.teachers)
}

func (r *RecordData) SetTeachers(teachers []TeacherHours) {
	r.teachers = slices.Clone(teachers)
	slices.SortFunc(r.teachers, func(a, b TeacherHours) int {
		if c := a.teacherID.Compare(b.teacherID); c != 0 {
			return c
		}
		switch {
		case a.isExtra == b.isExtra:
			return 0
		case !a.isExtra:
			return -1
		}
		return 1
	})
}

// sortedGroups копия groups по возрастанию без повторов: порядок групп не значим
func sortedGroups(groups []uuid.UUID) []uuid.UUID {
	res := slices.Clone(groups)
	slices.SortFunc(res, uuid.UUID.Compare)
	return slices.Compact(res)
}

// DistributedHours распределённые часы - сумма часов всех назначений, включая доп. нагрузку
// (колонка «Сумма часов» шахматки)
func (r RecordData) DistributedHours() int {
	var total int
	for _, t := range r.teachers {
		total += t.hours
	}
	return total
}

// HasTeacher у записи есть назначение преподавателя id
func (r RecordData) HasTeacher(id uuid.UUID) bool {
	return slices.ContainsFunc(r.teachers, func(t TeacherHours) bool { return t.teacherID == id })
}

// ShownInYear запись попадает в выборки года (дисциплины года, записи дисциплины): живая или удалённая
// с распределением (это мягкая ошибка, её не прячем); с showDeleted - и удалённая без распределения
func (r RecordData) ShownInYear(showDeleted bool) bool {
	return showDeleted || r.deletedAt == nil || len(r.teachers) > 0
}

func (r RecordData) IsFlagged() bool {
	return r.flagged
}

func (r *RecordData) SetFlagged(flagged bool) {
	r.flagged = flagged
}

func (r *RecordData) SetDeletedAt(deletedAt *time.Time) {
	r.deletedAt = copyPtr(deletedAt)
}

// Record строка шахматки в учебном году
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

// SamePlan равны ли поля плана - всё, что приходит из шахматки: семестр, дисциплина, группы, подгруппа,
// студенты, вид, часы, поток, аудитория, требования, комментарий, часы по неделям. Назначения, пометка
// и удаление не сравниваются
func (r RecordData) SamePlan(o RecordData) bool {
	return r.term == o.term && r.disciplineID == o.disciplineID && slices.Equal(r.groups, o.groups) &&
		r.subgroup == o.subgroup && r.students == o.students && r.recordType == o.recordType &&
		r.hours == o.hours && equalPtr(r.stream, o.stream) && equalPtr(r.classroomID, o.classroomID) &&
		r.requirements == o.requirements && r.comment == o.comment &&
		r.beforeWeek1 == o.beforeWeek1 && r.beforeWeek2 == o.beforeWeek2 &&
		r.afterWeek1 == o.afterWeek1 && r.afterWeek2 == o.afterWeek2
}

// Equal равны ли состояния целиком
func (r RecordData) Equal(o RecordData) bool {
	sameDeleted := (r.deletedAt == nil) == (o.deletedAt == nil) && (r.deletedAt == nil || r.deletedAt.Equal(*o.deletedAt))
	return r.SamePlan(o) && slices.Equal(r.teachers, o.teachers) && r.flagged == o.flagged && sameDeleted
}

func equalPtr[T comparable](a, b *T) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}
