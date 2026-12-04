package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

var _ usecases.GroupRepository = (*GroupRepository)(nil)

// GroupRepository группы студентов и аспирантов. Поля чужого вида в строке NULL
type GroupRepository struct {
	logStore[models.GroupData]
	db *DB
}

func NewGroupRepository(db *DB) *GroupRepository {
	return &GroupRepository{
		logStore: logStore[models.GroupData]{db: db, domain: sqlcgen.LogDomainGroup, decode: decodeSnapshot(groupData)},
		db:       db,
	}
}

func groupData(r sqlcgen.Group) (models.GroupData, error) {
	typ, err := groupTypes.goValue(r.GroupType)
	if err != nil {
		return models.GroupData{}, err
	}
	if typ == models.GroupTypePostgraduate {
		if r.DepartmentID == nil || r.Snr == nil {
			return models.GroupData{}, fmt.Errorf("postgraduate group %v without department or snr", r.ID)
		}
		fields := models.NewPostgraduateGroupFields(*r.DepartmentID, *r.Snr)
		return models.NewPostgraduateGroupData(r.SpecializationID, int(r.YearOfEnrollment), fields, r.DeletedAt), nil
	}
	if r.FacultyID == nil || r.SequenceNumber == nil {
		return models.GroupData{}, fmt.Errorf("student group %v without faculty or sequence number", r.ID)
	}
	fields := models.NewStudentGroupFields(*r.FacultyID, int(*r.SequenceNumber))
	return models.NewStudentGroupData(r.SpecializationID, int(r.YearOfEnrollment), typ, fields, r.DeletedAt)
}

func toGroup(r sqlcgen.Group) (models.Group, error) {
	d, err := groupData(r)
	if err != nil {
		return models.Group{}, err
	}
	return *models.NewGroup(r.ID, d), nil
}

func groupRow(id uuid.UUID, d models.GroupData) (sqlcgen.Group, error) {
	typ, err := groupTypes.pg(d.GroupType())
	if err != nil {
		return sqlcgen.Group{}, err
	}
	row := sqlcgen.Group{
		ID: id, SpecializationID: d.SpecializationID(), YearOfEnrollment: int32(d.YearOfEnrollment()),
		GroupType: typ, DeletedAt: d.DeletedAt(),
	}
	if s, ok := d.Student(); ok {
		facultyID, seq := s.FacultyID(), int32(s.SequenceNumber())
		row.FacultyID, row.SequenceNumber = &facultyID, &seq
	}
	if p, ok := d.Postgraduate(); ok {
		departmentID, snr := p.DepartmentID(), p.Snr()
		row.DepartmentID, row.Snr = &departmentID, &snr
	}
	return row, nil
}

func (r *GroupRepository) InsertGroup(ctx context.Context, group *models.Group) error {
	row, err := groupRow(group.ID(), group.Data())
	if err != nil {
		return err
	}
	err = r.db.q(ctx).InsertGroup(ctx, sqlcgen.InsertGroupParams{
		ID: row.ID, SpecializationID: row.SpecializationID, YearOfEnrollment: row.YearOfEnrollment,
		GroupType: row.GroupType, FacultyID: row.FacultyID, SequenceNumber: row.SequenceNumber,
		DepartmentID: row.DepartmentID, Snr: row.Snr, DeletedAt: row.DeletedAt,
	})
	return mapErr(err)
}

func (r *GroupRepository) UpsertGroups(ctx context.Context, groups []*models.Group) ([]models.Group, error) {
	if len(groups) == 0 {
		return nil, nil
	}
	rows := make([]sqlcgen.Group, 0, len(groups))
	for _, g := range groups {
		row, err := groupRow(g.ID(), g.Data())
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return nil, err
	}
	res, err := r.db.q(ctx).UpsertGroups(ctx, data)
	if err != nil {
		return nil, mapErr(err)
	}
	return mapSlice(res, func(row sqlcgen.UpsertGroupsRow) (models.Group, error) {
		return toGroup(sqlcgen.Group(row))
	})
}

func (r *GroupRepository) GetGroup(ctx context.Context, id uuid.UUID) (*models.Group, error) {
	row, err := r.db.q(ctx).GetGroup(ctx, id)
	if err != nil {
		return nil, notFound(err, models.ErrUnknownGroup)
	}
	g, err := toGroup(row)
	return &g, err
}

func (r *GroupRepository) GetGroups(ctx context.Context, showDeleted bool) ([]models.Group, error) {
	rows, err := r.db.q(ctx).GetGroups(ctx, showDeleted)
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toGroup)
}

func (r *GroupRepository) GetGroupsByIDs(ctx context.Context, ids []uuid.UUID, showDeleted bool) ([]models.Group, error) {
	rows, err := r.db.q(ctx).GetGroupsByIDs(ctx, sqlcgen.GetGroupsByIDsParams{Ids: ids, ShowDeleted: showDeleted})
	if err != nil {
		return nil, err
	}
	return mapSlice(rows, toGroup)
}

func (r *GroupRepository) GetStates(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]models.GroupData, error) {
	rows, err := r.db.q(ctx).GetGroupStates(ctx, ids)
	if err != nil {
		return nil, err
	}
	res := make(map[uuid.UUID]models.GroupData, len(rows))
	for _, row := range rows {
		if res[row.ID], err = groupData(row); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (r *GroupRepository) SetStates(ctx context.Context, states map[uuid.UUID]models.GroupData) error {
	if len(states) == 0 {
		return nil
	}
	data, err := statesJSON(states, groupRow)
	if err != nil {
		return err
	}
	return mapErr(r.db.q(ctx).SetGroupStates(ctx, data))
}
