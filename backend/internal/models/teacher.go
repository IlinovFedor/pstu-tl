package models

import (
	"time"
	"uuid"
)

type TeacherJob int

const (
	TeacherJobAssistant TeacherJob = iota
	TeacherJobAssociateProfessor
	TeacherJobDepartmentHead
	TeacherJobProfessor
	TeacherJobSeniorLecturer
	TeacherJobDean
)

type TeacherWage float32

const (
	WageQuarter TeacherWage = 0.25
	WageHalf    TeacherWage = 0.5
	WageFull    TeacherWage = 1.0
)

// TeacherData состояние преподавателя
type TeacherData struct {
	name         string
	departmentID uuid.UUID
	job          TeacherJob
	wage         TeacherWage
	deletedAt    *time.Time
}

func NewTeacherData(name string, departmentID uuid.UUID, job TeacherJob, wage TeacherWage, deletedAt *time.Time) TeacherData {
	return TeacherData{name: normalizeName(name), departmentID: departmentID, job: job, wage: wage, deletedAt: copyPtr(deletedAt)}
}

func (t TeacherData) Name() string {
	return t.name
}

func (t *TeacherData) SetName(name string) {
	t.name = normalizeName(name)
}

func (t TeacherData) DepartmentID() uuid.UUID {
	return t.departmentID
}

func (t *TeacherData) SetDepartmentID(departmentID uuid.UUID) {
	t.departmentID = departmentID
}

func (t TeacherData) Job() TeacherJob {
	return t.job
}

func (t *TeacherData) SetJob(job TeacherJob) {
	t.job = job
}

func (t TeacherData) Wage() TeacherWage {
	return t.wage
}

func (t *TeacherData) SetWage(wage TeacherWage) {
	t.wage = wage
}

func (t TeacherData) DeletedAt() *time.Time {
	return copyPtr(t.deletedAt)
}

func (t *TeacherData) SetDeletedAt(deletedAt *time.Time) {
	t.deletedAt = copyPtr(deletedAt)
}

type Teacher struct {
	id uuid.UUID
	TeacherData
}

func NewTeacher(id uuid.UUID, data TeacherData) *Teacher {
	return &Teacher{id: id, TeacherData: data}
}

func (t Teacher) ID() uuid.UUID {
	return t.id
}

func (t Teacher) Data() TeacherData {
	return t.TeacherData
}

func (t *Teacher) SetData(data TeacherData) {
	t.TeacherData = data
}
