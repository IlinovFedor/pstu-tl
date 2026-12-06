package httptransport_test

import (
	"bytes"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"
)

type user struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Role         string     `json:"role"`
	DepartmentID *string    `json:"departmentId"`
	Wage         *float64   `json:"wage"`
	Login        string     `json:"login"`
	DeletedAt    *time.Time `json:"deletedAt"`
	HasPassword  bool       `json:"hasPassword"`
}

type issuedPassword struct {
	user
	Password string `json:"password"`
}

type userLogEntry struct {
	LogSet struct {
		Author entityRef `json:"author"`
		Kind   string    `json:"kind"`
		YearID *string   `json:"yearId"`
	} `json:"logSet"`
	EntityType string    `json:"entityType"`
	Entity     entityRef `json:"entity"`
	Prev       *user     `json:"prev"`
	New        user      `json:"new"`
}

// systemUserID системный пользователь из миграции 00010_users
const systemUserID = "00000000-0000-7000-8000-000000000001"

func userIDs(users []user) []string {
	ids := make([]string, 0, len(users))
	for _, u := range users {
		ids = append(ids, u.ID)
	}
	return ids
}

func TestUsers(t *testing.T) {
	c := newClient(t)
	itas := createRef(t, c, "/departments", "ИТАС")
	vm := createRef(t, c, "/departments", "ВМ")

	var dispatcher user
	c.do(http.MethodPost, "/users", map[string]any{
		"name": "Петрова П. П.", "role": "dispatcher", "departmentId": itas, "wage": nil, "login": "disp", "password": "secret",
	}).expect(t, http.StatusCreated, &dispatcher)
	if dispatcher.ID == "" || dispatcher.Login != "disp" || dispatcher.Role != "dispatcher" || dispatcher.Wage != nil ||
		dispatcher.DepartmentID == nil || *dispatcher.DepartmentID != itas || !dispatcher.HasPassword || dispatcher.DeletedAt != nil {
		t.Fatalf("dispatcher created: %+v", dispatcher)
	}

	teacher := map[string]any{"name": "Архипов А. В.", "role": "professor", "departmentId": itas, "wage": 0.5}
	var t1 user
	c.do(http.MethodPost, "/users", teacher).expect(t, http.StatusCreated, &t1)
	if t1.Login != "arkhipov.av" || t1.Role != "professor" || t1.Wage == nil || *t1.Wage != 0.5 || t1.HasPassword {
		t.Fatalf("teacher created: %+v", t1)
	}
	// тот же человек на другой кафедре: login из имени занят, берётся следующий
	var t2 user
	c.do(http.MethodPost, "/users", map[string]any{
		"name": "Архипов А. В.", "role": "assistant", "departmentId": vm, "wage": 1,
	}).expect(t, http.StatusCreated, &t2)
	if t2.Login != "arkhipov.av2" || t2.Wage == nil || *t2.Wage != 1 {
		t.Fatalf("second teacher created: %+v", t2)
	}

	c.do(http.MethodPost, "/users", teacher).expectError(t, http.StatusConflict, "codeDuplicateName")
	c.do(http.MethodPost, "/users", map[string]any{
		"name": "Иванов И. И.", "role": "dispatcher", "departmentId": vm, "wage": nil, "login": "disp",
	}).expectError(t, http.StatusConflict, "codeDuplicateLogin")
	const unknownID = "01900000-0000-7000-8000-000000000000"
	c.do(http.MethodPost, "/users", map[string]any{
		"name": "Иванов И. И.", "role": "dispatcher", "departmentId": unknownID, "wage": nil,
	}).expectError(t, http.StatusNotFound, "codeUnknownDepartment")
	for _, role := range []string{"admin", "system"} {
		c.do(http.MethodPost, "/users", map[string]any{
			"name": "Иванов И. И.", "role": role, "departmentId": nil, "wage": nil,
		}).expectError(t, http.StatusBadRequest, "codeBadRequest")
	}
	// сочетание полей по роли: у преподавателя есть ставка
	c.do(http.MethodPost, "/users", map[string]any{
		"name": "Иванов И. И.", "role": "dean", "departmentId": vm, "wage": nil,
	}).expectError(t, http.StatusBadRequest, "codeBadRequest")

	var updated user
	c.do(http.MethodPut, "/users/"+t1.ID, map[string]any{
		"name": "Архипов А. В.", "role": "departmentHead", "departmentId": itas, "wage": 1, "login": "arkhipov",
	}).expect(t, http.StatusOK, &updated)
	if updated.ID != t1.ID || updated.Login != "arkhipov" || updated.Role != "departmentHead" || *updated.Wage != 1 || updated.HasPassword {
		t.Fatalf("updated: %+v", updated)
	}
	c.do(http.MethodPut, "/users/"+t1.ID, map[string]any{
		"name": "Архипов А. В.", "role": "admin", "departmentId": nil, "wage": nil, "login": "arkhipov",
	}).expectError(t, http.StatusBadRequest, "codeBadRequest")
	c.do(http.MethodPut, "/users/"+t1.ID, map[string]any{
		"name": "Архипов А. В.", "role": "professor", "departmentId": itas, "wage": 1, "login": "disp",
	}).expectError(t, http.StatusConflict, "codeDuplicateLogin")
	c.do(http.MethodPut, "/users/"+t1.ID, map[string]any{
		"name": "Петрова П. П.", "role": "professor", "departmentId": itas, "wage": 1, "login": "arkhipov",
	}).expectError(t, http.StatusConflict, "codeDuplicateName")
	// преподаватель с часами в записи не становится dispatcher
	env := recordEnv{
		discipline: createRef(t, c, "/disciplines", "Математика"),
		group1: createWith(t, c, "/groups", map[string]any{
			"facultyId": createRef(t, c, "/faculties", "ЭТФ"), "specializationId": createRef(t, c, "/specializations", "АСУ"),
			"yearOfEnrollment": 2021, "sequenceNumber": 1, "groupType": "bachelor",
		}),
	}
	yearID := createWith(t, c, "/years", map[string]any{
		"name": 2024, "wageNormalHours": 900, "extHourlyWageTier1": 1, "extHourlyWageTier2": 2, "extHourlyWageTier3": 3, "wageTolerance": 0,
	})
	createRecord(t, c, yearID, env.request(10, assign(t1.ID, 4, false)))
	c.do(http.MethodPut, "/users/"+t1.ID, map[string]any{
		"name": "Архипов А. В.", "role": "dispatcher", "departmentId": itas, "wage": nil, "login": "arkhipov",
	}).expectError(t, http.StatusConflict, "codeTeacherHasHours")

	var list []user
	c.do(http.MethodGet, "/users?teachersOnly=true", nil).expect(t, http.StatusOK, &list)
	if ids := userIDs(list); len(ids) != 2 || !slices.Contains(ids, t1.ID) || !slices.Contains(ids, t2.ID) {
		t.Fatalf("teachersOnly: %+v", list)
	}
	c.do(http.MethodGet, "/users?hasPassword=true", nil).expect(t, http.StatusOK, &list)
	if ids := userIDs(list); len(ids) != 1 || ids[0] != dispatcher.ID {
		t.Fatalf("hasPassword=true: %+v", list)
	}
	c.do(http.MethodGet, "/users?hasPassword=false&teachersOnly=true", nil).expect(t, http.StatusOK, &list)
	if len(list) != 2 {
		t.Fatalf("hasPassword=false: %+v", list)
	}

	var changed user
	c.do(http.MethodPost, "/users/"+t1.ID+"/change-password", map[string]any{"newPassword": "p4ss"}).expect(t, http.StatusOK, &changed)
	if !changed.HasPassword || changed.ID != t1.ID {
		t.Fatalf("change-password: %+v", changed)
	}
	c.do(http.MethodPost, "/users/"+t1.ID+"/change-password", map[string]any{"newPassword": ""}).expectError(t, http.StatusBadRequest, "codeBadRequest")
	c.do(http.MethodGet, "/users?hasPassword=false&teachersOnly=true", nil).expect(t, http.StatusOK, &list)
	if ids := userIDs(list); len(ids) != 1 || ids[0] != t2.ID {
		t.Fatalf("hasPassword=false after change-password: %+v", list)
	}

	var issued []issuedPassword
	resp := c.do(http.MethodPost, "/users/reset-passwords", map[string]any{"userIds": []string{t2.ID, t1.ID, t2.ID}})
	resp.expect(t, http.StatusOK, &issued)
	if len(issued) != 2 || issued[0].ID != t2.ID || issued[1].ID != t1.ID {
		t.Fatalf("reset-passwords: %+v", issued)
	}
	for _, p := range issued {
		if p.Password == "" || p.Login == "" || !p.HasPassword {
			t.Errorf("issued: %+v", p)
		}
	}
	if bytes.Contains(resp.body, []byte("hash")) {
		t.Errorf("password hash exposed: %s", resp.body)
	}
	c.do(http.MethodPost, "/users/reset-passwords", map[string]any{"userIds": []string{}}).expectError(t, http.StatusBadRequest, "codeBadRequest")
	c.do(http.MethodPost, "/users/reset-passwords", map[string]any{"userIds": []string{systemUserID}}).expectError(t, http.StatusBadRequest, "codeBadRequest")
	c.do(http.MethodPost, "/users/reset-passwords", map[string]any{"userIds": []string{t1.ID, unknownID}}).expectError(t, http.StatusNotFound, "codeUnknownUser")

	c.do(http.MethodDelete, "/users/"+t1.ID, nil).expect(t, http.StatusNoContent, nil)
	c.do(http.MethodGet, "/users?teachersOnly=true", nil).expect(t, http.StatusOK, &list)
	if ids := userIDs(list); len(ids) != 1 || ids[0] != t2.ID {
		t.Fatalf("deleted user listed: %+v", list)
	}
	c.do(http.MethodGet, "/users?teachersOnly=true&showDeleted=true", nil).expect(t, http.StatusOK, &list)
	if len(list) != 2 {
		t.Fatalf("showDeleted: %+v", list)
	}
	c.do(http.MethodPost, "/users/reset-passwords", map[string]any{"userIds": []string{t1.ID}}).expectError(t, http.StatusBadRequest, "codeBadRequest")

	var restored user
	c.do(http.MethodPost, "/users/"+t1.ID+"/restore", nil).expect(t, http.StatusOK, &restored)
	if restored.DeletedAt != nil || restored.Login != "arkhipov" || !restored.HasPassword {
		t.Fatalf("restored: %+v", restored)
	}
	var got user
	c.do(http.MethodGet, "/users/"+t1.ID, nil).expect(t, http.StatusOK, &got)
	if got.ID != restored.ID || got.Login != restored.Login || got.DeletedAt != nil || *got.Wage != 1 {
		t.Fatalf("get: %+v, want %+v", got, restored)
	}

	var history []userLogEntry
	c.do(http.MethodGet, "/users/"+t1.ID+"/history", nil).expect(t, http.StatusOK, &history)
	kinds := []string{"create", "update", "passwordChange", "passwordChange", "delete", "restore"}
	if len(history) != len(kinds) {
		t.Fatalf("history: %+v", history)
	}
	for i, e := range history {
		if e.LogSet.Kind != kinds[i] || e.EntityType != "user" || e.Entity.ID != t1.ID || e.Entity.Name != "Архипов А. В." ||
			e.LogSet.Author.Name != "Система" || e.LogSet.YearID != nil {
			t.Errorf("entry %d: %+v", i, e)
		}
	}
	if history[0].Prev != nil || history[0].New.Login != "arkhipov.av" ||
		history[1].Prev.Role != "professor" || history[1].New.Role != "departmentHead" || history[1].New.Login != "arkhipov" ||
		history[2].Prev == nil || !reflect.DeepEqual(*history[2].Prev, history[2].New) {
		t.Errorf("history prev/new: %+v", history[:3])
	}

	// системный пользователь только читается
	var system user
	c.do(http.MethodGet, "/users/"+systemUserID, nil).expect(t, http.StatusOK, &system)
	if system.Role != "system" || system.DepartmentID != nil || system.Wage != nil || system.HasPassword {
		t.Fatalf("system: %+v", system)
	}
	var all []user
	c.do(http.MethodGet, "/users?showDeleted=true", nil).expect(t, http.StatusOK, &all)
	if slices.Contains(userIDs(all), systemUserID) {
		t.Fatalf("system user must not be listed: %+v", all)
	}
	c.do(http.MethodPut, "/users/"+systemUserID, map[string]any{
		"name": "Система", "role": "system", "departmentId": nil, "wage": nil, "login": "system",
	}).expectError(t, http.StatusBadRequest, "codeBadRequest")
	c.do(http.MethodDelete, "/users/"+systemUserID, nil).expectError(t, http.StatusBadRequest, "codeBadRequest")

	unknown := "/users/" + unknownID
	c.do(http.MethodGet, unknown, nil).expectError(t, http.StatusNotFound, "codeUnknownUser")
	c.do(http.MethodPut, unknown, teacher).expectError(t, http.StatusBadRequest, "codeBadRequest") // нет login - ошибка схемы
	teacher["login"] = "nobody"
	c.do(http.MethodPut, unknown, teacher).expectError(t, http.StatusNotFound, "codeUnknownUser")
	c.do(http.MethodDelete, unknown, nil).expectError(t, http.StatusNotFound, "codeUnknownUser")
	c.do(http.MethodPost, unknown+"/restore", nil).expectError(t, http.StatusNotFound, "codeUnknownUser")
	c.do(http.MethodGet, unknown+"/history", nil).expectError(t, http.StatusNotFound, "codeUnknownUser")
	c.do(http.MethodPost, unknown+"/change-password", map[string]any{"newPassword": "x"}).expectError(t, http.StatusNotFound, "codeUnknownUser")
}
