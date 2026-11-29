package usecases

import (
	"fmt"
	"strings"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Строковые значения enum'ов в РНК. Модели строк не знают: маппинги остаются у клиентов, здесь у парсера

// rnkRecordTypeNames заголовки колонок часов в нижнем регистре
var rnkRecordTypeNames = map[string]models.RecordType{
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

// rnkRecordType разбирает заголовок колонки часов: регистр и повторные пробелы не важны
func rnkRecordType(name string) (models.RecordType, error) {
	if t, ok := rnkRecordTypeNames[strings.ToLower(rnkNormalize(name))]; ok {
		return t, nil
	}
	return 0, ErrUnexpectedRecordType
}

// rnkRecordTypeName заголовок колонки часов для текста ошибок
func rnkRecordTypeName(t models.RecordType) string {
	for name, v := range rnkRecordTypeNames {
		if v == t {
			return name
		}
	}
	return fmt.Sprintf("RecordType(%d)", int(t))
}

// rnkWorkTypeNames значения колонки «Тип» как в РНК
var rnkWorkTypeNames = map[string]models.WorkType{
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

// rnkWorkType разбирает колонку «Тип»: регистр важен, повторные пробелы нет
func rnkWorkType(s string) (models.WorkType, error) {
	if t, ok := rnkWorkTypeNames[rnkNormalize(s)]; ok {
		return t, nil
	}
	return 0, ErrUnexpectedWorkType
}

// rnkTerm разбирает строку семестра: `1й семестр`, `2й семестр`
func rnkTerm(s string) (models.Term, error) {
	switch strings.ToLower(rnkNormalize(s)) {
	case "1й семестр":
		return models.TermFirst, nil
	case "2й семестр":
		return models.TermSecond, nil
	default:
		return 0, ErrUnexpectedTerm
	}
}

// rnkGroupTypeNames суффиксы названия группы РНК. Аспиранты суффикса не имеют
var rnkGroupTypeNames = map[string]models.GroupType{
	"б":   models.GroupTypeBachelor,
	"бз":  models.GroupTypeBachelorPartTime,
	"бзу": models.GroupTypeBachelorPartTimeAccelerated,
	"с":   models.GroupTypeSpecialist,
	"сз":  models.GroupTypeSpecialistPartTime,
	"сзу": models.GroupTypeSpecialistPartTimeAccelerated,
	"м":   models.GroupTypeMaster,
	"мз":  models.GroupTypeMasterPartTime,
}

// rnkGroupType разбирает суффикс студенческой группы (`б`, `мз`, ...)
func rnkGroupType(s string) (models.GroupType, error) {
	if t, ok := rnkGroupTypeNames[strings.ToLower(strings.TrimSpace(s))]; ok {
		return t, nil
	}
	return 0, models.ErrUnexpectedGroupType
}

// validateImportOptions проверяет режим и галочки без учёта содержимого файла. Галочку на форму,
// которой нет в файле, проверяет ImportFile после разбора
func validateImportOptions(o models.ImportOptions) error {
	switch o.Mode() {
	case models.ImportModeReplace:
	case models.ImportModeIncrement:
		if len(o.ZeroForms()) > 0 {
			return fmt.Errorf("%w: zero forms are not allowed in increment mode", models.ErrInvalidImportOptions)
		}
	default:
		return fmt.Errorf("%w: unknown mode %d", models.ErrInvalidImportOptions, o.Mode())
	}
	for _, f := range o.ZeroForms() {
		switch f {
		case models.StudyFormFullTime, models.StudyFormPartTime, models.StudyFormPostgraduate:
		default:
			return fmt.Errorf("%w: unknown study form %d", models.ErrInvalidImportOptions, f)
		}
	}
	return nil
}
