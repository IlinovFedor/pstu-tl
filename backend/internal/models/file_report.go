package models

import (
	"time"
	"uuid"
)

// FileReportData состояние файла индивидуальной нагрузки
type FileReportData struct {
	teacherID uuid.UUID
	deletedAt *time.Time
}

func NewFileReportData(teacherID uuid.UUID, deletedAt *time.Time) FileReportData {
	return FileReportData{teacherID: teacherID, deletedAt: copyPtr(deletedAt)}
}

func (f FileReportData) TeacherID() uuid.UUID {
	return f.teacherID
}

func (f FileReportData) DeletedAt() *time.Time {
	return copyPtr(f.deletedAt)
}

func (f *FileReportData) SetDeletedAt(deletedAt *time.Time) {
	f.deletedAt = copyPtr(deletedAt)
}

type FileReport struct {
	id uuid.UUID
	FileReportData
}

func NewFileReport(id uuid.UUID, data FileReportData) *FileReport {
	return &FileReport{id: id, FileReportData: data}
}

func (f FileReport) ID() uuid.UUID {
	return f.id
}

func (f FileReport) Data() FileReportData {
	return f.FileReportData
}
