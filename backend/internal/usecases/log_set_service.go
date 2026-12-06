package usecases

import (
	"context"
	"fmt"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// LogStores хранилища логов всех доменов: откат LogSet проходит по каждому
type LogStores struct {
	Faculties       LogStore[models.FacultyData]
	Departments     LogStore[models.DepartmentData]
	Buildings       LogStore[models.BuildingData]
	Classrooms      LogStore[models.ClassroomData]
	Disciplines     LogStore[models.DisciplineData]
	Specializations LogStore[models.SpecializationData]
	Groups          LogStore[models.GroupData]
	Years           LogStore[models.YearData]
	Users           LogStore[models.UserData]
	YearTeachers    YearTeacherRepository // и для проверки часов после отката
	Records         RecordsRepository     // и для проверки часов после отката
	FileImports     LogStore[models.FileImportData]
	FileExports     LogStore[models.FileExportData]
	FileReports     LogStore[models.FileReportData]
}

// LogSetChanges изменения одной операции по доменам
type LogSetChanges struct {
	Faculties       []models.Log[models.FacultyData]
	Departments     []models.Log[models.DepartmentData]
	Buildings       []models.Log[models.BuildingData]
	Classrooms      []models.Log[models.ClassroomData]
	Disciplines     []models.Log[models.DisciplineData]
	Specializations []models.Log[models.SpecializationData]
	Groups          []models.Log[models.GroupData]
	Years           []models.Log[models.YearData]
	Users           []models.Log[models.UserData]
	YearTeachers    []models.Log[models.YearTeacherData]
	Records         []models.Log[models.RecordData]
	FileImports     []models.Log[models.FileImportData]
	FileExports     []models.Log[models.FileExportData]
	FileReports     []models.Log[models.FileReportData]
}

// domainReverter откатывает логи одного домена в LogSet logSetID
type domainReverter func(ctx context.Context, logSetID uuid.UUID) error

// LogSetService лента операций и их откат. Откат LogSet ставит каждой его сущности prev целиком,
// не проверяя, менялась ли она после: более поздние правки перезаписываются, но остаются в логе.
// Откат создания (prev = nil) ставит текущему состоянию deletedAt. Откат отката повторяет изменение.
// Откат, после которого у диспетчера года оказались бы часы в записях этого года, - models.ErrTeacherHasHours
type LogSetService struct {
	transactor  Transactor
	logSets     LogSetRepository
	stores      LogStores
	fileImports LogStore[models.FileImportData]
	reverters   []domainReverter
}

func NewLogSetService(transactor Transactor, logSets LogSetRepository, s LogStores) *LogSetService {
	return &LogSetService{
		transactor:  transactor,
		logSets:     logSets,
		stores:      s,
		fileImports: s.FileImports,
		reverters: []domainReverter{
			reverterOf(s.Faculties, markDeleted[models.FacultyData]),
			reverterOf(s.Departments, markDeleted[models.DepartmentData]),
			reverterOf(s.Buildings, markDeleted[models.BuildingData]),
			reverterOf(s.Classrooms, markDeleted[models.ClassroomData]),
			reverterOf(s.Disciplines, markDeleted[models.DisciplineData]),
			reverterOf(s.Specializations, markDeleted[models.SpecializationData]),
			reverterOf(s.Groups, markDeleted[models.GroupData]),
			reverterOf(s.Years, markDeleted[models.YearData]),
			reverterOf(s.Users, markDeleted[models.UserData]),
			reverterOf(s.YearTeachers, markDeleted[models.YearTeacherData]),
			reverterOf(s.Records, markDeleted[models.RecordData]),
			reverterOf(s.FileImports, markDeleted[models.FileImportData]),
			reverterOf(s.FileExports, markDeleted[models.FileExportData]),
			reverterOf(s.FileReports, markDeleted[models.FileReportData]),
		},
	}
}

// reverterOf откат домена: prev лога каждой сущности, а созданным сущностям uncreate от текущего состояния
func reverterOf[D any](store LogStore[D], uncreate func(D) D) domainReverter {
	return func(ctx context.Context, logSetID uuid.UUID) error {
		logs, err := store.GetLogsByLogSet(ctx, logSetID)
		if err != nil || len(logs) == 0 {
			return err
		}
		// у сущности один лог на LogSet, его prev - состояние до операции
		states := make(map[uuid.UUID]D, len(logs))
		var created []uuid.UUID
		for _, l := range logs {
			if prev, ok := l.Prev(); ok {
				states[l.EntityID()] = prev
			} else {
				created = append(created, l.EntityID())
			}
		}
		if len(created) > 0 {
			current, err := store.GetStates(ctx, created)
			if err != nil {
				return err
			}
			for _, id := range created {
				state, ok := current[id]
				if !ok {
					return fmt.Errorf("%w: entity %v from log set %v has no state", models.ErrCannotRevert, id, logSetID)
				}
				states[id] = uncreate(state)
			}
		}
		return store.SetStates(ctx, states)
	}
}

// GetLogSets лента операций года от новых к старым, с числом изменений; yearID nil - правки справочников
func (s *LogSetService) GetLogSets(ctx context.Context, yearID *uuid.UUID) ([]models.LogSetFeedItem, error) {
	return s.logSets.GetLogSetsByYear(ctx, yearID)
}

// GetLogSet операция и все её изменения во всех доменах
func (s *LogSetService) GetLogSet(ctx context.Context, id uuid.UUID) (*models.LogSet, *LogSetChanges, error) {
	logSet, err := s.logSets.GetLogSet(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	var c LogSetChanges
	st := s.stores
	for _, load := range []func() error{
		logsOf(ctx, st.Faculties, id, &c.Faculties),
		logsOf(ctx, st.Departments, id, &c.Departments),
		logsOf(ctx, st.Buildings, id, &c.Buildings),
		logsOf(ctx, st.Classrooms, id, &c.Classrooms),
		logsOf(ctx, st.Disciplines, id, &c.Disciplines),
		logsOf(ctx, st.Specializations, id, &c.Specializations),
		logsOf(ctx, st.Groups, id, &c.Groups),
		logsOf(ctx, st.Years, id, &c.Years),
		logsOf(ctx, st.Users, id, &c.Users),
		logsOf(ctx, st.YearTeachers, id, &c.YearTeachers),
		logsOf(ctx, st.Records, id, &c.Records),
		logsOf(ctx, st.FileImports, id, &c.FileImports),
		logsOf(ctx, st.FileExports, id, &c.FileExports),
		logsOf(ctx, st.FileReports, id, &c.FileReports),
	} {
		if err := load(); err != nil {
			return nil, nil, err
		}
	}
	return logSet, &c, nil
}

// logsOf загрузка логов одного домена в операции logSetID в dst
func logsOf[D any](ctx context.Context, store LogStore[D], logSetID uuid.UUID, dst *[]models.Log[D]) func() error {
	return func() error {
		logs, err := store.GetLogsByLogSet(ctx, logSetID)
		*dst = logs
		return err
	}
}

// Revert откатывает LogSet и возвращает LogSet отката. Операции над файлами перенаправляются:
// откат импорта и восстановления удаляет файл, откат удаления его восстанавливает
func (s *LogSetService) Revert(ctx context.Context, id uuid.UUID) (*models.LogSet, error) {
	target, err := s.logSets.GetLogSet(ctx, id)
	if err != nil {
		return nil, err
	}
	if target.Kind() == models.LogSetKindPasswordChange {
		return nil, fmt.Errorf("%w: password change cannot be reverted", models.ErrCannotRevert)
	}
	if !target.IsFileKind() {
		return s.revertAs(ctx, target, models.LogSetKindRevert)
	}
	return s.inTx(ctx, func(ctx context.Context) (*models.LogSet, error) {
		fileID, err := s.fileOf(ctx, target.ID())
		if err != nil {
			return nil, err
		}
		deleted, err := s.isFileDeleted(ctx, fileID)
		if err != nil {
			return nil, err
		}
		if target.Kind() == models.LogSetKindFileDelete {
			if !deleted {
				return nil, fmt.Errorf("%w: file %v is not deleted", models.ErrBadRequest, fileID)
			}
			return s.revertAs(ctx, target, models.LogSetKindFileRestore)
		}
		if deleted {
			return nil, fmt.Errorf("%w: file %v is already deleted", models.ErrBadRequest, fileID)
		}
		return s.revertAs(ctx, target, models.LogSetKindFileDelete)
	})
}

// inTx проверка и откат в одной транзакции: пишущие транзакции сериализует Transactor,
// поэтому между проверкой состояния файла и откатом его никто не изменит
func (s *LogSetService) inTx(ctx context.Context, fn func(ctx context.Context) (*models.LogSet, error)) (*models.LogSet, error) {
	var res *models.LogSet
	err := s.transactor.WithTx(ctx, func(ctx context.Context) error {
		var err error
		res, err = fn(ctx)
		return err
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// DeleteFile удаляет файл импорта вместе с его изменениями записей: откатывает LogSet его импорта. Созданные
// импортом записи помечаются удалёнными со своим распределением, сведённые возвращаются к состоянию до
// импорта. Справочники остаются. Нет файла - models.ErrFileNotFound
func (s *LogSetService) DeleteFile(ctx context.Context, fileID uuid.UUID) (*models.LogSet, error) {
	return s.inTx(ctx, func(ctx context.Context) (*models.LogSet, error) {
		history, err := s.fileHistory(ctx, fileID)
		if err != nil {
			return nil, err
		}
		if history[len(history)-1].New().DeletedAt() != nil {
			return nil, fmt.Errorf("%w: file %v is already deleted", models.ErrBadRequest, fileID)
		}
		for _, e := range history {
			if _, ok := e.Prev(); !ok {
				return s.revertAs(ctx, &e.LogSet, models.LogSetKindFileDelete)
			}
		}
		return nil, fmt.Errorf("%w: file %v has no import log", models.ErrCannotRevert, fileID)
	})
}

// RestoreFile восстанавливает файл импорта: откатывает LogSet его последнего удаления. Нет файла -
// models.ErrFileNotFound, в году уже есть другая живая шахматка - models.ErrLiveFileExists
func (s *LogSetService) RestoreFile(ctx context.Context, fileID uuid.UUID) (*models.LogSet, error) {
	return s.inTx(ctx, func(ctx context.Context) (*models.LogSet, error) {
		history, err := s.fileHistory(ctx, fileID)
		if err != nil {
			return nil, err
		}
		if history[len(history)-1].New().DeletedAt() == nil {
			return nil, fmt.Errorf("%w: file %v is not deleted", models.ErrBadRequest, fileID)
		}
		for i := len(history) - 1; i >= 0; i-- {
			prev, ok := history[i].Prev()
			if ok && prev.DeletedAt() == nil && history[i].New().DeletedAt() != nil {
				return s.revertAs(ctx, &history[i].LogSet, models.LogSetKindFileRestore)
			}
		}
		return nil, fmt.Errorf("%w: file %v has no delete log", models.ErrCannotRevert, fileID)
	})
}

// revertAs пишет LogSet вида kind, который откатывает target во всех доменах
func (s *LogSetService) revertAs(ctx context.Context, target *models.LogSet, kind models.LogSetKind) (*models.LogSet, error) {
	targetID := target.ID()
	logSet := models.NewLogSet(uuid.NewV7(), uuid.Nil(), kind, target.YearID(), &targetID)
	res, err := s.transactor.WithLogSet(ctx, logSet, func(ctx context.Context) error {
		for _, revert := range s.reverters {
			if err := revert(ctx, targetID); err != nil {
				return err
			}
		}
		return s.ensureHoursOnTeachers(ctx, target)
	})
	// откат пишет prev каждой сущности target, а у target она есть всегда: пустые LogSet не сохраняются
	if err == nil && res == nil {
		return nil, fmt.Errorf("revert of log set %v wrote nothing", targetID)
	}
	return res, err
}

// ensureHoursOnTeachers проверяет после отката target, что в затронутых им годах у диспетчеров нет часов
// в записях. Нарушить это может откат правки должности в составе года и откат записи к назначениям человека,
// который с тех пор стал в этом году диспетчером; откат создания записи часы не меняет
func (s *LogSetService) ensureHoursOnTeachers(ctx context.Context, target *models.LogSet) error {
	years := map[uuid.UUID]bool{}
	teacherLogs, err := s.stores.YearTeachers.GetLogsByLogSet(ctx, target.ID())
	if err != nil {
		return err
	}
	for _, l := range teacherLogs {
		years[l.New().YearID()] = true
	}
	recordLogs, err := s.stores.Records.GetLogsByLogSet(ctx, target.ID())
	if err != nil {
		return err
	}
	for _, l := range recordLogs {
		if _, ok := l.Prev(); !ok {
			continue
		}
		// записи LogSet - записи его года; у LogSet без года год берётся из записи
		if y := target.YearID(); y != nil {
			years[*y] = true
			continue
		}
		record, err := s.stores.Records.GetRecord(ctx, l.EntityID())
		if err != nil {
			return err
		}
		years[record.YearID()] = true
	}
	for yearID := range years {
		staff, err := s.stores.YearTeachers.GetYearTeachers(ctx, yearID)
		if err != nil {
			return err
		}
		var dispatchers []uuid.UUID
		for _, t := range staff {
			if !t.IsTeacher() {
				dispatchers = append(dispatchers, t.UserID())
			}
		}
		if err := ensureNoHours(ctx, s.stores.Records, yearID, dispatchers); err != nil {
			return err
		}
	}
	return nil
}

func (s *LogSetService) fileHistory(ctx context.Context, fileID uuid.UUID) ([]models.LogEntry[models.FileImportData], error) {
	history, err := s.fileImports.GetEntityLogs(ctx, fileID)
	if err != nil {
		return nil, err
	}
	if len(history) == 0 {
		return nil, models.ErrFileNotFound
	}
	return history, nil
}

// fileOf файл, который затрагивает операция над файлом
func (s *LogSetService) fileOf(ctx context.Context, logSetID uuid.UUID) (uuid.UUID, error) {
	logs, err := s.fileImports.GetLogsByLogSet(ctx, logSetID)
	if err != nil {
		return uuid.Nil(), err
	}
	if len(logs) != 1 {
		return uuid.Nil(), fmt.Errorf("%w: file log set %v touches %d files", models.ErrCannotRevert, logSetID, len(logs))
	}
	return logs[0].EntityID(), nil
}

func (s *LogSetService) isFileDeleted(ctx context.Context, fileID uuid.UUID) (bool, error) {
	states, err := s.fileImports.GetStates(ctx, []uuid.UUID{fileID})
	if err != nil {
		return false, err
	}
	state, ok := states[fileID]
	if !ok {
		return false, models.ErrFileNotFound
	}
	return state.DeletedAt() != nil, nil
}
