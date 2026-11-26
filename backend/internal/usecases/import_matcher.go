package usecases

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Сопоставление строк РНК с записями года. Чистые функции без репозиториев: на входе строки файла
// с id справочников и все записи года (живые и удалённые), на выходе план изменений

// resolvedRow строка РНК после upsert справочников: data содержит id дисциплины и групп и план строки
// (в «Доп. нагрузке» план это дельта)
type resolvedRow struct {
	rnkRow
	data models.RecordData
}

// importChange новое состояние существующей записи
type importChange struct {
	recordID uuid.UUID
	data     models.RecordData
}

// importPlan результат сопоставления: что создать и что изменить. Записи, состояние которых
// не меняется, в план не попадают
type importPlan struct {
	create  []models.RecordData // новые записи в порядке строк файла
	changes []importChange      // изменения существующих записей: строки файла, затем обнуление галочками
}

// importKey ключ поиска записи: семестр + подраздел + дисциплина + набор групп + тип + труд.
// Год в ключ не входит: сопоставляются записи одного года
type importKey struct {
	term         models.Term
	section      string // без учёта регистра и повторных пробелов
	disciplineID uuid.UUID
	groups       string // отсортированные пары группа/подгруппа без повторов
	workType     models.WorkType
	laborHours   int
}

func newImportKey(d models.RecordData) importKey {
	groups := d.Groups()
	parts := make([]string, 0, len(groups))
	for _, g := range groups {
		parts = append(parts, g.GroupID().String()+"/"+strconv.Itoa(int(g.Subgroup())))
	}
	slices.Sort(parts)
	parts = slices.Compact(parts)
	return importKey{
		term:         d.Term(),
		section:      strings.ToLower(strings.Join(strings.Fields(d.Section()), " ")),
		disciplineID: d.DisciplineID(),
		groups:       strings.Join(parts, ","),
		workType:     d.WorkType(),
		laborHours:   d.LaborHours(),
	}
}

// matchRecords по строкам файла и записям года решает, что создать, что изменить, что удалить.
//
//   - Ключ: importKey, уникален и в файле, и в году. Живые и удалённые записи равны.
//     Повтор ключа в строках или несколько записей года с ключом строки: ошибка ячейки ErrDuplicateRecordKey.
//   - «Перезаписать»: план записи заменяется планом строки, удалённая запись восстанавливается.
//     Живые записи, которым не сопоставилась ни одна строка и все группы которых относятся к формам
//     из zeroForms, удаляются (deletedAt = now). Форма группы берётся из groupForms; запись без групп
//     или с группой неизвестной формы не обнуляется.
//   - «Доп. нагрузка»: дельта прибавляется к плану; план удалённой записи считается нулевым.
//     Строка с минусом без записи или к удалённой записи и часы ниже нуля это ошибки ячеек.
//
// Ошибки строк копятся в *models.ParseError; при ошибках план не возвращается
func matchRecords(
	rows []resolvedRow,
	records []models.Record,
	groupForms map[uuid.UUID]models.StudyForm,
	opts models.ImportOptions,
	now time.Time,
) (*importPlan, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}

	byKey := map[importKey][]*models.Record{}
	for i := range records {
		k := newImportKey(records[i].Data())
		byKey[k] = append(byKey[k], &records[i])
	}

	plan := &importPlan{}
	used := map[uuid.UUID]bool{}
	seen := map[importKey]bool{}
	parseErr := models.NewParseError(nil)
	increment := opts.Mode() == models.ImportModeIncrement

	for _, row := range rows {
		rowPlan := row.data.Plan()
		minus := increment && importPlanHasMinus(rowPlan)
		if !increment {
			if neg := rowPlan.NegativeHours(); len(neg) > 0 {
				parseErr.AddErr(importRowError(row, models.ErrPlanBelowZero, importHoursValue(rowPlan, neg)))
				continue
			}
		}

		key := newImportKey(row.data)
		if seen[key] {
			parseErr.AddErr(importRowError(row, models.ErrDuplicateRecordKey, "повтор ключа в файле"))
			continue
		}
		seen[key] = true
		candidates := byKey[key]
		if len(candidates) > 1 {
			parseErr.AddErr(importRowError(row, models.ErrDuplicateRecordKey,
				fmt.Sprintf("в году %d записей с этим ключом", len(candidates))))
			continue
		}
		var record *models.Record
		if len(candidates) == 1 {
			record = candidates[0]
		}
		if record == nil {
			if minus {
				parseErr.AddErr(importRowError(row, models.ErrDecrementWithoutBase, row.discipline))
				continue
			}
			data := row.data
			data.SetDeletedAt(nil)
			plan.create = append(plan.create, data)
			continue
		}
		used[record.Id()] = true

		data := record.Data()
		deleted := data.DeletedAt() != nil
		switch {
		case !increment:
			data.SetPlan(rowPlan)
		case deleted && minus:
			parseErr.AddErr(importRowError(row, models.ErrDecrementWithoutBase, row.discipline))
			continue
		case deleted:
			data.SetPlan(rowPlan)
		default:
			data.SetPlan(data.Plan().Add(rowPlan))
		}
		if neg := data.Plan().NegativeHours(); len(neg) > 0 {
			parseErr.AddErr(importRowError(row, models.ErrPlanBelowZero, importHoursValue(data.Plan(), neg)))
			continue
		}
		data.SetDeletedAt(nil)
		if !importDataEqual(data, record.Data()) {
			plan.changes = append(plan.changes, importChange{recordID: record.Id(), data: data})
		}
	}
	if parseErr.HasErrors() {
		return nil, parseErr
	}

	if !increment && len(opts.ZeroForms()) > 0 {
		for i := range records {
			r := &records[i]
			if used[r.Id()] || r.DeletedAt() != nil || !importZeroes(r.Data(), groupForms, opts) {
				continue
			}
			data := r.Data()
			data.SetDeletedAt(&now)
			plan.changes = append(plan.changes, importChange{recordID: r.Id(), data: data})
		}
	}
	return plan, nil
}

// importZeroes обнуляет ли галочка запись: все её группы относятся к отмеченным формам
func importZeroes(data models.RecordData, groupForms map[uuid.UUID]models.StudyForm, opts models.ImportOptions) bool {
	groups := data.Groups()
	if len(groups) == 0 {
		return false
	}
	for _, g := range groups {
		form, ok := groupForms[g.GroupID()]
		if !ok || !opts.Zeroes(form) {
			return false
		}
	}
	return true
}

// importPlanHasMinus в дельте есть отрицательные значения: студенты, часы, ставки, почасовые часы или рубли
func importPlanHasMinus(p models.Plan) bool {
	negative := func(b *models.BudgetContract) bool {
		return b != nil && (b.Budget() < 0 || b.Contract() < 0)
	}
	students := p.Students()
	if negative(&students) || negative(p.Rates()) || negative(p.HourlyHours()) {
		return true
	}
	if c := p.CostRub(); c != nil && *c < 0 {
		return true
	}
	for _, v := range p.Hours() {
		if v < 0 {
			return true
		}
	}
	return false
}

// importDataEqual точное сравнение состояний записи
func importDataEqual(a, b models.RecordData) bool {
	da, db := a.DeletedAt(), b.DeletedAt()
	if (da == nil) != (db == nil) || (da != nil && !da.Equal(*db)) {
		return false
	}
	return a.Term() == b.Term() &&
		a.Section() == b.Section() &&
		a.DisciplineID() == b.DisciplineID() &&
		slices.Equal(a.Groups(), b.Groups()) &&
		a.WorkType() == b.WorkType() &&
		a.LaborHours() == b.LaborHours() &&
		a.Plan().Equal(b.Plan())
}

// importRowError ошибка строки файла. Адрес ячейки это номер строки листа
func importRowError(row resolvedRow, err error, value string) models.CellError {
	return models.NewCellError(err, row.term, strconv.Itoa(row.rowNum), value)
}

// importHoursValue значения часов видов types для текста ошибки: `лаборат.=-6`
func importHoursValue(p models.Plan, types []models.RecordType) string {
	parts := make([]string, 0, len(types))
	for _, t := range types {
		name, err := t.String()
		if err != nil {
			name = fmt.Sprintf("RecordType(%d)", int(t))
		}
		parts = append(parts, fmt.Sprintf("%s=%d", name, p.HoursOf(t)))
	}
	return strings.Join(parts, ", ")
}
