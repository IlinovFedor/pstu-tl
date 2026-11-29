package usecases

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

// Выдуманные РНК в testdata/rnk собирает testdata/rnk/gen

const rnkTestYear = 2023

func rnkTestParse(t *testing.T, name string) (*rnkFile, error) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "rnk", name))
	if err != nil {
		t.Fatal(err)
	}
	return parseRNK(data, rnkTestYear)
}

func rnkTestMustParse(t *testing.T, name string) *rnkFile {
	t.Helper()
	f, err := rnkTestParse(t, name)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return f
}

func rnkBC(budget, contract float64) *models.BudgetContract[float64] {
	bc := models.NewBudgetContract(budget, contract)
	return &bc
}

// rnkHH почасовые часы бюджет / контракт
func rnkHH(budget, contract int) *models.BudgetContract[int] {
	bc := models.NewBudgetContract(budget, contract)
	return &bc
}

// rnkH часы из пар (вид, часы)
func rnkH(pairs ...int) map[models.RecordType]int {
	h := map[models.RecordType]int{}
	for i := 0; i < len(pairs); i += 2 {
		h[models.RecordType(pairs[i])] = pairs[i+1]
	}
	return h
}

func rnkPlan(students [2]int, hours map[models.RecordType]int, rates *models.BudgetContract[float64], hourly *models.BudgetContract[int], cost *int) models.Plan {
	return models.NewPlan(models.NewBudgetContract(students[0], students[1]), hours, rates, hourly, cost)
}

func rnkStudent(faculty, spec string, year, number int, gt models.GroupType) rnkGroup {
	return rnkGroup{faculty: faculty, specialization: spec, yearOfEnrollment: year, sequenceNumber: number, groupType: gt}
}

func rnkPostgraduate(program, department, snr string, year int) rnkGroup {
	return rnkGroup{specialization: program, department: department, snr: snr, yearOfEnrollment: year,
		groupType: models.GroupTypePostgraduate}
}

func rnkCost(v int) *int { return &v }

type rnkTestCase struct {
	file   string
	format rnkFormat
	rows   int
	want   []rnkRow // конкретные строки, ищутся по rowNum
}

const (
	rnkLec      = int(models.RecordTypeLecture)
	rnkPrac     = int(models.RecordTypePractice)
	rnkKsr      = int(models.RecordTypeKsr)
	rnkLab      = int(models.RecordTypeLab)
	rnkExam     = int(models.RecordTypeExam)
	rnkPass     = int(models.RecordTypePass)
	rnkCourse   = int(models.RecordTypeCourseWork)
	rnkControl  = int(models.RecordTypeControlWork)
	rnkStudy    = int(models.RecordTypeStudyPractice)
	rnkThesis   = int(models.RecordTypeThesis)
	rnkGek      = int(models.RecordTypeGek)
	rnkReview   = int(models.RecordTypeThesisReview)
	rnkNkr      = int(models.RecordTypeResearchWork)
	rnkNkrRev   = int(models.RecordTypeResearchWorkReview)
	rnkSecHours = "ИГА (почасовой фонд)"
)

var rnkTestCases = []rnkTestCase{
	{
		file: "students_rates.xls", format: rnkFormatStudentsRates, rows: 9,
		want: []rnkRow{
			{ // поток 1,2б, номер и лишние пробелы в названии
				rowNum: 12, term: models.TermFirst, section: "Дисциплины", discipline: "Основы вымышленного программирования",
				groups: []rnkGroup{
					rnkStudent("ВФ", "ПИН", 2022, 1, models.GroupTypeBachelor),
					rnkStudent("ВФ", "ПИН", 2022, 2, models.GroupTypeBachelor),
				},
				workType: models.WorkTypeP, laborHours: 144,
				plan: rnkPlan([2]int{40, 5}, rnkH(rnkLec, 18, rnkPrac, 16, rnkKsr, 4, rnkLab, 36, rnkExam, 9),
					rnkBC(0.123456, 0.015432), nil, nil),
			},
			{ // несколько пробелов перед «-»
				rowNum: 13, term: models.TermFirst, section: "Дисциплины", discipline: "Теория вымысла",
				groups:   []rnkGroup{rnkStudent("ВФ", "СИБ", 2023, 1, models.GroupTypeBachelor)},
				workType: models.WorkTypeDisciplines, laborHours: 108,
				plan: rnkPlan([2]int{20, 0}, rnkH(rnkLec, 16, rnkKsr, 2, rnkLab, 32, rnkPass, 5),
					rnkBC(0.051234, 0), nil, nil),
			},
			{ // заочная группа, без пробела перед «-»
				rowNum: 16, term: models.TermFirst, section: "Дисциплины ПИН", discipline: "Заочное моделирование",
				groups:   []rnkGroup{rnkStudent("ВФ", "ПИН", 2021, 1, models.GroupTypeBachelorPartTime)},
				workType: models.WorkTypeMiEN, laborHours: 72,
				plan: rnkPlan([2]int{0, 12}, rnkH(rnkLec, 4, rnkPrac, 4, rnkKsr, 2, rnkExam, 3, rnkControl, 6),
					rnkBC(0, 0.021), nil, nil),
			},
			{ // после разрыва страницы подраздел и семестр сохраняются
				rowNum: 24, term: models.TermFirst, section: "Дисциплины ПИН", discipline: "Магистерский семинар",
				groups:   []rnkGroup{rnkStudent("ВФ", "ПИН", 2023, 1, models.GroupTypeMaster)},
				workType: models.WorkTypeDisciplinesV, laborHours: 144,
				plan: rnkPlan([2]int{10, 1}, rnkH(rnkPrac, 26, rnkKsr, 4, rnkPass, 3, rnkCourse, 10),
					rnkBC(0.041111, 0.004111), nil, nil),
			},
			{
				rowNum: 29, term: models.TermSecond, section: "Практики", discipline: "Учебная практика",
				groups:   []rnkGroup{rnkStudent("ВФ", "СИБ", 2022, 1, models.GroupTypeBachelor)},
				workType: models.WorkTypeP, laborHours: 216,
				plan: rnkPlan([2]int{20, 0}, rnkH(rnkStudy, 40), rnkBC(0.030303, 0), nil, nil),
			},
			{ // пустой «Тип»
				rowNum: 32, term: models.TermSecond, section: "ИГА", discipline: "Руководство ВКР+ГЭК",
				groups:   []rnkGroup{rnkStudent("ВФ", "ПИН", 2020, 1, models.GroupTypeBachelor)},
				workType: models.WorkTypeNone, laborHours: 206,
				plan: rnkPlan([2]int{15, 2}, rnkH(rnkThesis, 255, rnkGek, 17),
					rnkBC(0.155183, 0.020731), nil, nil),
			},
			{ // почасовой фонд: бюджет / контракт это часы
				rowNum: 35, term: models.TermSecond, section: rnkSecHours, discipline: "Государственная экзаменационная комиссия",
				groups:   []rnkGroup{rnkStudent("ВФ", "ПИН", 2020, 1, models.GroupTypeBachelor)},
				workType: models.WorkTypeM, laborHours: 1,
				plan: rnkPlan([2]int{15, 2}, rnkH(rnkGek, 68), nil, rnkHH(60, 8), nil),
			},
			{ // хвост после «Итого по кафедре»: без подраздела, второй семестр
				rowNum: 41, term: models.TermSecond, section: "", discipline: "Государственный экзамен",
				groups:   []rnkGroup{rnkStudent("ВФ", "СИБ", 2022, 1, models.GroupTypeMaster)},
				workType: models.WorkTypeM, laborHours: 54,
				plan: rnkPlan([2]int{8, 0}, rnkH(rnkGek, 8), rnkBC(0.023505, 0), nil, nil),
			},
			{
				rowNum: 45, term: models.TermSecond, section: rnkSecHours, discipline: "Рецензия",
				groups:   []rnkGroup{rnkStudent("ВФ", "СИБ", 2022, 1, models.GroupTypeMaster)},
				workType: models.WorkTypeM, laborHours: 4,
				plan: rnkPlan([2]int{8, 0}, rnkH(rnkReview, 32), nil, rnkHH(32, 0), nil),
			},
		},
	},
	{
		file: "increment.xls", format: rnkFormatStudentsRates, rows: 3,
		want: []rnkRow{
			{
				rowNum: 12, term: models.TermFirst, section: "Дисциплины магистров", discipline: "Обработка выдуманных сигналов",
				groups:   []rnkGroup{rnkStudent("ВФ", "ПИН", 2022, 1, models.GroupTypeMaster)},
				workType: models.WorkTypeDisciplinesV, laborHours: 144,
				plan: rnkPlan([2]int{-4, 0}, rnkH(rnkLec, -18, rnkPrac, -26, rnkKsr, -4, rnkLab, -24, rnkPass, -1),
					rnkBC(-0.03134, 0), nil, nil),
			},
			{
				rowNum: 13, term: models.TermFirst, section: "Дисциплины магистров", discipline: "Информатика",
				groups:   []rnkGroup{rnkStudent("ВФ", "СИБ", 2023, 1, models.GroupTypeSpecialist)},
				workType: models.WorkTypeDisciplines, laborHours: 180,
				plan: rnkPlan([2]int{0, 2}, rnkH(rnkLec, 18, rnkKsr, 4, rnkLab, 32, rnkExam, 3),
					rnkBC(0, 0.010838), nil, nil),
			},
			{
				rowNum: 18, term: models.TermSecond, section: rnkSecHours, discipline: "Рецензия",
				groups:   []rnkGroup{rnkStudent("ВФ", "ПИН", 2022, 1, models.GroupTypeMaster)},
				workType: models.WorkTypeM, laborHours: 4,
				plan: rnkPlan([2]int{0, -1}, rnkH(rnkReview, -4), nil, rnkHH(0, -4), nil),
			},
		},
	},
	{
		file: "students_rub.xls", format: rnkFormatStudentsRub, rows: 4,
		want: []rnkRow{
			{
				rowNum: 12, term: models.TermFirst, section: "Дисциплины ПИН", discipline: "Заочная защита информации",
				groups:   []rnkGroup{rnkStudent("ВФ", "ПИН", 2020, 1, models.GroupTypeBachelorPartTimeAccelerated)},
				workType: models.WorkTypeP, laborHours: 144,
				plan: rnkPlan([2]int{0, -5}, rnkH(rnkLec, -4, rnkKsr, -2, rnkLab, -4, rnkExam, -4, rnkControl, -3),
					nil, nil, rnkCost(-5610)),
			},
			{
				rowNum: 13, term: models.TermFirst, section: "Дисциплины ПИН", discipline: "Сетевые вымыслы",
				groups:   []rnkGroup{rnkStudent("ВФ", "СИБ", 2021, 1, models.GroupTypeSpecialistPartTime)},
				workType: models.WorkTypeMiEN, laborHours: 108,
				plan: rnkPlan([2]int{0, 3}, rnkH(rnkLec, 4, rnkPrac, 2, rnkKsr, 2, rnkPass, 1, rnkControl, 3),
					nil, nil, rnkCost(3960)),
			},
			{ // почасовой фонд в рублях: часов бюджет / контракт нет
				rowNum: 16, term: models.TermFirst, section: rnkSecHours, discipline: "Государственная экзаменационная комиссия",
				groups:   []rnkGroup{rnkStudent("ВФ", "ПИН", 2020, 1, models.GroupTypeBachelorPartTimeAccelerated)},
				workType: models.WorkTypeNone, laborHours: 1,
				plan: rnkPlan([2]int{0, -5}, rnkH(rnkGek, -20), nil, nil, rnkCost(-6600)),
			},
			{
				rowNum: 21, term: models.TermSecond, section: "Дисциплины магистров", discipline: "Заочный семинар",
				groups:   []rnkGroup{rnkStudent("ВФ", "ПИН", 2023, 1, models.GroupTypeMasterPartTime)},
				workType: models.WorkTypeDisciplines, laborHours: 72,
				plan: rnkPlan([2]int{0, 7}, rnkH(rnkPrac, 10, rnkKsr, 2, rnkPass, 2), nil, nil, rnkCost(4620)),
			},
		},
	},
	{
		file: "postgraduate.xls", format: rnkFormatPostgraduate, rows: 4,
		want: []rnkRow{
			{ // год набора = 2023 − курс + 1
				rowNum: 12, term: models.TermFirst, section: "Дисциплины", discipline: "Вымышленные технологии",
				groups:   []rnkGroup{rnkPostgraduate("ПРГ", "ВК", "2.3.8.", 2022)},
				workType: models.WorkTypeDisciplinesV, laborHours: 108,
				plan: rnkPlan([2]int{1, 0}, rnkH(rnkPrac, 32, rnkKsr, 7), rnkBC(0.014725, 0), nil, nil),
			},
			{
				rowNum: 15, term: models.TermFirst, section: "Дисциплины ПРГ", discipline: "Научная деятельность",
				groups:   []rnkGroup{rnkPostgraduate("ПРГ", "ВК", "2.3.8.", 2021)},
				workType: models.WorkTypeResearch, laborHours: 792,
				plan: rnkPlan([2]int{2, 1}, rnkH(rnkKsr, 9, rnkPass, 1), rnkBC(0.059006, 0.019614), nil, nil),
			},
			{
				rowNum: 20, term: models.TermSecond, section: "ИГА", discipline: "Руководство НКР",
				groups:   []rnkGroup{rnkPostgraduate("СУИ", "ВК", "05.13.10", 2020)},
				workType: models.WorkTypeNone, laborHours: 222,
				plan: rnkPlan([2]int{0, 1}, rnkH(rnkNkr, 41), rnkBC(0, 0.070939), nil, nil),
			},
			{ // после разрыва страницы
				rowNum: 30, term: models.TermSecond, section: rnkSecHours, discipline: "Рецензия",
				groups:   []rnkGroup{rnkPostgraduate("СУИ", "ВК", "05.13.10", 2020)},
				workType: models.WorkTypeNone, laborHours: 4,
				plan: rnkPlan([2]int{0, 1}, rnkH(rnkNkrRev, 4), nil, rnkHH(0, 4), nil),
			},
		},
	},
}

func TestParseRNK(t *testing.T) {
	for _, tc := range rnkTestCases {
		t.Run(tc.file, func(t *testing.T) {
			f := rnkTestMustParse(t, tc.file)
			if f.format != tc.format {
				t.Errorf("format = %d, want %d", f.format, tc.format)
			}
			if len(f.rows) != tc.rows {
				t.Errorf("rows = %d, want %d", len(f.rows), tc.rows)
			}
			if len(f.hash) != 64 {
				t.Errorf("hash = %q", f.hash)
			}
			for _, want := range tc.want {
				i := slices.IndexFunc(f.rows, func(r rnkRow) bool { return r.rowNum == want.rowNum })
				if i < 0 {
					t.Errorf("row %d not parsed", want.rowNum)
					continue
				}
				if got := f.rows[i]; !reflect.DeepEqual(got, want) {
					t.Errorf("row %d:\n got %+v\nwant %+v", want.rowNum, got, want)
				}
			}
		})
	}
}

func TestParseRNKHash(t *testing.T) {
	f := rnkTestMustParse(t, "students_rates.xls")

	t.Run("copy with other date stamp and title", func(t *testing.T) {
		if c := rnkTestMustParse(t, "students_rates_copy.xls"); c.hash != f.hash {
			t.Errorf("copy hash %s != %s", c.hash, f.hash)
		}
	})

	t.Run("row order", func(t *testing.T) {
		rows := slices.Clone(f.rows)
		rng := rand.New(rand.NewPCG(1, 2))
		for range 10 {
			rng.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
			// номера строк в хеш не входят
			for i := range rows {
				rows[i].rowNum = i
			}
			h, err := rnkHash(rows)
			if err != nil {
				t.Fatal(err)
			}
			if h != f.hash {
				t.Fatalf("hash after shuffle %s != %s", h, f.hash)
			}
		}
	})

	t.Run("group order", func(t *testing.T) {
		rows := slices.Clone(f.rows)
		rows[0].groups = slices.Clone(rows[0].groups)
		slices.Reverse(rows[0].groups)
		if h, _ := rnkHash(rows); h != f.hash {
			t.Errorf("hash after group reverse %s != %s", h, f.hash)
		}
	})

	t.Run("content matters", func(t *testing.T) {
		changes := map[string]func(r *rnkRow){
			"discipline": func(r *rnkRow) { r.discipline += "!" },
			"term":       func(r *rnkRow) { r.term = models.TermSecond },
			"group":      func(r *rnkRow) { r.groups = r.groups[:1] },
			"plan": func(r *rnkRow) {
				r.plan = r.plan.Add(rnkPlan([2]int{1, 0}, nil, nil, nil, nil))
			},
		}
		for name, change := range changes {
			rows := slices.Clone(f.rows)
			change(&rows[0])
			if h, _ := rnkHash(rows); h == f.hash {
				t.Errorf("%s: hash did not change", name)
			}
		}
	})

	// хеш только по данным, которые хранит сервис
	t.Run("not stored data does not matter", func(t *testing.T) {
		changes := map[string]func(r *rnkRow){
			"section":         func(r *rnkRow) { r.section = "Дисциплины ПИН" },
			"discipline case": func(r *rnkRow) { r.discipline = strings.ToUpper(r.discipline) },
			"faculty case": func(r *rnkRow) {
				r.groups = slices.Clone(r.groups)
				r.groups[0].faculty = strings.ToLower(r.groups[0].faculty)
			},
			"repeated group": func(r *rnkRow) { r.groups = append(slices.Clone(r.groups), r.groups[0]) },
		}
		for name, change := range changes {
			rows := slices.Clone(f.rows)
			change(&rows[0])
			if h, _ := rnkHash(rows); h != f.hash {
				t.Errorf("%s: hash changed", name)
			}
		}
	})
}

type rnkTestCellErr struct {
	cell string
	err  error
}

func TestParseRNKErrors(t *testing.T) {
	cases := []struct {
		file string
		want []rnkTestCellErr
	}{
		{
			file: "errors.xls",
			want: []rnkTestCellErr{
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
			want: []rnkTestCellErr{{"A1", ErrHeaderNotFound}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			f, err := rnkTestParse(t, tc.file)
			if f != nil {
				t.Errorf("file = %+v, want nil", f)
			}
			var pe *ParseError
			if !errors.As(err, &pe) {
				t.Fatalf("err = %v, want *ParseError", err)
			}
			got := make([]rnkTestCellErr, 0, len(pe.Cells()))
			for _, c := range pe.Cells() {
				got = append(got, rnkTestCellErr{c.Cell(), c.Err()})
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

func TestParseRNKCellDetails(t *testing.T) {
	_, err := rnkTestParse(t, "errors.xls")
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

func TestParseRNKNotXLS(t *testing.T) {
	f, err := parseRNK([]byte("not an xls file"), rnkTestYear)
	if f != nil || !errors.Is(err, ErrCannotOpenXLS) {
		t.Fatalf("parseRNK = %v, %v; want ErrCannotOpenXLS", f, err)
	}
}

func TestRNKCellName(t *testing.T) {
	cases := map[[2]int]string{{0, 0}: "A1", {11, 3}: "D12", {0, 25}: "Z1", {1, 26}: "AA2", {2, 701}: "ZZ3", {0, 702}: "AAA1"}
	for rc, want := range cases {
		if got := rnkCellName(rc[0], rc[1]); got != want {
			t.Errorf("rnkCellName(%d, %d) = %s, want %s", rc[0], rc[1], got, want)
		}
	}
}
