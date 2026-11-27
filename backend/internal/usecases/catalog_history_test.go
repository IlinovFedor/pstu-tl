package usecases

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// catEnv сервисы справочников и годов поверх общих фейков
type catEnv struct {
	f               *fakes
	ctx             context.Context
	history         *HistoryService
	faculties       *FacultyService
	departments     *DepartmentService
	disciplines     *DisciplineService
	specializations *SpecializationService
	teachers        *TeacherService
	groups          *GroupService
	years           *YearService
}

func newCatEnv() *catEnv {
	return newCatEnvOn(newFakes())
}

// newCatEnvOn сервисы справочников поверх общих фейков f
func newCatEnvOn(f *fakes) *catEnv {
	return &catEnv{
		f:               f,
		ctx:             context.Background(),
		history:         f.historyService(),
		faculties:       NewFacultyService(f.tx, f.locks, f.operations, f.faculties),
		departments:     NewDepartmentService(f.tx, f.locks, f.operations, f.departments),
		disciplines:     NewDisciplineService(f.tx, f.locks, f.operations, f.disciplines),
		specializations: NewSpecializationService(f.tx, f.locks, f.operations, f.specializations),
		teachers:        NewTeacherService(f.tx, f.locks, f.operations, f.teachers),
		groups:          NewGroupService(f.tx, f.locks, f.operations, f.groups),
		years:           NewYearService(f.tx, f.locks, f.operations, f.years),
	}
}

// lastOp последняя операция (id v7 задают порядок)
func (e *catEnv) lastOp(t *testing.T) models.Operation {
	t.Helper()
	var last *models.Operation
	for _, op := range e.f.operations.operations {
		if last == nil || op.Id().Compare(last.Id()) > 0 {
			last = &op
		}
	}
	if last == nil {
		t.Fatal("no operations")
	}
	return *last
}

func deletedMark(deletedAt *time.Time) string {
	if deletedAt != nil {
		return " deleted"
	}
	return ""
}

// catCase домен для сценария: create и update меняют одну сущность, view её состояние
type catCase struct {
	name   string
	create func(t *testing.T)
	update func(t *testing.T)
	view   func(t *testing.T) string
	// opYear год операций сущности (после create); nil у справочников
	opYear *uuid.UUID
}

func catCases(e *catEnv) []catCase {
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var faculty, department, discipline, specialization, teacher, student, postgraduate, year uuid.UUID
	const yearNumber = 2031
	return []catCase{
		{
			name: "faculty",
			create: func(t *testing.T) {
				v, err := e.faculties.CreateFaculty(e.ctx, "ЭТФ")
				must(t, err)
				faculty = v.Id()
			},
			update: func(t *testing.T) { _, err := e.faculties.UpdateFaculty(e.ctx, faculty, "ГНФ"); must(t, err) },
			view: func(t *testing.T) string {
				v, err := e.faculties.GetFaculty(e.ctx, faculty)
				must(t, err)
				return v.Name() + deletedMark(v.DeletedAt())
			},
		},
		{
			name: "department",
			create: func(t *testing.T) {
				v, err := e.departments.CreateDepartment(e.ctx, "ИТАС")
				must(t, err)
				department = v.Id()
			},
			update: func(t *testing.T) { _, err := e.departments.UpdateDepartment(e.ctx, department, "АТ"); must(t, err) },
			view: func(t *testing.T) string {
				v, err := e.departments.GetDepartment(e.ctx, department)
				must(t, err)
				return v.Name() + deletedMark(v.DeletedAt())
			},
		},
		{
			name: "discipline",
			create: func(t *testing.T) {
				v, err := e.disciplines.CreateDiscipline(e.ctx, "Физика")
				must(t, err)
				discipline = v.Id()
			},
			update: func(t *testing.T) {
				_, err := e.disciplines.UpdateDiscipline(e.ctx, discipline, "Химия")
				must(t, err)
			},
			view: func(t *testing.T) string {
				v, err := e.disciplines.GetDiscipline(e.ctx, discipline)
				must(t, err)
				return v.Name() + deletedMark(v.DeletedAt())
			},
		},
		{
			name: "specialization",
			create: func(t *testing.T) {
				v, err := e.specializations.CreateSpecialization(e.ctx, "РИС")
				must(t, err)
				specialization = v.Id()
			},
			update: func(t *testing.T) {
				_, err := e.specializations.UpdateSpecialization(e.ctx, specialization, "АСУ")
				must(t, err)
			},
			view: func(t *testing.T) string {
				v, err := e.specializations.GetSpecialization(e.ctx, specialization)
				must(t, err)
				return v.Name() + deletedMark(v.DeletedAt())
			},
		},
		{
			name: "teacher",
			create: func(t *testing.T) {
				v, err := e.teachers.CreateTeacher(e.ctx, "Иванов", models.TeacherJobAssistant, models.WageFull)
				must(t, err)
				teacher = v.Id()
			},
			update: func(t *testing.T) {
				_, err := e.teachers.UpdateTeacher(e.ctx, teacher, "Петров", models.TeacherJobSeniorLecturer, models.WageHalf)
				must(t, err)
			},
			view: func(t *testing.T) string {
				v, err := e.teachers.GetTeacher(e.ctx, teacher)
				must(t, err)
				return fmt.Sprintf("%s %v %v%s", v.Name(), v.Job(), v.Wage(), deletedMark(v.DeletedAt()))
			},
		},
		{
			name: "student group",
			create: func(t *testing.T) {
				v, err := e.groups.CreateStudentGroup(e.ctx, uuid.NewV7(), uuid.NewV7(), 2021, 1, models.GroupTypeBachelor)
				must(t, err)
				student = v.Id()
			},
			update: func(t *testing.T) {
				g, err := e.groups.GetStudentGroup(e.ctx, student)
				must(t, err)
				_, err = e.groups.UpdateStudentGroup(e.ctx, student, g.FacultyID(), g.SpecializationID(), 2022, 2, models.GroupTypeMaster)
				must(t, err)
			},
			view: func(t *testing.T) string {
				g, err := e.groups.GetStudentGroup(e.ctx, student)
				must(t, err)
				return fmt.Sprintf("%v %v %d %d %v%s", g.FacultyID(), g.SpecializationID(), g.YearOfEnrollment(),
					g.SequenceNumber(), g.GroupType(), deletedMark(g.DeletedAt()))
			},
		},
		{
			name: "postgraduate group",
			create: func(t *testing.T) {
				v, err := e.groups.CreatePostgraduateGroup(e.ctx, uuid.NewV7(), uuid.NewV7(), "2.3.1", 2021)
				must(t, err)
				postgraduate = v.Id()
			},
			update: func(t *testing.T) {
				g, err := e.groups.GetPostgraduateGroup(e.ctx, postgraduate)
				must(t, err)
				_, err = e.groups.UpdatePostgraduateGroup(e.ctx, postgraduate, g.SpecializationID(), uuid.NewV7(), "2.3.5", 2022)
				must(t, err)
			},
			view: func(t *testing.T) string {
				g, err := e.groups.GetPostgraduateGroup(e.ctx, postgraduate)
				must(t, err)
				return fmt.Sprintf("%v %v %s %d%s", g.SpecializationID(), g.DepartmentID(), g.Snr(),
					g.YearOfEnrollment(), deletedMark(g.DeletedAt()))
			},
		},
		{
			name: "year",
			create: func(t *testing.T) {
				y, err := e.years.CreateYear(e.ctx, yearNumber, 900, 1, 2, 3, 10)
				must(t, err)
				year = y.Id()
			},
			update: func(t *testing.T) { _, err := e.years.UpdateYear(e.ctx, year, 850, 4, 5, 6, 20); must(t, err) },
			opYear: &year,
			view: func(t *testing.T) string {
				y, err := e.years.GetYear(e.ctx, year)
				must(t, err)
				return fmt.Sprintf("%d %d %d %d %d%s", y.WageNormalHours(), y.ExtHourlyWageTier1(), y.ExtHourlyWageTier2(),
					y.ExtHourlyWageTier3(), y.WageTolerance(), deletedMark(y.DeletedAt()))
			},
		},
	}
}

// Каждый домен: создание → правка → Revert правки → Revert отката (redo) → откат создания
// без force конфликтует со всеми поздними операциями, с force удаляет сущность
func TestCatalogs_RevertScenario(t *testing.T) {
	e := newCatEnv()
	for _, c := range catCases(e) {
		t.Run(c.name, func(t *testing.T) {
			c.create(t)
			createOp := e.lastOp(t)
			// у справочников операция без года, у года операция этого года
			opInYear := func(op models.Operation) bool {
				y := op.YearID()
				if c.opYear == nil {
					return y == nil
				}
				return y != nil && *y == *c.opYear
			}
			if !opInYear(createOp) || createOp.Kind() != models.OperationKindEdit || createOp.ActorName() != fakeActorName {
				t.Fatalf("catalog operation must be an edit in its scope: %+v", createOp)
			}
			created := c.view(t)
			c.update(t)
			updateOp := e.lastOp(t).Id()
			updated := c.view(t)
			if updated == created {
				t.Fatalf("update must change state %q", created)
			}

			undo, err := e.history.Revert(e.ctx, updateOp, false)
			crudNotNil(t, err)
			if got := c.view(t); got != created {
				t.Fatalf("revert of update: want %q, got %q", created, got)
			}
			if !opInYear(*undo) || *undo.RevertsOperationID() != updateOp {
				t.Fatalf("revert operation %+v", undo)
			}
			redo, err := e.history.Revert(e.ctx, undo.Id(), false)
			crudNotNil(t, err)
			if got := c.view(t); got != updated {
				t.Fatalf("revert of revert: want %q, got %q", updated, got)
			}

			_, err = e.history.Revert(e.ctx, createOp.Id(), false)
			wantConflict(t, err, updateOp, undo.Id(), redo.Id())
			if got := c.view(t); got != updated {
				t.Fatalf("refused revert must change nothing, got %q", got)
			}
			_, err = e.history.Revert(e.ctx, createOp.Id(), true)
			crudNotNil(t, err)
			if got := c.view(t); got != updated+" deleted" {
				t.Fatalf("forced revert of creation must delete: got %q", got)
			}
		})
	}
}

// Удаление и восстановление через сервис тоже операции: их откат возвращает прежнее состояние.
// Удалять справочник с живыми ссылками можно (мягкая ошибка, ADR)
func TestCatalogs_DeleteRestoreRevert(t *testing.T) {
	e := newCatEnv()
	g, err := e.groups.CreatePostgraduateGroup(e.ctx, uuid.NewV7(), uuid.NewV7(), "снр", 2021)
	crudNotNil(t, err)
	crudNotNil(t, e.groups.DeleteGroup(e.ctx, g.Id()))
	deleteOp := e.lastOp(t).Id()
	if got, _ := e.groups.GetGroup(e.ctx, g.Id()); got.DeletedAt() == nil {
		t.Fatal("group must be deleted")
	}
	if list, _ := e.groups.GetGroups(e.ctx, false); len(list) != 0 {
		t.Fatal("deleted group must be hidden")
	}
	_, err = e.history.Revert(e.ctx, deleteOp, false)
	crudNotNil(t, err)
	got, _ := e.groups.GetGroup(e.ctx, g.Id())
	if pg, ok := got.(*models.PostgraduateGroup); !ok || pg.DeletedAt() != nil || pg.Snr() != "снр" {
		t.Fatalf("revert of delete must restore the group, got %+v", got)
	}

	d, err := e.departments.CreateDepartment(e.ctx, "Кафедра")
	crudNotNil(t, err)
	crudNotNil(t, e.departments.DeleteDepartment(e.ctx, d.Id()))
	crudNotNil(t, e.departments.RestoreDepartment(e.ctx, d.Id()))
	restoreOp := e.lastOp(t).Id()
	if list, _ := e.departments.GetDepartments(e.ctx, false); len(list) != 1 {
		t.Fatal("restored department must be listed")
	}
	_, err = e.history.Revert(e.ctx, restoreOp, false)
	crudNotNil(t, err)
	if list, _ := e.departments.GetDepartments(e.ctx, false); len(list) != 0 {
		t.Fatal("revert of restore must delete the department again")
	}
	if history, _ := e.f.departments.GetDepartmentActionsByIDs(e.ctx, []uuid.UUID{d.Id()}); len(history) != 4 {
		t.Fatalf("want 4 department actions, got %d", len(history))
	}
}

// Файлы экспорта и отчёта: состояние это deletedAt, операции с годом файла
func TestFileExportsReports_Revert(t *testing.T) {
	e := newCatEnv()
	yearID := uuid.NewV7()
	type fileCase struct {
		name    string
		insert  func(id uuid.UUID)
		apply   func(opID, id uuid.UUID, deletedAt *time.Time)
		deleted func(id uuid.UUID) bool
	}
	cases := []fileCase{
		{
			name: "export",
			insert: func(id uuid.UUID) {
				crudNotNil(t, e.f.exports.InsertFileExport(e.ctx, *models.NewFileExport(id, yearID, nil)))
			},
			apply: func(opID, id uuid.UUID, deletedAt *time.Time) {
				crudNotNil(t, e.f.exports.ApplyFileExportActions(e.ctx,
					[]*models.FileExportAction{models.NewFileExportAction(uuid.NewV7(), opID, id, nil, deletedAt)}))
			},
			deleted: func(id uuid.UUID) bool { f, _ := e.f.exports.GetFileExport(e.ctx, id); return f.DeletedAt() != nil },
		},
		{
			name: "report",
			insert: func(id uuid.UUID) {
				crudNotNil(t, e.f.reports.InsertFileReport(e.ctx, *models.NewFileReport(id, yearID, nil, uuid.NewV7())))
			},
			apply: func(opID, id uuid.UUID, deletedAt *time.Time) {
				crudNotNil(t, e.f.reports.ApplyFileReportActions(e.ctx,
					[]*models.FileReportAction{models.NewFileReportAction(uuid.NewV7(), opID, id, nil, deletedAt)}))
			},
			deleted: func(id uuid.UUID) bool { f, _ := e.f.reports.GetFileReport(e.ctx, id); return f.DeletedAt() != nil },
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			op := func() uuid.UUID {
				y := yearID
				saved, err := e.f.operations.InsertOperation(e.ctx, models.NewOperation(uuid.NewV7(), &y, "", models.OperationKindEdit, nil, nil))
				crudNotNil(t, err)
				return saved.Id()
			}
			id := uuid.NewV7()
			c.insert(id)
			createOp := op()
			c.apply(createOp, id, nil)
			deleteOp := op()
			c.apply(deleteOp, id, &fakeNow)

			undo, err := e.history.Revert(e.ctx, deleteOp, false)
			crudNotNil(t, err)
			if c.deleted(id) || *undo.YearID() != yearID {
				t.Fatalf("revert of delete must restore the file in year operation, got %+v", undo)
			}
			_, err = e.history.Revert(e.ctx, undo.Id(), false)
			crudNotNil(t, err)
			if !c.deleted(id) {
				t.Fatal("revert of revert must delete the file again")
			}
			_, err = e.history.Revert(e.ctx, createOp, false)
			wantConflict(t, err)
		})
	}
}

// Импорт пишет две операции: справочники (без года) и файл с записями. Удаление файла не трогает
// справочники, откат операции справочников не трогает файл и записи
func TestImportFile_CatalogsOperation(t *testing.T) {
	e := newImpEnv()
	fi := e.impMustImport(t, "общий", impReplace,
		impRow(1, "Дисциплина", impFullTimeGroup, [2]float64{20, 0}, models.RecordTypeLab, 36),
		impRow(2, "Научные исследования", impPostgradGroup, [2]float64{1, 0}, models.RecordTypeResearchWork, 50))
	catalogOp := e.impFileOp(t, fi.Id(), models.OperationKindImportCatalogs)
	importOp := e.impImportOp(t, fi.Id())

	op, _ := e.f.operations.GetOperation(e.ctx, catalogOp)
	if op.YearID() != nil || *op.FileID() != fi.Id() || catalogOp.Compare(importOp) > 0 {
		t.Fatalf("catalogs operation must have no year, have the file and precede the import: %+v", op)
	}
	// справочники только в операции справочников, файл и записи только в операции импорта
	if len(e.f.faculties.byOperations([]uuid.UUID{catalogOp})) != 1 || len(e.f.departments.byOperations([]uuid.UUID{catalogOp})) != 1 ||
		len(e.f.specializations.byOperations([]uuid.UUID{catalogOp})) != 2 || len(e.f.disciplines.byOperations([]uuid.UUID{catalogOp})) != 2 ||
		len(e.f.groups.filterActions(func(a models.GroupAction) bool { return a.OperationID() == catalogOp })) != 2 {
		t.Fatal("catalogs operation must create every catalog of the file")
	}
	if a, _ := e.f.records.GetRecordActionsByOperations(e.ctx, []uuid.UUID{catalogOp}); len(a) != 0 {
		t.Fatal("catalogs operation must not touch records")
	}
	if a, _ := e.f.files.GetFileImportActionsByOperations(e.ctx, []uuid.UUID{catalogOp}); len(a) != 0 {
		t.Fatal("catalogs operation must not touch the file")
	}
	if len(e.f.faculties.byOperations([]uuid.UUID{importOp})) != 0 || len(e.f.disciplines.byOperations([]uuid.UUID{importOp})) != 0 {
		t.Fatal("import operation must not touch catalogs")
	}

	allDeleted := func(want bool) {
		t.Helper()
		groups, _ := e.f.groups.GetGroups(e.ctx, true)
		faculties, _ := e.f.faculties.GetFaculties(e.ctx, true)
		disciplines, _ := e.f.disciplines.GetDisciplines(e.ctx, true)
		for _, g := range groups {
			if (g.DeletedAt() != nil) != want {
				t.Fatalf("group %v deleted must be %v", g.Id(), want)
			}
		}
		for _, f := range faculties {
			if (f.DeletedAt() != nil) != want {
				t.Fatalf("faculty %v deleted must be %v", f.Id(), want)
			}
		}
		for _, d := range disciplines {
			if (d.DeletedAt() != nil) != want {
				t.Fatalf("discipline %v deleted must be %v", d.Id(), want)
			}
		}
	}

	// откат справочников отдельно: файл и записи живы, ссылки на удалённые справочники разрешены
	undo, err := e.history.Revert(e.ctx, catalogOp, false)
	crudNotNil(t, err)
	allDeleted(true)
	if f, _ := e.f.files.GetFileImport(e.ctx, fi.Id()); f.DeletedAt() != nil {
		t.Fatal("revert of catalogs must keep the file")
	}
	impCheckRecord(t, e.impRecordOf(t, "Дисциплина"), false, models.RecordTypeLab, 36)
	_, err = e.history.Revert(e.ctx, undo.Id(), false)
	crudNotNil(t, err)
	allDeleted(false)

	// удаление файла не трогает справочники
	_, err = e.svc.DeleteFile(e.ctx, fi.Id(), true)
	crudNotNil(t, err)
	impCheckRecord(t, e.impRecordOf(t, "Дисциплина"), true, models.RecordTypeLab, 36)
	allDeleted(false)

	// повторный импорт тех же справочников: пустую операцию справочников импорт не пишет
	again := e.impMustImport(t, "снова", impReplace,
		impRow(1, "Дисциплина", impFullTimeGroup, [2]float64{20, 0}, models.RecordTypeLab, 36))
	ops, _ := e.f.operations.GetOperationsByFile(e.ctx, again.Id())
	if len(ops) != 1 || ops[0].Kind() != models.OperationKindImport {
		t.Fatalf("import without new catalogs must write only the import operation, got %+v", ops)
	}
}

// Импорт восстанавливает удалённый справочник с тем же ключом (тот же id) под операцией справочников
func TestImportFile_RestoresDeletedCatalogs(t *testing.T) {
	e := newImpEnv()
	first := e.impMustImport(t, "первый", impReplace,
		impRow(1, "Дисциплина", impFullTimeGroup, [2]float64{20, 0}, models.RecordTypeLab, 36))
	disciplines, _ := e.f.disciplines.GetDisciplines(e.ctx, false)
	if len(disciplines) != 1 {
		t.Fatalf("want one discipline, got %d", len(disciplines))
	}
	disc := disciplines[0]
	services := newCatEnvOn(e.f)
	crudNotNil(t, services.disciplines.DeleteDiscipline(e.ctx, disc.Id()))
	_, err := e.svc.DeleteFile(e.ctx, first.Id(), true)
	crudNotNil(t, err)

	second := e.impMustImport(t, "второй", impReplace,
		impRow(1, "Дисциплина", impFullTimeGroup, [2]float64{20, 0}, models.RecordTypeLab, 36))
	got, _ := e.f.disciplines.GetDiscipline(e.ctx, disc.Id())
	if got.DeletedAt() != nil {
		t.Fatal("import must restore the deleted discipline with the same id")
	}
	if all, _ := e.f.disciplines.GetDisciplines(e.ctx, true); len(all) != 1 {
		t.Fatalf("import must not create a second discipline, got %d", len(all))
	}
	catalogOp := e.impFileOp(t, second.Id(), models.OperationKindImportCatalogs)
	a := e.f.disciplines.byOperations([]uuid.UUID{catalogOp})
	if len(a) != 1 || a[0].DisciplineID() != disc.Id() {
		t.Fatalf("catalogs operation must hold the restore action, got %+v", a)
	}
	if restored := a[0].NewDiscipline(); restored.DeletedAt() != nil {
		t.Fatal("restore action must clear deletedAt")
	}
}

// Повторное удаление и восстановление живого справочника: ErrBadRequest без операции, как у записей
func TestCatalogs_RepeatDeleteRestore(t *testing.T) {
	e := newCatEnv()
	fac, err := e.faculties.CreateFaculty(e.ctx, "Ф")
	crudNotNil(t, err)
	g, err := e.groups.CreateStudentGroup(e.ctx, fac.Id(), uuid.NewV7(), 2023, 1, models.GroupTypeBachelor)
	crudNotNil(t, err)
	y, err := e.years.CreateYear(e.ctx, 2030, 0, 0, 0, 0, 0)
	crudNotNil(t, err)
	before := len(e.f.operations.operations)

	steps := []struct {
		name string
		call func() error
	}{
		{"restore live faculty", func() error { return e.faculties.RestoreFaculty(e.ctx, fac.Id()) }},
		{"restore live group", func() error { return e.groups.RestoreGroup(e.ctx, g.Id()) }},
		{"restore live year", func() error { return e.years.RestoreYear(e.ctx, y.Id()) }},
	}
	for _, s := range steps {
		if err := s.call(); !errors.Is(err, models.ErrBadRequest) {
			t.Fatalf("%s: want ErrBadRequest, got %v", s.name, err)
		}
	}
	crudNotNil(t, e.faculties.DeleteFaculty(e.ctx, fac.Id()))
	crudNotNil(t, e.groups.DeleteGroup(e.ctx, g.Id()))
	crudNotNil(t, e.years.DeleteYear(e.ctx, y.Id()))
	before += 3
	steps = []struct {
		name string
		call func() error
	}{
		{"delete deleted faculty", func() error { return e.faculties.DeleteFaculty(e.ctx, fac.Id()) }},
		{"delete deleted group", func() error { return e.groups.DeleteGroup(e.ctx, g.Id()) }},
		{"delete deleted year", func() error { return e.years.DeleteYear(e.ctx, y.Id()) }},
	}
	for _, s := range steps {
		if err := s.call(); !errors.Is(err, models.ErrBadRequest) {
			t.Fatalf("%s: want ErrBadRequest, got %v", s.name, err)
		}
	}
	if len(e.f.operations.operations) != before {
		t.Fatal("rejected delete or restore must not write an operation")
	}
}

// Номер года уникален: второй год с тем же номером отклоняет репозиторий, операция не пишется
func TestYears_DuplicateName(t *testing.T) {
	e := newCatEnv()
	_, err := e.years.CreateYear(e.ctx, 2040, 0, 0, 0, 0, 0)
	crudNotNil(t, err)
	before := len(e.f.operations.operations)
	if _, err := e.years.CreateYear(e.ctx, 2040, 1, 1, 1, 1, 1); !errors.Is(err, models.ErrDuplicateYear) {
		t.Fatalf("want ErrDuplicateYear, got %v", err)
	}
	if len(e.f.operations.operations) != before {
		t.Fatal("rejected year must not write an operation")
	}
}
