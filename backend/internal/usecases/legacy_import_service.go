package usecases

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/legacy"
	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// LegacyImportRepos репозитории переноса данных старого приложения
type LegacyImportRepos struct {
	Years           YearRepository
	Faculties       FacultyRepository
	Departments     DepartmentRepository
	Specializations SpecializationRepository
	Disciplines     DisciplineRepository
	Groups          GroupRepository
	Users           UserRepository
	YearTeachers    YearTeacherRepository
	Records         RecordsRepository
}

// LegacyImportService разовый перенос итогового состояния старого приложения в пустую БД
type LegacyImportService struct {
	transactor Transactor
	repos      LegacyImportRepos
}

func NewLegacyImportService(transactor Transactor, repos LegacyImportRepos) *LegacyImportService {
	return &LegacyImportService{transactor: transactor, repos: repos}
}

// LegacyYearSummary итог переноса года
type LegacyYearSummary struct {
	Name     int
	Teachers int
	Records  int
	Skipped  int
}

// LegacySummary итог переноса: число созданных сущностей справочников и годы
type LegacySummary struct {
	Users           int
	Disciplines     int
	Faculties       int
	Departments     int
	Specializations int
	Groups          int
	Years           []LegacyYearSummary
}

// ErrNotEmpty в БД уже есть годы: перенос идёт только в пустую БД
var ErrNotEmpty = errors.New("database already has years")

// Import переносит data одной транзакцией от системного пользователя. Справочники, пользователи и годы -
// LogSet вида Create без года, состав и записи каждого года - LogSet вида Create этого года.
// Если в БД есть годы (удалённые тоже) - ErrNotEmpty
func (s *LegacyImportService) Import(ctx context.Context, data *legacy.Data) (*LegacySummary, error) {
	var summary *LegacySummary
	err := s.transactor.WithTx(ctx, func(ctx context.Context) error {
		years, err := s.repos.Years.GetYears(ctx, true)
		if err != nil {
			return fmt.Errorf("failed to get years: %w", err)
		}
		if len(years) > 0 {
			return ErrNotEmpty
		}
		var c legacyCatalogs
		if _, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, nil, func(ctx context.Context) error {
			c, err = s.createCatalogs(ctx, data)
			return err
		}); err != nil {
			return err
		}
		summary = &c.summary
		for i, y := range data.Years {
			yearID := c.years[i]
			if _, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, &yearID, func(ctx context.Context) error {
				return s.createYearContent(ctx, yearID, y, c)
			}); err != nil {
				return fmt.Errorf("year %d: %w", y.Name, err)
			}
			summary.Years = append(summary.Years, LegacyYearSummary{
				Name: y.Name, Teachers: len(y.Teachers), Records: len(y.Records), Skipped: y.Skipped,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return summary, nil
}

// legacyCatalogs id справочников по написанию в legacy.Data
type legacyCatalogs struct {
	disciplines map[string]uuid.UUID
	groups      map[legacy.Group]uuid.UUID
	users       map[string]uuid.UUID // по legacy.NameKey
	years       []uuid.UUID          // в порядке data.Years
	summary     LegacySummary
}

// createCatalogs справочники, пользователи и годы всех лет
func (s *LegacyImportService) createCatalogs(ctx context.Context, data *legacy.Data) (legacyCatalogs, error) {
	c := legacyCatalogs{users: map[string]uuid.UUID{}}
	var disciplines, faculties, departments, specializations []string
	var groups []legacy.Group
	seen := map[string]bool{}
	add := func(list *[]string, kind, name string) {
		if name != "" && !seen[kind+"\x00"+name] {
			seen[kind+"\x00"+name] = true
			*list = append(*list, name)
		}
	}
	seenGroups := map[legacy.Group]bool{}
	for _, y := range data.Years {
		for _, r := range y.Records {
			add(&disciplines, "discipline", r.Discipline)
			for _, g := range r.Groups {
				add(&faculties, "faculty", g.Faculty)
				add(&departments, "department", g.Department)
				add(&specializations, "specialization", g.Specialization)
				if !seenGroups[g] {
					seenGroups[g] = true
					groups = append(groups, g)
				}
			}
		}
	}

	var err error
	if c.disciplines, err = upsertNamed(ctx, disciplines, s.repos.Disciplines.UpsertDisciplines,
		func(name string) *models.Discipline {
			return models.NewDiscipline(uuid.NewV7(), models.NewDisciplineData(name, nil))
		}); err != nil {
		return c, fmt.Errorf("failed to upsert disciplines: %w", err)
	}
	facultyIDs, err := upsertNamed(ctx, faculties, s.repos.Faculties.UpsertFaculties,
		func(name string) *models.Faculty {
			return models.NewFaculty(uuid.NewV7(), models.NewFacultyData(name, nil))
		})
	if err != nil {
		return c, fmt.Errorf("failed to upsert faculties: %w", err)
	}
	departmentIDs, err := upsertNamed(ctx, departments, s.repos.Departments.UpsertDepartments,
		func(name string) *models.Department {
			return models.NewDepartment(uuid.NewV7(), models.NewDepartmentData(name, nil))
		})
	if err != nil {
		return c, fmt.Errorf("failed to upsert departments: %w", err)
	}
	specializationIDs, err := upsertNamed(ctx, specializations, s.repos.Specializations.UpsertSpecializations,
		func(name string) *models.Specialization {
			return models.NewSpecialization(uuid.NewV7(), models.NewSpecializationData(name, nil))
		})
	if err != nil {
		return c, fmt.Errorf("failed to upsert specializations: %w", err)
	}
	if c.groups, err = s.upsertGroups(ctx, groups, facultyIDs, departmentIDs, specializationIDs); err != nil {
		return c, err
	}
	if err := s.upsertUsers(ctx, data, c.users); err != nil {
		return c, err
	}
	for _, y := range data.Years {
		id := uuid.NewV7()
		p := y.Params
		year := models.NewYear(id, models.NewYearData(y.Name, p.WageNormalHours, p.ExtHourlyWageTier1,
			p.ExtHourlyWageTier2, p.ExtHourlyWageTier3, p.WageTolerance, nil))
		if err := s.repos.Years.InsertYear(ctx, year); err != nil {
			return c, fmt.Errorf("failed to insert year %d: %w", y.Name, err)
		}
		c.years = append(c.years, id)
	}
	c.summary = LegacySummary{
		Users: len(c.users), Disciplines: uniqueIDs(c.disciplines), Faculties: uniqueIDs(facultyIDs),
		Departments: uniqueIDs(departmentIDs), Specializations: uniqueIDs(specializationIDs), Groups: uniqueIDs(c.groups),
	}
	return c, nil
}

func uniqueIDs[K comparable](m map[K]uuid.UUID) int {
	set := map[uuid.UUID]bool{}
	for _, id := range m {
		set[id] = true
	}
	return len(set)
}

func (s *LegacyImportService) upsertGroups(ctx context.Context, groups []legacy.Group,
	faculties, departments, specializations map[string]uuid.UUID,
) (map[legacy.Group]uuid.UUID, error) {
	batch := make([]*models.Group, 0, len(groups))
	for _, g := range groups {
		var data models.GroupData
		if g.GroupType == models.GroupTypePostgraduate {
			data = models.NewPostgraduateGroupData(specializations[g.Specialization], g.YearOfEnrollment,
				models.NewPostgraduateGroupFields(departments[g.Department], g.SNR), nil)
		} else {
			var err error
			data, err = models.NewStudentGroupData(specializations[g.Specialization], g.YearOfEnrollment, g.GroupType,
				models.NewStudentGroupFields(faculties[g.Faculty], g.SequenceNumber), nil)
			if err != nil {
				return nil, err
			}
		}
		batch = append(batch, models.NewGroup(uuid.NewV7(), data))
	}
	res := make(map[legacy.Group]uuid.UUID, len(groups))
	if len(batch) == 0 {
		return res, nil
	}
	upserted, err := s.repos.Groups.UpsertGroups(ctx, batch)
	if upserted, err = upsertResults(upserted, err, len(batch)); err != nil {
		return nil, fmt.Errorf("failed to upsert groups: %w", err)
	}
	for i, g := range groups {
		res[g] = upserted[i].ID()
	}
	return res, nil
}

// upsertUsers пользователи по имени: одно имя (legacy.NameKey) во всех годах - один человек, написание из
// последнего года. Login - свободный от имени, как при создании пользователя без login
func (s *LegacyImportService) upsertUsers(ctx context.Context, data *legacy.Data, ids map[string]uuid.UUID) error {
	spelling := map[string]string{}
	var keys []string
	for i := len(data.Years) - 1; i >= 0; i-- {
		for _, t := range data.Years[i].Teachers {
			key := legacy.NameKey(t.Name)
			if _, ok := spelling[key]; !ok {
				spelling[key] = t.Name
				keys = append(keys, key)
			}
		}
	}
	if len(keys) == 0 {
		return nil
	}
	names := make([]string, 0, len(keys))
	for _, k := range keys {
		names = append(names, spelling[k])
	}
	logins, err := pickLogins(ctx, s.repos.Users, names)
	if err != nil {
		return fmt.Errorf("failed to pick logins: %w", err)
	}
	batch := make([]*models.User, 0, len(names))
	for i, name := range names {
		batch = append(batch, models.NewUser(uuid.NewV7(), models.NewUserData(logins[i], name, models.UserRoleUser, nil), ""))
	}
	upserted, err := s.repos.Users.UpsertUsersByName(ctx, batch)
	if upserted, err = upsertResults(upserted, err, len(batch)); err != nil {
		return fmt.Errorf("failed to upsert users: %w", err)
	}
	for i, k := range keys {
		if upserted[i].Role().IsService() {
			return fmt.Errorf("teacher %q matches a service user", names[i])
		}
		ids[k] = upserted[i].ID()
	}
	return nil
}

// createYearContent состав и записи года
func (s *LegacyImportService) createYearContent(ctx context.Context, yearID uuid.UUID, y legacy.Year, c legacyCatalogs) error {
	staff := make([]*models.YearTeacher, 0, len(y.Teachers))
	for _, t := range y.Teachers {
		wage := t.Wage
		data := models.NewYearTeacherData(yearID, c.users[legacy.NameKey(t.Name)], t.Job, &wage, nil)
		if err := data.Validate(); err != nil {
			return fmt.Errorf("teacher %q: %w", t.Name, err)
		}
		staff = append(staff, models.NewYearTeacher(uuid.NewV7(), data))
	}
	if err := s.repos.YearTeachers.InsertYearTeachers(ctx, staff); err != nil {
		return fmt.Errorf("failed to insert year teachers: %w", err)
	}
	records := make([]*models.Record, 0, len(y.Records))
	for _, r := range y.Records {
		groups := make([]uuid.UUID, 0, len(r.Groups))
		for _, g := range r.Groups {
			groups = append(groups, c.groups[g])
		}
		data := models.NewRecordData(r.Term, c.disciplines[r.Discipline], groups, r.Subgroup, r.Students,
			r.RecordType, r.Hours, nil)
		teachers := make([]models.TeacherHours, 0, len(r.Teachers))
		for _, t := range r.Teachers {
			teachers = append(teachers, models.NewTeacherHours(c.users[legacy.NameKey(t.Teacher)], t.Hours, t.IsExtra))
		}
		data.SetTeachers(teachers)
		records = append(records, models.NewRecord(uuid.NewV7(), yearID, data))
	}
	if len(records) > 0 {
		if err := s.repos.Records.InsertRecords(ctx, records); err != nil {
			return fmt.Errorf("failed to insert records: %w", err)
		}
	}
	return nil
}
