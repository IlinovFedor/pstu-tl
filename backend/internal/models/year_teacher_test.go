package models

import (
	"errors"
	"testing"
	"uuid"
)

func TestYearTeacherDefaults(t *testing.T) {
	ptr := func(w TeacherWage) *TeacherWage { return &w }
	job := func(j Job) *Job { return &j }
	half := ptr(0.5)
	professor := NewYearTeacherData(uuid.New(), uuid.New(), JobProfessor, half, nil)
	dispatcher := NewYearTeacherData(uuid.New(), uuid.New(), JobDispatcher, nil, nil)
	tests := map[string]struct {
		job     *Job
		wage    *TeacherWage
		latest  *YearTeacherData
		wantJob Job
		want    *TeacherWage
	}{
		"given":                       {job(JobAssistant), ptr(0.25), &professor, JobAssistant, ptr(0.25)},
		"from latest":                 {nil, nil, &professor, JobProfessor, half},
		"job given, wage from latest": {job(JobDean), nil, &professor, JobDean, half},
		"no rows, default wage":       {job(JobAssistant), nil, nil, JobAssistant, ptr(DefaultWage)},
		"latest dispatcher":           {job(JobAssistant), nil, &dispatcher, JobAssistant, ptr(DefaultWage)},
		"dispatcher has no wage":      {job(JobDispatcher), nil, &professor, JobDispatcher, nil},
		"dispatcher from latest":      {nil, nil, &dispatcher, JobDispatcher, nil},
	}
	for name, tt := range tests {
		j, w, err := YearTeacherDefaults(tt.job, tt.wage, tt.latest)
		if err != nil || j != tt.wantJob || (w == nil) != (tt.want == nil) || w != nil && *w != *tt.want {
			t.Errorf("%s: got %v %v %v", name, j, w, err)
		}
	}
	if _, _, err := YearTeacherDefaults(nil, nil, nil); !errors.Is(err, ErrJobRequired) {
		t.Errorf("no job and no rows: %v", err)
	}
}

func TestYearTeacherData_Validate(t *testing.T) {
	w := func(v TeacherWage) *TeacherWage { return &v }
	ok := []YearTeacherData{
		NewYearTeacherData(uuid.New(), uuid.New(), JobAssistant, w(0), nil),
		NewYearTeacherData(uuid.New(), uuid.New(), JobDean, w(0.41), nil),
		NewYearTeacherData(uuid.New(), uuid.New(), JobDispatcher, nil, nil),
	}
	bad := []YearTeacherData{
		NewYearTeacherData(uuid.New(), uuid.New(), 0, nil, nil),
		NewYearTeacherData(uuid.New(), uuid.New(), JobAssistant, nil, nil),
		NewYearTeacherData(uuid.New(), uuid.New(), JobDispatcher, w(1), nil),
		NewYearTeacherData(uuid.New(), uuid.New(), JobAssistant, w(-0.5), nil),
	}
	for _, d := range ok {
		if err := d.Validate(); err != nil {
			t.Errorf("%+v: %v", d, err)
		}
	}
	for _, d := range bad {
		if err := d.Validate(); !errors.Is(err, ErrBadRequest) {
			t.Errorf("%+v: want bad request, got %v", d, err)
		}
	}
}
