// Package legacy разбор данных старого приложения (каталог data: подкаталоги годов с load.json и
// config.json) в итоговое состояние для переноса: история правок не читается. Персональных данных в
// пакете нет: имена приходят только из файлов
package legacy

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/IlinovFedor/pstu-tl/internal/chess"
	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Data годы legacy по возрастанию
type Data struct {
	Years []Year
}

// Year учебный год legacy: параметры, состав и записи
type Year struct {
	Name     int
	Params   YearParams
	Teachers []Teacher
	Records  []Record
	// Skipped записи с raw_data_error: не переносятся
	Skipped int
}

// YearParams параметры ведомости года
type YearParams struct {
	WageNormalHours    int
	ExtHourlyWageTier1 int
	ExtHourlyWageTier2 int
	ExtHourlyWageTier3 int
	WageTolerance      int
}

// Teacher человек в составе года. Name без должности, инициалы через пробел (`Иванов И. И.`)
type Teacher struct {
	Name string
	Job  models.Job
	Wage models.TeacherWage
}

// Group группа записи. Студенты: Faculty, Specialization, YearOfEnrollment, SequenceNumber, GroupType.
// Аспиранты (`ИТАС 2.3.1. СУО-24-1а`): Department, SNR, Specialization - программа, YearOfEnrollment,
// GroupType = models.GroupTypePostgraduate. Структура сравнима и годится ключом
type Group struct {
	Faculty          string
	Specialization   string
	Department       string
	SNR              string
	YearOfEnrollment int
	SequenceNumber   int
	GroupType        models.GroupType
}

// TeacherHours назначение преподавателя; Teacher - Teacher.Name
type TeacherHours struct {
	Teacher string
	Hours   int
	IsExtra bool
}

// Record запись года
type Record struct {
	Term       models.Term
	Discipline string
	Groups     []Group
	Subgroup   models.SubgroupType
	Students   int
	RecordType models.RecordType
	Hours      int
	Teachers   []TeacherHours
}

// defaultParams параметры года по умолчанию старого приложения: у годов без config.json (2021–2023) и у
// полей, которых в config.json нет. Одну цену часа extHourlyWage (config.json 2024) старое приложение не
// читало и показывало цены по умолчанию - так же и здесь
var defaultParams = YearParams{
	WageNormalHours: 800, ExtHourlyWageTier1: 360, ExtHourlyWageTier2: 450, ExtHourlyWageTier3: 500, WageTolerance: 35,
}

// missingDisciplines дисциплины, которых нет в disciplines своего года (2025, аспиранты ИТАС, 2 семестр),
// восстановлены по шахматке 2025 года и данным 2026
var missingDisciplines = map[string]string{
	"d-9sUBWZ9": "Научный семинар",
	"d-A2jdiiK": "Научная деятельность, направленная на подготовку диссертации к защите",
	"d-NvjepPL": "Подготовка публикаций и заявок на патенты и изобретения",
}

// recordTypes вид занятия по коду legacy. Сверено с колонкой «Виды занятий» исходной шахматки 2026
// (строка = orig_pos + 12)
var recordTypes = map[int]models.RecordType{
	0:  models.RecordTypeLecture,
	1:  models.RecordTypePractice,
	2:  models.RecordTypeLab,
	3:  models.RecordTypeKsr,
	4:  models.RecordTypeCourseProject,
	5:  models.RecordTypeCourseWork,
	6:  models.RecordTypeControlWork,
	7:  models.RecordTypePass,
	8:  models.RecordTypeDiffPass,
	9:  models.RecordTypeExam,
	10: models.RecordTypeStateExam,
	11: models.RecordTypeGek,
	12: models.RecordTypeThesis,
	13: models.RecordTypeThesisReview,
	14: models.RecordTypeStudyPractice,
	15: models.RecordTypeIndustrialPractice,
	16: models.RecordTypePreGraduatePractice,
}

const (
	legacyGroupTypePostgraduate = 2     // group_type записи: 0 - обычная, 1 - заочники, 2 - аспиранты
	tagExtra                    = "aux" // тег назначения доп. нагрузки
	vacancyPrefix               = "вакансия"
)

var (
	// regexPostgraduate `ИТАС 2.3.1. СУО-24-1а`, `БК НГИ 1.6.11 ГНГ-24-1а`: кафедра, СНР, программа, год
	regexPostgraduate = regexp.MustCompile(`^(.+?)\s+(\d+(?:\.\d+)+\.?)\s+([А-ЯЁа-яё]+)\s*-(\d\d)-\d+а$`)
	// regexInitials `А.В.` без пробела между инициалами
	regexInitials = regexp.MustCompile(`([А-ЯЁ]\.)\s*([А-ЯЁ]\.)`)
)

type fileTeacher struct {
	Name string   `json:"name"`
	Wage *float64 `json:"wage"`
	Pos  *int     `json:"pos"`
}

type fileDiscipline struct {
	Name string `json:"name"`
}

type fileRecord struct {
	Discipline   string                        `json:"discipline"`
	Sem          int                           `json:"sem"`
	Group        string                        `json:"group"`
	GroupType    int                           `json:"group_type"`
	Subgroup     int                           `json:"subgroup"`
	Students     int                           `json:"students"`
	Type         int                           `json:"type"`
	Hours        int                           `json:"hours"`
	Teachers     map[string][2]json.RawMessage `json:"teachers"`
	OrigPos      int                           `json:"orig_pos"`
	RawDataError bool                          `json:"raw_data_error"`
}

type fileLoad struct {
	Teachers    map[string]fileTeacher    `json:"teachers"`
	Disciplines map[string]fileDiscipline `json:"disciplines"`
	Records     map[string]fileRecord     `json:"records"`
}

type fileConfig struct {
	WageNormHours      int `json:"wageNormHours"`
	ExtHourlyWageTier1 int `json:"extHourlyWageTier1"`
	ExtHourlyWageTier2 int `json:"extHourlyWageTier2"`
	ExtHourlyWageTier3 int `json:"extHourlyWageTier3"`
	WageTolerance      int `json:"wageTolerance"`
}

// Load читает годы из dir: подкаталоги с именем-годом (2021, ...). Все ошибки разбора собираются в одну
func Load(dir string) (*Data, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []int
	for _, e := range entries {
		if n, err := strconv.Atoi(e.Name()); err == nil && e.IsDir() && len(e.Name()) == 4 {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("no year directories in %s", dir)
	}
	slices.Sort(names)
	data := &Data{}
	var errs []error
	for _, name := range names {
		y, err := loadYear(filepath.Join(dir, strconv.Itoa(name)), name)
		if err != nil {
			errs = append(errs, fmt.Errorf("year %d: %w", name, err))
			continue
		}
		data.Years = append(data.Years, *y)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return data, nil
}

func loadYear(dir string, name int) (*Year, error) {
	params, err := loadParams(filepath.Join(dir, "config.json"))
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "load.json"))
	if err != nil {
		return nil, err
	}
	var load fileLoad
	if err := json.Unmarshal(raw, &load); err != nil {
		return nil, fmt.Errorf("load.json: %w", err)
	}

	y := &Year{Name: name, Params: params}
	var errs []error
	teacherNames := make(map[string]string, len(load.Teachers)) // legacy id - Teacher.Name
	seen := map[string]bool{}
	for _, id := range sortedTeacherIDs(load.Teachers) {
		t, err := parseTeacher(load.Teachers[id])
		if err != nil {
			errs = append(errs, fmt.Errorf("teacher %s: %w", id, err))
			continue
		}
		key := NameKey(t.Name)
		if seen[key] {
			errs = append(errs, fmt.Errorf("teacher %s: name %q is used twice in the year", id, t.Name))
			continue
		}
		seen[key] = true
		teacherNames[id] = t.Name
		y.Teachers = append(y.Teachers, t)
	}

	ids := make([]string, 0, len(load.Records))
	for id := range load.Records {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int {
		ra, rb := load.Records[a], load.Records[b]
		return cmp.Or(cmp.Compare(ra.Sem, rb.Sem), cmp.Compare(ra.OrigPos, rb.OrigPos), strings.Compare(a, b))
	})
	for _, id := range ids {
		r := load.Records[id]
		if r.RawDataError {
			y.Skipped++
			continue
		}
		rec, err := parseRecord(r, load.Disciplines, teacherNames)
		if err != nil {
			errs = append(errs, fmt.Errorf("record %s: %w", id, err))
			continue
		}
		y.Records = append(y.Records, rec)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	return y, nil
}

func loadParams(path string) (YearParams, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return defaultParams, nil
	}
	if err != nil {
		return YearParams{}, err
	}
	d := defaultParams
	c := fileConfig{
		WageNormHours: d.WageNormalHours, ExtHourlyWageTier1: d.ExtHourlyWageTier1, ExtHourlyWageTier2: d.ExtHourlyWageTier2,
		ExtHourlyWageTier3: d.ExtHourlyWageTier3, WageTolerance: d.WageTolerance,
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return YearParams{}, fmt.Errorf("config.json: %w", err)
	}
	if c.WageNormHours <= 0 {
		return YearParams{}, errors.New("config.json: wageNormHours must be positive")
	}
	return YearParams{
		WageNormalHours: c.WageNormHours, ExtHourlyWageTier1: c.ExtHourlyWageTier1, ExtHourlyWageTier2: c.ExtHourlyWageTier2,
		ExtHourlyWageTier3: c.ExtHourlyWageTier3, WageTolerance: c.WageTolerance,
	}, nil
}

// sortedTeacherIDs порядок состава: по pos legacy, без pos - в конце; затем по id
func sortedTeacherIDs(teachers map[string]fileTeacher) []string {
	ids := make([]string, 0, len(teachers))
	for id := range teachers {
		ids = append(ids, id)
	}
	pos := func(id string) int {
		if p := teachers[id].Pos; p != nil {
			return *p
		}
		return math.MaxInt
	}
	slices.SortFunc(ids, func(a, b string) int {
		return cmp.Or(cmp.Compare(pos(a), pos(b)), strings.Compare(a, b))
	})
	return ids
}

// parseTeacher `Доц. Иванов И.И.` - Иванов И. И., доцент. Заглушка вакансии (`Вакансия В.`) без должности
// в имени - ст. преподаватель
func parseTeacher(t fileTeacher) (Teacher, error) {
	if t.Wage == nil {
		return Teacher{}, errors.New("no wage")
	}
	wage := models.TeacherWage(*t.Wage)
	if !wage.IsValid() {
		return Teacher{}, fmt.Errorf("invalid wage %v", *t.Wage)
	}
	value := collapse(t.Name)
	name, job, ok := chess.ParseTeacher(value)
	if !ok {
		if !strings.HasPrefix(strings.ToLower(value), vacancyPrefix) {
			return Teacher{}, fmt.Errorf("no job prefix in %q", value)
		}
		name, job = value, models.JobSeniorLecturer
	}
	return Teacher{Name: regexInitials.ReplaceAllString(name, "$1 $2"), Job: job, Wage: wage}, nil
}

func parseRecord(r fileRecord, disciplines map[string]fileDiscipline, teacherNames map[string]string) (Record, error) {
	var rec Record
	switch r.Sem {
	case 1:
		rec.Term = models.TermFirst
	case 2:
		rec.Term = models.TermSecond
	default:
		return rec, fmt.Errorf("unknown sem %d", r.Sem)
	}
	discipline, ok := disciplines[r.Discipline]
	if ok {
		rec.Discipline = collapse(discipline.Name)
	} else {
		rec.Discipline = missingDisciplines[r.Discipline]
	}
	if rec.Discipline == "" {
		return rec, fmt.Errorf("unknown discipline %s", r.Discipline)
	}
	groups, err := parseGroups(r.Group, r.GroupType == legacyGroupTypePostgraduate)
	if err != nil {
		return rec, err
	}
	rec.Groups = groups
	if r.Subgroup < 0 || r.Subgroup > int(models.SubgroupTypeSecond) {
		return rec, fmt.Errorf("unknown subgroup %d", r.Subgroup)
	}
	rec.Subgroup = models.SubgroupType(r.Subgroup)
	if rec.RecordType, ok = recordTypes[r.Type]; !ok {
		return rec, fmt.Errorf("unknown type %d", r.Type)
	}
	if r.Students < 0 || r.Hours < 0 {
		return rec, fmt.Errorf("negative students %d or hours %d", r.Students, r.Hours)
	}
	rec.Students, rec.Hours = r.Students, r.Hours

	teacherIDs := make([]string, 0, len(r.Teachers))
	for id := range r.Teachers {
		teacherIDs = append(teacherIDs, id)
	}
	slices.Sort(teacherIDs)
	for _, id := range teacherIDs {
		name, ok := teacherNames[id]
		if !ok {
			return rec, fmt.Errorf("unknown teacher %s", id)
		}
		var hours int
		var tag string
		if err := json.Unmarshal(r.Teachers[id][0], &hours); err != nil || hours <= 0 {
			return rec, fmt.Errorf("teacher %s: invalid hours %s", id, r.Teachers[id][0])
		}
		if err := json.Unmarshal(r.Teachers[id][1], &tag); err != nil {
			return rec, fmt.Errorf("teacher %s: invalid tag %s", id, r.Teachers[id][1])
		}
		rec.Teachers = append(rec.Teachers, TeacherHours{Teacher: name, Hours: hours, IsExtra: tag == tagExtra})
	}
	return rec, nil
}

// parseGroups студенческие группы в формате шахматки (`ЭТФ РИС-21-1,2бз`) или группа аспирантов
func parseGroups(value string, postgraduate bool) ([]Group, error) {
	value = collapse(value)
	if postgraduate {
		m := regexPostgraduate.FindStringSubmatch(value)
		if m == nil {
			return nil, fmt.Errorf("unparsable postgraduate group %q", value)
		}
		yy, _ := strconv.Atoi(m[4])
		return []Group{{
			Department: m[1], SNR: m[2], Specialization: m[3], YearOfEnrollment: 2000 + yy,
			GroupType: models.GroupTypePostgraduate,
		}}, nil
	}
	parsed, err := chess.ParseGroups(value)
	if err != nil {
		return nil, fmt.Errorf("group %q: %w", value, err)
	}
	res := make([]Group, 0, len(parsed))
	for _, g := range parsed {
		res = append(res, Group{
			Faculty: g.Faculty, Specialization: g.Specialization, YearOfEnrollment: g.YearOfEnrollment,
			SequenceNumber: g.SequenceNumber, GroupType: g.GroupType,
		})
	}
	return res, nil
}

// NameKey ключ сравнения имён людей: без учёта регистра, повторных пробелов и ё/е
func NameKey(name string) string {
	return strings.ReplaceAll(strings.ToLower(collapse(name)), "ё", "е")
}

func collapse(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
