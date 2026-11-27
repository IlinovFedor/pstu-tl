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

// DisciplineRepository интерфейс для работы с дисциплинами
type DisciplineRepository interface {
	UpsertDisciplines(ctx context.Context, discipline []*models.Discipline) ([]models.Discipline, error)
	GetDiscipline(ctx context.Context, id uuid.UUID) (*models.Discipline, error)
	EditDiscipline(ctx context.Context, id uuid.UUID, name string) (*models.Discipline, error)

	SoftDeleteDiscipline(ctx context.Context, id uuid.UUID) error
	RestoreDiscipline(ctx context.Context, id uuid.UUID) error

	GetDisciplines(ctx context.Context, showDeleted bool) ([]models.Discipline, error)
	GetDisciplinesByIDs(ctx context.Context, recordsIds []uuid.UUID, showDeleted bool) ([]models.Discipline, error)
	GetDisciplinesByYear(ctx context.Context, yearName int) ([]models.Discipline, error)

	GetDisciplinesActions(ctx context.Context) ([]models.DisciplineAction, error)
	GetDisciplineActions(ctx context.Context, id uuid.UUID) ([]models.DisciplineAction, error)
	RevertDisciplineAction(ctx context.Context, actionID uuid.UUID) error
	InsertDiscipline(ctx context.Context, discipline *models.Discipline) (*models.Discipline, error)
}

// SpecializationRepository интерфейс для работы со специальностями
type SpecializationRepository interface {
	InsertSpecialization(ctx context.Context, specialization *models.Specialization) (*models.Specialization, error)
	UpsertSpecializations(ctx context.Context, specializations []*models.Specialization) ([]models.Specialization, error)
	GetSpecialization(ctx context.Context, id uuid.UUID) (*models.Specialization, error)
	EditSpecialization(ctx context.Context, id uuid.UUID, name string) (*models.Specialization, error)

	SoftDeleteSpecialization(ctx context.Context, id uuid.UUID) error
	RestoreSpecialization(ctx context.Context, id uuid.UUID) error

	GetSpecializations(ctx context.Context, showDeleted bool) ([]models.Specialization, error)
	GetSpecializationsByIDs(ctx context.Context, recordsIds []uuid.UUID, showDeleted bool) ([]models.Specialization, error)
	GetSpecializationsByYear(ctx context.Context, yearName int) ([]models.Specialization, error)

	GetSpecializationsActions(ctx context.Context) ([]models.SpecializationAction, error)
	GetSpecializationActions(ctx context.Context, id uuid.UUID) ([]models.SpecializationAction, error)
	RevertSpecializationAction(ctx context.Context, actionID uuid.UUID) error
}

// FacultyRepository интерфейс для работы с дисциплинами
type FacultyRepository interface {
	UpsertFaculties(ctx context.Context, faculty []*models.Faculty) ([]models.Faculty, error)
	InsertFaculty(ctx context.Context, faculty *models.Faculty) (*models.Faculty, error)
	GetFaculty(ctx context.Context, id uuid.UUID) (*models.Faculty, error)
	EditFaculty(ctx context.Context, id uuid.UUID, name string) (*models.Faculty, error)

	SoftDeleteFaculty(ctx context.Context, id uuid.UUID) error
	RestoreFaculty(ctx context.Context, id uuid.UUID) error

	GetFaculties(ctx context.Context, showDeleted bool) ([]models.Faculty, error)

	GetFacultiesActions(ctx context.Context) ([]models.FacultyAction, error)
	GetFacultyActions(ctx context.Context, id uuid.UUID) ([]models.FacultyAction, error)
	RevertFacultyAction(ctx context.Context, actionID uuid.UUID) error
}

// FileExportRepository интерфейс для работы с файлами экспорта
type FileExportRepository interface {
	InsertFileExport(ctx context.Context, fileExport models.FileExport) error
	GetFileExport(ctx context.Context, id uuid.UUID) (*models.FileExport, error)
	GetFileExportData(ctx context.Context, id uuid.UUID) ([]byte, error)

	SoftDeleteFileExport(ctx context.Context, id uuid.UUID) error
	RestoreFileExport(ctx context.Context, id uuid.UUID) error

	GetFileExportsByYearName(ctx context.Context, showDeleted bool, yearName int) ([]models.FileExport, error)

	GetFilesExportsActions(ctx context.Context) ([]models.FileExportAction, error)
	GetFileExportActions(ctx context.Context, id uuid.UUID) ([]models.FileExportAction, error)
	RevertFileExportAction(ctx context.Context, actionID uuid.UUID) error
}

// FileImportRepository интерфейс для работы с файлами импорта и их логом. Состояние файла (deletedAt)
// всегда равно newDeletedAt его последнего действия
type FileImportRepository interface {
	// InsertFileImport сохраняет файл без действий: действие создания пишет импорт через
	// ApplyFileImportActions после вставки операции, которая ссылается на файл
	InsertFileImport(ctx context.Context, fileImport models.FileImport) error
	GetFileImport(ctx context.Context, id uuid.UUID) (*models.FileImport, error)
	GetFileImportData(ctx context.Context, id uuid.UUID) ([]byte, error)
	// GetFileImportByHash ищет неудалённый файл импорта в учебном году по хешу разобранных строк.
	// Возвращает models.ErrFileNotFound, если файл не найден
	GetFileImportByHash(ctx context.Context, yearName int, hash string) (*models.FileImport, error)

	GetFilesImportsByYearName(ctx context.Context, showDeleted bool, yearName int) ([]models.FileImport, error)

	// ApplyFileImportActions дописывает действия в лог и обновляет deletedAt файлов их newDeletedAt.
	// Файлы должны существовать
	ApplyFileImportActions(ctx context.Context, actions []*models.FileImportAction) error

	// Лог, отсортированный по id
	GetFilesImportsActionsByYearName(ctx context.Context, yearName int) ([]models.FileImportAction, error)
	GetFileImportActions(ctx context.Context, id uuid.UUID) ([]models.FileImportAction, error)
	GetFileImportActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.FileImportAction, error)
}

// FileReportRepository интерфейс для работы с файлами индивидуальной нагрузки
type FileReportRepository interface {
	InsertFileReport(ctx context.Context, fileReport models.FileReport) error
	GetFileReport(ctx context.Context, id uuid.UUID) (*models.FileReport, error)
	GetFileReportData(ctx context.Context, id uuid.UUID) ([]byte, error)

	SoftDeleteFileReport(ctx context.Context, id uuid.UUID) error
	RestoreFileReport(ctx context.Context, id uuid.UUID) error

	GetFileReportsByYearName(ctx context.Context, showDeleted bool, yearName int) ([]models.FileReport, error)
	GetFileReportsDataByYearName(ctx context.Context, showDeleted bool, yearName int) ([][]byte, error)

	GetFilesReportsActionsByYearName(ctx context.Context, yearName int) ([]models.FileReportAction, error)
	GetFileReportActions(ctx context.Context, id uuid.UUID) ([]models.FileReportAction, error)
	RevertFileReportAction(ctx context.Context, actionID uuid.UUID) error
}

// GroupRepository интерфейс работы с репозиторием групп. Студенческие и аспирантские группы
// создаются и меняются отдельно, читаются и удаляются общими методами
type GroupRepository interface {
	InsertStudentGroup(ctx context.Context, group *models.StudentGroup) (*models.StudentGroup, error)
	// UpsertStudentGroups ищет группы по (факультет, специальность, год, номер, тип), отсутствующие создаёт.
	// Результаты в том же порядке, что и входные данные
	UpsertStudentGroups(ctx context.Context, groups []*models.StudentGroup) ([]models.StudentGroup, error)
	GetStudentGroup(ctx context.Context, id uuid.UUID) (*models.StudentGroup, error)
	EditStudentGroup(
		ctx context.Context,
		groupID uuid.UUID,
		facultyID uuid.UUID,
		specializationID uuid.UUID,
		yearOfEnrollment int,
		sequenceNumber int,
		groupType models.GroupType,
	) (*models.StudentGroup, error)

	InsertPostgraduateGroup(ctx context.Context, group *models.PostgraduateGroup) (*models.PostgraduateGroup, error)
	// UpsertPostgraduateGroups ищет группы по (программа, кафедра, СНР, год набора), отсутствующие создаёт.
	// Результаты в том же порядке, что и входные данные
	UpsertPostgraduateGroups(ctx context.Context, groups []*models.PostgraduateGroup) ([]models.PostgraduateGroup, error)
	GetPostgraduateGroup(ctx context.Context, id uuid.UUID) (*models.PostgraduateGroup, error)
	EditPostgraduateGroup(
		ctx context.Context,
		groupID uuid.UUID,
		specializationID uuid.UUID,
		departmentID uuid.UUID,
		snr string,
		yearOfEnrollment int,
	) (*models.PostgraduateGroup, error)

	// GetGroup возвращает *models.StudentGroup или *models.PostgraduateGroup; models.ErrUnknownGroup, если нет
	GetGroup(ctx context.Context, id uuid.UUID) (models.Group, error)
	SoftDeleteGroup(ctx context.Context, id uuid.UUID) error
	RestoreGroup(ctx context.Context, id uuid.UUID) error

	GetGroups(ctx context.Context, showDeleted bool) ([]models.Group, error)
	GetGroupsByIDs(ctx context.Context, ids []uuid.UUID, showDeleted bool) ([]models.Group, error)

	GetGroupsActions(ctx context.Context) ([]models.GroupAction, error)
	GetGroupActions(ctx context.Context, id uuid.UUID) ([]models.GroupAction, error)
	RevertGroupAction(ctx context.Context, actionID uuid.UUID) error
}

// DepartmentRepository интерфейс для работы с кафедрами (аспирантура)
type DepartmentRepository interface {
	UpsertDepartments(ctx context.Context, departments []*models.Department) ([]models.Department, error)
	InsertDepartment(ctx context.Context, department *models.Department) (*models.Department, error)
	GetDepartment(ctx context.Context, id uuid.UUID) (*models.Department, error)
	EditDepartment(ctx context.Context, id uuid.UUID, name string) (*models.Department, error)

	SoftDeleteDepartment(ctx context.Context, id uuid.UUID) error
	RestoreDepartment(ctx context.Context, id uuid.UUID) error

	GetDepartments(ctx context.Context, showDeleted bool) ([]models.Department, error)

	GetDepartmentsActions(ctx context.Context) ([]models.DepartmentAction, error)
	GetDepartmentActions(ctx context.Context, id uuid.UUID) ([]models.DepartmentAction, error)
	RevertDepartmentAction(ctx context.Context, actionID uuid.UUID) error
}

// OperationRepository интерфейс для работы с операциями всех доменов (импорт, удаление и восстановление
// файла, правки людей, откаты). Порядок операций задают id (v7)
type OperationRepository interface {
	// InsertOperation сохраняет операцию и проставляет actorName текущего пользователя
	InsertOperation(ctx context.Context, operation *models.Operation) (*models.Operation, error)
	// GetOperation возвращает models.ErrUnknownOperation, если операции нет
	GetOperation(ctx context.Context, id uuid.UUID) (*models.Operation, error)
	// GetOperationsByYear операции года; операции без года (справочники) не входят
	GetOperationsByYear(ctx context.Context, yearName int) ([]models.Operation, error)
	// GetOperationsByFile операции с fileID файла: импорт, удаление, восстановление и их откаты
	GetOperationsByFile(ctx context.Context, fileID uuid.UUID) ([]models.Operation, error)
}

// RecordsRepository интерфейс для работы с записями (строками РНК) и их логом.
// Состояние записи всегда равно newData её последнего действия.
//
// Ключ записи уникален в учебном году среди живых и удалённых записей. Ключ: семестр + подраздел
// (нижний регистр, повторные пробелы схлопнуты) + дисциплина + набор пар группа/подгруппа (без учёта
// порядка и повторов) + тип + труд, см. models.RecordData.Key. Сервисы проверяют ключ в Write-точке
// записей (recordWriter) до записи, а БД
// держит его unique-индексом как последнюю защиту (например, при откате правки, менявшей ключ).
// Набор групп в обычный составной индекс не входит: нужна колонка-ключ групп в таблице записей
// (отсортированный массив или хеш пар), которую репозиторий заполняет при каждой записи состояния.
// Нарушение этого индекса InsertRecords и ApplyRecordActions возвращают как models.ErrDuplicateRecordKey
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

	// Лог, отсортированный по id
	GetRecordActions(ctx context.Context, recordID uuid.UUID) ([]models.RecordAction, error)
	GetRecordsActionsByYear(ctx context.Context, yearName int) ([]models.RecordAction, error)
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

	// Лог, отсортированный по id
	GetDistributionActions(ctx context.Context, recordID uuid.UUID) ([]models.DistributionAction, error)
	GetDistributionsActionsByYear(ctx context.Context, yearName int) ([]models.DistributionAction, error)
	GetDistributionActionsByOperation(ctx context.Context, operationID uuid.UUID) ([]models.DistributionAction, error)
}

// TeacherRepository интерфейс для работы с преподавателями
type TeacherRepository interface {
	InsertTeacher(ctx context.Context, teacher *models.Teacher) (*models.Teacher, error)
	GetTeacher(ctx context.Context, id uuid.UUID) (*models.Teacher, error)
	EditTeacher(ctx context.Context,
		id uuid.UUID,
		name string,
		job models.TeacherJob,
		wage models.TeacherWage,
	) (*models.Teacher, error)

	SoftDeleteTeacher(ctx context.Context, id uuid.UUID) error
	RestoreTeacher(ctx context.Context, id uuid.UUID) error

	GetTeachers(ctx context.Context, showDeleted bool) ([]models.Teacher, error)
	GetTeachersByIDs(ctx context.Context, recordsIds []uuid.UUID, showDeleted bool) ([]models.Teacher, error)
	GetTeachersByYear(ctx context.Context, yearName int) ([]models.Teacher, error)

	GetTeachersActions(ctx context.Context) ([]models.TeacherAction, error)
	GetTeacherActions(ctx context.Context, id uuid.UUID) ([]models.TeacherAction, error)
	RevertTeacherAction(ctx context.Context, actionID uuid.UUID) error
}

// YearRepository интерфейс для работы с учебными годами
type YearRepository interface {
	InsertYear(ctx context.Context, year *models.Year) (*models.Year, error)
	GetYear(ctx context.Context, yearName int) (*models.Year, error)
	EditYear(
		ctx context.Context,
		name int,
		wageNormalHours int,
		extHourlyWageTier1 int,
		extHourlyWageTier2 int,
		extHourlyWageTier3 int,
		wageTolerance int,
	) (*models.Year, error)

	SoftDeleteYear(ctx context.Context, yearName int) error
	RestoreYear(ctx context.Context, yearName int) error

	GetYears(ctx context.Context, showDeleted bool) ([]models.Year, error)
	GetYearsByIDs(ctx context.Context, recordsIds []uuid.UUID, showDeleted bool) ([]models.Year, error)

	GetYearsActions(ctx context.Context) ([]models.YearAction, error)
	GetYearActions(ctx context.Context, yearName int) ([]models.YearAction, error)
	RevertYearAction(ctx context.Context, actionID uuid.UUID) error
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
