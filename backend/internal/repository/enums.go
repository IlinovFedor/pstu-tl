package repository

import (
	"fmt"

	"github.com/IlinovFedor/pstu-tl/internal/models"
	"github.com/IlinovFedor/pstu-tl/internal/repository/sqlcgen"
)

// enumMap перевод перечисления Go (int) в ENUM PG и обратно (ADR 0004: метки - snake_case имён констант)
type enumMap[G comparable, P ~string] struct {
	toPG map[G]P
	toGo map[P]G
}

func newEnumMap[G comparable, P ~string](pairs map[G]P) enumMap[G, P] {
	m := enumMap[G, P]{toPG: pairs, toGo: make(map[P]G, len(pairs))}
	for g, p := range pairs {
		m.toGo[p] = g
	}
	return m
}

func (m enumMap[G, P]) pg(g G) (P, error) {
	p, ok := m.toPG[g]
	if !ok {
		return "", fmt.Errorf("%w: unknown %T %v", models.ErrBadRequest, g, g)
	}
	return p, nil
}

func (m enumMap[G, P]) goValue(p P) (G, error) {
	g, ok := m.toGo[p]
	if !ok {
		var zero G
		return zero, fmt.Errorf("unknown %T %q in database", p, p)
	}
	return g, nil
}

var logSetKinds = newEnumMap(map[models.LogSetKind]sqlcgen.LogSetKind{
	models.LogSetKindCreate:         sqlcgen.LogSetKindCreate,
	models.LogSetKindUpdate:         sqlcgen.LogSetKindUpdate,
	models.LogSetKindDelete:         sqlcgen.LogSetKindDelete,
	models.LogSetKindRestore:        sqlcgen.LogSetKindRestore,
	models.LogSetKindBatchEdit:      sqlcgen.LogSetKindBatchEdit,
	models.LogSetKindImport:         sqlcgen.LogSetKindImport,
	models.LogSetKindFileDelete:     sqlcgen.LogSetKindFileDelete,
	models.LogSetKindFileRestore:    sqlcgen.LogSetKindFileRestore,
	models.LogSetKindRevert:         sqlcgen.LogSetKindRevert,
	models.LogSetKindAutofill:       sqlcgen.LogSetKindAutofill,
	models.LogSetKindAutoremove:     sqlcgen.LogSetKindAutoremove,
	models.LogSetKindPasswordChange: sqlcgen.LogSetKindPasswordChange,
})

var groupTypes = newEnumMap(map[models.GroupType]sqlcgen.GroupType{
	models.GroupTypeBachelorPartTime:              sqlcgen.GroupTypeBachelorPartTime,
	models.GroupTypeBachelorPartTimeAccelerated:   sqlcgen.GroupTypeBachelorPartTimeAccelerated,
	models.GroupTypeBachelor:                      sqlcgen.GroupTypeBachelor,
	models.GroupTypeSpecialistPartTime:            sqlcgen.GroupTypeSpecialistPartTime,
	models.GroupTypeSpecialistPartTimeAccelerated: sqlcgen.GroupTypeSpecialistPartTimeAccelerated,
	models.GroupTypeSpecialist:                    sqlcgen.GroupTypeSpecialist,
	models.GroupTypeMaster:                        sqlcgen.GroupTypeMaster,
	models.GroupTypeMasterPartTime:                sqlcgen.GroupTypeMasterPartTime,
	models.GroupTypePostgraduate:                  sqlcgen.GroupTypePostgraduate,
})

var userRoles = newEnumMap(map[models.UserRole]sqlcgen.UserRole{
	models.UserRoleAdmin:              sqlcgen.UserRoleAdmin,
	models.UserRoleDispatcher:         sqlcgen.UserRoleDispatcher,
	models.UserRoleAssistant:          sqlcgen.UserRoleAssistant,
	models.UserRoleAssociateProfessor: sqlcgen.UserRoleAssociateProfessor,
	models.UserRoleDepartmentHead:     sqlcgen.UserRoleDepartmentHead,
	models.UserRoleProfessor:          sqlcgen.UserRoleProfessor,
	models.UserRoleSeniorLecturer:     sqlcgen.UserRoleSeniorLecturer,
	models.UserRoleDean:               sqlcgen.UserRoleDean,
	models.UserRoleSystem:             sqlcgen.UserRoleSystem,
})

var teacherWages = newEnumMap(map[models.TeacherWage]sqlcgen.TeacherWage{
	models.WageQuarter: sqlcgen.TeacherWageQuarter,
	models.WageHalf:    sqlcgen.TeacherWageHalf,
	models.WageFull:    sqlcgen.TeacherWageFull,
})

var importModes = newEnumMap(map[models.ImportMode]sqlcgen.ImportMode{
	models.ImportModeReplace:   sqlcgen.ImportModeReplace,
	models.ImportModeIncrement: sqlcgen.ImportModeIncrement,
})

var studyForms = newEnumMap(map[models.StudyForm]sqlcgen.StudyForm{
	models.StudyFormFullTime:     sqlcgen.StudyFormFullTime,
	models.StudyFormPartTime:     sqlcgen.StudyFormPartTime,
	models.StudyFormPostgraduate: sqlcgen.StudyFormPostgraduate,
})

var terms = newEnumMap(map[models.Term]sqlcgen.Term{
	models.TermFirst:  sqlcgen.TermFirst,
	models.TermSecond: sqlcgen.TermSecond,
})

var recordTypes = newEnumMap(map[models.RecordType]sqlcgen.RecordType{
	models.RecordTypeLecture:             sqlcgen.RecordTypeLecture,
	models.RecordTypePractice:            sqlcgen.RecordTypePractice,
	models.RecordTypeKsr:                 sqlcgen.RecordTypeKsr,
	models.RecordTypeLab:                 sqlcgen.RecordTypeLab,
	models.RecordTypeExam:                sqlcgen.RecordTypeExam,
	models.RecordTypePass:                sqlcgen.RecordTypePass,
	models.RecordTypeDiffPass:            sqlcgen.RecordTypeDiffPass,
	models.RecordTypeCourseWork:          sqlcgen.RecordTypeCourseWork,
	models.RecordTypeCourseProject:       sqlcgen.RecordTypeCourseProject,
	models.RecordTypeControlWork:         sqlcgen.RecordTypeControlWork,
	models.RecordTypeStudyPractice:       sqlcgen.RecordTypeStudyPractice,
	models.RecordTypeIndustrialPractice:  sqlcgen.RecordTypeIndustrialPractice,
	models.RecordTypePreGraduatePractice: sqlcgen.RecordTypePreGraduatePractice,
	models.RecordTypeThesis:              sqlcgen.RecordTypeThesis,
	models.RecordTypeGek:                 sqlcgen.RecordTypeGek,
	models.RecordTypeStateExam:           sqlcgen.RecordTypeStateExam,
	models.RecordTypeThesisReview:        sqlcgen.RecordTypeThesisReview,
})

var subgroups = newEnumMap(map[models.SubgroupType]sqlcgen.Subgroup{
	models.SubgroupTypeBoth:   sqlcgen.SubgroupBoth,
	models.SubgroupTypeFirst:  sqlcgen.SubgroupFirst,
	models.SubgroupTypeSecond: sqlcgen.SubgroupSecond,
})

var classroomRequirements = newEnumMap(map[models.ClassroomRequirements]sqlcgen.ClassroomRequirement{
	models.RequirementInteractiveBoard: sqlcgen.ClassroomRequirementInteractiveBoard,
	models.RequirementMultimedia:       sqlcgen.ClassroomRequirementMultimedia,
	models.RequirementMarkerBoard:      sqlcgen.ClassroomRequirementMarkerBoard,
})

// requirementsToPG битовая маска в массив enum по порядку битов
func requirementsToPG(r models.ClassroomRequirements) ([]sqlcgen.ClassroomRequirement, error) {
	res := []sqlcgen.ClassroomRequirement{}
	for bit := models.ClassroomRequirements(1); bit != 0 && bit <= r; bit <<= 1 {
		if r&bit == 0 {
			continue
		}
		p, err := classroomRequirements.pg(bit)
		if err != nil {
			return nil, err
		}
		res = append(res, p)
	}
	return res, nil
}

func requirementsFromPG(ps []sqlcgen.ClassroomRequirement) (models.ClassroomRequirements, error) {
	var r models.ClassroomRequirements
	for _, p := range ps {
		bit, err := classroomRequirements.goValue(p)
		if err != nil {
			return 0, err
		}
		r |= bit
	}
	return r, nil
}

// mapSlice переводит срез; первая ошибка прерывает
func mapSlice[S, T any](in []S, f func(S) (T, error)) ([]T, error) {
	out := make([]T, 0, len(in))
	for _, s := range in {
		t, err := f(s)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}
