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
	// RecordIssueDeletedYearTeacher часть часов назначена человеку, убранному из состава года
	RecordIssueDeletedYearTeacher
	// RecordIssueDeletedRecordWithDistribution запись удалена, а назначения у неё есть
	RecordIssueDeletedRecordWithDistribution
)

// DeletedIDs id удалённых сущностей справочников. Id - UUID, так что одного множества хватает на все справочники
type DeletedIDs map[uuid.UUID]bool

// IsComplete запись распределена полностью: распределённые часы равны часам записи
func (r RecordData) IsComplete() bool {
	return r.DistributedHours() == r.hours
}

// Issues мягкие ошибки записи в порядке RecordIssue; deleted - удалённые сущности справочников и удалённые
// пользователи, removed - пользователи, убранные из состава года записи.
// Ссылки на удалённое проверяются только у живой записи и в любом году: так видно, что изменилось
// в справочниках. Недораспределение ошибкой не считается: его показывает IsComplete
func (r RecordData) Issues(deleted, removed DeletedIDs) []RecordIssue {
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
	if deleted[r.disciplineID] {
		issues = append(issues, RecordIssueDeletedDiscipline)
	}
	if slices.ContainsFunc(r.groups, func(id uuid.UUID) bool { return deleted[id] }) {
		issues = append(issues, RecordIssueDeletedGroup)
	}
	if r.classroomID != nil && deleted[*r.classroomID] {
		issues = append(issues, RecordIssueDeletedClassroom)
	}
	if slices.ContainsFunc(r.teachers, func(t TeacherHours) bool { return deleted[t.teacherID] }) {
		issues = append(issues, RecordIssueDeletedTeacher)
	}
	if slices.ContainsFunc(r.teachers, func(t TeacherHours) bool { return removed[t.teacherID] }) {
		issues = append(issues, RecordIssueDeletedYearTeacher)
	}
	return issues
}
