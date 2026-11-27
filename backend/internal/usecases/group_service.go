package usecases

import (
	"context"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// GroupService CRUD студенческих и аспирантских групп. Создаются и меняются раздельно,
// читаются, удаляются и восстанавливаются общими методами. Каждое изменение это одна операция
// без года, откат через HistoryService.Revert
type GroupService struct {
	ops  catalogOps
	repo GroupRepository
}

func NewGroupService(transactor Transactor, operationRepo OperationRepository, repo GroupRepository) *GroupService {
	return &GroupService{ops: catalogOps{transactor: transactor, operationRepo: operationRepo}, repo: repo}
}

func (t *GroupService) GetGroups(ctx context.Context, showDeleted bool) ([]models.Group, error) {
	return t.repo.GetGroups(ctx, showDeleted)
}

func (t *GroupService) CreateStudentGroup(ctx context.Context,
	facultyID uuid.UUID, specializationID uuid.UUID, yearOfEnrollment int, sequenceNumber int, groupType models.GroupType,
) (*models.StudentGroup, error) {
	group := models.NewStudentGroup(uuid.NewV7(), facultyID, specializationID, yearOfEnrollment, sequenceNumber, groupType, nil)
	return insertEntity(ctx, t.ops, func(ctx context.Context, operationID uuid.UUID) (*models.StudentGroup, error) {
		return t.repo.InsertStudentGroup(ctx, group, operationID)
	})
}

func (t *GroupService) CreatePostgraduateGroup(ctx context.Context,
	specializationID uuid.UUID, departmentID uuid.UUID, snr string, yearOfEnrollment int,
) (*models.PostgraduateGroup, error) {
	group := models.NewPostgraduateGroup(uuid.NewV7(), specializationID, departmentID, snr, yearOfEnrollment, nil)
	return insertEntity(ctx, t.ops, func(ctx context.Context, operationID uuid.UUID) (*models.PostgraduateGroup, error) {
		return t.repo.InsertPostgraduateGroup(ctx, group, operationID)
	})
}

func (t *GroupService) GetStudentGroup(ctx context.Context, id uuid.UUID) (*models.StudentGroup, error) {
	return t.repo.GetStudentGroup(ctx, id)
}

func (t *GroupService) GetPostgraduateGroup(ctx context.Context, id uuid.UUID) (*models.PostgraduateGroup, error) {
	return t.repo.GetPostgraduateGroup(ctx, id)
}

func (t *GroupService) GetGroup(ctx context.Context, id uuid.UUID) (models.Group, error) {
	return t.repo.GetGroup(ctx, id)
}

func (t *GroupService) UpdateStudentGroup(ctx context.Context,
	id uuid.UUID,
	facultyID uuid.UUID, specializationID uuid.UUID, yearOfEnrollment int, sequenceNumber int, groupType models.GroupType,
) (*models.StudentGroup, error) {
	return changeEntity(ctx, t.ops,
		func(ctx context.Context) (*models.StudentGroup, error) { return t.repo.GetStudentGroup(ctx, id) },
		func(g *models.StudentGroup) {
			g.SetFacultyID(facultyID)
			g.SetSpecializationID(specializationID)
			g.SetYearOfEnrollment(yearOfEnrollment)
			g.SetSequenceNumber(sequenceNumber)
			g.SetGroupType(groupType)
		},
		groupAction[models.StudentGroup],
		t.repo.ApplyGroupActions)
}

func (t *GroupService) UpdatePostgraduateGroup(ctx context.Context,
	id uuid.UUID,
	specializationID uuid.UUID, departmentID uuid.UUID, snr string, yearOfEnrollment int,
) (*models.PostgraduateGroup, error) {
	return changeEntity(ctx, t.ops,
		func(ctx context.Context) (*models.PostgraduateGroup, error) {
			return t.repo.GetPostgraduateGroup(ctx, id)
		},
		func(g *models.PostgraduateGroup) {
			g.SetSpecializationID(specializationID)
			g.SetDepartmentID(departmentID)
			g.SetSnr(snr)
			g.SetYearOfEnrollment(yearOfEnrollment)
		},
		groupAction[models.PostgraduateGroup],
		t.repo.ApplyGroupActions)
}

func (t *GroupService) DeleteGroup(ctx context.Context, id uuid.UUID) error {
	return t.setDeletedAt(ctx, id, true)
}

func (t *GroupService) RestoreGroup(ctx context.Context, id uuid.UUID) error {
	return t.setDeletedAt(ctx, id, false)
}

func (t *GroupService) GetHistory(ctx context.Context) ([]models.GroupAction, error) {
	return t.repo.GetGroupsActions(ctx)
}

func (t *GroupService) GetHistoryByID(ctx context.Context, id uuid.UUID) ([]models.GroupAction, error) {
	return t.repo.GetGroupActions(ctx, id)
}

// setDeletedAt удаление или восстановление группы любого вида одной операцией
func (t *GroupService) setDeletedAt(ctx context.Context, id uuid.UUID, deleted bool) error {
	return t.ops.write(ctx, func(ctx context.Context, operationID uuid.UUID) error {
		g, err := t.repo.GetGroup(ctx, id)
		if err != nil {
			return err
		}
		if deleted {
			g = models.GroupWithDeletedAt(g, deletedNow())
		} else {
			g = models.GroupWithDeletedAt(g, nil)
		}
		return t.repo.ApplyGroupActions(ctx, []*models.GroupAction{models.NewGroupActionOf(uuid.NewV7(), operationID, nil, g)})
	})
}

// groupAction действие с новым состоянием группы
func groupAction[G any, P interface {
	*G
	models.Group
}](actionID, operationID uuid.UUID, g *G) *models.GroupAction {
	return models.NewGroupActionOf(actionID, operationID, nil, P(g))
}
