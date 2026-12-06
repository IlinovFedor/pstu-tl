package models

import (
	"slices"
	"uuid"
)

// RecordIssue мягкая ошибка записи. Считается при чтении, не хранится и операций не блокирует
type RecordIssue int

const (
	// RecordIssueOverDistributed распределено больше часов записи
	RecordIssueOverDistributed RecordIssue = iota + 1
	// RecordIssueDeletedDiscipline дисциплина записи удалена из справочника
	RecordIssueDeletedDiscipline
	// RecordIssueDeletedGroup хотя бы одна группа записи удалена из справочника
	RecordIssueDeletedGroup
	// RecordIssueDeletedClassroom аудитория записи удалена из справочника
	RecordIssueDeletedClassroom
	// RecordIssueDeletedTeacher часть часов назначена удалённому пользователю
	RecordIssueDeletedTeacher
	// RecordIssueDeletedYearTeacher часть часов назначена человеку, удалённому из состава года
	RecordIssueDeletedYearTeacher
	// RecordIssueDeletedRecordWithDistribution запись удалена, а назначения у неё есть
	RecordIssueDeletedRecordWithDistribution
)

// DeletedIDs множество id удалённых сущностей. Id - UUID, так что одного множества хватает на сущности разных доменов
type DeletedIDs map[uuid.UUID]bool

// IsComplete запись распределена полностью: распределённые часы равны часам записи
func (r RecordData) IsComplete() bool {
	return r.DistributedHours() == r.hours
}

// Issues мягкие ошибки записи в порядке RecordIssue. deletedEntities - удалённые дисциплины, группы, аудитории
// и пользователи (RecordIssueDeleted{Discipline,Group,Classroom,Teacher}); deletedYearTeachers - пользователи,
// чья строка состава года записи удалена (RecordIssueDeletedYearTeacher).
// Ссылки на удалённое проверяются только у живой записи и в любом году: так видно, что изменилось
// в справочниках. Недораспределение ошибкой не считается: его показывает IsComplete
func (r RecordData) Issues(deletedEntities, deletedYearTeachers DeletedIDs) []RecordIssue {
	var issues []RecordIssue
	if r.DistributedHours() > r.hours {
		issues = append(issues, RecordIssueOverDistributed)
	}
	if r.deletedAt != nil {
		if len(r.teachers) > 0 {
			issues = append(issues, RecordIssueDeletedRecordWithDistribution)
		}
		return issues
	}
	if deletedEntities[r.disciplineID] {
		issues = append(issues, RecordIssueDeletedDiscipline)
	}
	if slices.ContainsFunc(r.groups, func(id uuid.UUID) bool { return deletedEntities[id] }) {
		issues = append(issues, RecordIssueDeletedGroup)
	}
	if r.classroomID != nil && deletedEntities[*r.classroomID] {
		issues = append(issues, RecordIssueDeletedClassroom)
	}
	if slices.ContainsFunc(r.teachers, func(t TeacherHours) bool { return deletedEntities[t.teacherID] }) {
		issues = append(issues, RecordIssueDeletedTeacher)
	}
	if slices.ContainsFunc(r.teachers, func(t TeacherHours) bool { return deletedYearTeachers[t.teacherID] }) {
		issues = append(issues, RecordIssueDeletedYearTeacher)
	}
	return issues
}
