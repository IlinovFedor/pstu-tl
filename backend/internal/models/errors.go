package models

import "errors"

var (
	ErrBadRequest          = errors.New("bad request")
	ErrUnauthorized        = errors.New("unauthorized")
	ErrForbidden           = errors.New("forbidden")
	ErrUnknownYear         = errors.New("year not found")
	ErrTeacherNotFound     = errors.New("teacher not found")
	ErrUnknownGroup        = errors.New("group not found")
	ErrUnknownDiscipline   = errors.New("discipline not found")
	ErrUnknownUser         = errors.New("user not found")
	ErrFileNotFound        = errors.New("file not found")
	ErrUnknownAction       = errors.New("action not found")
	ErrCannotRevertAction  = errors.New("cannot revert action")
	ErrDuplicateFileName   = errors.New("duplicate file name")
	ErrDuplicateFileData   = errors.New("duplicate file data")
	ErrInvalidFileData     = errors.New("invalid file data")
	ErrUnexpectedGroupType = errors.New("unexpected group type")
	ErrCannotWriteFile     = errors.New("cannot write file")

	ErrUnknownDepartment = errors.New("department not found")
	ErrUnknownRecord     = errors.New("record not found")
	ErrUnknownOperation  = errors.New("operation not found")
	ErrInvalidActionLog  = errors.New("invalid action log")

	// ErrInvalidImportOptions неверный выбор при загрузке: неизвестный режим, галочка при доп. нагрузке
	// или на форму обучения, которой нет в файле
	ErrInvalidImportOptions = errors.New("invalid import options")
)
