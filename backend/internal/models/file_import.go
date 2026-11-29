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

// FileImportData состояние загруженного файла РНК
type FileImportData struct {
	name      string
	hash      string
	options   ImportOptions
	deletedAt *time.Time
}

func NewFileImportData(name string, hash string, options ImportOptions, deletedAt *time.Time) FileImportData {
	return FileImportData{name: name, hash: hash, options: options, deletedAt: copyPtr(deletedAt)}
}

func (f FileImportData) Name() string {
	return f.name
}

func (f FileImportData) Hash() string {
	return f.hash
}

func (f FileImportData) Options() ImportOptions {
	return f.options
}

func (f FileImportData) DeletedAt() *time.Time {
	return copyPtr(f.deletedAt)
}

func (f *FileImportData) SetDeletedAt(deletedAt *time.Time) {
	f.deletedAt = copyPtr(deletedAt)
}

// FileImport файл РНК в учебном году. LogSet его импорта и удалений находятся по логу самого файла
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
