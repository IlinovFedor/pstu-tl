package httptransport

import (
	"errors"
	"testing"

	"github.com/IlinovFedor/pstu-tl/internal/transport/http/api"
)

// coversAPI каждое значение enum спеки переводится в models и обратно в то же значение
func coversAPI[A, M comparable](t *testing.T, e enumMap[A, M], all []A) {
	t.Helper()
	if len(e.toModel) != len(all) {
		t.Errorf("%T: %d values mapped, spec has %d", all, len(e.toModel), len(all))
	}
	for _, a := range all {
		m, err := e.model(a)
		if err != nil {
			t.Errorf("%T %v: %v", a, a, err)
			continue
		}
		if back, err := e.api(m); err != nil || back != a {
			t.Errorf("%T %v: back to %v, %v", a, a, back, err)
		}
	}
}

func TestEnumMapsCoverSpec(t *testing.T) {
	coversAPI(t, logSetKinds, api.LogSetKind("").AllValues())
	coversAPI(t, studentGroupTypes, api.StudentGroupType("").AllValues())
	coversAPI(t, userRoles, api.UserRole("").AllValues())
	coversAPI(t, teacherWages, api.TeacherWage(0).AllValues())
	coversAPI(t, terms, api.Term(0).AllValues())
	coversAPI(t, recordTypes, api.RecordType("").AllValues())
	coversAPI(t, subgroups, api.Subgroup(0).AllValues())
	coversAPI(t, recordIssues, api.RecordIssue("").AllValues())
}

func TestClassroomRequirementsCoverSpec(t *testing.T) {
	all := api.ClassroomRequirement("").AllValues()
	if len(classroomRequirements) != len(all) {
		t.Errorf("%d requirements mapped, spec has %d", len(classroomRequirements), len(all))
	}
	for _, v := range all {
		if indexOfRequirement(v) < 0 {
			t.Errorf("requirement %q not mapped", v)
		}
	}
}

func TestEnumMapUnexpected(t *testing.T) {
	if _, err := userRoles.model("nope"); !errors.Is(err, errUnexpectedEnum) {
		t.Errorf("model: %v", err)
	}
	if _, err := terms.api(-1); !errors.Is(err, errUnexpectedEnum) {
		t.Errorf("api: %v", err)
	}
	defer func() {
		if recover() == nil {
			t.Error("duplicate model value: no panic")
		}
	}()
	newEnumMap(map[string]int{"a": 1, "b": 1})
}
