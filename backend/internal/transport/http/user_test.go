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
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Role        string     `json:"role"`
	Login       string     `json:"login"`
	DeletedAt   *time.Time `json:"deletedAt"`
	HasPassword bool       `json:"hasPassword"`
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

	var dispatcher user
	c.do(http.MethodPost, "/users", map[string]any{
		"name": "Петрова П. П.", "login": "disp", "password": "secret",
	}).expect(t, http.StatusCreated, &dispatcher)
	if dispatcher.ID == "" || dispatcher.Login != "disp" || dispatcher.Role != "user" || !dispatcher.HasPassword || dispatcher.DeletedAt != nil {
		t.Fatalf("user with login created: %+v", dispatcher)
	}

	teacher := map[string]any{"name": "Архипов А. В."}
	var t1 user
	c.do(http.MethodPost, "/users", teacher).expect(t, http.StatusCreated, &t1)
	if t1.Login != "arkhipov.av" || t1.Role != "user" || t1.HasPassword {
		t.Fatalf("teacher created: %+v", t1)
	}
	// login из имени занят: берётся следующий
	var t2 user
	c.do(http.MethodPost, "/users", map[string]any{"name": "Архипов А.В."}).expect(t, http.StatusCreated, &t2)
	if t2.Login != "arkhipov.av2" {
		t.Fatalf("second teacher created: %+v", t2)
	}

	c.do(http.MethodPost, "/users", teacher).expectError(t, http.StatusConflict, "duplicateName")
	c.do(http.MethodPost, "/users", map[string]any{"name": "архипов  а. в."}).expectError(t, http.StatusConflict, "duplicateName")
	c.do(http.MethodPost, "/users", map[string]any{"name": "Иванов И. И.", "login": "disp"}).expectError(t, http.StatusConflict, "duplicateLogin")
	c.do(http.MethodPost, "/users", map[string]any{"name": " "}).expectError(t, http.StatusBadRequest, "badRequest")
	const unknownID = "01900000-0000-7000-8000-000000000000"

	var updated user
	c.do(http.MethodPut, "/users/"+t1.ID, map[string]any{"name": "Архипов А. В.", "login": "arkhipov"}).expect(t, http.StatusOK, &updated)
	if updated.ID != t1.ID || updated.Login != "arkhipov" || updated.Role != "user" || updated.HasPassword {
		t.Fatalf("updated: %+v", updated)
	}
	c.do(http.MethodPut, "/users/"+t1.ID, map[string]any{"name": "Архипов А. В.", "login": "disp"}).expectError(t, http.StatusConflict, "duplicateLogin")
	c.do(http.MethodPut, "/users/"+t1.ID, map[string]any{"name": "Петрова П. П.", "login": "arkhipov"}).expectError(t, http.StatusConflict, "duplicateName")

	var list []user
	c.do(http.MethodGet, "/users", nil).expect(t, http.StatusOK, &list)
	if ids := userIDs(list); len(ids) != 3 || !slices.Contains(ids, t1.ID) || !slices.Contains(ids, t2.ID) || !slices.Contains(ids, dispatcher.ID) {
		t.Fatalf("users: %+v", list)
	}
	c.do(http.MethodGet, "/users?hasPassword=true", nil).expect(t, http.StatusOK, &list)
	if ids := userIDs(list); len(ids) != 1 || ids[0] != dispatcher.ID {
		t.Fatalf("hasPassword=true: %+v", list)
	}
	c.do(http.MethodGet, "/users?hasPassword=false", nil).expect(t, http.StatusOK, &list)
	if len(list) != 2 {
		t.Fatalf("hasPassword=false: %+v", list)
	}

	var changed user
	c.do(http.MethodPost, "/users/"+t1.ID+"/change-password", map[string]any{"newPassword": "p4ss"}).expect(t, http.StatusOK, &changed)
	if !changed.HasPassword || changed.ID != t1.ID {
		t.Fatalf("change-password: %+v", changed)
	}
	c.do(http.MethodPost, "/users/"+t1.ID+"/change-password", map[string]any{"newPassword": ""}).expectError(t, http.StatusBadRequest, "badRequest")
	c.do(http.MethodGet, "/users?hasPassword=false", nil).expect(t, http.StatusOK, &list)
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
	c.do(http.MethodPost, "/users/reset-passwords", map[string]any{"userIds": []string{}}).expectError(t, http.StatusBadRequest, "badRequest")
	c.do(http.MethodPost, "/users/reset-passwords", map[string]any{"userIds": []string{systemUserID}}).expectError(t, http.StatusBadRequest, "badRequest")
	c.do(http.MethodPost, "/users/reset-passwords", map[string]any{"userIds": []string{t1.ID, unknownID}}).expectError(t, http.StatusNotFound, "unknownUser")

	c.do(http.MethodDelete, "/users/"+t1.ID, nil).expect(t, http.StatusNoContent, nil)
	c.do(http.MethodGet, "/users", nil).expect(t, http.StatusOK, &list)
	if ids := userIDs(list); len(ids) != 2 || slices.Contains(ids, t1.ID) {
		t.Fatalf("deleted user listed: %+v", list)
	}
	c.do(http.MethodGet, "/users?showDeleted=true", nil).expect(t, http.StatusOK, &list)
	if len(list) != 3 {
		t.Fatalf("showDeleted: %+v", list)
	}
	c.do(http.MethodPost, "/users/reset-passwords", map[string]any{"userIds": []string{t1.ID}}).expectError(t, http.StatusBadRequest, "badRequest")

	var restored user
	c.do(http.MethodPost, "/users/"+t1.ID+"/restore", nil).expect(t, http.StatusOK, &restored)
	if restored.DeletedAt != nil || restored.Login != "arkhipov" || !restored.HasPassword {
		t.Fatalf("restored: %+v", restored)
	}
	var got user
	c.do(http.MethodGet, "/users/"+t1.ID, nil).expect(t, http.StatusOK, &got)
	if got.ID != restored.ID || got.Login != restored.Login || got.DeletedAt != nil {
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
		history[1].Prev.Login != "arkhipov.av" || history[1].New.Role != "user" || history[1].New.Login != "arkhipov" ||
		history[2].Prev == nil || !reflect.DeepEqual(*history[2].Prev, history[2].New) {
		t.Errorf("history prev/new: %+v", history[:3])
	}

	// системный пользователь только читается
	var system user
	c.do(http.MethodGet, "/users/"+systemUserID, nil).expect(t, http.StatusOK, &system)
	if system.Role != "system" || system.HasPassword {
		t.Fatalf("system: %+v", system)
	}
	var all []user
	c.do(http.MethodGet, "/users?showDeleted=true", nil).expect(t, http.StatusOK, &all)
	if slices.Contains(userIDs(all), systemUserID) {
		t.Fatalf("system user must not be listed: %+v", all)
	}
	c.do(http.MethodPut, "/users/"+systemUserID, map[string]any{"name": "Система", "login": "system"}).
		expectError(t, http.StatusBadRequest, "badRequest")
	c.do(http.MethodDelete, "/users/"+systemUserID, nil).expectError(t, http.StatusBadRequest, "badRequest")

	unknown := "/users/" + unknownID
	c.do(http.MethodGet, unknown, nil).expectError(t, http.StatusNotFound, "unknownUser")
	c.do(http.MethodPut, unknown, teacher).expectError(t, http.StatusBadRequest, "badRequest") // нет login - ошибка схемы
	teacher["login"] = "nobody"
	c.do(http.MethodPut, unknown, teacher).expectError(t, http.StatusNotFound, "unknownUser")
	c.do(http.MethodDelete, unknown, nil).expectError(t, http.StatusNotFound, "unknownUser")
	c.do(http.MethodPost, unknown+"/restore", nil).expectError(t, http.StatusNotFound, "unknownUser")
	c.do(http.MethodGet, unknown+"/history", nil).expectError(t, http.StatusNotFound, "unknownUser")
	c.do(http.MethodPost, unknown+"/change-password", map[string]any{"newPassword": "x"}).expectError(t, http.StatusNotFound, "unknownUser")
}
