package models

import (
	"slices"
	"time"
	"uuid"
)

// ImportMode режим загрузки РНК, выбирает пользователь
type ImportMode int

const (
	ImportModeReplace   ImportMode = iota // «Перезаписать»: файл содержит полное состояние
	ImportModeIncrement                   // «Доп. нагрузка»: файл содержит дельты со знаком
)

// ImportOptions выбор пользователя при загрузке. zeroForms - галочки «обнулить строки, которых нет
// в файле» по формам обучения; допустимы только при ImportModeReplace
type ImportOptions struct {
	mode      ImportMode
	zeroForms []StudyForm
}

// NewImportOptions копирует zeroForms, убирает повторы и сортирует их
func NewImportOptions(mode ImportMode, zeroForms []StudyForm) ImportOptions {
	forms := slices.Clone(zeroForms)
	slices.Sort(forms)
	return ImportOptions{mode: mode, zeroForms: slices.Compact(forms)}
}

func (o ImportOptions) Mode() ImportMode {
	return o.mode
}

func (o ImportOptions) ZeroForms() []StudyForm {
	return slices.Clone(o.zeroForms)
}

// Zeroes отмечена ли галочка для формы
func (o ImportOptions) Zeroes(form StudyForm) bool {
	return slices.Contains(o.zeroForms, form)
}

type FileImport struct {
	id        uuid.UUID
	yearName  int
	name      string
	hash      string
	options   ImportOptions
	deletedAt *time.Time
}

func (f *FileImport) SetDeletedAt(deletedAt *time.Time) {
	f.deletedAt = deletedAt
}

func (f FileImport) ID() uuid.UUID {
	return f.id
}

func (f FileImport) YearName() int {
	return f.yearName
}

func (f FileImport) Name() string {
	return f.name
}

func (f FileImport) Hash() string {
	return f.hash
}

func (f FileImport) DeletedAt() *time.Time {
	return f.deletedAt
}

func (f FileImport) Options() ImportOptions {
	return f.options
}

func NewFileImport(id uuid.UUID, yearName int, name string, hash string, options ImportOptions, deletedAt *time.Time) *FileImport {
	return &FileImport{id: id, yearName: yearName, name: name, hash: hash, options: options, deletedAt: deletedAt}
}

type FileImportAction struct {
	id              uuid.UUID
	actorName       string
	revertsActionID *uuid.UUID
	fileID          uuid.UUID
	newDeletedAt    *time.Time
}

func (f FileImportAction) ID() uuid.UUID {
	return f.id
}

func (f FileImportAction) ActorName() string {
	return f.actorName
}

func (f FileImportAction) RevertsActionID() *uuid.UUID {
	return f.revertsActionID
}

func (f FileImportAction) FileImportID() uuid.UUID {
	return f.fileID
}

func (f FileImportAction) NewDeletedAt() *time.Time {
	return f.newDeletedAt
}

func NewFileImportAction(id uuid.UUID, actorName string, revertsActionID *uuid.UUID, fileID uuid.UUID, newDeletedAt *time.Time) *FileImportAction {
	return &FileImportAction{id: id, actorName: actorName, revertsActionID: revertsActionID, fileID: fileID, newDeletedAt: newDeletedAt}
}
