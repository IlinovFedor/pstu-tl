package httptransport

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

// lazyIndex справочник по id, загружается при первом обращении, удалённые тоже
type lazyIndex[M interface{ ID() uuid.UUID }] struct {
	load func(ctx context.Context) ([]M, error)
	byID map[uuid.UUID]M
}

func newLazyIndex[M interface{ ID() uuid.UUID }](load func(ctx context.Context) ([]M, error)) *lazyIndex[M] {
	return &lazyIndex[M]{load: load}
}

// all все сущности справочника по id
func (l *lazyIndex[M]) all(ctx context.Context) (map[uuid.UUID]M, error) {
	if l.byID == nil {
		items, err := l.load(ctx)
		if err != nil {
			return nil, err
		}
		l.byID = make(map[uuid.UUID]M, len(items))
		for _, item := range items {
			l.byID[item.ID()] = item
		}
	}
	return l.byID, nil
}

// find сущность id и есть ли она
func (l *lazyIndex[M]) find(ctx context.Context, id uuid.UUID) (M, bool, error) {
	byID, err := l.all(ctx)
	if err != nil {
		var zero M
		return zero, false, err
	}
	item, ok := byID[id]
	return item, ok, nil
}

// addDeleted добавляет в deleted id удалённых сущностей справочника l
func addDeleted[M interface {
	ID() uuid.UUID
	DeletedAt() *time.Time
}](ctx context.Context, l *lazyIndex[M], deleted models.DeletedIDs) error {
	byID, err := l.all(ctx)
	for id, item := range byID {
		if item.DeletedAt() != nil {
			deleted[id] = true
		}
	}
	return err
}

// get сущность id; нет её - ошибка (ссылки держат FK, так что это сбой, а не ошибка запроса)
func (l *lazyIndex[M]) get(ctx context.Context, id uuid.UUID) (M, error) {
	item, ok, err := l.find(ctx, id)
	if err != nil {
		return item, err
	}
	if !ok {
		return item, fmt.Errorf("referenced %T %v not found", item, id)
	}
	return item, nil
}

// refs имена связанных сущностей для EntityRef. Один на запрос: каждый справочник грузится целиком
// один раз и только если нужен; справочники маленькие, это дешевле запросов по id
type refs struct {
	faculties       *lazyIndex[models.Faculty]
	departments     *lazyIndex[models.Department]
	buildings       *lazyIndex[models.Building]
	classrooms      *lazyIndex[models.Classroom]
	specializations *lazyIndex[models.Specialization]
	disciplines     *lazyIndex[models.Discipline]
	groups          *lazyIndex[models.Group]
	users           *lazyIndex[models.User]
	years           *lazyIndex[models.Year]
	deleted         models.DeletedIDs
	// staff составы годов (удалённые строки тоже) по году, загружаются при первом обращении
	staff     map[uuid.UUID][]models.YearTeacher
	loadStaff func(ctx context.Context, yearID uuid.UUID) ([]models.YearTeacher, error)
}

func (h *Handler) refs() *refs {
	s := h.s
	return &refs{
		faculties: newLazyIndex(func(ctx context.Context) ([]models.Faculty, error) {
			return s.Faculties.GetFaculties(ctx, true)
		}),
		departments: newLazyIndex(func(ctx context.Context) ([]models.Department, error) {
			return s.Departments.GetDepartments(ctx, true)
		}),
		buildings: newLazyIndex(func(ctx context.Context) ([]models.Building, error) {
			return s.Buildings.GetBuildings(ctx, true)
		}),
		classrooms: newLazyIndex(func(ctx context.Context) ([]models.Classroom, error) {
			return s.Classrooms.GetClassrooms(ctx, true)
		}),
		specializations: newLazyIndex(func(ctx context.Context) ([]models.Specialization, error) {
			return s.Specializations.GetSpecializations(ctx, true)
		}),
		disciplines: newLazyIndex(func(ctx context.Context) ([]models.Discipline, error) {
			return s.Disciplines.GetDisciplines(ctx, true)
		}),
		groups: newLazyIndex(func(ctx context.Context) ([]models.Group, error) {
			return s.Groups.GetGroups(ctx, true)
		}),
		users: newLazyIndex(func(ctx context.Context) ([]models.User, error) {
			return s.Users.GetUsers(ctx, usecases.UserFilter{ShowDeleted: true, WithService: true})
		}),
		years: newLazyIndex(func(ctx context.Context) ([]models.Year, error) {
			return s.Years.GetYears(ctx, true)
		}),
		staff: map[uuid.UUID][]models.YearTeacher{},
		loadStaff: func(ctx context.Context, yearID uuid.UUID) ([]models.YearTeacher, error) {
			return s.YearTeachers.GetYearTeachers(ctx, yearID, true)
		},
	}
}

func (r *refs) building(ctx context.Context, id uuid.UUID) (api.EntityRef, error) {
	item, err := r.buildings.get(ctx, id)
	return entityRef(id, item.Name(), item.DeletedAt()), err
}

func (r *refs) classroom(ctx context.Context, id uuid.UUID) (api.EntityRef, error) {
	item, err := r.classrooms.get(ctx, id)
	return entityRef(id, item.Name(), item.DeletedAt()), err
}

func (r *refs) discipline(ctx context.Context, id uuid.UUID) (api.EntityRef, error) {
	item, err := r.disciplines.get(ctx, id)
	return entityRef(id, item.Name(), item.DeletedAt()), err
}

func (r *refs) user(ctx context.Context, id uuid.UUID) (api.EntityRef, error) {
	item, err := r.users.get(ctx, id)
	return entityRef(id, item.Name(), item.DeletedAt()), err
}

// yearStaff состав года yearID, удалённые строки тоже
func (r *refs) yearStaff(ctx context.Context, yearID uuid.UUID) ([]models.YearTeacher, error) {
	if staff, ok := r.staff[yearID]; ok {
		return staff, nil
	}
	staff, err := r.loadStaff(ctx, yearID)
	if err != nil {
		return nil, err
	}
	r.staff[yearID] = staff
	return staff, nil
}

// deletedYearTeacherIDs пользователи, чья строка состава года yearID удалена, для мягких ошибок записей
// этого года (models.RecordData.Issues)
func (r *refs) deletedYearTeacherIDs(ctx context.Context, yearID uuid.UUID) (models.DeletedIDs, error) {
	staff, err := r.yearStaff(ctx, yearID)
	if err != nil {
		return nil, err
	}
	res := models.DeletedIDs{}
	for _, t := range staff {
		if t.DeletedAt() != nil {
			res[t.UserID()] = true
		}
	}
	return res, nil
}

// deletedEntityIDs удалённые дисциплины, группы, аудитории и пользователи - ссылки записей, для мягких ошибок
// (models.RecordData.Issues)
func (r *refs) deletedEntityIDs(ctx context.Context) (models.DeletedIDs, error) {
	if r.deleted != nil {
		return r.deleted, nil
	}
	deleted := models.DeletedIDs{}
	for _, add := range []func() error{
		func() error { return addDeleted(ctx, r.disciplines, deleted) },
		func() error { return addDeleted(ctx, r.groups, deleted) },
		func() error { return addDeleted(ctx, r.classrooms, deleted) },
		func() error { return addDeleted(ctx, r.users, deleted) },
	} {
		if err := add(); err != nil {
			return nil, err
		}
	}
	r.deleted = deleted
	return deleted, nil
}

// year номер года; name в EntityRef года - номер строкой
func (r *refs) year(ctx context.Context, id uuid.UUID) (models.Year, error) {
	return r.years.get(ctx, id)
}

// groupDisplayName имя группы для показа по состоянию data (models.GroupData.DisplayName)
func (r *refs) groupDisplayName(ctx context.Context, data models.GroupData) (string, error) {
	spec, err := r.specializations.get(ctx, data.SpecializationID())
	if err != nil {
		return "", err
	}
	var owner string
	if pg, ok := data.Postgraduate(); ok {
		dep, err := r.departments.get(ctx, pg.DepartmentID())
		if err != nil {
			return "", err
		}
		owner = dep.Name()
	} else {
		st, _ := data.Student()
		fac, err := r.faculties.get(ctx, st.FacultyID())
		if err != nil {
			return "", err
		}
		owner = fac.Name()
	}
	return data.DisplayName(owner, spec.Name()), nil
}

// group EntityRef группы: name - displayName
func (r *refs) group(ctx context.Context, id uuid.UUID) (api.EntityRef, error) {
	item, err := r.groups.get(ctx, id)
	if err != nil {
		return api.EntityRef{}, err
	}
	name, err := r.groupDisplayName(ctx, item.Data())
	return entityRef(id, name, item.DeletedAt()), err
}
