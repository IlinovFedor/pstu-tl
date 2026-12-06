package httptransport_test

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

type teacherHours struct {
	TeacherID string     `json:"teacherId"`
	Teacher   *entityRef `json:"teacher"`
	Hours     int        `json:"hours"`
	IsExtra   bool       `json:"isExtra"`
}

type recordGroup struct {
	Group  entityRef `json:"group"`
	Course int       `json:"course"`
}

type record struct {
	ID               string         `json:"id"`
	YearID           string         `json:"yearId"`
	Term             int            `json:"term"`
	Discipline       entityRef      `json:"discipline"`
	Groups           []recordGroup  `json:"groups"`
	Subgroup         int            `json:"subgroup"`
	Students         int            `json:"students"`
	RecordType       string         `json:"recordType"`
	Hours            int            `json:"hours"`
	Stream           *int           `json:"stream"`
	Classroom        *entityRef     `json:"classroom"`
	Requirements     []string       `json:"requirements"`
	Comment          string         `json:"comment"`
	BeforeWeek1      int            `json:"beforeWeek1"`
	BeforeWeek2      int            `json:"beforeWeek2"`
	AfterWeek1       int            `json:"afterWeek1"`
	AfterWeek2       int            `json:"afterWeek2"`
	Teachers         []teacherHours `json:"teachers"`
	DistributedHours int            `json:"distributedHours"`
	IsComplete       bool           `json:"isComplete"`
	Flagged          bool           `json:"flagged"`
	Issues           []string       `json:"issues"`
	DeletedAt        *time.Time     `json:"deletedAt"`
}

type recordData struct {
	Term         int            `json:"term"`
	DisciplineID string         `json:"disciplineId"`
	Groups       []string       `json:"groups"`
	Hours        int            `json:"hours"`
	ClassroomID  *string        `json:"classroomId"`
	Requirements []string       `json:"requirements"`
	Teachers     []teacherHours `json:"teachers"`
	Flagged      bool           `json:"flagged"`
	DeletedAt    *time.Time     `json:"deletedAt"`
}

type recordLogEntry struct {
	LogSet struct {
		Kind   string  `json:"kind"`
		YearID *string `json:"yearId"`
	} `json:"logSet"`
	EntityType string      `json:"entityType"`
	Entity     entityRef   `json:"entity"`
	Prev       *recordData `json:"prev"`
	New        recordData  `json:"new"`
}

// logChange изменение в LogSet; prev и new - как у записи, у других сущностей лишние поля не разбираются
type logChange struct {
	EntityType string      `json:"entityType"`
	Entity     entityRef   `json:"entity"`
	Prev       *recordData `json:"prev"`
	New        recordData  `json:"new"`
}

type logSet struct {
	ID              string      `json:"id"`
	Author          entityRef   `json:"author"`
	Kind            string      `json:"kind"`
	YearID          *string     `json:"yearId"`
	RevertsLogSetID *string     `json:"revertsLogSetId"`
	Changes         []logChange `json:"changes"`
}

// recordEnv справочники, год и преподаватели для записей
type recordEnv struct {
	year, otherYear        string
	discipline             string
	group1, group2         string
	classroom              string
	teacher1, teacher2     string
	dispatcher             string
	group1Name, group2Name string
}

func newRecordEnv(t *testing.T, c *client) recordEnv {
	t.Helper()
	var e recordEnv
	yearBody := map[string]any{
		"name": 2024, "wageNormalHours": 900, "extHourlyWageTier1": 1, "extHourlyWageTier2": 2, "extHourlyWageTier3": 3, "wageTolerance": 0,
	}
	e.year = createWith(t, c, "/years", yearBody)
	e.otherYear = createWith(t, c, "/years", yearBody)
	e.discipline = createRef(t, c, "/disciplines", "Математика")
	faculty := createRef(t, c, "/faculties", "ЭТФ")
	asu := createRef(t, c, "/specializations", "АСУ")
	e.group1 = createWith(t, c, "/groups", map[string]any{
		"facultyId": faculty, "specializationId": asu, "yearOfEnrollment": 2021, "sequenceNumber": 1, "groupType": "bachelor",
	})
	e.group2 = createWith(t, c, "/groups", map[string]any{
		"facultyId": faculty, "specializationId": asu, "yearOfEnrollment": 2023, "sequenceNumber": 2, "groupType": "bachelor",
	})
	e.group1Name, e.group2Name = "ЭТФ АСУ-21-1б", "ЭТФ АСУ-23-2б"
	building := createRef(t, c, "/buildings", "гл.")
	e.classroom = createWith(t, c, "/classrooms", map[string]any{"name": "101", "buildingId": building})
	e.teacher1 = createUser(t, c, "Архипов А. В.")
	e.teacher2 = createUser(t, c, "Борисов Б. Б.")
	e.dispatcher = createUser(t, c, "Петрова П. П.")
	addStaff(t, c, e.year, e.teacher1, "professor", 1)
	addStaff(t, c, e.year, e.teacher2, "assistant", 0.5)
	addStaff(t, c, e.year, e.dispatcher, "dispatcher", nil)
	return e
}

// createUser создаёт пользователя name и возвращает его id
func createUser(t *testing.T, c *client, name string) string {
	t.Helper()
	return createWith(t, c, "/users", map[string]any{"name": name})
}

// addStaff добавляет пользователя в состав года с должностью job и ставкой wage (nil - без ставки)
func addStaff(t *testing.T, c *client, yearID, userID, job string, wage any) yearTeacher {
	t.Helper()
	body := map[string]any{"userId": userID, "job": job}
	if wage != nil {
		body["wage"] = wage
	}
	var res yearTeacher
	c.do(http.MethodPost, "/years/"+yearID+"/users", body).expect(t, http.StatusCreated, &res)
	return res
}

// createWith создаёт сущность и возвращает её id
func createWith(t *testing.T, c *client, path string, body map[string]any) string {
	t.Helper()
	var res struct{ ID string }
	c.do(http.MethodPost, path, body).expect(t, http.StatusCreated, &res)
	return res.ID
}

// request тело RecordRequest; teachers - назначения в виде map
func (e recordEnv) request(hours int, teachers ...map[string]any) map[string]any {
	if teachers == nil {
		teachers = []map[string]any{}
	}
	return map[string]any{
		"term": 1, "disciplineId": e.discipline, "groups": []string{e.group1}, "subgroup": 0, "students": 25,
		"recordType": "lecture", "hours": hours, "stream": nil, "classroomId": nil, "requirements": []string{},
		"comment": "", "beforeWeek1": 0, "beforeWeek2": 0, "afterWeek1": 0, "afterWeek2": 0,
		"teachers": teachers, "flagged": false,
	}
}

func assign(teacher string, hours int, isExtra bool) map[string]any {
	return map[string]any{"teacherId": teacher, "hours": hours, "isExtra": isExtra}
}

func createRecord(t *testing.T, c *client, yearID string, body map[string]any) record {
	t.Helper()
	var res record
	c.do(http.MethodPost, "/years/"+yearID+"/records", body).expect(t, http.StatusCreated, &res)
	return res
}

func getRecord(t *testing.T, c *client, id string) record {
	t.Helper()
	var res record
	c.do(http.MethodGet, "/records/"+id, nil).expect(t, http.StatusOK, &res)
	return res
}

func TestRecords(t *testing.T) {
	c := newClient(t)
	e := newRecordEnv(t, c)

	full := e.request(40, assign(e.teacher2, 6, true), assign(e.teacher1, 20, false))
	full["groups"] = []string{e.group2, e.group1}
	full["term"] = 2
	full["subgroup"] = 1
	full["recordType"] = "lab"
	full["stream"] = 3
	full["classroomId"] = e.classroom
	full["requirements"] = []string{"markerBoard", "interactiveBoard"}
	full["comment"] = "после пар"
	full["beforeWeek1"], full["beforeWeek2"], full["afterWeek1"], full["afterWeek2"] = 1, 2, 3, 4
	created := createRecord(t, c, e.year, full)
	if created.ID == "" || created.YearID != e.year || created.Term != 2 || created.Subgroup != 1 || created.RecordType != "lab" ||
		created.Hours != 40 || created.Students != 25 || created.Stream == nil || *created.Stream != 3 || created.Comment != "после пар" ||
		created.BeforeWeek1 != 1 || created.BeforeWeek2 != 2 || created.AfterWeek1 != 3 || created.AfterWeek2 != 4 ||
		created.Flagged || created.DeletedAt != nil {
		t.Fatalf("created: %+v", created)
	}
	if created.Discipline != (entityRef{e.discipline, "Математика"}) ||
		created.Classroom == nil || *created.Classroom != (entityRef{e.classroom, "101"}) {
		t.Fatalf("created refs: %+v", created)
	}
	if !slices.Equal(created.Requirements, []string{"interactiveBoard", "markerBoard"}) {
		t.Fatalf("requirements: %v", created.Requirements)
	}
	// курс в году записи 2024: набор 2021 - 4-й курс, набор 2023 - 2-й
	courses := map[string]recordGroup{}
	for _, g := range created.Groups {
		courses[g.Group.ID] = g
	}
	if len(created.Groups) != 2 || courses[e.group1] != (recordGroup{entityRef{e.group1, e.group1Name}, 4}) ||
		courses[e.group2] != (recordGroup{entityRef{e.group2, e.group2Name}, 2}) {
		t.Fatalf("groups: %+v", created.Groups)
	}
	teacherNames := map[string]string{}
	for _, th := range created.Teachers {
		if th.Teacher == nil || th.Teacher.ID != th.TeacherID {
			t.Fatalf("teacher ref: %+v", th)
		}
		teacherNames[th.TeacherID] = th.Teacher.Name
	}
	if len(created.Teachers) != 2 || teacherNames[e.teacher1] != "Архипов А. В." || teacherNames[e.teacher2] != "Борисов Б. Б." {
		t.Fatalf("teachers: %+v", created.Teachers)
	}
	// порядок назначений в ответе по имени, а не как в запросе
	if created.Teachers[0].TeacherID != e.teacher1 || created.Teachers[1].TeacherID != e.teacher2 {
		t.Fatalf("teachers order: %+v", created.Teachers)
	}
	if created.DistributedHours != 26 || created.IsComplete || created.Issues == nil || len(created.Issues) != 0 {
		t.Fatalf("derived: %+v", created)
	}

	// без назначений и аудитории
	plain := createRecord(t, c, e.year, e.request(10))
	if plain.Classroom != nil || plain.Stream != nil || plain.Teachers == nil || len(plain.Teachers) != 0 ||
		plain.Requirements == nil || plain.DistributedHours != 0 || plain.IsComplete || len(plain.Issues) != 0 {
		t.Fatalf("plain: %+v", plain)
	}

	// распределено ровно и больше часов записи
	var updated record
	c.do(http.MethodPut, "/records/"+plain.ID, e.request(10, assign(e.teacher1, 10, false))).expect(t, http.StatusOK, &updated)
	if updated.ID != plain.ID || updated.DistributedHours != 10 || !updated.IsComplete || len(updated.Issues) != 0 {
		t.Fatalf("complete: %+v", updated)
	}
	c.do(http.MethodPut, "/records/"+plain.ID, e.request(10, assign(e.teacher1, 10, false), assign(e.teacher1, 2, true))).
		expect(t, http.StatusOK, &updated)
	if updated.DistributedHours != 12 || updated.IsComplete || !slices.Equal(updated.Issues, []string{"overDistributed"}) {
		t.Fatalf("overDistributed: %+v", updated)
	}
	if got := getRecord(t, c, plain.ID); got.DistributedHours != 12 || len(got.Teachers) != 2 {
		t.Fatalf("get after update: %+v", got)
	}

	// удалённый преподаватель: назначение остаётся с именем
	c.do(http.MethodDelete, "/users/"+e.teacher2, nil).expect(t, http.StatusNoContent, nil)
	got := getRecord(t, c, created.ID)
	if !slices.Equal(got.Issues, []string{"deletedTeacher"}) || got.DistributedHours != 26 {
		t.Fatalf("deletedTeacher: %+v", got)
	}
	for _, th := range got.Teachers {
		if th.TeacherID == e.teacher2 && (th.Teacher == nil || th.Teacher.Name != "Борисов Б. Б.") {
			t.Fatalf("deleted teacher ref: %+v", th)
		}
	}
	// удалённый преподаватель допустим в назначениях
	c.do(http.MethodPut, "/records/"+created.ID, full).expect(t, http.StatusOK, &updated)

	// удалённая запись с назначениями
	c.do(http.MethodDelete, "/records/"+created.ID, nil).expect(t, http.StatusNoContent, nil)
	c.do(http.MethodDelete, "/records/"+created.ID, nil).expectError(t, http.StatusBadRequest, "badRequest")
	got = getRecord(t, c, created.ID)
	// у удалённой записи ссылки на удалённое не проверяются
	if got.DeletedAt == nil || !slices.Equal(got.Issues, []string{"deletedRecordWithDistribution"}) {
		t.Fatalf("deleted record: %+v", got)
	}
	var list []record
	c.do(http.MethodGet, "/years/"+e.year+"/records", nil).expect(t, http.StatusOK, &list)
	if len(list) != 1 || list[0].ID != plain.ID {
		t.Fatalf("deleted record listed: %+v", list)
	}
	c.do(http.MethodGet, "/years/"+e.year+"/records?showDeleted=true", nil).expect(t, http.StatusOK, &list)
	if len(list) != 2 {
		t.Fatalf("showDeleted: %+v", list)
	}
	c.do(http.MethodGet, "/years/"+e.otherYear+"/records", nil).expect(t, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("other year: %+v", list)
	}
	// удалённая запись остаётся удалённой после правки
	c.do(http.MethodPut, "/records/"+created.ID, full).expect(t, http.StatusOK, &updated)
	if updated.DeletedAt == nil {
		t.Fatalf("update of deleted record: %+v", updated)
	}

	var restored record
	c.do(http.MethodPost, "/records/"+created.ID+"/restore", nil).expect(t, http.StatusOK, &restored)
	if restored.DeletedAt != nil || !slices.Equal(restored.Issues, []string{"deletedTeacher"}) {
		t.Fatalf("restored: %+v", restored)
	}
	c.do(http.MethodPost, "/records/"+created.ID+"/restore", nil).expectError(t, http.StatusBadRequest, "badRequest")

	var history []recordLogEntry
	c.do(http.MethodGet, "/records/"+created.ID+"/history", nil).expect(t, http.StatusOK, &history)
	kinds := []string{"create", "update", "delete", "update", "restore"}
	if len(history) != len(kinds) {
		t.Fatalf("history: %+v", history)
	}
	groupNames := map[string]string{e.group1: e.group1Name, e.group2: e.group2Name}
	for i, h := range history {
		// имя записи - дисциплина и группы в порядке групп записи
		wantName := "Математика"
		for _, g := range h.New.Groups {
			wantName += ", " + groupNames[g]
		}
		if h.LogSet.Kind != kinds[i] || h.EntityType != "record" || h.Entity.ID != created.ID || h.Entity.Name != wantName ||
			h.LogSet.YearID == nil || *h.LogSet.YearID != e.year {
			t.Errorf("entry %d: %+v", i, h)
		}
	}
	if !strings.Contains(history[0].Entity.Name, e.group1Name) || !strings.Contains(history[0].Entity.Name, e.group2Name) {
		t.Errorf("entity name: %q", history[0].Entity.Name)
	}
	if first := history[0]; first.Prev != nil || first.New.DisciplineID != e.discipline || first.New.Hours != 40 ||
		first.New.ClassroomID == nil || *first.New.ClassroomID != e.classroom || len(first.New.Teachers) != 2 ||
		first.New.Teachers[0].Teacher == nil || first.New.Term != 2 {
		t.Errorf("history create: %+v", first)
	}
	if h := history[2]; h.Prev == nil || h.Prev.DeletedAt != nil || h.New.DeletedAt == nil {
		t.Errorf("history delete: %+v", h)
	}

	// ошибки запроса
	const unknownID = "01900000-0000-7000-8000-000000000000"
	outsider := createUser(t, c, "Сидоров С. С.")
	addStaff(t, c, e.otherYear, outsider, "assistant", nil)
	for name, tc := range map[string]struct {
		mutate func(body map[string]any)
		status int
		code   string
	}{
		"unknown teacher":    {func(b map[string]any) { b["teachers"] = []any{assign(unknownID, 1, false)} }, http.StatusNotFound, "teacherNotFound"},
		"not a teacher":      {func(b map[string]any) { b["teachers"] = []any{assign(e.dispatcher, 1, false)} }, http.StatusNotFound, "teacherNotFound"},
		"not in year staff":  {func(b map[string]any) { b["teachers"] = []any{assign(outsider, 1, false)} }, http.StatusNotFound, "teacherNotFound"},
		"unknown discipline": {func(b map[string]any) { b["disciplineId"] = unknownID }, http.StatusNotFound, "unknownDiscipline"},
		"unknown group":      {func(b map[string]any) { b["groups"] = []string{e.group1, unknownID} }, http.StatusNotFound, "unknownGroup"},
		"unknown classroom":  {func(b map[string]any) { b["classroomId"] = unknownID }, http.StatusNotFound, "unknownClassroom"},
		"term":               {func(b map[string]any) { b["term"] = 3 }, http.StatusBadRequest, "badRequest"},
		"record type":        {func(b map[string]any) { b["recordType"] = "seminar" }, http.StatusBadRequest, "badRequest"},
		"requirement":        {func(b map[string]any) { b["requirements"] = []string{"chalk"} }, http.StatusBadRequest, "badRequest"},
		"no teachers field":  {func(b map[string]any) { delete(b, "teachers") }, http.StatusBadRequest, "badRequest"},
	} {
		t.Run(name, func(t *testing.T) {
			body := maps.Clone(e.request(10))
			tc.mutate(body)
			c.do(http.MethodPost, "/years/"+e.year+"/records", body).expectError(t, tc.status, tc.code)
			c.do(http.MethodPut, "/records/"+plain.ID, body).expectError(t, tc.status, tc.code)
		})
	}

	unknownYear := "/years/" + unknownID + "/records"
	c.do(http.MethodGet, unknownYear, nil).expectError(t, http.StatusNotFound, "unknownYear")
	c.do(http.MethodPost, unknownYear, e.request(10)).expectError(t, http.StatusNotFound, "unknownYear")
	unknown := "/records/" + unknownID
	c.do(http.MethodGet, unknown, nil).expectError(t, http.StatusNotFound, "unknownRecord")
	c.do(http.MethodPut, unknown, e.request(10)).expectError(t, http.StatusNotFound, "unknownRecord")
	c.do(http.MethodDelete, unknown, nil).expectError(t, http.StatusNotFound, "unknownRecord")
	c.do(http.MethodPost, unknown+"/restore", nil).expectError(t, http.StatusNotFound, "unknownRecord")
	c.do(http.MethodGet, unknown+"/history", nil).expectError(t, http.StatusNotFound, "unknownRecord")
}

func batch(t *testing.T, c *client, body map[string]any) *logSet {
	t.Helper()
	var res struct {
		LogSet *logSet `json:"logSet"`
	}
	c.do(http.MethodPut, "/records/batch", body).expect(t, http.StatusOK, &res)
	return res.LogSet
}

func TestRecordsBatch(t *testing.T) {
	c := newClient(t)
	e := newRecordEnv(t, c)
	r1 := createRecord(t, c, e.year, e.request(10))
	r2 := createRecord(t, c, e.year, e.request(6, assign(e.teacher2, 6, false)))
	other := createRecord(t, c, e.otherYear, e.request(4))
	ids := []string{r1.ID, r2.ID, r1.ID}

	ls := batch(t, c, map[string]any{"recordIds": ids, "assignTeacherId": e.teacher1, "assignIsExtra": true})
	if ls == nil || ls.Kind != "batchEdit" || ls.YearID == nil || *ls.YearID != e.year || ls.RevertsLogSetID != nil ||
		ls.Author.Name != "Система" || len(ls.Changes) != 2 {
		t.Fatalf("assign: %+v", ls)
	}
	for _, ch := range ls.Changes {
		if ch.EntityType != "record" || ch.Entity.Name != "Математика, "+e.group1Name || ch.Prev == nil ||
			len(ch.New.Teachers) != 1 || ch.New.Teachers[0].TeacherID != e.teacher1 || !ch.New.Teachers[0].IsExtra ||
			ch.New.Teachers[0].Teacher == nil || ch.New.Teachers[0].Teacher.Name != "Архипов А. В." {
			t.Errorf("assign change: %+v", ch)
		}
	}
	for _, r := range []record{r1, r2} {
		got := getRecord(t, c, r.ID)
		if len(got.Teachers) != 1 || got.Teachers[0].Hours != r.Hours || !got.IsComplete {
			t.Errorf("assigned %s: %+v", r.ID, got)
		}
	}
	// повтор ничего не меняет: операции нет
	if ls := batch(t, c, map[string]any{"recordIds": ids, "assignTeacherId": e.teacher1, "assignIsExtra": true}); ls != nil {
		t.Fatalf("no-op batch: %+v", ls)
	}

	ls = batch(t, c, map[string]any{"recordIds": []string{r1.ID}, "setFlagged": true})
	if ls == nil || len(ls.Changes) != 1 || !ls.Changes[0].New.Flagged || ls.Changes[0].Prev.Flagged {
		t.Fatalf("flag: %+v", ls)
	}
	if !getRecord(t, c, r1.ID).Flagged || getRecord(t, c, r2.ID).Flagged {
		t.Fatal("flagged only r1")
	}

	ls = batch(t, c, map[string]any{"recordIds": ids, "clearTeachers": true, "setFlagged": false})
	if ls == nil || len(ls.Changes) != 2 {
		t.Fatalf("clear: %+v", ls)
	}
	for _, r := range []record{r1, r2} {
		if got := getRecord(t, c, r.ID); len(got.Teachers) != 0 || got.Flagged || got.DistributedHours != 0 {
			t.Errorf("cleared %s: %+v", r.ID, got)
		}
	}

	const unknownID = "01900000-0000-7000-8000-000000000000"
	c.do(http.MethodPut, "/records/batch", map[string]any{"recordIds": ids, "assignTeacherId": e.teacher1, "clearTeachers": true}).
		expectError(t, http.StatusBadRequest, "badRequest")
	c.do(http.MethodPut, "/records/batch", map[string]any{"recordIds": ids}).expectError(t, http.StatusBadRequest, "badRequest")
	c.do(http.MethodPut, "/records/batch", map[string]any{"recordIds": []string{}, "setFlagged": true}).
		expectError(t, http.StatusBadRequest, "badRequest")
	c.do(http.MethodPut, "/records/batch", map[string]any{"recordIds": []string{r1.ID, other.ID}, "setFlagged": true}).
		expectError(t, http.StatusBadRequest, "badRequest")
	c.do(http.MethodPut, "/records/batch", map[string]any{"recordIds": ids, "assignTeacherId": unknownID}).
		expectError(t, http.StatusNotFound, "teacherNotFound")
	c.do(http.MethodPut, "/records/batch", map[string]any{"recordIds": ids, "assignTeacherId": e.dispatcher}).
		expectError(t, http.StatusNotFound, "teacherNotFound")
	c.do(http.MethodPut, "/records/batch", map[string]any{"recordIds": []string{r1.ID, unknownID}, "setFlagged": true}).
		expectError(t, http.StatusNotFound, "unknownRecord")
}

// ref ссылка с признаком удаления; entityRef в остальных тестах его не сравнивает
type ref struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	DeletedAt *string `json:"deletedAt"`
}

// TestRecordDeletedRefs ссылки записи на удалённые сущности справочников: мягкие ошибки и deletedAt в ссылках
func TestRecordDeletedRefs(t *testing.T) {
	c := newClient(t)
	e := newRecordEnv(t, c)
	body := e.request(10, assign(e.teacher1, 6, false), assign(e.teacher2, 4, false))
	body["groups"], body["classroomId"] = []string{e.group1, e.group2}, e.classroom
	created := createRecord(t, c, e.year, body)
	if !slices.Equal(created.Issues, []string{}) {
		t.Fatalf("live refs: %+v", created.Issues)
	}
	for _, path := range []string{
		"/disciplines/" + e.discipline, "/groups/" + e.group1, "/classrooms/" + e.classroom, "/users/" + e.teacher1,
		"/years/" + e.year + "/users/" + e.teacher2,
	} {
		c.do(http.MethodDelete, path, nil).expect(t, http.StatusNoContent, nil)
	}

	var got struct {
		Discipline ref `json:"discipline"`
		Groups     []struct {
			Group ref `json:"group"`
		} `json:"groups"`
		Classroom ref `json:"classroom"`
		Teachers  []struct {
			Teacher ref `json:"teacher"`
		} `json:"teachers"`
		Issues []string `json:"issues"`
	}
	c.do(http.MethodGet, "/records/"+created.ID, nil).expect(t, http.StatusOK, &got)
	if !slices.Equal(got.Issues, []string{"deletedDiscipline", "deletedGroup", "deletedClassroom", "deletedTeacher", "deletedYearTeacher"}) {
		t.Fatalf("issues: %v", got.Issues)
	}
	deleted := map[string]bool{}
	for _, g := range got.Groups {
		deleted[g.Group.ID] = g.Group.DeletedAt != nil
	}
	// ссылка на преподавателя - пользователь: удалённый из состава года пользователь не удалён
	if got.Discipline.DeletedAt == nil || got.Classroom.DeletedAt == nil || got.Teachers[0].Teacher.DeletedAt == nil ||
		got.Teachers[1].Teacher.DeletedAt != nil ||
		!deleted[e.group1] || deleted[e.group2] {
		t.Fatalf("refs: %+v", got)
	}

	var disciplines []struct {
		ID        string  `json:"id"`
		DeletedAt *string `json:"deletedAt"`
		HasErrors bool    `json:"hasErrors"`
	}
	c.do(http.MethodGet, "/years/"+e.year+"/disciplines", nil).expect(t, http.StatusOK, &disciplines)
	if len(disciplines) != 1 || disciplines[0].DeletedAt == nil || !disciplines[0].HasErrors {
		t.Fatalf("disciplines: %+v", disciplines)
	}

	c.do(http.MethodDelete, "/records/"+created.ID, nil).expect(t, http.StatusNoContent, nil)
	c.do(http.MethodGet, "/records/"+created.ID, nil).expect(t, http.StatusOK, &got)
	if !slices.Equal(got.Issues, []string{"deletedRecordWithDistribution"}) {
		t.Fatalf("deleted record issues: %v", got.Issues)
	}
}
