package xls

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"unicode/utf16"
)

// testdata/sample.xls собран LibreOffice из testdata/gen_sample.py (выдуманные данные)
func readSample(t *testing.T) *Sheet {
	t.Helper()
	data, err := os.ReadFile("testdata/sample.xls")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ReadFirstSheet(data)
	if err != nil {
		t.Fatalf("ReadFirstSheet: %v", err)
	}
	return s
}

func TestReadFirstSheet_Sample(t *testing.T) {
	s := readSample(t)

	if s.Name != "Page 1" {
		t.Errorf("name: want %q, got %q", "Page 1", s.Name)
	}
	// 4 строки + 300 длинных + последняя
	if len(s.Rows) != 305 {
		t.Fatalf("rows: want 305, got %d", len(s.Rows))
	}

	tests := []struct {
		row, col int
		kind     CellKind
		str      string
		num      float64
	}{
		{0, 0, CellString, "Привет, мир", 0},
		{0, 1, CellString, "Latin", 0},
		{0, 2, CellNumber, "", 42},
		{0, 3, CellNumber, "", -7},
		{0, 4, CellNumber, "", 0.059518},
		{0, 5, CellEmpty, "", 0},
		{0, 6, CellNumber, "", -4620},
		{1, 0, CellEmpty, "", 0},
		{2, 1, CellNumber, "", 35}, // формула
		{2, 3, CellNumber, "", 1234567.891},
		{2, 4, CellNumber, "", 0.5},
		{2, 5, CellNumber, "", 100.25},
		{2, 6, CellNumber, "", -0.001},
		{3, 0, CellString, "Ёлка ё", 0},
		{3, 1, CellString, "21+1", 0},
		{3, 2, CellString, "-4+0", 0},
		{3, 3, CellString, "0+-5", 0},
		{3, 4, CellString, "ЭТФ АТ  -23-1б", 0},
		{304, 0, CellString, "Последняя", 0},
		{304, 1, CellString, "конец", 0},
		{999, 0, CellEmpty, "", 0},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("R%dC%d", tt.row+1, tt.col+1), func(t *testing.T) {
			c := s.Cell(tt.row, tt.col)
			if c.Kind() != tt.kind || c.Str() != tt.str || c.Number() != tt.num {
				t.Errorf("want kind=%d str=%q num=%v, got kind=%d str=%q num=%v",
					tt.kind, tt.str, tt.num, c.Kind(), c.Str(), c.Number())
			}
		})
	}
}

// Длинные строки не помещаются в одну запись SST и продолжаются в CONTINUE
func TestReadFirstSheet_SSTContinue(t *testing.T) {
	s := readSample(t)
	for i := range 300 {
		row := 4 + i
		want0 := fmt.Sprintf("Длинная строка номер %d ", i) + strings.Repeat("щ", i%50)
		want1 := fmt.Sprintf("latin string %d ", i) + strings.Repeat("x", i%70)
		if got := s.Cell(row, 0).Str(); got != want0 {
			t.Fatalf("R%dC1: want %q, got %q", row+1, want0, got)
		}
		if got := s.Cell(row, 1).Str(); got != want1 {
			t.Fatalf("R%dC2: want %q, got %q", row+1, want1, got)
		}
	}
}

func TestReadFirstSheet_InvalidData(t *testing.T) {
	_, err := ReadFirstSheet([]byte("definitely not an xls file"))
	if !errors.Is(err, ErrInvalidFile) {
		t.Fatalf("want ErrInvalidFile, got %v", err)
	}
}

func TestCell_String(t *testing.T) {
	tests := []struct {
		cell Cell
		want string
	}{
		{Cell{}, ""},
		{Cell{kind: CellNumber, number: 0.059518}, "0.059518"},
		{Cell{kind: CellNumber, number: -4620}, "-4620"},
		{Cell{kind: CellString, str: "итого"}, "итого"},
		{Cell{kind: CellBool, number: 1}, "TRUE"},
		{Cell{kind: CellError, str: "#DIV/0!"}, "#DIV/0!"},
	}
	for _, tt := range tests {
		if got := tt.cell.String(); got != tt.want {
			t.Errorf("want %q, got %q", tt.want, got)
		}
	}
}

func negRK(v int32) uint32 { return uint32(v<<2) | 0x02 }

func TestDecodeRK(t *testing.T) {
	float := func(f float64) uint32 { return uint32(math.Float64bits(f) >> 32) }
	tests := []struct {
		name string
		rk   uint32
		want float64
	}{
		{"int", uint32(42<<2) | 0x02, 42},
		{"negative int", negRK(-4620), -4620},
		{"int div 100", uint32(12345<<2) | 0x03, 123.45},
		{"float", float(0.5), 0.5},
		{"float div 100", float(25) | 0x01, 0.25},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := decodeRK(tt.rk); got != tt.want {
				t.Errorf("want %v, got %v", tt.want, got)
			}
		})
	}
}

func utf16le(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 2*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(out[2*i:], u)
	}
	return out
}

func TestUnicodeString_ContinueSwitchesEncoding(t *testing.T) {
	// "abcитого": первые 3 символа в сжатой форме, остальное в CONTINUE в UTF-16
	first := []byte{8, 0, 0x00, 'a', 'b', 'c'}
	cont := append([]byte{0x01}, utf16le("итого")...)

	got, err := readStringRecord(first, [][]byte{cont})
	if err != nil {
		t.Fatal(err)
	}
	if got != "abcитого" {
		t.Errorf("want %q, got %q", "abcитого", got)
	}
}

func TestFormulaCell(t *testing.T) {
	header := []byte{0, 0, 0, 0, 0, 0}
	tail := make([]byte, 6) // flags, chn
	formula := func(res []byte) record {
		data := append(append(append([]byte{}, header...), res...), tail...)
		return record{typ: recFormula, data: data}
	}
	num := make([]byte, 8)
	binary.LittleEndian.PutUint64(num, math.Float64bits(37.866892))
	str := []byte{0, 0, 0, 0, 0, 0, 0xFF, 0xFF}
	boolean := []byte{1, 0, 1, 0, 0, 0, 0xFF, 0xFF}
	errVal := []byte{2, 0, 0x07, 0, 0, 0, 0xFF, 0xFF}
	empty := []byte{3, 0, 0, 0, 0, 0, 0xFF, 0xFF}
	stringRec := record{typ: recString, data: append([]byte{5, 0, 0x01}, utf16le("итого")...)}
	shared := record{typ: 0x04BC}

	tests := []struct {
		name string
		rec  record
		next []record
		want Cell
	}{
		{"number", formula(num), nil, Cell{kind: CellNumber, number: 37.866892}},
		{"string", formula(str), []record{stringRec}, Cell{kind: CellString, str: "итого"}},
		{"string after SHRFMLA", formula(str), []record{shared, stringRec}, Cell{kind: CellString, str: "итого"}},
		{"bool", formula(boolean), nil, Cell{kind: CellBool, number: 1}},
		{"error", formula(errVal), nil, Cell{kind: CellError, str: "#DIV/0!"}},
		{"empty string", formula(empty), nil, Cell{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := formulaCell(tt.rec, tt.next)
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("want %+v, got %+v", tt.want, got)
			}
		})
	}

	if _, err := formulaCell(formula(str), []record{{typ: recNumber}}); !errors.Is(err, ErrInvalidFile) {
		t.Errorf("string result without STRING: want ErrInvalidFile, got %v", err)
	}
}
