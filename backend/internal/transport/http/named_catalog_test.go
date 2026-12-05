package httptransport_test

import (
	"net/http"
	"testing"
)

// namedCatalog справочник из одного имени: кафедры, корпуса, дисциплины, специальности
type namedCatalog struct {
	path        string // /departments
	entityType  string // department
	unknownCode string // codeUnknownDepartment
}

// testNamedCatalog сценарий CRUD, мягкого удаления, восстановления и истории справочника
func testNamedCatalog(t *testing.T, cat namedCatalog) {
	c := newClient(t)

	var created faculty
	c.do(http.MethodPost, cat.path, map[string]any{"name": "Альфа"}).expect(t, http.StatusCreated, &created)
	if created.Name != "Альфа" || created.DeletedAt != nil || created.ID == "" {
		t.Fatalf("created: %+v", created)
	}
	c.do(http.MethodPost, cat.path, map[string]any{"name": "альфа"}).expectError(t, http.StatusConflict, "codeDuplicateName")

	var updated faculty
	c.do(http.MethodPut, cat.path+"/"+created.ID, map[string]any{"name": "Бета"}).expect(t, http.StatusOK, &updated)
	if updated.Name != "Бета" || updated.ID != created.ID {
		t.Fatalf("updated: %+v", updated)
	}

	c.do(http.MethodDelete, cat.path+"/"+created.ID, nil).expect(t, http.StatusNoContent, nil)
	var list []faculty
	c.do(http.MethodGet, cat.path, nil).expect(t, http.StatusOK, &list)
	if len(list) != 0 {
		t.Fatalf("deleted listed: %+v", list)
	}
	c.do(http.MethodGet, cat.path+"?showDeleted=true", nil).expect(t, http.StatusOK, &list)
	if len(list) != 1 || list[0].DeletedAt == nil {
		t.Fatalf("showDeleted: %+v", list)
	}

	var restored faculty
	c.do(http.MethodPost, cat.path+"/"+created.ID+"/restore", nil).expect(t, http.StatusOK, &restored)
	if restored.DeletedAt != nil || restored.Name != "Бета" {
		t.Fatalf("restored: %+v", restored)
	}
	var got faculty
	c.do(http.MethodGet, cat.path+"/"+created.ID, nil).expect(t, http.StatusOK, &got)
	if got != restored {
		t.Fatalf("get: %+v, want %+v", got, restored)
	}

	var history []facultyLogEntry
	c.do(http.MethodGet, cat.path+"/"+created.ID+"/history", nil).expect(t, http.StatusOK, &history)
	kinds := []string{"create", "update", "delete", "restore"}
	if len(history) != len(kinds) {
		t.Fatalf("history: %+v", history)
	}
	for i, e := range history {
		if e.LogSet.Kind != kinds[i] || e.EntityType != cat.entityType || e.Entity.ID != created.ID || e.LogSet.Author.Name == "" {
			t.Errorf("entry %d: %+v", i, e)
		}
	}
	if history[0].Prev != nil || history[1].Prev.Name != "Альфа" || history[1].New.Name != "Бета" || history[1].Entity.Name != "Бета" {
		t.Errorf("history prev/new: %+v", history[:2])
	}

	unknown := cat.path + "/01900000-0000-7000-8000-000000000000"
	c.do(http.MethodGet, unknown, nil).expectError(t, http.StatusNotFound, cat.unknownCode)
	c.do(http.MethodPut, unknown, map[string]any{"name": "Гамма"}).expectError(t, http.StatusNotFound, cat.unknownCode)
	c.do(http.MethodDelete, unknown, nil).expectError(t, http.StatusNotFound, cat.unknownCode)
	c.do(http.MethodGet, unknown+"/history", nil).expectError(t, http.StatusNotFound, cat.unknownCode)
	c.do(http.MethodPost, unknown+"/restore", nil).expectError(t, http.StatusNotFound, cat.unknownCode)
}
