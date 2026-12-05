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
		Departments:     repository.NewDepartmentRepository(db),
		Disciplines:     repository.NewDisciplineRepository(db),
		Buildings:       repository.NewBuildingRepository(db),
		Classrooms:      repository.NewClassroomRepository(db),
		Groups:          repository.NewGroupRepository(db),
		Users:           repository.NewUserRepository(db),
		Records:         repository.NewRecordsRepository(db),
		LogSets:         repository.NewLogSetRepository(db),
	}
	stores := usecases.LogStores{
		Faculties:       repos.Faculties,
		Departments:     repos.Departments,
		Buildings:       repos.Buildings,
		Classrooms:      repos.Classrooms,
		Disciplines:     repos.Disciplines,
		Specializations: repos.Specializations,
		Groups:          repos.Groups,
		Years:           repos.Years,
		Users:           repos.Users,
		Records:         repos.Records,
		FileImports:     repos.Files,
		FileExports:     emptyStore[models.FileExportData]{},
		FileReports:     emptyStore[models.FileReportData]{},
	}
	logSets := usecases.NewLogSetService(db, repos.LogSets, stores)
	return services{
		faculties:   usecases.NewFacultyService(db, repos.Faculties),
		departments: usecases.NewDepartmentService(db, repos.Departments),
		years:       usecases.NewYearService(db, repos.Years),
		users:       usecases.NewUserService(db, repos.Users, repos.Departments, repos.Records, plainHasher{}),
		records: usecases.NewRecordService(db, repos.Years, repos.Records, repos.Users, usecases.RecordRefs{
			Disciplines: repos.Disciplines, Groups: repos.Groups, Classrooms: repos.Classrooms,
		}),
		logSets: logSets,
		imports: usecases.NewFileImportService(db, repos, logSets, storage, parse),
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

	dep, err := s.departments.CreateDepartment(ctx, "ИТАС")
	mustNoErr(t, err)
	user, err := s.users.CreateUser(ctx, models.NewUserData("ivanov", "Иванов И. И.", models.UserRoleProfessor,
		ptr(dep.ID()), ptr(models.WageFull), nil), "secret")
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

	_, err = s.users.CreateUser(ctx, models.NewUserData("IVANOV", "Петров", models.UserRoleProfessor,
		ptr(dep.ID()), ptr(models.WageFull), nil), "x")
	wantErr(t, err, models.ErrDuplicateLogin)
}
