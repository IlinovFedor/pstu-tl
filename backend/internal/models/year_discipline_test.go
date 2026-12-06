package models

import (
	"maps"
	"reflect"
	"testing"
	"time"
	"uuid"
)

func TestYearDisciplines(t *testing.T) {
	now := time.Now()
	live, gone := uuid.New(), uuid.New()
	math, physics, chemistry, history := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	rec := func(discipline uuid.UUID, recordType RecordType, hours int, deletedAt *time.Time, flagged bool, teachers ...TeacherHours) Record {
		d := NewRecordData(TermFirst, discipline, nil, 0, 0, recordType, hours, deletedAt)
		d.SetTeachers(teachers)
		d.SetFlagged(flagged)
		return *NewRecord(uuid.New(), uuid.New(), d)
	}
	records := []Record{
		// Математика: живая распределённая, удалённая без распределения с пометкой (скрыта - пометка не в счёт)
		rec(math, RecordTypeLecture, 10, nil, false, NewTeacherHours(live, 10, false)),
		rec(math, RecordTypeLab, 5, &now, true),
		// Физика: недораспределённая живая с пометкой, удалённая с распределением (ошибка, часы не в счёт)
		rec(physics, RecordTypeLecture, 8, nil, true, NewTeacherHours(live, 3, false), NewTeacherHours(live, 1, true)),
		rec(physics, RecordTypePractice, 4, &now, false, NewTeacherHours(gone, 4, false)),
		// Химия: назначение удалённому преподавателю - ошибка
		rec(chemistry, RecordTypeLecture, 2, nil, false, NewTeacherHours(gone, 2, false)),
		// История: только удалённая без распределения - видна лишь с showDeleted
		rec(history, RecordTypeLecture, 6, &now, false),
	}
	deleted := DeletedIDs{gone: true}

	want := []YearDiscipline{
		{DisciplineID: math, PlanHours: 10, DistributedHours: 10, IsComplete: true, HasDeleted: true, TeacherIDs: []uuid.UUID{live}},
		{DisciplineID: physics, PlanHours: 8, DistributedHours: 4, HasErrors: true, HasDeleted: true, HasFlagged: true, TeacherIDs: []uuid.UUID{live}},
		{DisciplineID: chemistry, PlanHours: 2, DistributedHours: 2, IsComplete: true, HasErrors: true, TeacherIDs: []uuid.UUID{gone}},
	}
	same := func(name string, got, want []YearDiscipline) {
		t.Helper()
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s:\n got %+v\nwant %+v", name, got, want)
		}
	}
	same("default", YearDisciplines(records, deleted, nil, false), want)
	same("showDeleted", YearDisciplines(records, deleted, nil, true),
		append(want, YearDiscipline{DisciplineID: history, IsComplete: true, HasDeleted: true}))

	plan, distributed := DisciplineHours(records, physics)
	if !maps.Equal(plan, map[RecordType]int{RecordTypeLecture: 8}) || !maps.Equal(distributed, map[RecordType]int{RecordTypeLecture: 4}) {
		t.Fatalf("hours: plan %v, distributed %v", plan, distributed)
	}
}

func TestYearTeachersSummary(t *testing.T) {
	now := time.Now()
	year := NewYearData(2024, 100, 1, 2, 3, 0, nil)
	wage := TeacherWage(1)
	yearID := uuid.New()
	member := func(job Job, deletedAt *time.Time) YearTeacher {
		var w *TeacherWage
		if job.IsTeacher() {
			w = &wage
		}
		return *NewYearTeacher(uuid.New(), NewYearTeacherData(yearID, uuid.New(), job, w, deletedAt))
	}
	assistant, senior, professor := member(JobAssistant, nil), member(JobSeniorLecturer, nil), member(JobProfessor, nil)
	idle := member(JobAssociateProfessor, &now)
	dispatcher := member(JobDispatcher, nil)
	// удалённый пользователь без часов в ведомость не попадает, даже если строка состава живая
	fired := member(JobProfessor, nil)
	rec := func(hours int, teachers ...TeacherHours) LoadRecord {
		d := NewRecordData(TermFirst, uuid.New(), nil, 0, 0, RecordTypeLecture, hours, nil)
		d.SetTeachers(teachers)
		return LoadRecord{Data: d, Form: StudyFormFullTime}
	}
	records := []LoadRecord{
		rec(10, NewTeacherHours(assistant.UserID(), 10, false)),
		rec(30, NewTeacherHours(senior.UserID(), 20, false)),
		rec(5, NewTeacherHours(professor.UserID(), 5, false)),
	}
	s := YearTeachersSummary(year, []YearTeacher{assistant, senior, professor, idle, dispatcher, fired},
		DeletedIDs{fired.UserID(): true}, records)
	if len(s.Rows) != 3 || s.Rows[0].Teacher.ID() != assistant.ID() || s.Rows[2].Teacher.ID() != professor.ID() {
		t.Fatalf("rows: %+v", s.Rows)
	}
	if s.Tiers[1].FullTimeHoursTerm1 != 30 || s.Tiers[2] != (Calculation{}) || s.Tiers[3].FullTimeHoursTerm1 != 5 {
		t.Fatalf("tiers: %+v", s.Tiers)
	}
	if s.Overall.FullTimeHoursTerm1 != 35 || s.Undistributed.FullTimeHoursTerm1 != 10 {
		t.Fatalf("overall %+v, undistributed %+v", s.Overall, s.Undistributed)
	}
}
