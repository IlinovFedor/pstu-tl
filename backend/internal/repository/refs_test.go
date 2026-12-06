package repository_test

import (
	"testing"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

// Ссылки на несуществующие сущности отсекают внешние ключи БД, а не проверки сервисов: здесь сервисы
// на настоящей схеме получают ошибки домена из repository.mapErr

// internalFKs внешние ключи, которые заполняет сам сервер: их нарушение - внутренняя ошибка, в mapErr их нет
var internalFKs = map[string]bool{
	"log_set_actor_id_fkey":           true,
	"log_set_reverts_log_set_id_fkey": true,
	"log_log_set_id_fkey":             true,
	"record_group_record_id_fkey":     true,
	"record_teacher_record_id_fkey":   true,
}

// TestFKErrors_CoverSchema каждый внешний ключ схемы переводится в ошибку домена или явно внутренний:
// переименование колонки или новый FK без строки в mapErr ломает этот тест, а не превращает 404 в 500
func TestFKErrors_CoverSchema(t *testing.T) {
	_, pool := newDB(t)
	rows, err := pool.Query(t.Context(), "SELECT conname FROM pg_constraint WHERE contype = 'f' AND connamespace = 'public'::regnamespace")
	mustNoErr(t, err)
	seen := map[string]bool{}
	for rows.Next() {
		var name string
		mustNoErr(t, rows.Scan(&name))
		seen[name] = true
		if !repository.FKMapped(name) && !internalFKs[name] {
			t.Errorf("foreign key %s is neither mapped in mapErr nor listed as internal", name)
		}
	}
	mustNoErr(t, rows.Err())
	for _, name := range repository.FKNames() {
		if !seen[name] {
			t.Errorf("mapErr maps foreign key %s that the schema does not have", name)
		}
	}
}

func TestUnknownRefs(t *testing.T) {
	ctx := t.Context()
	db, _ := newDB(t)
	s := newServices(db, nil, nil)
	years := repository.NewYearRepository(db)
	records := repository.NewRecordsRepository(db)
	groups := usecases.NewGroupService(db, repository.NewGroupRepository(db))
	classrooms := usecases.NewClassroomService(db, repository.NewClassroomRepository(db))
	buildings := usecases.NewBuildingService(db, repository.NewBuildingRepository(db))
	specs := usecases.NewSpecializationService(db, repository.NewSpecializationRepository(db))
	disciplines := usecases.NewDisciplineService(db, repository.NewDisciplineRepository(db))

	year, err := s.years.CreateYear(ctx, 2026, 900, 1, 2, 3, 10)
	mustNoErr(t, err)
	faculty, err := s.faculties.CreateFaculty(ctx, "ЭТФ")
	mustNoErr(t, err)
	spec, err := specs.CreateSpecialization(ctx, "РИС")
	mustNoErr(t, err)
	building, err := buildings.CreateBuilding(ctx, "Главный")
	mustNoErr(t, err)
	discipline, err := disciplines.CreateDiscipline(ctx, "Математика")
	mustNoErr(t, err)
	group, err := groups.CreateStudentGroup(ctx, faculty.ID(), spec.ID(), 2025, 1, models.GroupTypeBachelor)
	mustNoErr(t, err)
	classroom, err := classrooms.CreateClassroom(ctx, "101", building.ID())
	mustNoErr(t, err)
	user, err := s.users.CreateUser(ctx, "", "Иванов", "")
	mustNoErr(t, err)

	unknown := uuid.NewV7()
	record := func(disciplineID, groupID, classroomID uuid.UUID) models.RecordData {
		d := models.NewRecordData(models.TermFirst, disciplineID, []uuid.UUID{groupID}, models.SubgroupTypeBoth, 10, models.RecordTypeLecture, 10, nil)
		d.SetClassroomID(&classroomID)
		return d
	}
	valid := record(discipline.ID(), group.ID(), classroom.ID())
	rec, err := s.records.CreateRecord(ctx, year.ID(), valid)
	mustNoErr(t, err)

	for name, tt := range map[string]struct {
		call func() error
		want error
	}{
		"update unknown year": {func() error {
			_, err := s.years.UpdateYear(ctx, unknown, 900, 1, 2, 3, 10)
			return err
		}, models.ErrUnknownYear},
		"delete unknown year": {func() error { return s.years.DeleteYear(ctx, unknown) }, models.ErrUnknownYear},
		"record in unknown year": {func() error {
			_, err := s.records.CreateRecord(ctx, unknown, valid)
			return err
		}, models.ErrUnknownYear},
		"record with unknown discipline": {func() error {
			_, err := s.records.CreateRecord(ctx, year.ID(), record(unknown, group.ID(), classroom.ID()))
			return err
		}, models.ErrUnknownDiscipline},
		"record with unknown group": {func() error {
			_, err := s.records.CreateRecord(ctx, year.ID(), record(discipline.ID(), unknown, classroom.ID()))
			return err
		}, models.ErrUnknownGroup},
		"record update to unknown group": {func() error {
			_, err := s.records.UpdateRecord(ctx, rec.ID(), record(discipline.ID(), unknown, classroom.ID()))
			return err
		}, models.ErrUnknownGroup},
		"record with unknown classroom": {func() error {
			_, err := s.records.CreateRecord(ctx, year.ID(), record(discipline.ID(), group.ID(), unknown))
			return err
		}, models.ErrUnknownClassroom},
		"classroom in unknown building": {func() error {
			_, err := classrooms.CreateClassroom(ctx, "102", unknown)
			return err
		}, models.ErrUnknownBuilding},
		"classroom moved to unknown building": {func() error {
			_, err := classrooms.UpdateClassroom(ctx, classroom.ID(), "101", unknown)
			return err
		}, models.ErrUnknownBuilding},
		"group with unknown specialization": {func() error {
			_, err := groups.CreateStudentGroup(ctx, faculty.ID(), unknown, 2025, 2, models.GroupTypeBachelor)
			return err
		}, models.ErrUnknownSpecialization},
		"group with unknown faculty": {func() error {
			_, err := groups.CreateStudentGroup(ctx, unknown, spec.ID(), 2025, 2, models.GroupTypeBachelor)
			return err
		}, models.ErrUnknownFaculty},
		"group update to unknown faculty": {func() error {
			_, err := groups.UpdateStudentGroup(ctx, group.ID(), unknown, spec.ID(), 2025, 1, models.GroupTypeBachelor)
			return err
		}, models.ErrUnknownFaculty},
		"group with unknown department": {func() error {
			_, err := groups.CreatePostgraduateGroup(ctx, spec.ID(), unknown, "снр", 2025)
			return err
		}, models.ErrUnknownDepartment},
		"staff in unknown year": {func() error {
			_, err := s.staff.CreateYearTeacher(ctx, unknown, user.ID(), ptr(models.JobAssistant), nil)
			return err
		}, models.ErrUnknownYear},
		"staff of unknown user": {func() error {
			_, err := s.staff.CreateYearTeacher(ctx, year.ID(), unknown, ptr(models.JobAssistant), nil)
			return err
		}, models.ErrUnknownUser},
		"record with a teacher not in staff": {func() error {
			d := valid
			d.SetTeachers([]models.TeacherHours{models.NewTeacherHours(user.ID(), 1, false)})
			_, err := s.records.CreateRecord(ctx, year.ID(), d)
			return err
		}, models.ErrTeacherNotFound},
		"staff of unknown year": {func() error {
			_, err := repository.NewYearTeacherRepository(db).GetYearTeachers(ctx, unknown)
			return err
		}, models.ErrUnknownYear},
		"records of unknown year": {func() error {
			_, err := records.GetRecordsByYear(ctx, unknown, true)
			return err
		}, models.ErrUnknownYear},
		"files of unknown year": {func() error {
			_, err := repository.NewFileImportRepository(db).GetFileImportsByYear(ctx, unknown, true)
			return err
		}, models.ErrUnknownYear},
		"history of unknown faculty": {func() error {
			_, err := s.faculties.GetHistory(ctx, unknown)
			return err
		}, models.ErrUnknownFaculty},
	} {
		t.Run(name, func(t *testing.T) { wantErr(t, tt.call(), tt.want) })
	}

	empty, err := s.years.CreateYear(ctx, 2027, 900, 1, 2, 3, 10)
	mustNoErr(t, err)
	if list, err := records.GetRecordsByYear(ctx, empty.ID(), true); err != nil || len(list) != 0 {
		t.Fatalf("records of empty year: %v %v", list, err)
	}
	if list, err := repository.NewYearTeacherRepository(db).GetYearTeachers(ctx, empty.ID()); err != nil || len(list) != 0 {
		t.Fatalf("staff of empty year: %v %v", list, err)
	}
	if list, err := repository.NewFileImportRepository(db).GetFileImportsByYear(ctx, empty.ID(), true); err != nil || len(list) != 0 {
		t.Fatalf("files of empty year: %v %v", list, err)
	}
	if _, err := years.GetYear(ctx, empty.ID()); err != nil {
		t.Fatal(err)
	}
}
