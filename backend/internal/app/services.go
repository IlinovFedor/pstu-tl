// Package app сборка сервисов usecases на репозиториях PostgreSQL
package app

import (
	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
	httptransport "github.com/IlinovFedor/pstu-tl/internal/transport/http"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

// NewServices сервисы на репозиториях db. storage - байты файлов импорта, hasher - пароли
func NewServices(db *repository.DB, storage usecases.FileStorage, hasher usecases.PasswordHasher) httptransport.Services {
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
	logSets := usecases.NewLogSetService(db, repos.LogSets, usecases.LogStores{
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
		// экспорта и отчётов пока нет в схеме: логов у них нет
		FileExports: emptyStore[models.FileExportData]{},
		FileReports: emptyStore[models.FileReportData]{},
	})
	return httptransport.Services{
		Faculties:       usecases.NewFacultyService(db, repos.Faculties),
		Departments:     usecases.NewDepartmentService(db, departments),
		Buildings:       usecases.NewBuildingService(db, repos.Buildings),
		Classrooms:      usecases.NewClassroomService(db, repos.Classrooms),
		Specializations: usecases.NewSpecializationService(db, repos.Specializations),
		Disciplines:     usecases.NewDisciplineService(db, repos.Disciplines),
		Groups:          usecases.NewGroupService(db, repos.Groups),
		Users:           usecases.NewUserService(db, repos.Users, hasher),
		Years:           usecases.NewYearService(db, repos.Years),
		YearTeachers:    usecases.NewYearTeacherService(db, repos.YearTeachers, repos.Records),
		Records:         usecases.NewRecordService(db, repos.Records, repos.YearTeachers),
		Imports:         usecases.NewFileImportService(db, repos, logSets, storage, nil),
		LogSets:         logSets,
	}
}
