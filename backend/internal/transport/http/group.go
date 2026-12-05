package httptransport

import (
	"context"
	"fmt"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

var studentGroupTypes = map[api.StudentGroupType]models.GroupType{
	api.StudentGroupType_0: models.GroupTypeBachelor,
	api.StudentGroupType_1: models.GroupTypeBachelorPartTime,
	api.StudentGroupType_2: models.GroupTypeBachelorPartTimeAccelerated,
	api.StudentGroupType_3: models.GroupTypeSpecialist,
	api.StudentGroupType_4: models.GroupTypeSpecialistPartTime,
	api.StudentGroupType_5: models.GroupTypeSpecialistPartTimeAccelerated,
	api.StudentGroupType_6: models.GroupTypeMaster,
	api.StudentGroupType_7: models.GroupTypeMasterPartTime,
}

// apiStudentGroupType тип студенческой группы в API; тип аспирантов сюда не попадает
func apiStudentGroupType(t models.GroupType) (api.StudentGroupType, error) {
	for apiType, modelType := range studentGroupTypes {
		if modelType == t {
			return apiType, nil
		}
	}
	return "", fmt.Errorf("unexpected student group type %d", t)
}

// groupParts состояние группы в API: заполнено ровно одно из student и postgraduate
type groupParts struct {
	student      *api.StudentGroupData
	postgraduate *api.PostgraduateGroupData
}

func newGroupParts(d models.GroupData) (groupParts, error) {
	deletedAt := api.NewNilDateTimeFromPtr(d.DeletedAt())
	if pg, ok := d.Postgraduate(); ok {
		return groupParts{postgraduate: &api.PostgraduateGroupData{
			SpecializationId: d.SpecializationID(),
			DepartmentId:     pg.DepartmentID(),
			Snr:              pg.Snr(),
			YearOfEnrollment: d.YearOfEnrollment(),
			GroupType:        api.PostgraduateGroupDataGroupType_,
			DeletedAt:        deletedAt,
		}}, nil
	}
	st, ok := d.Student()
	if !ok {
		return groupParts{}, fmt.Errorf("group data has neither student nor postgraduate fields")
	}
	groupType, err := apiStudentGroupType(d.GroupType())
	if err != nil {
		return groupParts{}, err
	}
	return groupParts{student: &api.StudentGroupData{
		FacultyId:        st.FacultyID(),
		SpecializationId: d.SpecializationID(),
		YearOfEnrollment: d.YearOfEnrollment(),
		SequenceNumber:   st.SequenceNumber(),
		GroupType:        groupType,
		DeletedAt:        deletedAt,
	}}, nil
}

func groupData(d models.GroupData) (api.GroupData, error) {
	p, err := newGroupParts(d)
	if err != nil {
		return api.GroupData{}, err
	}
	if p.postgraduate != nil {
		return api.NewPostgraduateGroupDataGroupData(*p.postgraduate), nil
	}
	return api.NewStudentGroupDataGroupData(*p.student), nil
}

// groupResponse ответ по группе; displayName считается по её текущему состоянию
func groupResponse(ctx context.Context, r *refs, g *models.Group) (api.GroupResponse, error) {
	p, err := newGroupParts(g.Data())
	if err != nil {
		return api.GroupResponse{}, err
	}
	displayName, err := r.groupDisplayName(ctx, g.Data())
	if err != nil {
		return api.GroupResponse{}, err
	}
	if pg := p.postgraduate; pg != nil {
		return api.NewPostgraduateGroupResponseGroupResponse(api.PostgraduateGroupResponse{
			ID:               g.ID(),
			SpecializationId: pg.SpecializationId,
			DepartmentId:     pg.DepartmentId,
			Snr:              pg.Snr,
			YearOfEnrollment: pg.YearOfEnrollment,
			GroupType:        api.PostgraduateGroupResponseGroupType_,
			DeletedAt:        pg.DeletedAt,
			DisplayName:      displayName,
		}), nil
	}
	st := p.student
	return api.NewStudentGroupResponseGroupResponse(api.StudentGroupResponse{
		ID:               g.ID(),
		FacultyId:        st.FacultyId,
		SpecializationId: st.SpecializationId,
		YearOfEnrollment: st.YearOfEnrollment,
		SequenceNumber:   st.SequenceNumber,
		GroupType:        st.GroupType,
		DeletedAt:        st.DeletedAt,
		DisplayName:      displayName,
	}), nil
}

// groupResult ответ по одной группе
func (h *Handler) groupResult(ctx context.Context, g *models.Group) (*api.GroupResponse, error) {
	res, err := groupResponse(ctx, h.refs(), g)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (h *Handler) GetGroups(ctx context.Context, params api.GetGroupsParams) (api.GetGroupsRes, error) {
	items, err := h.s.Groups.GetGroups(ctx, showDeleted(params.ShowDeleted))
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(items, func(item models.Group) (api.GroupResponse, error) {
		return groupResponse(ctx, r, &item)
	})
	if err != nil {
		return nil, err
	}
	out := api.GetGroupsOKApplicationJSON(res)
	return &out, nil
}

func (h *Handler) GetGroup(ctx context.Context, params api.GetGroupParams) (api.GetGroupRes, error) {
	item, err := h.s.Groups.GetGroup(ctx, params.GroupId)
	if err != nil {
		return nil, err
	}
	return h.groupResult(ctx, item)
}

// CreateGroup создаёт группу по виду запроса.
// TODO: несуществующие факультет, специальность или кафедра в запросе дают 500, а не 404 codeUnknown*:
// GroupService их не проверяет, а нарушение внешнего ключа репозиторий в ошибку модели не переводит
func (h *Handler) CreateGroup(ctx context.Context, req api.GroupRequest) (api.CreateGroupRes, error) {
	var item *models.Group
	var err error
	switch req.Type {
	case api.StudentGroupBaseGroupRequest:
		b := req.StudentGroupBase
		groupType, ok := studentGroupTypes[b.GroupType]
		if !ok {
			return nil, fmt.Errorf("%w: unexpected group type %q", models.ErrBadRequest, b.GroupType)
		}
		item, err = h.s.Groups.CreateStudentGroup(ctx, b.FacultyId, b.SpecializationId, b.YearOfEnrollment, b.SequenceNumber, groupType)
	case api.PostgraduateGroupBaseGroupRequest:
		b := req.PostgraduateGroupBase
		item, err = h.s.Groups.CreatePostgraduateGroup(ctx, b.SpecializationId, b.DepartmentId, b.Snr, b.YearOfEnrollment)
	default:
		return nil, fmt.Errorf("unexpected group request type %q", req.Type)
	}
	if err != nil {
		return nil, err
	}
	return h.groupResult(ctx, item)
}

// UpdateGroup заменяет данные группы; вид запроса (студенты или аспиранты) задаёт вид группы,
// ограничения на смену вида накладывает usecase
func (h *Handler) UpdateGroup(ctx context.Context, req api.GroupRequest, params api.UpdateGroupParams) (api.UpdateGroupRes, error) {
	var item *models.Group
	var err error
	switch req.Type {
	case api.StudentGroupBaseGroupRequest:
		b := req.StudentGroupBase
		groupType, ok := studentGroupTypes[b.GroupType]
		if !ok {
			return nil, fmt.Errorf("%w: unexpected group type %q", models.ErrBadRequest, b.GroupType)
		}
		item, err = h.s.Groups.UpdateStudentGroup(ctx, params.GroupId, b.FacultyId, b.SpecializationId, b.YearOfEnrollment, b.SequenceNumber, groupType)
	case api.PostgraduateGroupBaseGroupRequest:
		b := req.PostgraduateGroupBase
		item, err = h.s.Groups.UpdatePostgraduateGroup(ctx, params.GroupId, b.SpecializationId, b.DepartmentId, b.Snr, b.YearOfEnrollment)
	default:
		return nil, fmt.Errorf("unexpected group request type %q", req.Type)
	}
	if err != nil {
		return nil, err
	}
	return h.groupResult(ctx, item)
}

func (h *Handler) DeleteGroup(ctx context.Context, params api.DeleteGroupParams) (api.DeleteGroupRes, error) {
	if err := h.s.Groups.DeleteGroup(ctx, params.GroupId); err != nil {
		return nil, err
	}
	return &api.DeleteGroupNoContent{}, nil
}

func (h *Handler) RestoreGroup(ctx context.Context, params api.RestoreGroupParams) (api.RestoreGroupRes, error) {
	item, err := h.s.Groups.RestoreGroup(ctx, params.GroupId)
	if err != nil {
		return nil, err
	}
	return h.groupResult(ctx, item)
}

// groupLogChange изменение группы: entity.name - displayName по состоянию после операции
func groupLogChange(ctx context.Context, r *refs, l models.Log[models.GroupData]) (api.GroupLogChange, error) {
	name, err := r.groupDisplayName(ctx, l.New())
	if err != nil {
		return api.GroupLogChange{}, err
	}
	newData, err := groupData(l.New())
	if err != nil {
		return api.GroupLogChange{}, err
	}
	res := api.GroupLogChange{
		EntityType: api.LogEntityTypeGroup,
		Entity:     api.EntityRef{ID: l.EntityID(), Name: name},
		Prev:       api.NilGroupData{Null: true},
		New:        newData,
	}
	if prev, ok := l.Prev(); ok {
		prevData, err := groupData(prev)
		if err != nil {
			return api.GroupLogChange{}, err
		}
		res.Prev = api.NewNilGroupData(prevData)
	}
	return res, nil
}

func (h *Handler) GetGroupHistory(ctx context.Context, params api.GetGroupHistoryParams) (api.GetGroupHistoryRes, error) {
	if _, err := h.s.Groups.GetGroup(ctx, params.GroupId); err != nil {
		return nil, err
	}
	entries, err := h.s.Groups.GetHistory(ctx, params.GroupId)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(entries, func(e models.LogEntry[models.GroupData]) (api.GroupLogEntry, error) {
		ls, err := logSetSummary(ctx, r, e.LogSet)
		if err != nil {
			return api.GroupLogEntry{}, err
		}
		c, err := groupLogChange(ctx, r, e.Log)
		return api.GroupLogEntry{LogSet: ls, EntityType: c.EntityType, Entity: c.Entity, Prev: c.Prev, New: c.New}, err
	})
	if err != nil {
		return nil, err
	}
	out := api.GetGroupHistoryOKApplicationJSON(res)
	return &out, nil
}
