package usecases

import (
	"errors"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Контракт между разбором РНК (rnk_parser.go) и импортом (file_import_service.go, import_matcher.go).
// Разбор ничего не знает о БД: справочники здесь строками, id появляются после upsert при импорте

// rnkFormat вид шапки РНК
type rnkFormat int

const (
	rnkFormatStudentsRates rnkFormat = iota // студенты, после «Итого» ставки бюджет / контракт
	rnkFormatStudentsRub                    // студенты, после «Итого» «Объем стоимости курса на год, руб»
	rnkFormatPostgraduate                   // аспиранты: программа, кафедра, СНР; ставки бюджет / контракт
)

// rnkGroup группа строки РНК. Структура сравнима и годится ключом для intern.
//
// Студенты (`ЭТФ АСУ -21-1,2б` даёт две группы с номерами 1 и 2): faculty, specialization,
// yearOfEnrollment, sequenceNumber, groupType.
// Аспиранты: specialization это программа (ИИС, СУО, ...), department, snr, yearOfEnrollment
// (yearName − курс + 1), groupType = models.GroupTypePostgraduate; faculty пусто, sequenceNumber 0.
// Строки как в файле, без приведения регистра: регистр приводят модели при upsert
type rnkGroup struct {
	faculty          string
	specialization   string
	department       string
	snr              string
	yearOfEnrollment int // четыре цифры
	sequenceNumber   int
	groupType        models.GroupType
}

func (g rnkGroup) isPostgraduate() bool {
	return g.groupType == models.GroupTypePostgraduate
}

// rnkRow строка данных РНК
type rnkRow struct {
	rowNum     int // номер строки листа с 1, для ошибок
	term       models.Term
	section    string // подраздел: «Дисциплины МИР», «ИГА (почасовой фонд)», ...
	discipline string // без «12.», пробелы схлопнуты
	groups     []rnkGroup
	workType   models.WorkType
	laborHours int
	plan       models.Plan
}

// rnkFile результат разбора файла
type rnkFile struct {
	format rnkFormat
	rows   []rnkRow
	hash   string // SHA-256 (hex) разобранных строк, не зависит от их порядка
}

// studyForms формы обучения, которые встречаются в файле (по группам строк)
func (f *rnkFile) studyForms() (map[models.StudyForm]bool, error) {
	forms := map[models.StudyForm]bool{}
	for _, row := range f.rows {
		for _, g := range row.groups {
			form, err := g.groupType.StudyForm()
			if err != nil {
				return nil, err
			}
			forms[form] = true
		}
	}
	return forms, nil
}

// parseRNK разбирает первый лист РНК (.xls). Ошибки разбора копятся в *models.ParseError.
// yearName нужен для года набора аспирантов. Реализует задача 01; здесь заглушка
func parseRNK(data []byte, yearName int) (*rnkFile, error) {
	return nil, errors.ErrUnsupported
}
