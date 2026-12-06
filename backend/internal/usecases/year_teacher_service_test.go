package usecases

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/chess"
	"github.com/IlinovFedor/pstu-tl/internal/models"
)

func (e *testEnv) yearTeachers() *YearTeacherService {
	return NewYearTeacherService(e.f.tx, e.f.yearTeachers, e.f.records)
}

func wageOf(t models.YearTeacherData) float32 {
	if w := t.Wage(); w != nil {
		return float32(*w)
	}
	return -1
}

func TestYearTeacher_CreateDefaults(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	ys := e.yearTeachers()
	fresh := e.f.users.seed(models.UserRoleUser)

	// строк нет: должность обязательна, ставка по умолчанию
	if _, err := ys.CreateYearTeacher(ctx, e.yearID, fresh, nil, nil); !errors.Is(err, models.ErrJobRequired) {
		t.Fatalf("no job for a person without rows: %v", err)
	}
	got, err := ys.CreateYearTeacher(ctx, e.yearID, fresh, ptrTo(models.JobAssistant), nil)
	must(t, err)
	if got.Job() != models.JobAssistant || wageOf(got.Data()) != float32(models.DefaultWage) || got.YearID() != e.yearID {
		t.Fatalf("defaults: %+v", got.Data())
	}

	// последняя строка - по году начала, а не по порядку вставки: 2024 вставлен раньше 2022
	known := e.f.users.seed(models.UserRoleUser)
	y2024, y2022 := e.f.years.seed(2024), e.f.years.seed(2022)
	_, err = ys.CreateYearTeacher(ctx, y2024, known, ptrTo(models.JobAssociateProfessor), ptrTo(models.TeacherWage(0.75)))
	must(t, err)
	_, err = ys.CreateYearTeacher(ctx, y2022, known, ptrTo(models.JobProfessor), ptrTo(models.TeacherWage(0.25)))
	must(t, err)
	got, err = ys.CreateYearTeacher(ctx, e.yearID, known, nil, nil)
	must(t, err)
	if got.Job() != models.JobAssociateProfessor || wageOf(got.Data()) != 0.75 {
		t.Fatalf("from latest: %+v", got.Data())
	}

	// заданная должность, ставка из последней строки; диспетчер без ставки
	other := e.f.years.seed(2025)
	got, err = ys.CreateYearTeacher(ctx, other, known, ptrTo(models.JobDean), nil)
	must(t, err)
	if got.Job() != models.JobDean || wageOf(got.Data()) != 0.75 {
		t.Fatalf("job given: %+v", got.Data())
	}
	dispYear := e.f.years.seed(2026)
	if _, err := ys.CreateYearTeacher(ctx, dispYear, known, ptrTo(models.JobDispatcher), ptrTo(models.TeacherWage(1))); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("dispatcher with wage: %v", err)
	}
	got, err = ys.CreateYearTeacher(ctx, dispYear, known, ptrTo(models.JobDispatcher), nil)
	must(t, err)
	if got.Wage() != nil {
		t.Fatalf("dispatcher wage: %+v", got.Data())
	}

}

func TestYearTeacher_AlreadyInYearAndDeleteRestore(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	ys := e.yearTeachers()
	user := e.f.users.seed(models.UserRoleUser)

	_, err := ys.CreateYearTeacher(ctx, e.yearID, user, ptrTo(models.JobAssistant), nil)
	must(t, err)
	if _, err := ys.CreateYearTeacher(ctx, e.yearID, user, ptrTo(models.JobProfessor), nil); !errors.Is(err, models.ErrAlreadyInYear) {
		t.Fatalf("second row: %v", err)
	}
	must(t, ys.DeleteYearTeacher(ctx, e.yearID, user))
	if _, err := ys.CreateYearTeacher(ctx, e.yearID, user, ptrTo(models.JobProfessor), nil); !errors.Is(err, models.ErrAlreadyInYear) {
		t.Fatalf("row over a deleted one: %v", err)
	}
	if live, _ := ys.GetYearTeachers(ctx, e.yearID, false); len(live) != 0 {
		t.Fatalf("deleted row must be hidden: %+v", live)
	}
	if all, _ := ys.GetYearTeachers(ctx, e.yearID, true); len(all) != 1 {
		t.Fatalf("deleted row must be listed with showDeleted: %+v", all)
	}
	if err := ys.DeleteYearTeacher(ctx, e.yearID, user); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("double delete: %v", err)
	}
	restored, err := ys.RestoreYearTeacher(ctx, e.yearID, user)
	must(t, err)
	if restored.DeletedAt() != nil {
		t.Fatal("restore")
	}
	if err := ys.DeleteYearTeacher(ctx, e.yearID, uuid.NewV7()); !errors.Is(err, models.ErrUnknownYearTeacher) {
		t.Fatalf("delete of a person not in staff: %v", err)
	}

	// все операции - LogSet года строки, история строки по ним
	h, err := ys.GetHistory(ctx, e.yearID, user)
	must(t, err)
	wantKinds := []models.LogSetKind{models.LogSetKindCreate, models.LogSetKindDelete, models.LogSetKindRestore}
	if len(h) != len(wantKinds) {
		t.Fatalf("history: %d", len(h))
	}
	for i, k := range wantKinds {
		if h[i].Kind() != k || h[i].YearID() == nil || *h[i].YearID() != e.yearID {
			t.Fatalf("history %d: %v %v", i, h[i].Kind(), h[i].YearID())
		}
	}
}

func TestYearTeacher_UpdateWithHours(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	ys := e.yearTeachers()
	user := e.f.users.seed(models.UserRoleUser)
	_, err := ys.CreateYearTeacher(ctx, e.yearID, user, ptrTo(models.JobAssistant), nil)
	must(t, err)

	// без часов преподаватель становится диспетчером и обратно; ставка есть ровно у преподавателя
	if _, err := ys.UpdateYearTeacher(ctx, e.yearID, user, models.JobDispatcher, ptrTo(models.TeacherWage(1))); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("dispatcher with wage: %v", err)
	}
	_, err = ys.UpdateYearTeacher(ctx, e.yearID, user, models.JobDispatcher, nil)
	must(t, err)
	if _, err := ys.UpdateYearTeacher(ctx, e.yearID, user, models.JobProfessor, nil); !errors.Is(err, models.ErrBadRequest) {
		t.Fatalf("teacher without wage: %v", err)
	}
	got, err := ys.UpdateYearTeacher(ctx, e.yearID, user, models.JobAssistant, ptrTo(models.TeacherWage(0.5)))
	must(t, err)
	if wageOf(got.Data()) != 0.5 {
		t.Fatalf("update: %+v", got.Data())
	}

	// часы на удалённой записи тоже держат должность преподавателя
	r := e.create(t, 10)
	_, err = e.records.UpdateRecord(ctx, r.ID(), withTeachers(r, false, models.NewTeacherHours(user, 10, false)))
	must(t, err)
	_, err = e.records.DeleteRecord(ctx, r.ID())
	must(t, err)
	if _, err := ys.UpdateYearTeacher(ctx, e.yearID, user, models.JobDispatcher, nil); !errors.Is(err, models.ErrTeacherHasHours) {
		t.Fatalf("dispatcher with hours: %v", err)
	}
	// смена должности часы не трогает
	_, err = ys.UpdateYearTeacher(ctx, e.yearID, user, models.JobProfessor, ptrTo(models.TeacherWage(1)))
	must(t, err)

	// часы в другом году не мешают
	other := e.f.years.seed(2024)
	_, err = ys.CreateYearTeacher(ctx, other, user, nil, nil)
	must(t, err)
	_, err = ys.UpdateYearTeacher(ctx, other, user, models.JobDispatcher, nil)
	must(t, err)
}

func TestYearTeacher_RevertKeepsHoursOnTeachers(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	ys := e.yearTeachers()
	user := e.f.users.seed(models.UserRoleUser)
	_, err := ys.CreateYearTeacher(ctx, e.yearID, user, ptrTo(models.JobAssistant), nil)
	must(t, err)
	r := e.create(t, 10)

	// назначение, снятие, смена должности; откат снятия вернул бы часы диспетчеру
	_, err = e.records.UpdateRecord(ctx, r.ID(), withTeachers(r, false, models.NewTeacherHours(user, 10, false)))
	must(t, err)
	clear, err := e.records.BatchEdit(ctx, RecordBatch{RecordIDs: []uuid.UUID{r.ID()}, ClearTeachers: true})
	must(t, err)
	_, err = ys.UpdateYearTeacher(ctx, e.yearID, user, models.JobDispatcher, nil)
	must(t, err)
	n := len(e.yearLogSets(t))
	if _, err := e.logSets.Revert(ctx, clear.ID()); !errors.Is(err, models.ErrTeacherHasHours) {
		t.Fatalf("revert that puts hours on a dispatcher: %v", err)
	}
	if got, _ := e.records.GetRecord(ctx, r.ID()); len(got.Teachers()) != 0 || len(e.yearLogSets(t)) != n {
		t.Fatal("failed revert must change nothing")
	}

	// вернуть должность преподавателя, назначить часы; откат восстановления сделал бы его диспетчером с часами
	_, err = ys.UpdateYearTeacher(ctx, e.yearID, user, models.JobAssistant, ptrTo(models.TeacherWage(1)))
	must(t, err)
	_, err = e.records.BatchEdit(ctx, RecordBatch{RecordIDs: []uuid.UUID{r.ID()}, AssignTeacher: &user})
	must(t, err)
	history, _ := ys.GetHistory(ctx, e.yearID, user)
	if _, err := e.logSets.Revert(ctx, history[len(history)-1].LogSet.ID()); !errors.Is(err, models.ErrTeacherHasHours) {
		t.Fatalf("revert of job change with hours: %v", err)
	}
	if got, _ := ys.GetYearTeacher(ctx, e.yearID, user); !got.IsTeacher() {
		t.Fatal("failed revert must keep the job")
	}
	_, changes, err := e.logSets.GetLogSet(ctx, history[0].LogSet.ID())
	must(t, err)
	if len(changes.YearTeachers) != 1 {
		t.Fatalf("log set changes: %+v", changes)
	}

	// откат создания строки состава удаляет человека из состава (мягко), часы остаются
	rev, err := e.logSets.Revert(ctx, history[0].LogSet.ID())
	must(t, err)
	if got, _ := ys.GetYearTeacher(ctx, e.yearID, user); got.DeletedAt() == nil || rev.Kind() != models.LogSetKindRevert {
		t.Fatal("revert of creation must soft delete the row")
	}
}

// upsertStaff: должность из файла, удалённая строка восстанавливается, ставка сохраняется, новые и бывшие
// диспетчеры получают ставку по умолчанию; неизменённые строки не пишутся
func TestImport_UpsertStaff(t *testing.T) {
	ctx := context.Background()
	e := newTestEnv()
	y := e.f.yearTeachers
	prevYear := e.f.years.seed(2022)
	seedUser := func() uuid.UUID { return e.f.users.seed(models.UserRoleUser) }

	fresh, deleted, dispatcher, same, returning := seedUser(), seedUser(), seedUser(), seedUser(), seedUser()
	delRow := y.seed(e.yearID, deleted, models.JobAssistant)
	d := y.rows[delRow]
	d.SetWage(ptrTo(models.TeacherWage(0.5)))
	d.SetDeletedAt(ptrTo(time.Now()))
	y.rows[delRow] = d
	dispRow := y.seed(e.yearID, dispatcher, models.JobDispatcher)
	prev := y.seed(prevYear, dispatcher, models.JobProfessor)
	p := y.rows[prev]
	p.SetWage(ptrTo(models.TeacherWage(0.75)))
	y.rows[prev] = p
	sameRow := y.seed(e.yearID, same, models.JobProfessor)
	back := y.seed(prevYear, returning, models.JobDean)
	b := y.rows[back]
	b.SetWage(ptrTo(models.TeacherWage(0.25)))
	y.rows[back] = b

	teachers := []chess.Teacher{
		{Name: "Новый", Job: models.JobAssistant},
		{Name: "Удалённый", Job: models.JobProfessor},
		{Name: "Диспетчер", Job: models.JobSeniorLecturer},
		{Name: "Тот же", Job: models.JobProfessor},
		{Name: "Вернувшийся", Job: models.JobAssociateProfessor},
		{Name: "тот же", Job: models.JobAssistant}, // вариант имени того же пользователя
	}
	users := map[string]models.User{}
	for i, id := range []uuid.UUID{fresh, deleted, dispatcher, same, returning, same} {
		users[teachers[i].Name] = *models.NewUser(id, e.f.users.rows[id], "")
	}
	fs := NewFileImportService(e.f.tx, FileImportRepos{YearTeachers: y}, nil, nil, nil)
	ls, err := inLogSet(ctx, e.f.tx, models.LogSetKindImport, &e.yearID, func(ctx context.Context) error {
		return fs.upsertStaff(ctx, e.yearID, teachers, users)
	})
	must(t, err)

	row := func(userID uuid.UUID) models.YearTeacher {
		r, err := y.GetYearTeacher(ctx, e.yearID, userID)
		must(t, err)
		return *r
	}
	for name, tt := range map[string]struct {
		userID uuid.UUID
		job    models.Job
		wage   float32
	}{
		"fresh":      {fresh, models.JobAssistant, float32(models.DefaultWage)},
		"deleted":    {deleted, models.JobProfessor, 0.5},
		"dispatcher": {dispatcher, models.JobSeniorLecturer, 0.75},
		"same":       {same, models.JobProfessor, float32(models.DefaultWage)},
		"returning":  {returning, models.JobAssociateProfessor, 0.25},
	} {
		r := row(tt.userID)
		if r.Job() != tt.job || wageOf(r.Data()) != tt.wage || r.DeletedAt() != nil {
			t.Errorf("%s: %+v", name, r.Data())
		}
	}
	logs, _ := y.GetLogsByLogSet(ctx, ls.ID())
	touched := map[uuid.UUID]bool{}
	for _, l := range logs {
		touched[l.EntityID()] = true
	}
	if len(logs) != 4 || touched[sameRow] || !touched[delRow] || !touched[dispRow] {
		t.Fatalf("logs: %d, same row touched: %v", len(logs), touched[sameRow])
	}
}
