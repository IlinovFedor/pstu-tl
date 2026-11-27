package models

import (
	"fmt"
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

// NewImportModeFromString разбирает режим из API: replace, increment
func NewImportModeFromString(s string) (ImportMode, error) {
	switch s {
	case "replace":
		return ImportModeReplace, nil
	case "increment":
		return ImportModeIncrement, nil
	default:
		return 0, ErrInvalidImportOptions
	}
}

func (m ImportMode) String() (string, error) {
	switch m {
	case ImportModeReplace:
		return "replace", nil
	case ImportModeIncrement:
		return "increment", nil
	default:
		return "", ErrInvalidImportOptions
	}
}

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

// Validate проверяет режим и галочки без учёта содержимого файла. Галочку на форму, которой нет
// в файле, проверяет импорт
func (o ImportOptions) Validate() error {
	if _, err := o.mode.String(); err != nil {
		return ErrInvalidImportOptions
	}
	if o.mode == ImportModeIncrement && len(o.zeroForms) > 0 {
		return fmt.Errorf("%w: zero forms are not allowed in increment mode", ErrInvalidImportOptions)
	}
	for _, f := range o.zeroForms {
		if _, err := f.String(); err != nil {
			return fmt.Errorf("%w: unknown study form %d", ErrInvalidImportOptions, f)
		}
	}
	return nil
}

type FileImport struct {
	id        uuid.UUID
	yearID    uuid.UUID
	name      string
	hash      string
	options   ImportOptions
	deletedAt *time.Time
}

func (f *FileImport) SetDeletedAt(deletedAt *time.Time) {
	f.deletedAt = deletedAt
}

func (f FileImport) Id() uuid.UUID {
	return f.id
}

func (f FileImport) YearID() uuid.UUID {
	return f.yearID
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

func NewFileImport(id uuid.UUID, yearID uuid.UUID, name string, hash string, options ImportOptions, deletedAt *time.Time) *FileImport {
	return &FileImport{id: id, yearID: yearID, name: name, hash: hash, options: options, deletedAt: deletedAt}
}

// FileImportAction изменение состояния файла (deletedAt) в операции operationID, состояние после
// изменения целиком. Append-only. Действие создания пишет импорт, удаление и восстановление файла
// это откаты (revertsActionID задан) в той же операции, что и откат записей
type FileImportAction struct {
	id              uuid.UUID
	operationID     uuid.UUID
	fileID          uuid.UUID
	revertsActionID *uuid.UUID
	newDeletedAt    *time.Time
}

func NewFileImportAction(id uuid.UUID, operationID uuid.UUID, fileID uuid.UUID, revertsActionID *uuid.UUID, newDeletedAt *time.Time) *FileImportAction {
	return &FileImportAction{id: id, operationID: operationID, fileID: fileID, revertsActionID: copyPtr(revertsActionID), newDeletedAt: copyPtr(newDeletedAt)}
}

func (f FileImportAction) Id() uuid.UUID {
	return f.id
}

func (f FileImportAction) OperationID() uuid.UUID {
	return f.operationID
}

func (f FileImportAction) FileImportID() uuid.UUID {
	return f.fileID
}

func (f FileImportAction) RevertsActionID() *uuid.UUID {
	return copyPtr(f.revertsActionID)
}

func (f FileImportAction) NewDeletedAt() *time.Time {
	return copyPtr(f.newDeletedAt)
}
