package httptransport

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"uuid"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
	"github.com/IlinovFedor/pstu-tl/internal/usecases"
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

// hasTeacher у записи есть назначение преподавателя id
func hasTeacher(d models.RecordData, id uuid.UUID) bool {
	return slices.ContainsFunc(d.Teachers(), func(t models.TeacherHours) bool { return t.TeacherID() == id })
}

// shownRecord запись попадает в выборки года: живая или удалённая с распределением
func shownRecord(d models.RecordData) bool {
	return d.DeletedAt() == nil || len(d.Teachers()) > 0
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
	teachers, err := h.s.Users.GetUsers(ctx, usecases.UserFilter{ShowDeleted: true, TeachersOnly: true})
	if err != nil {
		return nil, err
	}
	yd := yl.year.Data()
	var tiers [4]models.Calculation
	var overall models.Calculation
	res := &api.GetYearTeachersOK{SummaryTeachers: []api.GetYearTeachersOKSummaryTeachersItem{}}
	for _, t := range teachers {
		if t.Data().DeletedAt() != nil && !slices.ContainsFunc(yl.load, func(l models.LoadRecord) bool {
			return l.Data.DeletedAt() == nil && hasTeacher(l.Data, t.ID())
		}) {
			continue
		}
		c := models.TeacherCalculation(yd, t.ID(), t.Data(), yl.load)
		tiers[t.Data().Role().WageTier()] = tiers[t.Data().Role().WageTier()].Add(c)
		overall = overall.Add(c)
		u, err := userResponse(&t)
		if err != nil {
			return nil, err
		}
		ac := apiCalculations(c)
		res.SummaryTeachers = append(res.SummaryTeachers, api.GetYearTeachersOKSummaryTeachersItem{
			ID: u.ID, Name: u.Name, Role: u.Role, DepartmentId: u.DepartmentId, Wage: u.Wage, Login: u.Login,
			DeletedAt: u.DeletedAt, HasPassword: u.HasPassword,
			FullTimeHoursTerm1: ac.FullTimeHoursTerm1, FullTimeHoursTerm2: ac.FullTimeHoursTerm2,
			PostgraduateHoursTerm1: ac.PostgraduateHoursTerm1, PostgraduateHoursTerm2: ac.PostgraduateHoursTerm2,
			ExtraHoursTerm1: ac.ExtraHoursTerm1, ExtraHoursTerm2: ac.ExtraHoursTerm2,
			CalculatedWage: ac.CalculatedWage, ExtraWage: ac.ExtraWage,
			PartTimeHoursTerm1: ac.PartTimeHoursTerm1, PartTimeHoursTerm2: ac.PartTimeHoursTerm2,
			PartTimeCostYearly: ac.PartTimeCostYearly, WageDiffHours: ac.WageDiffHours,
		})
	}
	res.SummaryTier1 = apiCalculations(tiers[1])
	res.SummaryTier2 = apiCalculations(tiers[2])
	res.SummaryTier3 = apiCalculations(tiers[3])
	res.SummaryOverall = apiCalculations(overall)
	res.SummaryIncomplete = apiCalculations(models.UndistributedCalculation(yd, yl.load))
	return res, nil
}

func (h *Handler) GetRecordsByYearAndTeacher(ctx context.Context, params api.GetRecordsByYearAndTeacherParams) (api.GetRecordsByYearAndTeacherRes, error) {
	r := h.refs()
	yl, err := h.yearLoad(ctx, r, params.YearId)
	if err != nil {
		return nil, err
	}
	teacher, ok, err := r.users.find(ctx, params.TeacherId)
	if err != nil {
		return nil, err
	}
	if !ok || !teacher.Data().Role().IsTeacher() {
		return nil, fmt.Errorf("%w: %v", models.ErrTeacherNotFound, params.TeacherId)
	}
	u, err := userResponse(&teacher)
	if err != nil {
		return nil, err
	}
	res := &api.GetRecordsByYearAndTeacherOK{
		Teacher:      *u,
		Calculations: apiCalculations(models.TeacherCalculation(yl.year.Data(), teacher.ID(), teacher.Data(), yl.load)),
		Records:      []api.RecordResponse{},
	}
	for i := range yl.records {
		if !hasTeacher(yl.records[i].Data(), teacher.ID()) {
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
			return api.PlanHours{}, fmt.Errorf("unexpected record type %d", t)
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
	type summary struct {
		item     api.GetYearDisciplinesOKItem
		teachers map[uuid.UUID]bool
	}
	byID := map[uuid.UUID]*summary{}
	var order []uuid.UUID
	for i := range yl.records {
		d := yl.records[i].Data()
		if !shownRecord(d) {
			continue
		}
		s, ok := byID[d.DisciplineID()]
		if !ok {
			discipline, err := r.disciplines.get(ctx, d.DisciplineID())
			if err != nil {
				return nil, err
			}
			dr := disciplineResponse(&discipline)
			s = &summary{
				item: api.GetYearDisciplinesOKItem{
					ID: dr.ID, Name: dr.Name, DeletedAt: dr.DeletedAt, IsComplete: true, Teachers: []api.EntityRef{},
				},
				teachers: map[uuid.UUID]bool{},
			}
			byID[d.DisciplineID()] = s
			order = append(order, d.DisciplineID())
		}
		issues, err := recordIssuesOf(ctx, r, d)
		if err != nil {
			return nil, err
		}
		s.item.HasErrors = s.item.HasErrors || len(issues) > 0
		if d.DeletedAt() != nil {
			continue
		}
		s.item.PlanHoursTotal += d.Hours()
		s.item.DistributedHoursTotal += d.DistributedHours()
		s.item.IsComplete = s.item.IsComplete && d.IsComplete()
		for _, t := range d.Teachers() {
			if s.teachers[t.TeacherID()] {
				continue
			}
			s.teachers[t.TeacherID()] = true
			ref, err := r.user(ctx, t.TeacherID())
			if err != nil {
				return nil, err
			}
			s.item.Teachers = append(s.item.Teachers, ref)
		}
	}
	res := make(api.GetYearDisciplinesOKApplicationJSON, 0, len(order))
	for _, id := range order {
		s := byID[id]
		slices.SortFunc(s.item.Teachers, func(a, b api.EntityRef) int {
			return cmp.Or(cmp.Compare(a.Name, b.Name), a.ID.Compare(b.ID))
		})
		res = append(res, s.item)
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
	discipline, ok, err := r.disciplines.find(ctx, params.DisciplineId)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("%w: %v", models.ErrUnknownDiscipline, params.DisciplineId)
	}
	plan, distributed := map[models.RecordType]int{}, map[models.RecordType]int{}
	res := &api.GetRecordsByYearAndDisciplineOK{
		Discipline: *disciplineResponse(&discipline),
		Records:    []api.RecordResponse{},
	}
	for i := range yl.records {
		d := yl.records[i].Data()
		if d.DisciplineID() != discipline.ID() || !shownRecord(d) {
			continue
		}
		if d.DeletedAt() == nil {
			plan[d.RecordType()] += d.Hours()
			distributed[d.RecordType()] += d.DistributedHours()
		}
		rec, err := recordResponse(ctx, r, &yl.records[i])
		if err != nil {
			return nil, err
		}
		res.Records = append(res.Records, rec)
	}
	if res.PlanHours, err = planHours(plan); err != nil {
		return nil, err
	}
	if res.DistributedHours, err = planHours(distributed); err != nil {
		return nil, err
	}
	return res, nil
}
