package models

import (
	"slices"
	"uuid"
)

// YearDiscipline сводка дисциплины года по её записям - строка списка дисциплин года. Часы, полнота
// и преподаватели считаются по живым записям, ошибки и пометки - по записям, видным без showDeleted,
// HasDeleted - по всем удалённым записям. От showDeleted сводка не зависит
type YearDiscipline struct {
	DisciplineID uuid.UUID
	// PlanHours сумма часов живых записей
	PlanHours int
	// DistributedHours сумма распределённых часов живых записей (перераспределение не вычитается)
	DistributedHours int
	// IsComplete каждая живая запись распределена полностью
	IsComplete bool
	// HasErrors у видимой записи есть мягкие ошибки (Issues)
	HasErrors bool
	// HasDeleted есть удалённые записи, с распределением или без
	HasDeleted bool
	// HasFlagged у видимой записи есть пометка
	HasFlagged bool
	// TeacherIDs преподаватели с часами в живых записях, без повторов, в порядке появления
	TeacherIDs []uuid.UUID
}

// YearDisciplines сводки дисциплин по записям года records (удалённые тоже), в порядке первого появления
// дисциплины. Дисциплина попадает в выборку, если хоть одна её запись ShownInYear(showDeleted).
// deletedEntities и deletedYearTeachers - как в RecordData.Issues
func YearDisciplines(records []Record, deletedEntities, deletedYearTeachers DeletedIDs, showDeleted bool) []YearDiscipline {
	index := map[uuid.UUID]int{}
	var all []YearDiscipline
	var shown []bool
	for _, r := range records {
		i, ok := index[r.disciplineID]
		if !ok {
			i = len(all)
			index[r.disciplineID] = i
			all = append(all, YearDiscipline{DisciplineID: r.disciplineID, IsComplete: true})
			shown = append(shown, false)
		}
		d := &all[i]
		shown[i] = shown[i] || r.ShownInYear(showDeleted)
		if r.ShownInYear(false) {
			d.HasErrors = d.HasErrors || len(r.Issues(deletedEntities, deletedYearTeachers)) > 0
			d.HasFlagged = d.HasFlagged || r.flagged
		}
		if r.deletedAt != nil {
			d.HasDeleted = true
			continue
		}
		d.PlanHours += r.hours
		d.DistributedHours += r.DistributedHours()
		d.IsComplete = d.IsComplete && r.IsComplete()
		for _, t := range r.teachers {
			if !slices.Contains(d.TeacherIDs, t.teacherID) {
				d.TeacherIDs = append(d.TeacherIDs, t.teacherID)
			}
		}
	}
	res := make([]YearDiscipline, 0, len(all))
	for i, d := range all {
		if shown[i] {
			res = append(res, d)
		}
	}
	return res
}

// DisciplineHours плановые и распределённые часы дисциплины disciplineID по видам занятий в записях
// года records: только живые записи
func DisciplineHours(records []Record, disciplineID uuid.UUID) (plan, distributed map[RecordType]int) {
	plan, distributed = map[RecordType]int{}, map[RecordType]int{}
	for _, r := range records {
		if r.disciplineID != disciplineID || r.deletedAt != nil {
			continue
		}
		plan[r.recordType] += r.hours
		distributed[r.recordType] += r.DistributedHours()
	}
	return plan, distributed
}
