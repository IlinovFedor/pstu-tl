package httptransport

import (
	"context"
	"fmt"
	"strings"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
)

var terms = map[api.Term]models.Term{
	api.Term1: models.TermFirst,
	api.Term2: models.TermSecond,
}

var recordTypes = map[api.RecordType]models.RecordType{
	api.RecordTypeLecture:             models.RecordTypeLecture,
	api.RecordTypePractice:            models.RecordTypePractice,
	api.RecordTypeKsr:                 models.RecordTypeKsr,
	api.RecordTypeLab:                 models.RecordTypeLab,
	api.RecordTypeExam:                models.RecordTypeExam,
	api.RecordTypePass:                models.RecordTypePass,
	api.RecordTypeDiffPass:            models.RecordTypeDiffPass,
	api.RecordTypeCourseWork:          models.RecordTypeCourseWork,
	api.RecordTypeCourseProject:       models.RecordTypeCourseProject,
	api.RecordTypeControlWork:         models.RecordTypeControlWork,
	api.RecordTypeStudyPractice:       models.RecordTypeStudyPractice,
	api.RecordTypeIndustrialPractice:  models.RecordTypeIndustrialPractice,
	api.RecordTypePreGraduatePractice: models.RecordTypePreGraduatePractice,
	api.RecordTypeThesis:              models.RecordTypeThesis,
	api.RecordTypeGek:                 models.RecordTypeGek,
	api.RecordTypeStateExam:           models.RecordTypeStateExam,
	api.RecordTypeThesisReview:        models.RecordTypeThesisReview,
}

// subgroups подгруппа в API (0, 1, 2; у запроса, ответа и состояния свои типы-числа) и models
var subgroups = map[int]models.SubgroupType{
	0: models.SubgroupTypeBoth,
	1: models.SubgroupTypeFirst,
	2: models.SubgroupTypeSecond,
}

// classroomRequirements требования к аудитории: значение API и бит маски models, в порядке ответа
var classroomRequirements = []struct {
	value api.ClassroomRequirement
	bit   models.ClassroomRequirements
}{
	{api.ClassroomRequirementInteractiveBoard, models.RequirementInteractiveBoard},
	{api.ClassroomRequirementMultimedia, models.RequirementMultimedia},
	{api.ClassroomRequirementMarkerBoard, models.RequirementMarkerBoard},
}

var recordIssues = map[models.RecordIssue]api.RecordIssue{
	models.RecordIssueOverDistributed:               api.RecordIssueOverDistributed,
	models.RecordIssueDeletedTeacher:                api.RecordIssueDeletedTeacher,
	models.RecordIssueDeletedRecordWithDistribution: api.RecordIssueDeletedRecordWithDistribution,
}

// keyOf ключ значения v в m
func keyOf[K, V comparable](m map[K]V, v V) (K, bool) {
	for k, mv := range m {
		if mv == v {
			return k, true
		}
	}
	var zero K
	return zero, false
}

// newRecordData данные записи из запроса; deletedAt ставит usecase
func newRecordData(req *api.RecordRequest) (models.RecordData, error) {
	term, ok := terms[req.Term]
	if !ok {
		return models.RecordData{}, fmt.Errorf("%w: unexpected term %d", models.ErrBadRequest, req.Term)
	}
	recordType, ok := recordTypes[req.RecordType]
	if !ok {
		return models.RecordData{}, fmt.Errorf("%w: unexpected record type %q", models.ErrBadRequest, req.RecordType)
	}
	subgroup, ok := subgroups[int(req.Subgroup)]
	if !ok {
		return models.RecordData{}, fmt.Errorf("%w: unexpected subgroup %d", models.ErrBadRequest, req.Subgroup)
	}
	var requirements models.ClassroomRequirements
	for _, v := range req.Requirements {
		i := indexOfRequirement(v)
		if i < 0 {
			return models.RecordData{}, fmt.Errorf("%w: unexpected classroom requirement %q", models.ErrBadRequest, v)
		}
		requirements |= classroomRequirements[i].bit
	}
	teachers := make([]models.TeacherHours, 0, len(req.Teachers))
	for _, t := range req.Teachers {
		teachers = append(teachers, models.NewTeacherHours(t.TeacherId, t.Hours, t.IsExtra))
	}

	d := models.NewRecordData(term, req.DisciplineId, req.Groups, subgroup, req.Students, recordType, req.Hours, nil)
	d.SetStream(req.Stream.Ptr())
	d.SetClassroomID(req.ClassroomId.Ptr())
	d.SetRequirements(requirements)
	d.SetComment(req.Comment)
	d.SetWeeklyHours(req.BeforeWeek1, req.BeforeWeek2, req.AfterWeek1, req.AfterWeek2)
	// TODO: спека обещает порядок назначений как в запросе, а models хранит их по (teacherId, isExtra)
	d.SetTeachers(teachers)
	d.SetFlagged(req.Flagged)
	return d, nil
}

func indexOfRequirement(v api.ClassroomRequirement) int {
	for i, r := range classroomRequirements {
		if r.value == v {
			return i
		}
	}
	return -1
}

// ensureRecordRefs проверяет дисциплину, группы и аудиторию записи (удалённые допустимы): без проверки
// неизвестный id дошёл бы до внешнего ключа БД. Преподавателей проверяет usecase
// TODO: проверка ссылок записи место в usecases.RecordService
func ensureRecordRefs(ctx context.Context, r *refs, d models.RecordData) error {
	if err := r.disciplines.ensure(ctx, d.DisciplineID(), models.ErrUnknownDiscipline); err != nil {
		return err
	}
	for _, id := range d.Groups() {
		if err := r.groups.ensure(ctx, id, models.ErrUnknownGroup); err != nil {
			return err
		}
	}
	if id := d.ClassroomID(); id != nil {
		return r.classrooms.ensure(ctx, *id, models.ErrUnknownClassroom)
	}
	return nil
}

// recordFields поля записи в API, общие для RecordData и RecordResponse
type recordFields struct {
	term         api.Term
	recordType   api.RecordType
	subgroup     int
	requirements []api.ClassroomRequirement
	teachers     []api.TeacherHours
}

func newRecordFields(ctx context.Context, r *refs, d models.RecordData) (recordFields, error) {
	term, ok := keyOf(terms, d.Term())
	if !ok {
		return recordFields{}, fmt.Errorf("unexpected term %d", d.Term())
	}
	recordType, ok := keyOf(recordTypes, d.RecordType())
	if !ok {
		return recordFields{}, fmt.Errorf("unexpected record type %d", d.RecordType())
	}
	subgroup, ok := keyOf(subgroups, d.Subgroup())
	if !ok {
		return recordFields{}, fmt.Errorf("unexpected subgroup %d", d.Subgroup())
	}
	requirements := make([]api.ClassroomRequirement, 0, len(classroomRequirements))
	var known models.ClassroomRequirements
	for _, req := range classroomRequirements {
		known |= req.bit
		if d.Requirements().Has(req.bit) {
			requirements = append(requirements, req.value)
		}
	}
	if extra := d.Requirements() &^ known; extra != 0 {
		return recordFields{}, fmt.Errorf("unexpected classroom requirements %b", extra)
	}
	teachers, err := mapSlice(d.Teachers(), func(t models.TeacherHours) (api.TeacherHours, error) {
		teacher, err := r.user(ctx, t.TeacherID())
		return api.TeacherHours{
			TeacherId: t.TeacherID(),
			Teacher:   api.NewOptEntityRef(teacher),
			Hours:     t.Hours(),
			IsExtra:   t.IsExtra(),
		}, err
	})
	if err != nil {
		return recordFields{}, err
	}
	return recordFields{term: term, recordType: recordType, subgroup: subgroup, requirements: requirements, teachers: teachers}, nil
}

// recordData состояние записи для истории и операций
func recordData(ctx context.Context, r *refs, d models.RecordData) (api.RecordData, error) {
	f, err := newRecordFields(ctx, r, d)
	if err != nil {
		return api.RecordData{}, err
	}
	return api.RecordData{
		Term:         f.term,
		DisciplineId: d.DisciplineID(),
		Groups:       d.Groups(),
		Subgroup:     api.RecordDataSubgroup(f.subgroup),
		Students:     d.Students(),
		RecordType:   f.recordType,
		Hours:        d.Hours(),
		Stream:       api.NewNilIntFromPtr(d.Stream()),
		ClassroomId:  api.NewNilUUIDFromPtr(d.ClassroomID()),
		Requirements: f.requirements,
		Comment:      d.Comment(),
		BeforeWeek1:  d.BeforeWeek1(),
		BeforeWeek2:  d.BeforeWeek2(),
		AfterWeek1:   d.AfterWeek1(),
		AfterWeek2:   d.AfterWeek2(),
		Teachers:     f.teachers,
		Flagged:      d.IsFlagged(),
		DeletedAt:    api.NewNilDateTimeFromPtr(d.DeletedAt()),
	}, nil
}

// recordIssuesOf мягкие ошибки записи (models.RecordData.Issues) в API
func recordIssuesOf(ctx context.Context, r *refs, d models.RecordData) ([]api.RecordIssue, error) {
	deleted := make(map[uuid.UUID]bool)
	for _, t := range d.Teachers() {
		v, err := r.userDeleted(ctx, t.TeacherID())
		if err != nil {
			return nil, err
		}
		deleted[t.TeacherID()] = v
	}
	issues := d.Issues(func(id uuid.UUID) bool { return deleted[id] })
	return mapSlice(issues, func(issue models.RecordIssue) (api.RecordIssue, error) {
		if v, ok := recordIssues[issue]; ok {
			return v, nil
		}
		return "", fmt.Errorf("unexpected record issue %d", issue)
	})
}

// recordResponse ответ по записи: связанные сущности с именами, курс групп в году записи, распределённые
// часы, полнота и мягкие ошибки
func recordResponse(ctx context.Context, r *refs, rec *models.Record) (api.RecordResponse, error) {
	d := rec.Data()
	f, err := newRecordFields(ctx, r, d)
	if err != nil {
		return api.RecordResponse{}, err
	}
	discipline, err := r.discipline(ctx, d.DisciplineID())
	if err != nil {
		return api.RecordResponse{}, err
	}
	year, err := r.year(ctx, rec.YearID())
	if err != nil {
		return api.RecordResponse{}, err
	}
	groups, err := mapSlice(d.Groups(), func(id uuid.UUID) (api.RecordGroupResponse, error) {
		g, err := r.groups.get(ctx, id)
		if err != nil {
			return api.RecordGroupResponse{}, err
		}
		ref, err := r.group(ctx, id)
		return api.RecordGroupResponse{Group: ref, Course: g.Data().Course(year.Name())}, err
	})
	if err != nil {
		return api.RecordResponse{}, err
	}
	classroom := api.NilEntityRef{Null: true}
	if id := d.ClassroomID(); id != nil {
		ref, err := r.classroom(ctx, *id)
		if err != nil {
			return api.RecordResponse{}, err
		}
		classroom = api.NewNilEntityRef(ref)
	}
	issues, err := recordIssuesOf(ctx, r, d)
	if err != nil {
		return api.RecordResponse{}, err
	}
	return api.RecordResponse{
		ID:               rec.ID(),
		YearId:           rec.YearID(),
		Term:             f.term,
		Discipline:       discipline,
		Groups:           groups,
		Subgroup:         api.RecordResponseSubgroup(f.subgroup),
		Students:         d.Students(),
		RecordType:       f.recordType,
		Hours:            d.Hours(),
		Stream:           api.NewNilIntFromPtr(d.Stream()),
		Classroom:        classroom,
		Requirements:     f.requirements,
		Comment:          d.Comment(),
		BeforeWeek1:      d.BeforeWeek1(),
		BeforeWeek2:      d.BeforeWeek2(),
		AfterWeek1:       d.AfterWeek1(),
		AfterWeek2:       d.AfterWeek2(),
		Teachers:         f.teachers,
		DistributedHours: d.DistributedHours(),
		IsComplete:       d.IsComplete(),
		Flagged:          d.IsFlagged(),
		Issues:           issues,
		DeletedAt:        api.NewNilDateTimeFromPtr(d.DeletedAt()),
	}, nil
}

// recordResult ответ по одной записи
func (h *Handler) recordResult(ctx context.Context, rec *models.Record) (*api.RecordResponse, error) {
	res, err := recordResponse(ctx, h.refs(), rec)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (h *Handler) GetRecords(ctx context.Context, params api.GetRecordsParams) (api.GetRecordsRes, error) {
	if _, err := h.s.Years.GetYear(ctx, params.YearId); err != nil {
		return nil, err
	}
	items, err := h.s.Records.GetRecords(ctx, params.YearId, showDeleted(params.ShowDeleted))
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(items, func(item models.Record) (api.RecordResponse, error) {
		return recordResponse(ctx, r, &item)
	})
	if err != nil {
		return nil, err
	}
	out := api.GetRecordsOKApplicationJSON(res)
	return &out, nil
}

func (h *Handler) GetRecord(ctx context.Context, params api.GetRecordParams) (api.GetRecordRes, error) {
	item, err := h.s.Records.GetRecord(ctx, params.RecordId)
	if err != nil {
		return nil, err
	}
	return h.recordResult(ctx, item)
}

func (h *Handler) CreateRecord(ctx context.Context, req *api.RecordRequest, params api.CreateRecordParams) (api.CreateRecordRes, error) {
	data, err := newRecordData(req)
	if err != nil {
		return nil, err
	}
	if err := ensureRecordRefs(ctx, h.refs(), data); err != nil {
		return nil, err
	}
	item, err := h.s.Records.CreateRecord(ctx, params.YearId, data)
	if err != nil {
		return nil, err
	}
	return h.recordResult(ctx, item)
}

func (h *Handler) UpdateRecord(ctx context.Context, req *api.RecordRequest, params api.UpdateRecordParams) (api.UpdateRecordRes, error) {
	data, err := newRecordData(req)
	if err != nil {
		return nil, err
	}
	if err := ensureRecordRefs(ctx, h.refs(), data); err != nil {
		return nil, err
	}
	item, err := h.s.Records.UpdateRecord(ctx, params.RecordId, data)
	if err != nil {
		return nil, err
	}
	return h.recordResult(ctx, item)
}

func (h *Handler) DeleteRecord(ctx context.Context, params api.DeleteRecordParams) (api.DeleteRecordRes, error) {
	if _, err := h.s.Records.DeleteRecord(ctx, params.RecordId); err != nil {
		return nil, err
	}
	return &api.DeleteRecordNoContent{}, nil
}

func (h *Handler) RestoreRecord(ctx context.Context, params api.RestoreRecordParams) (api.RestoreRecordRes, error) {
	item, err := h.s.Records.RestoreRecord(ctx, params.RecordId)
	if err != nil {
		return nil, err
	}
	return h.recordResult(ctx, item)
}

// BatchRecordsEdit массовая правка преподавателей и пометок; ничего не изменилось - logSet null
func (h *Handler) BatchRecordsEdit(ctx context.Context, req *api.BatchRecordsEditReq) (api.BatchRecordsEditRes, error) {
	batch := usecases.RecordBatch{
		RecordIDs:     req.RecordIds,
		AssignTeacher: req.AssignTeacherId.Ptr(),
		AssignIsExtra: req.AssignIsExtra.Or(false),
		ClearTeachers: req.ClearTeachers.Or(false),
	}
	if v, ok := req.SetFlagged.Get(); ok {
		batch.SetFlagged = &v
	}
	logSet, err := h.s.Records.BatchEdit(ctx, batch)
	if err != nil {
		return nil, err
	}
	if logSet == nil {
		return &api.BatchRecordsEditOK{LogSet: api.NilLogSet{Null: true}}, nil
	}
	res, err := h.logSetResult(ctx, logSet.ID())
	if err != nil {
		return nil, err
	}
	return &api.BatchRecordsEditOK{LogSet: api.NewNilLogSet(*res)}, nil
}

// recordEntityName имя записи в изменениях: дисциплина и группы через запятую (`Математика, ЭТФ АСУ -21-1б`)
func recordEntityName(ctx context.Context, r *refs, d models.RecordData) (string, error) {
	discipline, err := r.discipline(ctx, d.DisciplineID())
	if err != nil {
		return "", err
	}
	parts := []string{discipline.Name}
	for _, id := range d.Groups() {
		g, err := r.group(ctx, id)
		if err != nil {
			return "", err
		}
		parts = append(parts, g.Name)
	}
	return strings.Join(parts, ", "), nil
}

// recordLogChange изменение записи: entity.name - дисциплина и группы по состоянию после операции
func recordLogChange(ctx context.Context, r *refs, l models.Log[models.RecordData]) (api.RecordLogChange, error) {
	name, err := recordEntityName(ctx, r, l.New())
	if err != nil {
		return api.RecordLogChange{}, err
	}
	newData, err := recordData(ctx, r, l.New())
	if err != nil {
		return api.RecordLogChange{}, err
	}
	res := api.RecordLogChange{
		EntityType: api.LogEntityTypeRecord,
		Entity:     api.EntityRef{ID: l.EntityID(), Name: name},
		Prev:       api.NilRecordData{Null: true},
		New:        newData,
	}
	if prev, ok := l.Prev(); ok {
		prevData, err := recordData(ctx, r, prev)
		if err != nil {
			return api.RecordLogChange{}, err
		}
		res.Prev = api.NewNilRecordData(prevData)
	}
	return res, nil
}

func (h *Handler) GetRecordHistory(ctx context.Context, params api.GetRecordHistoryParams) (api.GetRecordHistoryRes, error) {
	if _, err := h.s.Records.GetRecord(ctx, params.RecordId); err != nil {
		return nil, err
	}
	entries, err := h.s.Records.GetHistory(ctx, params.RecordId)
	if err != nil {
		return nil, err
	}
	r := h.refs()
	res, err := mapSlice(entries, func(e models.LogEntry[models.RecordData]) (api.RecordLogEntry, error) {
		ls, err := logSetSummary(ctx, r, e.LogSet)
		if err != nil {
			return api.RecordLogEntry{}, err
		}
		c, err := recordLogChange(ctx, r, e.Log)
		return api.RecordLogEntry{LogSet: ls, EntityType: c.EntityType, Entity: c.Entity, Prev: c.Prev, New: c.New}, err
	})
	if err != nil {
		return nil, err
	}
	out := api.GetRecordHistoryOKApplicationJSON(res)
	return &out, nil
}
