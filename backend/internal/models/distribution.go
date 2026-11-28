package models

import (
	"maps"
	"slices"
	"uuid"
)

// TeacherHours тройка: айди преподавателя - количество часов - является ли доп нагрузкой
type TeacherHours struct {
	teacherID uuid.UUID
	hours     int
	isExtra   bool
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

// DistributionData распределение часов записи по преподавателям. Пишут только люди:
// импорт, удаление и восстановление файла его не трогают
type DistributionData struct {
	teachersHours map[RecordType][]TeacherHours
	// пользователь вручную отметил запись (например, ошибка в данных УМУ). Хранится в распределении,
	// потому что его пишут только люди и оно переживает переимпорт
	flagged bool
}

// NewDistributionData копирует teachersHours и отбрасывает пустые виды
func NewDistributionData(teachersHours map[RecordType][]TeacherHours, flagged bool) DistributionData {
	return DistributionData{teachersHours: cloneTeachersHours(teachersHours), flagged: flagged}
}

// TeachersHours копия назначений по видам
func (d DistributionData) TeachersHours() map[RecordType][]TeacherHours {
	return cloneTeachersHours(d.teachersHours)
}

// TeachersHoursOf назначения одного вида
func (d DistributionData) TeachersHoursOf(t RecordType) []TeacherHours {
	return slices.Clone(d.teachersHours[t])
}

// HoursOf распределённые часы одного вида
func (d DistributionData) HoursOf(t RecordType) int {
	var total int
	for _, th := range d.teachersHours[t] {
		total += th.hours
	}
	return total
}

func (d DistributionData) IsFlagged() bool {
	return d.flagged
}

// Equal точное сравнение распределений, порядок преподавателей внутри вида важен
func (d DistributionData) Equal(o DistributionData) bool {
	return d.flagged == o.flagged && equalTeachersHours(d.teachersHours, o.teachersHours)
}

// Distribution распределение одной записи. Ключ - recordID; пока его не правили, оно пустое
type Distribution struct {
	recordID uuid.UUID
	DistributionData
}

func NewDistribution(recordID uuid.UUID, data DistributionData) *Distribution {
	return &Distribution{recordID: recordID, DistributionData: data}
}

func (d Distribution) RecordID() uuid.UUID {
	return d.recordID
}

func (d Distribution) Data() DistributionData {
	return d.DistributionData
}
