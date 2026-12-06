package httptransport_test

import (
	"math"
	"net/http"
	"testing"
)

type calculations struct {
	FullTimeHoursTerm1     int     `json:"fullTimeHoursTerm1"`
	FullTimeHoursTerm2     int     `json:"fullTimeHoursTerm2"`
	PostgraduateHoursTerm1 int     `json:"postgraduateHoursTerm1"`
	PostgraduateHoursTerm2 int     `json:"postgraduateHoursTerm2"`
	ExtraHoursTerm1        int     `json:"extraHoursTerm1"`
	ExtraHoursTerm2        int     `json:"extraHoursTerm2"`
	CalculatedWage         float64 `json:"calculatedWage"`
	ExtraWage              float64 `json:"extraWage"`
	PartTimeHoursTerm1     int     `json:"partTimeHoursTerm1"`
	PartTimeHoursTerm2     int     `json:"partTimeHoursTerm2"`
	PartTimeCostYearly     int     `json:"partTimeCostYearly"`
	WageDiffHours          int     `json:"wageDiffHours"`
}

type teacherRow struct {
	yearTeacher
	calculations
}

type yearDiscipline struct {
	ID                    string      `json:"id"`
	Name                  string      `json:"name"`
	PlanHoursTotal        int         `json:"planHoursTotal"`
	DistributedHoursTotal int         `json:"distributedHoursTotal"`
	IsComplete            bool        `json:"isComplete"`
	HasErrors             bool        `json:"hasErrors"`
	HasDeleted            bool        `json:"hasDeleted"`
	HasFlagged            bool        `json:"hasFlagged"`
	Teachers              []entityRef `json:"teachers"`
}

func sameCalc(t *testing.T, name string, got, want calculations) {
	t.Helper()
	if math.Abs(got.CalculatedWage-want.CalculatedWage) > 1e-9 || math.Abs(got.ExtraWage-want.ExtraWage) > 1e-9 {
		t.Fatalf("%s wages: got %+v, want %+v", name, got, want)
	}
	got.CalculatedWage, got.ExtraWage = want.CalculatedWage, want.ExtraWage
	if got != want {
		t.Fatalf("%s: got %+v, want %+v", name, got, want)
	}
}

// TestYearLoad сводная ведомость ППС, дисциплины года и записи по преподавателю и дисциплине.
// Год: норма 900 ч, стоимость часа заочников 1/2/3 ₽ по уровням
func TestYearLoad(t *testing.T) {
	const unknownID = "01900000-0000-7000-8000-000000000000"
	c := newClient(t)
	e := newRecordEnv(t, c)
	faculty := createRef(t, c, "/faculties", "ГНФ")
	specialization := createRef(t, c, "/specializations", "НГД")
	partTime := createWith(t, c, "/groups", map[string]any{
		"facultyId": faculty, "specializationId": specialization, "yearOfEnrollment": 2022, "sequenceNumber": 1, "groupType": "bachelorPartTime",
	})
	teacher3 := createUser(t, c, "Васильев В. В.")
	addStaff(t, c, e.year, teacher3, "associateProfessor", 1)
	idle := createUser(t, c, "Григорьев Г. Г.")
	addStaff(t, c, e.year, idle, "assistant", 1)
	staffDeleted := createUser(t, c, "Дмитриев Д. Д.")
	addStaff(t, c, e.year, staffDeleted, "assistant", 1)
	physics := createRef(t, c, "/disciplines", "Физика")
	chemistry := createRef(t, c, "/disciplines", "Химия")

	// Математика: лекция очников 40 ч (30 + 6 доп.), лаба заочников 10 ч, удалённая запись с распределением
	createRecord(t, c, e.year, e.request(40, assign(e.teacher2, 6, true), assign(e.teacher1, 30, false)))
	lab := e.request(10, assign(e.teacher1, 10, false))
	lab["term"], lab["recordType"], lab["groups"] = 2, "lab", []string{partTime}
	createRecord(t, c, e.year, lab)
	deleted := createRecord(t, c, e.year, e.request(4, assign(e.teacher2, 4, false)))
	c.do(http.MethodDelete, "/records/"+deleted.ID, nil).expect(t, http.StatusNoContent, nil)
	// и удалённая помеченная запись без распределения: скрыта, её пометка не в счёт
	hidden := e.request(3)
	hidden["recordType"], hidden["flagged"] = "practice", true
	c.do(http.MethodDelete, "/records/"+createRecord(t, c, e.year, hidden).ID, nil).expect(t, http.StatusNoContent, nil)
	// Химия: только удалённая запись без распределения
	gone := e.request(5)
	gone["disciplineId"] = chemistry
	c.do(http.MethodDelete, "/records/"+createRecord(t, c, e.year, gone).ID, nil).expect(t, http.StatusNoContent, nil)
	// Физика: помеченная практика без распределения 8 ч во 2 сем, лекция 2 ч удалённого потом преподавателя
	practice := e.request(8)
	practice["flagged"] = true
	practice["disciplineId"], practice["term"], practice["recordType"] = physics, 2, "practice"
	createRecord(t, c, e.year, practice)
	lecture := e.request(2, assign(teacher3, 2, false))
	lecture["disciplineId"] = physics
	createRecord(t, c, e.year, lecture)
	c.do(http.MethodDelete, "/users/"+teacher3, nil).expect(t, http.StatusNoContent, nil)
	c.do(http.MethodDelete, "/users/"+idle, nil).expect(t, http.StatusNoContent, nil)
	// удалённые из состава года: с часами в живых записях остаются в ведомости, без часов - нет
	c.do(http.MethodDelete, "/years/"+e.year+"/users/"+e.teacher2, nil).expect(t, http.StatusNoContent, nil)
	c.do(http.MethodDelete, "/years/"+e.year+"/users/"+staffDeleted, nil).expect(t, http.StatusNoContent, nil)
	// в другом году часы не считаются; там у того же человека своя должность и ставка
	addStaff(t, c, e.otherYear, e.teacher1, "assistant", 0.5)
	createRecord(t, c, e.otherYear, e.request(100, assign(e.teacher1, 100, false)))

	t1Calc := calculations{FullTimeHoursTerm1: 30, PartTimeHoursTerm2: 10, CalculatedWage: 30.0 / 900, PartTimeCostYearly: 30, WageDiffHours: 30 - 900}
	t2Calc := calculations{FullTimeHoursTerm1: 6, ExtraHoursTerm1: 6, ExtraWage: 6.0 / 900, WageDiffHours: -450}
	t3Calc := calculations{FullTimeHoursTerm1: 2, CalculatedWage: 2.0 / 900, WageDiffHours: 2 - 900}

	var teachers struct {
		SummaryTier1      calculations `json:"summaryTier1"`
		SummaryTier2      calculations `json:"summaryTier2"`
		SummaryTier3      calculations `json:"summaryTier3"`
		SummaryOverall    calculations `json:"summaryOverall"`
		SummaryIncomplete calculations `json:"summaryIncomplete"`
		SummaryTeachers   []teacherRow `json:"summaryTeachers"`
	}
	c.do(http.MethodGet, "/years/"+e.year+"/calculations", nil).expect(t, http.StatusOK, &teachers)
	rows := map[string]teacherRow{}
	for _, r := range teachers.SummaryTeachers {
		rows[r.UserID] = r
	}
	if len(rows) != 3 || rows[idle].ID != "" || rows[staffDeleted].ID != "" || rows[e.dispatcher].ID != "" ||
		rows[teacher3].User.DeletedAt == nil || rows[teacher3].DeletedAt != nil ||
		rows[e.teacher2].DeletedAt == nil || rows[e.teacher2].User.DeletedAt != nil ||
		rows[e.teacher1].Job != "professor" || rows[e.teacher1].Wage == nil || *rows[e.teacher1].Wage != 1 ||
		rows[e.teacher1].User.Name != "Архипов А. В." || rows[e.teacher1].YearID != e.year {
		t.Fatalf("teachers: %+v", teachers.SummaryTeachers)
	}
	sameCalc(t, "teacher1", rows[e.teacher1].calculations, t1Calc)
	sameCalc(t, "teacher2", rows[e.teacher2].calculations, t2Calc)
	sameCalc(t, "teacher3", rows[teacher3].calculations, t3Calc)
	sameCalc(t, "tier1", teachers.SummaryTier1, t2Calc)
	sameCalc(t, "tier2", teachers.SummaryTier2, t3Calc)
	sameCalc(t, "tier3", teachers.SummaryTier3, t1Calc)
	sameCalc(t, "overall", teachers.SummaryOverall, calculations{
		FullTimeHoursTerm1: 38, PartTimeHoursTerm2: 10, ExtraHoursTerm1: 6, CalculatedWage: 32.0 / 900, ExtraWage: 6.0 / 900,
		PartTimeCostYearly: 30, WageDiffHours: (30 - 900) - 450 + (2 - 900),
	})
	// лекция 40 - 36 = 4 ч в 1 сем, практика 8 ч во 2 сем; удалённая запись не считается
	sameCalc(t, "incomplete", teachers.SummaryIncomplete, calculations{FullTimeHoursTerm1: 4, FullTimeHoursTerm2: 8, CalculatedWage: 12.0 / 900})

	var byTeacher struct {
		Teacher      teacherRow   `json:"teacher"`
		Calculations calculations `json:"calculations"`
		Records      []record     `json:"records"`
	}
	c.do(http.MethodGet, "/years/"+e.year+"/calculations/"+e.teacher2, nil).expect(t, http.StatusOK, &byTeacher)
	if byTeacher.Teacher.UserID != e.teacher2 || byTeacher.Teacher.ID != rows[e.teacher2].ID || byTeacher.Teacher.DeletedAt == nil ||
		len(byTeacher.Records) != 2 || len(byTeacher.Records[0].Teachers) != 2 {
		t.Fatalf("by teacher: %+v", byTeacher)
	}
	sameCalc(t, "by teacher", byTeacher.Calculations, t2Calc)
	c.do(http.MethodGet, "/years/"+e.year+"/calculations/"+e.dispatcher, nil).expectError(t, http.StatusNotFound, "teacherNotFound")
	c.do(http.MethodGet, "/years/"+e.year+"/calculations/"+unknownID, nil).expectError(t, http.StatusNotFound, "teacherNotFound")
	c.do(http.MethodGet, "/years/"+e.otherYear+"/calculations/"+e.teacher2, nil).expectError(t, http.StatusNotFound, "teacherNotFound")

	// тот же человек в другом году: должность и ставка того года, другой уровень стоимости
	otherCalc := calculations{FullTimeHoursTerm1: 100, CalculatedWage: 100.0 / 900, WageDiffHours: 100 - 450}
	c.do(http.MethodGet, "/years/"+e.otherYear+"/calculations", nil).expect(t, http.StatusOK, &teachers)
	if len(teachers.SummaryTeachers) != 1 || teachers.SummaryTeachers[0].UserID != e.teacher1 ||
		teachers.SummaryTeachers[0].Job != "assistant" || *teachers.SummaryTeachers[0].Wage != 0.5 {
		t.Fatalf("other year teachers: %+v", teachers.SummaryTeachers)
	}
	sameCalc(t, "other year teacher1", teachers.SummaryTeachers[0].calculations, otherCalc)
	sameCalc(t, "other year tier1", teachers.SummaryTier1, otherCalc)
	sameCalc(t, "other year tier3", teachers.SummaryTier3, calculations{})
	c.do(http.MethodGet, "/years/"+unknownID+"/calculations", nil).expectError(t, http.StatusNotFound, "unknownYear")

	var disciplines []yearDiscipline
	c.do(http.MethodGet, "/years/"+e.year+"/disciplines", nil).expect(t, http.StatusOK, &disciplines)
	if len(disciplines) != 2 {
		t.Fatalf("disciplines: %+v", disciplines)
	}
	math1, phys := disciplines[0], disciplines[1]
	if math1.ID != e.discipline || math1.PlanHoursTotal != 50 || math1.DistributedHoursTotal != 46 || math1.IsComplete ||
		!math1.HasErrors || !math1.HasDeleted || math1.HasFlagged || len(math1.Teachers) != 2 || math1.Teachers[0].ID != e.teacher1 || math1.Teachers[1].ID != e.teacher2 {
		t.Fatalf("Математика: %+v", math1)
	}
	if phys.ID != physics || phys.PlanHoursTotal != 10 || phys.DistributedHoursTotal != 2 || phys.IsComplete ||
		!phys.HasErrors || phys.HasDeleted || !phys.HasFlagged || len(phys.Teachers) != 1 || phys.Teachers[0].ID != teacher3 {
		t.Fatalf("Физика: %+v", phys)
	}
	var withDeleted []yearDiscipline
	c.do(http.MethodGet, "/years/"+e.year+"/disciplines?showDeleted=true", nil).expect(t, http.StatusOK, &withDeleted)
	if len(withDeleted) != 3 || withDeleted[1].ID != physics || withDeleted[2].ID != chemistry ||
		!withDeleted[2].HasDeleted || withDeleted[2].HasErrors || !withDeleted[2].IsComplete || withDeleted[2].PlanHoursTotal != 0 {
		t.Fatalf("disciplines with deleted: %+v", withDeleted)
	}

	var byDiscipline struct {
		Discipline       entityRef      `json:"discipline"`
		PlanHours        map[string]int `json:"planHours"`
		DistributedHours map[string]int `json:"distributedHours"`
		Records          []record       `json:"records"`
	}
	c.do(http.MethodGet, "/years/"+e.year+"/disciplines/"+e.discipline, nil).expect(t, http.StatusOK, &byDiscipline)
	if byDiscipline.Discipline.ID != e.discipline || len(byDiscipline.Records) != 3 ||
		len(byDiscipline.PlanHours) != 2 || byDiscipline.PlanHours["lecture"] != 40 || byDiscipline.PlanHours["lab"] != 10 ||
		len(byDiscipline.DistributedHours) != 2 || byDiscipline.DistributedHours["lecture"] != 36 || byDiscipline.DistributedHours["lab"] != 10 {
		t.Fatalf("by discipline: %+v", byDiscipline)
	}
	c.do(http.MethodGet, "/years/"+e.year+"/disciplines/"+e.discipline+"?showDeleted=true", nil).expect(t, http.StatusOK, &byDiscipline)
	if len(byDiscipline.Records) != 4 || byDiscipline.PlanHours["lecture"] != 40 || len(byDiscipline.PlanHours) != 2 {
		t.Fatalf("by discipline with deleted: %+v", byDiscipline)
	}
	c.do(http.MethodGet, "/years/"+e.year+"/disciplines/"+unknownID, nil).expectError(t, http.StatusNotFound, "unknownDiscipline")
	var other struct {
		PlanHours map[string]int `json:"planHours"`
		Records   []record       `json:"records"`
	}
	c.do(http.MethodGet, "/years/"+e.otherYear+"/disciplines/"+physics, nil).expect(t, http.StatusOK, &other)
	if len(other.Records) != 0 || len(other.PlanHours) != 0 {
		t.Fatalf("other year: %+v", other)
	}
}
