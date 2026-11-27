package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Transactor интерфейс для работы сервисов внутри одной SQL транзакции
type Transactor interface {
	WithTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// LazyOperation id операции, которую вызывающий создаёт при первом вызове в той же транзакции.
// Upsert справочников вызывает её, только когда пишет действие: импорт без новых справочников
// не пишет пустую операцию
type LazyOperation func(ctx context.Context) (uuid.UUID, error)

// CalculationRepository интерфейс для работы с калькуляциями по преподавателям
type CalculationRepository interface {
	GetCalculationsTier1(ctx context.Context, yearName int) (models.Calculation, error)
	GetCalculationsTier2(ctx context.Context, yearName int) (models.Calculation, error)
	GetCalculationsTier3(ctx context.Context, yearName int) (models.Calculation, error)

	GetCalculationsOverall(ctx context.Context, yearName int) (models.Calculation, error)
	GetCalculationsIncomplete(ctx context.Context, yearName int) (models.Calculation, error)
	GetCalculationsErrors(ctx context.Context, yearName int) (models.Calculation, error)

	GetCalculationsTeacher(ctx context.Context, yearName int, id uuid.UUID) (models.Calculation, error)
}

// DisciplineRepository интерфейс для работы с дисциплинами и их логом. Состояние всегда равно
// состоянию последнего действия. Каждое изменение пишет действие под операцией (справочники без года)
type DisciplineRepository interface {
	// UpsertDisciplines ищет по имени, в том числе среди удалённых. Отсутствующие создаёт (действие создания),
	// удалённые восстанавливает с тем же id (действие с deletedAt = nil). Действия пишет в операции
	// operation(ctx), которую вызывает только если что-то пишет. Результаты в том же порядке, что и входные данные
	UpsertDisciplines(ctx context.Context, items []*models.Discipline, operation LazyOperation) ([]models.Discipline, error)
	// InsertDiscipline вставляет и пишет действие создания (revertsActionID = nil) в операции operationID
	InsertDiscipline(ctx context.Context, item *models.Discipline, operationID uuid.UUID) (*models.Discipline, error)
	GetDiscipline(ctx context.Context, id uuid.UUID) (*models.Discipline, error)
	GetDisciplines(ctx context.Context, showDeleted bool) ([]models.Discipline, error)
	GetDisciplinesByIDs(ctx context.Context, recordsIds []uuid.UUID, showDeleted bool) ([]models.Discipline, error)
	GetDisciplinesByYear(ctx context.Context, yearName int) ([]models.Discipline, error)

	// ApplyDisciplineActions дописывает действия в лог и обновляет состояние. Сущности должны существовать
	ApplyDisciplineActions(ctx context.Context, actions []*models.DisciplineAction) error

	// Лог, отсортированный по id
	GetDisciplineActions(ctx context.Context, id uuid.UUID) ([]models.DisciplineAction, error)
	GetDisciplineActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.DisciplineAction, error)
}

// SpecializationRepository интерфейс для работы со специальностями (и программами аспирантуры) и их
// логом. Состояние всегда равно состоянию последнего действия. Каждое изменение пишет действие под операцией (справочники без года)
type SpecializationRepository interface {
	// UpsertSpecializations ищет по имени, в том числе среди удалённых. Отсутствующие создаёт (действие создания),
	// удалённые восстанавливает с тем же id (действие с deletedAt = nil). Действия пишет в операции
	// operation(ctx), которую вызывает только если что-то пишет. Результаты в том же порядке, что и входные данные
	UpsertSpecializations(ctx context.Context, items []*models.Specialization, operation LazyOperation) ([]models.Specialization, error)
	// InsertSpecialization вставляет и пишет действие создания (revertsActionID = nil) в операции operationID
	InsertSpecialization(ctx context.Context, item *models.Specialization, operationID uuid.UUID) (*models.Specialization, error)
	GetSpecialization(ctx context.Context, id uuid.UUID) (*models.Specialization, error)
	GetSpecializations(ctx context.Context, showDeleted bool) ([]models.Specialization, error)
	GetSpecializationsByIDs(ctx context.Context, recordsIds []uuid.UUID, showDeleted bool) ([]models.Specialization, error)
	GetSpecializationsByYear(ctx context.Context, yearName int) ([]models.Specialization, error)

	// ApplySpecializationActions дописывает действия в лог и обновляет состояние. Сущности должны существовать
	ApplySpecializationActions(ctx context.Context, actions []*models.SpecializationAction) error

	// Лог, отсортированный по id
	GetSpecializationActions(ctx context.Context, id uuid.UUID) ([]models.SpecializationAction, error)
	GetSpecializationActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.SpecializationAction, error)
}

// FacultyRepository интерфейс для работы с факультетами и их логом. Состояние всегда равно
// состоянию последнего действия. Каждое изменение пишет действие под операцией (справочники без года)
type FacultyRepository interface {
	// UpsertFaculties ищет по имени, в том числе среди удалённых. Отсутствующие создаёт (действие создания),
	// удалённые восстанавливает с тем же id (действие с deletedAt = nil). Действия пишет в операции
	// operation(ctx), которую вызывает только если что-то пишет. Результаты в том же порядке, что и входные данные
	UpsertFaculties(ctx context.Context, items []*models.Faculty, operation LazyOperation) ([]models.Faculty, error)
	// InsertFaculty вставляет и пишет действие создания (revertsActionID = nil) в операции operationID
	InsertFaculty(ctx context.Context, item *models.Faculty, operationID uuid.UUID) (*models.Faculty, error)
	GetFaculty(ctx context.Context, id uuid.UUID) (*models.Faculty, error)
	GetFaculties(ctx context.Context, showDeleted bool) ([]models.Faculty, error)

	// ApplyFacultyActions дописывает действия в лог и обновляет состояние. Сущности должны существовать
	ApplyFacultyActions(ctx context.Context, actions []*models.FacultyAction) error

	// Лог, отсортированный по id
	GetFacultyActions(ctx context.Context, id uuid.UUID) ([]models.FacultyAction, error)
	GetFacultyActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.FacultyAction, error)
}

// FileExportRepository интерфейс для работы с файлами экспорта и их логом. Состояние файла (deletedAt)
// всегда равно newDeletedAt его последнего действия
type FileExportRepository interface {
	// InsertFileExport сохраняет файл без действий: действие создания пишет сервис через ApplyFileExportActions
	InsertFileExport(ctx context.Context, file models.FileExport) error
	GetFileExport(ctx context.Context, id uuid.UUID) (*models.FileExport, error)
	GetFileExportData(ctx context.Context, id uuid.UUID) ([]byte, error)

	GetFileExportsByYearName(ctx context.Context, showDeleted bool, yearName int) ([]models.FileExport, error)

	// ApplyFileExportActions дописывает действия в лог и обновляет deletedAt файлов их newDeletedAt.
	// Файлы должны существовать
	ApplyFileExportActions(ctx context.Context, actions []*models.FileExportAction) error

	// Лог, отсортированный по id
	GetFileExportActions(ctx context.Context, id uuid.UUID) ([]models.FileExportAction, error)
	GetFileExportActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.FileExportAction, error)
}

// FileImportRepository интерфейс для работы с файлами импорта и их логом. Состояние файла (deletedAt)
// всегда равно newDeletedAt его последнего действия.
//
// Хеш разобранных строк уникален в году среди неудалённых файлов: частичный unique-индекс
// (year_name, hash) WHERE deleted_at IS NULL. Любая запись, после которой два живых файла года имеют
// один хеш (вставка, восстановление, откат), возвращает models.ErrDuplicateFileData
type FileImportRepository interface {
	// InsertFileImport сохраняет файл без действий: действие создания пишет импорт через
	// ApplyFileImportActions после вставки операции, которая ссылается на файл.
	// Занятый хеш: models.ErrDuplicateFileData
	InsertFileImport(ctx context.Context, fileImport models.FileImport) error
	GetFileImport(ctx context.Context, id uuid.UUID) (*models.FileImport, error)
	GetFileImportData(ctx context.Context, id uuid.UUID) ([]byte, error)

	GetFilesImportsByYearName(ctx context.Context, showDeleted bool, yearName int) ([]models.FileImport, error)

	// ApplyFileImportActions дописывает действия в лог и обновляет deletedAt файлов их newDeletedAt.
	// Файлы должны существовать. Восстановленный файл с занятым хешем: models.ErrDuplicateFileData
	ApplyFileImportActions(ctx context.Context, actions []*models.FileImportAction) error

	// Лог, отсортированный по id
	GetFileImportActions(ctx context.Context, id uuid.UUID) ([]models.FileImportAction, error)
	GetFileImportActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.FileImportAction, error)
}

// FileReportRepository интерфейс для работы с файлами индивидуальной нагрузки и их логом. Состояние файла (deletedAt)
// всегда равно newDeletedAt его последнего действия
type FileReportRepository interface {
	// InsertFileReport сохраняет файл без действий: действие создания пишет сервис через ApplyFileReportActions
	InsertFileReport(ctx context.Context, file models.FileReport) error
	GetFileReport(ctx context.Context, id uuid.UUID) (*models.FileReport, error)
	GetFileReportData(ctx context.Context, id uuid.UUID) ([]byte, error)

	GetFileReportsByYearName(ctx context.Context, showDeleted bool, yearName int) ([]models.FileReport, error)
	GetFileReportsDataByYearName(ctx context.Context, showDeleted bool, yearName int) ([][]byte, error)

	// ApplyFileReportActions дописывает действия в лог и обновляет deletedAt файлов их newDeletedAt.
	// Файлы должны существовать
	ApplyFileReportActions(ctx context.Context, actions []*models.FileReportAction) error

	// Лог, отсортированный по id
	GetFileReportActions(ctx context.Context, id uuid.UUID) ([]models.FileReportAction, error)
	GetFileReportActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.FileReportAction, error)
}

// GroupRepository интерфейс работы с репозиторием групп и их логом. Студенческие и аспирантские группы
// создаются отдельно, читаются и меняются общими методами. Состояние группы всегда равно состоянию
// её последнего действия; каждое изменение пишет действие под операцией (справочники без года)
type GroupRepository interface {
	// InsertStudentGroup вставляет группу и пишет действие создания в операции operationID
	InsertStudentGroup(ctx context.Context, group *models.StudentGroup, operationID uuid.UUID) (*models.StudentGroup, error)
	// UpsertStudentGroups ищет группы по (факультет, специальность, год, номер, тип), в том числе удалённые.
	// Отсутствующие создаёт, удалённые восстанавливает с тем же id, как UpsertFaculties.
	// Результаты в том же порядке, что и входные данные
	UpsertStudentGroups(ctx context.Context, groups []*models.StudentGroup, operation LazyOperation) ([]models.StudentGroup, error)
	GetStudentGroup(ctx context.Context, id uuid.UUID) (*models.StudentGroup, error)

	// InsertPostgraduateGroup вставляет группу и пишет действие создания в операции operationID
	InsertPostgraduateGroup(ctx context.Context, group *models.PostgraduateGroup, operationID uuid.UUID) (*models.PostgraduateGroup, error)
	// UpsertPostgraduateGroups ищет группы по (программа, кафедра, СНР, год набора), в том числе удалённые.
	// Отсутствующие создаёт, удалённые восстанавливает с тем же id, как UpsertFaculties.
	// Результаты в том же порядке, что и входные данные
	UpsertPostgraduateGroups(ctx context.Context, groups []*models.PostgraduateGroup, operation LazyOperation) ([]models.PostgraduateGroup, error)
	GetPostgraduateGroup(ctx context.Context, id uuid.UUID) (*models.PostgraduateGroup, error)

	// GetGroup возвращает *models.StudentGroup или *models.PostgraduateGroup; models.ErrUnknownGroup, если нет
	GetGroup(ctx context.Context, id uuid.UUID) (models.Group, error)
	GetGroups(ctx context.Context, showDeleted bool) ([]models.Group, error)
	GetGroupsByIDs(ctx context.Context, ids []uuid.UUID, showDeleted bool) ([]models.Group, error)

	// ApplyGroupActions дописывает действия в лог и обновляет состояние групп. Группы должны существовать
	ApplyGroupActions(ctx context.Context, actions []*models.GroupAction) error

	// Лог, отсортированный по id
	GetGroupActions(ctx context.Context, id uuid.UUID) ([]models.GroupAction, error)
	GetGroupActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.GroupAction, error)
}

// DepartmentRepository интерфейс для работы с кафедрами (аспирантура) и их логом. Состояние всегда равно
// состоянию последнего действия. Каждое изменение пишет действие под операцией (справочники без года)
type DepartmentRepository interface {
	// UpsertDepartments ищет по имени, в том числе среди удалённых. Отсутствующие создаёт (действие создания),
	// удалённые восстанавливает с тем же id (действие с deletedAt = nil). Действия пишет в операции
	// operation(ctx), которую вызывает только если что-то пишет. Результаты в том же порядке, что и входные данные
	UpsertDepartments(ctx context.Context, items []*models.Department, operation LazyOperation) ([]models.Department, error)
	// InsertDepartment вставляет и пишет действие создания (revertsActionID = nil) в операции operationID
	InsertDepartment(ctx context.Context, item *models.Department, operationID uuid.UUID) (*models.Department, error)
	GetDepartment(ctx context.Context, id uuid.UUID) (*models.Department, error)
	GetDepartments(ctx context.Context, showDeleted bool) ([]models.Department, error)

	// ApplyDepartmentActions дописывает действия в лог и обновляет состояние. Сущности должны существовать
	ApplyDepartmentActions(ctx context.Context, actions []*models.DepartmentAction) error

	// Лог, отсортированный по id
	GetDepartmentActions(ctx context.Context, id uuid.UUID) ([]models.DepartmentAction, error)
	GetDepartmentActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.DepartmentAction, error)
}

// OperationRepository интерфейс для работы с операциями всех доменов (импорт, удаление и восстановление
// файла, правки людей, откаты). Порядок операций задают id (v7)
type OperationRepository interface {
	// InsertOperation сохраняет операцию и проставляет actorName текущего пользователя.
	// У операции может быть только один откат: unique-индекс на reverts_operation_id. Если
	// revertsOperationID уже занят другой операцией, возвращает *models.AlreadyReverted
	// (models.ErrAlreadyReverted) с id той операции
	InsertOperation(ctx context.Context, operation *models.Operation) (*models.Operation, error)
	// GetOperation возвращает models.ErrUnknownOperation, если операции нет
	GetOperation(ctx context.Context, id uuid.UUID) (*models.Operation, error)
	// GetOperations лента операций по фильтру (все заданные условия вместе), по убыванию id,
	// не больше filter.Limit
	GetOperations(ctx context.Context, filter OperationFilter) ([]models.Operation, error)
}

// OperationFilter фильтр ленты операций. Пустые поля не фильтруют
type OperationFilter struct {
	// Domain только операции с действиями этого домена
	Domain *models.Domain
	// EntityID только операции с действиями этой сущности домена Domain (без Domain не задаётся).
	// У распределения это id записи, у года models.YearEntityID
	EntityID *uuid.UUID
	// YearName только операции года; операции без года (справочники) не входят
	YearName *int
	// FileID только операции с этим fileID (импорт, справочники импорта, удаление, восстановление)
	FileID *uuid.UUID
	// Cursor id последней операции предыдущей страницы: только операции с меньшим id
	Cursor *uuid.UUID
	Limit  int
}

// RecordsRepository интерфейс для работы с записями (строками РНК) и их логом.
// Состояние записи всегда равно newData её последнего действия.
//
// Ключ записи уникален в учебном году среди живых и удалённых записей. Ключ: семестр + подраздел
// (нижний регистр, повторные пробелы схлопнуты) + дисциплина + набор пар группа/подгруппа (без учёта
// порядка и повторов) + тип + труд, см. models.RecordData.Key. Держит его только репозиторий:
// unique-индекс по колонке-ключу, которую репозиторий заполняет при каждой записи состояния (набор
// групп в обычный составной индекс не входит, поэтому ключ это отсортированный массив или хеш).
// Индекс проверяется по итоговому состоянию вызова (DEFERRABLE INITIALLY DEFERRED): обмен ключами
// в одной пачке допустим. Нарушение InsertRecords и ApplyRecordActions возвращают как
// models.ErrDuplicateRecordKey. Сервисы ключ не проверяют, кроме предпроверки импорта (ошибки строк файла)
type RecordsRepository interface {
	GetRecordsByYear(ctx context.Context, yearName int, showDeleted bool) ([]models.Record, error)
	// GetRecord возвращает models.ErrUnknownRecord, если записи нет; удалённые записи возвращаются
	GetRecord(ctx context.Context, id uuid.UUID) (*models.Record, error)
	// InsertRecords вставляет новые записи и для каждой пишет действие создания в операции operationID
	// (newData = данные записи, revertsActionID = nil). Занятый ключ: models.ErrDuplicateRecordKey
	InsertRecords(ctx context.Context, records []*models.Record, operationID uuid.UUID) error
	// ApplyRecordActions дописывает действия в лог и обновляет состояние записей их newData.
	// Записи должны существовать. Новый ключ записи занят другой записью года: models.ErrDuplicateRecordKey
	ApplyRecordActions(ctx context.Context, actions []*models.RecordAction) error

	// GetRecordActionsByRecords лог записей recordIDs, отсортированный по id
	GetRecordActionsByRecords(ctx context.Context, recordIDs []uuid.UUID) ([]models.RecordAction, error)
	GetRecordActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.RecordAction, error)
}

// DistributionRepository интерфейс для работы с распределением часов записей по преподавателям и его логом.
// Пишут только люди; импорт и удаление файла распределение не трогают, откатывают только операции,
// которые его меняли
type DistributionRepository interface {
	// GetDistribution возвращает пустое распределение, если у записи его ещё нет
	GetDistribution(ctx context.Context, recordID uuid.UUID) (*models.Distribution, error)
	// GetDistributionsByYear распределения записей года, в том числе удалённых записей
	GetDistributionsByYear(ctx context.Context, yearName int) ([]models.Distribution, error)
	// ApplyDistributionActions дописывает действия в лог и обновляет распределение записей
	ApplyDistributionActions(ctx context.Context, actions []*models.DistributionAction) error

	// GetDistributionActionsByRecords лог распределения записей recordIDs, отсортированный по id
	GetDistributionActionsByRecords(ctx context.Context, recordIDs []uuid.UUID) ([]models.DistributionAction, error)
	GetDistributionActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.DistributionAction, error)
}

// TeacherRepository интерфейс для работы с преподавателями и их логом. Состояние всегда равно
// состоянию последнего действия; каждое изменение пишет действие под операцией (справочники без года)
type TeacherRepository interface {
	// InsertTeacher вставляет преподавателя и пишет действие создания в операции operationID
	InsertTeacher(ctx context.Context, teacher *models.Teacher, operationID uuid.UUID) (*models.Teacher, error)
	GetTeacher(ctx context.Context, id uuid.UUID) (*models.Teacher, error)

	GetTeachers(ctx context.Context, showDeleted bool) ([]models.Teacher, error)
	GetTeachersByIDs(ctx context.Context, recordsIds []uuid.UUID, showDeleted bool) ([]models.Teacher, error)
	GetTeachersByYear(ctx context.Context, yearName int) ([]models.Teacher, error)

	// ApplyTeacherActions дописывает действия в лог и обновляет состояние. Преподаватели должны существовать
	ApplyTeacherActions(ctx context.Context, actions []*models.TeacherAction) error

	// Лог, отсортированный по id
	GetTeacherActions(ctx context.Context, id uuid.UUID) ([]models.TeacherAction, error)
	GetTeacherActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.TeacherAction, error)
}

// YearRepository интерфейс для работы с учебными годами и их логом. Состояние года всегда равно
// состоянию последнего действия; каждое изменение пишет действие под операцией без года
type YearRepository interface {
	// InsertYear вставляет год и пишет действие создания в операции operationID
	InsertYear(ctx context.Context, year *models.Year, operationID uuid.UUID) (*models.Year, error)
	GetYear(ctx context.Context, yearName int) (*models.Year, error)

	GetYears(ctx context.Context, showDeleted bool) ([]models.Year, error)
	GetYearsByIDs(ctx context.Context, recordsIds []uuid.UUID, showDeleted bool) ([]models.Year, error)

	// ApplyYearActions дописывает действия в лог и обновляет состояние. Годы должны существовать
	ApplyYearActions(ctx context.Context, actions []*models.YearAction) error

	// Лог, отсортированный по id
	GetYearActions(ctx context.Context, yearName int) ([]models.YearAction, error)
	GetYearActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.YearAction, error)
}

// UserRepository интерфейс для работы с пользователями
type UserRepository interface {
	GetUsers(ctx context.Context, showDeleted bool) ([]models.User, error)
	GetUserByName(ctx context.Context, name string) (*models.User, error)

	InsertUser(ctx context.Context, user models.User) error
	InsertUsers(ctx context.Context, users []models.User) error
	UpdateUser(ctx context.Context, userName string, role models.UserRole, associatedTeacherID uuid.UUID) error
	DeleteUser(ctx context.Context, userName string) error

	ChangePassword(ctx context.Context, userName string, passwordHash string) error
}

type FileStorage interface {
	CreateFile(uuid uuid.UUID, data []byte) error
	GetFile(uuid uuid.UUID) ([]byte, error)
	DeleteFile(uuid uuid.UUID) error
}
