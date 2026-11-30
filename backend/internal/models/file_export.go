package models

import (
	"time"
	"uuid"
)

// FileExportData состояние файла экспорта
type FileExportData struct {
	deletedAt *time.Time
}

func NewFileExportData(deletedAt *time.Time) FileExportData {
	return FileExportData{deletedAt: copyPtr(deletedAt)}
}

func (f FileExportData) DeletedAt() *time.Time {
	return copyPtr(f.deletedAt)
}

func (f *FileExportData) SetDeletedAt(deletedAt *time.Time) {
	f.deletedAt = copyPtr(deletedAt)
}

type FileExport struct {
	id     uuid.UUID
	yearID uuid.UUID
	FileExportData
}

func NewFileExport(id uuid.UUID, yearID uuid.UUID, data FileExportData) *FileExport {
	return &FileExport{id: id, yearID: yearID, FileExportData: data}
}

func (f FileExport) ID() uuid.UUID {
	return f.id
}

func (f FileExport) YearID() uuid.UUID {
	return f.yearID
}

func (f FileExport) Data() FileExportData {
	return f.FileExportData
}
