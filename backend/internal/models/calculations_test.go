package models

import (
	"testing"
	"time"
	"uuid"
)

func TestRecordStudyForm(t *testing.T) {
	cases := []struct {
		types []GroupType
		want  StudyForm
	}{
		{[]GroupType{GroupTypeBachelorPartTime, GroupTypeMasterPartTime}, StudyFormPartTime},
		{[]GroupType{GroupTypePostgraduate}, StudyFormPostgraduate},
		{[]GroupType{GroupTypeBachelorPartTime, GroupTypePostgraduate}, StudyFormFullTime},
		{nil, StudyFormFullTime},
	}
	for _, c := range cases {
		got, err := RecordStudyForm(c.types)
		if err != nil || got != c.want {
			t.Fatalf("%v: got %v, %v", c.types, got, err)
		}
	}
}

func TestTeacherCalculation(t *testing.T) {
	teacher := uuid.New()
	wage := TeacherWage(1.5)
	year := NewYearData(2024, 800, 10, 20, 30, 35, nil)
	staff := NewYearTeacherData(uuid.New(), teacher, JobAssociateProfessor, &wage, nil)
	rec := func(term Term, hours int, extra bool, deletedAt *time.Time) RecordData {
		d := NewRecordData(term, uuid.New(), nil, 0, 0, RecordTypeLecture, 100, deletedAt)
		d.SetTeachers([]TeacherHours{NewTeacherHours(teacher, hours, extra)})
		return d
	}
	now := time.Now()
	c := TeacherCalculation(year, staff, []LoadRecord{
		{rec(TermFirst, 500, false, &now), StudyFormFullTime},
		{rec(TermFirst, 100, false, nil), StudyFormFullTime},
		{rec(TermSecond, 50, true, nil), StudyFormPostgraduate},
		{rec(TermSecond, 7, true, nil), StudyFormPartTime},
	})
	want := Calculation{
		FullTimeHoursTerm1: 100, PostgraduateHoursTerm2: 50, ExtraHoursTerm2: 50,
		CalculatedWage: 100.0 / 800, ExtraWage: 50.0 / 800, PartTimeHoursTerm2: 7, PartTimeCostYearly: 7 * 20,
		WageDiffHours: 100 - 1200,
	}
	if c != want {
		t.Fatalf("got %+v, want %+v", c, want)
	}
}
