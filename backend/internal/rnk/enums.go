//go:build ignore

// Выключено: импорт РНК не подключён к сервисам, пакет не собирается

package rnk

import (
	"fmt"
	"strings"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Строковые значения enum'ов в РНК. Модели строк не знают: маппинги остаются у клиентов, здесь у парсера

// recordTypeNames заголовки колонок часов в нижнем регистре
var recordTypeNames = map[string]models.RecordType{
	"лекций":      models.RecordTypeLecture,
	"практик":     models.RecordTypePractice,
	"кср":         models.RecordTypeKsr,
	"лаборат.":    models.RecordTypeLab,
	"экзамены":    models.RecordTypeExam,
	"зачеты":      models.RecordTypePass,
	"кр и кп":     models.RecordTypeCourseWork,
	"контр. раб.": models.RecordTypeControlWork,
	"уч. прак.":   models.RecordTypeStudyPractice,
	"вкр":         models.RecordTypeThesis,
	"гэк":         models.RecordTypeGek,
	"рец. вкр":    models.RecordTypeThesisReview,
	"нкр":         models.RecordTypeResearchWork,
	"рец. нкр":    models.RecordTypeResearchWorkReview,
}

// parseRecordType разбирает заголовок колонки часов: регистр и повторные пробелы не важны
func parseRecordType(name string) (models.RecordType, error) {
	if t, ok := recordTypeNames[strings.ToLower(normalize(name))]; ok {
		return t, nil
	}
	return 0, ErrUnexpectedRecordType
}

// RecordTypeName заголовок колонки часов для текста ошибок
func RecordTypeName(t models.RecordType) string {
	for name, v := range recordTypeNames {
		if v == t {
			return name
		}
	}
	return fmt.Sprintf("RecordType(%d)", int(t))
}

// workTypeNames значения колонки «Тип» как в РНК
var workTypeNames = map[string]models.WorkType{
	"":                     models.WorkTypeNone,
	"Дисциплины (модули)":  models.WorkTypeDisciplines,
	"Дисциплины (модули)в": models.WorkTypeDisciplinesV,
	"П":                    models.WorkTypeP,
	"Пв":                   models.WorkTypePV,
	"МиЕН":                 models.WorkTypeMiEN,
	"МиЕНв":                models.WorkTypeMiENV,
	"ПиНИР":                models.WorkTypePiNIR,
	"М":                    models.WorkTypeM,
	"У":                    models.WorkTypeU,
	"Научные исследования": models.WorkTypeResearch,
	"Практики":             models.WorkTypePractices,
}

// parseWorkType разбирает колонку «Тип»: регистр важен, повторные пробелы нет
func parseWorkType(s string) (models.WorkType, error) {
	if t, ok := workTypeNames[normalize(s)]; ok {
		return t, nil
	}
	return 0, ErrUnexpectedWorkType
}

// parseTerm разбирает строку семестра: `1й семестр`, `2й семестр`
func parseTerm(s string) (models.Term, error) {
	switch strings.ToLower(normalize(s)) {
	case "1й семестр":
		return models.TermFirst, nil
	case "2й семестр":
		return models.TermSecond, nil
	default:
		return 0, ErrUnexpectedTerm
	}
}

// groupTypeNames суффиксы названия группы РНК. Аспиранты суффикса не имеют
var groupTypeNames = map[string]models.GroupType{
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

// parseGroupType разбирает суффикс студенческой группы (`б`, `мз`, ...)
func parseGroupType(s string) (models.GroupType, error) {
	if t, ok := groupTypeNames[strings.ToLower(strings.TrimSpace(s))]; ok {
		return t, nil
	}
	return 0, models.ErrUnexpectedGroupType
}
