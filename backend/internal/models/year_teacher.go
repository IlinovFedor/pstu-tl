package models

import (
	"fmt"
	"math"
	"time"
	"uuid"
)

// Job должность человека в учебном году или диспетчер года. Преподаватель - должность (IsTeacher):
// только у преподавателей бывают часы в записях
type Job int

// Нулевое значение - не должность: незаполненная должность не проходит Validate
const (
	JobDispatcher Job = iota + 1 // диспетчер расписания; ставки нет, часов не бывает
	JobAssistant
	JobAssociateProfessor
	JobDepartmentHead
	JobProfessor
	JobSeniorLecturer
	JobDean
)

func (j Job) IsValid() bool {
	return j >= JobDispatcher && j <= JobDean
}

// IsTeacher должность преподавателя (не диспетчер)
func (j Job) IsTeacher() bool {
	return j.IsValid() && j != JobDispatcher
}

// TeacherWage доля ставки преподавателя, не меньше 0
type TeacherWage float32

// DefaultWage ставка нового в составе человека, у которого нет строк в других годах
const DefaultWage TeacherWage = 1

func (w TeacherWage) IsValid() bool {
	f := float64(w)
	return f >= 0 && !math.IsInf(f, 0) && !math.IsNaN(f)
}

// YearTeacherData состояние строки состава года, которое попадает в лог. Год и пользователь не меняются
type YearTeacherData struct {
	yearID    uuid.UUID
	userID    uuid.UUID
	job       Job
	wage      *TeacherWage // только у преподавателей
	deletedAt *time.Time   // удалён из состава года; назначения в записях остаются
}

func NewYearTeacherData(yearID, userID uuid.UUID, job Job, wage *TeacherWage, deletedAt *time.Time) YearTeacherData {
	return YearTeacherData{yearID: yearID, userID: userID, job: job, wage: copyPtr(wage), deletedAt: copyPtr(deletedAt)}
}

// Validate проверяет должность и ставку: ставка есть ровно у преподавателей и не отрицательна.
// Ошибка - ErrBadRequest
func (y YearTeacherData) Validate() error {
	switch {
	case !y.job.IsValid():
		return fmt.Errorf("%w: unknown job %d", ErrBadRequest, y.job)
	case y.job.IsTeacher() && y.wage == nil:
		return fmt.Errorf("%w: wage is required for a teacher", ErrBadRequest)
	case !y.job.IsTeacher() && y.wage != nil:
		return fmt.Errorf("%w: a dispatcher has no wage", ErrBadRequest)
	case y.wage != nil && !y.wage.IsValid():
		return fmt.Errorf("%w: wage %v must be a number >= 0", ErrBadRequest, *y.wage)
	}
	return nil
}

func (y YearTeacherData) YearID() uuid.UUID {
	return y.yearID
}

func (y YearTeacherData) UserID() uuid.UUID {
	return y.userID
}

func (y YearTeacherData) Job() Job {
	return y.job
}

func (y *YearTeacherData) SetJob(job Job) {
	y.job = job
}

// IsTeacher строка - преподаватель (должность, не диспетчер), удалённая тоже
func (y YearTeacherData) IsTeacher() bool {
	return y.job.IsTeacher()
}

func (y YearTeacherData) Wage() *TeacherWage {
	return copyPtr(y.wage)
}

func (y *YearTeacherData) SetWage(wage *TeacherWage) {
	y.wage = copyPtr(wage)
}

func (y YearTeacherData) DeletedAt() *time.Time {
	return copyPtr(y.deletedAt)
}

func (y *YearTeacherData) SetDeletedAt(deletedAt *time.Time) {
	y.deletedAt = copyPtr(deletedAt)
}

// YearTeacher строка состава года: пользователь в учебном году с должностью и ставкой этого года
type YearTeacher struct {
	id uuid.UUID
	YearTeacherData
}

func NewYearTeacher(id uuid.UUID, data YearTeacherData) *YearTeacher {
	return &YearTeacher{id: id, YearTeacherData: data}
}

func (y YearTeacher) ID() uuid.UUID {
	return y.id
}

func (y YearTeacher) Data() YearTeacherData {
	return y.YearTeacherData
}

func (y *YearTeacher) SetData(data YearTeacherData) {
	y.YearTeacherData = data
}

// YearTeacherDefaults должность и ставка новой строки состава года. Не заданное берётся из latest - последней
// строки человека в других годах (по году начала, затем по id), удалённой тоже; ставки нет и там (нет строк,
// или последняя - диспетчер) - DefaultWage. Должность обязательна, если строк нет (ErrJobRequired). У диспетчера ставки нет,
// заданная ставка диспетчеру - ErrBadRequest (из Validate)
func YearTeacherDefaults(job *Job, wage *TeacherWage, latest *YearTeacherData) (Job, *TeacherWage, error) {
	var j Job
	switch {
	case job != nil:
		j = *job
	case latest != nil:
		j = latest.job
	default:
		return 0, nil, fmt.Errorf("%w: the person has no rows in other years", ErrJobRequired)
	}
	if !j.IsTeacher() {
		return j, copyPtr(wage), nil
	}
	switch {
	case wage != nil:
		return j, copyPtr(wage), nil
	case latest != nil && latest.wage != nil:
		return j, latest.Wage(), nil
	}
	w := DefaultWage
	return j, &w, nil
}
