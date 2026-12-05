package httptransport_test

import (
	"net/http"
	"testing"
	"time"
)

type year struct {
	ID                 string     `json:"id"`
	Name               int        `json:"name"`
	WageNormalHours    int        `json:"wageNormalHours"`
	ExtHourlyWageTier1 int        `json:"extHourlyWageTier1"`
	ExtHourlyWageTier2 int        `json:"extHourlyWageTier2"`
	ExtHourlyWageTier3 int        `json:"extHourlyWageTier3"`
	WageTolerance      int        `json:"wageTolerance"`
	DeletedAt          *time.Time `json:"deletedAt"`
}

type yearLogEntry struct {
	LogSet struct {
		Author entityRef `json:"author"`
		Kind   string    `json:"kind"`
		YearID *string   `json:"yearId"`
	} `json:"logSet"`
	EntityType string    `json:"entityType"`
	Entity     entityRef `json:"entity"`
	Prev       *year     `json:"prev"`
	New        year      `json:"new"`
}

func TestYears(t *testing.T) {
	c := newClient(t)

	var created year
	c.do(http.MethodPost, "/years", map[string]any{
		"name": 2025, "wageNormalHours": 900, "extHourlyWageTier1": 100, "extHourlyWageTier2": 200, "extHourlyWageTier3": 300, "wageTolerance": 10,
	}).expect(t, http.StatusCreated, &created)
	want := year{ID: created.ID, Name: 2025, WageNormalHours: 900, ExtHourlyWageTier1: 100, ExtHourlyWageTier2: 200, ExtHourlyWageTier3: 300, WageTolerance: 10}
	if created.ID == "" || created != want {
		t.Fatalf("created: %+v", created)
	}
	// номер года не уникален
	var same year
	c.do(http.MethodPost, "/years", map[string]any{
		"name": 2025, "wageNormalHours": 1, "extHourlyWageTier1": 1, "extHourlyWageTier2": 1, "extHourlyWageTier3": 1, "wageTolerance": 1,
	}).expect(t, http.StatusCreated, &same)
	if same.ID == created.ID || same.Name != 2025 {
		t.Fatalf("same name: %+v", same)
	}
	c.do(http.MethodPost, "/years", map[string]any{"name": 2026}).expectError(t, http.StatusBadRequest, "codeBadRequest")

	var updated year
	c.do(http.MethodPut, "/years/"+created.ID, map[string]any{
		"wageNormalHours": 850, "extHourlyWageTier1": 110, "extHourlyWageTier2": 220, "extHourlyWageTier3": 330, "wageTolerance": 20,
	}).expect(t, http.StatusOK, &updated)
	want = year{ID: created.ID, Name: 2025, WageNormalHours: 850, ExtHourlyWageTier1: 110, ExtHourlyWageTier2: 220, ExtHourlyWageTier3: 330, WageTolerance: 20}
	if updated != want {
		t.Fatalf("updated: %+v", updated)
	}

	c.do(http.MethodDelete, "/years/"+created.ID, nil).expect(t, http.StatusNoContent, nil)
	c.do(http.MethodDelete, "/years/"+created.ID, nil).expectError(t, http.StatusBadRequest, "codeBadRequest")
	var list []year
	c.do(http.MethodGet, "/years", nil).expect(t, http.StatusOK, &list)
	if len(list) != 1 || list[0].ID != same.ID {
		t.Fatalf("deleted year listed: %+v", list)
	}
	c.do(http.MethodGet, "/years?showDeleted=true", nil).expect(t, http.StatusOK, &list)
	if len(list) != 2 {
		t.Fatalf("showDeleted: %+v", list)
	}

	var restored year
	c.do(http.MethodPost, "/years/"+created.ID+"/restore", nil).expect(t, http.StatusOK, &restored)
	if restored != want {
		t.Fatalf("restored: %+v", restored)
	}
	var got year
	c.do(http.MethodGet, "/years/"+created.ID, nil).expect(t, http.StatusOK, &got)
	if got != want {
		t.Fatalf("get: %+v, want %+v", got, want)
	}

	var history []yearLogEntry
	c.do(http.MethodGet, "/years/"+created.ID+"/history", nil).expect(t, http.StatusOK, &history)
	kinds := []string{"create", "update", "delete", "restore"}
	if len(history) != len(kinds) {
		t.Fatalf("history: %+v", history)
	}
	for i, e := range history {
		if e.LogSet.Kind != kinds[i] || e.EntityType != "year" || e.Entity.ID != created.ID || e.Entity.Name != "2025" ||
			e.LogSet.Author.Name == "" {
			t.Errorf("entry %d: %+v", i, e)
		}
	}
	// создание года - операция без года, правки - операции самого года
	if history[0].LogSet.YearID != nil || history[1].LogSet.YearID == nil || *history[1].LogSet.YearID != created.ID {
		t.Errorf("history yearId: %+v", history[:2])
	}
	if history[0].Prev != nil || history[1].Prev.WageNormalHours != 900 || history[1].New.WageNormalHours != 850 || history[2].New.DeletedAt == nil {
		t.Errorf("history prev/new: %+v", history[:3])
	}

	const unknown = "/years/01900000-0000-7000-8000-000000000000"
	c.do(http.MethodGet, unknown, nil).expectError(t, http.StatusNotFound, "codeUnknownYear")
	c.do(http.MethodPut, unknown, map[string]any{
		"wageNormalHours": 1, "extHourlyWageTier1": 1, "extHourlyWageTier2": 1, "extHourlyWageTier3": 1, "wageTolerance": 1,
	}).expectError(t, http.StatusNotFound, "codeUnknownYear")
	c.do(http.MethodDelete, unknown, nil).expectError(t, http.StatusNotFound, "codeUnknownYear")
	c.do(http.MethodPost, unknown+"/restore", nil).expectError(t, http.StatusNotFound, "codeUnknownYear")
	c.do(http.MethodGet, unknown+"/history", nil).expectError(t, http.StatusNotFound, "codeUnknownYear")
}
