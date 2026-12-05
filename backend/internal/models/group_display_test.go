package models

import (
	"testing"
	"uuid"
)

func TestGroupData_DisplayNameAndCourse(t *testing.T) {
	student, err := NewStudentGroupData(uuid.NewV7(), 2021, GroupTypeBachelor, NewStudentGroupFields(uuid.NewV7(), 1), nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := student.DisplayName("ЭТФ", "АСУ"); got != "ЭТФ АСУ -21-1б" {
		t.Errorf("student display name: %q", got)
	}
	pg := NewPostgraduateGroupData(uuid.NewV7(), 2005, NewPostgraduateGroupFields(uuid.NewV7(), "2.3.5"), nil)
	if got := pg.DisplayName("ИТАС", "ИИС"); got != "ИИС ИТАС 2.3.5 -05" {
		t.Errorf("postgraduate display name: %q", got)
	}
	if got := student.Course(2023); got != 3 {
		t.Errorf("course: %d", got)
	}
}
