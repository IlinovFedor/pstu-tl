package models

import (
	"errors"
	"fmt"
	"strings"
	"uuid"
)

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

	ErrUnknownDepartment   = errors.New("department not found")
	ErrUnknownRecord       = errors.New("record not found")
	ErrUnknownOperation    = errors.New("operation not found")
	ErrInvalidActionLog    = errors.New("invalid action log")
	ErrUnexpectedStudyForm = errors.New("unexpected study form")

	// ErrInvalidImportOptions неверный выбор при загрузке: неизвестный режим, галочка при доп. нагрузке
	// или на форму обучения, которой нет в файле
	ErrInvalidImportOptions = errors.New("invalid import options")

	// Ошибки разбора РНК (.xls)

	ErrCannotOpenXLS                 = errors.New("cannot open xls file")
	ErrHeaderNotFound                = errors.New("rnk table header not found")
	ErrUnexpectedColumn              = errors.New("unexpected rnk column")
	ErrUnexpectedTerm                = errors.New("unexpected term")
	ErrUnexpectedRecordType          = errors.New("unexpected record type")
	ErrUnexpectedWorkType            = errors.New("unexpected work type")
	ErrUnparsableGroupCell           = errors.New("cannot parse group cell")
	ErrUnparsableStudentsAmount      = errors.New("cannot parse record students amount")
	ErrUnparsableYearOfEnrollment    = errors.New("cannot parse year of enrollment")
	ErrUnparsableGroupSequenceNumber = errors.New("cannot parse group sequence number")
	ErrUnparsableHours               = errors.New("cannot parse record hours")
	ErrUnparsableRates               = errors.New("cannot parse record rates")
	ErrUnparsableCost                = errors.New("cannot parse record cost")
	ErrUnparsableRow                 = errors.New("cannot parse rnk row")
	ErrEmptyDisciplineCol            = errors.New("empty discipline")
	// ErrDuplicateRecordKey ключ записи (семестр, подраздел, дисциплина, группы, тип, труд) уже занят:
	// повтор строк в файле РНК или запись года с тем же ключом
	ErrDuplicateRecordKey = errors.New("duplicate record key")
	// ErrDuplicateYear номер года уже занят другим годом (unique-индекс репозитория)
	ErrDuplicateYear = errors.New("duplicate year")

	// Ошибки применения РНК к записям года (ошибка ячейки строки файла)

	ErrDecrementWithoutBase = errors.New("negative increment without matching record")
	ErrPlanBelowZero        = errors.New("record hours below zero")

	// ErrRevertConflict сущности операции меняли после неё; приходит обёрнутым в *RevertConflict
	ErrRevertConflict = errors.New("revert conflict")

	// ErrAlreadyReverted у операции уже есть откат; приходит обёрнутым в *AlreadyReverted
	ErrAlreadyReverted = errors.New("operation is already reverted")
)

// AlreadyReverted у операции может быть только один откат (уникальный индекс на reverts_operation_id).
// Его возвращает OperationRepository.InsertOperation. errors.Is(err, ErrAlreadyReverted) истинно,
// errors.As достаёт id операции, которая уже откатила ту же операцию
type AlreadyReverted struct {
	revertedBy uuid.UUID
}

func NewAlreadyReverted(revertedBy uuid.UUID) *AlreadyReverted {
	return &AlreadyReverted{revertedBy: revertedBy}
}

// RevertedBy id существующей операции отката
func (a *AlreadyReverted) RevertedBy() uuid.UUID {
	return a.revertedBy
}

func (a *AlreadyReverted) Error() string {
	return fmt.Sprintf("%v by operation %v", ErrAlreadyReverted, a.revertedBy)
}

func (a *AlreadyReverted) Unwrap() error { return ErrAlreadyReverted }

// RevertConflict откат без force отклонён: сущности операции меняли более поздние операции.
// errors.Is(err, ErrRevertConflict) истинно, errors.As достаёт список операций
type RevertConflict struct {
	operations []uuid.UUID
}

// NewRevertConflict operations: id поздних операций по возрастанию
func NewRevertConflict(operations []uuid.UUID) *RevertConflict {
	return &RevertConflict{operations: operations}
}

// Operations id поздних операций, которые трогали те же сущности, по возрастанию
func (c *RevertConflict) Operations() []uuid.UUID {
	return append([]uuid.UUID(nil), c.operations...)
}

func (c *RevertConflict) Error() string {
	return fmt.Sprintf("%v: changed later by operations %v", ErrRevertConflict, c.operations)
}

func (c *RevertConflict) Unwrap() error { return ErrRevertConflict }

type CellError struct {
	err   error
	term  Term
	cell  string
	value string
}

func NewCellError(err error, term Term, cell string, value string) CellError {
	return CellError{err: err, term: term, cell: cell, value: value}
}

func (c CellError) Error() string {
	return fmt.Sprintf("term: %s cell: %s value: %s: %v", c.term, c.cell, c.value, c.err)
}

// Unwrap нужен, чтобы errors.Is(err, ErrUnparsableHours) и т.п. работали.
func (c CellError) Unwrap() error { return c.err }

func (c CellError) Value() string { return c.value }
func (c CellError) Cell() string  { return c.cell }
func (c CellError) Term() Term    { return c.term }
func (c CellError) Err() error    { return c.err }

type ParseError struct {
	cells []CellError
}

func NewParseError(cells []CellError) *ParseError {
	return &ParseError{cells: cells}
}

func (p *ParseError) AddErr(cellError CellError) {
	p.cells = append(p.cells, cellError)
}

func (p *ParseError) Cells() []CellError {
	return p.cells
}

func (p *ParseError) SetCells(cells []CellError) {
	p.cells = cells
}

func (p *ParseError) HasErrors() bool {
	return p != nil && len(p.cells) > 0
}

func (p *ParseError) Error() string {
	msgs := make([]string, len(p.cells))
	for i, c := range p.cells {
		msgs[i] = c.Error()
	}
	return fmt.Sprintf("%d errors:\n%s", len(p.cells), strings.Join(msgs, "\n"))
}

func (p *ParseError) Unwrap() []error {
	errs := make([]error, len(p.cells))
	for i, c := range p.cells {
		errs[i] = c
	}
	return errs
}
