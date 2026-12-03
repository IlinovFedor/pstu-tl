package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Transactor интерфейс для работы сервисов внутри одной SQL транзакции
type Transactor interface {
	WithTx(ctx context.Context, fn func(ctx context.Context) error) error
	// WithLogSet выполняет fn в транзакции одной операции. Вставляет logSet, ставит ему actorID текущего
	// пользователя из ctx и делает его текущим для триггеров (SET LOCAL app.log_set_id). Каждая запись
	// в таблицы состояния внутри fn получает Log этого LogSet; запись вне WithLogSet и повторная запись
	// одной сущности в одном LogSet - ошибка. Возвращает сохранённый LogSet.
	// Внутри WithTx работает в его транзакции через savepoint: ошибка fn откатывает только этот LogSet
	// и его записи, а следующий WithLogSet в той же транзакции делает текущим свой LogSet
	WithLogSet(ctx context.Context, logSet *models.LogSet, fn func(ctx context.Context) error) (*models.LogSet, error)
}

// LogStore общая часть репозиториев доменов с историей. D - Data домена. Логи пишут триггеры БД
type LogStore[D any] interface {
	// GetLogsByLogSet логи домена в одном LogSet
	GetLogsByLogSet(ctx context.Context, logSetID uuid.UUID) ([]models.Log[D], error)
	// GetEntityLogs история сущности по порядку LogSet
	GetEntityLogs(ctx context.Context, entityID uuid.UUID) ([]models.LogEntry[D], error)
	// GetStates текущее состояние сущностей, удалённых тоже. Несуществующих в результате нет
	GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]D, error)
	// SetStates заменяет состояние существующих сущностей
	SetStates(ctx context.Context, states map[uuid.UUID]D) error
}

// LogSetRepository интерфейс для чтения операций. Вставляет их Transactor.WithLogSet
type LogSetRepository interface {
	// GetLogSet возвращает models.ErrUnknownLogSet, если операции нет
	GetLogSet(ctx context.Context, id uuid.UUID) (*models.LogSet, error)
	// GetLogSetsByYear лента операций от новых к старым (по убыванию id) с числом логов каждой во всех
	// доменах; yearID nil - правки справочников
	GetLogSetsByYear(ctx context.Context, yearID *uuid.UUID) ([]models.LogSetFeedItem, error)
}

// CalculationRepository интерфейс для работы с калькуляциями по преподавателям
type CalculationRepository interface {
	GetCalculationsTier1(ctx context.Context, yearID uuid.UUID) (models.Calculation, error)
	GetCalculationsTier2(ctx context.Context, yearID uuid.UUID) (models.Calculation, error)
	GetCalculationsTier3(ctx context.Context, yearID uuid.UUID) (models.Calculation, error)

	GetCalculationsOverall(ctx context.Context, yearID uuid.UUID) (models.Calculation, error)
	GetCalculationsIncomplete(ctx context.Context, yearID uuid.UUID) (models.Calculation, error)

	GetCalculationsTeacher(ctx context.Context, yearID uuid.UUID, id uuid.UUID) (models.Calculation, error)
}

// DisciplineRepository интерфейс для работы с дисциплинами
type DisciplineRepository interface {
	LogStore[models.DisciplineData]
	InsertDiscipline(ctx context.Context, discipline *models.Discipline) error
	// UpsertDisciplines ищет дисциплины по имени, отсутствующие создаёт. Результаты в порядке входных данных. Лог пишется только
	// для созданных: найденные не перезаписываются (INSERT ... ON CONFLICT DO NOTHING), так что upsert без
	// новых сущностей логов не оставляет
	UpsertDisciplines(ctx context.Context, disciplines []*models.Discipline) ([]models.Discipline, error)
	// GetDiscipline возвращает models.ErrUnknownDiscipline, если дисциплины нет
	GetDiscipline(ctx context.Context, id uuid.UUID) (*models.Discipline, error)
	GetDisciplines(ctx context.Context, showDeleted bool) ([]models.Discipline, error)
	GetDisciplinesByIDs(ctx context.Context, ids []uuid.UUID, showDeleted bool) ([]models.Discipline, error)
	GetDisciplinesByYear(ctx context.Context, yearID uuid.UUID) ([]models.Discipline, error)
}

// SpecializationRepository интерфейс для работы со специальностями
type SpecializationRepository interface {
	LogStore[models.SpecializationData]
	InsertSpecialization(ctx context.Context, specialization *models.Specialization) error
	// UpsertSpecializations ищет специальности по имени, отсутствующие создаёт. Результаты в порядке входных данных. Лог пишется только
	// для созданных: найденные не перезаписываются (INSERT ... ON CONFLICT DO NOTHING), так что upsert без
	// новых сущностей логов не оставляет
	UpsertSpecializations(ctx context.Context, specializations []*models.Specialization) ([]models.Specialization, error)
	// GetSpecialization возвращает models.ErrUnknownSpecialization, если специальности нет
	GetSpecialization(ctx context.Context, id uuid.UUID) (*models.Specialization, error)
	GetSpecializations(ctx context.Context, showDeleted bool) ([]models.Specialization, error)
	GetSpecializationsByIDs(ctx context.Context, ids []uuid.UUID, showDeleted bool) ([]models.Specialization, error)
	GetSpecializationsByYear(ctx context.Context, yearID uuid.UUID) ([]models.Specialization, error)
}

// FacultyRepository интерфейс для работы с факультетами
type FacultyRepository interface {
	LogStore[models.FacultyData]
	InsertFaculty(ctx context.Context, faculty *models.Faculty) error
	// UpsertFaculties ищет факультеты по имени, отсутствующие создаёт. Результаты в порядке входных данных. Лог пишется только
	// для созданных: найденные не перезаписываются (INSERT ... ON CONFLICT DO NOTHING), так что upsert без
	// новых сущностей логов не оставляет
	UpsertFaculties(ctx context.Context, faculties []*models.Faculty) ([]models.Faculty, error)
	// GetFaculty возвращает models.ErrUnknownFaculty, если факультета нет
	GetFaculty(ctx context.Context, id uuid.UUID) (*models.Faculty, error)
	GetFaculties(ctx context.Context, showDeleted bool) ([]models.Faculty, error)
}

// DepartmentRepository интерфейс для работы с кафедрами (аспирантура)
type DepartmentRepository interface {
	LogStore[models.DepartmentData]
	InsertDepartment(ctx context.Context, department *models.Department) error
	// UpsertDepartments ищет кафедры по имени, отсутствующие создаёт. Результаты в порядке входных данных. Лог пишется только
	// для созданных: найденные не перезаписываются (INSERT ... ON CONFLICT DO NOTHING), так что upsert без
	// новых сущностей логов не оставляет
	UpsertDepartments(ctx context.Context, departments []*models.Department) ([]models.Department, error)
	// GetDepartment возвращает models.ErrUnknownDepartment, если кафедры нет
	GetDepartment(ctx context.Context, id uuid.UUID) (*models.Department, error)
	GetDepartments(ctx context.Context, showDeleted bool) ([]models.Department, error)
}

// BuildingRepository интерфейс для работы с корпусами
type BuildingRepository interface {
	LogStore[models.BuildingData]
	InsertBuilding(ctx context.Context, building *models.Building) error
	// UpsertBuildings ищет корпуса по имени, отсутствующие создаёт. Результаты в порядке входных данных. Лог пишется только
	// для созданных: найденные не перезаписываются (INSERT ... ON CONFLICT DO NOTHING), так что upsert без
	// новых сущностей логов не оставляет
	UpsertBuildings(ctx context.Context, buildings []*models.Building) ([]models.Building, error)
	// GetBuilding возвращает models.ErrUnknownBuilding, если корпуса нет; удалённые корпуса возвращаются
	GetBuilding(ctx context.Context, id uuid.UUID) (*models.Building, error)
	GetBuildings(ctx context.Context, showDeleted bool) ([]models.Building, error)
}

// ClassroomRepository интерфейс для работы с аудиториями
type ClassroomRepository interface {
	LogStore[models.ClassroomData]
	InsertClassroom(ctx context.Context, classroom *models.Classroom) error
	// UpsertClassrooms ищет аудитории по ключу (корпус, имя), отсутствующие создаёт. Результаты в порядке входных данных.
	// Лог пишется только для созданных: найденные не перезаписываются (INSERT ... ON CONFLICT DO NOTHING), так что upsert без
	// новых сущностей логов не оставляет
	UpsertClassrooms(ctx context.Context, classrooms []*models.Classroom) ([]models.Classroom, error)
	// GetClassroom возвращает models.ErrUnknownClassroom, если аудитории нет; удалённые аудитории возвращаются
	GetClassroom(ctx context.Context, id uuid.UUID) (*models.Classroom, error)
	GetClassrooms(ctx context.Context, showDeleted bool) ([]models.Classroom, error)
}

// GroupRepository интерфейс работы с группами студентов и аспирантов
type GroupRepository interface {
	LogStore[models.GroupData]
	InsertGroup(ctx context.Context, group *models.Group) error
	// UpsertGroups ищет группы по ключу, отсутствующие создаёт. Ключ студентов: (факультет, специальность,
	// год, номер, тип), аспирантов: (программа, кафедра, СНР, год набора). Результаты в порядке входных данных. Лог пишется только
	// для созданных: найденные не перезаписываются (INSERT ... ON CONFLICT DO NOTHING), так что upsert без
	// новых сущностей логов не оставляет
	UpsertGroups(ctx context.Context, groups []*models.Group) ([]models.Group, error)
	// GetGroup возвращает models.ErrUnknownGroup, если группы нет
	GetGroup(ctx context.Context, id uuid.UUID) (*models.Group, error)
	GetGroups(ctx context.Context, showDeleted bool) ([]models.Group, error)
	GetGroupsByIDs(ctx context.Context, ids []uuid.UUID, showDeleted bool) ([]models.Group, error)
}

// FileExportRepository интерфейс для работы с файлами экспорта
type FileExportRepository interface {
	LogStore[models.FileExportData]
	InsertFileExport(ctx context.Context, fileExport *models.FileExport) error
	GetFileExport(ctx context.Context, id uuid.UUID) (*models.FileExport, error)
	GetFileExportData(ctx context.Context, id uuid.UUID) ([]byte, error)
	GetFileExportsByYear(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.FileExport, error)
}

// FileImportRepository интерфейс для работы с файлами импорта
type FileImportRepository interface {
	LogStore[models.FileImportData]
	InsertFileImport(ctx context.Context, fileImport *models.FileImport) error
	// GetFileImport возвращает models.ErrFileNotFound, если файла нет
	GetFileImport(ctx context.Context, id uuid.UUID) (*models.FileImport, error)
	GetFileImportData(ctx context.Context, id uuid.UUID) ([]byte, error)
	// GetFileImportByHash ищет неудалённый файл импорта в учебном году по хешу разобранных строк.
	// Возвращает models.ErrFileNotFound, если файл не найден
	GetFileImportByHash(ctx context.Context, yearID uuid.UUID, hash string) (*models.FileImport, error)
	GetFileImportsByYear(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.FileImport, error)
}

// FileReportRepository интерфейс для работы с файлами индивидуальной нагрузки
type FileReportRepository interface {
	LogStore[models.FileReportData]
	InsertFileReport(ctx context.Context, fileReport *models.FileReport) error
	GetFileReport(ctx context.Context, id uuid.UUID) (*models.FileReport, error)
	GetFileReportData(ctx context.Context, id uuid.UUID) ([]byte, error)
	GetFileReportsByYear(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.FileReport, error)
	GetFileReportsDataByYear(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([][]byte, error)
}

// RecordsRepository интерфейс для работы с записями (строками РНК). Правки идут через SetStates.
//
// Ключ записи уникален в учебном году среди живых и удалённых записей. Ключ: семестр + дисциплина +
// набор пар группа/подгруппа (без учёта порядка и повторов) + тип + труд, см. models.RecordData.Key.
// Сервисы проверяют ключ до записи, а БД держит его unique-индексом как последнюю защиту: откат LogSet
// ставит prev без проверок и может вернуть записи ключ, который за это время заняла другая запись.
// Набор групп в обычный составной индекс не входит: нужна колонка-ключ групп в таблице записей
// (отсортированный массив или хеш пар), которую репозиторий заполняет при каждой записи состояния.
// Нарушение этого индекса InsertRecords и SetStates возвращают как models.ErrDuplicateRecordKey,
// и вся операция (в том числе откат) отклоняется
type RecordsRepository interface {
	LogStore[models.RecordData]
	GetRecordsByYear(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.Record, error)
	// GetRecord возвращает models.ErrUnknownRecord, если записи нет; удалённые записи возвращаются
	GetRecord(ctx context.Context, id uuid.UUID) (*models.Record, error)
	// InsertRecords вставляет новые записи. Занятый ключ: models.ErrDuplicateRecordKey
	InsertRecords(ctx context.Context, records []*models.Record) error
}

// DistributionRepository интерфейс для работы с распределением часов записей по преподавателям.
// Пишут только люди; импорт и удаление файла распределение не трогают. SetStates создаёт
// распределение, если его ещё нет (лог с prev = nil). Записи должны существовать
type DistributionRepository interface {
	LogStore[models.DistributionData]
	// GetDistribution возвращает пустое распределение, если у записи его ещё нет
	GetDistribution(ctx context.Context, recordID uuid.UUID) (*models.Distribution, error)
	// GetDistributionsByYear распределения записей года, в том числе удалённых записей
	GetDistributionsByYear(ctx context.Context, yearID uuid.UUID) ([]models.Distribution, error)
}

// TeacherRepository интерфейс для работы с преподавателями
type TeacherRepository interface {
	LogStore[models.TeacherData]
	InsertTeacher(ctx context.Context, teacher *models.Teacher) error
	// GetTeacher возвращает models.ErrTeacherNotFound, если преподавателя нет
	GetTeacher(ctx context.Context, id uuid.UUID) (*models.Teacher, error)
	GetTeachers(ctx context.Context, showDeleted bool) ([]models.Teacher, error)
	GetTeachersByIDs(ctx context.Context, ids []uuid.UUID, showDeleted bool) ([]models.Teacher, error)
	GetTeachersByYear(ctx context.Context, yearID uuid.UUID) ([]models.Teacher, error)
}

// YearRepository интерфейс для работы с учебными годами
type YearRepository interface {
	LogStore[models.YearData]
	InsertYear(ctx context.Context, year *models.Year) error
	// GetYear возвращает models.ErrUnknownYear, если года нет
	GetYear(ctx context.Context, id uuid.UUID) (*models.Year, error)
	GetYears(ctx context.Context, showDeleted bool) ([]models.Year, error)
}

// UserRepository интерфейс для работы с пользователями. Хеш пароля в лог не попадает
type UserRepository interface {
	LogStore[models.UserData]
	InsertUser(ctx context.Context, user *models.User) error
	// GetUser возвращает models.ErrUnknownUser, если пользователя нет
	GetUser(ctx context.Context, id uuid.UUID) (*models.User, error)
	GetUserByName(ctx context.Context, name string) (*models.User, error)
	GetUsers(ctx context.Context, showDeleted bool) ([]models.User, error)
	// ChangePassword меняет только хеш пароля: триггер не срабатывает, LogSet не нужен
	ChangePassword(ctx context.Context, id uuid.UUID, passwordHash string) error
}

type FileStorage interface {
	CreateFile(uuid uuid.UUID, data []byte) error
	GetFile(uuid uuid.UUID) ([]byte, error)
	DeleteFile(uuid uuid.UUID) error
}
