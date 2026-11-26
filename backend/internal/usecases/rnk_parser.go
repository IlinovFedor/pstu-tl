package usecases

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

// Разбор РНК («Расчёт нагрузок кафедры», первый лист .xls).
//
// Колонки сопоставляются по заголовкам шапки, а не по номерам. Шапка, строка номеров колонок,
// штамп даты и «Страница N из M» повторяются на каждой странице и пропускаются.
// Строки до первой шапки (название вуза, факультета, кафедры) не разбираются.

var (
	// regexRNKStudents студенты `бюджет+контракт`, в приросте со знаком: `21+1`, `-4+0`, `0+-5`
	regexRNKStudents = regexp.MustCompile(`^(-?\d+)\+(-?\d+)$`)
	// regexRNKGroup группа студентов `ЭТФ АСУ -21-1,2б`: факультет, специальность, год, номера, тип
	regexRNKGroup = regexp.MustCompile(`^([А-яЁё]+) +([А-яЁё\d]+) *-(\d\d)-(\d+(?:,\d+)*)([А-яЁё]+)$`)
	// regexRNKDisciplineNumber номер строки перед названием дисциплины: `12.`
	regexRNKDisciplineNumber = regexp.MustCompile(`^\d+\.`)
	// regexRNKTerm строка семестра: `1й семестр`. Незнакомый семестр (`3й семестр`) это ошибка ячейки
	regexRNKTerm = regexp.MustCompile(`(?i)^\S+ семестр$`)
	// regexRNKPage номер страницы `Страница 1 из 23`
	regexRNKPage = regexp.MustCompile(`(?i)^страница \d+ из \d+$`)
	// regexRNKDateStamp штамп даты печати `16.05.2023 9:44:25`
	regexRNKDateStamp = regexp.MustCompile(`^\d{1,2}\.\d{1,2}\.\d{4} \d{1,2}:\d{2}(:\d{2})?$`)
)

const (
	rnkHeaderDiscipline = "наименование дисциплины"
	rnkHourlySection    = "ИГА (почасовой фонд)"
	rnkDepartmentTotal  = "итого по кафедре"
	rnkRatesTolerance   = 1e-6
)

// rnkSectionWords первое слово строки подраздела
var rnkSectionWords = []string{"дисциплины", "практики", "ига"}

// rnkHoursColumn колонка часов одного вида
type rnkHoursColumn struct {
	col        int
	recordType models.RecordType
}

// rnkColumns номера колонок (с нуля) по заголовкам шапки; -1, если колонки нет
type rnkColumns struct {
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
	hours      []rnkHoursColumn
}

func newRNKColumns() rnkColumns {
	return rnkColumns{
		discipline: -1, workType: -1, laborHours: -1, group: -1, program: -1, department: -1, snr: -1,
		course: -1, students: -1, total: -1, budget: -1, contract: -1, cost: -1,
	}
}

func (c rnkColumns) equal(o rnkColumns) bool {
	return reflect.DeepEqual(c, o)
}

// format вид шапки и названия недостающих для него колонок
func (c rnkColumns) format() (rnkFormat, []string) {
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

	var format rnkFormat
	switch {
	case c.program >= 0 || c.department >= 0 || c.snr >= 0:
		format = rnkFormatPostgraduate
		need(c.program, "Программа")
		need(c.department, "Кафедра")
		need(c.snr, "СНР")
		need(c.course, "Курс")
	case c.cost >= 0:
		format = rnkFormatStudentsRub
		need(c.group, "Группа")
	default:
		format = rnkFormatStudentsRates
		need(c.group, "Группа")
	}
	if format != rnkFormatStudentsRub {
		need(c.budget, "Ставок: бюджет")
		need(c.contract, "Ставок: контракт")
	}
	return format, missing
}

// rnkTotals суммы строк данных для проверки «Итого по кафедре»
type rnkTotals struct {
	hours    map[models.RecordType]int
	total    int
	budget   float64
	contract float64
	cost     int
}

func (t *rnkTotals) add(p models.Plan) {
	for rt, v := range p.Hours() {
		t.hours[rt] += v
	}
	t.total += p.TotalHours()
	if r := p.Rates(); r != nil {
		t.budget += r.Budget()
		t.contract += r.Contract()
	}
	if c := p.CostRub(); c != nil {
		t.cost += *c
	}
}

// rnkParser состояние разбора одного листа
type rnkParser struct {
	sheet    *xls.Sheet
	yearName int
	cols     rnkColumns
	format   rnkFormat
	errs     *models.ParseError

	term    models.Term
	section string
	rows    []rnkRow
	totals  rnkTotals
}

// parseRNK разбирает первый лист РНК (.xls). Ошибки разбора копятся в *models.ParseError.
// yearName нужен для года набора аспирантов
func parseRNK(data []byte, yearName int) (*rnkFile, error) {
	sheet, err := xls.ReadFirstSheet(data)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", models.ErrCannotOpenXLS, err)
	}

	p := &rnkParser{
		sheet:    sheet,
		yearName: yearName,
		errs:     models.NewParseError(nil),
		totals:   rnkTotals{hours: map[models.RecordType]int{}},
	}
	p.parse()
	if p.errs.HasErrors() {
		return nil, p.errs
	}

	hash, err := rnkHash(p.format, p.rows)
	if err != nil {
		return nil, err
	}
	return &rnkFile{format: p.format, rows: p.rows, hash: hash}, nil
}

func (p *rnkParser) parse() {
	header := -1
	for r := range p.sheet.Rows {
		if p.isHeaderRow(r) {
			header = r
			break
		}
	}
	if header < 0 {
		p.fail(models.ErrHeaderNotFound, 0, 0)
		return
	}
	p.cols = p.parseHeader(header)
	format, missing := p.cols.format()
	if len(missing) > 0 {
		p.errs.AddErr(models.NewCellError(models.ErrHeaderNotFound, p.term, rnkCellName(header, 0),
			"нет колонок: "+strings.Join(missing, ", ")))
		return
	}
	p.format = format

	for r := header + 2; r < len(p.sheet.Rows); r++ {
		switch {
		case p.isEmptyRow(r):
		case p.isHeaderRow(r):
			if !p.parseHeader(r).equal(p.cols) {
				p.fail(models.ErrUnexpectedColumn, r, 0)
			}
			r++ // строка видов
		case p.isColumnNumbersRow(r):
		case regexRNKStudents.MatchString(p.str(r, p.cols.students)):
			p.parseDataRow(r)
		case p.isTotalRow(r):
			if strings.EqualFold(p.str(r, p.cols.discipline), rnkDepartmentTotal) {
				p.checkDepartmentTotal(r)
			}
			p.section = ""
		case p.onlyFirstCell(r) && regexRNKTerm.MatchString(p.str(r, 0)):
			term, err := models.NewTermFromString(p.str(r, 0))
			if err != nil {
				p.fail(models.ErrUnexpectedTerm, r, 0)
				continue
			}
			p.term = term
			p.section = ""
		case p.isSectionRow(r):
			p.section = p.str(r, 0)
		case p.onlyFirstCell(r) && (regexRNKPage.MatchString(p.str(r, 0)) || regexRNKDateStamp.MatchString(p.str(r, 0))):
		case p.str(r, p.cols.students) != "":
			p.fail(models.ErrUnparsableStudentsAmount, r, p.cols.students)
		default:
			p.fail(models.ErrUnparsableRow, r, p.firstNonEmptyCol(r))
		}
	}
}

// parseHeader сопоставляет колонки по строке заголовков r и строке видов r+1
func (p *rnkParser) parseHeader(r int) rnkColumns {
	cols := newRNKColumns()
	set := func(dst *int, row, col int) {
		if *dst >= 0 {
			p.fail(models.ErrUnexpectedColumn, row, col)
			return
		}
		*dst = col
	}

	for c := range p.rowLen(r) {
		name := strings.ToLower(p.str(r, c))
		switch {
		case name == "":
		case strings.HasPrefix(name, rnkHeaderDiscipline):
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
			p.fail(models.ErrUnexpectedColumn, r, c)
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
			rt, err := models.NewRecordType(name)
			if err != nil || slices.ContainsFunc(cols.hours, func(h rnkHoursColumn) bool { return h.recordType == rt }) {
				p.fail(models.ErrUnexpectedColumn, kinds, c)
				continue
			}
			cols.hours = append(cols.hours, rnkHoursColumn{col: c, recordType: rt})
		}
	}
	if cols.cost >= 0 && (cols.budget >= 0 || cols.contract >= 0) {
		p.fail(models.ErrUnexpectedColumn, r, cols.cost)
	}
	return cols
}

func (p *rnkParser) parseDataRow(r int) {
	before := len(p.errs.Cells())
	cols := p.cols

	if p.term == 0 {
		p.fail(models.ErrUnexpectedTerm, r, cols.discipline)
	}

	discipline := regexRNKDisciplineNumber.ReplaceAllString(p.str(r, cols.discipline), "")
	discipline = rnkNormalize(discipline)
	if discipline == "" {
		p.fail(models.ErrEmptyDisciplineCol, r, cols.discipline)
	}

	workType, err := models.NewWorkTypeFromString(p.str(r, cols.workType))
	if err != nil {
		p.fail(models.ErrUnexpectedWorkType, r, cols.workType)
	}

	laborHours, ok := p.int(r, cols.laborHours)
	if !ok {
		p.fail(models.ErrUnparsableHours, r, cols.laborHours)
	}

	m := regexRNKStudents.FindStringSubmatch(p.str(r, cols.students))
	budget, errB := strconv.Atoi(m[1])
	contract, errC := strconv.Atoi(m[2])
	if errB != nil || errC != nil {
		p.fail(models.ErrUnparsableStudentsAmount, r, cols.students)
	}
	students := models.NewBudgetContract(float64(budget), float64(contract))

	var groups []rnkGroup
	if p.format == rnkFormatPostgraduate {
		groups = p.parsePostgraduateGroup(r)
	} else {
		groups = p.parseStudentGroups(r)
	}

	hours := make(map[models.RecordType]int, len(cols.hours))
	sum, hoursOK := 0, true
	for _, h := range cols.hours {
		v, ok := p.int(r, h.col)
		if !ok {
			p.fail(models.ErrUnparsableHours, r, h.col)
			hoursOK = false
			continue
		}
		hours[h.recordType] = v
		sum += v
	}
	total, ok := p.int(r, cols.total)
	switch {
	case !ok:
		p.fail(models.ErrUnparsableHours, r, cols.total)
	case hoursOK && total != sum:
		p.fail(models.ErrRowTotalMismatch, r, cols.total)
	}

	hourly := strings.EqualFold(p.section, rnkHourlySection)
	var rates, hourlyHours *models.BudgetContract
	var costRub *int
	switch {
	case p.format == rnkFormatStudentsRub:
		cost, ok := p.int(r, cols.cost)
		if !ok {
			p.fail(models.ErrUnparsableCost, r, cols.cost)
		}
		costRub = &cost
	default:
		b, okB := p.float(r, cols.budget)
		if !okB {
			p.fail(models.ErrUnparsableRates, r, cols.budget)
		}
		c, okC := p.float(r, cols.contract)
		if !okC {
			p.fail(models.ErrUnparsableRates, r, cols.contract)
		}
		bc := models.NewBudgetContract(b, c)
		if !hourly {
			rates = &bc
			break
		}
		hourlyHours = &bc
		if okB && okC && ok && bc.Total() != float64(total) {
			p.fail(models.ErrRowTotalMismatch, r, cols.budget)
		}
	}

	if len(p.errs.Cells()) > before {
		return
	}
	plan := models.NewPlan(students, hours, rates, hourlyHours, costRub)
	if !hourly {
		p.totals.add(plan)
	}
	p.rows = append(p.rows, rnkRow{
		rowNum:     r + 1,
		term:       p.term,
		section:    p.section,
		discipline: discipline,
		groups:     groups,
		workType:   workType,
		laborHours: laborHours,
		plan:       plan,
	})
}

// parseStudentGroups `ЭТФ АСУ -21-1,2б` даёт группы 1 и 2
func (p *rnkParser) parseStudentGroups(r int) []rnkGroup {
	col := p.cols.group
	m := regexRNKGroup.FindStringSubmatch(p.str(r, col))
	if m == nil {
		p.fail(models.ErrUnparsableGroupCell, r, col)
		return nil
	}
	groupType, err := models.NewGroupTypeFromString(m[5])
	if err != nil || groupType == models.GroupTypePostgraduate {
		p.fail(models.ErrUnexpectedGroupType, r, col)
		return nil
	}
	year, err := strconv.Atoi(m[3])
	if err != nil {
		p.fail(models.ErrUnparsableYearOfEnrollment, r, col)
		return nil
	}

	var groups []rnkGroup
	for _, s := range strings.Split(m[4], ",") {
		n, err := strconv.Atoi(s)
		if err != nil || n <= 0 {
			p.fail(models.ErrUnparsableGroupSequenceNumber, r, col)
			return nil
		}
		groups = append(groups, rnkGroup{
			faculty:          m[1],
			specialization:   m[2],
			yearOfEnrollment: 2000 + year,
			sequenceNumber:   n,
			groupType:        groupType,
		})
	}
	return groups
}

// parsePostgraduateGroup программа, кафедра и СНР из колонок, год набора yearName − курс + 1
func (p *rnkParser) parsePostgraduateGroup(r int) []rnkGroup {
	cols := p.cols
	g := rnkGroup{
		specialization: p.str(r, cols.program),
		department:     p.str(r, cols.department),
		snr:            p.str(r, cols.snr),
		groupType:      models.GroupTypePostgraduate,
	}
	ok := true
	for _, col := range []int{cols.program, cols.department, cols.snr} {
		if p.str(r, col) == "" {
			p.fail(models.ErrUnparsableGroupCell, r, col)
			ok = false
		}
	}
	course, okCourse := p.int(r, cols.course)
	if !okCourse || course <= 0 || p.str(r, cols.course) == "" {
		p.fail(models.ErrUnparsableYearOfEnrollment, r, cols.course)
		ok = false
	}
	if !ok {
		return nil
	}
	g.yearOfEnrollment = p.yearName - course + 1
	return []rnkGroup{g}
}

// checkDepartmentTotal сверяет «Итого по кафедре» с суммой строк данных выше без почасового фонда.
// Если выше уже есть ошибки, суммы неполные и проверка не делается
func (p *rnkParser) checkDepartmentTotal(r int) {
	if p.errs.HasErrors() {
		return
	}
	cols := p.cols
	checkInt := func(col, want int) {
		v, ok := p.int(r, col)
		if !ok || v != want {
			p.fail(models.ErrDepartmentTotalMismatch, r, col)
		}
	}
	checkFloat := func(col int, want float64) {
		v, ok := p.float(r, col)
		if !ok || math.Abs(v-want) > rnkRatesTolerance {
			p.fail(models.ErrDepartmentTotalMismatch, r, col)
		}
	}

	for _, h := range cols.hours {
		checkInt(h.col, p.totals.hours[h.recordType])
	}
	checkInt(cols.total, p.totals.total)
	if p.format == rnkFormatStudentsRub {
		checkInt(cols.cost, p.totals.cost)
		return
	}
	checkFloat(cols.budget, p.totals.budget)
	checkFloat(cols.contract, p.totals.contract)
}

func (p *rnkParser) isHeaderRow(r int) bool {
	return strings.HasPrefix(strings.ToLower(p.str(r, 0)), rnkHeaderDiscipline)
}

// isColumnNumbersRow строка номеров колонок `1 | 2 | 3 ...` под шапкой
func (p *rnkParser) isColumnNumbersRow(r int) bool {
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
func (p *rnkParser) isTotalRow(r int) bool {
	first := strings.Fields(strings.ToLower(p.str(r, p.cols.discipline)))
	if len(first) > 0 && strings.TrimRight(first[0], ",.:") == "итого" {
		return true
	}
	return p.str(r, p.cols.discipline) == "" && strings.EqualFold(p.str(r, p.cols.total), "итого")
}

// isSectionRow подраздел: «Дисциплины ...», «Практики», «ИГА», «ИГА (почасовой фонд)».
// В колонке ставок у почасового фонда бывает «ЧАСОВ»
func (p *rnkParser) isSectionRow(r int) bool {
	first := strings.Fields(strings.ToLower(p.str(r, 0)))
	if len(first) == 0 || !slices.Contains(rnkSectionWords, first[0]) {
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

func (p *rnkParser) onlyFirstCell(r int) bool {
	return p.firstNonEmptyCol(r) == 0 && p.nonEmptyCount(r) == 1
}

func (p *rnkParser) isEmptyRow(r int) bool {
	return p.nonEmptyCount(r) == 0
}

func (p *rnkParser) nonEmptyCount(r int) int {
	n := 0
	for c := range p.rowLen(r) {
		if p.str(r, c) != "" {
			n++
		}
	}
	return n
}

func (p *rnkParser) firstNonEmptyCol(r int) int {
	for c := range p.rowLen(r) {
		if p.str(r, c) != "" {
			return c
		}
	}
	return 0
}

func (p *rnkParser) rowLen(r int) int {
	if r < 0 || r >= len(p.sheet.Rows) {
		return 0
	}
	return len(p.sheet.Rows[r])
}

// str значение ячейки строкой, пробелы схлопнуты; числа в кратчайшей точной записи
func (p *rnkParser) str(r, c int) string {
	if c < 0 {
		return ""
	}
	return rnkNormalize(p.sheet.Cell(r, c).String())
}

// int целое из числовой или строковой ячейки; пустая ячейка это 0
func (p *rnkParser) int(r, c int) (int, bool) {
	v, ok := p.float(r, c)
	if !ok || v != math.Trunc(v) || math.Abs(v) > math.MaxInt32 {
		return 0, false
	}
	return int(v), true
}

// float число из числовой или строковой ячейки; пустая ячейка это 0
func (p *rnkParser) float(r, c int) (float64, bool) {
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

func (p *rnkParser) fail(err error, r, c int) {
	value := ""
	if c >= 0 {
		value = p.sheet.Cell(r, c).String()
	} else {
		c = 0
	}
	p.errs.AddErr(models.NewCellError(err, p.term, rnkCellName(r, c), value))
}

// rnkCellName адрес ячейки по индексам с нуля: (0, 0) это A1
func rnkCellName(r, c int) string {
	var col []byte
	for n := c + 1; n > 0; n = (n - 1) / 26 {
		col = append(col, byte('A'+(n-1)%26))
	}
	slices.Reverse(col)
	return string(col) + strconv.Itoa(r+1)
}

func rnkNormalize(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// rnkHashGroup группа в хеше: справочники именами
type rnkHashGroup struct {
	Faculty          string `json:"faculty,omitempty"`
	Specialization   string `json:"specialization"`
	Department       string `json:"department,omitempty"`
	Snr              string `json:"snr,omitempty"`
	YearOfEnrollment int    `json:"yearOfEnrollment"`
	SequenceNumber   int    `json:"sequenceNumber,omitempty"`
	GroupType        string `json:"groupType"`
}

// rnkHashRow строка в хеше: всё разобранное, кроме номера строки листа
type rnkHashRow struct {
	Term        int            `json:"term"`
	Section     string         `json:"section"`
	Discipline  string         `json:"discipline"`
	Groups      []rnkHashGroup `json:"groups"`
	WorkType    string         `json:"workType"`
	LaborHours  int            `json:"laborHours"`
	Students    [2]float64     `json:"students"`
	Hours       map[string]int `json:"hours"`
	Rates       *[2]float64    `json:"rates,omitempty"`
	HourlyHours *[2]float64    `json:"hourlyHours,omitempty"`
	CostRub     *int           `json:"costRub,omitempty"`
}

// rnkHash SHA-256 (hex) разобранных строк. Строки сортируются, поэтому порядок строк,
// номера страниц и штамп даты на хеш не влияют
func rnkHash(format rnkFormat, rows []rnkRow) (string, error) {
	pair := func(b *models.BudgetContract) *[2]float64 {
		if b == nil {
			return nil
		}
		return &[2]float64{b.Budget(), b.Contract()}
	}

	encoded := make([]json.RawMessage, 0, len(rows))
	for _, row := range rows {
		workType, err := row.workType.String()
		if err != nil {
			return "", err
		}
		groups := make([]rnkHashGroup, 0, len(row.groups))
		for _, g := range row.groups {
			groupType, err := g.groupType.String()
			if err != nil {
				return "", err
			}
			groups = append(groups, rnkHashGroup{
				Faculty:          g.faculty,
				Specialization:   g.specialization,
				Department:       g.department,
				Snr:              g.snr,
				YearOfEnrollment: g.yearOfEnrollment,
				SequenceNumber:   g.sequenceNumber,
				GroupType:        groupType,
			})
		}
		hours := map[string]int{}
		for rt, v := range row.plan.Hours() {
			name, err := rt.String()
			if err != nil {
				return "", err
			}
			hours[name] = v
		}
		students := row.plan.Students()
		dto := rnkHashRow{
			Term:        int(row.term),
			Section:     row.section,
			Discipline:  row.discipline,
			Groups:      groups,
			WorkType:    workType,
			LaborHours:  row.laborHours,
			Students:    [2]float64{students.Budget(), students.Contract()},
			Hours:       hours,
			Rates:       pair(row.plan.Rates()),
			HourlyHours: pair(row.plan.HourlyHours()),
			CostRub:     row.plan.CostRub(),
		}
		// группы внутри строки тоже без учёта порядка
		slices.SortFunc(dto.Groups, func(a, b rnkHashGroup) int {
			x, _ := json.Marshal(a)
			y, _ := json.Marshal(b)
			return bytes.Compare(x, y)
		})
		b, err := json.Marshal(dto)
		if err != nil {
			return "", err
		}
		encoded = append(encoded, b)
	}
	slices.SortFunc(encoded, func(a, b json.RawMessage) int { return bytes.Compare(a, b) })

	data, err := json.Marshal(struct {
		Format int               `json:"format"`
		Rows   []json.RawMessage `json:"rows"`
	}{Format: int(format), Rows: encoded})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}
