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
	Departments     DepartmentRepository
	Disciplines     DisciplineRepository
	Buildings       BuildingRepository
	Classrooms      ClassroomRepository
	Groups          GroupRepository
	Users           UserRepository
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
// Одна транзакция, две операции. Справочники (факультеты, специальности, кафедры, дисциплины, корпуса,
// аудитории, группы, преподаватели) идут в LogSet вида Create без года; если ничего не создано и не
// восстановлено, этого LogSet нет. Файл и записи идут в LogSet вида Import года: удаление файла откатывает
// только записи. Строки сводятся с записями года по ключу (matchRecords). Байты файла пишутся последним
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
		rows, err := f.resolveCatalogs(ctx, file, teacherHours)
		if err != nil {
			return err
		}
		logSet, err = inLogSet(ctx, f.transactor, models.LogSetKindImport, &yearID, func(ctx context.Context) error {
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

// resolveCatalogs upsert справочников файла в своём LogSet без года и данные записей строк. Найденные сущности
// логов не пишут, поэтому LogSet, в котором ничего не создано и не восстановлено, WithLogSet откатывает,
// а id остаются верными
func (f *FileImportService) resolveCatalogs(ctx context.Context, file *chess.File, teacherHours bool) ([]models.RecordData, error) {
	var rows []models.RecordData
	logSet := models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil)
	_, err := f.transactor.WithLogSet(ctx, logSet, func(ctx context.Context) error {
		ids, err := f.upsertCatalogs(ctx, file)
		if err != nil {
			return err
		}
		if teacherHours {
			if err := ensureRowTeachers(file, ids); err != nil {
				return err
			}
		}
		rows = make([]models.RecordData, 0, len(file.Rows))
		for _, row := range file.Rows {
			rows = append(rows, ids.recordData(row, file.Department))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
}

// teacherKey преподаватель в файле: кафедра и имя в написании КафедраMap
type teacherKey struct {
	department string
	name       string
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
	teachers    map[teacherKey]models.User
}

// recordData данные записи из строки файла; назначения только основные (часы есть, если их разбирали)
func (c catalogIDs) recordData(row chess.Row, department string) models.RecordData {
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
		teachers = append(teachers, models.NewTeacherHours(c.teachers[teacherKey{department, t.Teacher}].ID(), t.Hours, false))
	}
	d.SetTeachers(teachers)
	return d
}

// ensureRowTeachers часы в строках только у преподавателей: upsert мог найти по (кафедра, имя) пользователя
// с другой ролью. Без часов такой пользователь не мешает
func ensureRowTeachers(file *chess.File, ids catalogIDs) error {
	errs := chess.NewParseError(nil)
	for _, row := range file.Rows {
		for _, t := range row.Teachers {
			if u := ids.teachers[teacherKey{file.Department, t.Teacher}]; !u.IsTeacher() {
				errs.AddErr(chess.NewCellError(models.ErrTeacherNotFound, row.Sheet, t.Cell, fmt.Sprint(t.Hours)))
			}
		}
	}
	if errs.HasErrors() {
		return fmt.Errorf("%w: %w", models.ErrInvalidFileData, errs)
	}
	return nil
}

// upsertCatalogs сохраняет справочники файла пачками: сначала независимые, затем аудитории (корпус),
// группы (факультет, специальность) и преподаватели (кафедра)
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
	departments, err := upsertNamed(ctx, file.Departments, f.repos.Departments.UpsertDepartments,
		func(name string) *models.Department {
			return models.NewDepartment(uuid.NewV7(), models.NewDepartmentData(name, nil))
		})
	if err != nil {
		return ids, fmt.Errorf("failed to upsert departments: %w", err)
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
	if ids.teachers, err = f.upsertTeachers(ctx, file.Teachers, departments); err != nil {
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

// upsertTeachers преподаватели КафедраMap всех кафедр. Новые создаются с должностью из файла, полной ставкой
// (ставки в шахматке нет), свободным login и без пароля; найденные не меняются
func (f *FileImportService) upsertTeachers(ctx context.Context, teachers []chess.Teacher, departments map[string]uuid.UUID) (map[teacherKey]models.User, error) {
	res := make(map[teacherKey]models.User, len(teachers))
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
	wage := models.WageFull
	batch := make([]*models.User, 0, len(teachers))
	for i, t := range teachers {
		department := departments[t.Department]
		batch = append(batch, models.NewUser(uuid.NewV7(),
			models.NewUserData(logins[i], t.Name, t.Job, &department, &wage, nil), ""))
	}
	upserted, err := f.repos.Users.UpsertTeachers(ctx, batch)
	if upserted, err = upsertResults(upserted, err, len(batch)); err != nil {
		return nil, fmt.Errorf("failed to upsert teachers: %w", err)
	}
	for i, t := range teachers {
		res[teacherKey{t.Department, t.Name}] = upserted[i]
	}
	return res, nil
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
	if _, err := f.repos.Years.GetYear(ctx, yearID); err != nil {
		return nil, err
	}
	return f.repos.Files.GetFileImportsByYear(ctx, yearID, showDeleted)
}

// GetFile файл id года yearID: года нет - models.ErrUnknownYear, файла в этом году нет - models.ErrFileNotFound.
// Остальные операции с файлом проверяют то же через него
func (f *FileImportService) GetFile(ctx context.Context, yearID, id uuid.UUID) (*models.FileImport, error) {
	if _, err := f.repos.Years.GetYear(ctx, yearID); err != nil {
		return nil, err
	}
	file, err := f.repos.Files.GetFileImport(ctx, id)
	if err != nil {
		return nil, err
	}
	if file.YearID() != yearID {
		return nil, fmt.Errorf("%w: file %v is not in year %v", models.ErrFileNotFound, id, yearID)
	}
	return file, nil
}

// GetFileData байты и имя файла
func (f *FileImportService) GetFileData(ctx context.Context, yearID, id uuid.UUID) ([]byte, string, error) {
	fileImport, err := f.GetFile(ctx, yearID, id)
	if err != nil {
		return nil, "", err
	}
	data, err := f.storage.GetFile(id)
	if err != nil {
		return nil, "", fmt.Errorf("cannot get file data: %w", err)
	}
	return data, fileImport.Name(), nil
}

// DeleteFile удаляет файл вместе с его изменениями записей: откатывает LogSet импорта. Созданные импортом
// записи помечаются удалёнными со своим распределением, сведённые возвращаются к состоянию до импорта.
// Справочники остаются
func (f *FileImportService) DeleteFile(ctx context.Context, yearID, id uuid.UUID) (*models.LogSet, error) {
	if _, err := f.GetFile(ctx, yearID, id); err != nil {
		return nil, err
	}
	return f.logSets.DeleteFile(ctx, id)
}

// RestoreFile восстанавливает файл: откатывает LogSet его последнего удаления. В году уже есть другая
// живая шахматка - models.ErrLiveFileExists
func (f *FileImportService) RestoreFile(ctx context.Context, yearID, id uuid.UUID) (*models.LogSet, error) {
	if _, err := f.GetFile(ctx, yearID, id); err != nil {
		return nil, err
	}
	return f.logSets.RestoreFile(ctx, id)
}

// GetHistory история файла: импорт, удаления и восстановления
func (f *FileImportService) GetHistory(ctx context.Context, yearID, id uuid.UUID) ([]models.LogEntry[models.FileImportData], error) {
	if _, err := f.GetFile(ctx, yearID, id); err != nil {
		return nil, err
	}
	return f.repos.Files.GetEntityLogs(ctx, id)
}
