package models

import "fmt"

// groupTypeSuffixes обозначения типа группы в её имени (`ЭТФ АСУ -21-1б`)
var groupTypeSuffixes = map[GroupType]string{
	GroupTypeBachelor:                    "б",
	GroupTypeBachelorPartTime:            "бз",
	GroupTypeBachelorPartTimeAccelerated: "бзу",
	GroupTypeBachelorEvening:             "боз",
	GroupTypeBachelorEveningAccelerated:  "бозу",
	GroupTypeSpecialist:                  "с",
	GroupTypeMaster:                      "м",
	GroupTypeMasterPartTime:              "мз",
	GroupTypeMasterEvening:               "моз",
	GroupTypePostgraduate:                "асп",
}

// Suffix обозначение типа группы: б, бз, ..., асп у аспирантов
func (g GroupType) Suffix() string {
	return groupTypeSuffixes[g]
}

// DisplayName имя группы для показа. owner - имя факультета у студентов и кафедры у аспирантов,
// specialization - имя специальности (программы у аспирантов). Студенты: `ЭТФ АСУ -21-1б`,
// аспиранты: `ИИС ИТАС 2.3.5 -21` (программа, кафедра, СНР, год набора)
func (g GroupData) DisplayName(owner, specialization string) string {
	yy := g.yearOfEnrollment % 100
	if pg, ok := g.Postgraduate(); ok {
		return fmt.Sprintf("%s %s %s -%02d", specialization, owner, pg.Snr(), yy)
	}
	st, _ := g.Student()
	return fmt.Sprintf("%s %s -%02d-%d%s", owner, specialization, yy, st.SequenceNumber(), g.groupType.Suffix())
}

// Course курс группы в учебном году yearName (`Year.Name`): номер года минус год набора плюс 1
func (g GroupData) Course(yearName int) int {
	return yearName - g.yearOfEnrollment + 1
}
