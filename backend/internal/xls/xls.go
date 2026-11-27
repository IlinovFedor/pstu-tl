// Package xls читает значения ячеек из бинарных книг Excel 97-2003 (BIFF8).
//
// Значения отдаются сырыми, как они хранятся в файле: числа без округления по формату ячейки,
// строки как есть, у формул кешированный результат. Форматы, стили, объединения ячеек не читаются.
package xls

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"unicode/utf16"

	"github.com/richardlehane/mscfb"
)

var (
	ErrInvalidFile = errors.New("invalid xls file")
	ErrEncrypted   = errors.New("encrypted xls files are not supported")
	ErrNoSheets    = errors.New("xls file has no worksheets")
)

// CellKind вид значения ячейки
type CellKind int

const (
	CellEmpty CellKind = iota
	CellNumber
	CellString
	CellBool
	CellError
)

// Cell значение одной ячейки
type Cell struct {
	kind   CellKind
	number float64
	str    string
}

func (c Cell) Kind() CellKind { return c.kind }

// Number число ячейки; для не числовых ячеек 0
func (c Cell) Number() float64 { return c.number }

// Str строка ячейки; для не строковых ячеек пусто
func (c Cell) Str() string { return c.str }

// IsEmpty ячейки нет в файле, она пустая или содержит пустую строку
func (c Cell) IsEmpty() bool {
	return c.kind == CellEmpty || (c.kind == CellString && c.str == "")
}

// String текстовое представление без форматирования: числа в кратчайшей точной записи
func (c Cell) String() string {
	switch c.kind {
	case CellNumber:
		return strconv.FormatFloat(c.number, 'g', -1, 64)
	case CellString, CellError:
		return c.str
	case CellBool:
		if c.number != 0 {
			return "TRUE"
		}
		return "FALSE"
	default:
		return ""
	}
}

// Sheet лист книги. Rows[i] это строка i+1 листа, Rows[i][j] столбец j+1.
// Пустые строки присутствуют пустыми срезами, хвостовые пустые ячейки строки могут отсутствовать
type Sheet struct {
	Name string
	Rows [][]Cell
}

// Cell возвращает ячейку по индексам с нуля; за пределами данных пустая ячейка
func (s *Sheet) Cell(row, col int) Cell {
	if row < 0 || row >= len(s.Rows) || col < 0 || col >= len(s.Rows[row]) {
		return Cell{}
	}
	return s.Rows[row][col]
}

const (
	recFormula    = 0x0006
	recEOF        = 0x000A
	recFilePass   = 0x002F
	recContinue   = 0x003C
	recBoundSheet = 0x0085
	recMulRK      = 0x00BD
	recSST        = 0x00FC
	recLabelSST   = 0x00FD
	recRString    = 0x00D6
	recNumber     = 0x0203
	recLabel      = 0x0204
	recBoolErr    = 0x0205
	recString     = 0x0207
	recRK         = 0x027E
	recBOF        = 0x0809
)

type record struct {
	typ  uint16
	data []byte
	// cont данные идущих следом записей CONTINUE
	cont [][]byte
}

// ReadFirstSheet читает первый рабочий лист книги
func ReadFirstSheet(data []byte) (*Sheet, error) {
	stream, err := workbookStream(data)
	if err != nil {
		return nil, err
	}

	b := &book{stream: stream}
	if err := b.readGlobals(); err != nil {
		return nil, err
	}
	if len(b.sheets) == 0 {
		return nil, ErrNoSheets
	}
	return b.readSheet(b.sheets[0])
}

func workbookStream(data []byte) ([]byte, error) {
	doc, err := mscfb.New(bytes.NewReader(data))
	if err != nil {
		return nil, errors.Join(ErrInvalidFile, err)
	}
	for entry, errNext := doc.Next(); errNext == nil; entry, errNext = doc.Next() {
		if entry.Name != "Workbook" {
			continue
		}
		stream, errRead := io.ReadAll(entry)
		if errRead != nil {
			return nil, errors.Join(ErrInvalidFile, errRead)
		}
		return stream, nil
	}
	return nil, fmt.Errorf("%w: no BIFF8 Workbook stream", ErrInvalidFile)
}

type boundSheet struct {
	name   string
	offset int
}

type book struct {
	stream  []byte
	sheets  []boundSheet
	strings []string
}

// records читает записи подпотока, начиная с BOF по смещению off, до парного EOF.
// Вложенные подпотоки (диаграммы на листе) пропускаются
func (b *book) records(off int) ([]record, error) {
	var (
		recs  []record
		depth int
	)
	for off+4 <= len(b.stream) {
		typ := binary.LittleEndian.Uint16(b.stream[off:])
		size := int(binary.LittleEndian.Uint16(b.stream[off+2:]))
		if off+4+size > len(b.stream) {
			return nil, fmt.Errorf("%w: record 0x%04X at %d is truncated", ErrInvalidFile, typ, off)
		}
		data := b.stream[off+4 : off+4+size]
		off += 4 + size

		switch {
		case typ == recBOF:
			depth++
			if depth == 1 {
				if len(data) < 2 || binary.LittleEndian.Uint16(data) != 0x0600 {
					return nil, fmt.Errorf("%w: only BIFF8 is supported", ErrInvalidFile)
				}
			}
			continue
		case typ == recEOF:
			depth--
			if depth == 0 {
				return recs, nil
			}
			continue
		case depth != 1:
			continue
		case typ == recContinue && len(recs) > 0:
			last := &recs[len(recs)-1]
			last.cont = append(last.cont, data)
			continue
		}
		recs = append(recs, record{typ: typ, data: data})
	}
	return nil, fmt.Errorf("%w: unexpected end of stream", ErrInvalidFile)
}

func (b *book) readGlobals() error {
	recs, err := b.records(0)
	if err != nil {
		return err
	}
	for _, r := range recs {
		switch r.typ {
		case recFilePass:
			return ErrEncrypted
		case recBoundSheet:
			if len(r.data) < 8 {
				return fmt.Errorf("%w: short BOUNDSHEET", ErrInvalidFile)
			}
			// тип 0 рабочий лист; диаграммы, макросы и VB-модули пропускаем
			if r.data[5] != 0 {
				continue
			}
			name, _, errName := readShortString(r.data[6:])
			if errName != nil {
				return errName
			}
			b.sheets = append(b.sheets, boundSheet{name: name, offset: int(binary.LittleEndian.Uint32(r.data))})
		case recSST:
			if b.strings, err = readSST(r); err != nil {
				return err
			}
		}
	}
	return nil
}

func (b *book) readSheet(bs boundSheet) (*Sheet, error) {
	if bs.offset < 0 || bs.offset >= len(b.stream) {
		return nil, fmt.Errorf("%w: sheet %q offset out of range", ErrInvalidFile, bs.name)
	}
	recs, err := b.records(bs.offset)
	if err != nil {
		return nil, err
	}

	sheet := &Sheet{Name: bs.name}
	put := func(row, col int, c Cell) {
		for len(sheet.Rows) <= row {
			sheet.Rows = append(sheet.Rows, nil)
		}
		cells := sheet.Rows[row]
		for len(cells) <= col {
			cells = append(cells, Cell{})
		}
		cells[col] = c
		sheet.Rows[row] = cells
	}

	for i, r := range recs {
		if r.typ != recNumber && r.typ != recRK && r.typ != recMulRK && r.typ != recLabelSST &&
			r.typ != recLabel && r.typ != recRString && r.typ != recFormula && r.typ != recBoolErr {
			continue
		}
		if len(r.data) < 6 {
			return nil, fmt.Errorf("%w: short cell record 0x%04X", ErrInvalidFile, r.typ)
		}
		row := int(binary.LittleEndian.Uint16(r.data))
		col := int(binary.LittleEndian.Uint16(r.data[2:]))

		switch r.typ {
		case recNumber:
			if len(r.data) < 14 {
				return nil, fmt.Errorf("%w: short NUMBER", ErrInvalidFile)
			}
			put(row, col, Cell{kind: CellNumber, number: math.Float64frombits(binary.LittleEndian.Uint64(r.data[6:]))})
		case recRK:
			if len(r.data) < 10 {
				return nil, fmt.Errorf("%w: short RK", ErrInvalidFile)
			}
			put(row, col, Cell{kind: CellNumber, number: decodeRK(binary.LittleEndian.Uint32(r.data[6:]))})
		case recMulRK:
			// row, colFirst, (ixfe, rk)*, colLast
			items := r.data[4 : len(r.data)-2]
			if len(items)%6 != 0 {
				return nil, fmt.Errorf("%w: malformed MULRK", ErrInvalidFile)
			}
			for k := 0; k*6 < len(items); k++ {
				rk := binary.LittleEndian.Uint32(items[k*6+2:])
				put(row, col+k, Cell{kind: CellNumber, number: decodeRK(rk)})
			}
		case recLabelSST:
			if len(r.data) < 10 {
				return nil, fmt.Errorf("%w: short LABELSST", ErrInvalidFile)
			}
			idx := int(binary.LittleEndian.Uint32(r.data[6:]))
			if idx >= len(b.strings) {
				return nil, fmt.Errorf("%w: SST index %d out of range", ErrInvalidFile, idx)
			}
			put(row, col, Cell{kind: CellString, str: b.strings[idx]})
		case recLabel, recRString:
			s, errStr := readStringRecord(r.data[6:], r.cont)
			if errStr != nil {
				return nil, errStr
			}
			put(row, col, Cell{kind: CellString, str: s})
		case recBoolErr:
			if len(r.data) < 8 {
				return nil, fmt.Errorf("%w: short BOOLERR", ErrInvalidFile)
			}
			put(row, col, boolErrCell(r.data[6], r.data[7] != 0))
		case recFormula:
			c, errFormula := formulaCell(r, recs[i+1:])
			if errFormula != nil {
				return nil, errFormula
			}
			put(row, col, c)
		}
	}
	return sheet, nil
}

// formulaCell возвращает кешированный результат формулы; строковый результат лежит
// в следующей записи STRING (между ними могут быть SHRFMLA, ARRAY, TABLE)
func formulaCell(r record, next []record) (Cell, error) {
	if len(r.data) < 20 {
		return Cell{}, fmt.Errorf("%w: short FORMULA", ErrInvalidFile)
	}
	res := r.data[6:14]
	if res[6] != 0xFF || res[7] != 0xFF {
		return Cell{kind: CellNumber, number: math.Float64frombits(binary.LittleEndian.Uint64(res))}, nil
	}
	switch res[0] {
	case 0:
	search:
		for _, n := range next {
			switch n.typ {
			case recString:
				s, err := readStringRecord(n.data, n.cont)
				if err != nil {
					return Cell{}, err
				}
				return Cell{kind: CellString, str: s}, nil
			case 0x04BC, 0x0221, 0x0236: // SHRFMLA, ARRAY, TABLE
				continue
			default:
				break search
			}
		}
		return Cell{}, fmt.Errorf("%w: FORMULA string result without STRING record", ErrInvalidFile)
	case 1:
		return boolErrCell(res[2], false), nil
	case 2:
		return boolErrCell(res[2], true), nil
	default:
		// 3: пустая строка
		return Cell{}, nil
	}
}

var errorNames = map[byte]string{
	0x00: "#NULL!", 0x07: "#DIV/0!", 0x0F: "#VALUE!", 0x17: "#REF!",
	0x1D: "#NAME?", 0x24: "#NUM!", 0x2A: "#N/A",
}

func boolErrCell(value byte, isError bool) Cell {
	if !isError {
		var n float64
		if value != 0 {
			n = 1
		}
		return Cell{kind: CellBool, number: n}
	}
	name, ok := errorNames[value]
	if !ok {
		name = fmt.Sprintf("#ERR%d", value)
	}
	return Cell{kind: CellError, str: name}
}

// decodeRK раскодирует RK-число: бит 0 делить на 100, бит 1 целое со знаком
func decodeRK(rk uint32) float64 {
	var v float64
	if rk&0x02 != 0 {
		v = float64(int32(rk) >> 2)
	} else {
		v = math.Float64frombits(uint64(rk&0xFFFFFFFC) << 32)
	}
	if rk&0x01 != 0 {
		v /= 100
	}
	return v
}

// readShortString читает ShortXLUnicodeString (cch 1 байт) без продолжений
func readShortString(data []byte) (string, int, error) {
	if len(data) < 2 {
		return "", 0, fmt.Errorf("%w: short string", ErrInvalidFile)
	}
	cch := int(data[0])
	high := data[1]&0x01 != 0
	n := cch
	if high {
		n *= 2
	}
	if len(data) < 2+n {
		return "", 0, fmt.Errorf("%w: short string", ErrInvalidFile)
	}
	return decodeChars(data[2:2+n], cch, high), 2 + n, nil
}

func decodeChars(raw []byte, cch int, high bool) string {
	if !high {
		// сжатая форма: старший байт UTF-16 равен нулю, то есть Latin-1
		runes := make([]rune, cch)
		for i := range cch {
			runes[i] = rune(raw[i])
		}
		return string(runes)
	}
	units := make([]uint16, cch)
	for i := range cch {
		units[i] = binary.LittleEndian.Uint16(raw[2*i:])
	}
	return string(utf16.Decode(units))
}

// segReader читает данные записи и её продолжений CONTINUE. Символы строки могут
// переходить в следующий сегмент; тогда он начинается с байта флагов кодировки
type segReader struct {
	segs [][]byte
	seg  int
	pos  int
}

func newSegReader(first []byte, cont [][]byte) *segReader {
	return &segReader{segs: append([][]byte{first}, cont...)}
}

func (r *segReader) next() bool {
	if r.seg+1 >= len(r.segs) {
		return false
	}
	r.seg++
	r.pos = 0
	return true
}

func (r *segReader) remaining() int { return len(r.segs[r.seg]) - r.pos }

func (r *segReader) done() bool {
	for r.remaining() == 0 {
		if !r.next() {
			return true
		}
	}
	return false
}

// bytes читает n байт служебных данных, которые могут разрываться на границе сегментов
func (r *segReader) bytes(n int) ([]byte, error) {
	out := make([]byte, 0, n)
	for len(out) < n {
		if r.remaining() == 0 && !r.next() {
			return nil, fmt.Errorf("%w: unexpected end of string data", ErrInvalidFile)
		}
		k := min(n-len(out), r.remaining())
		out = append(out, r.segs[r.seg][r.pos:r.pos+k]...)
		r.pos += k
	}
	return out, nil
}

func (r *segReader) uint16() (uint16, error) {
	b, err := r.bytes(2)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint16(b), nil
}

func (r *segReader) uint32() (uint32, error) {
	b, err := r.bytes(4)
	if err != nil {
		return 0, err
	}
	return binary.LittleEndian.Uint32(b), nil
}

// unicodeString читает XLUnicodeRichExtendedString (cch 2 байта)
func (r *segReader) unicodeString() (string, error) {
	cch, err := r.uint16()
	if err != nil {
		return "", err
	}
	flagsB, err := r.bytes(1)
	if err != nil {
		return "", err
	}
	flags := flagsB[0]
	high := flags&0x01 != 0

	var runs uint16
	var extSize uint32
	if flags&0x08 != 0 {
		if runs, err = r.uint16(); err != nil {
			return "", err
		}
	}
	if flags&0x04 != 0 {
		if extSize, err = r.uint32(); err != nil {
			return "", err
		}
	}

	units := make([]uint16, 0, cch)
	for len(units) < int(cch) {
		if r.remaining() == 0 {
			if !r.next() {
				return "", fmt.Errorf("%w: unexpected end of string characters", ErrInvalidFile)
			}
			// при переходе символов в CONTINUE кодировка задаётся заново
			if r.remaining() == 0 {
				return "", fmt.Errorf("%w: empty CONTINUE", ErrInvalidFile)
			}
			high = r.segs[r.seg][r.pos]&0x01 != 0
			r.pos++
			continue
		}
		if high {
			if r.remaining() < 2 {
				return "", fmt.Errorf("%w: split UTF-16 character", ErrInvalidFile)
			}
			units = append(units, binary.LittleEndian.Uint16(r.segs[r.seg][r.pos:]))
			r.pos += 2
		} else {
			units = append(units, uint16(r.segs[r.seg][r.pos]))
			r.pos++
		}
	}

	if _, err := r.bytes(int(runs)*4 + int(extSize)); err != nil {
		return "", err
	}
	return string(utf16.Decode(units)), nil
}

func readSST(r record) ([]string, error) {
	sr := newSegReader(r.data, r.cont)
	if _, err := sr.uint32(); err != nil { // всего ссылок
		return nil, err
	}
	unique, err := sr.uint32()
	if err != nil {
		return nil, err
	}
	strs := make([]string, 0, unique)
	for range unique {
		if sr.done() {
			break
		}
		s, errStr := sr.unicodeString()
		if errStr != nil {
			return nil, errStr
		}
		strs = append(strs, s)
	}
	return strs, nil
}

func readStringRecord(data []byte, cont [][]byte) (string, error) {
	return newSegReader(data, cont).unicodeString()
}
