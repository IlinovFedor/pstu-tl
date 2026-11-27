package models

import (
	"time"
	"uuid"
)

type FileExport struct {
	id        uuid.UUID
	yearID    uuid.UUID
	deletedAt *time.Time
}

func (f *FileExport) SetDeletedAt(deletedAt *time.Time) {
	f.deletedAt = deletedAt
}

func (f FileExport) Id() uuid.UUID {
	return f.id
}

func (f FileExport) YearID() uuid.UUID {
	return f.yearID
}

func (f FileExport) DeletedAt() *time.Time {
	return f.deletedAt
}

func NewFileExport(id uuid.UUID, yearID uuid.UUID, deletedAt *time.Time) *FileExport {
	return &FileExport{id: id, yearID: yearID, deletedAt: deletedAt}
}

// FileExportAction изменение файла: состояние файла это deletedAt. Получается только из репозитория, append-only
type FileExportAction struct {
	id              uuid.UUID
	operationID     uuid.UUID
	revertsActionID *uuid.UUID
	fileID          uuid.UUID
	newDeletedAt    *time.Time
}

func NewFileExportAction(id uuid.UUID, operationID uuid.UUID, fileID uuid.UUID, revertsActionID *uuid.UUID, newDeletedAt *time.Time) *FileExportAction {
	return &FileExportAction{id: id, operationID: operationID, revertsActionID: revertsActionID, fileID: fileID, newDeletedAt: newDeletedAt}
}

func (f FileExportAction) Id() uuid.UUID {
	return f.id
}

func (f FileExportAction) OperationID() uuid.UUID {
	return f.operationID
}

func (f FileExportAction) RevertsActionID() *uuid.UUID {
	return f.revertsActionID
}

func (f FileExportAction) FileExportID() uuid.UUID {
	return f.fileID
}

func (f FileExportAction) NewDeletedAt() *time.Time {
	return f.newDeletedAt
}
