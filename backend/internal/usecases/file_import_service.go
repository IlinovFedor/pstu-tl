//go:build ignore

// Выключено: импорт РНК переписывается под шахматку

package usecases

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/rnk"
)

// FileImportService загрузка РНК, удаление и восстановление файлов.
// Импорт, удаление и восстановление в одном году идут под мьютексом года (LogSetService.lockYear) и в одной транзакции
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
	logSets             *LogSetService
	storage             FileStorage

	// parse разбор файла; nil означает rnk.Parse. Подменяется в тестах
	parse func(data []byte, yearName int) (*rnk.File, error)
}

// ImportFile загружает РНК в год и возвращает файл и LogSet импорта года. При любой ошибке возвращает nil.
//
// Одна транзакция, две операции. Справочники и группы идут в LogSet вида Create без года (лента
// справочников); если ничего нового не создано, этот LogSet не пишется. Файл и записи идут в LogSet
// вида Import года, поэтому удаление файла откатывает только записи, а справочники остаются.
// Проверка опций и разбор идут до мьютекса года, остальное под ним. Если транзакция не прошла после
// сохранения исходника, он удаляется. Распределение не читается и не меняется
func (f *FileImportService) ImportFile(ctx context.Context,
	yearID uuid.UUID,
	opts models.ImportOptions,
	data []byte,
	fileName string,
) (*models.FileImport, *models.LogSet, error) {
	if err := validateImportOptions(opts); err != nil {
		return nil, nil, err
	}
	year, err := f.yearRepo.GetYear(ctx, yearID)
	if err != nil {
		return nil, nil, err
	}
	parse := f.parse
	if parse == nil {
		parse = rnk.Parse
	}
	file, err := parse(data, year.Name())
	if err != nil {
		return nil, nil, err
	}
	if len(file.Rows) == 0 {
		return nil, nil, fmt.Errorf("%w: no records found", models.ErrInvalidFileData)
	}
	forms, err := file.StudyForms()
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", models.ErrInvalidFileData, err)
	}
	for _, form := range opts.ZeroForms() {
		if !forms[form] {
			return nil, nil, fmt.Errorf("%w: study form %d is not in the file", models.ErrInvalidImportOptions, form)
		}
	}

	defer f.logSets.lockYear(yearID)()

	fileImport := models.NewFileImport(uuid.NewV7(), yearID, models.NewFileImportData(fileName, file.Hash, opts, nil))
	fileStored := false
	var logSet *models.LogSet
	err = f.transactor.WithTx(ctx, func(ctx context.Context) error {
		existing, errFind := f.fileRepo.GetFileImportByHash(ctx, yearID, file.Hash)
		switch {
		case errFind == nil: // в том числе удалённый: его нужно восстановить
			return fmt.Errorf("%w: file %v", models.ErrDuplicateFileData, existing.ID())
		case !errors.Is(errFind, models.ErrFileNotFound):
			return fmt.Errorf("failed to find file import by hash: %w", errFind)
		}

		rows, groupForms, err := f.resolveCatalogs(ctx, file.Rows)
		if err != nil {
			return err
		}

		logSet, err = inLogSet(ctx, f.transactor, models.LogSetKindImport, &yearID, func(ctx context.Context) error {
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

			if err := f.fileRepo.InsertFileImport(ctx, fileImport); err != nil {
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

// resolveCatalogs upsert справочников и групп строк в своём LogSet без года. LogSet, в котором
// ничего не создано, откатывается: найденные сущности логов не пишут, и id в строках остаются верными
func (f *FileImportService) resolveCatalogs(ctx context.Context, rows []rnk.Row) ([]resolvedRow, map[uuid.UUID]models.StudyForm, error) {
	var resolved []resolvedRow
	var forms map[uuid.UUID]models.StudyForm
	logSet := models.NewLogSet(uuid.NewV7(), uuid.Nil(), models.LogSetKindCreate, nil, nil)
	_, err := f.transactor.WithLogSet(ctx, logSet, func(ctx context.Context) error {
		var err error
		resolved, forms, err = f.resolveRows(ctx, rows)
		if err != nil {
			return err
		}
		created, err := f.catalogsCreated(ctx, logSet.ID())
		if err != nil {
			return err
		}
		if !created {
			return errNothingChanged
		}
		return nil
	})
	if err != nil && !errors.Is(err, errNothingChanged) {
		return nil, nil, err
	}
	return resolved, forms, nil
}

// catalogsCreated создал ли upsert справочников хоть одну сущность в LogSet logSetID
func (f *FileImportService) catalogsCreated(ctx context.Context, logSetID uuid.UUID) (bool, error) {
	counts := []func() (int, error){
		logCount(ctx, f.facultyRepo, logSetID),
		logCount(ctx, f.specializationsRepo, logSetID),
		logCount(ctx, f.departmentRepo, logSetID),
		logCount(ctx, f.disciplineRepo, logSetID),
		logCount(ctx, f.groupRepo, logSetID),
	}
	for _, count := range counts {
		n, err := count()
		if err != nil {
			return false, err
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

func logCount[D any](ctx context.Context, store LogStore[D], logSetID uuid.UUID) func() (int, error) {
	return func() (int, error) {
		logs, err := store.GetLogsByLogSet(ctx, logSetID)
		return len(logs), err
	}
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
func (f *FileImportService) resolveRows(ctx context.Context, rows []rnk.Row) ([]resolvedRow, map[uuid.UUID]models.StudyForm, error) {
	faculties := map[models.Faculty]*models.Faculty{}
	specializations := map[models.Specialization]*models.Specialization{}
	departments := map[models.Department]*models.Department{}
	disciplines := map[models.Discipline]*models.Discipline{}
	rowDisciplines := make([]*models.Discipline, len(rows))
	refs := map[rnk.Group]importGroupRefs{}
	for i, row := range rows {
		rowDisciplines[i] = intern(disciplines, models.NewDiscipline(uuid.Nil(), models.NewDisciplineData(row.Discipline, nil)))
		for _, g := range row.Groups {
			if _, ok := refs[g]; ok {
				continue
			}
			r := importGroupRefs{specialization: intern(specializations,
				models.NewSpecialization(uuid.Nil(), models.NewSpecializationData(g.Specialization, nil)))}
			if g.IsPostgraduate() {
				r.department = intern(departments, models.NewDepartment(uuid.Nil(), models.NewDepartmentData(g.Department, nil)))
			} else {
				r.faculty = intern(faculties, models.NewFaculty(uuid.Nil(), models.NewFacultyData(g.Faculty, nil)))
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

	groups, err := f.upsertGroups(ctx, refs)
	if err != nil {
		return nil, nil, err
	}

	forms := map[uuid.UUID]models.StudyForm{}
	resolved := make([]resolvedRow, 0, len(rows))
	for i, row := range rows {
		subgroups := make([]models.GroupSubgroup, 0, len(row.Groups))
		seen := map[uuid.UUID]bool{}
		for _, g := range row.Groups {
			group := groups[g]
			form, err := group.GroupType().StudyForm()
			if err != nil {
				return nil, nil, err
			}
			forms[group.ID()] = form
			if seen[group.ID()] {
				continue
			}
			seen[group.ID()] = true
			subgroups = append(subgroups, models.NewGroupSubgroup(group.ID(), models.SubgroupTypeBoth))
		}
		data := models.NewRecordData(row.Term, rowDisciplines[i].ID(), subgroups,
			row.WorkType, row.LaborHours, row.Plan, nil)
		resolved = append(resolved, resolvedRow{Row: row, data: data})
	}
	return resolved, forms, nil
}

// upsertGroups сохраняет группы файла одной пачкой. Группы ссылаются на справочники, поэтому строятся
// после их upsert. Группы РНК с одинаковыми справочниками (разный регистр имён) дают одну группу
func (f *FileImportService) upsertGroups(ctx context.Context, refs map[rnk.Group]importGroupRefs) (map[rnk.Group]*models.Group, error) {
	type groupKey struct {
		specializationID uuid.UUID
		facultyID        uuid.UUID
		departmentID     uuid.UUID
		snr              string
		yearOfEnrollment int
		sequenceNumber   int
		groupType        models.GroupType
	}
	unique := map[groupKey]*models.Group{}
	var batch []*models.Group
	groups := make(map[rnk.Group]*models.Group, len(refs))
	for g, r := range refs {
		k := groupKey{specializationID: r.specialization.ID(), snr: g.SNR, yearOfEnrollment: g.YearOfEnrollment,
			sequenceNumber: g.SequenceNumber, groupType: g.GroupType}
		var data models.GroupData
		if g.IsPostgraduate() {
			k.departmentID = r.department.ID()
			data = models.NewPostgraduateGroupData(k.specializationID, g.YearOfEnrollment,
				models.NewPostgraduateGroupFields(k.departmentID, g.SNR), nil)
		} else {
			k.facultyID = r.faculty.ID()
			var err error
			data, err = models.NewStudentGroupData(k.specializationID, g.YearOfEnrollment, g.GroupType,
				models.NewStudentGroupFields(k.facultyID, g.SequenceNumber), nil)
			if err != nil {
				return nil, err
			}
		}
		group, ok := unique[k]
		if !ok {
			group = models.NewGroup(uuid.Nil(), data)
			unique[k] = group
			batch = append(batch, group)
		}
		groups[g] = group
	}
	if len(batch) == 0 {
		return groups, nil
	}

	upserted, err := f.groupRepo.UpsertGroups(ctx, batch)
	if err != nil {
		return nil, fmt.Errorf("failed to upsert groups: %w", err)
	}
	if len(upserted) != len(batch) {
		return nil, fmt.Errorf("repository returned %d groups, expected %d", len(upserted), len(batch))
	}
	for i := range batch {
		*batch[i] = upserted[i]
	}
	return groups, nil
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
			forms[g.ID()] = form
		}
	}
	return nil
}

// applyImportPlan создаёт новые записи и меняет состояние существующих в текущем LogSet
func (f *FileImportService) applyImportPlan(ctx context.Context, plan *importPlan, yearID uuid.UUID) error {
	if len(plan.create) > 0 {
		records := make([]*models.Record, 0, len(plan.create))
		for _, data := range plan.create {
			records = append(records, models.NewRecord(uuid.NewV7(), yearID, data))
		}
		if err := f.recordsRepo.InsertRecords(ctx, records); err != nil {
			return fmt.Errorf("failed to insert records: %w", err)
		}
	}
	if len(plan.changes) > 0 {
		states := make(map[uuid.UUID]models.RecordData, len(plan.changes))
		for _, c := range plan.changes {
			states[c.recordID] = c.data
		}
		if err := f.recordsRepo.SetStates(ctx, states); err != nil {
			return fmt.Errorf("failed to set record states: %w", err)
		}
	}
	return nil
}

func (f *FileImportService) GetFiles(ctx context.Context, yearID uuid.UUID, showDeleted bool) ([]models.FileImport, error) {
	return f.fileRepo.GetFileImportsByYear(ctx, yearID, showDeleted)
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

// DeleteFile удаляет файл вместе с его изменениями записей и справочников: откатывает LogSet импорта.
// Более поздние правки этих сущностей перезаписываются, но остаются в логе
func (f *FileImportService) DeleteFile(ctx context.Context, id uuid.UUID) (*models.LogSet, error) {
	return f.logSets.DeleteFile(ctx, id)
}

// RestoreFile восстанавливает файл: откатывает LogSet его последнего удаления
func (f *FileImportService) RestoreFile(ctx context.Context, id uuid.UUID) (*models.LogSet, error) {
	return f.logSets.RestoreFile(ctx, id)
}

// GetHistory история файла: импорт, удаления и восстановления
func (f *FileImportService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.FileImportData], error) {
	return f.fileRepo.GetEntityLogs(ctx, id)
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

// validateImportOptions проверяет режим и галочки без учёта содержимого файла. Галочку на форму,
// которой нет в файле, проверяет ImportFile после разбора
func validateImportOptions(o models.ImportOptions) error {
	switch o.Mode() {
	case models.ImportModeReplace:
	case models.ImportModeIncrement:
		if len(o.ZeroForms()) > 0 {
			return fmt.Errorf("%w: zero forms are not allowed in increment mode", models.ErrInvalidImportOptions)
		}
	default:
		return fmt.Errorf("%w: unknown mode %d", models.ErrInvalidImportOptions, o.Mode())
	}
	for _, f := range o.ZeroForms() {
		switch f {
		case models.StudyFormFullTime, models.StudyFormPartTime, models.StudyFormPostgraduate:
		default:
			return fmt.Errorf("%w: unknown study form %d", models.ErrInvalidImportOptions, f)
		}
	}
	return nil
}
