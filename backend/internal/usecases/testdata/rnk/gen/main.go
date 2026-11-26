// Генератор выдуманных РНК для тестов разбора (rnk_parser_test.go).
//
// Книги собираются в .xlsx (excelize) и один раз конвертируются LibreOffice в .xls (BIFF8),
// в git лежат только .xls. Все данные выдуманы. Запуск из backend/internal/usecases/testdata/rnk:
//
//	go run ./gen [-soffice /usr/bin/soffice] [-out .]
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/xuri/excelize/v2"
)

const sheetName = "Page 1"

// layout расположение колонок одного вида шапки
type layout struct {
	header   map[int]string // строка заголовков
	extra    map[int]string // строка видов после часов: бюджет / контракт
	kinds    []string       // виды часов, с колонки hoursCol
	hoursCol int
	totalCol int
	tailN    int   // колонок после «Итого»: 2 ставки или 1 рубли
	numbers  []int // колонки строки номеров
}

func (l layout) tailCol() int { return l.totalCol + 1 }

var studentKinds = []string{"лекций", "практик", "КСР", "лаборат.", "экзамены", "зачеты", "КР и КП", "контр. раб.", "уч. прак.", "ВКР", "ГЭК", "рец. ВКР"}

var layoutRates = layout{
	header: map[int]string{0: "Наименование дисциплины", 1: "Тип", 2: "Труд.", 3: "Группа", 4: "Курс", 5: "Студентов",
		6: "По учебному плану", 18: "Итого", 19: "Ставок"},
	extra:    map[int]string{19: "бюджет", 20: "контракт"},
	kinds:    studentKinds,
	hoursCol: 6, totalCol: 18, tailN: 2,
	numbers: []int{0, 3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20},
}

var layoutRub = layout{
	header: map[int]string{0: "Наименование дисциплины", 1: "Тип", 2: "Труд.", 3: "Группа", 4: "Курс", 5: "Студентов",
		6: "По учебному плану", 18: "Итого", 19: "Объем стоимости курса на год, руб"},
	extra:    map[int]string{},
	kinds:    studentKinds,
	hoursCol: 6, totalCol: 18, tailN: 1,
	numbers: []int{0, 3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18},
}

var layoutPostgraduate = layout{
	header: map[int]string{0: "Наименование дисциплины", 1: "Тип", 2: "Труд.", 3: "Программа", 4: "Кафедра", 5: "СНР",
		6: "Курс", 7: "Аспирантов", 8: "По учебному плану", 17: "Итого", 18: "Ставок"},
	extra:    map[int]string{18: "бюджет", 19: "контракт"},
	kinds:    []string{"лекций", "практик", "КСР", "лаборат.", "экзамены", "зачеты", "НКР", "ГЭК", "рец. НКР"},
	hoursCol: 8, totalCol: 17, tailN: 2,
	numbers: []int{0, 3, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19},
}

// acc суммы строк для строк итогов
type acc struct {
	hours []int
	tail  []float64
}

func newAcc(l layout) acc {
	return acc{hours: make([]int, len(l.kinds)), tail: make([]float64, l.tailN)}
}

func (a *acc) add(hours []int, tail []float64) {
	for i, v := range hours {
		a.hours[i] += v
	}
	for i, v := range tail {
		a.tail[i] += v
	}
}

// book лист РНК, который строится сверху вниз
type book struct {
	l      layout
	rows   [][]any
	page   int
	pages  int
	stamp  string
	hourly bool

	section, term, dept acc
}

func newBook(l layout, pages int, stamp, title string) *book {
	b := &book{l: l, pages: pages, stamp: stamp, section: newAcc(l), term: newAcc(l), dept: newAcc(l)}
	b.raw(b.pageLabel())
	b.raw()
	b.raw("Выдуманный университет")
	b.raw(title)
	b.raw("Факультет: Выдуманный (ВФ)")
	b.raw("Кафедра \"Вымышленные системы\" (ВС)")
	b.header()
	return b
}

func (b *book) pageLabel() string {
	b.page++
	return fmt.Sprintf("Страница %d из %d", b.page, b.pages)
}

// raw строка из ячеек подряд с колонки A; nil это пустая ячейка
func (b *book) raw(cells ...any) int {
	b.rows = append(b.rows, cells)
	return len(b.rows) - 1
}

// set задаёт ячейку строки row (индексы с нуля)
func (b *book) set(row, col int, v any) {
	for len(b.rows[row]) <= col {
		b.rows[row] = append(b.rows[row], nil)
	}
	b.rows[row][col] = v
}

func (b *book) header() {
	h := b.raw()
	for c, s := range b.l.header {
		b.set(h, c, s)
	}
	k := b.raw()
	for i, s := range b.l.kinds {
		b.set(k, b.l.hoursCol+i, s)
	}
	for c, s := range b.l.extra {
		b.set(k, c, s)
	}
	n := b.raw()
	for i, c := range b.l.numbers {
		b.set(n, c, fmt.Sprint(i+1))
	}
}

func (b *book) pageBreak() {
	b.raw()
	b.raw(b.stamp)
	b.raw(b.pageLabel())
	b.raw()
	b.header()
}

func (b *book) semester(name string) {
	b.raw(name)
	b.term = newAcc(b.l)
}

// sectionRow подраздел; hours добавляет «ЧАСОВ» в колонку ставок, как у почасового фонда
func (b *book) sectionRow(name string, hourly, hours bool) {
	r := b.raw(name)
	if hours {
		b.set(r, b.l.tailCol(), "ЧАСОВ")
	}
	b.hourly = hourly
	b.section = newAcc(b.l)
}

// h часы по видам из пар (номер вида, часы)
func (b *book) h(pairs ...int) []int {
	hours := make([]int, len(b.l.kinds))
	for i := 0; i < len(pairs); i += 2 {
		hours[pairs[i]] = pairs[i+1]
	}
	return hours
}

// data строка данных: left это ячейки до часов, tail ставки (или рубли) после «Итого»
func (b *book) data(left []any, hours []int, tail ...float64) int {
	r := b.raw(left...)
	total := 0
	for i, v := range hours {
		b.set(r, b.l.hoursCol+i, v)
		total += v
	}
	b.set(r, b.l.totalCol, total)
	for i, v := range tail {
		b.set(r, b.l.tailCol()+i, v)
	}
	b.section.add(hours, tail)
	if !b.hourly {
		b.term.add(hours, tail)
		b.dept.add(hours, tail)
	}
	return r
}

func (b *book) totalRow(name string, a acc) int {
	r := b.raw(name)
	total := 0
	for i, v := range a.hours {
		b.set(r, b.l.hoursCol+i, v)
		total += v
	}
	b.set(r, b.l.totalCol, total)
	for i, v := range a.tail {
		b.set(r, b.l.tailCol()+i, math.Round(v*1e6)/1e6)
	}
	return r
}

func (b *book) sectionTotal(name string) int { return b.totalRow(name, b.section) }
func (b *book) termTotal(name string) int    { return b.totalRow(name, b.term) }
func (b *book) deptTotal() int               { return b.totalRow("Итого по кафедре", b.dept) }

func (b *book) save(path string) error {
	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetSheetName("Sheet1", sheetName); err != nil {
		return err
	}
	for r, row := range b.rows {
		for c, v := range row {
			if v == nil {
				continue
			}
			name, err := excelize.CoordinatesToCellName(c+1, r+1)
			if err != nil {
				return err
			}
			if err := f.SetCellValue(sheetName, name, v); err != nil {
				return err
			}
		}
	}
	return f.SaveAs(path)
}

func row(cells ...any) []any { return cells }

const title = "Расчет нагрузок кафедры на 2023-2024 учебный год по трудоемкости дисциплин"

// studentsRates студенты со ставками: два семестра, разрыв страницы, поток, заочная группа, ИГА,
// почасовой фонд и хвост после «Итого по кафедре»
func studentsRates(stamp, title string) *book {
	b := newBook(layoutRates, 2, stamp, title)
	b.semester("1й семестр")
	b.sectionRow("Дисциплины", false, false)
	b.data(row("1.Основы   вымышленного  программирования", "П", 144, "ВФ ПИН -22-1,2б", "2", "40+5"),
		b.h(0, 18, 1, 16, 2, 4, 3, 36, 4, 9), 0.123456, 0.015432)
	b.data(row("2.Теория вымысла", "Дисциплины (модули)", 108, "ВФ СИБ  -23-1б", "1", "20+0"),
		b.h(0, 16, 2, 2, 3, 32, 5, 5), 0.051234, 0)
	b.sectionTotal("Итого по дисциплинам")
	b.sectionRow("Дисциплины ПИН", false, false)
	b.data(row("3.Заочное моделирование", "МиЕН", 72, "ВФ ПИН-21-1бз", "3", "0+12"),
		b.h(0, 4, 1, 4, 2, 2, 4, 3, 7, 6), 0, 0.021)
	b.pageBreak()
	b.data(row("4.Магистерский семинар", "Дисциплины (модули)в", 144, "ВФ ПИН -23-1м", "1", "10+1"),
		b.h(1, 26, 2, 4, 5, 3, 6, 10), 0.041111, 0.004111)
	b.sectionTotal("Итого по дисциплинам ПИН")
	b.termTotal("Итого по кафедре, 1й семестр")

	b.semester("2й семестр")
	b.sectionRow("Практики", false, false)
	b.data(row("5.Учебная практика", "П", 216, "ВФ СИБ -22-1б", "2", "20+0"), b.h(8, 40), 0.030303, 0)
	b.sectionTotal("Итого по практикам")
	b.sectionRow("ИГА", false, false)
	b.data(row("6.Руководство ВКР+ГЭК", nil, 206, "ВФ ПИН -20-1б", "4", "15+2"), b.h(9, 255, 10, 17), 0.155183, 0.020731)
	b.sectionTotal("Итого по ИГА")
	b.sectionRow("ИГА (почасовой фонд)", true, true)
	b.data(row("7.Государственная экзаменационная комиссия", "М", 1, "ВФ ПИН -20-1б", "4", "15+2"), b.h(10, 68), 60, 8)
	b.sectionTotal("Итого по ИГА (почасовой фонд)")
	b.termTotal("Итого по кафедре, 2й семестр")
	b.deptTotal()
	r := b.raw("Итого почасовой фонд")
	b.set(r, 19, 60)
	b.set(r, 20, 8)
	r = b.raw("Итого ставок бакалавриата")
	b.set(r, 19, 0.359065)
	b.set(r, 20, 0.057163)

	// хвост после «Итого по кафедре»: подраздел сброшен, семестр второй
	b.hourly = false
	b.data(row("Государственный экзамен", "М", 54, "ВФ СИБ -22-1м", "2", "8+0"), b.h(10, 8), 0.023505, 0)
	r = b.raw()
	b.set(r, 18, "итого")
	b.set(r, 19, 0.4222)
	b.set(r, 20, 0.061274)
	b.raw()
	b.sectionRow("ИГА (почасовой фонд)", true, false)
	b.data(row("Рецензия", "М", 4, "ВФ СИБ -22-1м", "2", "8+0"), b.h(11, 32), 32, 0)
	b.raw()
	r = b.raw()
	b.set(r, 18, "итого")
	b.set(r, 19, 92)
	b.set(r, 20, 8)
	return b
}

// increment прирост: студенты, часы и ставки со знаком минус
func increment() *book {
	b := newBook(layoutRates, 1, "16.10.2023 15:45:41", title)
	b.semester("1й семестр")
	b.sectionRow("Дисциплины магистров", false, false)
	b.data(row("1.Обработка выдуманных сигналов", "Дисциплины (модули)в", 144, "ВФ ПИН -22-1м", "2", "-4+0"),
		b.h(0, -18, 1, -26, 2, -4, 3, -24, 5, -1), -0.03134, 0)
	b.data(row("2.Информатика", "Дисциплины (модули)", 180, "ВФ СИБ -23-1с", "1", "0+2"),
		b.h(0, 18, 2, 4, 3, 32, 4, 3), 0, 0.010838)
	b.sectionTotal("Итого по дисциплинам")
	b.termTotal("Итого по кафедре, 1й семестр")
	b.semester("2й семестр")
	b.sectionRow("ИГА (почасовой фонд)", true, true)
	b.data(row("3.Рецензия", "М", 4, "ВФ ПИН -22-1м", "2", "0+-1"), b.h(11, -4), 0, -4)
	b.sectionTotal("Итого по ИГА (почасовой фонд)")
	b.termTotal("Итого по кафедре, 2й семестр")
	b.deptTotal()
	return b
}

// studentsRub прирост заочников с рублями вместо ставок
func studentsRub() *book {
	b := newBook(layoutRub, 1, "16.10.2023 15:45:23", title)
	b.semester("1й семестр")
	b.sectionRow("Дисциплины ПИН", false, false)
	b.data(row("1.Заочная защита информации", "П", 144, "ВФ ПИН -20-1бзу", "4", "0+-5"),
		b.h(0, -4, 2, -2, 3, -4, 4, -4, 7, -3), -5610)
	b.data(row("2.Сетевые вымыслы", "МиЕН", 108, "ВФ СИБ -21-1сз", "3", "0+3"),
		b.h(0, 4, 1, 2, 2, 2, 5, 1, 7, 3), 3960)
	b.sectionTotal("Итого по дисциплинам ПИН")
	b.sectionRow("ИГА (почасовой фонд)", true, false)
	b.data(row("3.Государственная экзаменационная комиссия", nil, 1, "ВФ ПИН -20-1бзу", "4", "0+-5"), b.h(10, -20), -6600)
	b.sectionTotal("Итого по ИГА (почасовой фонд)")
	b.termTotal("Итого по кафедре, 1й семестр")
	b.semester("2й семестр")
	b.sectionRow("Дисциплины магистров", false, false)
	b.data(row("4.Заочный семинар", "Дисциплины (модули)", 72, "ВФ ПИН -23-1мз", "1", "0+7"),
		b.h(1, 10, 2, 2, 5, 2), 4620)
	b.sectionTotal("Итого по дисциплинам магистров")
	b.termTotal("Итого по кафедре, 2й семестр")
	b.deptTotal()
	return b
}

// postgraduate аспиранты: программа, кафедра, СНР, курс
func postgraduate() *book {
	b := newBook(layoutPostgraduate, 2, "21.04.2023 12:31:17", title)
	b.semester("1й семестр")
	b.sectionRow("Дисциплины", false, false)
	b.data(row("1.Вымышленные технологии", "Дисциплины (модули)в", 108, "ПРГ", "ВК", "2.3.8.", "2", "1+0"),
		b.h(1, 32, 2, 7), 0.014725, 0)
	b.sectionTotal("Итого по дисциплинам")
	b.sectionRow("Дисциплины ПРГ", false, false)
	b.data(row("2.Научная деятельность", "Научные исследования", 792, "ПРГ", "ВК", "2.3.8.", "3", "2+1"),
		b.h(2, 9, 5, 1), 0.059006, 0.019614)
	b.sectionTotal("Итого по дисциплинам ПРГ")
	b.termTotal("Итого по кафедре, 1й семестр")
	b.semester("2й семестр")
	b.sectionRow("ИГА", false, false)
	b.data(row("3.Руководство НКР", nil, 222, "СУИ", "ВК", "05.13.10", "4", "0+1"), b.h(6, 41), 0, 0.070939)
	b.sectionTotal("Итого по ИГА")
	b.pageBreak()
	b.sectionRow("ИГА (почасовой фонд)", true, true)
	b.data(row("4.Рецензия", nil, 4, "СУИ", "ВК", "05.13.10", "4", "0+1"), b.h(8, 4), 0, 4)
	b.sectionTotal("Итого по ИГА (почасовой фонд)")
	b.termTotal("Итого по кафедре, 2й семестр")
	b.deptTotal()
	r := b.raw("Итого почасовой фонд")
	b.set(r, 18, 0)
	b.set(r, 19, 4)
	return b
}

// withErrors ошибки каждого вида; адреса ячеек проверяет rnk_parser_test.go
func withErrors() *book {
	b := newBook(layoutRates, 1, "01.02.2023 10:00:00", title)
	b.set(6, 21, "Примечание") // V7: незнакомая колонка
	b.semester("1й семестр")
	b.sectionRow("Дисциплины", false, false)
	left := func(disc, typ, group, students string) []any {
		return row(disc, typ, 108, group, "2", students)
	}
	hours := b.h(0, 10, 3, 20)
	b.data(left("1.Верная строка", "П", "ВФ ПИН -22-1б", "20+0"), hours, 0.01, 0)            // 12
	b.data(left("2.Незнакомый тип", "Ж", "ВФ ПИН -22-1б", "20+0"), hours, 0.01, 0)           // 13: B
	b.data(left("3.Незнакомый тип группы", "П", "ВФ ПИН -22-1ф", "20+0"), hours, 0.01, 0)    // 14: D
	b.data(left("4.Группа не разбирается", "П", "ПИН22", "20+0"), hours, 0.01, 0)            // 15: D
	b.data(left("5.Студенты не разбираются", "П", "ВФ ПИН -22-1б", "сорок"), hours, 0.01, 0) // 16: F
	r := b.data(left("6.Дробные часы", "П", "ВФ ПИН -22-1б", "20+0"), hours, 0.01, 0)        // 17: G
	b.set(r, 6, 1.5)
	r = b.data(left("7.Ставки не разбираются", "П", "ВФ ПИН -22-1б", "20+0"), hours, 0.01, 0) // 18: T
	b.set(r, 19, "abc")
	r = b.data(left("8.Итого не сходится", "П", "ВФ ПИН -22-1б", "20+0"), hours, 0.01, 0) // 19: S
	b.set(r, 18, 99)
	b.data(left("12.", "П", "ВФ ПИН -22-1б", "20+0"), hours, 0.01, 0)                          // 20: A
	b.data(row("9.Нет группы и студентов", "П", 108), hours, 0.01, 0)                          // 21: A
	b.data(left("10.Номер группы ноль", "П", "ВФ ПИН -22-0б", "20+0"), hours, 0.01, 0)         // 22: D
	b.raw("3й семестр")                                                                        // 23: A
	b.raw("Посторонняя строка")                                                                // 24: A
	b.sectionRow("ИГА (почасовой фонд)", true, true)                                           // 25
	b.data(left("11.Почасовые не сходятся", "М", "ВФ ПИН -20-1б", "15+2"), b.h(10, 16), 10, 5) // 26: T
	b.sectionTotal("Итого по ИГА (почасовой фонд)")
	b.deptTotal()
	return b
}

// departmentMismatch «Итого по кафедре» не совпадает с суммой строк: лекции и бюджет.
// Контракт отличается на 5e-7 и укладывается в допуск
func departmentMismatch() *book {
	b := newBook(layoutRates, 1, "01.02.2023 10:00:00", title)
	b.semester("1й семестр")
	b.sectionRow("Дисциплины", false, false)
	b.data(row("1.Первая", "П", 108, "ВФ ПИН -22-1б", "2", "20+1"), b.h(0, 10, 3, 20), 0.1, 0.000001)
	b.data(row("2.Вторая", "П", 108, "ВФ СИБ -22-1б", "2", "20+1"), b.h(0, 12, 3, 22), 0.2, 0.000002)
	b.sectionTotal("Итого по дисциплинам")
	b.termTotal("Итого по кафедре, 1й семестр")
	r := b.deptTotal()
	b.set(r, 6, 23)         // G: лекций 22
	b.set(r, 18, 65)        // S: итого 64
	b.set(r, 19, 0.301)     // T: бюджет 0.3
	b.set(r, 20, 0.0000035) // U: контракт 0.000003, в допуске
	return b
}

// noHeader нет строки «Наименование дисциплины»
func noHeader() *book {
	b := &book{l: layoutRates, pages: 1}
	b.raw("Страница 1 из 1")
	b.raw("Выдуманный университет")
	b.raw("1й семестр")
	b.raw("Дисциплины")
	return b
}

func main() {
	soffice := flag.String("soffice", "/usr/bin/soffice", "путь к LibreOffice")
	out := flag.String("out", ".", "куда положить .xls")
	flag.Parse()

	books := map[string]*book{
		"students_rates":      studentsRates("16.05.2023 9:44:25", title),
		"students_rates_copy": studentsRates("17.05.2023 11:02:03", title+" (копия)"),
		"increment":           increment(),
		"students_rub":        studentsRub(),
		"postgraduate":        postgraduate(),
		"errors":              withErrors(),
		"department_mismatch": departmentMismatch(),
		"no_header":           noHeader(),
	}

	tmp, err := os.MkdirTemp("", "rnk-gen-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(tmp)

	for name, b := range books {
		xlsx := filepath.Join(tmp, name+".xlsx")
		if err := b.save(xlsx); err != nil {
			log.Fatalf("%s: %v", name, err)
		}
		cmd := exec.Command(*soffice, "-env:UserInstallation=file://"+filepath.Join(tmp, "profile"),
			"--headless", "--convert-to", "xls:MS Excel 97", "--outdir", tmp, xlsx)
		cmd.Stderr = os.Stderr
		if err := cmd.Run(); err != nil {
			log.Fatalf("%s: soffice: %v", name, err)
		}
		data, err := os.ReadFile(filepath.Join(tmp, name+".xls"))
		if err != nil {
			log.Fatalf("%s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(*out, name+".xls"), data, 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Println(name + ".xls")
	}
}
