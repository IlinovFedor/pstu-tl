package chess

import (
	"errors"
	"fmt"
	"strings"
)

var (
	// Ошибки файла целиком: разбор останавливается

	ErrCannotOpen     = errors.New("cannot open chess file")
	ErrSheetNotFound  = errors.New("chess sheet not found")
	ErrHeaderNotFound = errors.New("chess table header not found")

	// Ошибки ячеек: копятся в ParseError

	ErrMissingColumn          = errors.New("missing chess column")
	ErrUnexpectedJob          = errors.New("unexpected teacher job")
	ErrConflictingJob         = errors.New("teacher has conflicting jobs")
	ErrUnknownTeacher         = errors.New("unknown teacher")
	ErrEmptyDiscipline        = errors.New("empty discipline")
	ErrUnparsableGroupCell    = errors.New("cannot parse group cell")
	ErrUnexpectedGroupType    = errors.New("unexpected group type")
	ErrUnexpectedSubgroup     = errors.New("unexpected subgroup")
	ErrUnexpectedRecordType   = errors.New("unexpected record type")
	ErrUnparsableNumber       = errors.New("cannot parse number")
	ErrUnexpectedRequirement  = errors.New("unexpected classroom requirement")
	ErrUnknownBuilding        = errors.New("unknown building")
	ErrUnknownClassroom       = errors.New("unknown classroom")
	ErrIncompleteClassroom    = errors.New("building and classroom must be set together")
	ErrDuplicateTeacherColumn = errors.New("duplicate teacher column")
)

// CellError ошибка в ячейке листа
type CellError struct {
	err   error
	sheet string
	cell  string
	value string
}

func NewCellError(err error, sheet string, cell string, value string) CellError {
	return CellError{err: err, sheet: sheet, cell: cell, value: value}
}

func (c CellError) Error() string {
	return fmt.Sprintf("sheet: %s cell: %s value: %s: %v", c.sheet, c.cell, c.value, c.err)
}

// Unwrap нужен, чтобы errors.Is(err, ErrUnknownClassroom) и т.п. работали
func (c CellError) Unwrap() error { return c.err }

func (c CellError) Sheet() string { return c.sheet }
func (c CellError) Cell() string  { return c.cell }
func (c CellError) Value() string { return c.value }
func (c CellError) Err() error    { return c.err }

// ParseError все ошибки ячеек файла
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
