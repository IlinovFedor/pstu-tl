package repository_test

import (
	"context"
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

// Сквозные проверки сервисов usecases на настоящих репозиториях: ловят расхождения сервисов со схемой,
// которых не видно на фейках (FK, триггер лога, права)

// emptyStore LogStore домена без таблицы (file_export, file_report пока не в схеме): логов нет
type emptyStore[D any] struct{}

func (emptyStore[D]) GetLogsByLogSet(context.Context, uuid.UUID) ([]models.Log[D], error) {
	return nil, nil
}
func (emptyStore[D]) GetEntityLogs(context.Context, uuid.UUID) ([]models.LogEntry[D], error) {
	return nil, nil
}
func (emptyStore[D]) GetStates(context.Context, []uuid.UUID) (map[uuid.UUID]D, error) {
	return nil, nil
}
func (emptyStore[D]) SetStates(context.Context, map[uuid.UUID]D) error { return nil }

type plainHasher struct{}

func (plainHasher) Hash(password string) (string, error) { return "hash:" + password, nil }

type services struct {
	faculties   *usecases.FacultyService
	departments *usecases.DepartmentService
	years       *usecases.YearService
	users       *usecases.UserService
	staff       *usecases.YearTeacherService
	records     *usecases.RecordService
	logSets     *usecases.LogSetService
	imports     *usecases.FileImportService
}

// newServices parse - разбор шахматки для импорта (nil - chess.Parse), storage - хранилище его файлов
func newServices(db *repository.DB, parse usecases.ChessParser, storage usecases.FileStorage) services {
	repos := usecases.FileImportRepos{
		Years:           repository.NewYearRepository(db),
		Files:           repository.NewFileImportRepository(db),
		Faculties:       repository.NewFacultyRepository(db),
		Specializations: repository.NewSpecializationRepository(db),
		Disciplines:     repository.NewDisciplineRepository(db),
		Buildings:       repository.NewBuildingRepository(db),
		Classrooms:      repository.NewClassroomRepository(db),
		Groups:          repository.NewGroupRepository(db),
		Users:           repository.NewUserRepository(db),
		YearTeachers:    repository.NewYearTeacherRepository(db),
		Records:         repository.NewRecordsRepository(db),
		LogSets:         repository.NewLogSetRepository(db),
	}
	departments := repository.NewDepartmentRepository(db)
	stores := usecases.LogStores{
		Faculties:       repos.Faculties,
		Departments:     departments,
		Buildings:       repos.Buildings,
		Classrooms:      repos.Classrooms,
		Disciplines:     repos.Disciplines,
		Specializations: repos.Specializations,
		Groups:          repos.Groups,
		Years:           repos.Years,
		Users:           repos.Users,
		YearTeachers:    repos.YearTeachers,
		Records:         repos.Records,
		FileImports:     repos.Files,
		FileExports:     emptyStore[models.FileExportData]{},
		FileReports:     emptyStore[models.FileReportData]{},
	}
	logSets := usecases.NewLogSetService(db, repos.LogSets, stores)
	return services{
		faculties:   usecases.NewFacultyService(db, repos.Faculties),
		departments: usecases.NewDepartmentService(db, departments),
		years:       usecases.NewYearService(db, repos.Years),
		users:       usecases.NewUserService(db, repos.Users, plainHasher{}),
		staff:       usecases.NewYearTeacherService(db, repos.YearTeachers, repos.Records),
		records:     usecases.NewRecordService(db, repos.Records, repos.YearTeachers),
		logSets:     logSets,
		imports:     usecases.NewFileImportService(db, repos, logSets, storage, parse),
	}
}

func TestServicesCatalogRevert(t *testing.T) {
	db, _ := newDB(t)
	s := newServices(db, nil, nil)
	ctx := t.Context()

	f, err := s.faculties.CreateFaculty(ctx, "ЭТФ")
	mustNoErr(t, err)
	_, err = s.faculties.UpdateFaculty(ctx, f.ID(), "Электротехнический")
	mustNoErr(t, err)
	_, err = s.faculties.CreateFaculty(ctx, "этф")
	mustNoErr(t, err) // старое имя свободно после переименования

	feed, err := s.logSets.GetLogSets(ctx, nil)
	mustNoErr(t, err)
	if len(feed) != 3 || feed[1].Kind() != models.LogSetKindUpdate {
		t.Fatalf("feed = %+v", feed)
	}
	_, changes, err := s.logSets.GetLogSet(ctx, feed[1].ID())
	mustNoErr(t, err)
	if len(changes.Faculties) != 1 {
		t.Fatalf("changes = %+v", changes)
	}

	// откат переименования: старое имя уже занято новым факультетом
	_, err = s.logSets.Revert(ctx, feed[1].ID())
	wantErr(t, err, models.ErrDuplicateName)

	// откат создания второго факультета, потом переименования
	_, err = s.logSets.Revert(ctx, feed[0].ID())
	mustNoErr(t, err)
	_, err = s.logSets.Revert(ctx, feed[1].ID())
	wantErr(t, err, models.ErrDuplicateName) // удалённый тоже держит имя

	h, err := s.faculties.GetHistory(ctx, f.ID())
	mustNoErr(t, err)
	if len(h) != 2 {
		t.Fatalf("history = %d", len(h))
	}
}

func TestServicesYearAndUsers(t *testing.T) {
	db, _ := newDB(t)
	s := newServices(db, nil, nil)
	ctx := t.Context()

	year, err := s.years.CreateYear(ctx, 2026, 1, 2, 3, 4, 5)
	mustNoErr(t, err)
	_, err = s.years.UpdateYear(ctx, year.ID(), 10, 2, 3, 4, 5)
	mustNoErr(t, err)
	feed, err := s.logSets.GetLogSets(ctx, ptr(year.ID()))
	mustNoErr(t, err)
	if len(feed) != 1 || feed[0].ChangesCount() != 1 {
		t.Fatalf("year feed = %+v", feed)
	}

	user, err := s.users.CreateUser(ctx, "ivanov", "Иванов И. И.", "secret")
	mustNoErr(t, err)
	got, err := s.users.GetUser(ctx, user.ID())
	mustNoErr(t, err)
	if got.PasswordHash() != "hash:secret" {
		t.Fatalf("hash = %q", got.PasswordHash())
	}

	_, err = s.users.ChangePassword(ctx, user.ID(), "new")
	mustNoErr(t, err)
	issued, err := s.users.ResetPasswords(ctx, []uuid.UUID{user.ID()})
	mustNoErr(t, err)
	got, err = s.users.GetUser(ctx, user.ID())
	mustNoErr(t, err)
	if len(issued) != 1 || got.PasswordHash() != "hash:"+issued[0].Password {
		t.Fatalf("hash after reset = %q", got.PasswordHash())
	}

	h, err := s.users.GetHistory(ctx, user.ID())
	mustNoErr(t, err)
	if len(h) != 3 || h[1].Kind() != models.LogSetKindPasswordChange || h[2].Kind() != models.LogSetKindPasswordChange {
		t.Fatalf("history = %+v", h)
	}
	_, err = s.logSets.Revert(ctx, h[1].LogSet.ID())
	wantErr(t, err, models.ErrCannotRevert)

	_, err = s.users.CreateUser(ctx, "IVANOV", "Петров", "x")
	wantErr(t, err, models.ErrDuplicateLogin)
	_, err = s.users.CreateUser(ctx, "petrov", "иванов и. и.", "x")
	wantErr(t, err, models.ErrDuplicateName)
}

// состав года на настоящей схеме: значения по умолчанию из последнего года, второй раз в году, часы
// диспетчера, откат строки состава
func TestServicesYearStaff(t *testing.T) {
	db, _ := newDB(t)
	s := newServices(db, nil, nil)
	ctx := t.Context()
	y2025, err := s.years.CreateYear(ctx, 2025, 900, 1, 2, 3, 10)
	mustNoErr(t, err)
	y2023, err := s.years.CreateYear(ctx, 2023, 900, 1, 2, 3, 10)
	mustNoErr(t, err)
	y2026, err := s.years.CreateYear(ctx, 2026, 900, 1, 2, 3, 10)
	mustNoErr(t, err)
	user, err := s.users.CreateUser(ctx, "", "Иванов И. И.", "")
	mustNoErr(t, err)

	_, err = s.staff.CreateYearTeacher(ctx, y2025.ID(), user.ID(), ptr(models.JobAssociateProfessor), ptr(models.TeacherWage(0.75)))
	mustNoErr(t, err)
	_, err = s.staff.CreateYearTeacher(ctx, y2023.ID(), user.ID(), ptr(models.JobProfessor), ptr(models.TeacherWage(0.25)))
	mustNoErr(t, err)
	row, err := s.staff.CreateYearTeacher(ctx, y2026.ID(), user.ID(), nil, nil)
	mustNoErr(t, err)
	if row.Job() != models.JobAssociateProfessor || *row.Wage() != 0.75 {
		t.Fatalf("defaults from the latest year: %+v", row.Data())
	}
	_, err = s.staff.CreateYearTeacher(ctx, y2026.ID(), user.ID(), ptr(models.JobDean), nil)
	wantErr(t, err, models.ErrAlreadyInYear)
	_, err = s.staff.CreateYearTeacher(ctx, uuid.NewV7(), user.ID(), ptr(models.JobDean), nil)
	wantErr(t, err, models.ErrUnknownYear)
	_, err = s.staff.CreateYearTeacher(ctx, y2026.ID(), uuid.NewV7(), ptr(models.JobDean), nil)
	wantErr(t, err, models.ErrUnknownUser)

	// часы в году держат должность преподавателя, удаление строки - нет
	discipline, err := usecases.NewDisciplineService(db, repository.NewDisciplineRepository(db)).CreateDiscipline(ctx, "Физика")
	mustNoErr(t, err)
	d := models.NewRecordData(models.TermFirst, discipline.ID(), nil, models.SubgroupTypeBoth, 10, models.RecordTypeLecture, 10, nil)
	d.SetTeachers([]models.TeacherHours{models.NewTeacherHours(user.ID(), 10, false)})
	_, err = s.records.CreateRecord(ctx, y2026.ID(), d)
	mustNoErr(t, err)
	_, err = s.staff.UpdateYearTeacher(ctx, y2026.ID(), user.ID(), models.JobDispatcher, nil)
	wantErr(t, err, models.ErrTeacherHasHours)
	_, err = s.staff.UpdateYearTeacher(ctx, y2025.ID(), user.ID(), models.JobDispatcher, nil)
	mustNoErr(t, err)
	mustNoErr(t, s.staff.DeleteYearTeacher(ctx, y2026.ID(), user.ID()))
	_, err = s.records.CreateRecord(ctx, y2026.ID(), d)
	mustNoErr(t, err) // удалённый из состава года назначается: мягкая ошибка записи

	// откат удаления строки состава
	h, err := s.staff.GetHistory(ctx, y2026.ID(), user.ID())
	mustNoErr(t, err)
	if len(h) != 2 || *h[1].YearID() != y2026.ID() {
		t.Fatalf("history = %+v", h)
	}
	_, err = s.logSets.Revert(ctx, h[1].LogSet.ID())
	mustNoErr(t, err)
	got, err := s.staff.GetYearTeacher(ctx, y2026.ID(), user.ID())
	mustNoErr(t, err)
	if got.DeletedAt() != nil {
		t.Fatal("revert of delete must restore the row")
	}
	_, changes, err := s.logSets.GetLogSet(ctx, h[1].LogSet.ID())
	mustNoErr(t, err)
	if len(changes.YearTeachers) != 1 {
		t.Fatalf("changes = %+v", changes)
	}
}
