//go:build ignore

// Выключено: импорт РНК не подключён к сервисам, пакет не собирается

package rnk

import (
	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Format вид шапки РНК
type Format int

const (
	FormatStudentsRates Format = iota // студенты, после «Итого» ставки бюджет / контракт
	FormatStudentsRub                 // студенты, после «Итого» «Объем стоимости курса на год, руб»
	FormatPostgraduate                // аспиранты: программа, кафедра, СНР; ставки бюджет / контракт
)

// Group группа строки РНК. Структура сравнима и годится ключом для intern.
//
// Студенты (`ЭТФ АСУ -21-1,2б` даёт две группы с номерами 1 и 2): faculty, specialization,
// yearOfEnrollment, sequenceNumber, groupType.
// Аспиранты: specialization это программа (ИИС, СУО, ...), department, snr, yearOfEnrollment
// (yearName − курс + 1), groupType = models.GroupTypePostgraduate; faculty пусто, sequenceNumber 0.
// Строки как в файле, без приведения регистра: регистр приводят модели при upsert
type Group struct {
	Faculty          string
	Specialization   string
	Department       string
	SNR              string
	YearOfEnrollment int // четыре цифры
	SequenceNumber   int
	GroupType        models.GroupType
}

func (g Group) IsPostgraduate() bool {
	return g.GroupType == models.GroupTypePostgraduate
}

// Row строка данных РНК
type Row struct {
	RowNum     int // номер строки листа с 1, для ошибок
	Term       models.Term
	Section    string // подраздел: «Дисциплины МИР», «ИГА (почасовой фонд)», ...; только для разбора, в ключ и хеш не входит
	Discipline string // без «12.», пробелы схлопнуты
	Groups     []Group
	WorkType   models.WorkType
	LaborHours int
	Plan       models.Plan
}

// File результат разбора файла
type File struct {
	Format Format
	Rows   []Row
	Hash   string // SHA-256 (hex) разобранных строк, не зависит от их порядка
}

// StudyForms формы обучения, которые встречаются в файле (по группам строк)
func (f *File) StudyForms() (map[models.StudyForm]bool, error) {
	forms := map[models.StudyForm]bool{}
	for _, row := range f.Rows {
		for _, g := range row.Groups {
			form, err := g.GroupType.StudyForm()
			if err != nil {
				return nil, err
			}
			forms[form] = true
		}
	}
	return forms, nil
}
