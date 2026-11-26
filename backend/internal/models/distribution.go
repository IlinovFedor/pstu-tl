package models

import (
	"maps"
	"slices"
	"uuid"
)

// TeacherHours тройка: айди преподавателя - количество часов - является ли доп нагрузкой
type TeacherHours struct {
	teacherId uuid.UUID
	hours     int
	isExtra   bool
}

func NewTeacherHours(teacherID uuid.UUID, hours int, isExtra bool) TeacherHours {
	return TeacherHours{teacherId: teacherID, hours: hours, isExtra: isExtra}
}

func (t TeacherHours) TeacherID() uuid.UUID {
	return t.teacherId
}

func (t TeacherHours) Hours() int {
	return t.hours
}

func (t TeacherHours) IsExtra() bool {
	return t.isExtra
}

func cloneTeachersHours(m map[RecordType][]TeacherHours) map[RecordType][]TeacherHours {
	res := make(map[RecordType][]TeacherHours, len(m))
	for t, hs := range m {
		if len(hs) > 0 {
			res[t] = slices.Clone(hs)
		}
	}
	return res
}

func equalTeachersHours(a, b map[RecordType][]TeacherHours) bool {
	return maps.EqualFunc(cloneTeachersHours(a), cloneTeachersHours(b), slices.Equal[[]TeacherHours])
}

// Distribution распределение часов записи по преподавателям. Пишут только люди:
// импорт, удаление и восстановление файла его не трогают
type Distribution struct {
	recordID      uuid.UUID
	teachersHours map[RecordType][]TeacherHours
	isError       bool
}

// NewDistribution копирует teachersHours и отбрасывает пустые виды
func NewDistribution(recordID uuid.UUID, teachersHours map[RecordType][]TeacherHours, isError bool) *Distribution {
	return &Distribution{recordID: recordID, teachersHours: cloneTeachersHours(teachersHours), isError: isError}
}

func (d Distribution) RecordID() uuid.UUID {
	return d.recordID
}

// TeachersHours копия назначений по видам
func (d Distribution) TeachersHours() map[RecordType][]TeacherHours {
	return cloneTeachersHours(d.teachersHours)
}

// TeachersHoursOf назначения одного вида
func (d Distribution) TeachersHoursOf(t RecordType) []TeacherHours {
	return slices.Clone(d.teachersHours[t])
}

// HoursOf распределённые часы одного вида
func (d Distribution) HoursOf(t RecordType) int {
	var total int
	for _, th := range d.teachersHours[t] {
		total += th.hours
	}
	return total
}

func (d Distribution) IsError() bool {
	return d.isError
}

// Equal точное сравнение распределений, порядок преподавателей внутри вида важен
func (d Distribution) Equal(o Distribution) bool {
	return d.recordID == o.recordID && d.isError == o.isError && equalTeachersHours(d.teachersHours, o.teachersHours)
}

// DistributionAction изменение распределения записи, состояние после изменения целиком. Append-only.
// revertsActionID задан у действий, которые откатывают другое действие этой же записи
type DistributionAction struct {
	id               uuid.UUID
	operationID      uuid.UUID
	recordID         uuid.UUID
	revertsActionID  *uuid.UUID
	newTeachersHours map[RecordType][]TeacherHours
	newIsError       bool
}

func NewDistributionAction(id uuid.UUID, operationID uuid.UUID, recordID uuid.UUID, revertsActionID *uuid.UUID, newTeachersHours map[RecordType][]TeacherHours, newIsError bool) *DistributionAction {
	return &DistributionAction{
		id:               id,
		operationID:      operationID,
		recordID:         recordID,
		revertsActionID:  copyPtr(revertsActionID),
		newTeachersHours: cloneTeachersHours(newTeachersHours),
		newIsError:       newIsError,
	}
}

func (d DistributionAction) Id() uuid.UUID {
	return d.id
}

func (d DistributionAction) OperationID() uuid.UUID {
	return d.operationID
}

func (d DistributionAction) RecordID() uuid.UUID {
	return d.recordID
}

func (d DistributionAction) RevertsActionID() *uuid.UUID {
	return copyPtr(d.revertsActionID)
}

func (d DistributionAction) NewTeachersHours() map[RecordType][]TeacherHours {
	return cloneTeachersHours(d.newTeachersHours)
}

func (d DistributionAction) NewIsError() bool {
	return d.newIsError
}

// NewDistribution состояние распределения после действия
func (d DistributionAction) NewDistribution() Distribution {
	return *NewDistribution(d.recordID, d.newTeachersHours, d.newIsError)
}
