package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Transactor интерфейс для работы сервисов внутри одной SQL транзакции. Пишущие транзакции идут
// по одной: внешний WithTx или WithLogSet берёт глобальный мьютекс до BEGIN и отпускает после
// COMMIT/ROLLBACK, вложенный его не берёт. Поэтому проверка и запись внутри одной транзакции не гоняются
// с другими правками, а снимки в логе не расходятся. Работает при одном экземпляре сервиса
type Transactor interface {
	WithTx(ctx context.Context, fn func(ctx context.Context) error) error
	// WithLogSet выполняет fn в транзакции одной операции. Вставляет logSet, ставит ему actorID текущего
	// пользователя из ctx и делает его текущим для триггеров (SET LOCAL app.log_set_id). Каждая запись
	// в таблицы состояния внутри fn получает Log этого LogSet; запись вне WithLogSet - ошибка;
	// у сущности один Log на LogSet со снимками до и после него, сколько бы записей её ни меняли; снимки
	// снимаются в конце fn, внутри fn логи этого LogSet не закрыты. Возвращает сохранённый LogSet.
	// Внутри WithTx работает в его транзакции через savepoint: ошибка fn откатывает только этот LogSet
	// и его записи, а следующий WithLogSet в той же транзакции делает текущим свой LogSet. LogSet, который
	// ничего не изменил, откатывается, чтобы в ленте не было пустых операций: результат nil без ошибки
	WithLogSet(ctx context.Context, logSet *models.LogSet, fn func(ctx context.Context) error) (*models.LogSet, error)
}

// LogStore общая часть репозиториев доменов с историей. D - Data домена. Логи пишут триггеры БД.
// Запись со ссылкой на сущность, которой нет (удалённая есть), возвращает models.ErrUnknown* этой
// сущности: ссылки проверяют внешние ключи БД, сервисы их заранее не проверяют. Так же LogSet года, которого
// нет, - models.ErrUnknownYear
type LogStore[D any] interface {
	// GetLogsByLogSet логи домена в одном LogSet по возрастанию id, по одному на сущность
	GetLogsByLogSet(ctx context.Context, logSetID uuid.UUID) ([]models.Log[D], error)
	// GetEntityLogs история сущности по порядку LogSet; у существующей сущности есть хотя бы лог создания
	GetEntityLogs(ctx context.Context, entityID uuid.UUID) ([]models.LogEntry[D], error)
	// GetStates текущее состояние сущностей, удалённых тоже. Несуществующих в результате нет
	GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]D, error)
	// SetStates заменяет состояние существующих сущностей. Занятое имя или ключ - models.ErrDuplicateName
	// (login пользователя - models.ErrDuplicateLogin)
	SetStates(ctx context.Context, states map[uuid.UUID]D) error
}

// LogSetRepository интерфейс для чтения операций. Вставляет их Transactor.WithLogSet
type LogSetRepository interface {
	// GetLogSet возвращает models.ErrUnknownLogSet, если операции нет
	GetLogSet(ctx context.Context, id uuid.UUID) (*models.LogSet, error)
	// GetLogSetsByYear лента операций от новых к старым (по убыванию id) с числом изменённых сущностей
	// каждой во всех доменах; yearID nil - правки справочников
	GetLogSetsByYear(ctx context.Context, yearID *uuid.UUID) ([]models.LogSetFeedItem, error)
}

// DisciplineRepository интерфейс для работы с дисциплинами
type DisciplineRepository interface {
	LogStore[models.DisciplineData]
	// InsertDiscipline возвращает models.ErrDuplicateName, если имя (ключ) занято, в том числе удалённой сущностью
	InsertDiscipline(ctx context.Context, discipline *models.Discipline) error
	// UpsertDisciplines ищет дисциплины по имени, отсутствующие создаёт. Результаты в порядке входных данных. Варианты
	// одного имени в пачке дают одну сущность. Найденные живые не меняются, найденные удалённые восстанавливаются
	// (только deletedAt), лог пишется для созданных и восстановленных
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
	// InsertSpecialization возвращает models.ErrDuplicateName, если имя (ключ) занято, в том числе удалённой сущностью
	InsertSpecialization(ctx context.Context, specialization *models.Specialization) error
	// UpsertSpecializations ищет специальности по имени, отсутствующие создаёт. Результаты в порядке входных данных. Варианты
	// одного имени в пачке дают одну сущность. Найденные живые не меняются, найденные удалённые восстанавливаются
	// (только deletedAt), лог пишется для созданных и восстановленных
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
	// InsertFaculty возвращает models.ErrDuplicateName, если имя (ключ) занято, в том числе удалённой сущностью
	InsertFaculty(ctx context.Context, faculty *models.Faculty) error
	// UpsertFaculties ищет факультеты по имени, отсутствующие создаёт. Результаты в порядке входных данных. Варианты
	// одного имени в пачке дают одну сущность. Найденные живые не меняются, найденные удалённые восстанавливаются
	// (только deletedAt), лог пишется для созданных и восстановленных
	UpsertFaculties(ctx context.Context, faculties []*models.Faculty) ([]models.Faculty, error)
	// GetFaculty возвращает models.ErrUnknownFaculty, если факультета нет
	GetFaculty(ctx context.Context, id uuid.UUID) (*models.Faculty, error)
	GetFaculties(ctx context.Context, showDeleted bool) ([]models.Faculty, error)
}

// DepartmentRepository интерфейс для работы с кафедрами: кафедры преподавателей и групп аспирантов
type DepartmentRepository interface {
	LogStore[models.DepartmentData]
	// InsertDepartment возвращает models.ErrDuplicateName, если имя (ключ) занято, в том числе удалённой сущностью
	InsertDepartment(ctx context.Context, department *models.Department) error
	// UpsertDepartments ищет кафедры по имени, отсутствующие создаёт. Результаты в порядке входных данных. Варианты
	// одного имени в пачке дают одну сущность. Найденные живые не меняются, найденные удалённые восстанавливаются
	// (только deletedAt), лог пишется для созданных и восстановленных
	UpsertDepartments(ctx context.Context, departments []*models.Department) ([]models.Department, error)
	// GetDepartment возвращает models.ErrUnknownDepartment, если кафедры нет
	GetDepartment(ctx context.Context, id uuid.UUID) (*models.Department, error)
	GetDepartments(ctx context.Context, showDeleted bool) ([]models.Department, error)
}

// BuildingRepository интерфейс для работы с корпусами
type BuildingRepository interface {
	LogStore[models.BuildingData]
	// InsertBuilding возвращает models.ErrDuplicateName, если имя (ключ) занято, в том числе удалённой сущностью
	InsertBuilding(ctx context.Context, building *models.Building) error
	// UpsertBuildings ищет корпуса по имени, отсутствующие создаёт. Результаты в порядке входных данных. Варианты
	// одного имени в пачке дают одну сущность. Найденные живые не меняются, найденные удалённые восстанавливаются
	// (только deletedAt), лог пишется для созданных и восстановленных
	UpsertBuildings(ctx context.Context, buildings []*models.Building) ([]models.Building, error)
	// GetBuilding возвращает models.ErrUnknownBuilding, если корпуса нет; удалённые корпуса возвращаются
	GetBuilding(ctx context.Context, id uuid.UUID) (*models.Building, error)
	GetBuildings(ctx context.Context, showDeleted bool) ([]models.Building, error)
}

// ClassroomRepository интерфейс для работы с аудиториями
type ClassroomRepository interface {
	LogStore[models.ClassroomData]
	// InsertClassroom возвращает models.ErrDuplicateName, если имя (ключ) занято, в том числе удалённой сущностью
	InsertClassroom(ctx context.Context, classroom *models.Classroom) error
	// UpsertClassrooms ищет аудитории по ключу (корпус, имя), отсутствующие создаёт. Результаты в порядке входных данных.
	// Варианты одного ключа в пачке дают одну сущность. Найденные живые не меняются, найденные удалённые
	// восстанавливаются (только deletedAt), лог пишется для созданных и восстановленных
	UpsertClassrooms(ctx context.Context, classrooms []*models.Classroom) ([]models.Classroom, error)
	// GetClassroom возвращает models.ErrUnknownClassroom, если аудитории нет; удалённые аудитории возвращаются
	GetClassroom(ctx context.Context, id uuid.UUID) (*models.Classroom, error)
	GetClassrooms(ctx context.Context, showDeleted bool) ([]models.Classroom, error)
}

// GroupRepository интерфейс работы с группами студентов и аспирантов
type GroupRepository interface {
	LogStore[models.GroupData]
	// InsertGroup возвращает models.ErrDuplicateName, если имя (ключ) занято, в том числе удалённой сущностью
	InsertGroup(ctx context.Context, group *models.Group) error
	// UpsertGroups ищет группы по ключу, отсутствующие создаёт. Ключ студентов: (факультет, специальность,
	// год, номер, тип), аспирантов: (программа, кафедра, СНР, год набора). Результаты в порядке входных данных. Варианты
	// одного ключа в пачке дают одну сущность. Найденные живые не меняются, найденные удалённые восстанавливаются
	// (только deletedAt), лог пишется для созданных и восстановленных
	UpsertGroups(ctx context.Context, groups []*models.Group) ([]models.Group, error)
	// GetGroup возвращает models.ErrUnknownGroup, если группы нет
	GetGroup(ctx context.Context, id uuid.UUID) (*models.Group, error)
	GetGroups(ctx context.Context, showDeleted bool) ([]models.Group, error)
	GetGroupsByIDs(ctx context.Context, ids []uuid.UUID, showDeleted bool) ([]models.Group, error)
}

// FileExportRepository интерфейс для работы с файлами экспорта. Байты файла отдаёт FileStorage по id
type FileExportRepository interface {
	LogStore[models.FileExportData]
	InsertFileExport(ctx context.Context, fileExport *models.FileExport) error
	GetFileExport(ctx context.Context, id uuid.UUID) (*models.FileExport, error)
	GetFileExportsByYear(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.FileExport, error)
}

// FileImportRepository интерфейс для работы с файлами импорта. Байты файла отдаёт FileStorage по id
type FileImportRepository interface {
	LogStore[models.FileImportData]
	// InsertFileImport и SetStates возвращают models.ErrLiveFileExists, если в году стало бы две живые шахматки
	InsertFileImport(ctx context.Context, fileImport *models.FileImport) error
	// GetFileImport возвращает models.ErrFileNotFound, если файла нет
	GetFileImport(ctx context.Context, id uuid.UUID) (*models.FileImport, error)
	// GetLiveFileImport живая шахматка года; models.ErrFileNotFound, если её нет
	GetLiveFileImport(ctx context.Context, yearID uuid.UUID) (*models.FileImport, error)
	// GetFileImportsByYear файлы года; года нет - models.ErrUnknownYear
	GetFileImportsByYear(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.FileImport, error)
	// GetFileImportIDs id всех файлов импорта всех лет, удалённых тоже: их байты есть в FileStorage
	GetFileImportIDs(ctx context.Context) ([]uuid.UUID, error)
}

// FileReportRepository интерфейс для работы с файлами индивидуальной нагрузки. Байты файла отдаёт FileStorage по id
type FileReportRepository interface {
	LogStore[models.FileReportData]
	InsertFileReport(ctx context.Context, fileReport *models.FileReport) error
	GetFileReport(ctx context.Context, id uuid.UUID) (*models.FileReport, error)
	GetFileReportsByYear(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.FileReport, error)
}

// RecordsRepository интерфейс для работы с записями (строками шахматки). Правки идут через SetStates
type RecordsRepository interface {
	LogStore[models.RecordData]
	// GetRecordsByYear записи года; года нет - models.ErrUnknownYear
	GetRecordsByYear(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.Record, error)
	// GetRecord возвращает models.ErrUnknownRecord, если записи нет; удалённые записи возвращаются
	GetRecord(ctx context.Context, id uuid.UUID) (*models.Record, error)
	// InsertRecords вставляет новые записи
	InsertRecords(ctx context.Context, records []*models.Record) error
	// InsertRecords и SetStates находят строку состава по (год записи, teacherID назначения): человека нет
	// в составе года (удалённая строка есть) - models.ErrTeacherNotFound. Диспетчеров не отсекают: это
	// проверяют сервисы
	//
	// GetUsersWithHours те из userIDs, у кого есть часы хотя бы в одной записи года yearID, включая
	// удалённые записи
	GetUsersWithHours(ctx context.Context, yearID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error)
}

// YearRepository интерфейс для работы с учебными годами
type YearRepository interface {
	LogStore[models.YearData]
	InsertYear(ctx context.Context, year *models.Year) error
	// GetYear возвращает models.ErrUnknownYear, если года нет
	GetYear(ctx context.Context, id uuid.UUID) (*models.Year, error)
	GetYears(ctx context.Context, showDeleted bool) ([]models.Year, error)
}

// UserFilter отбор пользователей для списка
type UserFilter struct {
	ShowDeleted bool
	HasPassword *bool // nil - все; иначе только с паролем или только без него
	// WithService включить служебных пользователей (admin, system); в списке пользователей их нет, а имена
	// авторов операций нужны и для них
	WithService bool
}

// UserRepository интерфейс для работы с пользователями (учётками). Должности и ставки - в YearTeacherRepository.
// Хеш пароля в лог не попадает. Уникальны login и имя (без учёта регистра) среди всех строк, включая удалённые.
// Роль пользователя не меняется: SetStates её не пишет
type UserRepository interface {
	LogStore[models.UserData]
	// InsertUser возвращает models.ErrDuplicateLogin, если login занят, и models.ErrDuplicateName, если занято имя
	InsertUser(ctx context.Context, user *models.User) error
	// UpsertUsersByName ищет пользователей по имени без учёта регистра, отсутствующих создаёт (роль user,
	// login выбрал вызывающий, без пароля). Результаты в порядке входных данных; варианты одного имени в пачке
	// дают одного пользователя. Найденные не меняются (удалённые остаются удалёнными), лог пишется только
	// для созданных. Найденный может оказаться служебным: это проверяет импорт
	UpsertUsersByName(ctx context.Context, users []*models.User) ([]models.User, error)
	// GetUser возвращает models.ErrUnknownUser, если пользователя нет; удалённые возвращаются
	GetUser(ctx context.Context, id uuid.UUID) (*models.User, error)
	// GetUserByLogin ищет без учёта регистра; models.ErrUnknownUser, если пользователя нет
	GetUserByLogin(ctx context.Context, login string) (*models.User, error)
	GetUsers(ctx context.Context, filter UserFilter) ([]models.User, error)
	// GetUsersByIDs пользователи с этими id, удалённые тоже; несуществующих в результате нет
	GetUsersByIDs(ctx context.Context, ids []uuid.UUID) ([]models.User, error)
	// GetTakenLogins занятые login из семейства base: сам base и base с числом на конце (base2, base3, ...),
	// без учёта регистра, удалённые пользователи тоже
	GetTakenLogins(ctx context.Context, base string) ([]string, error)
	// SetPasswordHashes меняет только хеши паролей; пустой хеш - пароля нет. Вызывать внутри LogSet вида
	// password_change: триггер пишет лог без видимых изменений (хеша в снимке нет).
	// Несуществующий пользователь - models.ErrUnknownUser
	SetPasswordHashes(ctx context.Context, hashes map[uuid.UUID]string) error
}

// YearTeacherRepository интерфейс для работы с составом года: человек в году с должностью и ставкой.
// Год и пользователь строки не меняются (SetStates пишет только должность, ставку и deletedAt). Пара
// (год, пользователь) уникальна среди всех строк, включая удалённые: вторая - models.ErrAlreadyInYear.
// Год или пользователь, которых нет, - models.ErrUnknownYear / models.ErrUnknownUser
type YearTeacherRepository interface {
	LogStore[models.YearTeacherData]
	InsertYearTeachers(ctx context.Context, teachers []*models.YearTeacher) error
	// GetYearTeacher строка состава года yearID пользователя userID, удалённая тоже;
	// models.ErrUnknownYearTeacher, если строки нет
	GetYearTeacher(ctx context.Context, yearID, userID uuid.UUID) (*models.YearTeacher, error)
	// GetYearTeachers состав года, удалённые строки тоже; года нет - models.ErrUnknownYear
	GetYearTeachers(ctx context.Context, yearID uuid.UUID) ([]models.YearTeacher, error)
	// GetLatestYearTeachers последняя строка каждого из userIDs в годах, кроме exceptYearID: по году начала
	// (year.name), затем по id; удалённые строки и строки удалённых годов тоже. Нет строк - нет ключа
	GetLatestYearTeachers(ctx context.Context, userIDs []uuid.UUID, exceptYearID uuid.UUID) (map[uuid.UUID]models.YearTeacherData, error)
}

// FileStorage байты файлов по id строки файла в БД. Все виды файлов в одном пространстве id
type FileStorage interface {
	// CreateFile пишет новый файл; существующий id - ошибка
	CreateFile(id uuid.UUID, data []byte) error
	// GetFile возвращает models.ErrFileNotFound, если файла нет
	GetFile(id uuid.UUID) ([]byte, error)
	// DeleteFile удаляет файл; удаление отсутствующего не ошибка
	DeleteFile(id uuid.UUID) error
	// ListFiles id всех файлов хранилища
	ListFiles() ([]uuid.UUID, error)
}
