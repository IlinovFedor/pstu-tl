//go:build ignore

// Выключено: импорт РНК не подключён к сервисам, пакет не собирается

package rnk

import (
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Выдуманные РНК в testdata собирает testdata/gen

const testYear = 2023

func testParse(t *testing.T, name string) (*File, error) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return Parse(data, testYear)
}

func mustParse(t *testing.T, name string) *File {
	t.Helper()
	f, err := testParse(t, name)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return f
}

func testRates(budget, contract float64) *models.BudgetContract[float64] {
	bc := models.NewBudgetContract(budget, contract)
	return &bc
}

// testHourly почасовые часы бюджет / контракт
func testHourly(budget, contract int) *models.BudgetContract[int] {
	bc := models.NewBudgetContract(budget, contract)
	return &bc
}

// testHours часы из пар (вид, часы)
func testHours(pairs ...int) map[models.RecordType]int {
	h := map[models.RecordType]int{}
	for i := 0; i < len(pairs); i += 2 {
		h[models.RecordType(pairs[i])] = pairs[i+1]
	}
	return h
}

func testPlan(students [2]int, hours map[models.RecordType]int, rates *models.BudgetContract[float64], hourly *models.BudgetContract[int], cost *int) models.Plan {
	return models.NewPlan(models.NewBudgetContract(students[0], students[1]), hours, rates, hourly, cost)
}

func testStudent(faculty, spec string, year, number int, gt models.GroupType) Group {
	return Group{Faculty: faculty, Specialization: spec, YearOfEnrollment: year, SequenceNumber: number, GroupType: gt}
}

func testPostgraduate(program, department, snr string, year int) Group {
	return Group{Specialization: program, Department: department, SNR: snr, YearOfEnrollment: year,
		GroupType: models.GroupTypePostgraduate}
}

func testCost(v int) *int { return &v }

type testCase struct {
	file   string
	format Format
	rows   int
	want   []Row // конкретные строки, ищутся по rowNum
}

const (
	hLec      = int(models.RecordTypeLecture)
	hPrac     = int(models.RecordTypePractice)
	hKsr      = int(models.RecordTypeKsr)
	hLab      = int(models.RecordTypeLab)
	hExam     = int(models.RecordTypeExam)
	hPass     = int(models.RecordTypePass)
	hCourse   = int(models.RecordTypeCourseWork)
	hControl  = int(models.RecordTypeControlWork)
	hStudy    = int(models.RecordTypeStudyPractice)
	hThesis   = int(models.RecordTypeThesis)
	hGek      = int(models.RecordTypeGek)
	hReview   = int(models.RecordTypeThesisReview)
	hNkr      = int(models.RecordTypeResearchWork)
	hNkrRev   = int(models.RecordTypeResearchWorkReview)
	secHourly = "ИГА (почасовой фонд)"
)

var testCases = []testCase{
	{
		file: "students_rates.xls", format: FormatStudentsRates, rows: 9,
		want: []Row{
			{ // поток 1,2б, номер и лишние пробелы в названии
				RowNum: 12, Term: models.TermFirst, Section: "Дисциплины", Discipline: "Основы вымышленного программирования",
				Groups: []Group{
					testStudent("ВФ", "ПИН", 2022, 1, models.GroupTypeBachelor),
					testStudent("ВФ", "ПИН", 2022, 2, models.GroupTypeBachelor),
				},
				WorkType: models.WorkTypeP, LaborHours: 144,
				Plan: testPlan([2]int{40, 5}, testHours(hLec, 18, hPrac, 16, hKsr, 4, hLab, 36, hExam, 9),
					testRates(0.123456, 0.015432), nil, nil),
			},
			{ // несколько пробелов перед «-»
				RowNum: 13, Term: models.TermFirst, Section: "Дисциплины", Discipline: "Теория вымысла",
				Groups:   []Group{testStudent("ВФ", "СИБ", 2023, 1, models.GroupTypeBachelor)},
				WorkType: models.WorkTypeDisciplines, LaborHours: 108,
				Plan: testPlan([2]int{20, 0}, testHours(hLec, 16, hKsr, 2, hLab, 32, hPass, 5),
					testRates(0.051234, 0), nil, nil),
			},
			{ // заочная группа, без пробела перед «-»
				RowNum: 16, Term: models.TermFirst, Section: "Дисциплины ПИН", Discipline: "Заочное моделирование",
				Groups:   []Group{testStudent("ВФ", "ПИН", 2021, 1, models.GroupTypeBachelorPartTime)},
				WorkType: models.WorkTypeMiEN, LaborHours: 72,
				Plan: testPlan([2]int{0, 12}, testHours(hLec, 4, hPrac, 4, hKsr, 2, hExam, 3, hControl, 6),
					testRates(0, 0.021), nil, nil),
			},
			{ // после разрыва страницы подраздел и семестр сохраняются
				RowNum: 24, Term: models.TermFirst, Section: "Дисциплины ПИН", Discipline: "Магистерский семинар",
				Groups:   []Group{testStudent("ВФ", "ПИН", 2023, 1, models.GroupTypeMaster)},
				WorkType: models.WorkTypeDisciplinesV, LaborHours: 144,
				Plan: testPlan([2]int{10, 1}, testHours(hPrac, 26, hKsr, 4, hPass, 3, hCourse, 10),
					testRates(0.041111, 0.004111), nil, nil),
			},
			{
				RowNum: 29, Term: models.TermSecond, Section: "Практики", Discipline: "Учебная практика",
				Groups:   []Group{testStudent("ВФ", "СИБ", 2022, 1, models.GroupTypeBachelor)},
				WorkType: models.WorkTypeP, LaborHours: 216,
				Plan: testPlan([2]int{20, 0}, testHours(hStudy, 40), testRates(0.030303, 0), nil, nil),
			},
			{ // пустой «Тип»
				RowNum: 32, Term: models.TermSecond, Section: "ИГА", Discipline: "Руководство ВКР+ГЭК",
				Groups:   []Group{testStudent("ВФ", "ПИН", 2020, 1, models.GroupTypeBachelor)},
				WorkType: models.WorkTypeNone, LaborHours: 206,
				Plan: testPlan([2]int{15, 2}, testHours(hThesis, 255, hGek, 17),
					testRates(0.155183, 0.020731), nil, nil),
			},
			{ // почасовой фонд: бюджет / контракт это часы
				RowNum: 35, Term: models.TermSecond, Section: secHourly, Discipline: "Государственная экзаменационная комиссия",
				Groups:   []Group{testStudent("ВФ", "ПИН", 2020, 1, models.GroupTypeBachelor)},
				WorkType: models.WorkTypeM, LaborHours: 1,
				Plan: testPlan([2]int{15, 2}, testHours(hGek, 68), nil, testHourly(60, 8), nil),
			},
			{ // хвост после «Итого по кафедре»: без подраздела, второй семестр
				RowNum: 41, Term: models.TermSecond, Section: "", Discipline: "Государственный экзамен",
				Groups:   []Group{testStudent("ВФ", "СИБ", 2022, 1, models.GroupTypeMaster)},
				WorkType: models.WorkTypeM, LaborHours: 54,
				Plan: testPlan([2]int{8, 0}, testHours(hGek, 8), testRates(0.023505, 0), nil, nil),
			},
			{
				RowNum: 45, Term: models.TermSecond, Section: secHourly, Discipline: "Рецензия",
				Groups:   []Group{testStudent("ВФ", "СИБ", 2022, 1, models.GroupTypeMaster)},
				WorkType: models.WorkTypeM, LaborHours: 4,
				Plan: testPlan([2]int{8, 0}, testHours(hReview, 32), nil, testHourly(32, 0), nil),
			},
		},
	},
	{
		file: "increment.xls", format: FormatStudentsRates, rows: 3,
		want: []Row{
			{
				RowNum: 12, Term: models.TermFirst, Section: "Дисциплины магистров", Discipline: "Обработка выдуманных сигналов",
				Groups:   []Group{testStudent("ВФ", "ПИН", 2022, 1, models.GroupTypeMaster)},
				WorkType: models.WorkTypeDisciplinesV, LaborHours: 144,
				Plan: testPlan([2]int{-4, 0}, testHours(hLec, -18, hPrac, -26, hKsr, -4, hLab, -24, hPass, -1),
					testRates(-0.03134, 0), nil, nil),
			},
			{
				RowNum: 13, Term: models.TermFirst, Section: "Дисциплины магистров", Discipline: "Информатика",
				Groups:   []Group{testStudent("ВФ", "СИБ", 2023, 1, models.GroupTypeSpecialist)},
				WorkType: models.WorkTypeDisciplines, LaborHours: 180,
				Plan: testPlan([2]int{0, 2}, testHours(hLec, 18, hKsr, 4, hLab, 32, hExam, 3),
					testRates(0, 0.010838), nil, nil),
			},
			{
				RowNum: 18, Term: models.TermSecond, Section: secHourly, Discipline: "Рецензия",
				Groups:   []Group{testStudent("ВФ", "ПИН", 2022, 1, models.GroupTypeMaster)},
				WorkType: models.WorkTypeM, LaborHours: 4,
				Plan: testPlan([2]int{0, -1}, testHours(hReview, -4), nil, testHourly(0, -4), nil),
			},
		},
	},
	{
		file: "students_rub.xls", format: FormatStudentsRub, rows: 4,
		want: []Row{
			{
				RowNum: 12, Term: models.TermFirst, Section: "Дисциплины ПИН", Discipline: "Заочная защита информации",
				Groups:   []Group{testStudent("ВФ", "ПИН", 2020, 1, models.GroupTypeBachelorPartTimeAccelerated)},
				WorkType: models.WorkTypeP, LaborHours: 144,
				Plan: testPlan([2]int{0, -5}, testHours(hLec, -4, hKsr, -2, hLab, -4, hExam, -4, hControl, -3),
					nil, nil, testCost(-5610)),
			},
			{
				RowNum: 13, Term: models.TermFirst, Section: "Дисциплины ПИН", Discipline: "Сетевые вымыслы",
				Groups:   []Group{testStudent("ВФ", "СИБ", 2021, 1, models.GroupTypeBachelorEveningAccelerated)},
				WorkType: models.WorkTypeMiEN, LaborHours: 108,
				Plan: testPlan([2]int{0, 3}, testHours(hLec, 4, hPrac, 2, hKsr, 2, hPass, 1, hControl, 3),
					nil, nil, testCost(3960)),
			},
			{ // почасовой фонд в рублях: часов бюджет / контракт нет
				RowNum: 16, Term: models.TermFirst, Section: secHourly, Discipline: "Государственная экзаменационная комиссия",
				Groups:   []Group{testStudent("ВФ", "ПИН", 2020, 1, models.GroupTypeBachelorPartTimeAccelerated)},
				WorkType: models.WorkTypeNone, LaborHours: 1,
				Plan: testPlan([2]int{0, -5}, testHours(hGek, -20), nil, nil, testCost(-6600)),
			},
			{
				RowNum: 21, Term: models.TermSecond, Section: "Дисциплины магистров", Discipline: "Заочный семинар",
				Groups:   []Group{testStudent("ВФ", "ПИН", 2023, 1, models.GroupTypeMasterPartTime)},
				WorkType: models.WorkTypeDisciplines, LaborHours: 72,
				Plan: testPlan([2]int{0, 7}, testHours(hPrac, 10, hKsr, 2, hPass, 2), nil, nil, testCost(4620)),
			},
		},
	},
	{
		file: "postgraduate.xls", format: FormatPostgraduate, rows: 4,
		want: []Row{
			{ // год набора = 2023 − курс + 1
				RowNum: 12, Term: models.TermFirst, Section: "Дисциплины", Discipline: "Вымышленные технологии",
				Groups:   []Group{testPostgraduate("ПРГ", "ВК", "2.3.8.", 2022)},
				WorkType: models.WorkTypeDisciplinesV, LaborHours: 108,
				Plan: testPlan([2]int{1, 0}, testHours(hPrac, 32, hKsr, 7), testRates(0.014725, 0), nil, nil),
			},
			{
				RowNum: 15, Term: models.TermFirst, Section: "Дисциплины ПРГ", Discipline: "Научная деятельность",
				Groups:   []Group{testPostgraduate("ПРГ", "ВК", "2.3.8.", 2021)},
				WorkType: models.WorkTypeResearch, LaborHours: 792,
				Plan: testPlan([2]int{2, 1}, testHours(hKsr, 9, hPass, 1), testRates(0.059006, 0.019614), nil, nil),
			},
			{
				RowNum: 20, Term: models.TermSecond, Section: "ИГА", Discipline: "Руководство НКР",
				Groups:   []Group{testPostgraduate("СУИ", "ВК", "05.13.10", 2020)},
				WorkType: models.WorkTypeNone, LaborHours: 222,
				Plan: testPlan([2]int{0, 1}, testHours(hNkr, 41), testRates(0, 0.070939), nil, nil),
			},
			{ // после разрыва страницы
				RowNum: 30, Term: models.TermSecond, Section: secHourly, Discipline: "Рецензия",
				Groups:   []Group{testPostgraduate("СУИ", "ВК", "05.13.10", 2020)},
				WorkType: models.WorkTypeNone, LaborHours: 4,
				Plan: testPlan([2]int{0, 1}, testHours(hNkrRev, 4), nil, testHourly(0, 4), nil),
			},
		},
	},
}

func TestParse(t *testing.T) {
	for _, tc := range testCases {
		t.Run(tc.file, func(t *testing.T) {
			f := mustParse(t, tc.file)
			if f.Format != tc.format {
				t.Errorf("format = %d, want %d", f.Format, tc.format)
			}
			if len(f.Rows) != tc.rows {
				t.Errorf("rows = %d, want %d", len(f.Rows), tc.rows)
			}
			if len(f.Hash) != 64 {
				t.Errorf("hash = %q", f.Hash)
			}
			for _, want := range tc.want {
				i := slices.IndexFunc(f.Rows, func(r Row) bool { return r.RowNum == want.RowNum })
				if i < 0 {
					t.Errorf("row %d not parsed", want.RowNum)
					continue
				}
				if got := f.Rows[i]; !reflect.DeepEqual(got, want) {
					t.Errorf("row %d:\n got %+v\nwant %+v", want.RowNum, got, want)
				}
			}
		})
	}
}

func TestParseHash(t *testing.T) {
	f := mustParse(t, "students_rates.xls")

	t.Run("copy with other date stamp and title", func(t *testing.T) {
		if c := mustParse(t, "students_rates_copy.xls"); c.Hash != f.Hash {
			t.Errorf("copy hash %s != %s", c.Hash, f.Hash)
		}
	})

	t.Run("row order", func(t *testing.T) {
		rows := slices.Clone(f.Rows)
		rng := rand.New(rand.NewPCG(1, 2))
		for range 10 {
			rng.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
			// номера строк в хеш не входят
			for i := range rows {
				rows[i].RowNum = i
			}
			h, err := hashRows(rows)
			if err != nil {
				t.Fatal(err)
			}
			if h != f.Hash {
				t.Fatalf("hash after shuffle %s != %s", h, f.Hash)
			}
		}
	})

	t.Run("group order", func(t *testing.T) {
		rows := slices.Clone(f.Rows)
		rows[0].Groups = slices.Clone(rows[0].Groups)
		slices.Reverse(rows[0].Groups)
		if h, _ := hashRows(rows); h != f.Hash {
			t.Errorf("hash after group reverse %s != %s", h, f.Hash)
		}
	})

	t.Run("content matters", func(t *testing.T) {
		changes := map[string]func(r *Row){
			"discipline": func(r *Row) { r.Discipline += "!" },
			"term":       func(r *Row) { r.Term = models.TermSecond },
			"group":      func(r *Row) { r.Groups = r.Groups[:1] },
			"plan": func(r *Row) {
				r.Plan = r.Plan.Add(testPlan([2]int{1, 0}, nil, nil, nil, nil))
			},
		}
		for name, change := range changes {
			rows := slices.Clone(f.Rows)
			change(&rows[0])
			if h, _ := hashRows(rows); h == f.Hash {
				t.Errorf("%s: hash did not change", name)
			}
		}
	})

	// хеш только по данным, которые хранит сервис
	t.Run("not stored data does not matter", func(t *testing.T) {
		changes := map[string]func(r *Row){
			"section":         func(r *Row) { r.Section = "Дисциплины ПИН" },
			"discipline case": func(r *Row) { r.Discipline = strings.ToUpper(r.Discipline) },
			"faculty case": func(r *Row) {
				r.Groups = slices.Clone(r.Groups)
				r.Groups[0].Faculty = strings.ToLower(r.Groups[0].Faculty)
			},
			"repeated group": func(r *Row) { r.Groups = append(slices.Clone(r.Groups), r.Groups[0]) },
		}
		for name, change := range changes {
			rows := slices.Clone(f.Rows)
			change(&rows[0])
			if h, _ := hashRows(rows); h != f.Hash {
				t.Errorf("%s: hash changed", name)
			}
		}
	})
}

type testCellErr struct {
	cell string
	err  error
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		file string
		want []testCellErr
	}{
		{
			file: "errors.xls",
			want: []testCellErr{
				{"V7", ErrUnexpectedColumn},
				{"B13", ErrUnexpectedWorkType},
				{"D14", models.ErrUnexpectedGroupType},
				{"D15", ErrUnparsableGroupCell},
				{"F16", ErrUnparsableStudentsAmount},
				{"G17", ErrUnparsableHours},
				{"T18", ErrUnparsableRates},
				{"A20", ErrEmptyDisciplineCol},
				{"A21", ErrUnparsableRow},
				{"D22", ErrUnparsableGroupSequenceNumber},
				{"A23", ErrUnexpectedTerm},
				{"A24", ErrUnparsableRow},
				{"A26", models.ErrDuplicateRecordKey},
				{"A27", models.ErrDuplicateRecordKey},
			},
		},
		{
			file: "no_header.xls",
			want: []testCellErr{{"A1", ErrHeaderNotFound}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			f, err := testParse(t, tc.file)
			if f != nil {
				t.Errorf("file = %+v, want nil", f)
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("err = %v, want *ParseError", err)
			}
			got := make([]testCellErr, 0, len(pe.Cells()))
			for _, c := range pe.Cells() {
				got = append(got, testCellErr{c.Cell(), c.Err()})
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("cells:\n got %v\nwant %v", got, tc.want)
			}
			for _, w := range tc.want {
				if !errors.Is(err, w.err) {
					t.Errorf("errors.Is(err, %v) = false", w.err)
				}
			}
		})
	}
}

func TestParseCellDetails(t *testing.T) {
	_, err := testParse(t, "errors.xls")
	var pe *ParseError
	if !errors.As(err, &pe) {
		t.Fatal(err)
	}
	cells := pe.Cells()
	if c := cells[0]; c.Value() != "Примечание" || c.Term() != 0 {
		t.Errorf("header cell: %v", c)
	}
	if c := cells[1]; c.Value() != "Ж" || c.Term() != models.TermFirst {
		t.Errorf("work type cell: %v", c)
	}
}

func TestParseNotXLS(t *testing.T) {
	f, err := Parse([]byte("not an xls file"), testYear)
	if f != nil || !errors.Is(err, ErrCannotOpenXLS) {
		t.Fatalf("Parse = %v, %v; want ErrCannotOpenXLS", f, err)
	}
}

func TestCellName(t *testing.T) {
	cases := map[[2]int]string{{0, 0}: "A1", {11, 3}: "D12", {0, 25}: "Z1", {1, 26}: "AA2", {2, 701}: "ZZ3", {0, 702}: "AAA1"}
	for rc, want := range cases {
		if got := cellName(rc[0], rc[1]); got != want {
			t.Errorf("cellName(%d, %d) = %s, want %s", rc[0], rc[1], got, want)
		}
	}
}
