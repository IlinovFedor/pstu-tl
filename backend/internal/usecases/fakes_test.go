package usecases

// In-memory фейки репозиториев. Недостающие методы фейков можно объявлять в любом _test.go файле пакета.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

const fakeActorName = "tester"

// fakeNow фиксированное время для deletedAt в фейках
var fakeNow = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func sortByID[T interface{ Id() uuid.UUID }](items []T) []T {
	slices.SortFunc(items, func(a, b T) int {
		ida, idb := a.Id(), b.Id()
		return bytes.Compare(ida[:], idb[:])
	})
	return items
}

// txRepo репозиторий, состояние которого откатывается вместе с транзакцией
type txRepo interface {
	// snapshot запоминает состояние и возвращает функцию его восстановления
	snapshot() func()
}

// fakeTransactor выполняет fn и при ошибке восстанавливает состояние всех repos. Транзакции идут
// по одной (как SERIALIZABLE): фейки без своих мьютексов безопасны внутри транзакций
type fakeTransactor struct {
	mu    sync.Mutex
	calls int
	repos []txRepo
}

func (f *fakeTransactor) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	restores := make([]func(), 0, len(f.repos))
	for _, r := range f.repos {
		restores = append(restores, r.snapshot())
	}
	if err := fn(ctx); err != nil {
		for _, restore := range restores {
			restore()
		}
		return err
	}
	return nil
}

// --- Год ---

type fakeYearRepo struct {
	YearRepository
	years   map[int]*models.Year
	actions []models.YearAction
}

// newFakeYearRepo годы yearNames заводятся без лога (как будто созданы до начала истории)
func newFakeYearRepo(yearNames ...int) *fakeYearRepo {
	f := &fakeYearRepo{years: map[int]*models.Year{}}
	for _, y := range yearNames {
		f.years[y] = models.NewYear(y, 0, 0, 0, 0, 0, nil)
	}
	return f
}

func (f *fakeYearRepo) snapshot() func() {
	years, actions := map[int]*models.Year{}, slices.Clone(f.actions)
	for name, y := range f.years {
		c := *y
		years[name] = &c
	}
	return func() { f.years, f.actions = years, actions }
}

func (f *fakeYearRepo) GetYear(_ context.Context, yearName int) (*models.Year, error) {
	y, ok := f.years[yearName]
	if !ok {
		return nil, models.ErrUnknownYear
	}
	c := *y
	return &c, nil
}

func (f *fakeYearRepo) InsertYear(_ context.Context, y *models.Year, operationID uuid.UUID) (*models.Year, error) {
	if _, ok := f.years[y.Name()]; ok {
		return nil, fmt.Errorf("fake: year %d already exists", y.Name())
	}
	a := models.NewYearActionOf(uuid.NewV7(), operationID, nil, *y)
	state := a.NewYear()
	f.years[y.Name()] = &state
	f.actions = append(f.actions, *a)
	return &state, nil
}

func (f *fakeYearRepo) ApplyYearActions(_ context.Context, actions []*models.YearAction) error {
	for _, a := range actions {
		if _, ok := f.years[a.Name()]; !ok {
			return models.ErrUnknownYear
		}
		state := a.NewYear()
		f.years[a.Name()] = &state
		f.actions = append(f.actions, *a)
	}
	return nil
}

func (f *fakeYearRepo) filterActions(keep func(models.YearAction) bool) []models.YearAction {
	var res []models.YearAction
	for _, a := range f.actions {
		if keep(a) {
			res = append(res, a)
		}
	}
	return sortByID(res)
}

func (f *fakeYearRepo) GetYearActions(_ context.Context, yearName int) ([]models.YearAction, error) {
	return f.filterActions(func(a models.YearAction) bool { return a.Name() == yearName }), nil
}

func (f *fakeYearRepo) GetYearActionsByOperation(_ context.Context, operationID uuid.UUID) ([]models.YearAction, error) {
	return f.filterActions(func(a models.YearAction) bool { return a.OperationID() == operationID }), nil
}

// --- Справочники по имени ---

// nameIDs выдаёт стабильные id по имени: upsert находит существующее или создаёт новое
type nameIDs struct {
	calls int
	ids   map[string]uuid.UUID
}

func newNameIDs() nameIDs { return nameIDs{ids: map[string]uuid.UUID{}} }

func (n *nameIDs) id(name string) uuid.UUID {
	id, ok := n.ids[name]
	if !ok {
		id = uuid.NewV7()
		n.ids[name] = id
	}
	return id
}

func (n *nameIDs) snapshot() func() {
	saved := nameIDs{calls: n.calls, ids: maps.Clone(n.ids)}
	return func() { *n = saved }
}

// --- Группы ---

type studentGroupKey struct {
	facultyID, specializationID uuid.UUID
	year, seq                   int
	groupType                   models.GroupType
}

type postgraduateGroupKey struct {
	specializationID, departmentID uuid.UUID
	snr                            string
	year                           int
}

type fakeGroupRepo struct {
	GroupRepository
	studentCalls      int
	postgraduateCalls int
	studentIDs        map[studentGroupKey]uuid.UUID
	postgraduateIDs   map[postgraduateGroupKey]uuid.UUID
	groups            map[uuid.UUID]models.Group
	actions           []models.GroupAction
}

func newFakeGroupRepo() *fakeGroupRepo {
	return &fakeGroupRepo{
		studentIDs:      map[studentGroupKey]uuid.UUID{},
		postgraduateIDs: map[postgraduateGroupKey]uuid.UUID{},
		groups:          map[uuid.UUID]models.Group{},
	}
}

func (f *fakeGroupRepo) snapshot() func() {
	saved := fakeGroupRepo{
		studentCalls: f.studentCalls, postgraduateCalls: f.postgraduateCalls,
		studentIDs: maps.Clone(f.studentIDs), postgraduateIDs: maps.Clone(f.postgraduateIDs),
		groups: maps.Clone(f.groups), actions: slices.Clone(f.actions),
	}
	return func() {
		f.studentCalls, f.postgraduateCalls = saved.studentCalls, saved.postgraduateCalls
		f.studentIDs, f.postgraduateIDs, f.groups = saved.studentIDs, saved.postgraduateIDs, saved.groups
		f.actions = saved.actions
	}
}

func (f *fakeGroupRepo) UpsertStudentGroups(ctx context.Context, gs []*models.StudentGroup, operation LazyOperation) ([]models.StudentGroup, error) {
	f.studentCalls++
	res := make([]models.StudentGroup, 0, len(gs))
	for _, g := range gs {
		if g.FacultyID() == uuid.Nil() || g.SpecializationID() == uuid.Nil() {
			return nil, fmt.Errorf("fake: student group without faculty or specialization id: %+v", *g)
		}
		k := studentGroupKey{g.FacultyID(), g.SpecializationID(), g.YearOfEnrollment(), g.SequenceNumber(), g.GroupType()}
		id, ok := f.studentIDs[k]
		if !ok {
			id = uuid.NewV7()
			f.studentIDs[k] = id
		}
		if err := f.upsertOne(ctx, id, models.NewStudentGroup(id, k.facultyID, k.specializationID, k.year, k.seq, k.groupType, nil), operation); err != nil {
			return nil, err
		}
		res = append(res, *f.groups[id].(*models.StudentGroup))
	}
	return res, nil
}

func (f *fakeGroupRepo) UpsertPostgraduateGroups(ctx context.Context, gs []*models.PostgraduateGroup, operation LazyOperation) ([]models.PostgraduateGroup, error) {
	f.postgraduateCalls++
	res := make([]models.PostgraduateGroup, 0, len(gs))
	for _, g := range gs {
		if g.DepartmentID() == uuid.Nil() || g.SpecializationID() == uuid.Nil() {
			return nil, fmt.Errorf("fake: postgraduate group without department or program id: %+v", *g)
		}
		k := postgraduateGroupKey{g.SpecializationID(), g.DepartmentID(), g.Snr(), g.YearOfEnrollment()}
		id, ok := f.postgraduateIDs[k]
		if !ok {
			id = uuid.NewV7()
			f.postgraduateIDs[k] = id
		}
		if err := f.upsertOne(ctx, id, models.NewPostgraduateGroup(id, k.specializationID, k.departmentID, k.snr, k.year, nil), operation); err != nil {
			return nil, err
		}
		res = append(res, *f.groups[id].(*models.PostgraduateGroup))
	}
	return res, nil
}

// upsertOne создаёт группу fresh с id или восстанавливает удалённую; живую не трогает
func (f *fakeGroupRepo) upsertOne(ctx context.Context, id uuid.UUID, fresh models.Group, operation LazyOperation) error {
	cur, ok := f.groups[id]
	if ok && cur.DeletedAt() == nil {
		return nil
	}
	opID, err := operation(ctx)
	if err != nil {
		return err
	}
	if !ok {
		f.create(fresh, opID)
		return nil
	}
	restored := models.GroupWithDeletedAt(cur, nil)
	f.groups[id] = restored
	f.actions = append(f.actions, *models.NewGroupActionOf(uuid.NewV7(), opID, nil, restored))
	return nil
}

func (f *fakeGroupRepo) GetGroup(_ context.Context, id uuid.UUID) (models.Group, error) {
	g, ok := f.groups[id]
	if !ok {
		return nil, models.ErrUnknownGroup
	}
	return g, nil
}

func (f *fakeGroupRepo) GetGroupsByIDs(_ context.Context, ids []uuid.UUID, showDeleted bool) ([]models.Group, error) {
	res := make([]models.Group, 0, len(ids))
	for _, id := range ids {
		if g, ok := f.groups[id]; ok && (showDeleted || g.DeletedAt() == nil) {
			res = append(res, g)
		}
	}
	return res, nil
}

func (f *fakeGroupRepo) GetGroups(_ context.Context, showDeleted bool) ([]models.Group, error) {
	res := make([]models.Group, 0, len(f.groups))
	for _, g := range f.groups {
		if showDeleted || g.DeletedAt() == nil {
			res = append(res, g)
		}
	}
	return sortByID(res), nil
}

// --- Файлы импорта ---

type fakeFileImportRepo struct {
	FileImportRepository
	files   map[uuid.UUID]models.FileImport
	actions []models.FileImportAction
}

func newFakeFileImportRepo() *fakeFileImportRepo {
	return &fakeFileImportRepo{files: map[uuid.UUID]models.FileImport{}}
}

func (f *fakeFileImportRepo) snapshot() func() {
	saved := fakeFileImportRepo{files: maps.Clone(f.files), actions: slices.Clone(f.actions)}
	return func() { f.files, f.actions = saved.files, saved.actions }
}

func (f *fakeFileImportRepo) InsertFileImport(_ context.Context, fi models.FileImport) error {
	if _, ok := f.files[fi.Id()]; ok {
		return fmt.Errorf("fake: file %v already exists", fi.Id())
	}
	next := maps.Clone(f.files)
	next[fi.Id()] = fi
	if err := checkFileHashes(next, []uuid.UUID{fi.Id()}); err != nil {
		return err
	}
	f.files = next
	return nil
}

// checkFileHashes эмулирует частичный unique-индекс (year, hash) WHERE deleted_at IS NULL на файлах changed
func checkFileHashes(files map[uuid.UUID]models.FileImport, changed []uuid.UUID) error {
	for _, id := range changed {
		fi := files[id]
		if fi.DeletedAt() != nil {
			continue
		}
		for otherID, other := range files {
			if otherID != id && other.DeletedAt() == nil && other.YearName() == fi.YearName() && other.Hash() == fi.Hash() {
				return fmt.Errorf("fake: %w: files %v and %v", models.ErrDuplicateFileData, id, otherID)
			}
		}
	}
	return nil
}

func (f *fakeFileImportRepo) GetFileImport(_ context.Context, id uuid.UUID) (*models.FileImport, error) {
	fi, ok := f.files[id]
	if !ok {
		return nil, models.ErrFileNotFound
	}
	return &fi, nil
}

func (f *fakeFileImportRepo) ApplyFileImportActions(_ context.Context, actions []*models.FileImportAction) error {
	for _, a := range actions {
		if _, ok := f.files[a.FileImportID()]; !ok {
			return fmt.Errorf("fake: %w: %v", models.ErrFileNotFound, a.FileImportID())
		}
	}
	next := maps.Clone(f.files)
	changed := make([]uuid.UUID, 0, len(actions))
	for _, a := range actions {
		fi := next[a.FileImportID()]
		fi.SetDeletedAt(a.NewDeletedAt())
		next[a.FileImportID()] = fi
		changed = append(changed, a.FileImportID())
	}
	if err := checkFileHashes(next, changed); err != nil {
		return err
	}
	f.files = next
	for _, a := range actions {
		f.actions = append(f.actions, *a)
	}
	return nil
}

func (f *fakeFileImportRepo) GetFilesImportsByYearName(_ context.Context, showDeleted bool, yearName int) ([]models.FileImport, error) {
	var res []models.FileImport
	for _, fi := range f.files {
		if fi.YearName() == yearName && (showDeleted || fi.DeletedAt() == nil) {
			res = append(res, fi)
		}
	}
	return sortByID(res), nil
}

func (f *fakeFileImportRepo) GetFileImportActions(_ context.Context, id uuid.UUID) ([]models.FileImportAction, error) {
	var res []models.FileImportAction
	for _, a := range f.actions {
		if a.FileImportID() == id {
			res = append(res, a)
		}
	}
	return sortByID(res), nil
}

func (f *fakeFileImportRepo) GetFileImportActionsByOperation(_ context.Context, operationID uuid.UUID) ([]models.FileImportAction, error) {
	var res []models.FileImportAction
	for _, a := range f.actions {
		if a.OperationID() == operationID {
			res = append(res, a)
		}
	}
	return sortByID(res), nil
}

// --- Операции ---

type fakeOperationRepo struct {
	OperationRepository
	// mu: GetOperation читают и вне транзакции (до блокировки области)
	mu         sync.Mutex
	operations map[uuid.UUID]models.Operation
	// domains действия операций для фильтра ленты по домену и сущности
	domains []HistoryDomain
}

func newFakeOperationRepo() *fakeOperationRepo {
	return &fakeOperationRepo{operations: map[uuid.UUID]models.Operation{}}
}

func (f *fakeOperationRepo) snapshot() func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	saved := maps.Clone(f.operations)
	return func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.operations = saved
	}
}

// InsertOperation эмулирует unique-индекс на reverts_operation_id
func (f *fakeOperationRepo) InsertOperation(_ context.Context, op *models.Operation) (*models.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.operations[op.Id()]; ok {
		return nil, fmt.Errorf("fake: operation %v already exists", op.Id())
	}
	if reverts := op.RevertsOperationID(); reverts != nil {
		for _, other := range f.operations {
			if r := other.RevertsOperationID(); r != nil && *r == *reverts {
				return nil, models.NewAlreadyReverted(other.Id())
			}
		}
	}
	saved := models.NewOperation(op.Id(), op.YearName(), fakeActorName, op.Kind(), op.FileID(), op.RevertsOperationID())
	f.operations[op.Id()] = *saved
	return saved, nil
}

func (f *fakeOperationRepo) GetOperation(_ context.Context, id uuid.UUID) (*models.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	op, ok := f.operations[id]
	if !ok {
		return nil, models.ErrUnknownOperation
	}
	return &op, nil
}

func (f *fakeOperationRepo) GetOperations(ctx context.Context, filter OperationFilter) ([]models.Operation, error) {
	f.mu.Lock()
	all := sortByID(slices.Collect(maps.Values(f.operations)))
	f.mu.Unlock()
	slices.Reverse(all)

	var res []models.Operation
	for _, op := range all {
		if len(res) == filter.Limit {
			break
		}
		y, file := op.YearName(), op.FileID()
		switch {
		case filter.Cursor != nil && op.Id().Compare(*filter.Cursor) >= 0,
			filter.YearName != nil && (y == nil || *y != *filter.YearName),
			filter.FileID != nil && (file == nil || *file != *filter.FileID):
			continue
		}
		if filter.Domain != nil {
			ok, err := f.touches(ctx, op.Id(), *filter.Domain, filter.EntityID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		res = append(res, op)
	}
	return res, nil
}

// touches есть ли у операции действия домена (и сущности entityID, если задана)
func (f *fakeOperationRepo) touches(ctx context.Context, opID uuid.UUID, domain models.Domain, entityID *uuid.UUID) (bool, error) {
	for _, d := range f.domains {
		if d.Domain() != domain {
			continue
		}
		actions, err := d.OperationActions(ctx, opID)
		if err != nil {
			return false, err
		}
		for _, a := range actions {
			if entityID == nil || a.EntityID == *entityID {
				return true, nil
			}
		}
	}
	return false, nil
}

// GetOperationsByYear операции года по возрастанию id (для тестов)
func (f *fakeOperationRepo) GetOperationsByYear(_ context.Context, yearName int) ([]models.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res []models.Operation
	for _, op := range f.operations {
		if y := op.YearName(); y != nil && *y == yearName {
			res = append(res, op)
		}
	}
	return sortByID(res), nil
}

// GetOperationsByFile операции файла по возрастанию id (для тестов)
func (f *fakeOperationRepo) GetOperationsByFile(_ context.Context, fileID uuid.UUID) ([]models.Operation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var res []models.Operation
	for _, op := range f.operations {
		if id := op.FileID(); id != nil && *id == fileID {
			res = append(res, op)
		}
	}
	return sortByID(res), nil
}

// --- Записи ---

type fakeRecordsRepo struct {
	RecordsRepository
	insertCalls int
	applyCalls  int
	records     map[uuid.UUID]models.Record
	actions     []models.RecordAction
}

func newFakeRecordsRepo() *fakeRecordsRepo {
	return &fakeRecordsRepo{records: map[uuid.UUID]models.Record{}}
}

func (f *fakeRecordsRepo) snapshot() func() {
	saved := fakeRecordsRepo{insertCalls: f.insertCalls, applyCalls: f.applyCalls, records: maps.Clone(f.records), actions: slices.Clone(f.actions)}
	return func() {
		f.insertCalls, f.applyCalls, f.records, f.actions = saved.insertCalls, saved.applyCalls, saved.records, saved.actions
	}
}

func (f *fakeRecordsRepo) GetRecordsByYear(_ context.Context, yearName int, showDeleted bool) ([]models.Record, error) {
	var res []models.Record
	for _, r := range f.records {
		if r.YearName() == yearName && (showDeleted || r.DeletedAt() == nil) {
			res = append(res, r)
		}
	}
	return sortByID(res), nil
}

func (f *fakeRecordsRepo) GetRecord(_ context.Context, id uuid.UUID) (*models.Record, error) {
	r, ok := f.records[id]
	if !ok {
		return nil, models.ErrUnknownRecord
	}
	return &r, nil
}

func (f *fakeRecordsRepo) InsertRecords(_ context.Context, records []*models.Record, operationID uuid.UUID) error {
	f.insertCalls++
	next := maps.Clone(f.records)
	changed := make([]uuid.UUID, 0, len(records))
	for _, r := range records {
		if _, ok := f.records[r.Id()]; ok {
			return fmt.Errorf("fake: record %v already exists", r.Id())
		}
		next[r.Id()] = *r
		changed = append(changed, r.Id())
	}
	if err := checkRecordKeys(next, changed); err != nil {
		return err
	}
	f.records = next
	for _, r := range records {
		f.actions = append(f.actions, *models.NewRecordAction(uuid.NewV7(), operationID, r.Id(), nil, r.Data()))
	}
	return nil
}

// checkRecordKeys эмулирует unique-индекс ключа записи в году (живые и удалённые) по итоговому
// состоянию вызова: ключ записей changed не занят другой записью года
func checkRecordKeys(records map[uuid.UUID]models.Record, changed []uuid.UUID) error {
	for _, id := range changed {
		r := records[id]
		for otherID, other := range records {
			if otherID != id && other.YearName() == r.YearName() && other.Key() == r.Key() {
				return fmt.Errorf("fake: %w: records %v and %v", models.ErrDuplicateRecordKey, id, otherID)
			}
		}
	}
	return nil
}

func (f *fakeRecordsRepo) ApplyRecordActions(_ context.Context, actions []*models.RecordAction) error {
	f.applyCalls++
	for _, a := range actions {
		if _, ok := f.records[a.RecordID()]; !ok {
			return fmt.Errorf("fake: %w: %v", models.ErrUnknownRecord, a.RecordID())
		}
	}
	next := maps.Clone(f.records)
	changed := make([]uuid.UUID, 0, len(actions))
	for _, a := range actions {
		r := next[a.RecordID()]
		r.SetData(a.NewData())
		next[a.RecordID()] = r
		changed = append(changed, a.RecordID())
	}
	if err := checkRecordKeys(next, changed); err != nil {
		return err
	}
	f.records = next
	for _, a := range actions {
		f.actions = append(f.actions, *a)
	}
	return nil
}

func (f *fakeRecordsRepo) filterActions(keep func(models.RecordAction) bool) []models.RecordAction {
	var res []models.RecordAction
	for _, a := range f.actions {
		if keep(a) {
			res = append(res, a)
		}
	}
	return sortByID(res)
}

func (f *fakeRecordsRepo) GetRecordActions(_ context.Context, recordID uuid.UUID) ([]models.RecordAction, error) {
	return f.filterActions(func(a models.RecordAction) bool { return a.RecordID() == recordID }), nil
}

func (f *fakeRecordsRepo) GetRecordActionsByRecords(_ context.Context, recordIDs []uuid.UUID) ([]models.RecordAction, error) {
	return f.filterActions(func(a models.RecordAction) bool { return slices.Contains(recordIDs, a.RecordID()) }), nil
}

func (f *fakeRecordsRepo) GetRecordActionsByOperation(_ context.Context, operationID uuid.UUID) ([]models.RecordAction, error) {
	return f.filterActions(func(a models.RecordAction) bool { return a.OperationID() == operationID }), nil
}

// --- Распределение ---

type fakeDistributionRepo struct {
	DistributionRepository
	records       *fakeRecordsRepo // год записи
	applyCalls    int
	distributions map[uuid.UUID]models.Distribution
	actions       []models.DistributionAction
}

func newFakeDistributionRepo(records *fakeRecordsRepo) *fakeDistributionRepo {
	return &fakeDistributionRepo{records: records, distributions: map[uuid.UUID]models.Distribution{}}
}

func (f *fakeDistributionRepo) snapshot() func() {
	saved := fakeDistributionRepo{applyCalls: f.applyCalls, distributions: maps.Clone(f.distributions), actions: slices.Clone(f.actions)}
	return func() {
		f.applyCalls, f.distributions, f.actions = saved.applyCalls, saved.distributions, saved.actions
	}
}

func (f *fakeDistributionRepo) GetDistribution(_ context.Context, recordID uuid.UUID) (*models.Distribution, error) {
	if d, ok := f.distributions[recordID]; ok {
		return &d, nil
	}
	return models.NewDistribution(recordID, nil, false), nil
}

func (f *fakeDistributionRepo) GetDistributionsByYear(_ context.Context, yearName int) ([]models.Distribution, error) {
	var res []models.Distribution
	for id, d := range f.distributions {
		if f.records.records[id].YearName() == yearName {
			res = append(res, d)
		}
	}
	slices.SortFunc(res, func(a, b models.Distribution) int {
		ida, idb := a.RecordID(), b.RecordID()
		return bytes.Compare(ida[:], idb[:])
	})
	return res, nil
}

func (f *fakeDistributionRepo) ApplyDistributionActions(_ context.Context, actions []*models.DistributionAction) error {
	f.applyCalls++
	for _, a := range actions {
		if _, ok := f.records.records[a.RecordID()]; !ok {
			return fmt.Errorf("fake: %w: %v", models.ErrUnknownRecord, a.RecordID())
		}
	}
	for _, a := range actions {
		f.distributions[a.RecordID()] = a.NewDistribution()
		f.actions = append(f.actions, *a)
	}
	return nil
}

func (f *fakeDistributionRepo) filterActions(keep func(models.DistributionAction) bool) []models.DistributionAction {
	var res []models.DistributionAction
	for _, a := range f.actions {
		if keep(a) {
			res = append(res, a)
		}
	}
	return sortByID(res)
}

func (f *fakeDistributionRepo) GetDistributionActionsByRecords(_ context.Context, recordIDs []uuid.UUID) ([]models.DistributionAction, error) {
	return f.filterActions(func(a models.DistributionAction) bool { return slices.Contains(recordIDs, a.RecordID()) }), nil
}

func (f *fakeDistributionRepo) GetDistributionActionsByOperation(_ context.Context, operationID uuid.UUID) ([]models.DistributionAction, error) {
	return f.filterActions(func(a models.DistributionAction) bool { return a.OperationID() == operationID }), nil
}

// --- Хранилище файлов ---

type fakeStorage struct {
	files     map[uuid.UUID][]byte
	createErr error // если задана, CreateFile сохраняет файл и возвращает её
}

func newFakeStorage() *fakeStorage {
	return &fakeStorage{files: map[uuid.UUID][]byte{}}
}

func (f *fakeStorage) CreateFile(id uuid.UUID, data []byte) error {
	f.files[id] = data
	return f.createErr
}

func (f *fakeStorage) GetFile(id uuid.UUID) ([]byte, error) {
	data, ok := f.files[id]
	if !ok {
		return nil, models.ErrFileNotFound
	}
	return data, nil
}

func (f *fakeStorage) DeleteFile(id uuid.UUID) error {
	delete(f.files, id)
	return nil
}

// --- Набор фейков ---

// fakes все фейки, связанные одной транзакцией
type fakes struct {
	tx              *fakeTransactor
	locks           *Locks
	years           *fakeYearRepo
	files           *fakeFileImportRepo
	exports         *fakeFileExportRepo
	reports         *fakeFileReportRepo
	teachers        *fakeTeacherRepo
	disciplines     *fakeDisciplineRepo
	faculties       *fakeFacultyRepo
	specializations *fakeSpecializationRepo
	departments     *fakeDepartmentRepo
	groups          *fakeGroupRepo
	records         *fakeRecordsRepo
	distributions   *fakeDistributionRepo
	operations      *fakeOperationRepo
	storage         *fakeStorage
}

func newFakes(yearNames ...int) *fakes {
	records := newFakeRecordsRepo()
	f := &fakes{
		years:           newFakeYearRepo(yearNames...),
		files:           newFakeFileImportRepo(),
		exports:         newFakeFileExportRepo(),
		reports:         newFakeFileReportRepo(),
		teachers:        newFakeTeacherRepo(),
		disciplines:     newFakeDisciplineRepo(),
		faculties:       newFakeFacultyRepo(),
		specializations: newFakeSpecializationRepo(),
		departments:     newFakeDepartmentRepo(),
		groups:          newFakeGroupRepo(),
		records:         records,
		distributions:   newFakeDistributionRepo(records),
		operations:      newFakeOperationRepo(),
		storage:         newFakeStorage(),
		locks:           NewLocks(),
	}
	f.tx = &fakeTransactor{repos: []txRepo{
		f.years, f.files, f.exports, f.reports, f.teachers, f.disciplines, f.faculties, f.specializations, f.departments,
		f.groups, f.records, f.distributions, f.operations,
	}}
	f.operations.domains = f.historyDomains()
	return f
}

// historyDomains все домены поверх фейков
func (f *fakes) historyDomains() []HistoryDomain {
	return []HistoryDomain{
		NewRecordHistory(f.records), NewDistributionHistory(f.distributions), NewFileImportHistory(f.files),
		NewFacultyHistory(f.faculties), NewDepartmentHistory(f.departments), NewDisciplineHistory(f.disciplines),
		NewSpecializationHistory(f.specializations), NewGroupHistory(f.groups), NewTeacherHistory(f.teachers),
		NewYearHistory(f.years), NewFileExportHistory(f.exports), NewFileReportHistory(f.reports),
	}
}

// historyService ядро отката поверх фейков со всеми доменами
func (f *fakes) historyService() *HistoryService {
	return NewHistoryService(f.tx, f.operations, f.locks, f.historyDomains()...)
}

// fileImportService сервис импорта поверх фейков
func (f *fakes) fileImportService(history *HistoryService) *FileImportService {
	return NewFileImportService(f.tx, f.locks, f.years, f.files, f.disciplines, f.faculties, f.specializations,
		f.departments, f.groups, f.records, f.operations, f.storage, history)
}

// --- Проверка самих фейков ---

func TestFakes_RollbackAndActions(t *testing.T) {
	f := newFakes(2023)
	ctx := context.Background()
	data := models.NewRecordData(models.TermFirst, "Дисциплины", uuid.NewV7(), nil, models.WorkTypeP, 144,
		models.NewPlan(models.NewBudgetContract(1, 0), map[models.RecordType]int{models.RecordTypeLab: 48}, nil, nil, nil), nil)
	record := models.NewRecord(uuid.NewV7(), 2023, data)

	errBoom := errors.New("boom")
	err := f.tx.WithTx(ctx, func(ctx context.Context) error {
		if err := f.records.InsertRecords(ctx, []*models.Record{record}, uuid.NewV7()); err != nil {
			return err
		}
		return errBoom
	})
	if !errors.Is(err, errBoom) || len(f.records.records) != 0 || len(f.records.actions) != 0 {
		t.Fatalf("transaction must roll back: err=%v records=%d actions=%d", err, len(f.records.records), len(f.records.actions))
	}

	opID := uuid.NewV7()
	if err := f.records.InsertRecords(ctx, []*models.Record{record}, opID); err != nil {
		t.Fatal(err)
	}
	actions, _ := f.records.GetRecordActionsByOperation(ctx, opID)
	if len(actions) != 1 || actions[0].RecordID() != record.Id() || actions[0].RevertsActionID() != nil {
		t.Fatalf("insert must write a creation action, got %+v", actions)
	}
	if d, _ := f.distributions.GetDistribution(ctx, record.Id()); d == nil || len(d.TeachersHours()) != 0 {
		t.Fatalf("missing distribution must be empty")
	}
}
