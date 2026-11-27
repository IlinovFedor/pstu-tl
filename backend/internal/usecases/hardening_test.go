package usecases

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// wantAlreadyReverted повторный откат: ошибка из репозитория с id существующего отката
func wantAlreadyReverted(t *testing.T, err error, revertedBy uuid.UUID) {
	t.Helper()
	var already *models.AlreadyReverted
	if !errors.Is(err, models.ErrAlreadyReverted) || !errors.As(err, &already) || already.RevertedBy() != revertedBy {
		t.Fatalf("want AlreadyReverted by %v, got %v", revertedBy, err)
	}
}

// Цепочка X ← R1 ← R2 ← R3: у каждой операции один откат, redo это откат отката, снова отменить
// это откатить последнюю операцию цепочки
func TestRevert_Chain(t *testing.T) {
	ctx := context.Background()
	e := newCrudEnv()
	r := crudCreate(t, e, "a", 10)
	_, err := e.records.UpdateRecord(ctx, r.Id(), crudRecordData("b", 20))
	crudNotNil(t, err)
	ops, _ := e.f.operations.GetOperationsByYear(ctx, crudYear)
	x := ops[len(ops)-1].Id()

	section := func() string {
		got, _ := e.records.GetRecord(ctx, r.Id())
		return got.Section()
	}
	chain := []uuid.UUID{x}
	for i, want := range []string{"a", "b", "a"} {
		rev, err := e.history.Revert(ctx, chain[len(chain)-1], false)
		crudNotNil(t, err)
		if *rev.RevertsOperationID() != chain[len(chain)-1] || section() != want {
			t.Fatalf("R%d: want %s, got %s", i+1, want, section())
		}
		chain = append(chain, rev.Id())
	}
	// X, R1, R2 уже откачены: повтор даёт откат, который уже есть, и ничего не пишет
	before := len(e.f.operations.operations)
	for i := 0; i < 3; i++ {
		for _, force := range []bool{false, true} {
			_, err := e.history.Revert(ctx, chain[i], force)
			wantAlreadyReverted(t, err, chain[i+1])
		}
	}
	if len(e.f.operations.operations) != before || section() != "a" {
		t.Fatal("rejected revert must not change anything")
	}
	// снова отменить: откат последней операции цепочки
	r4, err := e.history.Revert(ctx, chain[3], false)
	crudNotNil(t, err)
	if *r4.RevertsOperationID() != chain[3] || section() != "b" {
		t.Fatalf("R4: want b, got %s", section())
	}
}

// Хеш файла держит репозиторий: восстановление удалённого F1, когда загружен файл с тем же хешем,
// даёт ErrDuplicateFileData и ничего не меняет
func TestRestoreFile_DuplicateHash(t *testing.T) {
	e := newImpEnv()
	row := impRow(1, "Дисциплина", impFullTimeGroup, [2]float64{20, 0}, models.RecordTypeLab, 36)
	f1 := e.impMustImport(t, "F1", impReplace, row)
	deleteOp, err := e.svc.DeleteFile(e.ctx, f1.Id())
	crudNotNil(t, err)

	e.files["F2"] = &rnkFile{format: rnkFormatStudentsRates, rows: []rnkRow{row}, hash: f1.Hash()}
	f2, err := e.svc.ImportFile(e.ctx, impYear, impReplace, []byte("F2"), "F2.xls")
	crudNotNil(t, err)
	// пока F2 жив, третий файл с тем же хешем не загрузить
	e.files["F3"] = &rnkFile{format: rnkFormatStudentsRates, rows: []rnkRow{row}, hash: f1.Hash()}
	if _, err := e.svc.ImportFile(e.ctx, impYear, impReplace, []byte("F3"), "F3.xls"); !errors.Is(err, models.ErrDuplicateFileData) {
		t.Fatalf("import of a taken hash: want ErrDuplicateFileData, got %v", err)
	}

	before := len(e.f.operations.operations)
	if _, err := e.svc.RestoreFile(e.ctx, f1.Id(), true); !errors.Is(err, models.ErrDuplicateFileData) {
		t.Fatalf("RestoreFile: want ErrDuplicateFileData, got %v", err)
	}
	if _, err := e.history.Revert(e.ctx, deleteOp.Id(), true); !errors.Is(err, models.ErrDuplicateFileData) {
		t.Fatalf("Revert of delete: want ErrDuplicateFileData, got %v", err)
	}
	if fi, _ := e.f.files.GetFileImport(e.ctx, f1.Id()); fi.DeletedAt() == nil || len(e.f.operations.operations) != before {
		t.Fatal("rejected restore must not change anything")
	}

	// после удаления F2 хеш свободен
	_, err = e.svc.DeleteFile(e.ctx, f2.Id())
	crudNotNil(t, err)
	_, err = e.svc.RestoreFile(e.ctx, f1.Id(), true)
	crudNotNil(t, err)
}

// Удаление после восстановления откатывает восстановление (у импорта откат уже есть), и так по кругу
func TestDeleteFile_AfterRestore(t *testing.T) {
	e := newImpEnv()
	fi := e.impMustImport(t, "F", impReplace, impRow(1, "Дисциплина", impFullTimeGroup, [2]float64{20, 0}, models.RecordTypeLab, 36))
	importOp := e.impImportOp(t, fi.Id())
	prev := importOp
	for i := 0; i < 2; i++ {
		del, err := e.svc.DeleteFile(e.ctx, fi.Id())
		crudNotNil(t, err)
		if *del.RevertsOperationID() != prev {
			t.Fatalf("delete %d must revert %v, reverts %v", i, prev, *del.RevertsOperationID())
		}
		impCheckRecord(t, e.impRecordOf(t, "Дисциплина"), true, models.RecordTypeLab, 36)
		restore, err := e.svc.RestoreFile(e.ctx, fi.Id(), false)
		crudNotNil(t, err)
		if *restore.RevertsOperationID() != del.Id() {
			t.Fatalf("restore %d must revert the delete", i)
		}
		impCheckRecord(t, e.impRecordOf(t, "Дисциплина"), false, models.RecordTypeLab, 36)
		prev = restore.Id()
	}
	_, err := e.history.Revert(e.ctx, importOp, true)
	if !errors.Is(err, models.ErrAlreadyReverted) {
		t.Fatalf("import is already reverted by the first delete, got %v", err)
	}
}

func TestOperationsFeed_Validation(t *testing.T) {
	e := newCrudEnv()
	ctx := context.Background()
	id := uuid.NewV7()
	unknown := models.Domain("nope")
	year := crudYear
	for name, filter := range map[string]OperationFilter{
		"без domain и year":  {},
		"id без domain":      {YearName: &year, EntityID: &id},
		"неизвестный domain": {Domain: &unknown},
		"limit < 0":          {YearName: &year, Limit: -1},
	} {
		if _, err := e.history.GetOperations(ctx, filter); !errors.Is(err, models.ErrBadRequest) {
			t.Fatalf("%s: want ErrBadRequest, got %v", name, err)
		}
	}
	if _, err := models.ParseDomain("nope"); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("ParseDomain: want ErrBadRequest, got %v", err)
	}
	for _, d := range models.Domains {
		if _, err := e.history.domain(d); err != nil {
			t.Fatalf("domain %s is not registered: %v", d, err)
		}
	}
}

func TestOperationsFeed(t *testing.T) {
	ctx := context.Background()
	e := newCrudEnv()
	a := crudCreate(t, e, "a", 10)
	b := crudCreate(t, e, "b", 10)
	_, err := e.records.UpdateRecord(ctx, a.Id(), crudRecordData("a2", 20))
	crudNotNil(t, err)
	dist, err := e.dist.BatchEdit(ctx, DistributionBatch{
		Targets:       []DistributionTarget{{RecordID: a.Id(), Type: models.RecordTypeLecture}, {RecordID: b.Id(), Type: models.RecordTypeLecture}},
		AssignTeacher: new(uuid.NewV7()),
	})
	crudNotNil(t, err)
	// операция справочника без года в ленту года не входит
	catalogs := newCatEnvOn(e.f)
	_, err = catalogs.faculties.CreateFaculty(ctx, "Ф")
	crudNotNil(t, err)
	all, _ := e.f.operations.GetOperationsByYear(ctx, crudYear)
	slices.Reverse(all)

	ids := func(feed []OperationActions) []uuid.UUID {
		var res []uuid.UUID
		for _, op := range feed {
			res = append(res, op.Operation.Id())
		}
		return res
	}
	year := crudYear
	feed, err := e.history.GetOperations(ctx, OperationFilter{YearName: &year})
	crudNotNil(t, err)
	if !slices.Equal(ids(feed), ids(opsActions(all))) {
		t.Fatalf("year feed must hold year operations by id desc")
	}
	if feed[0].Operation.Id() != dist.Id() || feed[0].ActionsTotal != 2 || feed[0].Actions[0].Domain != models.DomainDistribution {
		t.Fatalf("batch edit must come first with its 2 distribution actions, got %+v", feed[0])
	}

	// курсор: id последней операции страницы
	page1, err := e.history.GetOperations(ctx, OperationFilter{YearName: &year, Limit: 2})
	crudNotNil(t, err)
	cursor := page1[len(page1)-1].Operation.Id()
	page2, err := e.history.GetOperations(ctx, OperationFilter{YearName: &year, Limit: 2, Cursor: &cursor})
	crudNotNil(t, err)
	if !slices.Equal(append(ids(page1), ids(page2)...), ids(feed)) {
		t.Fatal("pages must continue each other")
	}

	// domain + id: только операции сущности и только её действия
	records := models.DomainRecords
	byA, err := e.history.GetOperations(ctx, OperationFilter{Domain: &records, EntityID: new(a.Id())})
	crudNotNil(t, err)
	if len(byA) != 2 {
		t.Fatalf("record a has creation and update, got %d operations", len(byA))
	}
	distribution := models.DomainDistribution
	byDist, err := e.history.GetOperations(ctx, OperationFilter{Domain: &distribution, EntityID: new(b.Id())})
	crudNotNil(t, err)
	if len(byDist) != 1 || byDist[0].ActionsTotal != 1 || byDist[0].Actions[0].EntityID != b.Id() {
		t.Fatalf("distribution of b: want one operation with one action of b, got %+v", byDist)
	}
	faculties := models.DomainFaculties
	if byFac, _ := e.history.GetOperations(ctx, OperationFilter{Domain: &faculties}); len(byFac) != 1 || byFac[0].Operation.YearName() != nil {
		t.Fatalf("faculties feed must hold the catalog operation, got %+v", byFac)
	}
}

func opsActions(ops []models.Operation) []OperationActions {
	res := make([]OperationActions, 0, len(ops))
	for _, op := range ops {
		res = append(res, OperationActions{Operation: op})
	}
	return res
}

// В ленте у операции первые FeedOperationActions действий и общее число, остальные постранично
func TestOperationsFeed_ActionsPages(t *testing.T) {
	ctx := context.Background()
	e := newCrudEnv()
	const n = FeedOperationActions + 10
	var records []*models.Record
	for i := 0; i < n; i++ {
		records = append(records, models.NewRecord(uuid.NewV7(), crudYear, crudRecordData(fmt.Sprintf("s%d", i), 10)))
	}
	op, err := e.f.operations.InsertOperation(ctx, models.NewOperation(uuid.NewV7(), testYear(crudYear), "", models.OperationKindImport, nil, nil))
	crudNotNil(t, err)
	crudNotNil(t, e.f.records.InsertRecords(ctx, records, op.Id()))

	year := crudYear
	feed, err := e.history.GetOperations(ctx, OperationFilter{YearName: &year})
	crudNotNil(t, err)
	if len(feed) != 1 || len(feed[0].Actions) != FeedOperationActions || feed[0].ActionsTotal != n {
		t.Fatalf("feed: want %d of %d actions", FeedOperationActions, n)
	}

	var got []uuid.UUID
	var cursor *uuid.UUID
	for {
		page, err := e.history.GetOperation(ctx, op.Id(), cursor, 25)
		crudNotNil(t, err)
		if page.ActionsTotal != n || len(page.Actions) > 25 {
			t.Fatalf("page: total %d, len %d", page.ActionsTotal, len(page.Actions))
		}
		if len(page.Actions) == 0 {
			break
		}
		for _, a := range page.Actions {
			got = append(got, a.Action.Id())
		}
		last := page.Actions[len(page.Actions)-1].Action.Id()
		cursor = &last
	}
	if len(got) != n || !slices.IsSortedFunc(got, uuid.UUID.Compare) {
		t.Fatalf("pages must cover all %d actions in id order, got %d", n, len(got))
	}
	if _, err := e.history.GetOperation(ctx, uuid.NewV7(), nil, 0); !errors.Is(err, models.ErrUnknownOperation) {
		t.Fatalf("unknown operation: want ErrUnknownOperation, got %v", err)
	}
}

// Параллельные импорт (справочники и год), правки справочников, правки записей, откаты обеих областей
// и ленты не блокируют друг друга навсегда. Запускать с -race
func TestLocks_NoDeadlock(t *testing.T) {
	e := newImpEnv()
	catalogs := newCatEnvOn(e.f)
	records := NewRecordService(e.f.tx, e.f.locks, e.f.years, e.f.records, e.f.operations)
	const n = 8
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("F%d", i)
		e.files[name] = &rnkFile{format: rnkFormatStudentsRates, hash: "hash " + name, rows: []rnkRow{
			impRow(1, fmt.Sprintf("Дисциплина %d", i), impFullTimeGroup, [2]float64{20, 0}, models.RecordTypeLab, 36),
		}}
	}
	faculties := models.DomainFaculties
	recordsDomain := models.DomainRecords
	year := impYear

	var wg sync.WaitGroup
	errs := make(chan error, 10*n)
	run := func(fn func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fn(); err != nil {
				errs <- err
			}
		}()
	}
	// lastOpOf последняя операция сущности домена через ленту
	lastOpOf := func(domain *models.Domain, id uuid.UUID) (uuid.UUID, error) {
		feed, err := catalogs.history.GetOperations(e.ctx, OperationFilter{Domain: domain, EntityID: &id, Limit: 1})
		if err != nil || len(feed) != 1 {
			return uuid.Nil(), fmt.Errorf("feed of %v: %v", id, err)
		}
		return feed[0].Operation.Id(), nil
	}
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("F%d", i)
		run(func() error {
			_, err := e.svc.ImportFile(e.ctx, impYear, impIncrement, []byte(name), name+".xls")
			return err
		})
		run(func() error {
			fac, err := catalogs.faculties.CreateFaculty(e.ctx, fmt.Sprintf("Факультет %d", i))
			if err != nil {
				return err
			}
			if _, err := catalogs.faculties.UpdateFaculty(e.ctx, fac.Id(), fmt.Sprintf("Факультет %d+", i)); err != nil {
				return err
			}
			op, err := lastOpOf(&faculties, fac.Id())
			if err != nil {
				return err
			}
			_, err = catalogs.history.Revert(e.ctx, op, false)
			return err
		})
		run(func() error {
			r, err := records.CreateRecord(e.ctx, impYear, crudRecordData(fmt.Sprintf("ручная %d", i), 10))
			if err != nil {
				return err
			}
			op, err := lastOpOf(&recordsDomain, r.Id())
			if err != nil {
				return err
			}
			_, err = e.history.Revert(e.ctx, op, false)
			return err
		})
		run(func() error {
			_, err := e.history.GetOperations(e.ctx, OperationFilter{YearName: &year})
			return err
		})
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("deadlock: parallel operations did not finish")
	}
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if files, _ := e.f.files.GetFilesImportsByYearName(e.ctx, false, impYear); len(files) != n {
		t.Fatalf("want %d imported files, got %d", n, len(files))
	}
}
