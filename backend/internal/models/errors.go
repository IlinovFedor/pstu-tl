package models

import "errors"

var (
	ErrBadRequest   = errors.New("bad request")
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
	ErrUnknownYear  = errors.New("year not found")
	// ErrTeacherNotFound человека нет в составе года или он там не преподаватель (диспетчер)
	ErrTeacherNotFound = errors.New("teacher not found")
	// ErrUnknownYearTeacher строки состава года нет
	ErrUnknownYearTeacher    = errors.New("year teacher not found")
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

	// ErrLiveFileExists в году уже есть живая шахматка: новую загружают или старую восстанавливают только
	// после её удаления
	ErrLiveFileExists = errors.New("year already has a live file")

	// ErrTeacherHasHours у человека есть часы в записях года (в том числе удалённых), а операция сделала бы
	// его в этом году не преподавателем: смена должности на диспетчера, откат LogSet
	ErrTeacherHasHours = errors.New("teacher has hours")

	// ErrJobRequired у человека нет строк состава в других годах, а должность новой строки не задана
	ErrJobRequired = errors.New("job is required")

	// ErrAlreadyInYear человек уже есть в составе года, в том числе удалённой строкой: её восстанавливают
	ErrAlreadyInYear = errors.New("user is already in the year staff")

	// ErrDuplicateLogin login уже занят, в том числе удалённым пользователем
	ErrDuplicateLogin = errors.New("duplicate login")

	// ErrDuplicateName имя или ключ справочника уже занят, в том числе удалённой сущностью:
	// имя справочника, аудитория в корпусе, ключ группы, имя пользователя
	ErrDuplicateName = errors.New("duplicate name")
)
