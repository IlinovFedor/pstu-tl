package chess

import (
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/IlinovFedor/pstu-tl/internal/chess/chesstest"
	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Все данные выдуманы

const autumn, spring = chesstest.Autumn, chesstest.Spring

// book шахматка для тестов (chesstest.Book) с разбором
type book struct {
	*chesstest.Book
}

func newBook(t *testing.T) *book {
	t.Helper()
	return &book{chesstest.NewBook(t)}
}

func (b *book) parse(opts Options) (*File, error) {
	return Parse(b.Bytes(), opts)
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func ptr[T any](v T) *T { return &v }

func TestParse_Rows(t *testing.T) {
	file, err := newBook(t).parse(Options{})
	must(t, err)

	rows := []Row{
		{
			RowNum: 12, Sheet: autumn, Term: models.TermFirst, Discipline: "Информатика",
			Groups: []Group{
				{"ЭТФ", "РИС", 2021, 1, models.GroupTypeBachelorPartTime},
				{"ЭТФ", "РИС", 2021, 2, models.GroupTypeBachelorPartTime},
			},
			Subgroup: models.SubgroupTypeFirst, Students: 25, RecordType: models.RecordTypeLab, Hours: 32,
			Stream: ptr(3), Building: "гл.", Classroom: "101",
			Requirements: models.RequirementInteractiveBoard | models.RequirementMultimedia,
			Comment:      "после пар", BeforeWeek1: 2, BeforeWeek2: 4, AfterWeek1: 0, AfterWeek2: 2,
		},
		{
			RowNum: 14, Sheet: autumn, Term: models.TermFirst, Discipline: "Базы данных",
			Groups:   []Group{{"ЭТФ", "АСУ9", 2022, 1, models.GroupTypeMaster}},
			Students: 18, RecordType: models.RecordTypeThesis, Hours: 8,
		},
		{
			RowNum: 12, Sheet: spring, Term: models.TermSecond, Discipline: "Сети",
			Groups:   []Group{{"СФ", "МАУС", 2023, 3, models.GroupTypeSpecialist}},
			Subgroup: models.SubgroupTypeSecond, Students: 10, RecordType: models.RecordTypeExam, Hours: 7,
		},
	}
	if !reflect.DeepEqual(file.Rows, rows) {
		t.Fatalf("rows:\n got %+v\nwant %+v", file.Rows, rows)
	}
	if file.Hash == "" {
		t.Fatal("hash must be set")
	}
}

func TestParse_Catalogs(t *testing.T) {
	file, err := newBook(t).parse(Options{})
	must(t, err)

	buildings := []Building{
		{Name: "гл.", Classrooms: []string{"101", "102"}},
		{Name: "к.А (ЭТФ)", Classrooms: []string{"05", "317-б"}},
	}
	if !reflect.DeepEqual(file.Buildings, buildings) {
		t.Fatalf("buildings: %+v", file.Buildings)
	}
	// преподаватели из заголовков обоих листов, вакансии пропущены, один преподаватель на двух листах - один
	teachers := []Teacher{
		{"Сидоров С. С.", models.UserRoleAssociateProfessor},
		{"Кузнецов К. К.", models.UserRoleDepartmentHead},
		{"Смирнов А. Б.", models.UserRoleSeniorLecturer},
	}
	if !reflect.DeepEqual(file.Teachers, teachers) {
		t.Fatalf("teachers: %+v", file.Teachers)
	}

	// справочники строк в порядке появления, без повторов
	if want := []string{"Информатика", "Базы данных", "Сети"}; !reflect.DeepEqual(file.Disciplines, want) {
		t.Fatalf("disciplines: %+v", file.Disciplines)
	}
	if want := []string{"ЭТФ", "СФ"}; !reflect.DeepEqual(file.Faculties, want) {
		t.Fatalf("faculties: %+v", file.Faculties)
	}
	if want := []string{"РИС", "АСУ9", "МАУС"}; !reflect.DeepEqual(file.Specializations, want) {
		t.Fatalf("specializations: %+v", file.Specializations)
	}
	groups := []Group{
		{"ЭТФ", "РИС", 2021, 1, models.GroupTypeBachelorPartTime},
		{"ЭТФ", "РИС", 2021, 2, models.GroupTypeBachelorPartTime},
		{"ЭТФ", "АСУ9", 2022, 1, models.GroupTypeMaster},
		{"СФ", "МАУС", 2023, 3, models.GroupTypeSpecialist},
	}
	if !reflect.DeepEqual(file.Groups, groups) {
		t.Fatalf("groups: %+v", file.Groups)
	}
}

// TestParse_CatalogSpelling имена в написании файла: точные повторы убираются, варианты регистра остаются
// для БД, ссылки строк берут написание КорпусMap
func TestParse_CatalogSpelling(t *testing.T) {
	b := newBook(t)
	// повтор в справочнике: та же строка корпуса
	b.Row(sheetBuildings, 3, "A", "гл.", "Корпус1", "102", "103")
	// ссылки строки в другом регистре
	b.Set(autumn, "I12", "ГЛ.")
	b.Set(autumn, "J12", "103")
	// та же дисциплина в другом регистре и с лишними пробелами
	b.Set(spring, "A12", "  информатика ")
	b.Set(spring, "B12", "этф   РИС -21-1бз")
	file, err := b.parse(Options{})
	must(t, err)

	if want := []string{"101", "102", "103"}; len(file.Buildings) != 2 || !reflect.DeepEqual(file.Buildings[0].Classrooms, want) {
		t.Fatalf("buildings: %+v", file.Buildings)
	}
	if len(file.Teachers) != 3 {
		t.Fatalf("teachers: %+v", file.Teachers)
	}
	if r := file.Rows[0]; r.Building != "гл." || r.Classroom != "103" {
		t.Fatalf("classroom: %q %q", r.Building, r.Classroom)
	}
	if want := []string{"Информатика", "Базы данных", "информатика"}; !reflect.DeepEqual(file.Disciplines, want) {
		t.Fatalf("disciplines: %+v", file.Disciplines)
	}
	if want := []string{"ЭТФ", "этф"}; !reflect.DeepEqual(file.Faculties, want) {
		t.Fatalf("faculties: %+v", file.Faculties)
	}
}

func TestParse_TeacherHours(t *testing.T) {
	withHours := func(t *testing.T) *book {
		b := newBook(t)
		// R - Сидоров, S - вакансия, T - Кузнецов (0), U - Смирнов, V - вакансия-формула
		b.Row(autumn, 12, "R", 20, 5, 0, 12, 7)
		b.Row(spring, 12, "R", "", "", 7)
		return b
	}

	file, err := withHours(t).parse(Options{TeacherHours: true})
	must(t, err)
	want := [][]TeacherHours{
		{{"Сидоров С. С.", 20, "R12"}, {"Смирнов А. Б.", 12, "U12"}},
		nil,
		{{"Кузнецов К. К.", 7, "T12"}},
	}
	for i, r := range file.Rows {
		if !reflect.DeepEqual(r.Teachers, want[i]) {
			t.Fatalf("row %d teachers: %+v", r.RowNum, r.Teachers)
		}
	}

	// без флага часы не читаются: мусор в них не ошибка
	b := withHours(t)
	b.Set(autumn, "R14", "мусор")
	b.Set(autumn, "W14", "мусор")
	off, err := b.parse(Options{})
	must(t, err)
	for _, r := range off.Rows {
		if r.Teachers != nil {
			t.Fatalf("teachers without option: %+v", r.Teachers)
		}
	}
	if off.Hash != file.Hash {
		t.Fatal("teacher hours must not change the hash")
	}
}

func TestParse_CellErrors(t *testing.T) {
	cases := []struct {
		name   string
		opts   Options
		mutate func(b *book)
		err    error
		sheet  string
		cell   string
	}{
		{"empty discipline", Options{}, func(b *book) { b.Set(autumn, "A14", "") }, ErrEmptyDiscipline, autumn, "A14"},
		{"bad group", Options{}, func(b *book) { b.Set(autumn, "B14", "РИС-21") }, ErrUnparsableGroupCell, autumn, "B14"},
		{"postgraduate group", Options{}, func(b *book) { b.Set(autumn, "B14", "ЭТФ ИИС -21-1а") }, ErrUnexpectedGroupType, autumn, "B14"},
		{"subgroup", Options{}, func(b *book) { b.Set(autumn, "D14", 3) }, ErrUnexpectedSubgroup, autumn, "D14"},
		{"record type", Options{}, func(b *book) { b.Set(spring, "E12", "Семинар") }, ErrUnexpectedRecordType, spring, "E12"},
		{"fractional hours", Options{}, func(b *book) { b.Set(autumn, "F14", 1.5) }, ErrUnparsableNumber, autumn, "F14"},
		{"negative students", Options{}, func(b *book) { b.Set(autumn, "C14", -1) }, ErrUnparsableNumber, autumn, "C14"},
		{"empty hours", Options{}, func(b *book) { b.Set(autumn, "F14", "") }, ErrUnparsableNumber, autumn, "F14"},
		{"stream", Options{}, func(b *book) { b.Set(autumn, "H14", "первый") }, ErrUnparsableNumber, autumn, "H14"},
		{"week 2", Options{}, func(b *book) { b.Set(autumn, "P14", "x") }, ErrUnparsableNumber, autumn, "P14"},
		{"requirement", Options{}, func(b *book) { b.Set(autumn, "K14", "ИД, ХЗ") }, ErrUnexpectedRequirement, autumn, "K14"},
		{"unknown building", Options{}, func(b *book) { b.Set(autumn, "I12", "к.Я") }, ErrUnknownBuilding, autumn, "I12"},
		{"classroom of other building", Options{}, func(b *book) { b.Set(autumn, "J12", "05") }, ErrUnknownClassroom, autumn, "J12"},
		{"building without classroom", Options{}, func(b *book) { b.Set(autumn, "J12", "") }, ErrIncompleteClassroom, autumn, "J12"},
		{"classroom without building", Options{}, func(b *book) { b.Set(autumn, "I12", "") }, ErrIncompleteClassroom, autumn, "I12"},
		{"unknown job prefix", Options{}, func(b *book) { b.Set(autumn, "U1", "Лаборант Х. Х.") }, ErrUnexpectedJob, autumn, "U1"},
		{"job without name", Options{}, func(b *book) { b.Set(spring, "U1", "Доц.") }, ErrUnexpectedJob, spring, "U1"},
		{"name without job", Options{}, func(b *book) { b.Set(spring, "U1", "Смирнов А. Б.") }, ErrUnexpectedJob, spring, "U1"},
		{"conflicting job", Options{}, func(b *book) { b.Set(spring, "U1", "Доц. Смирнов А. Б.") }, ErrConflictingJob, spring, "U1"},
		{"conflicting job, other case", Options{}, func(b *book) { b.Set(spring, "R1", "Проф. СИДОРОВ С. С.") }, ErrConflictingJob, spring, "R1"},
		{"missing column", Options{}, func(b *book) { b.Set(spring, "L6", "") }, ErrMissingColumn, spring, "A6"},
		{"duplicate teacher", Options{}, func(b *book) { b.Set(autumn, "W1", "Доц. Сидоров С. С.") }, ErrDuplicateTeacherColumn, autumn, "W1"},
		{"duplicate teacher, other case", Options{}, func(b *book) { b.Set(autumn, "W1", "Доц. сидоров с. с.") }, ErrDuplicateTeacherColumn, autumn, "W1"},
		{"hours without teacher", Options{TeacherHours: true}, func(b *book) { b.Set(autumn, "W14", 4) }, ErrUnknownTeacher, autumn, "W14"},
		{"fractional teacher hours", Options{TeacherHours: true}, func(b *book) { b.Set(autumn, "R14", 0.5) }, ErrUnparsableNumber, autumn, "R14"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := newBook(t)
			tc.mutate(b)
			_, err := b.parse(tc.opts)
			var pe *ParseError
			if !errors.As(err, &pe) || !errors.Is(err, tc.err) {
				t.Fatalf("want %v, got %v", tc.err, err)
			}
			for _, c := range pe.Cells() {
				if errors.Is(c, tc.err) && c.Sheet() == tc.sheet && c.Cell() == tc.cell {
					return
				}
			}
			t.Fatalf("no %v at %s!%s: %v", tc.err, tc.sheet, tc.cell, err)
		})
	}
}

func TestParse_CollectsAllErrors(t *testing.T) {
	b := newBook(t)
	b.Set(autumn, "E12", "Семинар")
	b.Set(autumn, "B14", "РИС-21")
	b.Set(spring, "F12", 1.5)
	_, err := b.parse(Options{})
	var pe *ParseError
	if !errors.As(err, &pe) || len(pe.Cells()) != 3 {
		t.Fatalf("want 3 cell errors, got %v", err)
	}
}

func TestParse_FileErrors(t *testing.T) {
	if _, err := Parse([]byte("not a workbook"), Options{}); !errors.Is(err, ErrCannotOpen) {
		t.Fatalf("garbage: %v", err)
	}

	b := newBook(t)
	must(t, b.File.DeleteSheet(sheetBuildings))
	if _, err := b.parse(Options{}); !errors.Is(err, ErrSheetNotFound) {
		t.Fatalf("missing sheet: %v", err)
	}

	b = newBook(t)
	b.Set(spring, "A6", "Дисциплина")
	if _, err := b.parse(Options{}); !errors.Is(err, ErrHeaderNotFound) {
		t.Fatalf("missing header: %v", err)
	}
}

func TestParse_Hash(t *testing.T) {
	base, err := newBook(t).parse(Options{})
	must(t, err)

	// те же строки в другом порядке и на других строках листа, справочник в другом порядке
	moved := newBook(t)
	for _, c := range []string{"A", "B", "C", "D", "E", "F", "H", "I", "J", "K", "L", "M", "N", "O", "P"} {
		v12, _ := moved.File.GetCellValue(autumn, c+"12")
		v14, _ := moved.File.GetCellValue(autumn, c+"14")
		moved.Set(autumn, c+"20", v12)
		moved.Set(autumn, c+"12", v14)
		moved.Set(autumn, c+"14", "")
	}
	moved.Set(autumn, "A13", "")
	moved.Row(sheetBuildings, 1, "C", "102", "101")
	got, err := moved.parse(Options{})
	must(t, err)
	if got.Rows[0].RowNum != 12 || got.Rows[1].RowNum != 20 {
		t.Fatalf("rows must move: %+v", got.Rows)
	}
	if got.Hash != base.Hash {
		t.Fatal("hash must not depend on row and catalog order")
	}

	// справочники в хеш не входят
	catalogs := newBook(t)
	catalogs.Row(sheetBuildings, 3, "A", "нов.", "Корпус3", "1")
	catalogs.Row(chesstest.SheetDepartments, 4, "A", "НОВ", "Кафедра4", "Асс. Новиков Н. Н.")
	got, err = catalogs.parse(Options{})
	must(t, err)
	if got.Hash != base.Hash {
		t.Fatal("hash must not depend on catalogs")
	}

	b := newBook(t)
	b.Set(autumn, "F14", 9)
	changed, err := b.parse(Options{})
	must(t, err)
	if changed.Hash == base.Hash {
		t.Fatal("hash must change with data")
	}
}

// TestParse_RealFiles настоящие шахматки из test_data (не в git); без них тест пропускается
func TestParse_RealFiles(t *testing.T) {
	const dir = "../../../test_data/НАГРУЗКА_на_КАФЕДРЕ/Нагрузка_2023_2024/"
	for _, tc := range []struct {
		path      string
		withHours bool
	}{
		{dir + "Данные_УМУ/Кафедра_ИТАС_Шахматка.xlsm", false},
		{dir + "От_Яруллина/08_06_23_Шахматка_и_Инд_Нагрузки/Кафедра_ИТАС_2023-06-08.xlsm", true},
	} {
		data, err := os.ReadFile(tc.path)
		if err != nil {
			t.Skipf("no test data: %v", err)
		}
		file, err := Parse(data, Options{TeacherHours: true})
		must(t, err)
		if len(file.Buildings) != 17 || len(file.Rows) != 2327 {
			t.Fatalf("%s: buildings %d, rows %d", tc.path, len(file.Buildings), len(file.Rows))
		}
		hours := 0
		for _, r := range file.Rows {
			for _, th := range r.Teachers {
				hours += th.Hours
			}
		}
		if (hours > 0) != tc.withHours {
			t.Fatalf("%s: teacher hours %d", tc.path, hours)
		}
	}
}

// TestParse_TeachersFromHeaders заголовки читаются без Options.TeacherHours, имена сравниваются без учёта
// регистра и ё/е, одинаковое имя на двух листах - один преподаватель
func TestParse_TeachersFromHeaders(t *testing.T) {
	b := newBook(t)
	b.Row(autumn, 1, "W", "Асс. Фёдоров Ф. Ф.", "Декан Петров  П. П.", "Проф. Орлов О. О.")
	b.Row(spring, 1, "R", "доц. СИДОРОВ С. С.", "", "", "", "", "Асс. Федоров Ф. Ф.")
	b.Set(spring, "X1", "Декан Петров П. П.")
	file, err := b.parse(Options{})
	must(t, err)
	want := []Teacher{
		{"Сидоров С. С.", models.UserRoleAssociateProfessor},
		{"Кузнецов К. К.", models.UserRoleDepartmentHead},
		{"Смирнов А. Б.", models.UserRoleSeniorLecturer},
		{"Фёдоров Ф. Ф.", models.UserRoleAssistant},
		{"Петров П. П.", models.UserRoleDean},
		{"Орлов О. О.", models.UserRoleProfessor},
	}
	if !reflect.DeepEqual(file.Teachers, want) {
		t.Fatalf("teachers: %+v", file.Teachers)
	}
}

// TestParse_VacancyColumns вакансии не попадают в File.Teachers; пустой заголовок без формулы вакансий
// остаётся колонкой без имени
func TestParse_VacancyColumns(t *testing.T) {
	b := newBook(t)
	b.Set(autumn, "W1", "Вакансия 7")
	file, err := b.parse(Options{TeacherHours: true})
	must(t, err)
	if len(file.Teachers) != 3 {
		t.Fatalf("teachers: %+v", file.Teachers)
	}

	b = newBook(t)
	b.Set(autumn, "X14", 3) // X1 пуст и без формулы
	if _, err := b.parse(Options{TeacherHours: true}); !errors.Is(err, ErrUnknownTeacher) {
		t.Fatalf("hours in nameless column: %v", err)
	}
	b = newBook(t)
	b.Set(autumn, "V14", 3) // V1 - формула на лист «Вакансии»
	if _, err := b.parse(Options{TeacherHours: true}); err != nil {
		t.Fatalf("hours in vacancy column: %v", err)
	}
}

// TestParse_HashValues хеш книги chesstest зафиксирован: он не должен меняться при правках разбора
func TestParse_HashValues(t *testing.T) {
	const want = "0d13891950e201bd2b4c7860c1fadfd21ccaf8a686684a860aa52a770d724659"
	for _, opts := range []Options{{}, {TeacherHours: true}} {
		file, err := newBook(t).parse(opts)
		must(t, err)
		if file.Hash != want {
			t.Fatalf("hash %+v: %s", opts, file.Hash)
		}
	}
}
