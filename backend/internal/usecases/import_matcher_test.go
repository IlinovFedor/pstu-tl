//go:build ignore

// Выключено: импорт РНК переписывается под шахматку

package usecases

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/rnk"
)

// impNow время обнуления галочками в тестах сопоставления
var impNow = time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)

// impLabor труд по умолчанию; разный труд в тестах даёт разные ключи
const impLabor = 144

// impYearID год записей в тестах сопоставления
var impYearID = uuid.NewV7()

// impKeyData состояние записи: 1й семестр, тип П, труд labor
func impKeyData(labor int, disciplineID uuid.UUID, groups []uuid.UUID, students [2]int, hours map[models.RecordType]int) models.RecordData {
	subgroups := make([]models.GroupSubgroup, 0, len(groups))
	for _, g := range groups {
		subgroups = append(subgroups, models.NewGroupSubgroup(g, models.SubgroupTypeBoth))
	}
	plan := models.NewPlan(models.NewBudgetContract(students[0], students[1]), hours, nil, nil, nil)
	return models.NewRecordData(models.TermFirst, disciplineID, subgroups, models.WorkTypeP, labor, plan, nil)
}

func impLabs(n int) map[models.RecordType]int {
	return map[models.RecordType]int{models.RecordTypeLab: n}
}

func impStoredRecord(data models.RecordData, deleted bool) models.Record {
	if deleted {
		at := impNow.Add(-time.Hour)
		data.SetDeletedAt(&at)
	}
	return *models.NewRecord(uuid.NewV7(), impYearID, data)
}

func impResolved(rowNum int, data models.RecordData) resolvedRow {
	return resolvedRow{Row: rnk.Row{RowNum: rowNum, Term: data.Term(), Discipline: "дисциплина"}, data: data}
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
	var parseErr *rnk.ParseError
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
	data := func(students [2]int, labs int) models.RecordData {
		return impKeyData(impLabor, disc, []uuid.UUID{g1, g2}, students, impLabs(labs))
	}
	one := func() []models.Record { return []models.Record{impStoredRecord(data([2]int{20, 1}, 36), false)} }
	several := func() []models.Record {
		return []models.Record{
			impStoredRecord(data([2]int{20, 1}, 36), false),
			impStoredRecord(data([2]int{10, 0}, 18), false),
		}
	}
	row := func(students [2]int, labs int) []resolvedRow {
		return []resolvedRow{impResolved(12, data(students, labs))}
	}

	t.Run("replace one", func(t *testing.T) {
		records := one()
		got := impSingleChange(t, impMatch(t, row([2]int{5, 5}, 54), records, impReplace), records[0].ID())
		if got.Plan().HoursOf(models.RecordTypeLab) != 54 || got.Plan().Students() != models.NewBudgetContract(5, 5) {
			t.Fatalf("plan must be replaced, got %+v", got.Plan())
		}
	})
	t.Run("replace none", func(t *testing.T) {
		got := impSingleCreate(t, impMatch(t, row([2]int{5, 5}, 54), nil, impReplace))
		if got.Plan().HoursOf(models.RecordTypeLab) != 54 {
			t.Fatalf("new record must have row plan, got %+v", got.Plan())
		}
	})
	t.Run("replace several records in year", func(t *testing.T) {
		impMatchCellError(t, row([2]int{20, 1}, 54), several(), impReplace, models.ErrDuplicateRecordKey, "12")
	})
	t.Run("increment plus one", func(t *testing.T) {
		records := one()
		got := impSingleChange(t, impMatch(t, row([2]int{1, 0}, 18), records, impIncrement), records[0].ID())
		if got.Plan().HoursOf(models.RecordTypeLab) != 54 || got.Plan().Students() != models.NewBudgetContract(21, 1) {
			t.Fatalf("delta must be added, got %+v", got.Plan())
		}
	})
	t.Run("increment plus none", func(t *testing.T) {
		got := impSingleCreate(t, impMatch(t, row([2]int{1, 0}, 18), nil, impIncrement))
		if got.Plan().HoursOf(models.RecordTypeLab) != 18 {
			t.Fatalf("new record must have delta plan, got %+v", got.Plan())
		}
	})
	t.Run("increment plus several records in year", func(t *testing.T) {
		impMatchCellError(t, row([2]int{1, 0}, 18), several(), impIncrement, models.ErrDuplicateRecordKey, "12")
	})
	t.Run("increment minus one", func(t *testing.T) {
		records := one()
		got := impSingleChange(t, impMatch(t, row([2]int{-4, 0}, -18), records, impIncrement), records[0].ID())
		if got.Plan().HoursOf(models.RecordTypeLab) != 18 || got.Plan().Students() != models.NewBudgetContract(16, 1) {
			t.Fatalf("delta must be subtracted, got %+v", got.Plan())
		}
	})
	t.Run("increment minus one, hours below zero", func(t *testing.T) {
		impMatchCellError(t, row([2]int{0, 0}, -40), one(), impIncrement, ErrPlanBelowZero, "12")
	})
	t.Run("increment minus none", func(t *testing.T) {
		impMatchCellError(t, row([2]int{-4, 0}, -18), nil, impIncrement, ErrDecrementWithoutBase, "12")
	})
	t.Run("increment minus several records in year", func(t *testing.T) {
		impMatchCellError(t, row([2]int{-4, 0}, -18), several(), impIncrement, models.ErrDuplicateRecordKey, "12")
	})
	t.Run("increment minus students only, none", func(t *testing.T) {
		impMatchCellError(t, row([2]int{0, -5}, 0), nil, impIncrement, ErrDecrementWithoutBase, "12")
	})
	t.Run("replace with negative hours", func(t *testing.T) {
		impMatchCellError(t, row([2]int{1, 0}, -18), one(), impReplace, ErrPlanBelowZero, "12")
	})
}

func TestMatchRecords_UniqueKey(t *testing.T) {
	disc, g := uuid.NewV7(), uuid.NewV7()
	data := func(students [2]int, labs int) models.RecordData {
		return impKeyData(impLabor, disc, []uuid.UUID{g}, students, impLabs(labs))
	}
	record := impStoredRecord(data([2]int{20, 1}, 36), false)

	t.Run("students do not take part in the key", func(t *testing.T) {
		got := impSingleChange(t, impMatch(t, []resolvedRow{impResolved(1, data([2]int{18, 1}, 40))}, []models.Record{record}, impReplace), record.ID())
		if got.Plan().Students() != models.NewBudgetContract(18, 1) || got.Plan().HoursOf(models.RecordTypeLab) != 40 {
			t.Fatalf("plan must be replaced, got %+v", got.Plan())
		}
	})
	t.Run("two rows with one key", func(t *testing.T) {
		rows := []resolvedRow{impResolved(1, data([2]int{20, 1}, 40)), impResolved(2, data([2]int{22, 3}, 50))}
		impMatchCellError(t, rows, []models.Record{record}, impReplace, models.ErrDuplicateRecordKey, "2")
	})
	t.Run("two rows with one key, nothing in year", func(t *testing.T) {
		rows := []resolvedRow{impResolved(1, data([2]int{20, 1}, 40)), impResolved(2, data([2]int{22, 3}, 50))}
		impMatchCellError(t, rows, nil, impIncrement, models.ErrDuplicateRecordKey, "2")
	})
	t.Run("deleted and live record with one key", func(t *testing.T) {
		records := []models.Record{record, impStoredRecord(data([2]int{1, 0}, 48), true)}
		impMatchCellError(t, []resolvedRow{impResolved(7, data([2]int{20, 1}, 40))}, records, impReplace, models.ErrDuplicateRecordKey, "7")
	})
}

func TestMatchRecords_KeyParts(t *testing.T) {
	disc, g1, g2 := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	stored := impStoredRecord(impKeyData(impLabor, disc, []uuid.UUID{g1, g2}, [2]int{20, 1}, impLabs(36)), false)
	records := []models.Record{stored}

	t.Run("section does not take part in the key", func(t *testing.T) {
		row := impResolved(1, impKeyData(impLabor, disc, []uuid.UUID{g2, g1}, [2]int{20, 1}, impLabs(10)))
		row.Section = "ИГА (почасовой фонд)"
		got := impSingleChange(t, impMatch(t, []resolvedRow{row}, records, impReplace), stored.ID())
		if got.Plan().HoursOf(models.RecordTypeLab) != 10 {
			t.Fatalf("plan must be replaced, got %+v", got.Plan())
		}
	})
	t.Run("same row in two sections", func(t *testing.T) {
		mir := impResolved(1, impKeyData(impLabor, disc, []uuid.UUID{g1, g2}, [2]int{20, 1}, impLabs(20)))
		mir.Section = "Дисциплины МИР"
		iga := impResolved(2, impKeyData(impLabor, disc, []uuid.UUID{g2, g1}, [2]int{20, 1}, impLabs(10)))
		iga.Section = "ИГА (почасовой фонд)"
		impMatchCellError(t, []resolvedRow{mir, iga}, records, impReplace, models.ErrDuplicateRecordKey, "2")
	})
	t.Run("other group set", func(t *testing.T) {
		row := impResolved(1, impKeyData(impLabor, disc, []uuid.UUID{g1}, [2]int{20, 1}, impLabs(36)))
		impSingleCreate(t, impMatch(t, []resolvedRow{row}, records, impReplace))
	})
	t.Run("other labor hours", func(t *testing.T) {
		row := impResolved(1, impKeyData(72, disc, []uuid.UUID{g1, g2}, [2]int{20, 1}, impLabs(36)))
		impSingleCreate(t, impMatch(t, []resolvedRow{row}, records, impReplace))
	})
	t.Run("unchanged record is not in plan", func(t *testing.T) {
		row := impResolved(1, stored.Data())
		plan := impMatch(t, []resolvedRow{row}, records, impReplace)
		if len(plan.create) != 0 || len(plan.changes) != 0 {
			t.Fatalf("no-op must be skipped, got %+v", plan)
		}
	})
}

func TestMatchRecords_DeletedRecord(t *testing.T) {
	disc, g := uuid.NewV7(), uuid.NewV7()
	data := func(students [2]int, labs int) models.RecordData {
		return impKeyData(impLabor, disc, []uuid.UUID{g}, students, impLabs(labs))
	}

	for mode, opts := range map[string]models.ImportOptions{"replace": impReplace, "increment": impIncrement} {
		t.Run("restore "+mode, func(t *testing.T) {
			deleted := impStoredRecord(data([2]int{1, 0}, 48), true)
			got := impSingleChange(t, impMatch(t, []resolvedRow{impResolved(3, data([2]int{1, 0}, 30))}, []models.Record{deleted}, opts), deleted.ID())
			// для доп. нагрузки план удалённой записи нулевой: 0 + 30
			if got.DeletedAt() != nil || got.Plan().HoursOf(models.RecordTypeLab) != 30 {
				t.Fatalf("record must be restored with 30, got deletedAt=%v plan=%+v", got.DeletedAt(), got.Plan())
			}
		})
	}
	t.Run("minus to deleted", func(t *testing.T) {
		deleted := impStoredRecord(data([2]int{1, 0}, 48), true)
		impMatchCellError(t, []resolvedRow{impResolved(3, data([2]int{0, 0}, -18))}, []models.Record{deleted},
			impIncrement, ErrDecrementWithoutBase, "3")
	})
}

func TestMatchRecords_ZeroForms(t *testing.T) {
	disc := uuid.NewV7()
	fullTime, partTime, postgrad := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	forms := map[uuid.UUID]models.StudyForm{
		fullTime: models.StudyFormFullTime, partTime: models.StudyFormPartTime, postgrad: models.StudyFormPostgraduate,
	}
	// разный труд даёт разные ключи
	rec := func(labor int, groups []uuid.UUID, deleted bool) models.Record {
		return impStoredRecord(impKeyData(labor, disc, groups, [2]int{1, 0}, impLabs(10)), deleted)
	}
	inFile := rec(1, []uuid.UUID{fullTime}, false)
	full := rec(2, []uuid.UUID{fullTime}, false)
	part := rec(3, []uuid.UUID{partTime}, false)
	pg := rec(4, []uuid.UUID{postgrad}, false)
	mixed := rec(5, []uuid.UUID{fullTime, partTime}, false)
	unknown := rec(6, []uuid.UUID{uuid.NewV7()}, false)
	noGroups := rec(7, nil, false)
	alreadyDeleted := rec(8, []uuid.UUID{fullTime}, true)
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
	if len(got) != 1 || !got[full.ID()] {
		t.Fatalf("only unmatched live full-time record must be zeroed, got %v", got)
	}
	got = zeroed(t, models.NewImportOptions(models.ImportModeReplace,
		[]models.StudyForm{models.StudyFormPartTime, models.StudyFormPostgraduate}))
	if len(got) != 2 || !got[part.ID()] || !got[pg.ID()] {
		t.Fatalf("part-time and postgraduate records must be zeroed, got %v", got)
	}
	got = zeroed(t, models.NewImportOptions(models.ImportModeReplace,
		[]models.StudyForm{models.StudyFormFullTime, models.StudyFormPartTime}))
	if len(got) != 3 || !got[full.ID()] || !got[part.ID()] || !got[mixed.ID()] {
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
		impResolved(5, impKeyData(1, disc, []uuid.UUID{g}, [2]int{0, 0}, impLabs(-1))),
		impResolved(6, impKeyData(2, disc, []uuid.UUID{g}, [2]int{1, 0}, impLabs(1))),
		impResolved(7, impKeyData(3, disc, []uuid.UUID{g}, [2]int{-1, 0}, nil)),
	}
	_, err := matchRecords(rows, nil, nil, impIncrement, impNow)
	var parseErr *rnk.ParseError
	if !errors.As(err, &parseErr) || len(parseErr.Cells()) != 2 ||
		parseErr.Cells()[0].Cell() != "5" || parseErr.Cells()[1].Cell() != "7" {
		t.Fatalf("want errors in rows 5 and 7, got %v", err)
	}
}
