package httptransport

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

// yearLoad записи года (удалённые тоже) с формами обучения - вход сводных ведомостей
type yearLoad struct {
	year    models.Year
	records []models.Record
	load    []models.LoadRecord
}

func (h *Handler) yearLoad(ctx context.Context, r *refs, yearID uuid.UUID) (*yearLoad, error) {
	year, err := h.s.Years.GetYear(ctx, yearID)
	if err != nil {
		return nil, err
	}
	records, err := h.s.Records.GetRecords(ctx, yearID, true)
	if err != nil {
		return nil, err
	}
	load, err := mapSlice(records, func(rec models.Record) (models.LoadRecord, error) {
		types, err := mapSlice(rec.Data().Groups(), func(id uuid.UUID) (models.GroupType, error) {
			g, err := r.groups.get(ctx, id)
			return g.Data().GroupType(), err
		})
		if err != nil {
			return models.LoadRecord{}, err
		}
		form, err := models.RecordStudyForm(types)
		return models.LoadRecord{Data: rec.Data(), Form: form}, err
	})
	if err != nil {
		return nil, err
	}
	return &yearLoad{year: *year, records: records, load: load}, nil
}

func apiCalculations(c models.Calculation) api.Calculations {
	return api.Calculations{
		FullTimeHoursTerm1:     c.FullTimeHoursTerm1,
		FullTimeHoursTerm2:     c.FullTimeHoursTerm2,
		PostgraduateHoursTerm1: c.PostgraduateHoursTerm1,
		PostgraduateHoursTerm2: c.PostgraduateHoursTerm2,
		ExtraHoursTerm1:        c.ExtraHoursTerm1,
		ExtraHoursTerm2:        c.ExtraHoursTerm2,
		CalculatedWage:         c.CalculatedWage,
		ExtraWage:              c.ExtraWage,
		PartTimeHoursTerm1:     c.PartTimeHoursTerm1,
		PartTimeHoursTerm2:     c.PartTimeHoursTerm2,
		PartTimeCostYearly:     c.PartTimeCostYearly,
		WageDiffHours:          c.WageDiffHours,
	}
}

func (h *Handler) GetYearTeachers(ctx context.Context, params api.GetYearTeachersParams) (api.GetYearTeachersRes, error) {
	r := h.refs()
	yl, err := h.yearLoad(ctx, r, params.YearId)
	if err != nil {
		return nil, err
	}
	staff, err := r.yearStaff(ctx, params.YearId)
	if err != nil {
		return nil, err
	}
	deletedUsers := models.DeletedIDs{}
	if err := addDeleted(ctx, r.users, deletedUsers); err != nil {
		return nil, err
	}
	sum := models.YearTeachersSummary(yl.year.Data(), staff, deletedUsers, yl.load)
	res := &api.GetYearTeachersOK{SummaryTeachers: make([]api.GetYearTeachersOKSummaryTeachersItem, 0, len(sum.Rows))}
	for _, row := range sum.Rows {
		t, err := yearTeacherResponse(ctx, r, &row.Teacher)
		if err != nil {
			return nil, err
		}
		ac := apiCalculations(row.Calculation)
		res.SummaryTeachers = append(res.SummaryTeachers, api.GetYearTeachersOKSummaryTeachersItem{
			ID: t.ID, Job: t.Job, Wage: t.Wage, YearId: t.YearId, UserId: t.UserId, User: t.User, DeletedAt: t.DeletedAt,
			FullTimeHoursTerm1: ac.FullTimeHoursTerm1, FullTimeHoursTerm2: ac.FullTimeHoursTerm2,
			PostgraduateHoursTerm1: ac.PostgraduateHoursTerm1, PostgraduateHoursTerm2: ac.PostgraduateHoursTerm2,
			ExtraHoursTerm1: ac.ExtraHoursTerm1, ExtraHoursTerm2: ac.ExtraHoursTerm2,
			CalculatedWage: ac.CalculatedWage, ExtraWage: ac.ExtraWage,
			PartTimeHoursTerm1: ac.PartTimeHoursTerm1, PartTimeHoursTerm2: ac.PartTimeHoursTerm2,
			PartTimeCostYearly: ac.PartTimeCostYearly, WageDiffHours: ac.WageDiffHours,
		})
	}
	res.SummaryTier1 = apiCalculations(sum.Tiers[1])
	res.SummaryTier2 = apiCalculations(sum.Tiers[2])
	res.SummaryTier3 = apiCalculations(sum.Tiers[3])
	res.SummaryOverall = apiCalculations(sum.Overall)
	res.SummaryIncomplete = apiCalculations(sum.Undistributed)
	return res, nil
}

// GetRecordsByYearAndTeacher записи года с часами преподавателя; teacherId - пользователь, его строка состава
// года (удалённая тоже) с должностью преподавателя. Нет строки или там диспетчер - models.ErrTeacherNotFound
func (h *Handler) GetRecordsByYearAndTeacher(ctx context.Context, params api.GetRecordsByYearAndTeacherParams) (api.GetRecordsByYearAndTeacherRes, error) {
	r := h.refs()
	yl, err := h.yearLoad(ctx, r, params.YearId)
	if err != nil {
		return nil, err
	}
	staff, err := r.yearStaff(ctx, params.YearId)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(staff, func(t models.YearTeacher) bool { return t.UserID() == params.TeacherId })
	if i < 0 || !staff[i].IsTeacher() {
		return nil, fmt.Errorf("%w: user %v in year %v", models.ErrTeacherNotFound, params.TeacherId, params.YearId)
	}
	teacher := staff[i]
	t, err := yearTeacherResponse(ctx, r, &teacher)
	if err != nil {
		return nil, err
	}
	res := &api.GetRecordsByYearAndTeacherOK{
		Teacher:      t,
		Calculations: apiCalculations(models.TeacherCalculation(yl.year.Data(), teacher.Data(), yl.load)),
		Records:      []api.RecordResponse{},
	}
	for i := range yl.records {
		if !yl.records[i].Data().HasTeacher(teacher.UserID()) {
			continue
		}
		rec, err := recordResponse(ctx, r, &yl.records[i])
		if err != nil {
			return nil, err
		}
		res.Records = append(res.Records, rec)
	}
	return res, nil
}

// planHours часы по видам занятий; нулевые не отдаются
func planHours(byType map[models.RecordType]int) (api.PlanHours, error) {
	var res api.PlanHours
	fields := map[models.RecordType]*api.OptInt{
		models.RecordTypeLecture: &res.Lecture, models.RecordTypePractice: &res.Practice,
		models.RecordTypeKsr: &res.Ksr, models.RecordTypeLab: &res.Lab, models.RecordTypeExam: &res.Exam,
		models.RecordTypePass: &res.Pass, models.RecordTypeDiffPass: &res.DiffPass,
		models.RecordTypeCourseWork: &res.CourseWork, models.RecordTypeCourseProject: &res.CourseProject,
		models.RecordTypeControlWork: &res.ControlWork, models.RecordTypeStudyPractice: &res.StudyPractice,
		models.RecordTypeIndustrialPractice:  &res.IndustrialPractice,
		models.RecordTypePreGraduatePractice: &res.PreGraduatePractice, models.RecordTypeThesis: &res.Thesis,
		models.RecordTypeGek: &res.Gek, models.RecordTypeStateExam: &res.StateExam,
		models.RecordTypeThesisReview: &res.ThesisReview,
	}
	for t, hours := range byType {
		f, ok := fields[t]
		if !ok {
			return api.PlanHours{}, unexpectedEnum(t)
		}
		if hours != 0 {
			*f = api.NewOptInt(hours)
		}
	}
	return res, nil
}

func (h *Handler) GetYearDisciplines(ctx context.Context, params api.GetYearDisciplinesParams) (api.GetYearDisciplinesRes, error) {
	r := h.refs()
	yl, err := h.yearLoad(ctx, r, params.YearId)
	if err != nil {
		return nil, err
	}
	deletedEntities, err := r.deletedEntityIDs(ctx)
	if err != nil {
		return nil, err
	}
	deletedYearTeachers, err := r.deletedYearTeacherIDs(ctx, params.YearId)
	if err != nil {
		return nil, err
	}
	summaries := models.YearDisciplines(yl.records, deletedEntities, deletedYearTeachers, showDeleted(params.ShowDeleted))
	res := make(api.GetYearDisciplinesOKApplicationJSON, 0, len(summaries))
	for _, sum := range summaries {
		discipline, err := r.disciplines.get(ctx, sum.DisciplineID)
		if err != nil {
			return nil, err
		}
		teachers, err := mapSlice(sum.TeacherIDs, func(id uuid.UUID) (api.EntityRef, error) { return r.user(ctx, id) })
		if err != nil {
			return nil, err
		}
		slices.SortFunc(teachers, func(a, b api.EntityRef) int {
			return cmp.Or(cmp.Compare(a.Name, b.Name), a.ID.Compare(b.ID))
		})
		dr := disciplineResponse(&discipline)
		res = append(res, api.GetYearDisciplinesOKItem{
			ID: dr.ID, Name: dr.Name, DeletedAt: dr.DeletedAt,
			PlanHoursTotal: sum.PlanHours, DistributedHoursTotal: sum.DistributedHours,
			IsComplete: sum.IsComplete, HasErrors: sum.HasErrors, HasDeleted: sum.HasDeleted, HasFlagged: sum.HasFlagged,
			Teachers: teachers,
		})
	}
	slices.SortFunc(res, func(a, b api.GetYearDisciplinesOKItem) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), a.ID.Compare(b.ID))
	})
	return &res, nil
}

func (h *Handler) GetRecordsByYearAndDiscipline(ctx context.Context, params api.GetRecordsByYearAndDisciplineParams) (api.GetRecordsByYearAndDisciplineRes, error) {
	r := h.refs()
	yl, err := h.yearLoad(ctx, r, params.YearId)
	if err != nil {
		return nil, err
	}
	discipline, err := h.s.Disciplines.GetDiscipline(ctx, params.DisciplineId)
	if err != nil {
		return nil, err
	}
	res := &api.GetRecordsByYearAndDisciplineOK{
		Discipline: *disciplineResponse(discipline),
		Records:    []api.RecordResponse{},
	}
	for i := range yl.records {
		d := yl.records[i].Data()
		if d.DisciplineID() != discipline.ID() || !d.ShownInYear(showDeleted(params.ShowDeleted)) {
			continue
		}
		rec, err := recordResponse(ctx, r, &yl.records[i])
		if err != nil {
			return nil, err
		}
		res.Records = append(res.Records, rec)
	}
	plan, distributed := models.DisciplineHours(yl.records, discipline.ID())
	if res.PlanHours, err = planHours(plan); err != nil {
		return nil, err
	}
	if res.DistributedHours, err = planHours(distributed); err != nil {
		return nil, err
	}
	return res, nil
}
