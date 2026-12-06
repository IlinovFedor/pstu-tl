package models

import "testing"

func TestGroupType_StudyForm(t *testing.T) {
	tests := map[GroupType]StudyForm{
		GroupTypeBachelor: StudyFormFullTime, GroupTypeSpecialist: StudyFormFullTime, GroupTypeMaster: StudyFormFullTime,
		GroupTypeBachelorPartTime: StudyFormPartTime, GroupTypeBachelorPartTimeAccelerated: StudyFormPartTime,
		GroupTypeBachelorEvening: StudyFormPartTime, GroupTypeBachelorEveningAccelerated: StudyFormPartTime,
		GroupTypeMasterPartTime: StudyFormPartTime, GroupTypeMasterEvening: StudyFormPartTime,
		GroupTypePostgraduate: StudyFormPostgraduate,
	}
	for gt, want := range tests {
		if got, err := gt.StudyForm(); err != nil || got != want {
			t.Errorf("%d: want %d, got %d %v", gt, want, got, err)
		}
	}
}
