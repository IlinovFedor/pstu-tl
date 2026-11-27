package usecases

import (
	"context"
	"fmt"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
)

// Недостающие методы fakeGroupRepo для CRUD групп и их лога

// create новая группа с действием создания в операции operationID
func (f *fakeGroupRepo) create(g models.Group, operationID uuid.UUID) {
	f.groups[g.Id()] = g
	f.actions = append(f.actions, *models.NewGroupActionOf(uuid.NewV7(), operationID, nil, g))
}

func (f *fakeGroupRepo) InsertStudentGroup(_ context.Context, g *models.StudentGroup, operationID uuid.UUID) (*models.StudentGroup, error) {
	if _, ok := f.groups[g.Id()]; ok {
		return nil, fmt.Errorf("fake: group %v already exists", g.Id())
	}
	f.create(g, operationID)
	return g, nil
}

func (f *fakeGroupRepo) InsertPostgraduateGroup(_ context.Context, g *models.PostgraduateGroup, operationID uuid.UUID) (*models.PostgraduateGroup, error) {
	if _, ok := f.groups[g.Id()]; ok {
		return nil, fmt.Errorf("fake: group %v already exists", g.Id())
	}
	f.create(g, operationID)
	return g, nil
}

func (f *fakeGroupRepo) GetStudentGroup(_ context.Context, id uuid.UUID) (*models.StudentGroup, error) {
	g, ok := f.groups[id].(*models.StudentGroup)
	if !ok {
		return nil, models.ErrUnknownGroup
	}
	c := *g
	return &c, nil
}

func (f *fakeGroupRepo) GetPostgraduateGroup(_ context.Context, id uuid.UUID) (*models.PostgraduateGroup, error) {
	g, ok := f.groups[id].(*models.PostgraduateGroup)
	if !ok {
		return nil, models.ErrUnknownGroup
	}
	c := *g
	return &c, nil
}

func (f *fakeGroupRepo) ApplyGroupActions(_ context.Context, actions []*models.GroupAction) error {
	for _, a := range actions {
		if _, ok := f.groups[a.GroupID()]; !ok {
			return models.ErrUnknownGroup
		}
		f.groups[a.GroupID()] = a.NewGroup()
		f.actions = append(f.actions, *a)
	}
	return nil
}

func (f *fakeGroupRepo) filterActions(keep func(models.GroupAction) bool) []models.GroupAction {
	var res []models.GroupAction
	for _, a := range f.actions {
		if keep(a) {
			res = append(res, a)
		}
	}
	return sortByID(res)
}

func (f *fakeGroupRepo) GetGroupsActions(context.Context) ([]models.GroupAction, error) {
	return f.filterActions(func(models.GroupAction) bool { return true }), nil
}

func (f *fakeGroupRepo) GetGroupActions(_ context.Context, id uuid.UUID) ([]models.GroupAction, error) {
	return f.filterActions(func(a models.GroupAction) bool { return a.GroupID() == id }), nil
}

func (f *fakeGroupRepo) GetGroupActionsByOperation(_ context.Context, operationID uuid.UUID) ([]models.GroupAction, error) {
	return f.filterActions(func(a models.GroupAction) bool { return a.OperationID() == operationID }), nil
}

// crudRecordData данные записи для тестов; hours задаёт часы лекций
func crudRecordData(section string, hours int) models.RecordData {
	plan := models.NewPlan(models.NewBudgetContract(10, 0), map[models.RecordType]int{models.RecordTypeLecture: hours, models.RecordTypeLab: hours / 2}, nil, nil, nil)
	return models.NewRecordData(models.TermFirst, section, uuid.NewV7(), nil, models.WorkTypeP, 144, plan, nil)
}
