//go:build ignore

// Выключено: импорт РНК переписывается под шахматку

package usecases

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/rnk"
)

const impSection = "Дисциплины (модули)"

var (
	impFullTimeGroup = rnk.Group{Faculty: "ЭТФ", Specialization: "РИС", YearOfEnrollment: 2020, SequenceNumber: 1, GroupType: models.GroupTypeBachelor}
	impOtherFullTime = rnk.Group{Faculty: "ЭТФ", Specialization: "АСУ", YearOfEnrollment: 2021, SequenceNumber: 1, GroupType: models.GroupTypeBachelor}
	impPartTimeGroup = rnk.Group{Faculty: "ЭТФ", Specialization: "РИС", YearOfEnrollment: 2020, SequenceNumber: 1, GroupType: models.GroupTypeBachelorPartTime}
	impPostgradGroup = rnk.Group{Specialization: "ИИС", Department: "ИТАС", SNR: "2.3.1", YearOfEnrollment: 2022, GroupType: models.GroupTypePostgraduate}
)

// impRow строка РНК: 1й семестр, impSection, тип П, труд 144, один вид часов
func impRow(rowNum int, discipline string, group rnk.Group, students [2]int, recordType models.RecordType, hours int) rnk.Row {
	return rnk.Row{
		RowNum:     rowNum,
		Term:       models.TermFirst,
		Section:    impSection,
		Discipline: discipline,
		Groups:     []rnk.Group{group},
		WorkType:   models.WorkTypeP,
		LaborHours: 144,
		Plan: models.NewPlan(models.NewBudgetContract(students[0], students[1]),
			map[models.RecordType]int{recordType: hours}, nil, nil, nil),
	}
}

// impEnv сервис импорта поверх фейков; разбор подменён: содержимое файла это имя заготовки в files
type impEnv struct {
	f       *importFakes
	yearID  uuid.UUID
	svc     *FileImportService
	records *RecordService
	dist    *DistributionService
	files   map[string]*rnk.File
	ctx     context.Context
}

func newImpEnv() *impEnv {
	f := newImportFakes()
	e := &impEnv{
		f:       f,
		yearID:  f.years.seed(2023),
		svc:     f.fileImportService(),
		records: NewRecordService(f.tx, f.years, f.records),
		dist:    NewDistributionService(f.tx, f.records, f.distributions, f.teachers),
		files:   map[string]*rnk.File{},
		ctx:     context.Background(),
	}
	e.svc.parse = func(data []byte, yearName int) (*rnk.File, error) {
		if yearName != 2023 {
			return nil, errors.New("wrong year name")
		}
		file, ok := e.files[string(data)]
		if !ok {
			return nil, models.ErrInvalidFileData
		}
		return file, nil
	}
	return e
}

// impImport загружает файл name из строк rows (хеш равен имени)
func (e *impEnv) impImport(name string, opts models.ImportOptions, rows ...rnk.Row) (*models.FileImport, error) {
	e.files[name] = &rnk.File{Format: rnk.FormatStudentsRates, Rows: rows, Hash: "hash " + name}
	fi, logSet, err := e.svc.ImportFile(e.ctx, e.yearID, opts, []byte(name), name+".xls")
	if err == nil && (logSet == nil || logSet.Kind() != models.LogSetKindImport || logSet.YearID() == nil || *logSet.YearID() != e.yearID) {
		return nil, fmt.Errorf("import must return its year log set, got %+v", logSet)
	}
	if err != nil && logSet != nil {
		return nil, fmt.Errorf("failed import must not return a log set")
	}
	return fi, err
}

func (e *impEnv) impMustImport(t *testing.T, name string, opts models.ImportOptions, rows ...rnk.Row) *models.FileImport {
	t.Helper()
	fi, err := e.impImport(name, opts, rows...)
	if err != nil || fi == nil {
		t.Fatalf("import %s: %v", name, err)
	}
	return fi
}

// impRecords все записи года, в том числе удалённые
func (e *impEnv) impRecords() []models.Record {
	records, _ := e.f.records.GetRecordsByYear(e.ctx, e.yearID, true)
	return records
}

// impRecordOf единственная запись дисциплины
func (e *impEnv) impRecordOf(t *testing.T, discipline string) models.Record {
	t.Helper()
	id, ok := e.f.disciplines.idByName(discipline)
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
		t.Fatalf("record %v: want deleted=%v, got deletedAt=%v", r.ID(), deleted, r.DeletedAt())
	}
	if got := r.Plan().HoursOf(recordType); got != hours {
		t.Fatalf("record %v: want %d hours, got %d", r.ID(), hours, got)
	}
}

// impDistribute распределение записи от имени человека
func (e *impEnv) impDistribute(t *testing.T, recordID uuid.UUID, hours int) models.DistributionData {
	t.Helper()
	data := models.NewDistributionData(map[models.RecordType][]models.TeacherHours{
		models.RecordTypeStudyPractice: {models.NewTeacherHours(e.f.teachers.seed(), hours, false)},
	}, false)
	d, err := e.dist.SetDistribution(e.ctx, recordID, data)
	must(t, err)
	return d.Data()
}

// impEditPlan правка плана записи человеком
func (e *impEnv) impEditPlan(t *testing.T, record models.Record, recordType models.RecordType, hours int) {
	t.Helper()
	data := record.Data()
	p := data.Plan()
	data.SetPlan(models.NewPlan(p.Students(), map[models.RecordType]int{recordType: hours}, p.Rates(), p.HourlyHours(), p.CostRub()))
	_, err := e.records.UpdateRecord(e.ctx, record.ID(), data)
	must(t, err)
}

func (e *impEnv) impCheckDistribution(t *testing.T, recordID uuid.UUID, want models.DistributionData) {
	t.Helper()
	got, err := e.f.distributions.GetDistribution(e.ctx, recordID)
	if err != nil || !got.Data().Equal(want) {
		t.Fatalf("distribution of %v changed: %+v, err %v", recordID, got, err)
	}
}

func impOptsZero(forms ...models.StudyForm) models.ImportOptions {
	return models.NewImportOptions(models.ImportModeReplace, forms)
}

const impPractice = "Преддипломная практика"

// Сценарий строки `1+0`: общий → очники с галочкой «очные» → прирост +48
func TestImportFile_Scenario1Plus0(t *testing.T) {
	practice := func(rowNum int, hours int) rnk.Row {
		return impRow(rowNum, impPractice, impFullTimeGroup, [2]int{1, 0}, models.RecordTypeStudyPractice, hours)
	}
	other := impRow(20, "Администрирование информационных систем", impOtherFullTime, [2]int{25, 0}, models.RecordTypeLab, 36)
	partTime := impRow(30, "Заочная дисциплина", impPartTimeGroup, [2]int{0, 5}, models.RecordTypeLecture, 8)

	t.Run("with checkbox", func(t *testing.T) {
		e := newImpEnv()
		e.impMustImport(t, "общий", impReplace, practice(10, 48), other, partTime)
		record := e.impRecordOf(t, impPractice)
		impCheckRecord(t, record, false, models.RecordTypeStudyPractice, 48)
		dist := e.impDistribute(t, record.ID(), 48)

		e.impMustImport(t, "очники", impOptsZero(models.StudyFormFullTime), other)
		impCheckRecord(t, e.impRecordOf(t, impPractice), true, models.RecordTypeStudyPractice, 48)
		impCheckRecord(t, e.impRecordOf(t, "Заочная дисциплина"), false, models.RecordTypeLecture, 8)
		impCheckRecord(t, e.impRecordOf(t, "Администрирование информационных систем"), false, models.RecordTypeLab, 36)

		e.impMustImport(t, "прирост", impIncrement, practice(11, 48))
		restored := e.impRecordOf(t, impPractice)
		if restored.ID() != record.ID() {
			t.Fatalf("increment must restore the same record %v, got %v", record.ID(), restored.ID())
		}
		impCheckRecord(t, restored, false, models.RecordTypeStudyPractice, 48)
		e.impCheckDistribution(t, record.ID(), dist)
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

// Справочники идут в LogSet без года, файл и записи в LogSet импорта года
func TestImportFile_LogSets(t *testing.T) {
	e := newImpEnv()
	row := impRow(1, "Дисциплина", impFullTimeGroup, [2]int{1, 0}, models.RecordTypeLab, 36)
	fi := e.impMustImport(t, "общий", impReplace, row)

	sets, err := e.f.logSets.GetLogSets(e.ctx, &e.yearID)
	must(t, err)
	if len(sets) != 1 || sets[0].Kind() != models.LogSetKindImport {
		t.Fatalf("year feed must have one Import log set, got %+v", sets)
	}
	if sets[0].ChangesCount() != 2 {
		t.Fatalf("import log set must count the file and the record, got %d", sets[0].ChangesCount())
	}
	ls, changes, err := e.f.logSets.GetLogSet(e.ctx, sets[0].ID())
	must(t, err)
	if ls.ID() != sets[0].ID() || len(changes.FileImports) != 1 || len(changes.Records) != 1 || len(changes.Disciplines) != 0 {
		t.Fatalf("import changes: %+v", changes)
	}
	history, err := e.svc.GetHistory(e.ctx, fi.ID())
	must(t, err)
	if len(history) != 1 || history[0].LogSetID() != sets[0].ID() {
		t.Fatalf("file must be created in the import log set, got %+v", history)
	}
	if logs, _ := e.f.records.GetLogsByLogSet(e.ctx, sets[0].ID()); len(logs) != 1 {
		t.Fatalf("want one record log, got %d", len(logs))
	}
	if logs, _ := e.f.disciplines.GetLogsByLogSet(e.ctx, sets[0].ID()); len(logs) != 0 {
		t.Fatal("catalogs must not be in the import log set")
	}

	catalogs, err := e.f.logSets.GetLogSets(e.ctx, nil)
	must(t, err)
	if len(catalogs) != 1 || catalogs[0].Kind() != models.LogSetKindCreate || compareUUID(catalogs[0].ID(), sets[0].ID()) >= 0 {
		t.Fatalf("catalogs must be one Create log set without year before the import, got %+v", catalogs)
	}
	if catalogs[0].ChangesCount() != 4 {
		t.Fatalf("catalog log set must count faculty, specialization, discipline and group, got %d", catalogs[0].ChangesCount())
	}
	for name, n := range map[string]int{
		"faculties":       len(e.f.faculties.logs),
		"specializations": len(e.f.specializations.logs),
		"disciplines":     len(e.f.disciplines.logs),
		"groups":          len(e.f.groups.logs),
	} {
		if n != 1 {
			t.Fatalf("%s: want one creation log, got %d", name, n)
		}
	}
	if len(e.f.distributions.logs) != 0 {
		t.Fatal("import must not touch distribution")
	}

	// известные справочники: LogSet справочников не пишется
	e.impMustImport(t, "прирост", impIncrement, row)
	if catalogs, _ := e.f.logSets.GetLogSets(e.ctx, nil); len(catalogs) != 1 {
		t.Fatalf("import without new catalogs must not write a catalog log set, got %d", len(catalogs))
	}
	if len(e.f.disciplines.logs) != 1 || len(e.f.groups.logs) != 1 {
		t.Fatal("found catalogs must not be logged")
	}

	// удаление файла справочники не трогает
	_, err = e.svc.DeleteFile(e.ctx, fi.ID())
	must(t, err)
	impCheckRecord(t, e.impRecordOf(t, "Дисциплина"), true, models.RecordTypeLab, 72)
	for id, d := range e.f.disciplines.rows {
		if d.DeletedAt() != nil {
			t.Fatalf("discipline %v must stay live", id)
		}
	}
	for id, d := range e.f.groups.rows {
		if d.DeletedAt() != nil {
			t.Fatalf("group %v must stay live", id)
		}
	}
}

// Ошибка импорта откатывает и справочники: транзакция одна
func TestImportFile_FailureRollsBackCatalogs(t *testing.T) {
	e := newImpEnv()
	minus := impRow(9, "Без базы", impFullTimeGroup, [2]int{-1, 0}, models.RecordTypeLab, -18)
	if _, err := e.impImport("прирост", impIncrement, minus); !errors.Is(err, ErrDecrementWithoutBase) {
		t.Fatalf("want ErrDecrementWithoutBase, got %v", err)
	}
	if len(e.f.disciplines.rows) != 0 || len(e.f.faculties.rows) != 0 || len(e.f.fakes.logSets.sets) != 0 {
		t.Fatal("failed import must not leave catalogs or log sets")
	}
}

func TestImportFile_UpsertsDictionaries(t *testing.T) {
	e := newImpEnv()
	twoGroups := impRow(1, "Дисциплина", impFullTimeGroup, [2]int{20, 1}, models.RecordTypeLab, 36)
	twoGroups.Groups = []rnk.Group{impFullTimeGroup, impOtherFullTime, impFullTimeGroup}
	pg := impRow(2, "Научные исследования", impPostgradGroup, [2]int{1, 0}, models.RecordTypeResearchWork, 50)
	fi := e.impMustImport(t, "общий", impReplace, twoGroups, pg, impRow(3, "дисциплина", impPartTimeGroup, [2]int{0, 1}, models.RecordTypeLab, 4))

	if fi.Options().Mode() != models.ImportModeReplace || fi.Hash() != "hash общий" || fi.YearID() != e.yearID {
		t.Fatalf("unexpected file import %+v", fi)
	}
	if len(e.f.disciplines.rows) != 2 || len(e.f.faculties.rows) != 1 || len(e.f.specializations.rows) != 3 || len(e.f.departments.rows) != 1 {
		t.Fatalf("dictionaries: disciplines %d faculties %d specializations %d departments %d",
			len(e.f.disciplines.rows), len(e.f.faculties.rows), len(e.f.specializations.rows), len(e.f.departments.rows))
	}
	if e.f.disciplines.calls != 1 || e.f.specializations.calls != 1 || e.f.groups.calls != 1 {
		t.Fatalf("upserts must go in one batch each")
	}
	if len(e.f.groups.rows) != 4 {
		t.Fatalf("want 4 groups, got %d", len(e.f.groups.rows))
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
	row := impRow(10, impPractice, impFullTimeGroup, [2]int{1, 0}, models.RecordTypeStudyPractice, 48)
	fi := e.impMustImport(t, "общий", impReplace, row)
	record := e.impRecordOf(t, impPractice)
	dist := e.impDistribute(t, record.ID(), 40)

	_, err := e.svc.DeleteFile(e.ctx, fi.ID())
	must(t, err)
	impCheckRecord(t, e.impRecordOf(t, impPractice), true, models.RecordTypeStudyPractice, 48)

	e.impMustImport(t, "общий", impReplace, row)
	again := e.impRecordOf(t, impPractice)
	if again.ID() != record.ID() {
		t.Fatalf("reimport must find the previous record")
	}
	impCheckRecord(t, again, false, models.RecordTypeStudyPractice, 48)
	e.impCheckDistribution(t, record.ID(), dist)
}

// Удаление и восстановление файла по правилам LogSet: откат ставит prev, не проверяя более поздних
// правок, и удалять можно любой файл, а не только последний
func TestImportFile_DeleteAndRestore(t *testing.T) {
	setup := func(t *testing.T) (*impEnv, *models.FileImport, *models.FileImport) {
		e := newImpEnv()
		first := e.impMustImport(t, "общий", impReplace,
			impRow(1, "Изменяемая", impFullTimeGroup, [2]int{20, 0}, models.RecordTypeLab, 36),
			impRow(2, "Постоянная", impFullTimeGroup, [2]int{20, 0}, models.RecordTypeLab, 10))
		second := e.impMustImport(t, "прирост", impIncrement,
			impRow(1, "Изменяемая", impFullTimeGroup, [2]int{0, 0}, models.RecordTypeLab, 18),
			impRow(3, "Новая", impFullTimeGroup, [2]int{5, 0}, models.RecordTypeLab, 4))
		return e, first, second
	}

	t.Run("later edit is overwritten, distribution kept", func(t *testing.T) {
		e, _, second := setup(t)
		changed := e.impRecordOf(t, "Изменяемая")
		impCheckRecord(t, changed, false, models.RecordTypeLab, 54)
		dist := e.impDistribute(t, changed.ID(), 54)
		e.impEditPlan(t, changed, models.RecordTypeLab, 60)

		del, err := e.svc.DeleteFile(e.ctx, second.ID())
		must(t, err)
		if del.Kind() != models.LogSetKindFileDelete {
			t.Fatalf("unexpected log set %+v", del)
		}
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), false, models.RecordTypeLab, 36)
		impCheckRecord(t, e.impRecordOf(t, "Новая"), true, models.RecordTypeLab, 4)
		impCheckRecord(t, e.impRecordOf(t, "Постоянная"), false, models.RecordTypeLab, 10)
		e.impCheckDistribution(t, changed.ID(), dist)
		if fi, _ := e.f.fileImports.GetFileImport(e.ctx, second.ID()); fi.DeletedAt() == nil {
			t.Fatal("file must be marked deleted")
		}

		// восстановление откатывает удаление: состояние на момент удаления, вместе с правкой
		res, err := e.svc.RestoreFile(e.ctx, second.ID())
		must(t, err)
		if res.Kind() != models.LogSetKindFileRestore {
			t.Fatalf("unexpected log set %+v", res)
		}
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), false, models.RecordTypeLab, 60)
		impCheckRecord(t, e.impRecordOf(t, "Новая"), false, models.RecordTypeLab, 4)
		e.impCheckDistribution(t, changed.ID(), dist)
	})

	t.Run("not the last file", func(t *testing.T) {
		e, first, _ := setup(t)
		_, err := e.svc.DeleteFile(e.ctx, first.ID())
		must(t, err)
		impCheckRecord(t, e.impRecordOf(t, "Изменяемая"), true, models.RecordTypeLab, 54)
		impCheckRecord(t, e.impRecordOf(t, "Постоянная"), true, models.RecordTypeLab, 10)
		impCheckRecord(t, e.impRecordOf(t, "Новая"), false, models.RecordTypeLab, 4)
	})

	t.Run("unknown file", func(t *testing.T) {
		e, _, _ := setup(t)
		if _, err := e.svc.DeleteFile(e.ctx, uuid.NewV7()); !errors.Is(err, models.ErrFileNotFound) {
			t.Fatalf("want ErrFileNotFound, got %v", err)
		}
	})
}

// Импорт меняет запись, человек потом переносит её в другой ключ, а прежний ключ занимает новая запись.
// Удаление файла вернуло бы запись в занятый ключ: отказ целиком
func TestImportFile_DeleteIntoTakenKey(t *testing.T) {
	e := newImpEnv()
	e.impMustImport(t, "общий", impReplace,
		impRow(1, "Изменяемая", impFullTimeGroup, [2]int{20, 0}, models.RecordTypeLab, 36))
	second := e.impMustImport(t, "прирост", impIncrement,
		impRow(1, "Изменяемая", impFullTimeGroup, [2]int{0, 0}, models.RecordTypeLab, 18))

	r := e.impRecordOf(t, "Изменяемая")
	oldData := r.Data()
	moved := models.NewRecordData(oldData.Term(), oldData.DisciplineID(), oldData.Groups(),
		oldData.WorkType(), 72, oldData.Plan(), nil)
	_, err := e.records.UpdateRecord(e.ctx, r.ID(), moved)
	must(t, err)
	_, err = e.records.CreateRecord(e.ctx, e.yearID, oldData)
	must(t, err)

	_, err = e.svc.DeleteFile(e.ctx, second.ID())
	if !errors.Is(err, models.ErrDuplicateRecordKey) {
		t.Fatalf("want ErrDuplicateRecordKey, got %v", err)
	}
	got, _ := e.f.records.GetRecord(e.ctx, r.ID())
	if got.LaborHours() != 72 || got.Plan().HoursOf(models.RecordTypeLab) != 54 {
		t.Fatalf("record must stay unchanged, got %d %d", got.LaborHours(), got.Plan().HoursOf(models.RecordTypeLab))
	}
	if fi, _ := e.f.fileImports.GetFileImport(e.ctx, second.ID()); fi.DeletedAt() != nil {
		t.Fatal("file must stay active")
	}
}

// impCheckNothingWritten импорт не оставил следов
func (e *impEnv) impCheckNothingWritten(t *testing.T) {
	t.Helper()
	if len(e.f.records.rows) != 0 || len(e.f.records.logs) != 0 || len(e.f.fileImports.rows) != 0 ||
		len(e.f.fakes.logSets.sets) != 0 || len(e.f.storage.files) != 0 || len(e.f.groups.rows) != 0 ||
		len(e.f.disciplines.rows) != 0 {
		t.Fatalf("failed import must leave nothing: records %d, files %d, log sets %d, stored %d, groups %d",
			len(e.f.records.rows), len(e.f.fileImports.rows), len(e.f.fakes.logSets.sets),
			len(e.f.storage.files), len(e.f.groups.rows))
	}
}

func TestImportFile_Errors(t *testing.T) {
	row := impRow(7, "Дисциплина", impFullTimeGroup, [2]int{1, 0}, models.RecordTypeLab, 36)

	t.Run("duplicate hash", func(t *testing.T) {
		e := newImpEnv()
		e.impMustImport(t, "общий", impReplace, row)
		e.files["копия"] = e.files["общий"]
		fi, _, err := e.svc.ImportFile(e.ctx, e.yearID, impIncrement, []byte("копия"), "копия.xls")
		if !errors.Is(err, models.ErrDuplicateFileData) || fi != nil {
			t.Fatalf("want ErrDuplicateFileData and nil, got %v, %v", fi, err)
		}
		if len(e.f.fileImports.rows) != 1 || len(e.f.storage.files) != 1 {
			t.Fatalf("duplicate must not be stored")
		}
	})

	t.Run("unknown year", func(t *testing.T) {
		e := newImpEnv()
		e.files["общий"] = &rnk.File{Rows: []rnk.Row{row}, Hash: "h"}
		fi, _, err := e.svc.ImportFile(e.ctx, uuid.NewV7(), impReplace, []byte("общий"), "общий.xls")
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
		fi, _, err := e.svc.ImportFile(e.ctx, e.yearID, impReplace, []byte("нет такого"), "x.xls")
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

	t.Run("invalid options", func(t *testing.T) {
		for name, opts := range map[string]models.ImportOptions{
			"checkbox in increment": models.NewImportOptions(models.ImportModeIncrement, []models.StudyForm{models.StudyFormFullTime}),
			"unknown mode":          models.NewImportOptions(models.ImportMode(42), nil),
			"unknown form":          models.NewImportOptions(models.ImportModeReplace, []models.StudyForm{models.StudyForm(42)}),
			"absent form":           impOptsZero(models.StudyFormPartTime),
		} {
			e := newImpEnv()
			if fi, err := e.impImport("очники", opts, row); !errors.Is(err, models.ErrInvalidImportOptions) || fi != nil {
				t.Fatalf("%s: want ErrInvalidImportOptions, got %v, %v", name, fi, err)
			}
			e.impCheckNothingWritten(t)
		}
	})

	t.Run("cell errors", func(t *testing.T) {
		e := newImpEnv()
		minus := impRow(9, "Без базы", impFullTimeGroup, [2]int{-1, 0}, models.RecordTypeLab, -18)
		fi, err := e.impImport("прирост", impIncrement, row, minus)
		var parseErr *rnk.ParseError
		if !errors.As(err, &parseErr) || fi != nil || len(parseErr.Cells()) != 1 ||
			!errors.Is(parseErr.Cells()[0], ErrDecrementWithoutBase) || parseErr.Cells()[0].Cell() != "9" {
			t.Fatalf("want ErrDecrementWithoutBase in row 9, got %v, %v", fi, err)
		}
		e.impCheckNothingWritten(t)
	})

	t.Run("below zero", func(t *testing.T) {
		e := newImpEnv()
		e.impMustImport(t, "общий", impReplace, row)
		fi, err := e.impImport("прирост", impIncrement, impRow(7, "Дисциплина", impFullTimeGroup, [2]int{0, 0}, models.RecordTypeLab, -40))
		if !errors.Is(err, ErrPlanBelowZero) || fi != nil {
			t.Fatalf("want ErrPlanBelowZero, got %v, %v", fi, err)
		}
		impCheckRecord(t, e.impRecordOf(t, "Дисциплина"), false, models.RecordTypeLab, 36)
		// справочники и импорт первого файла
		if len(e.f.fileImports.rows) != 1 || len(e.f.fakes.logSets.sets) != 2 {
			t.Fatalf("failed increment must not be written")
		}
	})
}

func TestValidateImportOptions(t *testing.T) {
	tests := []struct {
		name string
		opts models.ImportOptions
		ok   bool
	}{
		{"перезапись без галочек", models.NewImportOptions(models.ImportModeReplace, nil), true},
		{"перезапись с галочками", models.NewImportOptions(models.ImportModeReplace, []models.StudyForm{models.StudyFormFullTime, models.StudyFormPostgraduate}), true},
		{"доп. нагрузка", models.NewImportOptions(models.ImportModeIncrement, nil), true},
		{"доп. нагрузка с галочкой", models.NewImportOptions(models.ImportModeIncrement, []models.StudyForm{models.StudyFormPartTime}), false},
		{"неизвестный режим", models.NewImportOptions(models.ImportMode(42), nil), false},
		{"неизвестная форма", models.NewImportOptions(models.ImportModeReplace, []models.StudyForm{models.StudyForm(42)}), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateImportOptions(tt.opts)
			if tt.ok && err != nil {
				t.Errorf("want ok, got %v", err)
			}
			if !tt.ok && !errors.Is(err, models.ErrInvalidImportOptions) {
				t.Errorf("want ErrInvalidImportOptions, got %v", err)
			}
		})
	}
}
