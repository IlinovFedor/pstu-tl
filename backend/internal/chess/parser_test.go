package chess

import (
	"errors"
	"os"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Все данные выдуманы

const autumn, spring = "Осенний семестр", "Весенний семестр"

// book шахматка для тестов: справочники, оба листа семестров, по строке данных на лист
type book struct {
	t *testing.T
	f *excelize.File
}

func newBook(t *testing.T) *book {
	t.Helper()
	b := &book{t: t, f: excelize.NewFile()}
	must(t, b.f.SetSheetName("Sheet1", sheetBuildings))
	b.row(sheetBuildings, 1, "A", "гл.", "Корпус1", "101", "102")
	b.row(sheetBuildings, 2, "A", "к.А (ЭТФ)", "Корпус2", "05", "317-б")
	b.sheet(sheetDepartments)
	b.row(sheetDepartments, 1, "A", "АТ", "Кафедра1", "Асс. Иванов И. И.", "Декан Петров П. П.", "Вакансия 1")
	b.row(sheetDepartments, 2, "A", "ТЕСТ", "Кафедра2", "Доц. Сидоров С. С.", "Зав. каф. Кузнецов К. К.",
		"Ст. пр. Смирнов А. Б.", "Вакансия В.")
	b.row(sheetDepartments, 3, "A", "ПУСТ", "Кафедра3", "Вакансия 2")
	// листы 1С с GUID: парсер их не открывает
	b.sheet("КорпусPKMap")
	b.row("КорпусPKMap", 1, "A", "гл.", "КорпусPK1", "{05103526-c36c-44bd-bced-bcc9fc2d03c4}")
	for _, s := range []string{sheetBuildings, sheetDepartments, "КорпусPKMap"} {
		must(t, b.f.SetSheetVisible(s, false))
	}

	for _, s := range []string{autumn, spring} {
		b.sheet(s)
		b.row(s, 1, "A", "ПНИПУ", "РАСПРЕДЕЛЕНИЕ УЧЕБНОЙ НАГРУЗКИ")
		// R - S - T - U - V: преподаватель, вакансия, преподаватель, преподаватель, вакансия-формула
		b.row(s, 1, "R", "Доц. Сидоров С. С.", "Вакансия В.", "Зав. каф. Кузнецов К. К.", "Ст. пр. Смирнов А. Б.")
		must(t, b.f.SetCellFormula(s, "V1", "Вакансии!C5"))
		b.row(s, 2, "A", "Факультет: Электротехнический (ЭТФ)")
		b.row(s, 3, "A", `Кафедра: Кафедра "Тестовая" (ТЕСТ)`)
		b.row(s, 6, "A", "Наименование дисциплины", "Факультет,\nгруппа", "Кол. студ.", "Подгруппа", "Виды занятий",
			"Кол-во часов", "Сумма часов", "№ потока", "Корпус", "Аудитория", "Требования к аудитории *",
			"Комментарий", "До смены\nрасписания", "", "После смены\nрасписания", "", "PK")
		b.row(s, 7, "M", "1 нед", "2 нед", "1 нед", "2 нед")
		must(t, b.f.SetCellFormula(s, "R8", "SUM(R10:R100)"))
		b.row(s, 11, "A", "Дисциплины")
	}
	// полная строка: все поля, две группы, подгруппа
	b.row(autumn, 12, "A", "Информатика", "ЭТФ   РИС -21-1,2бз", 25, 1, "Лаб", 32, "", 3, "гл.", "101", "ИД, МА",
		"  после пар  ", 2, 4, "", 2, "{92c19b64-b893-44e0-bc9a-4c7e4e289763}")
	b.row(autumn, 13, "A", "Дисциплины специальности 23100001.62 (РИС  б)")
	// минимальная строка
	b.row(autumn, 14, "A", "Базы  данных", "ЭТФ   АСУ9-22-1м", 18, "", "РукВКР", 8)
	b.row(spring, 12, "A", "Сети", "СФ   МАУС-23-3с", 10, 2, "Экз", 7)
	return b
}

func (b *book) sheet(name string) {
	b.t.Helper()
	_, err := b.f.NewSheet(name)
	must(b.t, err)
}

// row пишет значения подряд с колонки col; пустая строка - пропуск
func (b *book) row(sheet string, r int, col string, values ...any) {
	b.t.Helper()
	c, err := excelize.ColumnNameToNumber(col)
	must(b.t, err)
	for i, v := range values {
		if v == "" {
			continue
		}
		name, _ := excelize.CoordinatesToCellName(c+i, r)
		must(b.t, b.f.SetCellValue(sheet, name, v))
	}
}

func (b *book) set(sheet, cell string, v any) {
	b.t.Helper()
	must(b.t, b.f.SetCellValue(sheet, cell, v))
}

func (b *book) bytes() []byte {
	b.t.Helper()
	buf, err := b.f.WriteToBuffer()
	must(b.t, err)
	return buf.Bytes()
}

func (b *book) parse(opts Options) (*File, error) {
	b.t.Helper()
	return Parse(b.bytes(), opts)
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

	if file.Department != "ТЕСТ" {
		t.Fatalf("department: %q", file.Department)
	}
	buildings := []Building{
		{Name: "гл.", Classrooms: []string{"101", "102"}},
		{Name: "к.А (ЭТФ)", Classrooms: []string{"05", "317-б"}},
	}
	if !reflect.DeepEqual(file.Buildings, buildings) {
		t.Fatalf("buildings: %+v", file.Buildings)
	}
	// все кафедры, декан тоже, без вакансий
	teachers := []Teacher{
		{"АТ", "Иванов И. И.", models.UserRoleAssistant},
		{"АТ", "Петров П. П.", models.UserRoleDean},
		{"ТЕСТ", "Сидоров С. С.", models.UserRoleAssociateProfessor},
		{"ТЕСТ", "Кузнецов К. К.", models.UserRoleDepartmentHead},
		{"ТЕСТ", "Смирнов А. Б.", models.UserRoleSeniorLecturer},
	}
	if !reflect.DeepEqual(file.Teachers, teachers) {
		t.Fatalf("teachers: %+v", file.Teachers)
	}
	// кафедра с одними вакансиями тоже
	if want := []string{"АТ", "ТЕСТ", "ПУСТ"}; !reflect.DeepEqual(file.Departments, want) {
		t.Fatalf("departments: %+v", file.Departments)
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
// для БД, ссылки строк берут написание листов-справочников
func TestParse_CatalogSpelling(t *testing.T) {
	b := newBook(t)
	// повторы в справочниках: та же строка корпуса, тот же преподаватель, та же кафедра
	b.row(sheetBuildings, 3, "A", "гл.", "Корпус1", "102", "103")
	b.row(sheetDepartments, 4, "A", "ТЕСТ", "Кафедра2", "Доц. Сидоров С. С.")
	// ссылки строки в другом регистре, кафедра файла тоже
	b.set(autumn, "I12", "ГЛ.")
	b.set(autumn, "J12", "103")
	b.set(spring, "A3", `Кафедра: Кафедра "Тестовая" (тест)`)
	// та же дисциплина в другом регистре и с лишними пробелами
	b.set(spring, "A12", "  информатика ")
	b.set(spring, "B12", "этф   РИС -21-1бз")
	file, err := b.parse(Options{})
	must(t, err)

	if want := []string{"101", "102", "103"}; len(file.Buildings) != 2 || !reflect.DeepEqual(file.Buildings[0].Classrooms, want) {
		t.Fatalf("buildings: %+v", file.Buildings)
	}
	if len(file.Teachers) != 5 {
		t.Fatalf("teachers: %+v", file.Teachers)
	}
	if want := []string{"АТ", "ТЕСТ", "ПУСТ"}; !reflect.DeepEqual(file.Departments, want) {
		t.Fatalf("departments: %+v", file.Departments)
	}
	if file.Department != "ТЕСТ" {
		t.Fatalf("department: %q", file.Department)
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
		b.row(autumn, 12, "R", 20, 5, 0, 12, 7)
		b.row(spring, 12, "R", "", "", 7)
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

	// без флага колонки преподавателей не читаются вовсе: мусор в них не ошибка
	b := withHours(t)
	b.set(autumn, "R14", "мусор")
	b.set(autumn, "W1", "Доц. Незнакомов Н. Н.")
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
		{"empty discipline", Options{}, func(b *book) { b.set(autumn, "A14", "") }, ErrEmptyDiscipline, autumn, "A14"},
		{"bad group", Options{}, func(b *book) { b.set(autumn, "B14", "РИС-21") }, ErrUnparsableGroupCell, autumn, "B14"},
		{"postgraduate group", Options{}, func(b *book) { b.set(autumn, "B14", "ЭТФ ИИС -21-1а") }, ErrUnexpectedGroupType, autumn, "B14"},
		{"subgroup", Options{}, func(b *book) { b.set(autumn, "D14", 3) }, ErrUnexpectedSubgroup, autumn, "D14"},
		{"record type", Options{}, func(b *book) { b.set(spring, "E12", "Семинар") }, ErrUnexpectedRecordType, spring, "E12"},
		{"fractional hours", Options{}, func(b *book) { b.set(autumn, "F14", 1.5) }, ErrUnparsableNumber, autumn, "F14"},
		{"negative students", Options{}, func(b *book) { b.set(autumn, "C14", -1) }, ErrUnparsableNumber, autumn, "C14"},
		{"empty hours", Options{}, func(b *book) { b.set(autumn, "F14", "") }, ErrUnparsableNumber, autumn, "F14"},
		{"stream", Options{}, func(b *book) { b.set(autumn, "H14", "первый") }, ErrUnparsableNumber, autumn, "H14"},
		{"week 2", Options{}, func(b *book) { b.set(autumn, "P14", "x") }, ErrUnparsableNumber, autumn, "P14"},
		{"requirement", Options{}, func(b *book) { b.set(autumn, "K14", "ИД, ХЗ") }, ErrUnexpectedRequirement, autumn, "K14"},
		{"unknown building", Options{}, func(b *book) { b.set(autumn, "I12", "к.Я") }, ErrUnknownBuilding, autumn, "I12"},
		{"classroom of other building", Options{}, func(b *book) { b.set(autumn, "J12", "05") }, ErrUnknownClassroom, autumn, "J12"},
		{"building without classroom", Options{}, func(b *book) { b.set(autumn, "J12", "") }, ErrIncompleteClassroom, autumn, "J12"},
		{"classroom without building", Options{}, func(b *book) { b.set(autumn, "I12", "") }, ErrIncompleteClassroom, autumn, "I12"},
		{"unexpected job", Options{}, func(b *book) { b.set(sheetDepartments, "D1", "Лаборант Х. Х.") }, ErrUnexpectedJob, sheetDepartments, "D1"},
		{"unknown department", Options{}, func(b *book) { b.set(spring, "A3", "Кафедра: (ЧУЖАЯ)") }, ErrUnknownDepartment, spring, "A3"},
		{"missing column", Options{}, func(b *book) { b.set(spring, "L6", "") }, ErrMissingColumn, spring, "A6"},
		{"unknown teacher", Options{TeacherHours: true}, func(b *book) { b.set(autumn, "U1", "Доц. Незнакомов Н. Н.") }, ErrUnknownTeacher, autumn, "U1"},
		{"teacher of other department", Options{TeacherHours: true}, func(b *book) { b.set(autumn, "U1", "Асс. Иванов И. И.") }, ErrUnknownTeacher, autumn, "U1"},
		{"duplicate teacher", Options{TeacherHours: true}, func(b *book) { b.set(autumn, "W1", "Доц. Сидоров С. С.") }, ErrDuplicateTeacherColumn, autumn, "W1"},
		{"hours without teacher", Options{TeacherHours: true}, func(b *book) { b.set(autumn, "W14", 4) }, ErrUnknownTeacher, autumn, "W14"},
		{"fractional teacher hours", Options{TeacherHours: true}, func(b *book) { b.set(autumn, "R14", 0.5) }, ErrUnparsableNumber, autumn, "R14"},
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
	b.set(autumn, "E12", "Семинар")
	b.set(autumn, "B14", "РИС-21")
	b.set(spring, "F12", 1.5)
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
	must(t, b.f.DeleteSheet(sheetBuildings))
	if _, err := b.parse(Options{}); !errors.Is(err, ErrSheetNotFound) {
		t.Fatalf("missing sheet: %v", err)
	}

	b = newBook(t)
	b.set(spring, "A6", "Дисциплина")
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
		v12, _ := moved.f.GetCellValue(autumn, c+"12")
		v14, _ := moved.f.GetCellValue(autumn, c+"14")
		moved.set(autumn, c+"20", v12)
		moved.set(autumn, c+"12", v14)
		moved.set(autumn, c+"14", "")
	}
	moved.set(autumn, "A13", "")
	moved.row(sheetBuildings, 1, "C", "102", "101")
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
	catalogs.row(sheetBuildings, 3, "A", "нов.", "Корпус3", "1")
	catalogs.row(sheetDepartments, 4, "A", "НОВ", "Кафедра4", "Асс. Новиков Н. Н.")
	got, err = catalogs.parse(Options{})
	must(t, err)
	if got.Hash != base.Hash {
		t.Fatal("hash must not depend on catalogs")
	}

	b := newBook(t)
	b.set(autumn, "F14", 9)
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
		if file.Department != "ИТАС" || len(file.Buildings) != 17 || len(file.Rows) != 2327 {
			t.Fatalf("%s: department %q, buildings %d, rows %d", tc.path, file.Department, len(file.Buildings), len(file.Rows))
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
