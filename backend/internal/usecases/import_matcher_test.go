package usecases

import (
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

var (
	mDiscipline = uuid.NewV7()
	mGroupA     = uuid.NewV7()
	mGroupB     = uuid.NewV7()
	mTeacher1   = uuid.NewV7()
	mTeacher2   = uuid.NewV7()
)

// mRow строка ключа (осень, дисциплина, группы A и B, обе подгруппы, лекция) с часами hours
func mRow(hours int, teachers ...models.TeacherHours) models.RecordData {
	d := models.NewRecordData(models.TermFirst, mDiscipline, []uuid.UUID{mGroupB, mGroupA}, models.SubgroupTypeBoth, 25,
		models.RecordTypeLecture, hours, nil)
	d.SetTeachers(teachers)
	return d
}

// mRecord запись года из данных строки; deleted - удалена, как после удаления прошлой шахматки
func mRecord(d models.RecordData, deleted bool) models.Record {
	if deleted {
		at := time.Now()
		d.SetDeletedAt(&at)
	}
	return *models.NewRecord(uuid.NewV7(), uuid.NewV7(), d)
}

func th(id uuid.UUID, hours int, extra bool) models.TeacherHours {
	return models.NewTeacherHours(id, hours, extra)
}

func TestMatchRecordsCreatesWithoutRecords(t *testing.T) {
	rows := []models.RecordData{mRow(10), mRow(10), mRow(20)}
	plan := matchRecords(rows, nil, false)
	if len(plan.create) != 3 || len(plan.update) != 0 {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestMatchRecordsRestoresWithNewPlan(t *testing.T) {
	old := mRow(10, th(mTeacher1, 10, false), th(mTeacher2, 2, true))
	old.SetFlagged(true)
	old.SetStream(new(1))
	rec := mRecord(old, true)

	row := mRow(16, th(mTeacher2, 16, false))
	row.SetStream(new(2)) // поток не в ключе
	row.SetComment("новый план")

	// без часов преподавателей: распределение своё
	plan := matchRecords([]models.RecordData{row}, []models.Record{rec}, false)
	got, ok := plan.update[rec.ID()]
	if len(plan.create) != 0 || !ok {
		t.Fatalf("plan = %+v", plan)
	}
	if !got.SamePlan(row) || got.DeletedAt() != nil || !got.IsFlagged() ||
		!slices.Equal(got.Teachers(), old.Teachers()) {
		t.Fatalf("merged = %+v", got)
	}

	// с часами: основные назначения из файла, доп. нагрузка своя
	plan = matchRecords([]models.RecordData{row}, []models.Record{rec}, true)
	got = plan.update[rec.ID()]
	want := []models.TeacherHours{th(mTeacher2, 16, false), th(mTeacher2, 2, true)}
	if !slices.Equal(got.Teachers(), want) {
		t.Fatalf("teachers = %+v, want %+v", got.Teachers(), want)
	}
}

func TestMatchRecordsSkipsUnchanged(t *testing.T) {
	d := mRow(10, th(mTeacher1, 10, false))
	rec := mRecord(d, false)
	plan := matchRecords([]models.RecordData{mRow(10)}, []models.Record{rec}, false)
	if len(plan.create) != 0 || len(plan.update) != 0 {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestMatchRecordsOtherKey(t *testing.T) {
	rec := mRecord(mRow(10), true)
	row := models.NewRecordData(models.TermFirst, mDiscipline, []uuid.UUID{mGroupA, mGroupB}, models.SubgroupTypeFirst, 25,
		models.RecordTypeLecture, 10, nil)
	plan := matchRecords([]models.RecordData{row}, []models.Record{rec}, false)
	if len(plan.create) != 1 || len(plan.update) != 0 {
		t.Fatalf("plan = %+v", plan)
	}
}

// новая строка с тем же ключом перед старыми не сдвигает их: точные совпадения сводятся первыми
func TestMatchRecordsDuplicatesExactFirst(t *testing.T) {
	r10 := mRecord(mRow(10, th(mTeacher1, 10, false)), true)
	r20 := mRecord(mRow(20, th(mTeacher2, 20, false)), true)
	rows := []models.RecordData{mRow(30), mRow(10), mRow(20)}

	plan := matchRecords(rows, []models.Record{r10, r20}, false)
	if len(plan.create) != 1 || plan.create[0].Hours() != 30 {
		t.Fatalf("create = %+v", plan.create)
	}
	for _, r := range []models.Record{r10, r20} {
		got, ok := plan.update[r.ID()]
		if !ok || got.Hours() != r.Hours() || got.DeletedAt() != nil || !slices.Equal(got.Teachers(), r.Teachers()) {
			t.Fatalf("record %d: %+v", r.Hours(), got)
		}
	}
}

// без точных совпадений оставшиеся строки идут к оставшимся записям по порядку; лишние записи не трогаются
func TestMatchRecordsDuplicatesByOrder(t *testing.T) {
	r1 := mRecord(mRow(10), true)
	r2 := mRecord(mRow(20), true)
	r3 := mRecord(mRow(30), true)
	rows := []models.RecordData{mRow(11), mRow(30), mRow(21)}

	plan := matchRecords(rows, []models.Record{r3, r2, r1}, false)
	if len(plan.create) != 0 || len(plan.update) != 3 {
		t.Fatalf("plan = %+v", plan)
	}
	if plan.update[r1.ID()].Hours() != 11 || plan.update[r2.ID()].Hours() != 21 || plan.update[r3.ID()].Hours() != 30 {
		t.Fatalf("update = %+v", plan.update)
	}

	plan = matchRecords([]models.RecordData{mRow(20)}, []models.Record{r1, r2}, false)
	if _, ok := plan.update[r1.ID()]; ok || len(plan.update) != 1 || len(plan.create) != 0 {
		t.Fatalf("plan = %+v", plan)
	}
}
