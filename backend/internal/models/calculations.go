package models

import (
	"math"
	"slices"
)

// Calculation калькуляция нагрузки - строка сводной ведомости ППС. Считается при чтении по живым записям
// года, не хранится. Доп. нагрузка (назначения с isExtra в записях очников и аспирантуры) входит в часы
// своей формы, но не в сверку со ставкой
type Calculation struct {
	FullTimeHoursTerm1     int
	FullTimeHoursTerm2     int
	PostgraduateHoursTerm1 int
	PostgraduateHoursTerm2 int
	ExtraHoursTerm1        int
	ExtraHoursTerm2        int
	// CalculatedWage основные часы за год / норма часов на ставку
	CalculatedWage float64
	// ExtraWage доп. нагрузка за год / норма часов на ставку
	ExtraWage          float64
	PartTimeHoursTerm1 int
	PartTimeHoursTerm2 int
	// PartTimeCostYearly часы заочников за год × стоимость часа по уровню должности, ₽
	PartTimeCostYearly int
	// WageDiffHours основные часы за год минус норма × ставка: + перегруз, - недобор
	WageDiffHours int
}

// Add сумма калькуляций (итоговые строки ведомости)
func (c Calculation) Add(o Calculation) Calculation {
	return Calculation{
		FullTimeHoursTerm1:     c.FullTimeHoursTerm1 + o.FullTimeHoursTerm1,
		FullTimeHoursTerm2:     c.FullTimeHoursTerm2 + o.FullTimeHoursTerm2,
		PostgraduateHoursTerm1: c.PostgraduateHoursTerm1 + o.PostgraduateHoursTerm1,
		PostgraduateHoursTerm2: c.PostgraduateHoursTerm2 + o.PostgraduateHoursTerm2,
		ExtraHoursTerm1:        c.ExtraHoursTerm1 + o.ExtraHoursTerm1,
		ExtraHoursTerm2:        c.ExtraHoursTerm2 + o.ExtraHoursTerm2,
		CalculatedWage:         c.CalculatedWage + o.CalculatedWage,
		ExtraWage:              c.ExtraWage + o.ExtraWage,
		PartTimeHoursTerm1:     c.PartTimeHoursTerm1 + o.PartTimeHoursTerm1,
		PartTimeHoursTerm2:     c.PartTimeHoursTerm2 + o.PartTimeHoursTerm2,
		PartTimeCostYearly:     c.PartTimeCostYearly + o.PartTimeCostYearly,
		WageDiffHours:          c.WageDiffHours + o.WageDiffHours,
	}
}

// LoadRecord запись года с формой обучения её групп - вход калькуляций
type LoadRecord struct {
	Data RecordData
	Form StudyForm
}

// RecordStudyForm форма обучения записи по типам её групп. Строка шахматки - одна ячейка групп с одним
// типом, так что форма у импортированной записи одна; запись без групп или с группами разных форм
// (только ручная) считается очной
func RecordStudyForm(types []GroupType) (StudyForm, error) {
	var form StudyForm
	for i, t := range types {
		f, err := t.StudyForm()
		if err != nil {
			return 0, err
		}
		if i > 0 && f != form {
			return StudyFormFullTime, nil
		}
		form = f
	}
	if len(types) == 0 {
		return StudyFormFullTime, nil
	}
	return form, nil
}

// WageTier уровень должности для стоимости часа заочников и итоговых строк ведомости: 1 - ассистент и
// ст. преподаватель, 2 - доцент, 3 - профессор, зав. кафедрой и декан. 0 - диспетчер
func (j Job) WageTier() int {
	switch j {
	case JobAssistant, JobSeniorLecturer:
		return 1
	case JobAssociateProfessor:
		return 2
	case JobProfessor, JobDepartmentHead, JobDean:
		return 3
	}
	return 0
}

// ExtHourlyWage стоимость часа заочников года для уровня должности tier
func (y YearData) ExtHourlyWage(tier int) int {
	switch tier {
	case 1:
		return y.extHourlyWageTier1
	case 2:
		return y.extHourlyWageTier2
	case 3:
		return y.extHourlyWageTier3
	}
	return 0
}

// addHours часы формы form в семестре term; extra - доп. нагрузка (у заочников не выделяется)
func (c *Calculation) addHours(form StudyForm, term Term, hours int, extra bool) {
	first := term == TermFirst
	switch form {
	case StudyFormPartTime:
		if first {
			c.PartTimeHoursTerm1 += hours
		} else {
			c.PartTimeHoursTerm2 += hours
		}
		return
	case StudyFormPostgraduate:
		if first {
			c.PostgraduateHoursTerm1 += hours
		} else {
			c.PostgraduateHoursTerm2 += hours
		}
	default:
		if first {
			c.FullTimeHoursTerm1 += hours
		} else {
			c.FullTimeHoursTerm2 += hours
		}
	}
	if extra {
		if first {
			c.ExtraHoursTerm1 += hours
		} else {
			c.ExtraHoursTerm2 += hours
		}
	}
}

// mainHours основные часы за год: очники и аспирантура без доп. нагрузки
func (c Calculation) mainHours() int {
	return c.FullTimeHoursTerm1 + c.FullTimeHoursTerm2 + c.PostgraduateHoursTerm1 + c.PostgraduateHoursTerm2 -
		c.ExtraHoursTerm1 - c.ExtraHoursTerm2
}

func shareOf(hours, norm int) float64 {
	if norm == 0 {
		return 0
	}
	return float64(hours) / float64(norm)
}

// TeacherInYear строка состава teacher попадает в сводную ведомость года: преподаватель (не диспетчер),
// и строка и пользователь живые (deletedUsers - удалённые пользователи) или есть назначение на живой записи
func TeacherInYear(teacher YearTeacherData, deletedUsers DeletedIDs, records []LoadRecord) bool {
	if !teacher.IsTeacher() {
		return false
	}
	return teacher.DeletedAt() == nil && !deletedUsers[teacher.UserID()] || slices.ContainsFunc(records, func(r LoadRecord) bool {
		return r.Data.DeletedAt() == nil && r.Data.HasTeacher(teacher.UserID())
	})
}

// TeacherCalculation калькуляция преподавателя teacher (строка состава года year) по записям года.
// Должность и ставка - этого года. Удалённые записи не входят
func TeacherCalculation(year YearData, teacher YearTeacherData, records []LoadRecord) Calculation {
	teacherID := teacher.UserID()
	var c Calculation
	for _, r := range records {
		if r.Data.DeletedAt() != nil {
			continue
		}
		for _, t := range r.Data.Teachers() {
			if t.TeacherID() == teacherID {
				c.addHours(r.Form, r.Data.Term(), t.Hours(), t.IsExtra())
			}
		}
	}
	norm := year.WageNormalHours()
	main := c.mainHours()
	c.CalculatedWage = shareOf(main, norm)
	c.ExtraWage = shareOf(c.ExtraHoursTerm1+c.ExtraHoursTerm2, norm)
	c.PartTimeCostYearly = (c.PartTimeHoursTerm1 + c.PartTimeHoursTerm2) * year.ExtHourlyWage(teacher.Job().WageTier())
	var wage float64
	if w := teacher.Wage(); w != nil {
		wage = float64(*w)
	}
	c.WageDiffHours = main - int(math.Round(float64(norm)*wage))
	return c
}

// UndistributedCalculation нераспределённые часы года: по каждой живой записи часы записи минус
// распределённые, если часов записи больше (перераспределение не вычитается). Доля ставки - часы очников
// и аспирантуры / норма; стоимость заочников, отклонение и доп. нагрузка - 0
func UndistributedCalculation(year YearData, records []LoadRecord) Calculation {
	var c Calculation
	for _, r := range records {
		if r.Data.DeletedAt() != nil {
			continue
		}
		if rest := r.Data.Hours() - r.Data.DistributedHours(); rest > 0 {
			c.addHours(r.Form, r.Data.Term(), rest, false)
		}
	}
	c.CalculatedWage = shareOf(c.mainHours(), year.WageNormalHours())
	return c
}

// TeacherRow строка сводной ведомости ППС: строка состава года и калькуляция
type TeacherRow struct {
	Teacher     YearTeacher
	Calculation Calculation
}

// TeachersSummary сводная ведомость ППС года
type TeachersSummary struct {
	// Rows преподаватели, попавшие в ведомость (TeacherInYear), в порядке teachers
	Rows []TeacherRow
	// Tiers итоги по уровню должности (Job.WageTier), индекс - уровень 1..3
	Tiers [4]Calculation
	// Overall итог по всем строкам
	Overall Calculation
	// Undistributed нераспределённые часы года (UndistributedCalculation)
	Undistributed Calculation
}

// YearTeachersSummary сводная ведомость ППС года year по составу года teachers (удалённые строки тоже),
// удалённым пользователям deletedUsers и записям года records
func YearTeachersSummary(year YearData, teachers []YearTeacher, deletedUsers DeletedIDs, records []LoadRecord) TeachersSummary {
	s := TeachersSummary{Undistributed: UndistributedCalculation(year, records)}
	for _, t := range teachers {
		if !TeacherInYear(t.Data(), deletedUsers, records) {
			continue
		}
		c := TeacherCalculation(year, t.Data(), records)
		tier := t.Job().WageTier()
		s.Tiers[tier] = s.Tiers[tier].Add(c)
		s.Overall = s.Overall.Add(c)
		s.Rows = append(s.Rows, TeacherRow{Teacher: t, Calculation: c})
	}
	return s
}
