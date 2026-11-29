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

	// parse разбор файла; nil означает parseRNK. Подменяется в тестах
	parse func(data []byte, yearName int) (*rnkFile, error)
}

// ImportFile загружает РНК в год одним LogSet вида Import. При любой ошибке возвращает nil.
//
// Проверка опций и разбор идут до мьютекса года; поиск дубля, upsert справочников, сопоставление,
// запись файла и записей, сохранение исходника идут под мьютексом в одном LogSet.
// Если LogSet не записался после сохранения исходника, он удаляется. Распределение не читается и не меняется
func (f *FileImportService) ImportFile(ctx context.Context,
	yearID uuid.UUID,
	opts models.ImportOptions,
	data []byte,
	fileName string,
) (*models.FileImport, error) {
	if err := validateImportOptions(opts); err != nil {
		return nil, err
	}
	year, err := f.yearRepo.GetYear(ctx, yearID)
	if err != nil {
		return nil, err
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
			return nil, fmt.Errorf("%w: study form %d is not in the file", models.ErrInvalidImportOptions, form)
		}
	}

	defer f.logSets.lockYear(yearID)()

	fileImport := models.NewFileImport(uuid.NewV7(), yearID, models.NewFileImportData(fileName, file.hash, opts, nil))
	fileStored := false
	_, err = inLogSet(ctx, f.transactor, models.LogSetKindImport, &yearID, func(ctx context.Context) error {
		_, errFind := f.fileRepo.GetFileImportByHash(ctx, yearID, file.hash)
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
	if err != nil {
		if fileStored {
			if errDelete := f.storage.DeleteFile(fileImport.ID()); errDelete != nil {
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
		rowDisciplines[i] = intern(disciplines, models.NewDiscipline(uuid.Nil(), models.NewDisciplineData(row.discipline, nil)))
		for _, g := range row.groups {
			if _, ok := refs[g]; ok {
				continue
			}
			r := importGroupRefs{specialization: intern(specializations,
				models.NewSpecialization(uuid.Nil(), models.NewSpecializationData(g.specialization, nil)))}
			if g.isPostgraduate() {
				r.department = intern(departments, models.NewDepartment(uuid.Nil(), models.NewDepartmentData(g.department, nil)))
			} else {
				r.faculty = intern(faculties, models.NewFaculty(uuid.Nil(), models.NewFacultyData(g.faculty, nil)))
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
		subgroups := make([]models.GroupSubgroup, 0, len(row.groups))
		seen := map[uuid.UUID]bool{}
		for _, g := range row.groups {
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
		data := models.NewRecordData(row.term, rowDisciplines[i].ID(), subgroups,
			row.workType, row.laborHours, row.plan, nil)
		resolved = append(resolved, resolvedRow{rnkRow: row, data: data})
	}
	return resolved, forms, nil
}

// upsertGroups сохраняет группы файла одной пачкой. Группы ссылаются на справочники, поэтому строятся
// после их upsert. Группы РНК с одинаковыми справочниками (разный регистр имён) дают одну группу
func (f *FileImportService) upsertGroups(ctx context.Context, refs map[rnkGroup]importGroupRefs) (map[rnkGroup]*models.Group, error) {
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
	groups := make(map[rnkGroup]*models.Group, len(refs))
	for g, r := range refs {
		k := groupKey{specializationID: r.specialization.ID(), snr: g.snr, yearOfEnrollment: g.yearOfEnrollment,
			sequenceNumber: g.sequenceNumber, groupType: g.groupType}
		var data models.GroupData
		if g.isPostgraduate() {
			k.departmentID = r.department.ID()
			data = models.NewPostgraduateGroupData(k.specializationID, g.yearOfEnrollment,
				models.NewPostgraduateGroupFields(k.departmentID, g.snr), nil)
		} else {
			k.facultyID = r.faculty.ID()
			var err error
			data, err = models.NewStudentGroupData(k.specializationID, g.yearOfEnrollment, g.groupType,
				models.NewStudentGroupFields(k.facultyID, g.sequenceNumber), nil)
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
