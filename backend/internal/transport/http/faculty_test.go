package httptransport_test

import (
	"net/http"
	"testing"
	"time"
)

type entityRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type faculty struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	DeletedAt *time.Time `json:"deletedAt"`
}

type facultyLogEntry struct {
	LogSet struct {
		ID     string    `json:"id"`
		Author entityRef `json:"author"`
		Kind   string    `json:"kind"`
	} `json:"logSet"`
	EntityType string    `json:"entityType"`
	Entity     entityRef `json:"entity"`
	Prev       *faculty  `json:"prev"`
	New        faculty   `json:"new"`
}

func TestFaculties(t *testing.T) {
	c := newClient(t)

	var created faculty
	c.do(http.MethodPost, "/faculties", map[string]any{"name": "ЭТФ"}).expect(t, http.StatusCreated, &created)
	if created.Name != "ЭТФ" || created.DeletedAt != nil || created.ID == "" {
		t.Fatalf("created: %+v", created)
	}
	c.do(http.MethodPost, "/faculties", map[string]any{"name": "этф"}).expectError(t, http.StatusConflict, "codeDuplicateName")

	var updated faculty
	c.do(http.MethodPut, "/faculties/"+created.ID, map[string]any{"name": "ГНФ"}).expect(t, http.StatusOK, &updated)
	if updated.Name != "ГНФ" {
		t.Fatalf("updated: %+v", updated)
	}

	c.do(http.MethodDelete, "/faculties/"+created.ID, nil).expect(t, http.StatusNoContent, nil)
	c.do(http.MethodDelete, "/faculties/"+created.ID, nil).expectError(t, http.StatusBadRequest, "codeBadRequest")
	var list []faculty
	c.do(http.MethodGet, "/faculties", nil).expect(t, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("deleted faculty listed: %+v", list)
	}
	c.do(http.MethodGet, "/faculties?showDeleted=true", nil).expect(t, http.StatusOK, &list)
	if len(list) != 1 || list[0].DeletedAt == nil {
		t.Fatalf("showDeleted: %+v", list)
	}

	var restored faculty
	c.do(http.MethodPost, "/faculties/"+created.ID+"/restore", nil).expect(t, http.StatusOK, &restored)
	if restored.DeletedAt != nil || restored.Name != "ГНФ" {
		t.Fatalf("restored: %+v", restored)
	}
	var got faculty
	c.do(http.MethodGet, "/faculties/"+created.ID, nil).expect(t, http.StatusOK, &got)
	if got != restored {
		t.Fatalf("get: %+v, want %+v", got, restored)
	}

	var history []facultyLogEntry
	c.do(http.MethodGet, "/faculties/"+created.ID+"/history", nil).expect(t, http.StatusOK, &history)
	kinds := []string{"create", "update", "delete", "restore"}
	if len(history) != len(kinds) {
		t.Fatalf("history: %+v", history)
	}
	for i, e := range history {
		if e.LogSet.Kind != kinds[i] || e.EntityType != "faculty" || e.Entity.ID != created.ID || e.LogSet.Author.Name == "" {
			t.Errorf("entry %d: %+v", i, e)
		}
	}
	if history[0].Prev != nil || history[1].Prev.Name != "ЭТФ" || history[1].New.Name != "ГНФ" || history[1].Entity.Name != "ГНФ" {
		t.Errorf("history prev/new: %+v", history[:2])
	}

	const unknown = "/faculties/01900000-0000-7000-8000-000000000000"
	c.do(http.MethodGet, unknown, nil).expectError(t, http.StatusNotFound, "codeUnknownFaculty")
	c.do(http.MethodGet, unknown+"/history", nil).expectError(t, http.StatusNotFound, "codeUnknownFaculty")
	c.do(http.MethodPost, unknown+"/restore", nil).expectError(t, http.StatusNotFound, "codeUnknownFaculty")
}

// TestRequestErrors ошибки, которые даёт ogen до хендлера, и ручки без usecase
func TestRequestErrors(t *testing.T) {
	c := newClient(t)
	c.request(http.MethodGet, "/faculties", nil, false).expectError(t, http.StatusUnauthorized, "codeUnauthorized")
	c.do(http.MethodPost, "/faculties", map[string]any{}).expectError(t, http.StatusBadRequest, "codeBadRequest")
	c.do(http.MethodPost, "/faculties", []byte("{")).expectError(t, http.StatusBadRequest, "codeBadRequest")
	c.do(http.MethodGet, "/faculties/not-a-uuid", nil).expectError(t, http.StatusBadRequest, "codeBadRequest")
	c.do(http.MethodGet, "/faculties?showDeleted=maybe", nil).expectError(t, http.StatusBadRequest, "codeBadRequest")
	c.do(http.MethodPut, "/records/batch", map[string]any{"recordIds": []string{}}).expectError(t, http.StatusBadRequest, "codeBadRequest")
	c.do(http.MethodGet, "/auth/me", nil).expectError(t, http.StatusNotImplemented, "codeNotImplemented")
	c.do(http.MethodGet, "/no-such-path", nil).expect(t, http.StatusNotFound, nil)
	c.do(http.MethodPatch, "/faculties", nil).expect(t, http.StatusMethodNotAllowed, nil)
}
