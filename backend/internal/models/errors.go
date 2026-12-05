package models

import "errors"

var (
	ErrBadRequest   = errors.New("bad request")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrUnknownYear  = errors.New("year not found")
	// ErrTeacherNotFound пользователя нет или он не преподаватель (роль не должность)
	ErrTeacherNotFound       = errors.New("teacher not found")
	ErrUnknownGroup          = errors.New("group not found")
	ErrUnknownDiscipline     = errors.New("discipline not found")
	ErrUnknownFaculty        = errors.New("faculty not found")
	ErrUnknownSpecialization = errors.New("specialization not found")
	ErrUnknownUser           = errors.New("user not found")
	ErrFileNotFound          = errors.New("file not found")
	ErrCannotRevert          = errors.New("cannot revert")
	ErrDuplicateFileName     = errors.New("duplicate file name")
	ErrDuplicateFileData     = errors.New("duplicate file data")
	ErrInvalidFileData       = errors.New("invalid file data")
	ErrUnexpectedGroupType   = errors.New("unexpected group type")
	ErrCannotWriteFile       = errors.New("cannot write file")

	ErrUnknownDepartment = errors.New("department not found")
	ErrUnknownRecord     = errors.New("record not found")
	ErrUnknownLogSet     = errors.New("log set not found")
	ErrUnknownBuilding   = errors.New("building not found")
	ErrUnknownClassroom  = errors.New("classroom not found")

	// ErrDuplicateRecordKey ключ записи (семестр, дисциплина, группы, тип, труд) уже занят:
	// повтор строк в файле РНК или запись года с тем же ключом
	ErrDuplicateRecordKey = errors.New("duplicate record key")

	// ErrInvalidImportOptions неверный выбор при загрузке: неизвестный режим, галочка при доп. нагрузке
	// или на форму обучения, которой нет в файле
	ErrInvalidImportOptions = errors.New("invalid import options")

	// ErrTeacherHasHours у пользователя есть часы в записях (в том числе удалённых), а операция сделала бы
	// его не преподавателем: смена роли на admin или dispatcher, откат LogSet (docs/adr/0003)
	ErrTeacherHasHours = errors.New("teacher has hours")

	// ErrDuplicateLogin login уже занят, в том числе удалённым пользователем
	ErrDuplicateLogin = errors.New("duplicate login")

	// ErrDuplicateName имя или ключ справочника уже занят, в том числе удалённой сущностью (ADR 0002):
	// имя справочника, аудитория в корпусе, ключ группы, пара (кафедра, имя) пользователя
	ErrDuplicateName = errors.New("duplicate name")
)
