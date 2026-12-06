package httptransport_test

import (
	"maps"
	"net/http"
	"testing"
	"time"
)

// group объединяет поля студенческой и аспирантской группы
type group struct {
	ID               string     `json:"id"`
	FacultyID        string     `json:"facultyId"`
	DepartmentID     string     `json:"departmentId"`
	SpecializationID string     `json:"specializationId"`
	YearOfEnrollment int        `json:"yearOfEnrollment"`
	SequenceNumber   int        `json:"sequenceNumber"`
	Snr              string     `json:"snr"`
	GroupType        string     `json:"groupType"`
	DeletedAt        *time.Time `json:"deletedAt"`
	DisplayName      string     `json:"displayName"`
}

type groupLogEntry struct {
	LogSet struct {
		Kind string `json:"kind"`
	} `json:"logSet"`
	EntityType string    `json:"entityType"`
	Entity     entityRef `json:"entity"`
	Prev       *group    `json:"prev"`
	New        group     `json:"new"`
}

func createRef(t *testing.T, c *client, path, name string) string {
	t.Helper()
	var res struct{ ID string }
	c.do(http.MethodPost, path, map[string]any{"name": name}).expect(t, http.StatusCreated, &res)
	return res.ID
}

func TestGroups(t *testing.T) {
	c := newClient(t)
	faculty := createRef(t, c, "/faculties", "ЭТФ")
	department := createRef(t, c, "/departments", "ИТАС")
	asu := createRef(t, c, "/specializations", "АСУ")
	iis := createRef(t, c, "/specializations", "ИИС")

	student := map[string]any{
		"facultyId": faculty, "specializationId": asu, "yearOfEnrollment": 2021, "sequenceNumber": 1, "groupType": "bachelor",
	}
	var st group
	c.do(http.MethodPost, "/groups", student).expect(t, http.StatusCreated, &st)
	if st.ID == "" || st.DisplayName != "ЭТФ АСУ-21-1б" || st.FacultyID != faculty || st.SpecializationID != asu ||
		st.GroupType != "bachelor" || st.YearOfEnrollment != 2021 || st.SequenceNumber != 1 || st.DeletedAt != nil {
		t.Fatalf("student created: %+v", st)
	}
	c.do(http.MethodPost, "/groups", student).expectError(t, http.StatusConflict, "codeDuplicateName")

	postgraduate := map[string]any{
		"specializationId": iis, "departmentId": department, "snr": "2.3.5", "yearOfEnrollment": 2021, "groupType": "postgraduate",
	}
	var pg group
	c.do(http.MethodPost, "/groups", postgraduate).expect(t, http.StatusCreated, &pg)
	if pg.ID == "" || pg.DisplayName != "ИИС ИТАС 2.3.5-21" || pg.DepartmentID != department || pg.Snr != "2.3.5" || pg.GroupType != "postgraduate" {
		t.Fatalf("postgraduate created: %+v", pg)
	}
	c.do(http.MethodPost, "/groups", postgraduate).expectError(t, http.StatusConflict, "codeDuplicateName")

	const unknownID = "01900000-0000-7000-8000-000000000000"
	for field, code := range map[string]string{
		"facultyId": "codeUnknownFaculty", "specializationId": "codeUnknownSpecialization",
	} {
		bad := maps.Clone(student)
		bad[field] = unknownID
		c.do(http.MethodPost, "/groups", bad).expectError(t, http.StatusNotFound, code)
		c.do(http.MethodPut, "/groups/"+st.ID, bad).expectError(t, http.StatusNotFound, code)
	}
	badPG := maps.Clone(postgraduate)
	badPG["departmentId"] = unknownID
	c.do(http.MethodPost, "/groups", badPG).expectError(t, http.StatusNotFound, "codeUnknownDepartment")

	// не хватает полей вида: ogen не выбирает вид и отвечает 400
	c.do(http.MethodPost, "/groups", map[string]any{"groupType": "bachelor"}).expectError(t, http.StatusBadRequest, "codeBadRequest")

	var updated group
	student["sequenceNumber"] = 2
	student["groupType"] = "bachelorPartTime"
	c.do(http.MethodPut, "/groups/"+st.ID, student).expect(t, http.StatusOK, &updated)
	if updated.DisplayName != "ЭТФ АСУ-21-2бз" || updated.GroupType != "bachelorPartTime" || updated.SequenceNumber != 2 {
		t.Fatalf("student updated: %+v", updated)
	}
	var updatedPg group
	postgraduate["snr"] = "2.3.6"
	c.do(http.MethodPut, "/groups/"+pg.ID, postgraduate).expect(t, http.StatusOK, &updatedPg)
	if updatedPg.DisplayName != "ИИС ИТАС 2.3.6-21" {
		t.Fatalf("postgraduate updated: %+v", updatedPg)
	}

	c.do(http.MethodDelete, "/groups/"+st.ID, nil).expect(t, http.StatusNoContent, nil)
	var list []group
	c.do(http.MethodGet, "/groups", nil).expect(t, http.StatusOK, &list)
	if len(list) != 1 || list[0].ID != pg.ID {
		t.Fatalf("deleted group listed: %+v", list)
	}
	c.do(http.MethodGet, "/groups?showDeleted=true", nil).expect(t, http.StatusOK, &list)
	if len(list) != 2 {
		t.Fatalf("showDeleted: %+v", list)
	}

	var restored group
	c.do(http.MethodPost, "/groups/"+st.ID+"/restore", nil).expect(t, http.StatusOK, &restored)
	if restored.DeletedAt != nil || restored.DisplayName != "ЭТФ АСУ-21-2бз" {
		t.Fatalf("restored: %+v", restored)
	}
	var got group
	c.do(http.MethodGet, "/groups/"+st.ID, nil).expect(t, http.StatusOK, &got)
	if got != restored {
		t.Fatalf("get: %+v, want %+v", got, restored)
	}

	var history []groupLogEntry
	c.do(http.MethodGet, "/groups/"+st.ID+"/history", nil).expect(t, http.StatusOK, &history)
	kinds := []string{"create", "update", "delete", "restore"}
	if len(history) != len(kinds) {
		t.Fatalf("history: %+v", history)
	}
	for i, e := range history {
		if e.LogSet.Kind != kinds[i] || e.EntityType != "group" || e.Entity.ID != st.ID {
			t.Errorf("entry %d: %+v", i, e)
		}
	}
	if history[0].Prev != nil || history[0].Entity.Name != "ЭТФ АСУ-21-1б" ||
		history[1].Prev.GroupType != "bachelor" || history[1].New.GroupType != "bachelorPartTime" || history[1].Entity.Name != "ЭТФ АСУ-21-2бз" {
		t.Errorf("history prev/new: %+v", history[:2])
	}
	var pgHistory []groupLogEntry
	c.do(http.MethodGet, "/groups/"+pg.ID+"/history", nil).expect(t, http.StatusOK, &pgHistory)
	if len(pgHistory) != 2 || pgHistory[1].New.GroupType != "postgraduate" || pgHistory[1].New.Snr != "2.3.6" || pgHistory[1].Entity.Name != "ИИС ИТАС 2.3.6-21" {
		t.Errorf("postgraduate history: %+v", pgHistory)
	}

	// вид группы меняется правкой: студенческая группа становится аспирантской
	var switched group
	c.do(http.MethodPut, "/groups/"+st.ID, map[string]any{
		"specializationId": iis, "departmentId": department, "snr": "2.3.7", "yearOfEnrollment": 2022, "groupType": "postgraduate",
	}).expect(t, http.StatusOK, &switched)
	if switched.ID != st.ID || switched.GroupType != "postgraduate" || switched.DisplayName != "ИИС ИТАС 2.3.7-22" || switched.FacultyID != "" {
		t.Fatalf("switched: %+v", switched)
	}

	unknown := "/groups/" + unknownID
	c.do(http.MethodGet, unknown, nil).expectError(t, http.StatusNotFound, "codeUnknownGroup")
	c.do(http.MethodPut, unknown, student).expectError(t, http.StatusNotFound, "codeUnknownGroup")
	c.do(http.MethodGet, unknown+"/history", nil).expectError(t, http.StatusNotFound, "codeUnknownGroup")
	c.do(http.MethodPost, unknown+"/restore", nil).expectError(t, http.StatusNotFound, "codeUnknownGroup")
}
