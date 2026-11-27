package models

import (
	"strings"
	"time"
	"uuid"
)

type TeacherJob int

const (
	TeacherJobAssistant TeacherJob = iota
	TeacherJobAssociateProfessor
	TeacherJobDepartmentHead
	TeacherJovProfessor
	TeacherJobSeniorLecturer
)

type TeacherWage float32

const (
	WageQuarter TeacherWage = 0.25
	WageHalf    TeacherWage = 0.5
	WageFull    TeacherWage = 1.0
)

type Teacher struct {
	id        uuid.UUID
	name      string
	job       TeacherJob
	wage      TeacherWage
	deletedAt *time.Time
}

func NewTeacher(id uuid.UUID, name string, job TeacherJob, wage TeacherWage, deletedAt *time.Time) *Teacher {
	name = strings.ToLower(name)
	return &Teacher{id: id, name: strings.TrimSpace(name), job: job, wage: wage, deletedAt: deletedAt}
}

func (t *Teacher) DeletedAt() *time.Time {
	return t.deletedAt
}

func (t *Teacher) SetDeletedAt(deletedAt *time.Time) {
	t.deletedAt = deletedAt
}

func (t *Teacher) SetName(name string) {
	name = strings.ToLower(name)
	t.name = strings.TrimSpace(name)
}

func (t *Teacher) SetJob(job TeacherJob) {
	t.job = job
}

func (t *Teacher) SetWage(wage TeacherWage) {
	t.wage = wage
}

func (t Teacher) Id() uuid.UUID {
	return t.id
}

func (t Teacher) Name() string {
	return t.name
}

func (t Teacher) Job() TeacherJob {
	return t.job
}

func (t Teacher) Wage() TeacherWage {
	return t.wage
}

// TeacherAction модель изменения преподавателя: состояние после изменения целиком. Получается только
// из репозитория, append-only
type TeacherAction struct {
	id              uuid.UUID
	operationID     uuid.UUID
	revertsActionID *uuid.UUID
	teacherID       uuid.UUID
	newName         string
	newJob          TeacherJob
	newWage         TeacherWage
	newDeletedAt    *time.Time
}

func NewTeacherAction(id uuid.UUID, operationID uuid.UUID, revertsActionID *uuid.UUID, teacherID uuid.UUID, newName string, newJob TeacherJob, newWage TeacherWage, newDeletedAt *time.Time) *TeacherAction {
	return &TeacherAction{id: id, operationID: operationID, revertsActionID: revertsActionID, teacherID: teacherID, newName: newName, newJob: newJob, newWage: newWage, newDeletedAt: newDeletedAt}
}

func (t TeacherAction) NewDeletedAt() *time.Time {
	return t.newDeletedAt
}

func (t TeacherAction) NewWage() TeacherWage {
	return t.newWage
}

func (t TeacherAction) NewJob() TeacherJob {
	return t.newJob
}

func (t TeacherAction) NewName() string {
	return t.newName
}

func (t TeacherAction) TeacherID() uuid.UUID {
	return t.teacherID
}

func (t TeacherAction) RevertsActionID() *uuid.UUID {
	return t.revertsActionID
}

func (t TeacherAction) OperationID() uuid.UUID {
	return t.operationID
}

func (t TeacherAction) Id() uuid.UUID {
	return t.id
}

// NewTeacher состояние после изменения
func (t TeacherAction) NewTeacher() Teacher {
	return Teacher{id: t.teacherID, name: t.newName, job: t.newJob, wage: t.newWage, deletedAt: t.newDeletedAt}
}
