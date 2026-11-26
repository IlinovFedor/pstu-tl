package usecases

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// impNow время обнуления галочками в тестах сопоставления
var impNow = time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)

const impSection = "Дисциплины (модули)"

// impKeyData состояние записи с ключом по умолчанию: 1й семестр, impSection, тип П, труд 144
func impKeyData(section string, disciplineID uuid.UUID, groups []uuid.UUID, students [2]float64, hours map[models.RecordType]int) models.RecordData {
	subgroups := make([]models.GroupsSubgroups, 0, len(groups))
	for _, g := range groups {
		subgroups = append(subgroups, models.NewGroupsSubgroups(g, models.SubgroupTypeBoth))
	}
	plan := models.NewPlan(models.NewBudgetContract(students[0], students[1]), hours, nil, nil, nil)
	return models.NewRecordData(models.TermFirst, section, disciplineID, subgroups, models.WorkTypeP, 144, plan, nil)
}

func impLabs(n int) map[models.RecordType]int {
	return map[models.RecordType]int{models.RecordTypeLab: n}
}

func impStoredRecord(data models.RecordData, deleted bool) models.Record {
	if deleted {
		at := impNow.Add(-time.Hour)
		data.SetDeletedAt(&at)
	}
	return *models.NewRecord(uuid.NewV7(), 2023, data)
}

func impResolved(rowNum int, data models.RecordData) resolvedRow {
	return resolvedRow{rnkRow: rnkRow{rowNum: rowNum, term: data.Term(), discipline: "дисциплина"}, data: data}
}

var (
	impReplace   = models.NewImportOptions(models.ImportModeReplace, nil)
	impIncrement = models.NewImportOptions(models.ImportModeIncrement, nil)
)

// impMatch сопоставление без галочек и без форм групп
func impMatch(t *testing.T, rows []resolvedRow, records []models.Record, opts models.ImportOptions) *importPlan {
	t.Helper()
	plan, err := matchRecords(rows, records, nil, opts, impNow)
	if err != nil {
		t.Fatalf("matchRecords: %v", err)
	}
	return plan
}

// impMatchCellError проверяет, что сопоставление вернуло ровно одну ошибку ячейки want в строке rowNum
func impMatchCellError(t *testing.T, rows []resolvedRow, records []models.Record, opts models.ImportOptions, want error, rowNum string) {
	t.Helper()
	plan, err := matchRecords(rows, records, nil, opts, impNow)
	if plan != nil {
		t.Fatalf("plan must be nil on error, got %+v", plan)
	}
	var parseErr *models.ParseError
	if !errors.As(err, &parseErr) || len(parseErr.Cells()) != 1 {
		t.Fatalf("want one cell error, got %v", err)
	}
	cell := parseErr.Cells()[0]
	if !errors.Is(cell, want) || cell.Cell() != rowNum {
		t.Fatalf("want %v at row %s, got %v at %s", want, rowNum, cell.Err(), cell.Cell())
	}
}

func impSingleChange(t *testing.T, plan *importPlan, recordID uuid.UUID) models.RecordData {
	t.Helper()
	if len(plan.create) != 0 || len(plan.changes) != 1 || plan.changes[0].recordID != recordID {
		t.Fatalf("want one change of %v, got create=%d changes=%+v", recordID, len(plan.create), plan.changes)
	}
	return plan.changes[0].data
}

func impSingleCreate(t *testing.T, plan *importPlan) models.RecordData {
	t.Helper()
	if len(plan.create) != 1 || len(plan.changes) != 0 {
		t.Fatalf("want one new record, got create=%d changes=%d", len(plan.create), len(plan.changes))
	}
	return plan.create[0]
}

func TestMatchRecords_Table(t *testing.T) {
	disc, g1, g2 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	data := func(students [2]float64, labs int) models.RecordData {
		return impKeyData(impSection, disc, []uuid.UUID{g1, g2}, students, impLabs(labs))
	}
	one := func() []models.Record { return []models.Record{impStoredRecord(data([2]float64{20, 1}, 36), false)} }
	several := func() []models.Record {
		return []models.Record{
			impStoredRecord(data([2]float64{20, 1}, 36), false),
			impStoredRecord(data([2]float64{10, 0}, 18), false),
		}
	}
	row := func(students [2]float64, labs int) []resolvedRow {
		return []resolvedRow{impResolved(12, data(students, labs))}
	}

	t.Run("replace one", func(t *testing.T) {
		records := one()
		got := impSingleChange(t, impMatch(t, row([2]float64{5, 5}, 54), records, impReplace), records[0].Id())
		if got.Plan().HoursOf(models.RecordTypeLab) != 54 || got.Plan().Students() != models.NewBudgetContract(5, 5) {
			t.Fatalf("plan must be replaced, got %+v", got.Plan())
		}
	})
	t.Run("replace none", func(t *testing.T) {
		got := impSingleCreate(t, impMatch(t, row([2]float64{5, 5}, 54), nil, impReplace))
		if got.Plan().HoursOf(models.RecordTypeLab) != 54 {
			t.Fatalf("new record must have row plan, got %+v", got.Plan())
		}
	})
	t.Run("replace several, students mismatch", func(t *testing.T) {
		impSingleCreate(t, impMatch(t, row([2]float64{5, 5}, 54), several(), impReplace))
	})
	t.Run("increment plus one", func(t *testing.T) {
		records := one()
		got := impSingleChange(t, impMatch(t, row([2]float64{1, 0}, 18), records, impIncrement), records[0].Id())
		if got.Plan().HoursOf(models.RecordTypeLab) != 54 || got.Plan().Students() != models.NewBudgetContract(21, 1) {
			t.Fatalf("delta must be added, got %+v", got.Plan())
		}
	})
	t.Run("increment plus none", func(t *testing.T) {
		got := impSingleCreate(t, impMatch(t, row([2]float64{1, 0}, 18), nil, impIncrement))
		if got.Plan().HoursOf(models.RecordTypeLab) != 18 {
			t.Fatalf("new record must have delta plan, got %+v", got.Plan())
		}
	})
	t.Run("increment plus several, students mismatch", func(t *testing.T) {
		impSingleCreate(t, impMatch(t, row([2]float64{1, 0}, 18), several(), impIncrement))
	})
	t.Run("increment minus one", func(t *testing.T) {
		records := one()
		got := impSingleChange(t, impMatch(t, row([2]float64{-4, 0}, -18), records, impIncrement), records[0].Id())
		if got.Plan().HoursOf(models.RecordTypeLab) != 18 || got.Plan().Students() != models.NewBudgetContract(16, 1) {
			t.Fatalf("delta must be subtracted, got %+v", got.Plan())
		}
	})
	t.Run("increment minus one, hours below zero", func(t *testing.T) {
		impMatchCellError(t, row([2]float64{0, 0}, -40), one(), impIncrement, models.ErrPlanBelowZero, "12")
	})
	t.Run("increment minus none", func(t *testing.T) {
		impMatchCellError(t, row([2]float64{-4, 0}, -18), nil, impIncrement, models.ErrDecrementWithoutBase, "12")
	})
	t.Run("increment minus several, students mismatch", func(t *testing.T) {
		impMatchCellError(t, row([2]float64{-4, 0}, -18), several(), impIncrement, models.ErrDecrementWithoutBase, "12")
	})
	t.Run("increment minus students only, none", func(t *testing.T) {
		impMatchCellError(t, row([2]float64{0, -5}, 0), nil, impIncrement, models.ErrDecrementWithoutBase, "12")
	})
	t.Run("replace with negative hours", func(t *testing.T) {
		impMatchCellError(t, row([2]float64{1, 0}, -18), one(), impReplace, models.ErrPlanBelowZero, "12")
	})
}

func TestMatchRecords_DuplicateKeyStudentsDecide(t *testing.T) {
	disc, g := uuid.NewV7(), uuid.NewV7()
	data := func(students [2]float64, labs int) models.RecordData {
		return impKeyData(impSection, disc, []uuid.UUID{g}, students, impLabs(labs))
	}
	first := impStoredRecord(data([2]float64{20, 1}, 36), false)
	second := impStoredRecord(data([2]float64{10, 0}, 18), false)
	records := []models.Record{first, second}

	t.Run("students match one", func(t *testing.T) {
		got := impSingleChange(t, impMatch(t, []resolvedRow{impResolved(1, data([2]float64{10, 0}, 20))}, records, impReplace), second.Id())
		if got.Plan().HoursOf(models.RecordTypeLab) != 20 {
			t.Fatalf("want 20, got %+v", got.Plan())
		}
	})
	t.Run("students match several", func(t *testing.T) {
		older := impStoredRecord(data([2]float64{10, 0}, 36), false)
		newer := impStoredRecord(data([2]float64{10, 0}, 18), false)
		// порядок во входе не важен: берётся первая по id
		twins := []models.Record{newer, older}
		got := impSingleChange(t, impMatch(t, []resolvedRow{impResolved(1, data([2]float64{10, 0}, 20))}, twins, impReplace), older.Id())
		if got.Plan().HoursOf(models.RecordTypeLab) != 20 {
			t.Fatalf("want 20, got %+v", got.Plan())
		}
	})
	t.Run("identical rows take identical records in turn", func(t *testing.T) {
		older := impStoredRecord(data([2]float64{10, 0}, 36), false)
		newer := impStoredRecord(data([2]float64{10, 0}, 36), false)
		rows := []resolvedRow{impResolved(1, data([2]float64{10, 0}, 36)), impResolved(2, data([2]float64{10, 0}, 36))}
		plan := impMatch(t, rows, []models.Record{newer, older}, impReplace)
		if len(plan.create) != 0 || len(plan.changes) != 0 {
			t.Fatalf("re-import of the same rows must change nothing, got %+v", plan)
		}
	})
	t.Run("one record per row", func(t *testing.T) {
		// обе строки подходят к first по студентам; вторая получает оставшуюся second
		rows := []resolvedRow{impResolved(1, data([2]float64{20, 1}, 40)), impResolved(2, data([2]float64{20, 1}, 50))}
		plan := impMatch(t, rows, records, impReplace)
		if len(plan.create) != 0 || len(plan.changes) != 2 ||
			plan.changes[0].recordID != first.Id() || plan.changes[1].recordID != second.Id() {
			t.Fatalf("want first and second matched once each, got %+v", plan)
		}
	})
	t.Run("single record, two rows", func(t *testing.T) {
		rows := []resolvedRow{impResolved(1, data([2]float64{20, 1}, 40)), impResolved(2, data([2]float64{20, 1}, 50))}
		plan := impMatch(t, rows, []models.Record{first}, impReplace)
		if len(plan.changes) != 1 || plan.changes[0].recordID != first.Id() || len(plan.create) != 1 ||
			plan.create[0].Plan().HoursOf(models.RecordTypeLab) != 50 {
			t.Fatalf("second row must create a record, got %+v", plan)
		}
	})
}

func TestMatchRecords_KeyParts(t *testing.T) {
	disc, g1, g2 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	mir := impStoredRecord(impKeyData("Дисциплины МИР", disc, []uuid.UUID{g1, g2}, [2]float64{20, 1}, impLabs(36)), false)
	iga := impStoredRecord(impKeyData("ИГА (почасовой фонд)", disc, []uuid.UUID{g1, g2}, [2]float64{20, 1}, impLabs(36)), false)
	records := []models.Record{mir, iga}

	t.Run("same row in two sections", func(t *testing.T) {
		rows := []resolvedRow{
			impResolved(1, impKeyData("ИГА  (почасовой фонд)", disc, []uuid.UUID{g2, g1}, [2]float64{20, 1}, impLabs(10))),
			impResolved(2, impKeyData("дисциплины мир", disc, []uuid.UUID{g1, g2}, [2]float64{20, 1}, impLabs(20))),
		}
		plan := impMatch(t, rows, records, impReplace)
		if len(plan.create) != 0 || len(plan.changes) != 2 ||
			plan.changes[0].recordID != iga.Id() || plan.changes[0].data.Plan().HoursOf(models.RecordTypeLab) != 10 ||
			plan.changes[1].recordID != mir.Id() || plan.changes[1].data.Plan().HoursOf(models.RecordTypeLab) != 20 {
			t.Fatalf("each section must match its own record, got %+v", plan)
		}
	})
	t.Run("other group set", func(t *testing.T) {
		row := impResolved(1, impKeyData("Дисциплины МИР", disc, []uuid.UUID{g1}, [2]float64{20, 1}, impLabs(36)))
		impSingleCreate(t, impMatch(t, []resolvedRow{row}, records, impReplace))
	})
	t.Run("other labor hours", func(t *testing.T) {
		d := impKeyData("Дисциплины МИР", disc, []uuid.UUID{g1, g2}, [2]float64{20, 1}, impLabs(36))
		d = models.NewRecordData(d.Term(), d.Section(), d.DisciplineID(), d.Groups(), d.WorkType(), 72, d.Plan(), nil)
		impSingleCreate(t, impMatch(t, []resolvedRow{impResolved(1, d)}, records, impReplace))
	})
	t.Run("unchanged record is not in plan", func(t *testing.T) {
		row := impResolved(1, mir.Data())
		plan := impMatch(t, []resolvedRow{row}, records, impReplace)
		if len(plan.create) != 0 || len(plan.changes) != 0 {
			t.Fatalf("no-op must be skipped, got %+v", plan)
		}
	})
}

func TestMatchRecords_DeletedRecord(t *testing.T) {
	disc, g := uuid.NewV7(), uuid.NewV7()
	data := func(students [2]float64, labs int) models.RecordData {
		return impKeyData(impSection, disc, []uuid.UUID{g}, students, impLabs(labs))
	}

	for _, opts := range []models.ImportOptions{impReplace, impIncrement} {
		mode, _ := opts.Mode().String()
		t.Run("restore "+mode, func(t *testing.T) {
			deleted := impStoredRecord(data([2]float64{1, 0}, 48), true)
			got := impSingleChange(t, impMatch(t, []resolvedRow{impResolved(3, data([2]float64{1, 0}, 30))}, []models.Record{deleted}, opts), deleted.Id())
			// для доп. нагрузки план удалённой записи нулевой: 0 + 30
			if got.DeletedAt() != nil || got.Plan().HoursOf(models.RecordTypeLab) != 30 {
				t.Fatalf("record must be restored with 30, got deletedAt=%v plan=%+v", got.DeletedAt(), got.Plan())
			}
		})
	}
	t.Run("minus to deleted", func(t *testing.T) {
		deleted := impStoredRecord(data([2]float64{1, 0}, 48), true)
		impMatchCellError(t, []resolvedRow{impResolved(3, data([2]float64{0, 0}, -18))}, []models.Record{deleted},
			impIncrement, models.ErrDecrementWithoutBase, "3")
	})
	t.Run("live and deleted are equal", func(t *testing.T) {
		live := impStoredRecord(data([2]float64{20, 0}, 48), false)
		deleted := impStoredRecord(data([2]float64{1, 0}, 48), true)
		got := impSingleChange(t, impMatch(t, []resolvedRow{impResolved(3, data([2]float64{1, 0}, 30))}, []models.Record{live, deleted}, impReplace), deleted.Id())
		if got.DeletedAt() != nil {
			t.Fatalf("deleted record must be restored")
		}
	})
}

func TestMatchRecords_ZeroForms(t *testing.T) {
	disc := uuid.NewV7()
	fullTime, partTime, postgrad := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	forms := map[uuid.UUID]models.StudyForm{
		fullTime: models.StudyFormFullTime, partTime: models.StudyFormPartTime, postgrad: models.StudyFormPostgraduate,
	}
	rec := func(section string, groups []uuid.UUID, deleted bool) models.Record {
		return impStoredRecord(impKeyData(section, disc, groups, [2]float64{1, 0}, impLabs(10)), deleted)
	}
	inFile := rec("в файле", []uuid.UUID{fullTime}, false)
	full := rec("очная", []uuid.UUID{fullTime}, false)
	part := rec("заочная", []uuid.UUID{partTime}, false)
	pg := rec("аспиранты", []uuid.UUID{postgrad}, false)
	mixed := rec("смешанная", []uuid.UUID{fullTime, partTime}, false)
	unknown := rec("неизвестная группа", []uuid.UUID{uuid.NewV7()}, false)
	noGroups := rec("без групп", nil, false)
	alreadyDeleted := rec("уже удалена", []uuid.UUID{fullTime}, true)
	records := []models.Record{inFile, full, part, pg, mixed, unknown, noGroups, alreadyDeleted}
	rows := []resolvedRow{impResolved(1, inFile.Data())}

	zeroed := func(t *testing.T, opts models.ImportOptions) map[uuid.UUID]bool {
		t.Helper()
		plan, err := matchRecords(rows, records, forms, opts, impNow)
		if err != nil {
			t.Fatal(err)
		}
		res := map[uuid.UUID]bool{}
		for _, c := range plan.changes {
			if d := c.data.DeletedAt(); d == nil || !d.Equal(impNow) {
				t.Fatalf("zeroing must set deletedAt to now, got %v", d)
			}
			res[c.recordID] = true
		}
		return res
	}

	if got := zeroed(t, impReplace); len(got) != 0 {
		t.Fatalf("without checkboxes nothing is zeroed, got %v", got)
	}
	got := zeroed(t, models.NewImportOptions(models.ImportModeReplace, []models.StudyForm{models.StudyFormFullTime}))
	if len(got) != 1 || !got[full.Id()] {
		t.Fatalf("only unmatched live full-time record must be zeroed, got %v", got)
	}
	got = zeroed(t, models.NewImportOptions(models.ImportModeReplace,
		[]models.StudyForm{models.StudyFormPartTime, models.StudyFormPostgraduate}))
	if len(got) != 2 || !got[part.Id()] || !got[pg.Id()] {
		t.Fatalf("part-time and postgraduate records must be zeroed, got %v", got)
	}
	got = zeroed(t, models.NewImportOptions(models.ImportModeReplace,
		[]models.StudyForm{models.StudyFormFullTime, models.StudyFormPartTime}))
	if len(got) != 3 || !got[full.Id()] || !got[part.Id()] || !got[mixed.Id()] {
		t.Fatalf("record with groups of both checked forms must be zeroed, got %v", got)
	}

	_, err := matchRecords(rows, records, forms,
		models.NewImportOptions(models.ImportModeIncrement, []models.StudyForm{models.StudyFormFullTime}), impNow)
	if !errors.Is(err, models.ErrInvalidImportOptions) {
		t.Fatalf("checkbox in increment mode must fail, got %v", err)
	}
}

func TestMatchRecords_CollectsAllErrors(t *testing.T) {
	disc, g := uuid.NewV7(), uuid.NewV7()
	rows := []resolvedRow{
		impResolved(5, impKeyData("a", disc, []uuid.UUID{g}, [2]float64{0, 0}, impLabs(-1))),
		impResolved(6, impKeyData("b", disc, []uuid.UUID{g}, [2]float64{1, 0}, impLabs(1))),
		impResolved(7, impKeyData("c", disc, []uuid.UUID{g}, [2]float64{-1, 0}, nil)),
	}
	_, err := matchRecords(rows, nil, nil, impIncrement, impNow)
	var parseErr *models.ParseError
	if !errors.As(err, &parseErr) || len(parseErr.Cells()) != 2 ||
		parseErr.Cells()[0].Cell() != "5" || parseErr.Cells()[1].Cell() != "7" {
		t.Fatalf("want errors in rows 5 and 7, got %v", err)
	}
}
