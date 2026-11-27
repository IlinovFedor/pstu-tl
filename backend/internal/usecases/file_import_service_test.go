package usecases

import (
	"context"
	"errors"
	"strings"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// impYear год тестов импорта (номер 2023)
var impYear = uuid.NewV7()

var (
	impFullTimeGroup = rnkGroup{faculty: "ЭТФ", specialization: "РИС", yearOfEnrollment: 2020, sequenceNumber: 1, groupType: models.GroupTypeBachelor}
	impOtherFullTime = rnkGroup{faculty: "ЭТФ", specialization: "АСУ", yearOfEnrollment: 2021, sequenceNumber: 1, groupType: models.GroupTypeBachelor}
	impPartTimeGroup = rnkGroup{faculty: "ЭТФ", specialization: "РИС", yearOfEnrollment: 2020, sequenceNumber: 1, groupType: models.GroupTypeBachelorPartTime}
	impPostgradGroup = rnkGroup{specialization: "ИИС", department: "ИТАС", snr: "2.3.1", yearOfEnrollment: 2022, groupType: models.GroupTypePostgraduate}
)

// impRow строка РНК: 1й семестр, impSection, тип П, труд 144, один вид часов
func impRow(rowNum int, discipline string, group rnkGroup, students [2]float64, recordType models.RecordType, hours int) rnkRow {
	return rnkRow{
		rowNum:     rowNum,
		term:       models.TermFirst,
		section:    impSection,
		discipline: discipline,
		groups:     []rnkGroup{group},
		workType:   models.WorkTypeP,
		laborHours: 144,
		plan: models.NewPlan(models.NewBudgetContract(students[0], students[1]),
			map[models.RecordType]int{recordType: hours}, nil, nil, nil),
	}
}

// impEnv сервис импорта поверх фейков; разбор подменён: содержимое файла это имя заготовки в files
type impEnv struct {
	f       *fakes
	svc     *FileImportService
	history *HistoryService
	files   map[string]*rnkFile
	ctx     context.Context
}

func newImpEnv() *impEnv {
	e := &impEnv{f: newFakes(impYear), files: map[string]*rnkFile{}, ctx: context.Background()}
	e.history = e.f.historyService()
	e.svc = e.f.fileImportService(e.history)
	e.svc.parse = func(data []byte, yearNumber int) (*rnkFile, error) {
		file, ok := e.files[string(data)]
		if !ok {
			return nil, models.ErrInvalidFileData
		}
		return file, nil
	}
	return e
}

// impImport загружает файл name из строк rows (хеш равен имени)
func (e *impEnv) impImport(name string, opts models.ImportOptions, rows ...rnkRow) (*models.FileImport, error) {
	e.files[name] = &rnkFile{format: rnkFormatStudentsRates, rows: rows, hash: "hash " + name}
	return e.svc.ImportFile(e.ctx, impYear, opts, []byte(name), name+".xls")
}

func (e *impEnv) impMustImport(t *testing.T, name string, opts models.ImportOptions, rows ...rnkRow) *models.FileImport {
	t.Helper()
	fi, err := e.impImport(name, opts, rows...)
	if err != nil || fi == nil {
		t.Fatalf("import %s: %v", name, err)
	}
	return fi
}

// impFileOp единственная операция файла fileID с меткой kind
func (e *impEnv) impFileOp(t *testing.T, fileID uuid.UUID, kind models.OperationKind) uuid.UUID {
	t.Helper()
	ops, _ := e.f.operations.GetOperationsByFile(e.ctx, fileID)
	var found []uuid.UUID
	for _, op := range ops {
		if op.Kind() == kind {
			found = append(found, op.Id())
		}
	}
	if len(found) != 1 {
		t.Fatalf("want one operation of kind %v for file %v, got %d", kind, fileID, len(found))
	}
	return found[0]
}

// impImportOp операция импорта файла (файл и записи)
func (e *impEnv) impImportOp(t *testing.T, fileID uuid.UUID) uuid.UUID {
	t.Helper()
	return e.impFileOp(t, fileID, models.OperationKindImport)
}

// impRecords все записи года, в том числе удалённые
func (e *impEnv) impRecords() []models.Record {
	records, _ := e.f.records.GetRecordsByYear(e.ctx, impYear, true)
	return records
}

// impRecordOf единственная запись дисциплины
func (e *impEnv) impRecordOf(t *testing.T, discipline string) models.Record {
	t.Helper()
	id, ok := e.f.disciplines.ids[strings.ToLower(discipline)]
	if !ok {
		t.Fatalf("discipline %q not upserted", discipline)
	}
	var found []models.Record
	for _, r := range e.impRecords() {
		if r.DisciplineID() == id {
			found = append(found, r)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want one record of %q, got %d", discipline, len(found))
	}
	return found[0]
}

func impCheckRecord(t *testing.T, r models.Record, deleted bool, recordType models.RecordType, hours int) {
	t.Helper()
	if (r.DeletedAt() != nil) != deleted {
		t.Fatalf("record %v: want deleted=%v, got deletedAt=%v", r.Id(), deleted, r.DeletedAt())
	}
	if got := r.Plan().HoursOf(recordType); got != hours {
		t.Fatalf("record %v: want %d hours, got %d", r.Id(), hours, got)
	}
}

// impDistribute распределение записи от имени человека
func (e *impEnv) impDistribute(t *testing.T, recordID uuid.UUID, hours int) models.Distribution {
	t.Helper()
	op, err := e.f.operations.InsertOperation(e.ctx, models.NewOperation(uuid.NewV7(), testYear(impYear), "", models.OperationKindEdit, nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	th := map[models.RecordType][]models.TeacherHours{
		models.RecordTypeStudyPractice: {models.NewTeacherHours(uuid.NewV7(), hours, false)},
	}
	action := models.NewDistributionAction(uuid.NewV7(), op.Id(), recordID, nil, th, false)
	if err := e.f.distributions.ApplyDistributionActions(e.ctx, []*models.DistributionAction{action}); err != nil {
		t.Fatal(err)
	}
	return action.NewDistribution()
}

// impEditPlan правка плана записи человеком
func (e *impEnv) impEditPlan(t *testing.T, record models.Record, recordType models.RecordType, hours int) {
	t.Helper()
	op, err := e.f.operations.InsertOperation(e.ctx, models.NewOperation(uuid.NewV7(), testYear(impYear), "", models.OperationKindEdit, nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	data := record.Data()
	p := data.Plan()
	data.SetPlan(models.NewPlan(p.Students(), map[models.RecordType]int{recordType: hours}, p.Rates(), p.HourlyHours(), p.CostRub()))
	action := models.NewRecordAction(uuid.NewV7(), op.Id(), record.Id(), nil, data)
	if err := e.f.records.ApplyRecordActions(e.ctx, []*models.RecordAction{action}); err != nil {
		t.Fatal(err)
	}
}

func (e *impEnv) impCheckDistribution(t *testing.T, recordID uuid.UUID, want models.Distribution) {
	t.Helper()
	got, err := e.f.distributions.GetDistribution(e.ctx, recordID)
	if err != nil || !got.Equal(want) {
		t.Fatalf("distribution of %v changed: %+v, err %v", recordID, got, err)
	}
}

func impOptsZero(forms ...models.StudyForm) models.ImportOptions {
	return models.NewImportOptions(models.ImportModeReplace, forms)
}

const impPractice = "Преддипломная практика"

// Сценарий строки `1+0`: общий → очники с галочкой «очные» → прирост +48
func TestImportFile_Scenario1Plus0(t *testing.T) {
	practice := func(rowNum int, hours int) rnkRow {
		return impRow(rowNum, impPractice, impFullTimeGroup, [2]float64{1, 0}, models.RecordTypeStudyPractice, hours)
	}
	other := impRow(20, "Администрирование информационных систем", impOtherFullTime, [2]float64{25, 0}, models.RecordTypeLab, 36)
	partTime := impRow(30, "Заочная дисциплина", impPartTimeGroup, [2]float64{0, 5}, models.RecordTypeLecture, 8)

	t.Run("with checkbox", func(t *testing.T) {
		e := newImpEnv()
		e.impMustImport(t, "общий", impReplace, practice(10, 48), other, partTime)
		record := e.impRecordOf(t, impPractice)
		impCheckRecord(t, record, false, models.RecordTypeStudyPractice, 48)
		dist := e.impDistribute(t, record.Id(), 48)

		e.impMustImport(t, "очники", impOptsZero(models.StudyFormFullTime), other)
		impCheckRecord(t, e.impRecordOf(t, impPractice), true, models.RecordTypeStudyPractice, 48)
		impCheckRecord(t, e.impRecordOf(t, "Заочная дисциплина"), false, models.RecordTypeLecture, 8)
		impCheckRecord(t, e.impRecordOf(t, "Администрирование информационных систем"), false, models.RecordTypeLab, 36)

		e.impMustImport(t, "прирост", impIncrement, practice(11, 48))
		restored := e.impRecordOf(t, impPractice)
		if restored.Id() != record.Id() {
			t.Fatalf("increment must restore the same record %v, got %v", record.Id(), restored.Id())
		}
		impCheckRecord(t, restored, false, models.RecordTypeStudyPractice, 48)
		e.impCheckDistribution(t, record.Id(), dist)
	})

	t.Run("without checkbox", func(t *testing.T) {
		e := newImpEnv()
		e.impMustImport(t, "общий", impReplace, practice(10, 48), other, partTime)
		e.impMustImport(t, "очники", impReplace, other)
		impCheckRecord(t, e.impRecordOf(t, impPractice), false, models.RecordTypeStudyPractice, 48)
		e.impMustImport(t, "прирост", impIncrement, practice(11, 48))
		impCheckRecord(t, e.impRecordOf(t, impPractice), false, models.RecordTypeStudyPractice, 96)
	})
}

func TestImportFile_UpsertsDictionaries(t *testing.T) {
	e := newImpEnv()
	twoGroups := impRow(1, "Дисциплина", impFullTimeGroup, [2]float64{20, 1}, models.RecordTypeLab, 36)
	twoGroups.groups = []rnkGroup{impFullTimeGroup, impOtherFullTime, impFullTimeGroup}
	pg := impRow(2, "Научные исследования", impPostgradGroup, [2]float64{1, 0}, models.RecordTypeResearchWork, 50)
	fi := e.impMustImport(t, "общий", impReplace, twoGroups, pg, impRow(3, "дисциплина", impPartTimeGroup, [2]float64{0, 1}, models.RecordTypeLab, 4))

	if fi.Options().Mode() != models.ImportModeReplace || fi.Hash() != "hash общий" || fi.YearID() != impYear {
		t.Fatalf("unexpected file import %+v", fi)
	}
	if len(e.f.disciplines.ids) != 2 || len(e.f.faculties.ids) != 1 || len(e.f.specializations.ids) != 3 || len(e.f.departments.ids) != 1 {
		t.Fatalf("dictionaries: disciplines %v faculties %v specializations %v departments %v",
			e.f.disciplines.ids, e.f.faculties.ids, e.f.specializations.ids, e.f.departments.ids)
	}
	if e.f.disciplines.calls != 1 || e.f.groups.studentCalls != 1 || e.f.groups.postgraduateCalls != 1 {
		t.Fatalf("upserts must go in one batch each")
	}
	if len(e.f.groups.groups) != 4 {
		t.Fatalf("want 4 groups, got %d", len(e.f.groups.groups))
	}
	if got := e.impRecordOf(t, "Научные исследования").Groups(); len(got) != 1 {
		t.Fatalf("postgraduate record groups %+v", got)
	}
	var twoGroupRecord models.Record
	for _, r := range e.impRecords() {
		if r.Plan().HoursOf(models.RecordTypeLab) == 36 {
			twoGroupRecord = r
		}
	}
	if groups := twoGroupRecord.Groups(); len(groups) != 2 || groups[0].Subgroup() != models.SubgroupTypeBoth {
		t.Fatalf("repeated group must be stored once, got %+v", groups)
	}

	// аспиранты галочкой: строки аспирантов нет во втором файле
	e.impMustImport(t, "второй", impOptsZero(models.StudyFormPostgraduate), pg, twoGroups)
	impCheckRecord(t, e.impRecordOf(t, "Научные исследования"), false, models.RecordTypeResearchWork, 50)
}

func TestImportFile_ReimportAfterDelete(t *testing.T) {
	e := newImpEnv()
	row := impRow(10, impPractice, impFullTimeGroup, [2]float64{1, 0}, models.RecordTypeStudyPractice, 48)
	fi := e.impMustImport(t, "общий", impReplace, row)
	record := e.impRecordOf(t, impPractice)
	dist := e.impDistribute(t, record.Id(), 40)

	if _, err := e.svc.DeleteFile(e.ctx, fi.Id(), true); err != nil {
		t.Fatal(err)
	}
	impCheckRecord(t, e.impRecordOf(t, impPractice), true, models.RecordTypeStudyPractice, 48)

	e.impMustImport(t, "общий", impReplace, row)
	again := e.impRecordOf(t, impPractice)
	if again.Id() != record.Id() {
		t.Fatalf("reimport must find the previous record")
	}
	impCheckRecord(t, again, false, models.RecordTypeStudyPractice, 48)
	e.impCheckDistribution(t, record.Id(), dist)
}

func TestDeleteFile(t *testing.T) {
	setup := func(t *testing.T) (*impEnv, *models.FileImport, *models.FileImport) {
		e := newImpEnv()
		first := e.impMustImport(t, "общий", impReplace,
			impRow(1, "Изменяемая", impFullTimeGroup, [2]float64{20, 0}, models.RecordTypeLab, 36),
			impRow(2, "Постоянная", impFullTimeGroup, [2]float64{20, 0}, models.RecordTypeLab, 10))
		second := e.impMustImport(t, "прирост", impIncrement,
			impRow(1, "Изменяемая", impFullTimeGroup, [2]float64{0, 0}, models.RecordTypeLab, 18),
			impRow(3, "Новая", impFullTimeGroup, [2]float64{5, 0}, models.RecordTypeLab, 4))
		return e, first, second
	}

	t.Run("not last", func(t *testing.T) {
		e, first, second := setup(t)
		// без force откат импорта первого файла конфликтует с импортом второго
		importOp := e.impImportOp(t, first.Id())
		_, err := e.history.Revert(e.ctx, importOp, false)
		wantConflict(t, err, e.impImportOp(t, second.Id()))

		// удаление файла идёт с force: не только последний файл года
		op, err := e.svc.DeleteFile(e.ctx, first.Id(), true)
		if err != nil {
			t.Fatal(err)
		}
		if op.Kind() != models.OperationKindFileDelete || *op.RevertsOperationID() != importOp {
			t.Fatalf("unexpected operation %+v", op)
		}
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), true, models.RecordTypeLab, 54)
		impCheckRecord(t, e.impRecordOf(t, "Постоянная"), true, models.RecordTypeLab, 10)
		impCheckRecord(t, e.impRecordOf(t, "Новая"), false, models.RecordTypeLab, 4)
		if fi, _ := e.f.files.GetFileImport(e.ctx, second.Id()); fi.DeletedAt() != nil {
			t.Fatalf("second file must stay active")
		}
	})

	t.Run("last, with later edit", func(t *testing.T) {
		e, first, second := setup(t)
		changed := e.impRecordOf(t, "Изменяемая")
		impCheckRecord(t, changed, false, models.RecordTypeLab, 54)
		dist := e.impDistribute(t, changed.Id(), 54)
		e.impEditPlan(t, changed, models.RecordTypeLab, 60)
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), false, models.RecordTypeLab, 60)
		distApplies := e.f.distributions.applyCalls

		op, err := e.svc.DeleteFile(e.ctx, second.Id(), true)
		if err != nil {
			t.Fatal(err)
		}
		if op.Kind() != models.OperationKindFileDelete || *op.FileID() != second.Id() || op.ActorName() != fakeActorName {
			t.Fatalf("unexpected operation %+v", op)
		}
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), false, models.RecordTypeLab, 36)
		impCheckRecord(t, e.impRecordOf(t, "Новая"), true, models.RecordTypeLab, 4)
		impCheckRecord(t, e.impRecordOf(t, "Постоянная"), false, models.RecordTypeLab, 10)
		e.impCheckDistribution(t, changed.Id(), dist)
		if e.f.distributions.applyCalls != distApplies {
			t.Fatalf("file deletion must not touch distribution")
		}
		if fi, _ := e.f.files.GetFileImport(e.ctx, second.Id()); fi.DeletedAt() == nil {
			t.Fatalf("file must be marked deleted")
		}
		actions, _ := e.f.records.GetRecordActionsByOperations(e.ctx, []uuid.UUID{op.Id()})
		if len(actions) != 2 {
			t.Fatalf("want 2 delete actions, got %d", len(actions))
		}
		if fileActions, _ := e.f.files.GetFileImportActionsByOperations(e.ctx, []uuid.UUID{op.Id()}); len(fileActions) != 1 ||
			fileActions[0].NewDeletedAt() == nil || fileActions[0].RevertsActionID() == nil {
			t.Fatalf("file deletion must be an action of the same operation, got %+v", fileActions)
		}
		for _, a := range actions {
			if a.RevertsActionID() == nil {
				t.Fatalf("delete action must revert the import action")
			}
		}

		if _, err := e.svc.DeleteFile(e.ctx, second.Id(), true); !errors.Is(err, models.ErrCannotRevertAction) {
			t.Fatalf("deleted file cannot be deleted again, got %v", err)
		}
		if _, err := e.svc.DeleteFile(e.ctx, first.Id(), true); err != nil {
			t.Fatal(err)
		}
		for _, r := range e.impRecords() {
			if r.DeletedAt() == nil {
				t.Fatalf("all records must be deleted with the first file, %v is live", r.Id())
			}
		}
	})

	t.Run("unknown file", func(t *testing.T) {
		e, _, _ := setup(t)
		if _, err := e.svc.DeleteFile(e.ctx, uuid.NewV7(), true); !errors.Is(err, models.ErrFileNotFound) {
			t.Fatalf("want ErrFileNotFound, got %v", err)
		}
	})
}

func TestRestoreFile(t *testing.T) {
	setup := func(t *testing.T) (*impEnv, *models.FileImport, *models.FileImport) {
		e := newImpEnv()
		first := e.impMustImport(t, "общий", impReplace,
			impRow(1, "Изменяемая", impFullTimeGroup, [2]float64{20, 0}, models.RecordTypeLab, 36))
		second := e.impMustImport(t, "прирост", impIncrement,
			impRow(1, "Изменяемая", impFullTimeGroup, [2]float64{0, 0}, models.RecordTypeLab, 18),
			impRow(2, "Новая", impFullTimeGroup, [2]float64{5, 0}, models.RecordTypeLab, 4))
		return e, first, second
	}

	t.Run("after delete", func(t *testing.T) {
		e, _, second := setup(t)
		changed := e.impRecordOf(t, "Изменяемая")
		e.impEditPlan(t, changed, models.RecordTypeLab, 60)
		if _, err := e.svc.DeleteFile(e.ctx, second.Id(), true); err != nil {
			t.Fatal(err)
		}
		op, err := e.svc.RestoreFile(e.ctx, second.Id(), false)
		if err != nil {
			t.Fatal(err)
		}
		if op.Kind() != models.OperationKindFileRestore || op.RevertsOperationID() == nil {
			t.Fatalf("unexpected operation %+v", op)
		}
		// redo удаления возвращает состояние на момент удаления, вместе с правкой
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), false, models.RecordTypeLab, 60)
		impCheckRecord(t, e.impRecordOf(t, "Новая"), false, models.RecordTypeLab, 4)
		if fi, _ := e.f.files.GetFileImport(e.ctx, second.Id()); fi.DeletedAt() != nil {
			t.Fatalf("file must be restored")
		}
		if _, err := e.svc.RestoreFile(e.ctx, second.Id(), false); !errors.Is(err, models.ErrCannotRevertAction) {
			t.Fatalf("active file cannot be restored, got %v", err)
		}

		// повторное удаление после восстановления снова откатывает импорт
		if _, err := e.svc.DeleteFile(e.ctx, second.Id(), true); err != nil {
			t.Fatal(err)
		}
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), false, models.RecordTypeLab, 36)
		impCheckRecord(t, e.impRecordOf(t, "Новая"), true, models.RecordTypeLab, 4)
	})

	t.Run("after import of other records", func(t *testing.T) {
		e, _, second := setup(t)
		if _, err := e.svc.DeleteFile(e.ctx, second.Id(), true); err != nil {
			t.Fatal(err)
		}
		// другой файл не трогал записи удалённого: конфликта нет
		e.impMustImport(t, "другой", impIncrement, impRow(5, "Третья", impFullTimeGroup, [2]float64{1, 0}, models.RecordTypeLab, 2))
		if _, err := e.svc.RestoreFile(e.ctx, second.Id(), false); err != nil {
			t.Fatal(err)
		}
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), false, models.RecordTypeLab, 54)
	})

	t.Run("conflict after record edit", func(t *testing.T) {
		e, _, second := setup(t)
		if _, err := e.svc.DeleteFile(e.ctx, second.Id(), true); err != nil {
			t.Fatal(err)
		}
		e.impEditPlan(t, e.impRecordOf(t, "Изменяемая"), models.RecordTypeLab, 40)
		_, err := e.svc.RestoreFile(e.ctx, second.Id(), false)
		wantConflict(t, err)
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), false, models.RecordTypeLab, 40)

		// force: redo удаления возвращает состояние на момент удаления, правка затирается
		if _, err := e.svc.RestoreFile(e.ctx, second.Id(), true); err != nil {
			t.Fatal(err)
		}
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), false, models.RecordTypeLab, 54)
		if fi, _ := e.f.files.GetFileImport(e.ctx, second.Id()); fi.DeletedAt() != nil {
			t.Fatalf("file must be restored")
		}
	})

	t.Run("last deleted first", func(t *testing.T) {
		e, first, second := setup(t)
		if _, err := e.svc.DeleteFile(e.ctx, second.Id(), true); err != nil {
			t.Fatal(err)
		}
		if _, err := e.svc.DeleteFile(e.ctx, first.Id(), true); err != nil {
			t.Fatal(err)
		}
		// удаление первого файла тронуло записи второго после его удаления
		_, err := e.svc.RestoreFile(e.ctx, second.Id(), false)
		wantConflict(t, err)
		if _, err := e.svc.RestoreFile(e.ctx, first.Id(), false); err != nil {
			t.Fatal(err)
		}
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), false, models.RecordTypeLab, 36)
		if _, err := e.svc.RestoreFile(e.ctx, second.Id(), false); err != nil {
			t.Fatal(err)
		}
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), false, models.RecordTypeLab, 54)
		impCheckRecord(t, e.impRecordOf(t, "Новая"), false, models.RecordTypeLab, 4)
	})
}

func TestRevert_FileImportOperation(t *testing.T) {
	e := newImpEnv()
	fi := e.impMustImport(t, "общий", impReplace, impRow(1, "Дисциплина", impFullTimeGroup, [2]float64{1, 0}, models.RecordTypeLab, 36))
	created, _ := e.f.files.GetFileImportActionsByIDs(e.ctx, []uuid.UUID{fi.Id()})
	if len(created) != 1 || created[0].NewDeletedAt() != nil {
		t.Fatalf("want creation action, got %+v", created)
	}

	// Revert операции импорта общим входом удаляет файл и его записи
	op, err := e.history.Revert(e.ctx, created[0].OperationID(), false)
	if err != nil || op.Kind() != models.OperationKindRevert || *op.FileID() != fi.Id() {
		t.Fatalf("revert of import: %+v, %v", op, err)
	}
	impCheckRecord(t, e.impRecordOf(t, "Дисциплина"), true, models.RecordTypeLab, 36)
	if got, _ := e.f.files.GetFileImport(e.ctx, fi.Id()); got.DeletedAt() == nil {
		t.Fatal("file must be deleted")
	}

	// откат отката восстанавливает (redo)
	if _, err := e.history.Revert(e.ctx, op.Id(), false); err != nil {
		t.Fatal(err)
	}
	impCheckRecord(t, e.impRecordOf(t, "Дисциплина"), false, models.RecordTypeLab, 36)
	if got, _ := e.f.files.GetFileImport(e.ctx, fi.Id()); got.DeletedAt() != nil {
		t.Fatal("file must be restored")
	}
	if history, _ := e.f.files.GetFileImportActionsByIDs(e.ctx, []uuid.UUID{fi.Id()}); len(history) != 3 {
		t.Fatalf("want 3 file actions, got %d", len(history))
	}
}

// impCheckNothingWritten импорт не оставил следов
func (e *impEnv) impCheckNothingWritten(t *testing.T) {
	t.Helper()
	if len(e.f.records.records) != 0 || len(e.f.records.actions) != 0 || len(e.f.files.files) != 0 ||
		len(e.f.operations.operations) != 0 || len(e.f.storage.files) != 0 || len(e.f.groups.groups) != 0 {
		t.Fatalf("failed import must leave nothing: records %d, files %d, operations %d, stored %d, groups %d",
			len(e.f.records.records), len(e.f.files.files), len(e.f.operations.operations),
			len(e.f.storage.files), len(e.f.groups.groups))
	}
}

func TestImportFile_Errors(t *testing.T) {
	row := impRow(7, "Дисциплина", impFullTimeGroup, [2]float64{1, 0}, models.RecordTypeLab, 36)

	t.Run("duplicate hash", func(t *testing.T) {
		e := newImpEnv()
		e.impMustImport(t, "общий", impReplace, row)
		e.files["копия"] = e.files["общий"]
		fi, err := e.svc.ImportFile(e.ctx, impYear, impIncrement, []byte("копия"), "копия.xls")
		if !errors.Is(err, models.ErrDuplicateFileData) || fi != nil {
			t.Fatalf("want ErrDuplicateFileData and nil, got %v, %v", fi, err)
		}
		if len(e.f.files.files) != 1 || len(e.f.storage.files) != 1 {
			t.Fatalf("duplicate must not be stored")
		}
	})

	t.Run("unknown year", func(t *testing.T) {
		e := newImpEnv()
		e.files["общий"] = &rnkFile{rows: []rnkRow{row}, hash: "h"}
		fi, err := e.svc.ImportFile(e.ctx, uuid.NewV7(), impReplace, []byte("общий"), "общий.xls")
		if !errors.Is(err, models.ErrUnknownYear) || fi != nil {
			t.Fatalf("want ErrUnknownYear and nil, got %v, %v", fi, err)
		}
		e.impCheckNothingWritten(t)
	})

	t.Run("storage error", func(t *testing.T) {
		e := newImpEnv()
		errDisk := errors.New("disk full")
		e.f.storage.createErr = errDisk
		fi, err := e.impImport("общий", impReplace, row)
		if !errors.Is(err, errDisk) || !errors.Is(err, models.ErrCannotWriteFile) || fi != nil {
			t.Fatalf("want storage error and nil, got %v, %v", fi, err)
		}
		e.impCheckNothingWritten(t)
	})

	t.Run("parse error", func(t *testing.T) {
		e := newImpEnv()
		fi, err := e.svc.ImportFile(e.ctx, impYear, impReplace, []byte("нет такого"), "x.xls")
		if !errors.Is(err, models.ErrInvalidFileData) || fi != nil {
			t.Fatalf("parse error must be returned, got %v, %v", fi, err)
		}
	})

	t.Run("empty file", func(t *testing.T) {
		e := newImpEnv()
		if fi, err := e.impImport("пустой", impReplace); !errors.Is(err, models.ErrInvalidFileData) || fi != nil {
			t.Fatalf("want ErrInvalidFileData, got %v, %v", fi, err)
		}
	})

	t.Run("checkbox in increment", func(t *testing.T) {
		e := newImpEnv()
		opts := models.NewImportOptions(models.ImportModeIncrement, []models.StudyForm{models.StudyFormFullTime})
		if fi, err := e.impImport("прирост", opts, row); !errors.Is(err, models.ErrInvalidImportOptions) || fi != nil {
			t.Fatalf("want ErrInvalidImportOptions, got %v, %v", fi, err)
		}
	})

	t.Run("checkbox on absent form", func(t *testing.T) {
		e := newImpEnv()
		if fi, err := e.impImport("очники", impOptsZero(models.StudyFormPartTime), row); !errors.Is(err, models.ErrInvalidImportOptions) || fi != nil {
			t.Fatalf("want ErrInvalidImportOptions, got %v, %v", fi, err)
		}
		e.impCheckNothingWritten(t)
	})

	t.Run("cell errors", func(t *testing.T) {
		e := newImpEnv()
		minus := impRow(9, "Без базы", impFullTimeGroup, [2]float64{-1, 0}, models.RecordTypeLab, -18)
		fi, err := e.impImport("прирост", impIncrement, row, minus)
		var parseErr *models.ParseError
		if !errors.As(err, &parseErr) || fi != nil || len(parseErr.Cells()) != 1 ||
			!errors.Is(parseErr.Cells()[0], models.ErrDecrementWithoutBase) || parseErr.Cells()[0].Cell() != "9" {
			t.Fatalf("want ErrDecrementWithoutBase in row 9, got %v, %v", fi, err)
		}
		e.impCheckNothingWritten(t)
	})

	t.Run("below zero", func(t *testing.T) {
		e := newImpEnv()
		e.impMustImport(t, "общий", impReplace, row)
		fi, err := e.impImport("прирост", impIncrement, impRow(7, "Дисциплина", impFullTimeGroup, [2]float64{0, 0}, models.RecordTypeLab, -40))
		if !errors.Is(err, models.ErrPlanBelowZero) || fi != nil {
			t.Fatalf("want ErrPlanBelowZero, got %v, %v", fi, err)
		}
		impCheckRecord(t, e.impRecordOf(t, "Дисциплина"), false, models.RecordTypeLab, 36)
		// две операции первого импорта: справочники и импорт
		if len(e.f.files.files) != 1 || len(e.f.operations.operations) != 2 {
			t.Fatalf("failed increment must not be written")
		}
	})
}
