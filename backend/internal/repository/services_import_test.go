package repository_test

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/chess"
	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/storage"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

// Импорт шахматки на настоящих репозиториях. Разбор подменён: байты файла - ключ готового chess.File

const itas = "ИТАС"

func chessRow(discipline string, hours int, teachers ...chess.TeacherHours) chess.Row {
	return chess.Row{
		RowNum: 12, Sheet: "Осенний семестр", Term: models.TermFirst, Discipline: discipline,
		Groups: []chess.Group{
			{Faculty: "ЭТФ", Specialization: "РИС", YearOfEnrollment: 2021, SequenceNumber: 1, GroupType: models.GroupTypeBachelor},
			{Faculty: "ЭТФ", Specialization: "РИС", YearOfEnrollment: 2021, SequenceNumber: 2, GroupType: models.GroupTypeBachelor},
		},
		Subgroup: models.SubgroupTypeBoth, Students: 25, RecordType: models.RecordTypeLecture, Hours: hours,
		Teachers: teachers,
	}
}

// chessFile шахматка кафедры ИТАС со справочниками строк
func chessFile(hash string, rows ...chess.Row) *chess.File {
	f := &chess.File{
		Department:  itas,
		Departments: []string{itas, "АТП"},
		Buildings:   []chess.Building{{Name: "гл.", Classrooms: []string{"101", "102"}}},
		Teachers: []chess.Teacher{
			{Department: itas, Name: "Архипов А. В.", Job: models.UserRoleAssociateProfessor},
			{Department: itas, Name: "Сидоров С. С.", Job: models.UserRoleProfessor},
			{Department: "АТП", Name: "Архипов А. В.", Job: models.UserRoleAssistant},
		},
		Rows: rows,
		Hash: hash,
	}
	for _, r := range rows {
		if !slices.Contains(f.Disciplines, r.Discipline) {
			f.Disciplines = append(f.Disciplines, r.Discipline)
		}
		for _, g := range r.Groups {
			if !slices.Contains(f.Groups, g) {
				f.Groups = append(f.Groups, g)
			}
		}
	}
	f.Faculties, f.Specializations = []string{"ЭТФ"}, []string{"РИС"}
	return f
}

// fakeParse разбор по байтам файла; без TeacherHours часы преподавателей не отдаются, как в chess.Parse
func fakeParse(files map[string]*chess.File) usecases.ChessParser {
	return func(data []byte, opts chess.Options) (*chess.File, error) {
		f, ok := files[string(data)]
		if !ok {
			return nil, chess.ErrCannotOpen
		}
		res := *f
		res.Rows = slices.Clone(f.Rows)
		if !opts.TeacherHours {
			for i := range res.Rows {
				res.Rows[i].Teachers = nil
			}
		}
		return &res, nil
	}
}

func newImportServices(t *testing.T, files map[string]*chess.File) (services, *storage.LocalFS, uuid.UUID) {
	t.Helper()
	db, _ := newDB(t)
	fs, err := storage.NewLocalFS(t.TempDir())
	mustNoErr(t, err)
	s := newServices(db, fakeParse(files), fs)
	year, err := s.years.CreateYear(t.Context(), 2026, 900, 1, 2, 3, 10)
	mustNoErr(t, err)
	return s, fs, year.ID()
}

// recordsByHours записи года по часам, живые и удалённые
func recordsByHours(t *testing.T, s services, yearID uuid.UUID) map[int][]models.Record {
	t.Helper()
	records, err := s.records.GetRecords(t.Context(), yearID, true)
	mustNoErr(t, err)
	res := map[int][]models.Record{}
	for _, r := range records {
		res[r.Hours()] = append(res[r.Hours()], r)
	}
	return res
}

func teacherID(t *testing.T, s services, name string) uuid.UUID {
	t.Helper()
	users, err := s.users.GetUsers(t.Context(), usecases.UserFilter{TeachersOnly: true})
	mustNoErr(t, err)
	for _, u := range users {
		if u.Name() == name {
			return u.ID()
		}
	}
	t.Fatalf("no teacher %q", name)
	return uuid.Nil()
}

// Сценарий: план УМУ поменялся - шахматку удалили, загрузили новую, распределение сохранилось
func TestServicesImportReplacePlan(t *testing.T) {
	baseRow := chessRow("Базы данных", 20)
	baseRow.Building, baseRow.Classroom = "гл.", "101"
	fileA := chessFile("a", chessRow("Информатика", 10), chessRow("Информатика", 10), baseRow)
	newBase := baseRow
	newBase.Hours = 24
	fileB := chessFile("b", chessRow("Информатика", 12), chessRow("Информатика", 10), chessRow("Информатика", 10), newBase)
	s, fs, yearID := newImportServices(t, map[string]*chess.File{"a": fileA, "b": fileB})
	ctx := t.Context()

	a, importA, err := s.imports.ImportFile(ctx, yearID, []byte("a"), "Кафедра_ИТАС_Шахматка.xlsm", false)
	mustNoErr(t, err)
	if importA.Kind() != models.LogSetKindImport {
		t.Fatalf("log set = %+v", importA)
	}
	byHours := recordsByHours(t, s, yearID)
	if len(byHours[10]) != 2 || len(byHours[20]) != 1 || byHours[20][0].ClassroomID() == nil {
		t.Fatalf("records after import = %+v", byHours)
	}
	catalogFeed, err := s.logSets.GetLogSets(ctx, nil)
	mustNoErr(t, err)
	// первая - создание года: его LogSet без года
	if len(catalogFeed) != 2 || catalogFeed[0].LogSet.Kind() != models.LogSetKindCreate || catalogFeed[0].ChangesCount() < 10 {
		t.Fatalf("catalog feed = %+v", catalogFeed)
	}
	// преподаватели всех кафедр КафедраMap, включая однофамильцев другой кафедры
	users, err := s.users.GetUsers(ctx, usecases.UserFilter{TeachersOnly: true})
	mustNoErr(t, err)
	if len(users) != 3 {
		t.Fatalf("teachers = %+v", users)
	}

	// одна живая шахматка в году
	_, _, err = s.imports.ImportFile(ctx, yearID, []byte("a"), "копия.xlsm", true)
	wantErr(t, err, models.ErrDuplicateFileData)
	_, _, err = s.imports.ImportFile(ctx, yearID, []byte("b"), "новая.xlsm", false)
	wantErr(t, err, models.ErrLiveFileExists)

	// распределение: одна из двух одинаковых строк и базы данных
	arkhipov, sidorov := teacherID(t, s, "Архипов А. В."), teacherID(t, s, "Сидоров С. С.")
	distribute := func(r models.Record, teachers ...models.TeacherHours) {
		d := r.Data()
		d.SetTeachers(teachers)
		_, err := s.records.UpdateRecord(ctx, r.ID(), d)
		mustNoErr(t, err)
	}
	dup := byHours[10][1]
	distribute(dup, models.NewTeacherHours(arkhipov, 10, false), models.NewTeacherHours(sidorov, 2, true))
	distribute(byHours[20][0], models.NewTeacherHours(sidorov, 20, false))

	// удаление шахматки помечает созданные ею записи удалёнными с распределением
	_, err = s.imports.DeleteFile(ctx, yearID, a.ID())
	mustNoErr(t, err)
	live, err := s.records.GetRecords(ctx, yearID, false)
	mustNoErr(t, err)
	if len(live) != 0 {
		t.Fatalf("live records after delete = %+v", live)
	}

	// новая шахматка: новая строка с тем же ключом впереди не сдвигает старые
	b, _, err := s.imports.ImportFile(ctx, yearID, []byte("b"), "Кафедра_ИТАС_Шахматка.xlsm", false)
	mustNoErr(t, err)
	byHours = recordsByHours(t, s, yearID)
	if len(byHours[10]) != 2 || len(byHours[12]) != 1 || len(byHours[24]) != 1 || len(byHours[20]) != 0 {
		t.Fatalf("records after reimport = %+v", byHours)
	}
	for _, r := range append(byHours[10], byHours[24]...) {
		if r.DeletedAt() != nil {
			t.Fatalf("record not restored: %+v", r)
		}
	}
	gotDup, err := s.records.GetRecord(ctx, dup.ID())
	mustNoErr(t, err)
	if gotDup.DeletedAt() != nil || len(gotDup.Teachers()) != 2 {
		t.Fatalf("distributed duplicate = %+v", gotDup)
	}
	if r := byHours[24][0]; r.ID() != byHours[24][0].ID() || len(r.Teachers()) != 1 || r.Teachers()[0].TeacherID() != sidorov {
		t.Fatalf("base record = %+v", r)
	}

	// старую не восстановить, пока жива новая
	_, err = s.imports.RestoreFile(ctx, yearID, a.ID())
	wantErr(t, err, models.ErrLiveFileExists)

	data, name, err := s.imports.GetFileData(ctx, yearID, b.ID())
	mustNoErr(t, err)
	if string(data) != "b" || name != "Кафедра_ИТАС_Шахматка.xlsm" {
		t.Fatalf("file data = %q %q", data, name)
	}
	if _, _, err := s.imports.GetFileData(ctx, yearID, a.ID()); err != nil {
		t.Fatalf("deleted file bytes must stay: %v", err)
	}
	stored, err := fs.ListFiles()
	mustNoErr(t, err)
	if len(stored) != 2 {
		t.Fatalf("stored = %v", stored)
	}
}

// с часами преподавателей распределение приходит из файла; повтор того же плана после удаления можно
func TestServicesImportTeacherHours(t *testing.T) {
	plain := chessFile("a", chessRow("Информатика", 10, chess.TeacherHours{Teacher: "Архипов А. В.", Hours: 10, Cell: "R12"}))
	s, _, yearID := newImportServices(t, map[string]*chess.File{"a": plain})
	ctx := t.Context()

	first, _, err := s.imports.ImportFile(ctx, yearID, []byte("a"), "без часов.xlsm", false)
	mustNoErr(t, err)
	records, err := s.records.GetRecords(ctx, yearID, false)
	mustNoErr(t, err)
	if len(records) != 1 || len(records[0].Teachers()) != 0 {
		t.Fatalf("records = %+v", records)
	}
	_, err = s.imports.DeleteFile(ctx, yearID, first.ID())
	mustNoErr(t, err)

	second, _, err := s.imports.ImportFile(ctx, yearID, []byte("a"), "с часами.xlsm", true)
	mustNoErr(t, err)
	if !second.TeacherHours() {
		t.Fatalf("file = %+v", second)
	}
	got, err := s.records.GetRecord(ctx, records[0].ID())
	mustNoErr(t, err)
	if got.DeletedAt() != nil || len(got.Teachers()) != 1 || got.Teachers()[0].TeacherID() != teacherID(t, s, "Архипов А. В.") {
		t.Fatalf("record = %+v", got)
	}
	// справочники второго импорта уже были: их LogSet не пишется (создание года, первый импорт)
	catalogFeed, err := s.logSets.GetLogSets(ctx, nil)
	mustNoErr(t, err)
	if len(catalogFeed) != 2 {
		t.Fatalf("catalog feed = %+v", catalogFeed)
	}
}

// настоящие шахматки из test_data (не в git): УМУ без распределения, затем версия кафедры с часами
func TestServicesImportRealFiles(t *testing.T) {
	const dir = "../../../test_data/НАГРУЗКА_на_КАФЕДРЕ/Нагрузка_2023_2024/"
	umu, err := os.ReadFile(dir + "Данные_УМУ/Кафедра_ИТАС_Шахматка.xlsm")
	if errors.Is(err, fs.ErrNotExist) {
		t.Skip("no test_data")
	}
	mustNoErr(t, err)
	filled, err := os.ReadFile(dir + "От_Яруллина/08_06_23_Шахматка_и_Инд_Нагрузки/Кафедра_ИТАС_2023-06-08.xlsm")
	mustNoErr(t, err)
	db, _ := newDB(t)
	store, err := storage.NewLocalFS(t.TempDir())
	mustNoErr(t, err)
	s := newServices(db, nil, store)
	ctx := t.Context()
	year, err := s.years.CreateYear(ctx, 2023, 900, 1, 2, 3, 10)
	mustNoErr(t, err)

	first, _, err := s.imports.ImportFile(ctx, year.ID(), umu, "Кафедра_ИТАС_Шахматка.xlsm", false)
	mustNoErr(t, err)
	before, err := s.records.GetRecords(ctx, year.ID(), false)
	mustNoErr(t, err)
	_, err = s.imports.DeleteFile(ctx, year.ID(), first.ID())
	mustNoErr(t, err)
	_, _, err = s.imports.ImportFile(ctx, year.ID(), filled, "Кафедра_ИТАС_2023-06-08.xlsm", true)
	mustNoErr(t, err)
	after, err := s.records.GetRecords(ctx, year.ID(), true)
	mustNoErr(t, err)
	var live, distributed int
	for _, r := range after {
		if r.DeletedAt() == nil {
			live++
		}
		if len(r.Teachers()) > 0 {
			distributed++
		}
	}
	t.Logf("УМУ: %d записей; кафедра: %d живых из %d, с распределением %d", len(before), live, len(after), distributed)
	if live == 0 || distributed == 0 {
		t.Fatal("nothing imported")
	}
}

// часы на пользователе с той же парой (кафедра, имя), но не преподавателе - ошибка ячейки; без часов - не ошибка
func TestServicesImportNotTeacher(t *testing.T) {
	file := chessFile("a", chessRow("Информатика", 10, chess.TeacherHours{Teacher: "Архипов А. В.", Hours: 10, Cell: "R12"}))
	s, fs, yearID := newImportServices(t, map[string]*chess.File{"a": file})
	ctx := t.Context()
	dep, err := s.departments.CreateDepartment(ctx, itas)
	mustNoErr(t, err)
	_, err = s.users.CreateUser(ctx, models.NewUserData("arkhipov", "Архипов А. В.", models.UserRoleDispatcher,
		ptr(dep.ID()), nil, nil), "")
	mustNoErr(t, err)

	_, _, err = s.imports.ImportFile(ctx, yearID, []byte("a"), "шахматка.xlsm", true)
	wantErr(t, err, models.ErrInvalidFileData)
	var parseErr *chess.ParseError
	if !errors.As(err, &parseErr) || len(parseErr.Cells()) != 1 || parseErr.Cells()[0].Cell() != "R12" ||
		!errors.Is(parseErr.Cells()[0], models.ErrTeacherNotFound) {
		t.Fatalf("err = %v", err)
	}
	files, err := s.imports.GetFiles(ctx, yearID, true)
	mustNoErr(t, err)
	stored, errList := fs.ListFiles()
	mustNoErr(t, errList)
	if len(files) != 0 || len(stored) != 0 {
		t.Fatalf("files = %+v, stored = %v", files, stored)
	}

	_, _, err = s.imports.ImportFile(ctx, yearID, []byte("a"), "шахматка.xlsm", false)
	mustNoErr(t, err)
}

// failingStorage хранилище, которое не может записать файл
type failingStorage struct{ usecases.FileStorage }

func (failingStorage) CreateFile(uuid.UUID, []byte) error { return errors.New("disk full") }
func (failingStorage) DeleteFile(uuid.UUID) error         { return nil }

// ошибка записи файла откатывает и справочники, и записи
func TestServicesImportStorageFails(t *testing.T) {
	db, _ := newDB(t)
	s := newServices(db, fakeParse(map[string]*chess.File{"a": chessFile("a", chessRow("Информатика", 10))}), failingStorage{})
	ctx := t.Context()
	year, err := s.years.CreateYear(ctx, 2026, 900, 1, 2, 3, 10)
	mustNoErr(t, err)

	_, _, err = s.imports.ImportFile(ctx, year.ID(), []byte("a"), "шахматка.xlsm", false)
	wantErr(t, err, models.ErrCannotWriteFile)
	faculties, err := s.faculties.GetFaculties(ctx, true)
	mustNoErr(t, err)
	records, err := s.records.GetRecords(ctx, year.ID(), true)
	mustNoErr(t, err)
	if len(faculties) != 0 || len(records) != 0 {
		t.Fatalf("faculties = %+v, records = %+v", faculties, records)
	}

	_, _, err = s.imports.ImportFile(ctx, year.ID(), []byte("нет такого"), "мусор.xlsm", false)
	wantErr(t, err, models.ErrInvalidFileData)
}
