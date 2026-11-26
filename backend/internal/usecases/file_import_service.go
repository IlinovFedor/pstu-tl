package usecases

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// FileImportService загрузка РНК, удаление и восстановление файлов.
// Импорт, удаление и восстановление в одном году идут под мьютексом года и в одной транзакции
type FileImportService struct {
	transactor          Transactor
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

	// parse разбор файла; nil означает parseRNK. Подменяется в тестах
	parse func(data []byte, yearName int) (*rnkFile, error)

	yearLocksMu sync.Mutex
	yearLocks   map[int]*sync.Mutex
}

// lockYear берёт мьютекс года и возвращает функцию его освобождения
func (f *FileImportService) lockYear(yearName int) func() {
	f.yearLocksMu.Lock()
	if f.yearLocks == nil {
		f.yearLocks = map[int]*sync.Mutex{}
	}
	mu, ok := f.yearLocks[yearName]
	if !ok {
		mu = &sync.Mutex{}
		f.yearLocks[yearName] = mu
	}
	f.yearLocksMu.Unlock()

	mu.Lock()
	return mu.Unlock
}

// ImportFile загружает РНК в год. При любой ошибке возвращает nil.
//
// Разбор и проверка галочек идут до мьютекса года; поиск дубля, upsert справочников, сопоставление,
// запись файла, операции и записей, сохранение исходника идут под мьютексом в одной транзакции.
// Если транзакция не прошла после сохранения исходника, он удаляется. Distribution не читается и не меняется
func (f *FileImportService) ImportFile(ctx context.Context,
	yearName int,
	opts models.ImportOptions,
	data []byte,
	fileName string,
) (*models.FileImport, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	parse := f.parse
	if parse == nil {
		parse = parseRNK
	}
	file, err := parse(data, yearName)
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

	unlock := f.lockYear(yearName)
	defer unlock()

	fileID := uuid.NewV7()
	fileImport := models.NewFileImport(fileID, yearName, fileName, file.hash, opts, nil)
	fileStored := false
	err = f.transactor.WithTx(ctx, func(ctx context.Context) error {
		if _, err := f.yearRepo.GetYear(ctx, yearName); err != nil {
			return fmt.Errorf("failed to get year: %w", err)
		}
		_, errFind := f.fileRepo.GetFileImportByHash(ctx, yearName, fileImport.Hash())
		switch {
		case errFind == nil:
			return models.ErrDuplicateFileData
		case !errors.Is(errFind, models.ErrFileNotFound):
			return fmt.Errorf("failed to find file import by hash: %w", errFind)
		}

		rows, groupForms, err := f.resolveRows(ctx, file.rows)
		if err != nil {
			return err
		}
		records, err := f.recordsRepo.GetRecordsByYear(ctx, yearName, true)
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

		// файл до операции: операция ссылается на него
		if err := f.fileRepo.InsertFileImport(ctx, *fileImport); err != nil {
			return fmt.Errorf("failed to insert file import: %w", err)
		}
		op, err := f.operationRepo.InsertOperation(ctx,
			models.NewOperation(uuid.NewV7(), yearName, "", models.OperationKindImport, &fileID, nil))
		if err != nil {
			return fmt.Errorf("failed to insert operation: %w", err)
		}
		if err := f.applyImportPlan(ctx, plan, yearName, op.Id()); err != nil {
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

// upsertIfAny upsertBatch, пропускающий пустую пачку
func upsertIfAny[K comparable](ctx context.Context, items map[K]*K, upsert func(context.Context, []*K) ([]K, error)) error {
	if len(items) == 0 {
		return nil
	}
	return upsertBatch(ctx, items, importSelf[K], upsert)
}

// resolveRows сохраняет справочники строк пачками (факультеты, специальности и программы, кафедры,
// дисциплины, затем группы) и подставляет их id в строки. Возвращает и формы обучения групп файла
func (f *FileImportService) resolveRows(ctx context.Context, rows []rnkRow) ([]resolvedRow, map[uuid.UUID]models.StudyForm, error) {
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

	if err := upsertIfAny(ctx, faculties, f.facultyRepo.UpsertFaculties); err != nil {
		return nil, nil, fmt.Errorf("failed to upsert faculties: %w", err)
	}
	if err := upsertIfAny(ctx, specializations, f.specializationsRepo.UpsertSpecializations); err != nil {
		return nil, nil, fmt.Errorf("failed to upsert specializations: %w", err)
	}
	if err := upsertIfAny(ctx, departments, f.departmentRepo.UpsertDepartments); err != nil {
		return nil, nil, fmt.Errorf("failed to upsert departments: %w", err)
	}
	if err := upsertIfAny(ctx, disciplines, f.disciplineRepo.UpsertDisciplines); err != nil {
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
	if err := upsertIfAny(ctx, students, f.groupRepo.UpsertStudentGroups); err != nil {
		return nil, nil, fmt.Errorf("failed to upsert student groups: %w", err)
	}
	if err := upsertIfAny(ctx, postgraduates, f.groupRepo.UpsertPostgraduateGroups); err != nil {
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

// applyImportPlan создаёт новые записи и пишет действия изменений в операции operationID
func (f *FileImportService) applyImportPlan(ctx context.Context, plan *importPlan, yearName int, operationID uuid.UUID) error {
	if len(plan.create) > 0 {
		records := make([]*models.Record, 0, len(plan.create))
		for _, data := range plan.create {
			records = append(records, models.NewRecord(uuid.NewV7(), yearName, data))
		}
		if err := f.recordsRepo.InsertRecords(ctx, records, operationID); err != nil {
			return fmt.Errorf("failed to insert records: %w", err)
		}
	}
	if len(plan.changes) > 0 {
		actions := make([]*models.RecordAction, 0, len(plan.changes))
		for _, c := range plan.changes {
			actions = append(actions, models.NewRecordAction(uuid.NewV7(), operationID, c.recordID, nil, c.data))
		}
		if err := f.recordsRepo.ApplyRecordActions(ctx, actions); err != nil {
			return fmt.Errorf("failed to apply record actions: %w", err)
		}
	}
	return nil
}

func (f *FileImportService) GetFiles(ctx context.Context, year int, showDeleted bool) ([]models.FileImport, error) {
	return f.fileRepo.GetFilesImportsByYearName(ctx, showDeleted, year)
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

// DeleteFile удаляет последний действующий файл года (по id v7), иначе models.ErrCannotRevertAction.
// Операция «удаление файла» на каждой записи, которую трогал импорт, откатывает действие импорта:
// стек возвращается к состоянию до импорта вместе с более поздними правками Record. Если до импорта
// записи не было, она удаляется (deletedAt). Distribution не меняется
func (f *FileImportService) DeleteFile(ctx context.Context, id uuid.UUID) (*models.Operation, error) {
	var op *models.Operation
	err := f.inFileYear(ctx, id, func(ctx context.Context, file *models.FileImport) error {
		if file.DeletedAt() != nil {
			return fmt.Errorf("%w: file is already deleted", models.ErrCannotRevertAction)
		}
		active, err := f.fileRepo.GetFilesImportsByYearName(ctx, false, file.YearName())
		if err != nil {
			return fmt.Errorf("failed to get files: %w", err)
		}
		for _, other := range active {
			if other.Id().Compare(id) > 0 {
				return fmt.Errorf("%w: only the last active file of the year can be deleted", models.ErrCannotRevertAction)
			}
		}

		importOp, err := f.lastFileOperation(ctx, id, models.OperationKindImport)
		if err != nil {
			return err
		}
		reverted, err := f.recordsRepo.GetRecordActionsByOperation(ctx, importOp.Id())
		if err != nil {
			return fmt.Errorf("failed to get import actions: %w", err)
		}
		stacks, err := f.recordStacks(ctx, file.YearName(), reverted)
		if err != nil {
			return err
		}

		importOpID := importOp.Id()
		op, err = f.operationRepo.InsertOperation(ctx,
			models.NewOperation(uuid.NewV7(), file.YearName(), "", models.OperationKindFileDelete, &id, &importOpID))
		if err != nil {
			return fmt.Errorf("failed to insert operation: %w", err)
		}
		if err := f.applyReverts(ctx, file.YearName(), op.Id(), reverted, stacks); err != nil {
			return err
		}
		if err := f.fileRepo.SoftDeleteFileImport(ctx, id); err != nil {
			return fmt.Errorf("failed to delete file import: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return op, nil
}

// RestoreFile восстанавливает последний удалённый файл года, если после его удаления не загружали
// файлов и его записи не менялись, иначе models.ErrCannotRevertAction. Операция «восстановление»
// откатывает операцию удаления (redo)
func (f *FileImportService) RestoreFile(ctx context.Context, id uuid.UUID) (*models.Operation, error) {
	var op *models.Operation
	err := f.inFileYear(ctx, id, func(ctx context.Context, file *models.FileImport) error {
		if file.DeletedAt() == nil {
			return fmt.Errorf("%w: file is not deleted", models.ErrCannotRevertAction)
		}
		deleteOp, err := f.lastDeleteOperation(ctx, file)
		if err != nil {
			return err
		}

		reverted, err := f.recordsRepo.GetRecordActionsByOperation(ctx, deleteOp.Id())
		if err != nil {
			return fmt.Errorf("failed to get delete actions: %w", err)
		}
		stacks, err := f.recordStacks(ctx, file.YearName(), reverted)
		if err != nil {
			return err
		}
		for _, a := range reverted {
			if !stacks[a.RecordID()].IsOnTop(a.Id()) {
				return fmt.Errorf("%w: record %v changed after the deletion", models.ErrCannotRevertAction, a.RecordID())
			}
		}

		deleteOpID := deleteOp.Id()
		op, err = f.operationRepo.InsertOperation(ctx,
			models.NewOperation(uuid.NewV7(), file.YearName(), "", models.OperationKindFileRestore, &id, &deleteOpID))
		if err != nil {
			return fmt.Errorf("failed to insert operation: %w", err)
		}
		if err := f.applyReverts(ctx, file.YearName(), op.Id(), reverted, stacks); err != nil {
			return err
		}
		if err := f.fileRepo.RestoreFileImport(ctx, id); err != nil {
			return fmt.Errorf("failed to restore file import: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return op, nil
}

// lastDeleteOperation операция удаления файла, если её можно откатить: она последняя среди удалений
// ещё удалённых файлов года и после неё не было импортов
func (f *FileImportService) lastDeleteOperation(ctx context.Context, file *models.FileImport) (*models.Operation, error) {
	files, err := f.fileRepo.GetFilesImportsByYearName(ctx, true, file.YearName())
	if err != nil {
		return nil, fmt.Errorf("failed to get files: %w", err)
	}
	deleted := map[uuid.UUID]bool{}
	for _, fi := range files {
		if fi.DeletedAt() != nil {
			deleted[fi.Id()] = true
		}
	}
	ops, err := f.operationRepo.GetOperationsByYear(ctx, file.YearName())
	if err != nil {
		return nil, fmt.Errorf("failed to get operations: %w", err)
	}
	slices.SortFunc(ops, func(a, b models.Operation) int { return a.Id().Compare(b.Id()) })

	var deleteOp, lastDelete *models.Operation
	for i := range ops {
		fileID := ops[i].FileID()
		if ops[i].Kind() != models.OperationKindFileDelete || fileID == nil || !deleted[*fileID] {
			continue
		}
		lastDelete = &ops[i]
		if *fileID == file.Id() {
			deleteOp = &ops[i]
		}
	}
	if deleteOp == nil {
		return nil, fmt.Errorf("%w: no delete operation for file %v", models.ErrInvalidActionLog, file.Id())
	}
	if lastDelete.Id() != deleteOp.Id() {
		return nil, fmt.Errorf("%w: only the last deleted file of the year can be restored", models.ErrCannotRevertAction)
	}
	for _, o := range ops {
		if o.Kind() == models.OperationKindImport && o.Id().Compare(deleteOp.Id()) > 0 {
			return nil, fmt.Errorf("%w: files were imported after the deletion", models.ErrCannotRevertAction)
		}
	}
	return deleteOp, nil
}

func (f *FileImportService) GetHistoryByYear(ctx context.Context, year int) ([]models.FileImportAction, error) {
	return f.fileRepo.GetFilesImportsActionsByYearName(ctx, year)
}

func (f *FileImportService) GetHistoryByID(ctx context.Context, id uuid.UUID) ([]models.FileImportAction, error) {
	return f.fileRepo.GetFileImportActions(ctx, id)
}

// RevertAction откатывает последнее действие файла. Откат сводится к удалению (действие сделало файл
// действующим) или восстановлению (действие удалило файл), чтобы не обходить их правила
func (f *FileImportService) RevertAction(ctx context.Context, actionID uuid.UUID) (*models.Operation, error) {
	action, err := f.fileRepo.GetFileImportAction(ctx, actionID)
	if err != nil {
		return nil, err
	}
	actions, err := f.fileRepo.GetFileImportActions(ctx, action.FileImportID())
	if err != nil {
		return nil, fmt.Errorf("failed to get file actions: %w", err)
	}
	for _, a := range actions {
		if a.Id().Compare(actionID) > 0 {
			return nil, fmt.Errorf("%w: only the last action of the file can be reverted", models.ErrCannotRevertAction)
		}
	}
	if action.NewDeletedAt() == nil {
		return f.DeleteFile(ctx, action.FileImportID())
	}
	return f.RestoreFile(ctx, action.FileImportID())
}

// inFileYear выполняет fn под мьютексом года файла в одной транзакции; файл перечитывается под мьютексом
func (f *FileImportService) inFileYear(ctx context.Context, id uuid.UUID, fn func(ctx context.Context, file *models.FileImport) error) error {
	file, err := f.fileRepo.GetFileImport(ctx, id)
	if err != nil {
		return err
	}
	unlock := f.lockYear(file.YearName())
	defer unlock()

	return f.transactor.WithTx(ctx, func(ctx context.Context) error {
		file, err := f.fileRepo.GetFileImport(ctx, id)
		if err != nil {
			return err
		}
		return fn(ctx, file)
	})
}

// lastFileOperation последняя операция вида kind над файлом
func (f *FileImportService) lastFileOperation(ctx context.Context, fileID uuid.UUID, kind models.OperationKind) (*models.Operation, error) {
	ops, err := f.operationRepo.GetOperationsByFile(ctx, fileID)
	if err != nil {
		return nil, fmt.Errorf("failed to get file operations: %w", err)
	}
	var found *models.Operation
	for i := range ops {
		if ops[i].Kind() == kind && (found == nil || ops[i].Id().Compare(found.Id()) > 0) {
			found = &ops[i]
		}
	}
	if found == nil {
		return nil, fmt.Errorf("%w: file %v has no operation of kind %d", models.ErrUnknownOperation, fileID, kind)
	}
	return found, nil
}

// importRecordStack стек записи и её текущее состояние
type importRecordStack struct {
	*models.ActionStack[models.RecordData]
	current models.RecordData
}

// recordStacks стеки записей, которых касаются actions (не больше одного действия на запись)
func (f *FileImportService) recordStacks(ctx context.Context, yearName int, actions []models.RecordAction) (map[uuid.UUID]importRecordStack, error) {
	needed := map[uuid.UUID]bool{}
	for _, a := range actions {
		if needed[a.RecordID()] {
			return nil, fmt.Errorf("%w: record %v has several actions in operation %v",
				models.ErrInvalidActionLog, a.RecordID(), a.OperationID())
		}
		needed[a.RecordID()] = true
	}
	stacks := make(map[uuid.UUID]importRecordStack, len(needed))
	if len(needed) == 0 {
		return stacks, nil
	}

	yearActions, err := f.recordsRepo.GetRecordsActionsByYear(ctx, yearName)
	if err != nil {
		return nil, fmt.Errorf("failed to get record actions: %w", err)
	}
	byRecord := map[uuid.UUID][]models.RecordAction{}
	for _, a := range yearActions {
		if needed[a.RecordID()] {
			byRecord[a.RecordID()] = append(byRecord[a.RecordID()], a)
		}
	}
	records, err := f.recordsRepo.GetRecordsByYear(ctx, yearName, true)
	if err != nil {
		return nil, fmt.Errorf("failed to get records: %w", err)
	}

	for _, r := range records {
		if !needed[r.Id()] {
			continue
		}
		stack, err := models.NewRecordStack(byRecord[r.Id()])
		if err != nil {
			return nil, fmt.Errorf("record %v: %w", r.Id(), err)
		}
		stacks[r.Id()] = importRecordStack{ActionStack: stack, current: r.Data()}
	}
	for id := range needed {
		if _, ok := stacks[id]; !ok {
			return nil, fmt.Errorf("%w: %v", models.ErrUnknownRecord, id)
		}
	}
	return stacks, nil
}

// applyReverts на каждой записи откатывает её действие из reverted в операции operationID.
// Если стек опустеет, новое состояние это прежние данные записи с deletedAt. Откат, который
// возвращает записи ключ, занятый другой записью года, отклоняется целиком (ErrCannotRevertAction
// и ErrDuplicateRecordKey)
func (f *FileImportService) applyReverts(ctx context.Context, yearName int, operationID uuid.UUID, reverted []models.RecordAction, stacks map[uuid.UUID]importRecordStack) error {
	if len(reverted) == 0 {
		return nil
	}
	now := time.Now().UTC()
	actions := make([]*models.RecordAction, 0, len(reverted))
	var rekeyed []models.Record
	for _, a := range reverted {
		stack := stacks[a.RecordID()]
		data, ok, err := stack.StateBefore(a.Id())
		if err != nil {
			return fmt.Errorf("record %v: %w", a.RecordID(), err)
		}
		if !ok {
			data = stack.current
			data.SetDeletedAt(&now)
		}
		if data.Key() != stack.current.Key() {
			rekeyed = append(rekeyed, *models.NewRecord(a.RecordID(), yearName, data))
		}
		revertedID := a.Id()
		actions = append(actions, models.NewRecordAction(uuid.NewV7(), operationID, a.RecordID(), &revertedID, data))
	}
	if err := ensureUniqueKeys(ctx, f.recordsRepo, yearName, rekeyed); err != nil {
		return fmt.Errorf("%w: %w", models.ErrCannotRevertAction, err)
	}
	if err := f.recordsRepo.ApplyRecordActions(ctx, actions); err != nil {
		return fmt.Errorf("failed to apply record actions: %w", err)
	}
	return nil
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
