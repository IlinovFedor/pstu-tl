package models

import (
	"slices"
	"testing"
	"time"
	"uuid"
)

func TestRecordData_Issues(t *testing.T) {
	alive, deleted, removed := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	discipline, group, classroom := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	now := time.Now()
	record := func(hours int, deletedAt *time.Time, teachers ...TeacherHours) RecordData {
		r := NewRecordData(TermFirst, uuid.NewV7(), nil, SubgroupTypeBoth, 10, RecordTypeLecture, hours, deletedAt)
		r.SetTeachers(teachers)
		return r
	}
	// refs запись со ссылками на дисциплину, группу и аудиторию, удалённые в refsDeleted
	refs := func(deletedAt *time.Time, teachers ...TeacherHours) RecordData {
		r := NewRecordData(TermFirst, discipline, []uuid.UUID{uuid.NewV7(), group}, SubgroupTypeBoth, 10, RecordTypeLecture, 10, deletedAt)
		r.SetClassroomID(&classroom)
		r.SetTeachers(teachers)
		return r
	}
	tests := map[string]struct {
		record   RecordData
		issues   []RecordIssue
		complete bool
	}{
		"empty":           {record(10, nil), nil, false},
		"complete":        {record(10, nil, NewTeacherHours(alive, 10, false)), nil, true},
		"under":           {record(10, nil, NewTeacherHours(alive, 4, false)), nil, false},
		"over with extra": {record(10, nil, NewTeacherHours(alive, 10, false), NewTeacherHours(alive, 1, true)), []RecordIssue{RecordIssueOverDistributed}, false},
		"deleted teacher": {record(10, nil, NewTeacherHours(deleted, 10, false)), []RecordIssue{RecordIssueDeletedTeacher}, true},
		"removed teacher": {record(10, nil, NewTeacherHours(removed, 10, false)), []RecordIssue{RecordIssueDeletedYearTeacher}, true},
		"deleted and removed": {record(10, nil, NewTeacherHours(deleted, 5, false), NewTeacherHours(removed, 5, false)),
			[]RecordIssue{RecordIssueDeletedTeacher, RecordIssueDeletedYearTeacher}, true},
		"deleted record":   {record(10, &now, NewTeacherHours(alive, 10, false)), []RecordIssue{RecordIssueDeletedRecordWithDistribution}, true},
		"deleted no hours": {record(10, &now), nil, false},
		// у удалённой записи ссылки не проверяются
		"deleted record, deleted refs": {record(5, &now, NewTeacherHours(deleted, 10, false), NewTeacherHours(removed, 1, false)),
			[]RecordIssue{RecordIssueOverDistributed, RecordIssueDeletedRecordWithDistribution}, false},
		"deleted refs": {refs(nil, NewTeacherHours(deleted, 10, false)),
			[]RecordIssue{RecordIssueDeletedDiscipline, RecordIssueDeletedGroup, RecordIssueDeletedClassroom, RecordIssueDeletedTeacher}, true},
		"deleted refs, deleted record": {refs(&now), nil, false},
	}
	isDeleted := DeletedIDs{deleted: true, discipline: true, group: true, classroom: true}
	for name, tt := range tests {
		if got := tt.record.Issues(isDeleted, DeletedIDs{removed: true}); !slices.Equal(got, tt.issues) {
			t.Errorf("%s: issues %v, want %v", name, got, tt.issues)
		}
		if got := tt.record.IsComplete(); got != tt.complete {
			t.Errorf("%s: complete %v, want %v", name, got, tt.complete)
		}
	}
}
