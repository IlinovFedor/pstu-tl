package usecases

import (
	"errors"
	"fmt"
	"strings"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

var (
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

	// Ошибки применения РНК к записям года (ошибка ячейки строки файла)

	ErrDecrementWithoutBase = errors.New("negative increment without matching record")
	ErrPlanBelowZero        = errors.New("record hours below zero")
)

type CellError struct {
	err   error
	term  models.Term
	cell  string
	value string
}

func NewCellError(err error, term models.Term, cell string, value string) CellError {
	return CellError{err: err, term: term, cell: cell, value: value}
}

func (c CellError) Error() string {
	return fmt.Sprintf("term: %d cell: %s value: %s: %v", c.term, c.cell, c.value, c.err)
}

// Unwrap нужен, чтобы errors.Is(err, ErrUnparsableHours) и т.п. работали.
func (c CellError) Unwrap() error { return c.err }

func (c CellError) Value() string     { return c.value }
func (c CellError) Cell() string      { return c.cell }
func (c CellError) Term() models.Term { return c.term }
func (c CellError) Err() error        { return c.err }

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
