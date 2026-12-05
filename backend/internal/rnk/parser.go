//go:build ignore

// Выключено: импорт РНК не подключён к сервисам, пакет не собирается

package rnk

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/xls"
)

var (
	// regexStudents студенты `бюджет+контракт`, в приросте со знаком: `21+1`, `-4+0`, `0+-5`
	regexStudents = regexp.MustCompile(`^(-?\d+)\+(-?\d+)$`)
	// regexGroup группа студентов `ЭТФ АСУ -21-1,2б`: факультет, специальность, год, номера, тип
	regexGroup = regexp.MustCompile(`^([А-яЁё]+) +([А-яЁё\d]+) *-(\d\d)-(\d+(?:,\d+)*)([А-яЁё]+)$`)
	// regexDisciplineNumber номер строки перед названием дисциплины: `12.`
	regexDisciplineNumber = regexp.MustCompile(`^\d+\.`)
	// regexTerm строка семестра: `1й семестр`. Незнакомый семестр (`3й семестр`) это ошибка ячейки
	regexTerm = regexp.MustCompile(`(?i)^\S+ семестр$`)
	// regexPage номер страницы `Страница 1 из 23`
	regexPage = regexp.MustCompile(`(?i)^страница \d+ из \d+$`)
	// regexDateStamp штамп даты печати `16.05.2023 9:44:25`
	regexDateStamp = regexp.MustCompile(`^\d{1,2}\.\d{1,2}\.\d{4} \d{1,2}:\d{2}(:\d{2})?$`)
)

const (
	headerDiscipline = "наименование дисциплины"
	hourlySection    = "ИГА (почасовой фонд)"
)

// sectionWords первое слово строки подраздела
var sectionWords = []string{"дисциплины", "практики", "ига"}

// hoursColumn колонка часов одного вида
type hoursColumn struct {
	col        int
	recordType models.RecordType
}

// columns номера колонок (с нуля) по заголовкам шапки; -1, если колонки нет
type columns struct {
	discipline int
	workType   int
	laborHours int
	group      int // студенты
	program    int // аспиранты
	department int // аспиранты
	snr        int // аспиранты
	course     int
	students   int // «Студентов» или «Аспирантов»
	total      int // «Итого»
	budget     int // «Ставок»: бюджет
	contract   int // «Ставок»: контракт
	cost       int // «Объем стоимости курса на год, руб»
	hours      []hoursColumn
}

func newColumns() columns {
	return columns{
		discipline: -1, workType: -1, laborHours: -1, group: -1, program: -1, department: -1, snr: -1,
		course: -1, students: -1, total: -1, budget: -1, contract: -1, cost: -1,
	}
}

func (c columns) equal(o columns) bool {
	return reflect.DeepEqual(c, o)
}

// format вид шапки и названия недостающих для него колонок
func (c columns) format() (Format, []string) {
	var missing []string
	need := func(col int, name string) {
		if col < 0 {
			missing = append(missing, name)
		}
	}
	need(c.discipline, "Наименование дисциплины")
	need(c.workType, "Тип")
	need(c.laborHours, "Труд.")
	need(c.students, "Студентов")
	need(c.total, "Итого")
	if len(c.hours) == 0 {
		missing = append(missing, "часы по видам")
	}

	var format Format
	switch {
	case c.program >= 0 || c.department >= 0 || c.snr >= 0:
		format = FormatPostgraduate
		need(c.program, "Программа")
		need(c.department, "Кафедра")
		need(c.snr, "СНР")
		need(c.course, "Курс")
	case c.cost >= 0:
		format = FormatStudentsRub
		need(c.group, "Группа")
	default:
		format = FormatStudentsRates
		need(c.group, "Группа")
	}
	if format != FormatStudentsRub {
		need(c.budget, "Ставок: бюджет")
		need(c.contract, "Ставок: контракт")
	}
	return format, missing
}

// parser состояние разбора одного листа
type parser struct {
	sheet    *xls.Sheet
	yearName int
	cols     columns
	format   Format
	errs     *ParseError

	term    models.Term
	section string
	rows    []Row
}

// Parse разбирает первый лист РНК (.xls). Ошибки разбора копятся в *ParseError.
// yearName нужен для года набора аспирантов
func Parse(data []byte, yearName int) (*File, error) {
	sheet, err := xls.ReadFirstSheet(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCannotOpenXLS, err)
	}

	p := &parser{
		sheet:    sheet,
		yearName: yearName,
		errs:     NewParseError(nil),
	}
	p.parse()
	p.checkDuplicateKeys()
	if p.errs.HasErrors() {
		return nil, p.errs
	}

	hash, err := hashRows(p.rows)
	if err != nil {
		return nil, err
	}
	return &File{Format: p.format, Rows: p.rows, Hash: hash}, nil
}

func (p *parser) parse() {
	header := -1
	for r := range p.sheet.Rows {
		if p.isHeaderRow(r) {
			header = r
			break
		}
	}
	if header < 0 {
		p.fail(ErrHeaderNotFound, 0, 0)
		return
	}
	p.cols = p.parseHeader(header)
	format, missing := p.cols.format()
	if len(missing) > 0 {
		p.errs.AddErr(NewCellError(ErrHeaderNotFound, p.term, cellName(header, 0),
			"нет колонок: "+strings.Join(missing, ", ")))
		return
	}
	p.format = format

	for r := header + 2; r < len(p.sheet.Rows); r++ {
		switch {
		case p.isEmptyRow(r):
		case p.isHeaderRow(r):
			if !p.parseHeader(r).equal(p.cols) {
				p.fail(ErrUnexpectedColumn, r, 0)
			}
			r++ // строка видов
		case p.isColumnNumbersRow(r):
		case regexStudents.MatchString(p.str(r, p.cols.students)):
			p.parseDataRow(r)
		case p.isTotalRow(r):
			p.section = ""
		case p.onlyFirstCell(r) && regexTerm.MatchString(p.str(r, 0)):
			term, err := parseTerm(p.str(r, 0))
			if err != nil {
				p.fail(ErrUnexpectedTerm, r, 0)
				continue
			}
			p.term = term
			p.section = ""
		case p.isSectionRow(r):
			p.section = p.str(r, 0)
		case p.onlyFirstCell(r) && (regexPage.MatchString(p.str(r, 0)) || regexDateStamp.MatchString(p.str(r, 0))):
		case p.str(r, p.cols.students) != "":
			p.fail(ErrUnparsableStudentsAmount, r, p.cols.students)
		default:
			p.fail(ErrUnparsableRow, r, p.firstNonEmptyCol(r))
		}
	}
}

// parseHeader сопоставляет колонки по строке заголовков r и строке видов r+1
func (p *parser) parseHeader(r int) columns {
	cols := newColumns()
	set := func(dst *int, row, col int) {
		if *dst >= 0 {
			p.fail(ErrUnexpectedColumn, row, col)
			return
		}
		*dst = col
	}

	for c := range p.rowLen(r) {
		name := strings.ToLower(p.str(r, c))
		switch {
		case name == "":
		case strings.HasPrefix(name, headerDiscipline):
			set(&cols.discipline, r, c)
		case name == "тип":
			set(&cols.workType, r, c)
		case name == "труд.":
			set(&cols.laborHours, r, c)
		case name == "группа":
			set(&cols.group, r, c)
		case name == "программа":
			set(&cols.program, r, c)
		case name == "кафедра":
			set(&cols.department, r, c)
		case name == "снр":
			set(&cols.snr, r, c)
		case name == "курс":
			set(&cols.course, r, c)
		case name == "студентов" || name == "аспирантов":
			set(&cols.students, r, c)
		case name == "итого":
			set(&cols.total, r, c)
		case strings.HasPrefix(name, "объем стоимости курса"):
			set(&cols.cost, r, c)
		case name == "по учебному плану" || name == "ставок":
			// подписи над строкой видов
		default:
			p.fail(ErrUnexpectedColumn, r, c)
		}
	}

	kinds := r + 1
	for c := range p.rowLen(kinds) {
		name := strings.ToLower(p.str(kinds, c))
		switch name {
		case "":
		case "бюджет":
			set(&cols.budget, kinds, c)
		case "контракт":
			set(&cols.contract, kinds, c)
		default:
			rt, err := parseRecordType(name)
			if err != nil || slices.ContainsFunc(cols.hours, func(h hoursColumn) bool { return h.recordType == rt }) {
				p.fail(ErrUnexpectedColumn, kinds, c)
				continue
			}
			cols.hours = append(cols.hours, hoursColumn{col: c, recordType: rt})
		}
	}
	if cols.cost >= 0 && (cols.budget >= 0 || cols.contract >= 0) {
		p.fail(ErrUnexpectedColumn, r, cols.cost)
	}
	return cols
}

func (p *parser) parseDataRow(r int) {
	before := len(p.errs.Cells())
	cols := p.cols

	if p.term == 0 {
		p.fail(ErrUnexpectedTerm, r, cols.discipline)
	}

	discipline := regexDisciplineNumber.ReplaceAllString(p.str(r, cols.discipline), "")
	discipline = normalize(discipline)
	if discipline == "" {
		p.fail(ErrEmptyDisciplineCol, r, cols.discipline)
	}

	workType, err := parseWorkType(p.str(r, cols.workType))
	if err != nil {
		p.fail(ErrUnexpectedWorkType, r, cols.workType)
	}

	laborHours, ok := p.int(r, cols.laborHours)
	if !ok {
		p.fail(ErrUnparsableHours, r, cols.laborHours)
	}

	m := regexStudents.FindStringSubmatch(p.str(r, cols.students))
	budget, errB := strconv.Atoi(m[1])
	contract, errC := strconv.Atoi(m[2])
	if errB != nil || errC != nil {
		p.fail(ErrUnparsableStudentsAmount, r, cols.students)
	}
	students := models.NewBudgetContract(budget, contract)

	var groups []Group
	if p.format == FormatPostgraduate {
		groups = p.parsePostgraduateGroup(r)
	} else {
		groups = p.parseStudentGroups(r)
	}

	// «Итого» строки и «Итого по кафедре» не проверяются: берутся только часы по видам
	hours := make(map[models.RecordType]int, len(cols.hours))
	for _, h := range cols.hours {
		v, ok := p.int(r, h.col)
		if !ok {
			p.fail(ErrUnparsableHours, r, h.col)
			continue
		}
		hours[h.recordType] = v
	}

	hourly := strings.EqualFold(p.section, hourlySection)
	var rates *models.BudgetContract[float64]
	var hourlyHours *models.BudgetContract[int]
	var costRub *int
	switch {
	case p.format == FormatStudentsRub:
		cost, ok := p.int(r, cols.cost)
		if !ok {
			p.fail(ErrUnparsableCost, r, cols.cost)
		}
		costRub = &cost
	case hourly:
		// в почасовом фонде в колонках ставок часы: только целые
		b, okB := p.int(r, cols.budget)
		if !okB {
			p.fail(ErrUnparsableHours, r, cols.budget)
		}
		c, okC := p.int(r, cols.contract)
		if !okC {
			p.fail(ErrUnparsableHours, r, cols.contract)
		}
		bc := models.NewBudgetContract(b, c)
		hourlyHours = &bc
	default:
		b, okB := p.float(r, cols.budget)
		if !okB {
			p.fail(ErrUnparsableRates, r, cols.budget)
		}
		c, okC := p.float(r, cols.contract)
		if !okC {
			p.fail(ErrUnparsableRates, r, cols.contract)
		}
		bc := models.NewBudgetContract(b, c)
		rates = &bc
	}

	if len(p.errs.Cells()) > before {
		return
	}
	plan := models.NewPlan(students, hours, rates, hourlyHours, costRub)
	p.rows = append(p.rows, Row{
		RowNum:     r + 1,
		Term:       p.term,
		Section:    p.section,
		Discipline: discipline,
		Groups:     groups,
		WorkType:   workType,
		LaborHours: laborHours,
		Plan:       plan,
	})
}

// parseStudentGroups `ЭТФ АСУ -21-1,2б` даёт группы 1 и 2
func (p *parser) parseStudentGroups(r int) []Group {
	col := p.cols.group
	m := regexGroup.FindStringSubmatch(p.str(r, col))
	if m == nil {
		p.fail(ErrUnparsableGroupCell, r, col)
		return nil
	}
	groupType, err := parseGroupType(m[5])
	if err != nil || groupType == models.GroupTypePostgraduate {
		p.fail(models.ErrUnexpectedGroupType, r, col)
		return nil
	}
	year, err := strconv.Atoi(m[3])
	if err != nil {
		p.fail(ErrUnparsableYearOfEnrollment, r, col)
		return nil
	}

	var groups []Group
	for _, s := range strings.Split(m[4], ",") {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			p.fail(ErrUnparsableGroupSequenceNumber, r, col)
			return nil
		}
		groups = append(groups, Group{
			Faculty:          m[1],
			Specialization:   m[2],
			YearOfEnrollment: 2000 + year,
			SequenceNumber:   n,
			GroupType:        groupType,
		})
	}
	return groups
}

// parsePostgraduateGroup программа, кафедра и СНР из колонок, год набора yearName − курс + 1
func (p *parser) parsePostgraduateGroup(r int) []Group {
	cols := p.cols
	g := Group{
		Specialization: p.str(r, cols.program),
		Department:     p.str(r, cols.department),
		SNR:            p.str(r, cols.snr),
		GroupType:      models.GroupTypePostgraduate,
	}
	ok := true
	for _, col := range []int{cols.program, cols.department, cols.snr} {
		if p.str(r, col) == "" {
			p.fail(ErrUnparsableGroupCell, r, col)
			ok = false
		}
	}
	course, okCourse := p.int(r, cols.course)
	if !okCourse || course <= 0 || p.str(r, cols.course) == "" {
		p.fail(ErrUnparsableYearOfEnrollment, r, cols.course)
		ok = false
	}
	if !ok {
		return nil
	}
	g.YearOfEnrollment = p.yearName - course + 1
	return []Group{g}
}

// rowKey ключ строки: семестр + дисциплина + набор групп + тип + труд, как models.RecordData.Key.
// Подраздел в ключ не входит. Регистр и повторные пробелы не важны, порядок и повтор групп тоже
func rowKey(r Row) string {
	return fmt.Sprintf("%d\x00%s\x00%s\x00%d\x00%d",
		r.Term, catalogName(r.Discipline), strings.Join(groupKeys(r.Groups), ";"), r.WorkType, r.LaborHours)
}

// groupKeys ключи групп строки, отсортированные и без повторов
func groupKeys(groups []Group) []string {
	keys := make([]string, 0, len(groups))
	for _, g := range groups {
		keys = append(keys, fmt.Sprintf("%s|%s|%s|%s|%d|%d|%d",
			catalogName(g.Faculty), catalogName(g.Specialization), catalogName(g.Department), normalize(g.SNR),
			g.YearOfEnrollment, g.SequenceNumber, g.GroupType))
	}
	slices.Sort(keys)
	return slices.Compact(keys)
}

// checkDuplicateKeys ключ строки в файле уникален: на каждую строку повтора ошибка ячейки
// в колонке дисциплины, в значении номера всех строк с этим ключом
func (p *parser) checkDuplicateKeys() {
	byKey := map[string][]int{}
	var order []string
	for i, row := range p.rows {
		k := rowKey(row)
		if _, ok := byKey[k]; !ok {
			order = append(order, k)
		}
		byKey[k] = append(byKey[k], i)
	}
	for _, k := range order {
		idx := byKey[k]
		if len(idx) < 2 {
			continue
		}
		nums := make([]string, len(idx))
		for j, i := range idx {
			nums[j] = strconv.Itoa(p.rows[i].RowNum)
		}
		value := "строки " + strings.Join(nums, ", ")
		for _, i := range idx {
			row := p.rows[i]
			p.errs.AddErr(NewCellError(models.ErrDuplicateRecordKey, row.Term,
				cellName(row.RowNum-1, p.cols.discipline), value))
		}
	}
}

func (p *parser) isHeaderRow(r int) bool {
	return strings.HasPrefix(strings.ToLower(p.str(r, 0)), headerDiscipline)
}

// isColumnNumbersRow строка номеров колонок `1 | 2 | 3 ...` под шапкой
func (p *parser) isColumnNumbersRow(r int) bool {
	if p.str(r, 0) != "1" {
		return false
	}
	prev, count := 0, 0
	for c := range p.rowLen(r) {
		s := p.str(r, c)
		if s == "" {
			continue
		}
		n, err := strconv.Atoi(s)
		if err != nil || n != prev+1 {
			return false
		}
		prev = n
		count++
	}
	return count >= 3
}

// isTotalRow строка итогов: начинается со слова «Итого» или содержит «итого» в колонке «Итого»
func (p *parser) isTotalRow(r int) bool {
	first := strings.Fields(strings.ToLower(p.str(r, p.cols.discipline)))
	if len(first) > 0 && strings.TrimRight(first[0], ",.:") == "итого" {
		return true
	}
	return p.str(r, p.cols.discipline) == "" && strings.EqualFold(p.str(r, p.cols.total), "итого")
}

// isSectionRow подраздел: «Дисциплины ...», «Практики», «ИГА», «ИГА (почасовой фонд)».
// В колонке ставок у почасового фонда бывает «ЧАСОВ»
func (p *parser) isSectionRow(r int) bool {
	first := strings.Fields(strings.ToLower(p.str(r, 0)))
	if len(first) == 0 || !slices.Contains(sectionWords, first[0]) {
		return false
	}
	for c := 1; c < p.rowLen(r); c++ {
		s := p.str(r, c)
		if s == "" || ((c == p.cols.budget || c == p.cols.contract || c == p.cols.cost) && strings.EqualFold(s, "часов")) {
			continue
		}
		return false
	}
	return true
}

func (p *parser) onlyFirstCell(r int) bool {
	return p.firstNonEmptyCol(r) == 0 && p.nonEmptyCount(r) == 1
}

func (p *parser) isEmptyRow(r int) bool {
	return p.nonEmptyCount(r) == 0
}

func (p *parser) nonEmptyCount(r int) int {
	n := 0
	for c := range p.rowLen(r) {
		if p.str(r, c) != "" {
			n++
		}
	}
	return n
}

func (p *parser) firstNonEmptyCol(r int) int {
	for c := range p.rowLen(r) {
		if p.str(r, c) != "" {
			return c
		}
	}
	return 0
}

func (p *parser) rowLen(r int) int {
	if r < 0 || r >= len(p.sheet.Rows) {
		return 0
	}
	return len(p.sheet.Rows[r])
}

// str значение ячейки строкой, пробелы схлопнуты; числа в кратчайшей точной записи
func (p *parser) str(r, c int) string {
	if c < 0 {
		return ""
	}
	return normalize(p.sheet.Cell(r, c).String())
}

// int целое из числовой или строковой ячейки; пустая ячейка это 0
func (p *parser) int(r, c int) (int, bool) {
	v, ok := p.float(r, c)
	if !ok || v != math.Trunc(v) || math.Abs(v) > math.MaxInt32 {
		return 0, false
	}
	return int(v), true
}

// float число из числовой или строковой ячейки; пустая ячейка это 0
func (p *parser) float(r, c int) (float64, bool) {
	if c < 0 {
		return 0, false
	}
	cell := p.sheet.Cell(r, c)
	switch {
	case cell.IsEmpty():
		return 0, true
	case cell.Kind() == xls.CellNumber:
		return cell.Number(), true
	case cell.Kind() == xls.CellString:
		v, err := strconv.ParseFloat(strings.TrimSpace(cell.Str()), 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return 0, false
		}
		return v, true
	default:
		return 0, false
	}
}

func (p *parser) fail(err error, r, c int) {
	value := ""
	if c >= 0 {
		value = p.sheet.Cell(r, c).String()
	} else {
		c = 0
	}
	p.errs.AddErr(NewCellError(err, p.term, cellName(r, c), value))
}

// cellName адрес ячейки по индексам с нуля: (0, 0) это A1
func cellName(r, c int) string {
	var col []byte
	for n := c + 1; n > 0; n = (n - 1) / 26 {
		col = append(col, byte('A'+(n-1)%26))
	}
	slices.Reverse(col)
	return string(col) + strconv.Itoa(r+1)
}

func normalize(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// catalogName имя справочника так, как его хранят модели: нижний регистр, пробелы схлопнуты
func catalogName(s string) string {
	return strings.ToLower(normalize(s))
}

// hashRow строка в хеше: только то, что сервис хранит. Подраздел, номер строки листа и вид шапки
// не входят; справочники именами в том виде, в каком их хранят модели, enum'ы числами
type hashRow struct {
	Term        int                       `json:"term"`
	Discipline  string                    `json:"discipline"`
	Groups      []string                  `json:"groups"`
	WorkType    int                       `json:"workType"`
	LaborHours  int                       `json:"laborHours"`
	Students    [2]int                    `json:"students"`
	Hours       map[models.RecordType]int `json:"hours"`
	Rates       *[2]float64               `json:"rates,omitempty"`
	HourlyHours *[2]int                   `json:"hourlyHours,omitempty"`
	CostRub     *int                      `json:"costRub,omitempty"`
}

// hashRows SHA-256 (hex) бизнес-данных разобранных строк: файлы с одними данными считаются одинаковыми.
// Строки сортируются, поэтому порядок строк, номера страниц и штамп даты на хеш не влияют
func hashRows(rows []Row) (string, error) {
	encoded := make([]json.RawMessage, 0, len(rows))
	for _, row := range rows {
		students := row.Plan.Students()
		dto := hashRow{
			Term:        int(row.Term),
			Discipline:  catalogName(row.Discipline),
			Groups:      groupKeys(row.Groups),
			WorkType:    int(row.WorkType),
			LaborHours:  row.LaborHours,
			Students:    [2]int{students.Budget(), students.Contract()},
			Hours:       row.Plan.Hours(),
			Rates:       pair(row.Plan.Rates()),
			HourlyHours: pair(row.Plan.HourlyHours()),
			CostRub:     row.Plan.CostRub(),
		}
		b, err := json.Marshal(dto)
		if err != nil {
			return "", err
		}
		encoded = append(encoded, b)
	}
	slices.SortFunc(encoded, func(a, b json.RawMessage) int { return bytes.Compare(a, b) })

	data, err := json.Marshal(encoded)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func pair[T int | float64](b *models.BudgetContract[T]) *[2]T {
	if b == nil {
		return nil
	}
	return &[2]T{b.Budget(), b.Contract()}
}
