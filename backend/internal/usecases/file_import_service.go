package usecases

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// FileImportService загрузка РНК, удаление и восстановление файлов. Импорт идёт под мьютексами
// справочников и года, удаление и восстановление под мьютексом года (Locks), каждое в одной транзакции.
// Удаление и восстановление это откаты операций через HistoryService
type FileImportService struct {
	transactor          Transactor
	locks               *Locks
	yearRepo            YearRepository
	fileRepo            FileImportRepository
	disciplineRepo      DisciplineRepository
	facultyRepo         FacultyRepository
	specializationsRepo SpecializationRepository
	departmentRepo      DepartmentRepository
	groupRepo           GroupRepository
	recordsRepo         RecordsRepository
	operationRepo       OperationRepository
	storage             FileStorage
	history             *HistoryService

	// parse разбор файла; nil означает parseRNK. Подменяется в тестах
	parse func(data []byte, yearNumber int) (*rnkFile, error)
}

func NewFileImportService(
	transactor Transactor,
	locks *Locks,
	yearRepo YearRepository,
	fileRepo FileImportRepository,
	disciplineRepo DisciplineRepository,
	facultyRepo FacultyRepository,
	specializationsRepo SpecializationRepository,
	departmentRepo DepartmentRepository,
	groupRepo GroupRepository,
	recordsRepo RecordsRepository,
	operationRepo OperationRepository,
	storage FileStorage,
	history *HistoryService,
) *FileImportService {
	return &FileImportService{
		transactor:          transactor,
		locks:               locks,
		yearRepo:            yearRepo,
		fileRepo:            fileRepo,
		disciplineRepo:      disciplineRepo,
		facultyRepo:         facultyRepo,
		specializationsRepo: specializationsRepo,
		departmentRepo:      departmentRepo,
		groupRepo:           groupRepo,
		recordsRepo:         recordsRepo,
		operationRepo:       operationRepo,
		storage:             storage,
		history:             history,
	}
}

// ImportFile загружает РНК в год. При любой ошибке возвращает nil.
//
// Разбор и проверка галочек идут до блокировок; запись файла (занятый хеш: models.ErrDuplicateFileData
// из репозитория), upsert справочников, сопоставление, запись операций и записей, сохранение исходника
// идут под мьютексами справочников и года в одной транзакции.
// Импорт пишет две операции: справочники (OperationKindImportCatalogs, без года, с fileID; только если
// какой-то справочник создан или восстановлен) и импорт (файл и записи, с годом). Удаление файла
// откатывает только вторую, справочники остаются.
// Если транзакция не прошла после сохранения исходника, он удаляется. Distribution не читается и не меняется
func (f *FileImportService) ImportFile(ctx context.Context,
	yearID uuid.UUID,
	opts models.ImportOptions,
	data []byte,
	fileName string,
) (*models.FileImport, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	// номер года нужен разбору (год набора аспирантов); номер года не меняется, поэтому читается
	// до блокировок, под ними год проверяется ещё раз
	year, err := f.yearRepo.GetYear(ctx, yearID)
	if err != nil {
		return nil, fmt.Errorf("failed to get year: %w", err)
	}
	parse := f.parse
	if parse == nil {
		parse = parseRNK
	}
	file, err := parse(data, year.Name())
	if err != nil {
		return nil, err
	}
	if len(file.rows) == 0 {
		return nil, fmt.Errorf("%w: no records found", models.ErrInvalidFileData)
	}
	forms, err := file.studyForms()
	if err != nil {
		return nil, fmt.Errorf("%w: %w", models.ErrInvalidFileData, err)
	}
	for _, form := range opts.ZeroForms() {
		if !forms[form] {
			name, _ := form.String()
			return nil, fmt.Errorf("%w: study form %s is not in the file", models.ErrInvalidImportOptions, name)
		}
	}

	unlock := f.locks.CatalogsAndYear(yearID)
	defer unlock()

	fileID := uuid.NewV7()
	fileImport := models.NewFileImport(fileID, yearID, fileName, file.hash, opts, nil)
	fileStored := false
	err = f.transactor.WithTx(ctx, func(ctx context.Context) error {
		if _, err := f.yearRepo.GetYear(ctx, yearID); err != nil {
			return fmt.Errorf("failed to get year: %w", err)
		}
		// файл до операций: обе ссылаются на него, а действие создания файла на операцию импорта
		if err := f.fileRepo.InsertFileImport(ctx, *fileImport); err != nil {
			return fmt.Errorf("failed to insert file import: %w", err)
		}
		rows, groupForms, err := f.resolveRows(ctx, file.rows, f.catalogsOperation(fileID))
		if err != nil {
			return err
		}
		records, err := f.recordsRepo.GetRecordsByYear(ctx, yearID, true)
		if err != nil {
			return fmt.Errorf("failed to get records: %w", err)
		}
		if len(opts.ZeroForms()) > 0 {
			if err := f.addRecordGroupForms(ctx, records, groupForms); err != nil {
				return err
			}
		}
		plan, err := matchRecords(rows, records, groupForms, opts, time.Now().UTC())
		if err != nil {
			return err
		}

		op, err := f.operationRepo.InsertOperation(ctx,
			models.NewOperation(uuid.NewV7(), &yearID, "", models.OperationKindImport, &fileID, nil))
		if err != nil {
			return fmt.Errorf("failed to insert operation: %w", err)
		}
		created := models.NewFileImportAction(uuid.NewV7(), op.Id(), fileID, nil, nil)
		if err := f.fileRepo.ApplyFileImportActions(ctx, []*models.FileImportAction{created}); err != nil {
			return fmt.Errorf("failed to apply file actions: %w", err)
		}
		if err := f.applyImportPlan(ctx, plan, yearID, op.Id()); err != nil {
			return err
		}

		fileStored = true // хранилище может оставить файл и при ошибке
		if err := f.storage.CreateFile(fileID, data); err != nil {
			return fmt.Errorf("%w: %w", models.ErrCannotWriteFile, err)
		}
		return nil
	})
	if err != nil {
		if fileStored {
			if errDelete := f.storage.DeleteFile(fileID); errDelete != nil {
				err = errors.Join(err, errDelete)
			}
		}
		return nil, err
	}
	return fileImport, nil
}

// importGroupRefs справочники группы РНК, нужные для её upsert
type importGroupRefs struct {
	faculty        *models.Faculty
	specialization *models.Specialization
	department     *models.Department
}

func importSelf[T any](v *T) *T {
	return v
}

// catalogsOperation операция справочников импорта файла fileID: создаётся при первом вызове, то есть
// только когда upsert что-то пишет (пустой операции нет, как у BatchEdit)
func (f *FileImportService) catalogsOperation(fileID uuid.UUID) LazyOperation {
	var op *models.Operation
	return func(ctx context.Context) (uuid.UUID, error) {
		if op != nil {
			return op.Id(), nil
		}
		saved, err := f.operationRepo.InsertOperation(ctx,
			models.NewOperation(uuid.NewV7(), nil, "", models.OperationKindImportCatalogs, &fileID, nil))
		if err != nil {
			return uuid.Nil(), fmt.Errorf("failed to insert catalogs operation: %w", err)
		}
		op = saved
		return op.Id(), nil
	}
}

// upsertIfAny upsertBatch, пропускающий пустую пачку; созданные и восстановленные справочники
// получают действия в операции operation
func upsertIfAny[K comparable](ctx context.Context, items map[K]*K, operation LazyOperation,
	upsert func(context.Context, []*K, LazyOperation) ([]K, error),
) error {
	if len(items) == 0 {
		return nil
	}
	return upsertBatch(ctx, items, importSelf[K], func(ctx context.Context, batch []*K) ([]K, error) {
		return upsert(ctx, batch, operation)
	})
}

// resolveRows сохраняет справочники строк пачками (факультеты, специальности и программы, кафедры,
// дисциплины, затем группы) под операцией справочников operation и подставляет их id в строки.
// Возвращает и формы обучения групп файла
func (f *FileImportService) resolveRows(ctx context.Context, rows []rnkRow, operation LazyOperation) ([]resolvedRow, map[uuid.UUID]models.StudyForm, error) {
	faculties := map[models.Faculty]*models.Faculty{}
	specializations := map[models.Specialization]*models.Specialization{}
	departments := map[models.Department]*models.Department{}
	disciplines := map[models.Discipline]*models.Discipline{}
	rowDisciplines := make([]*models.Discipline, len(rows))
	refs := map[rnkGroup]importGroupRefs{}
	for i, row := range rows {
		rowDisciplines[i] = intern(disciplines, models.NewDiscipline(uuid.Nil(), row.discipline, nil))
		for _, g := range row.groups {
			if _, ok := refs[g]; ok {
				continue
			}
			r := importGroupRefs{specialization: intern(specializations, models.NewSpecialization(uuid.Nil(), g.specialization, nil))}
			if g.isPostgraduate() {
				r.department = intern(departments, models.NewDepartment(uuid.Nil(), g.department, nil))
			} else {
				r.faculty = intern(faculties, models.NewFaculty(uuid.Nil(), g.faculty, nil))
			}
			refs[g] = r
		}
	}

	if err := upsertIfAny(ctx, faculties, operation, f.facultyRepo.UpsertFaculties); err != nil {
		return nil, nil, fmt.Errorf("failed to upsert faculties: %w", err)
	}
	if err := upsertIfAny(ctx, specializations, operation, f.specializationsRepo.UpsertSpecializations); err != nil {
		return nil, nil, fmt.Errorf("failed to upsert specializations: %w", err)
	}
	if err := upsertIfAny(ctx, departments, operation, f.departmentRepo.UpsertDepartments); err != nil {
		return nil, nil, fmt.Errorf("failed to upsert departments: %w", err)
	}
	if err := upsertIfAny(ctx, disciplines, operation, f.disciplineRepo.UpsertDisciplines); err != nil {
		return nil, nil, fmt.Errorf("failed to upsert disciplines: %w", err)
	}

	// группы ссылаются на справочники, поэтому их ключи строятся после upsert справочников
	students := map[models.StudentGroup]*models.StudentGroup{}
	postgraduates := map[models.PostgraduateGroup]*models.PostgraduateGroup{}
	groups := make(map[rnkGroup]models.Group, len(refs))
	for g, r := range refs {
		if g.isPostgraduate() {
			groups[g] = intern(postgraduates, models.NewPostgraduateGroup(
				uuid.Nil(), r.specialization.Id(), r.department.Id(), g.snr, g.yearOfEnrollment, nil))
		} else {
			groups[g] = intern(students, models.NewStudentGroup(
				uuid.Nil(), r.faculty.Id(), r.specialization.Id(), g.yearOfEnrollment, g.sequenceNumber, g.groupType, nil))
		}
	}
	if err := upsertIfAny(ctx, students, operation, f.groupRepo.UpsertStudentGroups); err != nil {
		return nil, nil, fmt.Errorf("failed to upsert student groups: %w", err)
	}
	if err := upsertIfAny(ctx, postgraduates, operation, f.groupRepo.UpsertPostgraduateGroups); err != nil {
		return nil, nil, fmt.Errorf("failed to upsert postgraduate groups: %w", err)
	}

	forms := map[uuid.UUID]models.StudyForm{}
	resolved := make([]resolvedRow, 0, len(rows))
	for i, row := range rows {
		subgroups := make([]models.GroupsSubgroups, 0, len(row.groups))
		seen := map[uuid.UUID]bool{}
		for _, g := range row.groups {
			group := groups[g]
			form, err := group.GroupType().StudyForm()
			if err != nil {
				return nil, nil, err
			}
			forms[group.Id()] = form
			if seen[group.Id()] {
				continue
			}
			seen[group.Id()] = true
			subgroups = append(subgroups, models.NewGroupsSubgroups(group.Id(), models.SubgroupTypeBoth))
		}
		data := models.NewRecordData(row.term, row.section, rowDisciplines[i].Id(), subgroups,
			row.workType, row.laborHours, row.plan, nil)
		resolved = append(resolved, resolvedRow{rnkRow: row, data: data})
	}
	return resolved, forms, nil
}

// addRecordGroupForms дописывает формы обучения групп записей, которых нет в файле. Группа
// неизвестного типа пропускается: такая запись галочкой не обнуляется
func (f *FileImportService) addRecordGroupForms(ctx context.Context, records []models.Record, forms map[uuid.UUID]models.StudyForm) error {
	var ids []uuid.UUID
	for _, r := range records {
		for _, g := range r.Groups() {
			if _, ok := forms[g.GroupID()]; !ok && !slices.Contains(ids, g.GroupID()) {
				ids = append(ids, g.GroupID())
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	groups, err := f.groupRepo.GetGroupsByIDs(ctx, ids, true)
	if err != nil {
		return fmt.Errorf("failed to get groups: %w", err)
	}
	for _, g := range groups {
		if form, err := g.GroupType().StudyForm(); err == nil {
			forms[g.Id()] = form
		}
	}
	return nil
}

// applyImportPlan создаёт новые записи и пишет действия изменений в операции operationID через recordWriter
func (f *FileImportService) applyImportPlan(ctx context.Context, plan *importPlan, yearID uuid.UUID, operationID uuid.UUID) error {
	records := make([]*models.Record, 0, len(plan.create))
	for _, data := range plan.create {
		records = append(records, models.NewRecord(uuid.NewV7(), yearID, data))
	}
	actions := make([]*models.RecordAction, 0, len(plan.changes))
	for _, c := range plan.changes {
		actions = append(actions, models.NewRecordAction(uuid.NewV7(), operationID, c.recordID, nil, c.data))
	}
	return recordWriter{repo: f.recordsRepo}.write(ctx, operationID, records, actions)
}

func (f *FileImportService) GetFiles(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.FileImport, error) {
	return f.fileRepo.GetFileImportsByYear(ctx, showDeleted, yearID)
}

func (f *FileImportService) GetFile(ctx context.Context, id uuid.UUID) (*models.FileImport, error) {
	return f.fileRepo.GetFileImport(ctx, id)
}

func (f *FileImportService) GetFileData(ctx context.Context, id uuid.UUID) ([]byte, string, error) {
	data, err := f.storage.GetFile(id)
	if err != nil {
		return nil, "", fmt.Errorf("cannot get file data: %w", err)
	}
	fileImport, err := f.fileRepo.GetFileImport(ctx, id)
	if err != nil {
		return nil, "", err
	}
	return data, fileImport.Name(), nil
}

// DeleteFile удаляет файл: Revert с force операции последнего действия файла. Это операция импорта
// или последняя операция цепочки откатов, оставившая файл живым (у операции только один откат, поэтому
// повторное удаление после восстановления откатывает восстановление). Каждая запись, которую трогал
// импорт, возвращается к состоянию до импорта вместе с более поздними правками; записи, созданные
// импортом, удаляются (deletedAt); файл получает deletedAt в той же операции. Distribution не меняется.
// Без force возвращает *models.RevertConflict, если записи файла меняли после импорта: клиент
// показывает предупреждение о затираемых правках и повторяет запрос с force
func (f *FileImportService) DeleteFile(ctx context.Context, id uuid.UUID, force bool) (*models.Operation, error) {
	return f.inFileYear(ctx, id, func(ctx context.Context, file *models.FileImport, actions []models.FileImportAction) (*models.Operation, error) {
		if file.DeletedAt() != nil {
			return nil, fmt.Errorf("%w: file is already deleted", models.ErrCannotRevertAction)
		}
		if len(actions) == 0 {
			return nil, fmt.Errorf("%w: file %v has no import action", models.ErrInvalidActionLog, id)
		}
		return f.history.revert(ctx, actions[len(actions)-1].OperationID(), force, models.OperationKindFileDelete)
	})
}

// RestoreFile восстанавливает удалённый файл: Revert операции, которая его удалила (redo удаления).
// Без force возвращает *models.RevertConflict, если записи файла меняли после удаления
func (f *FileImportService) RestoreFile(ctx context.Context, id uuid.UUID, force bool) (*models.Operation, error) {
	return f.inFileYear(ctx, id, func(ctx context.Context, file *models.FileImport, actions []models.FileImportAction) (*models.Operation, error) {
		if file.DeletedAt() == nil || len(actions) == 0 {
			return nil, fmt.Errorf("%w: file is not deleted", models.ErrCannotRevertAction)
		}
		last := actions[len(actions)-1]
		if last.NewDeletedAt() == nil {
			return nil, fmt.Errorf("%w: last action of file %v does not delete it", models.ErrInvalidActionLog, id)
		}
		return f.history.revert(ctx, last.OperationID(), force, models.OperationKindFileRestore)
	})
}

// inFileYear выполняет fn под мьютексом года файла в одной транзакции; файл и его лог (по id, по
// возрастанию) перечитываются под мьютексом
func (f *FileImportService) inFileYear(ctx context.Context, id uuid.UUID,
	fn func(ctx context.Context, file *models.FileImport, actions []models.FileImportAction) (*models.Operation, error),
) (*models.Operation, error) {
	file, err := f.fileRepo.GetFileImport(ctx, id)
	if err != nil {
		return nil, err
	}
	unlock := f.locks.Year(file.YearID())
	defer unlock()

	var res *models.Operation
	err = f.transactor.WithTx(ctx, func(ctx context.Context) error {
		file, err := f.fileRepo.GetFileImport(ctx, id)
		if err != nil {
			return err
		}
		actions, err := f.fileRepo.GetFileImportActionsByIDs(ctx, []uuid.UUID{id})
		if err != nil {
			return fmt.Errorf("failed to get file actions: %w", err)
		}
		slices.SortFunc(actions, func(a, b models.FileImportAction) int { return a.Id().Compare(b.Id()) })
		res, err = fn(ctx, file, actions)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// intern возвращает уже известный объект с тем же значением или запоминает новый
func intern[T comparable](m map[T]*T, v *T) *T {
	if ref, ok := m[*v]; ok {
		return ref
	}
	m[*v] = v
	return v
}

// upsertBatch отправляет все значения map одной пачкой. Репозиторий обязан вернуть результаты
// в том же порядке, что и входные данные: i-й результат записывается в i-й переданный объект
func upsertBatch[K comparable, M any](
	ctx context.Context,
	items map[K]*K,
	model func(*K) *M,
	upsert func(context.Context, []*M) ([]M, error),
) error {
	batch := make([]*M, 0, len(items))
	for _, item := range items {
		batch = append(batch, model(item))
	}

	upserted, err := upsert(ctx, batch)
	if err != nil {
		return err
	}
	if len(upserted) != len(batch) {
		return fmt.Errorf("repository returned %d items, expected %d", len(upserted), len(batch))
	}
	for i := range batch {
		*batch[i] = upserted[i]
	}
	return nil
}
