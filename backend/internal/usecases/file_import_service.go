package usecases

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/chess"
	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// ChessParser разбор шахматки; в работе chess.Parse
type ChessParser func(data []byte, opts chess.Options) (*chess.File, error)

// FileImportRepos репозитории импорта шахматки
type FileImportRepos struct {
	Years           YearRepository
	Files           FileImportRepository
	Faculties       FacultyRepository
	Specializations SpecializationRepository
	Disciplines     DisciplineRepository
	Buildings       BuildingRepository
	Classrooms      ClassroomRepository
	Groups          GroupRepository
	Users           UserRepository
	YearTeachers    YearTeacherRepository
	Records         RecordsRepository
	LogSets         LogSetRepository
}

// FileImportService загрузка шахматки, удаление и восстановление файлов.
// Проверки и импорт идут в одной транзакции; пишущие транзакции сериализует Transactor
type FileImportService struct {
	transactor Transactor
	repos      FileImportRepos
	logSets    *LogSetService
	storage    FileStorage
	parse      ChessParser
}

// NewFileImportService parse nil - chess.Parse
func NewFileImportService(transactor Transactor, repos FileImportRepos, logSets *LogSetService, storage FileStorage, parse ChessParser) *FileImportService {
	if parse == nil {
		parse = chess.Parse
	}
	return &FileImportService{transactor: transactor, repos: repos, logSets: logSets, storage: storage, parse: parse}
}

// ImportFile загружает шахматку в год и возвращает файл и LogSet импорта. teacherHours - загрузить и
// распределение (часы преподавателей). При любой ошибке возвращает nil.
//
// Ошибки разбора и сопоставления - models.ErrInvalidFileData с *chess.ParseError в цепочке. В году уже есть
// живая шахматка - models.ErrDuplicateFileData, если у неё тот же план (хеш), иначе models.ErrLiveFileExists.
//
// Одна транзакция, две операции. Справочники (факультеты, специальности, дисциплины, корпуса, аудитории,
// группы) и пользователи преподавателей идут в LogSet вида Create без года; если ничего не создано и не
// восстановлено, этого LogSet нет. Состав года (upsertStaff), файл и записи идут в LogSet вида Import года:
// удаление файла откатывает их. Строки сводятся с записями года по ключу (matchRecords). Байты файла пишутся последним
// шагом перед COMMIT и удаляются, если транзакция не прошла
func (f *FileImportService) ImportFile(ctx context.Context, yearID uuid.UUID, data []byte, fileName string, teacherHours bool) (*models.FileImport, *models.LogSet, error) {
	if _, err := f.repos.Years.GetYear(ctx, yearID); err != nil {
		return nil, nil, err
	}
	file, err := f.parse(data, chess.Options{TeacherHours: teacherHours})
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", models.ErrInvalidFileData, err)
	}
	if len(file.Rows) == 0 {
		return nil, nil, fmt.Errorf("%w: no records found", models.ErrInvalidFileData)
	}

	fileImport := models.NewFileImport(uuid.NewV7(), yearID, models.NewFileImportData(fileName, file.Hash, teacherHours, nil))
	fileStored := false
	var logSet *models.LogSet
	err = f.transactor.WithTx(ctx, func(ctx context.Context) error {
		if err := f.ensureNoLiveFile(ctx, yearID, file.Hash); err != nil {
			return err
		}
		rows, users, err := f.resolveCatalogs(ctx, file)
		if err != nil {
			return err
		}
		logSet, err = inLogSet(ctx, f.transactor, models.LogSetKindImport, &yearID, func(ctx context.Context) error {
			if err := f.upsertStaff(ctx, yearID, file.Teachers, users); err != nil {
				return err
			}
			records, err := f.repos.Records.GetRecordsByYear(ctx, yearID, true)
			if err != nil {
				return fmt.Errorf("failed to get records: %w", err)
			}
			plan := matchRecords(rows, records, teacherHours)
			if err := f.repos.Files.InsertFileImport(ctx, fileImport); err != nil {
				return fmt.Errorf("failed to insert file import: %w", err)
			}
			if err := f.applyImportPlan(ctx, plan, yearID); err != nil {
				return err
			}
			fileStored = true // хранилище может оставить файл и при ошибке
			if err := f.storage.CreateFile(fileImport.ID(), data); err != nil {
				return fmt.Errorf("%w: %w", models.ErrCannotWriteFile, err)
			}
			return nil
		})
		return err
	})
	if err != nil {
		if fileStored {
			if errDelete := f.storage.DeleteFile(fileImport.ID()); errDelete != nil {
				err = errors.Join(err, errDelete)
			}
		}
		return nil, nil, err
	}
	return fileImport, logSet, nil
}

// ensureNoLiveFile в году одна живая шахматка: новую грузят после удаления старой
func (f *FileImportService) ensureNoLiveFile(ctx context.Context, yearID uuid.UUID, hash string) error {
	live, err := f.repos.Files.GetLiveFileImport(ctx, yearID)
	switch {
	case errors.Is(err, models.ErrFileNotFound):
		return nil
	case err != nil:
		return fmt.Errorf("failed to get live file import: %w", err)
	case live.Hash() == hash:
		return fmt.Errorf("%w: file %v", models.ErrDuplicateFileData, live.ID())
	default:
		return fmt.Errorf("%w: file %v", models.ErrLiveFileExists, live.ID())
	}
}

// resolveCatalogs upsert справочников и пользователей преподавателей файла в своём LogSet без года. Возвращает
// данные записей строк и пользователей преподавателей по имени в файле. Найденные сущности логов не пишут,
// поэтому LogSet, в котором ничего не создано и не восстановлено, WithLogSet откатывает, а id остаются верными
func (f *FileImportService) resolveCatalogs(ctx context.Context, file *chess.File) ([]models.RecordData, map[string]models.User, error) {
	var rows []models.RecordData
	var ids catalogIDs
	logSet := models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil)
	_, err := f.transactor.WithLogSet(ctx, logSet, func(ctx context.Context) error {
		var err error
		if ids, err = f.upsertCatalogs(ctx, file); err != nil {
			return err
		}
		rows = make([]models.RecordData, 0, len(file.Rows))
		for _, row := range file.Rows {
			rows = append(rows, ids.recordData(row))
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return rows, ids.teachers, nil
}

// classroomKey аудитория в файле: корпус и аудитория в написании КорпусMap
type classroomKey struct {
	building  string
	classroom string
}

// catalogIDs id справочников по их написанию в файле: строки ссылаются на справочники точным написанием
// (chess.File), а upsert возвращает сущность каждому входу
type catalogIDs struct {
	disciplines map[string]uuid.UUID
	classrooms  map[classroomKey]uuid.UUID
	groups      map[chess.Group]uuid.UUID
	teachers    map[string]models.User // по chess.Teacher.Name
}

// recordData данные записи из строки файла; назначения только основные (часы есть, если их разбирали)
func (c catalogIDs) recordData(row chess.Row) models.RecordData {
	groups := make([]uuid.UUID, 0, len(row.Groups))
	for _, g := range row.Groups {
		groups = append(groups, c.groups[g])
	}
	d := models.NewRecordData(row.Term, c.disciplines[row.Discipline], groups, row.Subgroup, row.Students,
		row.RecordType, row.Hours, nil)
	d.SetStream(row.Stream)
	if row.Building != "" {
		id := c.classrooms[classroomKey{row.Building, row.Classroom}]
		d.SetClassroomID(&id)
	}
	d.SetRequirements(row.Requirements)
	d.SetComment(row.Comment)
	d.SetWeeklyHours(row.BeforeWeek1, row.BeforeWeek2, row.AfterWeek1, row.AfterWeek2)
	teachers := make([]models.TeacherHours, 0, len(row.Teachers))
	for _, t := range row.Teachers {
		teachers = append(teachers, models.NewTeacherHours(c.teachers[t.Teacher].ID(), t.Hours, false))
	}
	d.SetTeachers(teachers)
	return d
}

// upsertCatalogs сохраняет справочники файла пачками: сначала независимые, затем аудитории (корпус)
// и группы (факультет, специальность); пользователей преподавателей - по имени
func (f *FileImportService) upsertCatalogs(ctx context.Context, file *chess.File) (catalogIDs, error) {
	ids := catalogIDs{}
	faculties, err := upsertNamed(ctx, file.Faculties, f.repos.Faculties.UpsertFaculties,
		func(name string) *models.Faculty {
			return models.NewFaculty(uuid.NewV7(), models.NewFacultyData(name, nil))
		})
	if err != nil {
		return ids, fmt.Errorf("failed to upsert faculties: %w", err)
	}
	specializations, err := upsertNamed(ctx, file.Specializations, f.repos.Specializations.UpsertSpecializations,
		func(name string) *models.Specialization {
			return models.NewSpecialization(uuid.NewV7(), models.NewSpecializationData(name, nil))
		})
	if err != nil {
		return ids, fmt.Errorf("failed to upsert specializations: %w", err)
	}
	if ids.disciplines, err = upsertNamed(ctx, file.Disciplines, f.repos.Disciplines.UpsertDisciplines,
		func(name string) *models.Discipline {
			return models.NewDiscipline(uuid.NewV7(), models.NewDisciplineData(name, nil))
		}); err != nil {
		return ids, fmt.Errorf("failed to upsert disciplines: %w", err)
	}
	buildingNames := make([]string, 0, len(file.Buildings))
	for _, b := range file.Buildings {
		buildingNames = append(buildingNames, b.Name)
	}
	buildings, err := upsertNamed(ctx, buildingNames, f.repos.Buildings.UpsertBuildings,
		func(name string) *models.Building {
			return models.NewBuilding(uuid.NewV7(), models.NewBuildingData(name, nil))
		})
	if err != nil {
		return ids, fmt.Errorf("failed to upsert buildings: %w", err)
	}

	if ids.classrooms, err = f.upsertClassrooms(ctx, file.Buildings, buildings); err != nil {
		return ids, err
	}
	if ids.groups, err = f.upsertGroups(ctx, file.Groups, faculties, specializations); err != nil {
		return ids, err
	}
	if ids.teachers, err = f.upsertUsers(ctx, file.Teachers); err != nil {
		return ids, err
	}
	return ids, nil
}

// upsertNamed upsert справочника по именам и id каждого имени. Репозиторий отдаёт результаты в порядке входа
func upsertNamed[M interface{ ID() uuid.UUID }](
	ctx context.Context,
	names []string,
	upsert func(context.Context, []*M) ([]M, error),
	newModel func(name string) *M,
) (map[string]uuid.UUID, error) {
	res := make(map[string]uuid.UUID, len(names))
	if len(names) == 0 {
		return res, nil
	}
	batch := make([]*M, 0, len(names))
	for _, name := range names {
		batch = append(batch, newModel(name))
	}
	upserted, err := upsert(ctx, batch)
	if err != nil {
		return nil, err
	}
	if len(upserted) != len(names) {
		return nil, fmt.Errorf("repository returned %d items, expected %d", len(upserted), len(names))
	}
	for i, name := range names {
		res[name] = upserted[i].ID()
	}
	return res, nil
}

// upsertResults проверяет, что репозиторий вернул по результату на каждый вход
func upsertResults[M any](upserted []M, err error, want int) ([]M, error) {
	if err != nil {
		return nil, err
	}
	if len(upserted) != want {
		return nil, fmt.Errorf("repository returned %d items, expected %d", len(upserted), want)
	}
	return upserted, nil
}

func (f *FileImportService) upsertClassrooms(ctx context.Context, buildings []chess.Building, buildingIDs map[string]uuid.UUID) (map[classroomKey]uuid.UUID, error) {
	var keys []classroomKey
	var batch []*models.Classroom
	for _, b := range buildings {
		for _, c := range b.Classrooms {
			keys = append(keys, classroomKey{b.Name, c})
			batch = append(batch, models.NewClassroom(uuid.NewV7(), models.NewClassroomData(c, buildingIDs[b.Name], nil)))
		}
	}
	res := make(map[classroomKey]uuid.UUID, len(keys))
	if len(batch) == 0 {
		return res, nil
	}
	upserted, err := f.repos.Classrooms.UpsertClassrooms(ctx, batch)
	if upserted, err = upsertResults(upserted, err, len(batch)); err != nil {
		return nil, fmt.Errorf("failed to upsert classrooms: %w", err)
	}
	for i, k := range keys {
		res[k] = upserted[i].ID()
	}
	return res, nil
}

// upsertGroups группы файла одной пачкой. В шахматке только студенческие группы
func (f *FileImportService) upsertGroups(ctx context.Context, groups []chess.Group, faculties, specializations map[string]uuid.UUID) (map[chess.Group]uuid.UUID, error) {
	batch := make([]*models.Group, 0, len(groups))
	for _, g := range groups {
		data, err := models.NewStudentGroupData(specializations[g.Specialization], g.YearOfEnrollment, g.GroupType,
			models.NewStudentGroupFields(faculties[g.Faculty], g.SequenceNumber), nil)
		if err != nil {
			return nil, err
		}
		batch = append(batch, models.NewGroup(uuid.NewV7(), data))
	}
	res := make(map[chess.Group]uuid.UUID, len(groups))
	if len(batch) == 0 {
		return res, nil
	}
	upserted, err := f.repos.Groups.UpsertGroups(ctx, batch)
	if upserted, err = upsertResults(upserted, err, len(batch)); err != nil {
		return nil, fmt.Errorf("failed to upsert groups: %w", err)
	}
	for i, g := range groups {
		res[g] = upserted[i].ID()
	}
	return res, nil
}

// upsertUsers пользователи преподавателей файла по имени. Новые создаются с ролью user, свободным login
// и без пароля; найденные (любой роли, удалённые тоже) не меняются
func (f *FileImportService) upsertUsers(ctx context.Context, teachers []chess.Teacher) (map[string]models.User, error) {
	res := make(map[string]models.User, len(teachers))
	if len(teachers) == 0 {
		return res, nil
	}
	names := make([]string, 0, len(teachers))
	for _, t := range teachers {
		names = append(names, t.Name)
	}
	logins, err := pickLogins(ctx, f.repos.Users, names)
	if err != nil {
		return nil, fmt.Errorf("failed to pick logins: %w", err)
	}
	batch := make([]*models.User, 0, len(teachers))
	for i, t := range teachers {
		batch = append(batch, models.NewUser(uuid.NewV7(), models.NewUserData(logins[i], t.Name, models.UserRoleUser, nil), ""))
	}
	upserted, err := f.repos.Users.UpsertUsersByName(ctx, batch)
	if upserted, err = upsertResults(upserted, err, len(batch)); err != nil {
		return nil, fmt.Errorf("failed to upsert users: %w", err)
	}
	for i, t := range teachers {
		res[t.Name] = upserted[i]
	}
	return res, nil
}

// upsertStaff ставит преподавателей файла в состав года в текущем LogSet. Строка есть - должность из файла,
// удалённая восстанавливается, ставка остаётся (у бывшего диспетчера - ставка по умолчанию,
// models.YearTeacherDefaults); строки нет - создаётся с должностью из файла и ставкой по умолчанию.
// Неизменённые строки не пишутся
func (f *FileImportService) upsertStaff(ctx context.Context, yearID uuid.UUID, teachers []chess.Teacher, users map[string]models.User) error {
	if len(teachers) == 0 {
		return nil
	}
	staff, err := f.repos.YearTeachers.GetYearTeachers(ctx, yearID)
	if err != nil {
		return fmt.Errorf("failed to get year staff: %w", err)
	}
	byUser := make(map[uuid.UUID]models.YearTeacher, len(staff))
	for _, t := range staff {
		byUser[t.UserID()] = t
	}
	userIDs := make([]uuid.UUID, 0, len(teachers))
	for _, t := range teachers {
		userIDs = append(userIDs, users[t.Name].ID())
	}
	latest, err := f.repos.YearTeachers.GetLatestYearTeachers(ctx, userIDs, yearID)
	if err != nil {
		return fmt.Errorf("failed to get latest year teachers: %w", err)
	}
	defaultWage := func(userID uuid.UUID, job models.Job) (*models.TeacherWage, error) {
		var prev *models.YearTeacherData
		if l, ok := latest[userID]; ok {
			prev = &l
		}
		_, wage, err := models.YearTeacherDefaults(&job, nil, prev)
		return wage, err
	}

	var created []*models.YearTeacher
	changed := map[uuid.UUID]models.YearTeacherData{}
	seen := map[uuid.UUID]bool{} // варианты одного имени - один пользователь, должность из первого
	for i, t := range teachers {
		userID := userIDs[i]
		if seen[userID] {
			continue
		}
		seen[userID] = true
		row, ok := byUser[userID]
		if !ok {
			wage, err := defaultWage(userID, t.Job)
			if err != nil {
				return err
			}
			created = append(created, models.NewYearTeacher(uuid.NewV7(), models.NewYearTeacherData(yearID, userID, t.Job, wage, nil)))
			continue
		}
		next := row.Data()
		next.SetJob(t.Job)
		next.SetDeletedAt(nil)
		switch {
		case !t.Job.IsTeacher():
			next.SetWage(nil)
		case next.Wage() == nil:
			wage, err := defaultWage(userID, t.Job)
			if err != nil {
				return err
			}
			next.SetWage(wage)
		}
		if row.Job() != next.Job() || row.DeletedAt() != nil || (row.Wage() == nil) != (next.Wage() == nil) {
			changed[row.ID()] = next
		}
	}
	if err := f.repos.YearTeachers.InsertYearTeachers(ctx, created); err != nil {
		return fmt.Errorf("failed to insert year teachers: %w", err)
	}
	if err := f.repos.YearTeachers.SetStates(ctx, changed); err != nil {
		return fmt.Errorf("failed to set year teacher states: %w", err)
	}
	return nil
}

// applyImportPlan создаёт новые записи и меняет сведённые в текущем LogSet
func (f *FileImportService) applyImportPlan(ctx context.Context, plan importPlan, yearID uuid.UUID) error {
	if len(plan.create) > 0 {
		records := make([]*models.Record, 0, len(plan.create))
		for _, data := range plan.create {
			records = append(records, models.NewRecord(uuid.NewV7(), yearID, data))
		}
		if err := f.repos.Records.InsertRecords(ctx, records); err != nil {
			return fmt.Errorf("failed to insert records: %w", err)
		}
	}
	if len(plan.update) > 0 {
		if err := f.repos.Records.SetStates(ctx, plan.update); err != nil {
			return fmt.Errorf("failed to set record states: %w", err)
		}
	}
	return nil
}

// GetFiles файлы года; года нет - models.ErrUnknownYear
func (f *FileImportService) GetFiles(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.FileImport, error) {
	return f.repos.Files.GetFileImportsByYear(ctx, yearID, showDeleted)
}

// GetFile файл импорта; нет - models.ErrFileNotFound
func (f *FileImportService) GetFile(ctx context.Context, id uuid.UUID) (*models.FileImport, error) {
	return f.repos.Files.GetFileImport(ctx, id)
}

// GetFileData байты и имя файла
func (f *FileImportService) GetFileData(ctx context.Context, id uuid.UUID) ([]byte, string, error) {
	fileImport, err := f.repos.Files.GetFileImport(ctx, id)
	if err != nil {
		return nil, "", err
	}
	data, err := f.storage.GetFile(id)
	if err != nil {
		return nil, "", fmt.Errorf("cannot get file data: %w", err)
	}
	return data, fileImport.Name(), nil
}

// GetHistory история файла: импорт, удаления и восстановления; нет файла - models.ErrFileNotFound
func (f *FileImportService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.FileImportData], error) {
	return entityHistory(ctx, f.repos.Files, id, models.ErrFileNotFound)
}
