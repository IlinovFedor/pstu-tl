package httptransport_test

import (
	"net/http"
	"testing"
	"time"
)

type classroom struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Building  entityRef  `json:"building"`
	DeletedAt *time.Time `json:"deletedAt"`
}

type classroomData struct {
	Name       string     `json:"name"`
	BuildingID string     `json:"buildingId"`
	DeletedAt  *time.Time `json:"deletedAt"`
}

type classroomLogEntry struct {
	LogSet struct {
		Kind   string    `json:"kind"`
		Author entityRef `json:"author"`
	} `json:"logSet"`
	EntityType string         `json:"entityType"`
	Entity     entityRef      `json:"entity"`
	Prev       *classroomData `json:"prev"`
	New        classroomData  `json:"new"`
}

func TestClassrooms(t *testing.T) {
	c := newClient(t)

	var b1, b2 struct{ ID string }
	c.do(http.MethodPost, "/buildings", map[string]any{"name": "Корпус А"}).expect(t, http.StatusCreated, &b1)
	c.do(http.MethodPost, "/buildings", map[string]any{"name": "Корпус Б"}).expect(t, http.StatusCreated, &b2)

	var created classroom
	c.do(http.MethodPost, "/classrooms", map[string]any{"name": "101", "buildingId": b1.ID}).expect(t, http.StatusCreated, &created)
	if created.Name != "101" || created.Building != (entityRef{ID: b1.ID, Name: "Корпус А"}) || created.DeletedAt != nil || created.ID == "" {
		t.Fatalf("created: %+v", created)
	}
	// то же имя в том же корпусе занято, в другом - нет
	c.do(http.MethodPost, "/classrooms", map[string]any{"name": "101", "buildingId": b1.ID}).expectError(t, http.StatusConflict, "codeDuplicateName")
	var other classroom
	c.do(http.MethodPost, "/classrooms", map[string]any{"name": "101", "buildingId": b2.ID}).expect(t, http.StatusCreated, &other)
	if other.Building.ID != b2.ID {
		t.Fatalf("other: %+v", other)
	}

	const unknownID = "01900000-0000-7000-8000-000000000000"
	c.do(http.MethodPost, "/classrooms", map[string]any{"name": "102", "buildingId": unknownID}).expectError(t, http.StatusNotFound, "codeUnknownBuilding")
	c.do(http.MethodPut, "/classrooms/"+created.ID, map[string]any{"name": "102", "buildingId": unknownID}).expectError(t, http.StatusNotFound, "codeUnknownBuilding")

	var updated classroom
	c.do(http.MethodPut, "/classrooms/"+created.ID, map[string]any{"name": "102", "buildingId": b2.ID}).expect(t, http.StatusOK, &updated)
	if updated.Name != "102" || updated.Building != (entityRef{ID: b2.ID, Name: "Корпус Б"}) {
		t.Fatalf("updated: %+v", updated)
	}

	c.do(http.MethodDelete, "/classrooms/"+created.ID, nil).expect(t, http.StatusNoContent, nil)
	var list []classroom
	c.do(http.MethodGet, "/classrooms", nil).expect(t, http.StatusOK, &list)
	if len(list) != 1 || list[0].ID != other.ID {
		t.Fatalf("deleted classroom listed: %+v", list)
	}
	c.do(http.MethodGet, "/classrooms?showDeleted=true", nil).expect(t, http.StatusOK, &list)
	if len(list) != 2 {
		t.Fatalf("showDeleted: %+v", list)
	}

	var restored classroom
	c.do(http.MethodPost, "/classrooms/"+created.ID+"/restore", nil).expect(t, http.StatusOK, &restored)
	if restored.DeletedAt != nil || restored.Name != "102" || restored.Building.Name != "Корпус Б" {
		t.Fatalf("restored: %+v", restored)
	}
	var got classroom
	c.do(http.MethodGet, "/classrooms/"+created.ID, nil).expect(t, http.StatusOK, &got)
	if got != restored {
		t.Fatalf("get: %+v, want %+v", got, restored)
	}

	var history []classroomLogEntry
	c.do(http.MethodGet, "/classrooms/"+created.ID+"/history", nil).expect(t, http.StatusOK, &history)
	kinds := []string{"create", "update", "delete", "restore"}
	if len(history) != len(kinds) {
		t.Fatalf("history: %+v", history)
	}
	for i, e := range history {
		if e.LogSet.Kind != kinds[i] || e.EntityType != "classroom" || e.Entity.ID != created.ID || e.LogSet.Author.Name == "" {
			t.Errorf("entry %d: %+v", i, e)
		}
	}
	if history[0].Prev != nil || history[1].Prev.Name != "101" || history[1].Prev.BuildingID != b1.ID ||
		history[1].New.Name != "102" || history[1].New.BuildingID != b2.ID || history[1].Entity.Name != "102" {
		t.Errorf("history prev/new: %+v", history[:2])
	}

	unknown := "/classrooms/" + unknownID
	c.do(http.MethodGet, unknown, nil).expectError(t, http.StatusNotFound, "codeUnknownClassroom")
	c.do(http.MethodGet, unknown+"/history", nil).expectError(t, http.StatusNotFound, "codeUnknownClassroom")
	c.do(http.MethodPost, unknown+"/restore", nil).expectError(t, http.StatusNotFound, "codeUnknownClassroom")
}
