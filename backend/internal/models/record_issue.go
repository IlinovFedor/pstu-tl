package models

import "uuid"

// RecordIssue мягкая ошибка записи. Считается при чтении, не хранится и операций не блокирует
type RecordIssue int

const (
	// RecordIssueOverDistributed распределено больше часов записи
	RecordIssueOverDistributed RecordIssue = iota + 1
	// RecordIssueDeletedTeacher часть часов назначена удалённому преподавателю
	RecordIssueDeletedTeacher
	// RecordIssueDeletedRecordWithDistribution запись удалена, а назначения у неё есть
	RecordIssueDeletedRecordWithDistribution
)

// IsComplete запись распределена полностью: распределённые часы равны часам записи
func (r RecordData) IsComplete() bool {
	return r.DistributedHours() == r.hours
}

// Issues мягкие ошибки записи в порядке RecordIssue. teacherDeleted говорит, удалён ли преподаватель.
// Недораспределение ошибкой не считается: его показывает IsComplete
func (r RecordData) Issues(teacherDeleted func(id uuid.UUID) bool) []RecordIssue {
	var issues []RecordIssue
	if r.DistributedHours() > r.hours {
		issues = append(issues, RecordIssueOverDistributed)
	}
	for _, t := range r.teachers {
		if teacherDeleted(t.TeacherID()) {
			issues = append(issues, RecordIssueDeletedTeacher)
			break
		}
	}
	if r.deletedAt != nil && len(r.teachers) > 0 {
		issues = append(issues, RecordIssueDeletedRecordWithDistribution)
	}
	return issues
}
