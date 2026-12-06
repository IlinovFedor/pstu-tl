package usecases

import (
	"context"
	"fmt"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// GroupService CRUD групп студентов и аспирантов. Каждый вызов, который пишет, - один LogSet без года.
// Факультет, специальность и кафедра группы должны существовать; удалённые допустимы
type GroupService struct {
	transactor      Transactor
	repo            GroupRepository
	faculties       LogStore[models.FacultyData]
	specializations LogStore[models.SpecializationData]
	departments     LogStore[models.DepartmentData]
}

func NewGroupService(transactor Transactor, repo GroupRepository, faculties LogStore[models.FacultyData],
	specializations LogStore[models.SpecializationData], departments LogStore[models.DepartmentData],
) *GroupService {
	return &GroupService{transactor: transactor, repo: repo, faculties: faculties, specializations: specializations, departments: departments}
}

// checkRefs ссылки группы: models.ErrUnknownSpecialization, ErrUnknownFaculty у студентов, ErrUnknownDepartment
// у аспирантов
func (s *GroupService) checkRefs(ctx context.Context, data models.GroupData) error {
	if err := ensureExists(ctx, s.specializations, data.SpecializationID(), models.ErrUnknownSpecialization); err != nil {
		return err
	}
	if pg, ok := data.Postgraduate(); ok {
		return ensureExists(ctx, s.departments, pg.DepartmentID(), models.ErrUnknownDepartment)
	}
	st, _ := data.Student()
	return ensureExists(ctx, s.faculties, st.FacultyID(), models.ErrUnknownFaculty)
}

func (s *GroupService) GetGroups(ctx context.Context, showDeleted bool) ([]models.Group, error) {
	return s.repo.GetGroups(ctx, showDeleted)
}

func (s *GroupService) GetGroup(ctx context.Context, id uuid.UUID) (*models.Group, error) {
	return s.repo.GetGroup(ctx, id)
}

func (s *GroupService) CreateStudentGroup(ctx context.Context,
	facultyID uuid.UUID, specializationID uuid.UUID, yearOfEnrollment int, sequenceNumber int, groupType models.GroupType,
) (*models.Group, error) {
	data, err := models.NewStudentGroupData(specializationID, yearOfEnrollment, groupType, models.NewStudentGroupFields(facultyID, sequenceNumber), nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", models.ErrBadRequest, err)
	}
	return s.create(ctx, data)
}

func (s *GroupService) CreatePostgraduateGroup(ctx context.Context,
	specializationID uuid.UUID, departmentID uuid.UUID, snr string, yearOfEnrollment int,
) (*models.Group, error) {
	return s.create(ctx, models.NewPostgraduateGroupData(specializationID, yearOfEnrollment, models.NewPostgraduateGroupFields(departmentID, snr), nil))
}

func (s *GroupService) create(ctx context.Context, data models.GroupData) (*models.Group, error) {
	group := models.NewGroup(uuid.NewV7(), data)
	_, err := inLogSet(ctx, s.transactor, models.LogSetKindCreate, nil, func(ctx context.Context) error {
		if err := s.checkRefs(ctx, data); err != nil {
			return err
		}
		return s.repo.InsertGroup(ctx, group)
	})
	if err != nil {
		return nil, err
	}
	return group, nil
}

// UpdateStudentGroup заменяет данные группы студентами; удалённая группа остаётся удалённой
func (s *GroupService) UpdateStudentGroup(ctx context.Context,
	id uuid.UUID, facultyID uuid.UUID, specializationID uuid.UUID, yearOfEnrollment int, sequenceNumber int, groupType models.GroupType,
) (*models.Group, error) {
	return s.update(ctx, id, func(current models.GroupData) (models.GroupData, error) {
		data, err := models.NewStudentGroupData(specializationID, yearOfEnrollment, groupType, models.NewStudentGroupFields(facultyID, sequenceNumber), current.DeletedAt())
		if err != nil {
			return current, fmt.Errorf("%w: %w", models.ErrBadRequest, err)
		}
		return data, nil
	})
}

// UpdatePostgraduateGroup заменяет данные группы аспирантами; удалённая группа остаётся удалённой
func (s *GroupService) UpdatePostgraduateGroup(ctx context.Context,
	id uuid.UUID, specializationID uuid.UUID, departmentID uuid.UUID, snr string, yearOfEnrollment int,
) (*models.Group, error) {
	return s.update(ctx, id, func(current models.GroupData) (models.GroupData, error) {
		return models.NewPostgraduateGroupData(specializationID, yearOfEnrollment, models.NewPostgraduateGroupFields(departmentID, snr), current.DeletedAt()), nil
	})
}

func (s *GroupService) update(ctx context.Context, id uuid.UUID, apply func(models.GroupData) (models.GroupData, error)) (*models.Group, error) {
	data, err := changeState(ctx, s.transactor, s.repo, models.LogSetKindUpdate, nil, id, models.ErrUnknownGroup,
		func(current models.GroupData) (models.GroupData, error) {
			next, err := apply(current)
			if err != nil {
				return current, err
			}
			return next, s.checkRefs(ctx, next)
		})
	if err != nil {
		return nil, err
	}
	return models.NewGroup(id, data), nil
}

func (s *GroupService) DeleteGroup(ctx context.Context, id uuid.UUID) error {
	_, err := softDelete(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownGroup)
	return err
}

func (s *GroupService) RestoreGroup(ctx context.Context, id uuid.UUID) (*models.Group, error) {
	data, err := restore(ctx, s.transactor, s.repo, nil, id, models.ErrUnknownGroup)
	if err != nil {
		return nil, err
	}
	return models.NewGroup(id, data), nil
}

// GetHistory история группы
func (s *GroupService) GetHistory(ctx context.Context, id uuid.UUID) ([]models.LogEntry[models.GroupData], error) {
	return entityHistory(ctx, s.repo, id, models.ErrUnknownGroup)
}
