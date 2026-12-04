package usecases

import (
	"context"
	"fmt"
	"sync"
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
	Records         RecordsRepository // и для проверки часов после отката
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
	Records         []models.Log[models.RecordData]
	FileImports     []models.Log[models.FileImportData]
	FileExports     []models.Log[models.FileExportData]
	FileReports     []models.Log[models.FileReportData]
}

// domainReverter откатывает логи одного домена в LogSet logSetID
type domainReverter func(ctx context.Context, logSetID uuid.UUID) error

// LogSetService лента операций и их откат. Откат LogSet ставит каждой его сущности prev целиком,
// не проверяя, менялась ли она после: более поздние правки перезаписываются, но остаются в логе.
// Откат создания (prev = nil) ставит текущему состоянию deletedAt. Откат отката повторяет изменение. См. docs/adr/0001.
// Откат, после которого часы в записях оказались бы у не преподавателя, - models.ErrTeacherHasHours (docs/adr/0003)
type LogSetService struct {
	transactor  Transactor
	logSets     LogSetRepository
	stores      LogStores
	fileImports LogStore[models.FileImportData]
	reverters   []domainReverter

	yearLocksMu sync.Mutex
	yearLocks   map[uuid.UUID]*sync.Mutex
}

// lockYear берёт мьютекс года для импорта, удаления и восстановления файлов и возвращает функцию
// его освобождения. Нужен, потому что файл удаляется и через Revert, и через FileImportService
func (s *LogSetService) lockYear(yearID uuid.UUID) func() {
	s.yearLocksMu.Lock()
	if s.yearLocks == nil {
		s.yearLocks = map[uuid.UUID]*sync.Mutex{}
	}
	mu, ok := s.yearLocks[yearID]
	if !ok {
		mu = &sync.Mutex{}
		s.yearLocks[yearID] = mu
	}
	s.yearLocksMu.Unlock()

	mu.Lock()
	return mu.Unlock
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
			reverterOf(s.Records, markDeleted[models.RecordData]),
			reverterOf(s.FileImports, markDeleted[models.FileImportData]),
			reverterOf(s.FileExports, markDeleted[models.FileExportData]),
			reverterOf(s.FileReports, markDeleted[models.FileReportData]),
		},
	}
}

// reverterOf откат домена: prev самого раннего лога каждой сущности, а созданным сущностям uncreate от текущего состояния
func reverterOf[D any](store LogStore[D], uncreate func(D) D) domainReverter {
	return func(ctx context.Context, logSetID uuid.UUID) error {
		logs, err := store.GetLogsByLogSet(ctx, logSetID)
		if err != nil || len(logs) == 0 {
			return err
		}
		// логи по возрастанию id: у сущности берём самый ранний, его prev - состояние до операции
		states := make(map[uuid.UUID]D, len(logs))
		var created []uuid.UUID
		seen := make(map[uuid.UUID]bool, len(logs))
		for _, l := range logs {
			if seen[l.EntityID()] {
				continue
			}
			seen[l.EntityID()] = true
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
	defer s.lockFileYear(target)()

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
}

// DeleteFile удаляет файл импорта: откатывает LogSet его импорта
func (s *LogSetService) DeleteFile(ctx context.Context, fileID uuid.UUID) (*models.LogSet, error) {
	history, unlock, err := s.lockedFileHistory(ctx, fileID)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if history[len(history)-1].New().DeletedAt() != nil {
		return nil, fmt.Errorf("%w: file %v is already deleted", models.ErrBadRequest, fileID)
	}
	for _, e := range history {
		if _, ok := e.Prev(); !ok {
			return s.revertAs(ctx, &e.LogSet, models.LogSetKindFileDelete)
		}
	}
	return nil, fmt.Errorf("%w: file %v has no import log", models.ErrCannotRevert, fileID)
}

// RestoreFile восстанавливает файл импорта: откатывает LogSet его последнего удаления
func (s *LogSetService) RestoreFile(ctx context.Context, fileID uuid.UUID) (*models.LogSet, error) {
	history, unlock, err := s.lockedFileHistory(ctx, fileID)
	if err != nil {
		return nil, err
	}
	defer unlock()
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
}

// lockFileYear берёт мьютекс года операции над файлом
func (s *LogSetService) lockFileYear(logSet *models.LogSet) func() {
	yearID := logSet.YearID()
	if yearID == nil {
		return func() {}
	}
	return s.lockYear(*yearID)
}

// lockedFileHistory берёт мьютекс года файла и читает его историю уже под ним
func (s *LogSetService) lockedFileHistory(ctx context.Context, fileID uuid.UUID) ([]models.LogEntry[models.FileImportData], func(), error) {
	history, err := s.fileHistory(ctx, fileID)
	if err != nil {
		return nil, nil, err
	}
	unlock := s.lockFileYear(&history[0].LogSet)
	history, err = s.fileHistory(ctx, fileID)
	if err != nil {
		unlock()
		return nil, nil, err
	}
	return history, unlock, nil
}

// revertAs пишет LogSet вида kind, который откатывает target во всех доменах
func (s *LogSetService) revertAs(ctx context.Context, target *models.LogSet, kind models.LogSetKind) (*models.LogSet, error) {
	targetID := target.ID()
	logSet := models.NewLogSet(uuid.NewV7(), uuid.Nil(), kind, target.YearID(), &targetID)
	return s.transactor.WithLogSet(ctx, logSet, func(ctx context.Context) error {
		for _, revert := range s.reverters {
			if err := revert(ctx, targetID); err != nil {
				return err
			}
		}
		return s.ensureHoursOnTeachers(ctx, targetID)
	})
}

// ensureHoursOnTeachers проверяет после отката logSetID, что часы в записях есть только у преподавателей.
// Нарушить это может откат правки роли и откат записи к назначениям пользователя, который с тех пор стал
// не преподавателем; откат создания записи часы не меняет
func (s *LogSetService) ensureHoursOnTeachers(ctx context.Context, logSetID uuid.UUID) error {
	var ids []uuid.UUID
	userLogs, err := s.stores.Users.GetLogsByLogSet(ctx, logSetID)
	if err != nil {
		return err
	}
	for _, l := range userLogs {
		ids = append(ids, l.EntityID())
	}
	recordLogs, err := s.stores.Records.GetLogsByLogSet(ctx, logSetID)
	if err != nil {
		return err
	}
	for _, l := range recordLogs {
		if prev, ok := l.Prev(); ok {
			for _, t := range prev.Teachers() {
				ids = append(ids, t.TeacherID())
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	states, err := s.stores.Users.GetStates(ctx, ids)
	if err != nil {
		return err
	}
	var notTeachers []uuid.UUID
	for id, state := range states {
		if !state.IsTeacher() {
			notTeachers = append(notTeachers, id)
		}
	}
	if len(notTeachers) == 0 {
		return nil
	}
	withHours, err := s.stores.Records.GetUsersWithHours(ctx, notTeachers)
	if err != nil {
		return err
	}
	if len(withHours) > 0 {
		return fmt.Errorf("%w: %v", models.ErrTeacherHasHours, withHours)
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
