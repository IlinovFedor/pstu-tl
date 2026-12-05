package models

import (
	"time"
	"uuid"
)

// FileImportData состояние загруженной шахматки. hash - хеш плана строк без часов преподавателей
// (chess.File.Hash); teacherHours - пользователь загрузил и распределение (часы преподавателей)
type FileImportData struct {
	name         string
	hash         string
	teacherHours bool
	deletedAt    *time.Time
}

func NewFileImportData(name string, hash string, teacherHours bool, deletedAt *time.Time) FileImportData {
	return FileImportData{name: name, hash: hash, teacherHours: teacherHours, deletedAt: copyPtr(deletedAt)}
}

func (f FileImportData) Name() string {
	return f.name
}

func (f FileImportData) Hash() string {
	return f.hash
}

func (f FileImportData) TeacherHours() bool {
	return f.teacherHours
}

func (f FileImportData) DeletedAt() *time.Time {
	return copyPtr(f.deletedAt)
}

func (f *FileImportData) SetDeletedAt(deletedAt *time.Time) {
	f.deletedAt = copyPtr(deletedAt)
}

// FileImport шахматка в учебном году; живая в году одна. LogSet его импорта и удалений находятся по логу самого файла
type FileImport struct {
	id     uuid.UUID
	yearID uuid.UUID
	FileImportData
}

func NewFileImport(id uuid.UUID, yearID uuid.UUID, data FileImportData) *FileImport {
	return &FileImport{id: id, yearID: yearID, FileImportData: data}
}

func (f FileImport) ID() uuid.UUID {
	return f.id
}

func (f FileImport) YearID() uuid.UUID {
	return f.yearID
}

func (f FileImport) Data() FileImportData {
	return f.FileImportData
}
