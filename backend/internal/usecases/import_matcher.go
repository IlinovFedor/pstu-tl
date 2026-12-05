package usecases

import (
	"fmt"
	"slices"
	"strings"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// importPlan что импорт делает с записями года
type importPlan struct {
	create []models.RecordData             // новые записи
	update map[uuid.UUID]models.RecordData // новое состояние сведённых записей, только изменившихся
}

// recordKey ключ сведения строки шахматки с записью: семестр, дисциплина, группы, подгруппа, вид занятий.
// Поток в ключ не входит: УМУ может перенумеровать потоки
func recordKey(d models.RecordData) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d|%v|%d|%d", d.Term(), d.DisciplineID(), d.Subgroup(), d.RecordType())
	for _, g := range d.Groups() {
		b.WriteString("|")
		b.WriteString(g.String())
	}
	return b.String()
}

// matchRecords сводит строки файла с записями года (живыми и удалёнными одинаково). Ключ записи не уникален:
// шахматку не поправить, и в ней бывают одинаковые строки. Внутри одного ключа:
//  1. строка сводится с записью, у которой тот же план (models.RecordData.SamePlan);
//  2. оставшиеся строки по порядку файла сводятся с оставшимися записями по возрастанию id;
//  3. лишние строки создают записи, лишние записи не трогаются.
//
// Так новая строка с тем же ключом, добавленная УМУ, не сдвигает неизменённые записи с их распределением.
// Сведённая запись получает план строки и восстанавливается; см. mergeRecord
func matchRecords(rows []models.RecordData, records []models.Record, teacherHours bool) importPlan {
	byKey := map[string][]models.Record{}
	for _, r := range records {
		k := recordKey(r.Data())
		byKey[k] = append(byKey[k], r)
	}
	for _, rs := range byKey {
		slices.SortFunc(rs, func(a, b models.Record) int { return a.ID().Compare(b.ID()) })
	}
	rowsByKey := map[string][]int{}
	var keys []string // в порядке первого появления в файле: создаваемые записи идут в порядке файла
	for i, row := range rows {
		k := recordKey(row)
		if _, ok := rowsByKey[k]; !ok {
			keys = append(keys, k)
		}
		rowsByKey[k] = append(rowsByKey[k], i)
	}

	matched := make([]*models.Record, len(rows))
	for _, k := range keys {
		idx, free := rowsByKey[k], byKey[k]
		taken := make([]bool, len(free))
		var rest []int
		for _, i := range idx {
			j := -1
			for c := range free {
				if !taken[c] && free[c].Data().SamePlan(rows[i]) {
					j = c
					break
				}
			}
			if j < 0 {
				rest = append(rest, i)
				continue
			}
			taken[j] = true
			matched[i] = &free[j]
		}
		j := 0
		for _, i := range rest {
			for j < len(free) && taken[j] {
				j++
			}
			if j == len(free) {
				break
			}
			taken[j] = true
			matched[i] = &free[j]
		}
	}

	plan := importPlan{update: map[uuid.UUID]models.RecordData{}}
	for i, row := range rows {
		r := matched[i]
		if r == nil {
			plan.create = append(plan.create, row)
			continue
		}
		next := mergeRecord(r.Data(), row, teacherHours)
		if !next.Equal(r.Data()) {
			plan.update[r.ID()] = next
		}
	}
	return plan
}

// mergeRecord новое состояние сведённой записи: план из строки, запись живая, пометка своя. Назначения
// свои, а с часами преподавателей основные назначения (не доп. нагрузка) берутся из строки
func mergeRecord(current, row models.RecordData, teacherHours bool) models.RecordData {
	next := row
	next.SetDeletedAt(nil)
	next.SetFlagged(current.IsFlagged())
	if !teacherHours {
		next.SetTeachers(current.Teachers())
		return next
	}
	teachers := row.Teachers()
	for _, t := range current.Teachers() {
		if t.IsExtra() {
			teachers = append(teachers, t)
		}
	}
	next.SetTeachers(teachers)
	return next
}
