package chess

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

const (
	sheetBuildings   = "КорпусMap"
	sheetDepartments = "КафедраMap"
	vacancyPrefix    = "вакансия"
	vacancySheetRef  = "вакансии!"
)

// termSheets листы семестров
var termSheets = []struct {
	name string
	term models.Term
}{
	{"Осенний семестр", models.TermFirst},
	{"Весенний семестр", models.TermSecond},
}

var (
	// regexGroup группа `ЭТФ   РИС -21-1,2бз`: факультет, специальность, год, номера, тип
	regexGroup = regexp.MustCompile(`^([А-ЯЁа-яё]+)\s+([А-ЯЁа-яё\d]+)\s*-(\d\d)-(\d+(?:,\d+)*)([А-ЯЁа-яё]+)$`)
	// regexDepartment короткое имя кафедры в скобках в конце строки `Кафедра: ... (ИТАС)`
	regexDepartment = regexp.MustCompile(`\(([^()]+)\)\s*$`)
)

// recordTypes вид занятий по тексту колонки «Виды занятий» в нижнем регистре
var recordTypes = map[string]models.RecordType{
	"лек":      models.RecordTypeLecture,
	"пр":       models.RecordTypePractice,
	"кср":      models.RecordTypeKsr,
	"лаб":      models.RecordTypeLab,
	"экз":      models.RecordTypeExam,
	"зач":      models.RecordTypePass,
	"дифзач":   models.RecordTypeDiffPass,
	"кр":       models.RecordTypeCourseWork,
	"кп":       models.RecordTypeCourseProject,
	"контрраб": models.RecordTypeControlWork,
	"учпр":     models.RecordTypeStudyPractice,
	"прпр":     models.RecordTypeIndustrialPractice,
	"предпр":   models.RecordTypePreGraduatePractice,
	"руквкр":   models.RecordTypeThesis,
	"гэк":      models.RecordTypeGek,
	"госэкз":   models.RecordTypeStateExam,
	"рец":      models.RecordTypeThesisReview,
}

// groupTypes тип группы по суффиксу после номеров
var groupTypes = map[string]models.GroupType{
	"б":    models.GroupTypeBachelor,
	"бз":   models.GroupTypeBachelorPartTime,
	"бзу":  models.GroupTypeBachelorPartTimeAccelerated,
	"боз":  models.GroupTypeBachelorEvening,
	"бозу": models.GroupTypeBachelorEveningAccelerated,
	"с":    models.GroupTypeSpecialist,
	"м":    models.GroupTypeMaster,
	"мз":   models.GroupTypeMasterPartTime,
	"моз":  models.GroupTypeMasterEvening,
}

// jobs должность по префиксу имени преподавателя; длинные префиксы идут первыми
var jobs = []struct {
	prefix string
	job    models.UserRole
}{
	{"зав. каф.", models.UserRoleDepartmentHead},
	{"ст. пр.", models.UserRoleSeniorLecturer},
	{"асс.", models.UserRoleAssistant},
	{"доц.", models.UserRoleAssociateProfessor},
	{"проф.", models.UserRoleProfessor},
	{"декан", models.UserRoleDean},
}

// requirements требования к аудитории по сокращению
var requirements = map[string]models.ClassroomRequirements{
	"ид": models.RequirementInteractiveBoard,
	"ма": models.RequirementMultimedia,
	"мд": models.RequirementMarkerBoard,
}

// Заголовки шапки после norm
const (
	headerDiscipline   = "наименование дисциплины"
	headerGroup        = "факультет, группа"
	headerStudents     = "кол. студ."
	headerSubgroup     = "подгруппа"
	headerRecordType   = "виды занятий"
	headerHours        = "кол-во часов"
	headerSum          = "сумма часов"
	headerStream       = "№ потока"
	headerBuilding     = "корпус"
	headerClassroom    = "аудитория"
	headerRequirements = "требования к аудитории"
	headerComment      = "комментарий"
	headerBefore       = "до смены расписания" // 1 нед, следом 2 нед
	headerAfter        = "после смены расписания"
	headerPK           = "pk" // GUID 1С: не читается, только отделяет колонки преподавателей
)

// requiredHeaders колонки, без которых лист не разбирается
var requiredHeaders = []string{
	headerDiscipline, headerGroup, headerStudents, headerSubgroup, headerRecordType, headerHours, headerStream,
	headerBuilding, headerClassroom, headerRequirements, headerComment, headerBefore, headerAfter,
}

// collapse схлопывает пробельные символы, в том числе переводы строк
func collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// norm ключ для сравнения: схлопнутые пробелы, нижний регистр, без сноски `*` в конце
func norm(s string) string {
	return strings.TrimRight(strings.ToLower(collapse(s)), " *")
}

func cellName(row, col int) string {
	name, _ := excelize.CoordinatesToCellName(col+1, row+1)
	return name
}

func cell(rows [][]string, r, c int) string {
	if r < 0 || r >= len(rows) || c < 0 || c >= len(rows[r]) {
		return ""
	}
	return rows[r][c]
}

// teacherColumn колонка преподавателя кафедры файла. Пустое name - колонка без имени в шапке: ненулевые
// часы в ней ошибка
type teacherColumn struct {
	col  int
	name string
}

// sheetLayout колонки листа семестра
type sheetLayout struct {
	header   int            // строка шапки
	cols     map[string]int // по заголовкам
	base     []int          // колонки записи: пустые во всех - пустая строка
	teachers []teacherColumn
}

// classroomRef аудитория в написании КорпусMap: корпус и аудитория той строки листа, где она есть
type classroomRef struct {
	building  string
	classroom string
}

type parser struct {
	f    *excelize.File
	opts Options
	errs *ParseError

	buildings   map[string]map[string]classroomRef // norm корпуса - norm аудитории - написание КорпусMap
	departments map[string]string                  // norm кафедры - первое написание КафедраMap
	teachers    map[string]map[string]string       // norm кафедры - norm заголовка «Доц. Архипов А. В.» - Teacher.Name
	file        File
}

// Parse разбирает шахматку (.xlsm/.xlsx). Ошибки ячеек копятся в *ParseError; отсутствие листа или шапки
// останавливает разбор сразу
func Parse(data []byte, opts Options) (*File, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrCannotOpen, err)
	}
	defer f.Close()

	p := &parser{f: f, opts: opts, errs: NewParseError(nil)}
	if err := p.parse(); err != nil {
		return nil, err
	}
	if p.errs.HasErrors() {
		return nil, p.errs
	}
	p.collectRowCatalogs()
	hash, err := hashRows(p.file.Rows)
	if err != nil {
		return nil, err
	}
	p.file.Hash = hash
	return &p.file, nil
}

func (p *parser) fail(err error, sheet string, row, col int, value string) {
	p.errs.AddErr(NewCellError(err, sheet, cellName(row, col), value))
}

func (p *parser) rows(sheet string) ([][]string, error) {
	if idx, _ := p.f.GetSheetIndex(sheet); idx < 0 {
		return nil, fmt.Errorf("%w: %s", ErrSheetNotFound, sheet)
	}
	rows, err := p.f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrCannotOpen, sheet, err)
	}
	return rows, nil
}

func (p *parser) parse() error {
	if err := p.parseBuildings(); err != nil {
		return err
	}
	if err := p.parseDepartments(); err != nil {
		return err
	}
	for _, s := range termSheets {
		if err := p.parseTermSheet(s.name, s.term); err != nil {
			return err
		}
	}
	return nil
}

// parseBuildings КорпусMap: A - корпус, B - имя диапазона Excel (не нужно), дальше аудитории.
// Строки листа с одинаковым корпусом сливаются, точные повторы аудиторий убираются
func (p *parser) parseBuildings() error {
	rows, err := p.rows(sheetBuildings)
	if err != nil {
		return err
	}
	p.buildings = map[string]map[string]classroomRef{}
	index := map[string]int{} // корпус - индекс в File.Buildings
	for r := range rows {
		name := collapse(cell(rows, r, 0))
		if name == "" {
			continue
		}
		refs := p.buildings[norm(name)]
		if refs == nil {
			refs = map[string]classroomRef{}
			p.buildings[norm(name)] = refs
		}
		i, ok := index[name]
		if !ok {
			i = len(p.file.Buildings)
			index[name] = i
			p.file.Buildings = append(p.file.Buildings, Building{Name: name})
		}
		b := &p.file.Buildings[i]
		for c := 2; c < len(rows[r]); c++ {
			room := collapse(rows[r][c])
			if room == "" {
				continue
			}
			if _, ok := refs[norm(room)]; !ok {
				refs[norm(room)] = classroomRef{building: name, classroom: room}
			}
			if !slices.Contains(b.Classrooms, room) {
				b.Classrooms = append(b.Classrooms, room)
			}
		}
	}
	return nil
}

// parseDepartments КафедраMap: A - кафедра, B - имя диапазона Excel, дальше «Должность Фамилия И. О.».
// Кафедры берутся все, и с одними вакансиями тоже; точные повторы кафедр и преподавателей убираются
func (p *parser) parseDepartments() error {
	rows, err := p.rows(sheetDepartments)
	if err != nil {
		return err
	}
	p.departments = map[string]string{}
	p.teachers = map[string]map[string]string{}
	seenDepartments := map[string]bool{}
	seenTeachers := map[[2]string]bool{}
	for r := range rows {
		dep := collapse(cell(rows, r, 0))
		if dep == "" {
			continue
		}
		p.file.Departments = appendNew(p.file.Departments, seenDepartments, dep)
		if _, ok := p.departments[norm(dep)]; !ok {
			p.departments[norm(dep)] = dep
		}
		byHeader := p.teachers[norm(dep)]
		if byHeader == nil {
			byHeader = map[string]string{}
			p.teachers[norm(dep)] = byHeader
		}
		for c := 2; c < len(rows[r]); c++ {
			value := collapse(rows[r][c])
			if value == "" || strings.HasPrefix(norm(value), vacancyPrefix) {
				continue
			}
			name, job, ok := parseTeacher(value)
			if !ok {
				p.fail(ErrUnexpectedJob, sheetDepartments, r, c, value)
				continue
			}
			byHeader[norm(value)] = name
			if key := [2]string{dep, name}; !seenTeachers[key] {
				seenTeachers[key] = true
				p.file.Teachers = append(p.file.Teachers, Teacher{Department: dep, Name: name, Job: job})
			}
		}
	}
	return nil
}

// parseTeacher «Доц. Архипов А. В.» - «Архипов А. В.», доцент
func parseTeacher(value string) (string, models.UserRole, bool) {
	lower := strings.ToLower(value)
	for _, j := range jobs {
		if rest, ok := strings.CutPrefix(lower, j.prefix+" "); ok && strings.TrimSpace(rest) != "" {
			return strings.TrimSpace(value[len(value)-len(rest):]), j.job, true
		}
	}
	return "", 0, false
}

func (p *parser) parseTermSheet(sheet string, term models.Term) error {
	rows, err := p.rows(sheet)
	if err != nil {
		return err
	}
	layout, ok := p.parseLayout(sheet, rows)
	if !ok {
		return fmt.Errorf("%w: %s", ErrHeaderNotFound, sheet)
	}
	for r := layout.header + 2; r < len(rows); r++ { // за шапкой строка «1 нед / 2 нед»
		if isSkippedRow(rows, r, layout) {
			continue
		}
		if row, ok := p.parseRow(sheet, term, rows, r, layout); ok {
			p.file.Rows = append(p.file.Rows, row)
		}
	}
	return nil
}

// parseLayout шапка листа, кафедра файла и колонки преподавателей. false - шапки нет
func (p *parser) parseLayout(sheet string, rows [][]string) (sheetLayout, bool) {
	l := sheetLayout{header: -1, cols: map[string]int{}}
	for r := range rows {
		if norm(cell(rows, r, 0)) == headerDiscipline {
			l.header = r
			break
		}
	}
	if l.header < 0 {
		return l, false
	}
	for c, v := range rows[l.header] {
		if h := norm(v); h != "" {
			if _, dup := l.cols[h]; !dup {
				l.cols[h] = c
			}
		}
	}

	last := -1
	for _, h := range requiredHeaders {
		c, ok := l.cols[h]
		if !ok {
			p.fail(ErrMissingColumn, sheet, l.header, 0, h)
			continue
		}
		l.base = append(l.base, c)
		if h == headerBefore || h == headerAfter {
			l.base = append(l.base, c+1) // 2 нед
			c++
		}
		last = max(last, c)
	}
	for _, h := range []string{headerSum, headerPK} {
		if c, ok := l.cols[h]; ok {
			last = max(last, c)
		}
	}
	if len(l.base) != len(requiredHeaders)+2 {
		return l, true // без колонок строки не разобрать; ошибки уже есть
	}

	p.parseDepartment(sheet, rows, l.header)
	if p.opts.TeacherHours {
		l.teachers = p.teacherColumns(sheet, rows, last+1)
	}
	return l, true
}

// parseDepartment кафедра файла из строки `Кафедра: Кафедра "..." (ИТАС)` над шапкой; на всех листах одна.
// Написание берётся из КафедраMap
func (p *parser) parseDepartment(sheet string, rows [][]string, header int) {
	for r := 0; r < header; r++ {
		value := collapse(cell(rows, r, 0))
		if !strings.HasPrefix(norm(value), "кафедра:") {
			continue
		}
		m := regexDepartment.FindStringSubmatch(value)
		var dep string
		if m != nil {
			dep = p.departments[norm(m[1])]
		}
		switch {
		case dep == "":
			p.fail(ErrUnknownDepartment, sheet, r, 0, value)
		case p.file.Department == "":
			p.file.Department = dep
		case p.file.Department != dep:
			p.fail(ErrUnknownDepartment, sheet, r, 0, value)
		}
		return
	}
	p.fail(ErrUnknownDepartment, sheet, 0, 0, "")
}

// teacherColumns колонки преподавателей от from: имена в первой строке листа. Вакансии пропускаются,
// в том числе с пустым заголовком-формулой на лист «Вакансии» без сохранённого значения
func (p *parser) teacherColumns(sheet string, rows [][]string, from int) []teacherColumn {
	width := 0
	for _, row := range rows {
		width = max(width, len(row))
	}
	byHeader := p.teachers[norm(p.file.Department)]
	var res []teacherColumn
	seen := map[string]bool{}
	for c := from; c < width; c++ {
		value := collapse(cell(rows, 0, c))
		if value == "" {
			formula, _ := p.f.GetCellFormula(sheet, cellName(0, c))
			if !strings.Contains(strings.ToLower(formula), vacancySheetRef) {
				res = append(res, teacherColumn{col: c})
			}
			continue
		}
		if strings.HasPrefix(norm(value), vacancyPrefix) {
			continue
		}
		name, ok := byHeader[norm(value)]
		switch {
		case !ok:
			p.fail(ErrUnknownTeacher, sheet, 0, c, value)
		case seen[name]:
			p.fail(ErrDuplicateTeacherColumn, sheet, 0, c, value)
		default:
			seen[name] = true
			res = append(res, teacherColumn{col: c, name: name})
		}
	}
	return res
}

// isSkippedRow пустая строка (в том числе итоги по преподавателям) или строка раздела: заполнена только
// дисциплина
func isSkippedRow(rows [][]string, r int, l sheetLayout) bool {
	discipline := l.cols[headerDiscipline]
	for _, c := range l.base {
		if c != discipline && strings.TrimSpace(cell(rows, r, c)) != "" {
			return false
		}
	}
	return true
}

func (p *parser) parseRow(sheet string, term models.Term, rows [][]string, r int, l sheetLayout) (Row, bool) {
	errs := len(p.errs.Cells())
	get := func(h string) (string, int) {
		c := l.cols[h]
		return strings.TrimSpace(cell(rows, r, c)), c
	}
	number := func(h string, required bool) int {
		v, c := get(h)
		if v == "" && !required {
			return 0
		}
		n, err := parseNumber(v)
		if err != nil {
			p.fail(err, sheet, r, c, v)
		}
		return n
	}

	row := Row{RowNum: r + 1, Sheet: sheet, Term: term}
	if v, c := get(headerDiscipline); v == "" {
		p.fail(ErrEmptyDiscipline, sheet, r, c, v)
	} else {
		row.Discipline = collapse(v)
	}
	v, c := get(headerGroup)
	groups, err := parseGroups(v)
	if err != nil {
		p.fail(err, sheet, r, c, v)
	}
	row.Groups = groups
	row.Students = number(headerStudents, true)
	v, c = get(headerSubgroup)
	switch v {
	case "":
		row.Subgroup = models.SubgroupTypeBoth
	case "1":
		row.Subgroup = models.SubgroupTypeFirst
	case "2":
		row.Subgroup = models.SubgroupTypeSecond
	default:
		p.fail(ErrUnexpectedSubgroup, sheet, r, c, v)
	}
	v, c = get(headerRecordType)
	recordType, ok := recordTypes[strings.ToLower(v)]
	if !ok {
		p.fail(ErrUnexpectedRecordType, sheet, r, c, v)
	}
	row.RecordType = recordType
	row.Hours = number(headerHours, true)
	if v, _ := get(headerStream); v != "" {
		n := number(headerStream, true)
		row.Stream = &n
	}
	p.parseClassroom(sheet, rows, r, l, &row)
	v, c = get(headerRequirements)
	req, err := parseRequirements(v)
	if err != nil {
		p.fail(err, sheet, r, c, v)
	}
	row.Requirements = req
	row.Comment, _ = get(headerComment)
	row.BeforeWeek1 = number(headerBefore, false)
	row.AfterWeek1 = number(headerAfter, false)
	for _, w := range []struct {
		dst *int
		col int
	}{{&row.BeforeWeek2, l.cols[headerBefore] + 1}, {&row.AfterWeek2, l.cols[headerAfter] + 1}} {
		if v := strings.TrimSpace(cell(rows, r, w.col)); v != "" {
			n, err := parseNumber(v)
			if err != nil {
				p.fail(err, sheet, r, w.col, v)
			}
			*w.dst = n
		}
	}

	for _, t := range l.teachers {
		v := strings.TrimSpace(cell(rows, r, t.col))
		if v == "" {
			continue
		}
		n, err := parseNumber(v)
		switch {
		case err != nil:
			p.fail(err, sheet, r, t.col, v)
		case n == 0:
		case t.name == "":
			p.fail(ErrUnknownTeacher, sheet, r, t.col, v)
		default:
			row.Teachers = append(row.Teachers, TeacherHours{Teacher: t.name, Hours: n, Cell: cellName(r, t.col)})
		}
	}
	return row, len(p.errs.Cells()) == errs
}

// parseClassroom корпус и аудитория: обе пусты или обе из КорпусMap. В Row пишется написание КорпусMap
func (p *parser) parseClassroom(sheet string, rows [][]string, r int, l sheetLayout, row *Row) {
	bc, cc := l.cols[headerBuilding], l.cols[headerClassroom]
	building, classroom := collapse(cell(rows, r, bc)), collapse(cell(rows, r, cc))
	switch {
	case building == "" && classroom == "":
	case building == "":
		p.fail(ErrIncompleteClassroom, sheet, r, bc, building)
	case classroom == "":
		p.fail(ErrIncompleteClassroom, sheet, r, cc, classroom)
	case p.buildings[norm(building)] == nil:
		p.fail(ErrUnknownBuilding, sheet, r, bc, building)
	default:
		ref, ok := p.buildings[norm(building)][norm(classroom)]
		if !ok {
			p.fail(ErrUnknownClassroom, sheet, r, cc, classroom)
			return
		}
		row.Building, row.Classroom = ref.building, ref.classroom
	}
}

// parseNumber целое неотрицательное число ячейки; Excel хранит числа как float
func parseNumber(v string) (int, error) {
	f, err := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64)
	if err != nil || math.IsNaN(f) || f < 0 || f > math.MaxInt32 || math.Abs(f-math.Round(f)) > 1e-9 {
		return 0, ErrUnparsableNumber
	}
	return int(math.Round(f)), nil
}

// parseGroups `ЭТФ   РИС -21-1,2бз` - группы 1 и 2
func parseGroups(v string) ([]Group, error) {
	m := regexGroup.FindStringSubmatch(collapse(v))
	if m == nil {
		return nil, ErrUnparsableGroupCell
	}
	groupType, ok := groupTypes[strings.ToLower(m[5])]
	if !ok {
		return nil, ErrUnexpectedGroupType
	}
	year, _ := strconv.Atoi(m[3])
	var res []Group
	for _, s := range strings.Split(m[4], ",") {
		n, _ := strconv.Atoi(s)
		res = append(res, Group{
			Faculty:          m[1],
			Specialization:   m[2],
			YearOfEnrollment: 2000 + year,
			SequenceNumber:   n,
			GroupType:        groupType,
		})
	}
	return res, nil
}

// parseRequirements `ИД, МА`
func parseRequirements(v string) (models.ClassroomRequirements, error) {
	var res models.ClassroomRequirements
	for _, s := range strings.Split(v, ",") {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" {
			continue
		}
		r, ok := requirements[s]
		if !ok {
			return 0, ErrUnexpectedRequirement
		}
		res |= r
	}
	return res, nil
}

// collectRowCatalogs справочники строк в порядке появления: дисциплины, факультеты, специальности, группы
func (p *parser) collectRowCatalogs() {
	disciplines, faculties, specializations, groups := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[Group]bool{}
	f := &p.file
	for _, r := range f.Rows {
		f.Disciplines = appendNew(f.Disciplines, disciplines, r.Discipline)
		for _, g := range r.Groups {
			f.Faculties = appendNew(f.Faculties, faculties, g.Faculty)
			f.Specializations = appendNew(f.Specializations, specializations, g.Specialization)
			f.Groups = appendNew(f.Groups, groups, g)
		}
	}
}

// appendNew добавляет v, если его ещё не было: точное сравнение, варианты регистра остаются
func appendNew[T comparable](list []T, seen map[T]bool, v T) []T {
	if seen[v] {
		return list
	}
	seen[v] = true
	return append(list, v)
}

// hashRows хеш плана строк: без номеров строк листа и часов преподавателей, не зависит от порядка строк
func hashRows(rows []Row) (string, error) {
	encoded := make([]string, len(rows))
	for i, r := range rows {
		r.Teachers = nil
		b, err := json.Marshal(r)
		if err != nil {
			return "", err
		}
		encoded[i] = string(b)
	}
	slices.Sort(encoded)
	b, err := json.Marshal(encoded)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}
