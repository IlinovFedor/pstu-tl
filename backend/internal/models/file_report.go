package models

import (
	"time"
	"uuid"
)

type FileReport struct {
	id        uuid.UUID
	yearID    uuid.UUID
	deletedAt *time.Time
	teacherID uuid.UUID
}

func (f *FileReport) SetDeletedAt(deletedAt *time.Time) {
	f.deletedAt = deletedAt
}

func (f FileReport) TeacherID() uuid.UUID {
	return f.teacherID
}

func (f FileReport) DeletedAt() *time.Time {
	return f.deletedAt
}

func (f FileReport) YearID() uuid.UUID {
	return f.yearID
}

func (f FileReport) Id() uuid.UUID {
	return f.id
}

func NewFileReport(id uuid.UUID, yearID uuid.UUID, deletedAt *time.Time, teacherID uuid.UUID) *FileReport {
	return &FileReport{id: id, yearID: yearID, deletedAt: deletedAt, teacherID: teacherID}
}

// FileReportAction изменение файла: состояние файла это deletedAt. Получается только из репозитория, append-only
type FileReportAction struct {
	id              uuid.UUID
	operationID     uuid.UUID
	revertsActionID *uuid.UUID
	fileID          uuid.UUID
	newDeletedAt    *time.Time
}

func NewFileReportAction(id uuid.UUID, operationID uuid.UUID, fileID uuid.UUID, revertsActionID *uuid.UUID, newDeletedAt *time.Time) *FileReportAction {
	return &FileReportAction{id: id, operationID: operationID, revertsActionID: revertsActionID, fileID: fileID, newDeletedAt: newDeletedAt}
}

func (f FileReportAction) Id() uuid.UUID {
	return f.id
}

func (f FileReportAction) OperationID() uuid.UUID {
	return f.operationID
}

func (f FileReportAction) RevertsActionID() *uuid.UUID {
	return f.revertsActionID
}

func (f FileReportAction) FileReportID() uuid.UUID {
	return f.fileID
}

func (f FileReportAction) NewDeletedAt() *time.Time {
	return f.newDeletedAt
}
