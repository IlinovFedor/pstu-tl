package httptransport_test

import (
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"
)

type yearTeacher struct {
	ID        string     `json:"id"`
	Job       string     `json:"job"`
	Wage      *float64   `json:"wage"`
	YearID    string     `json:"yearId"`
	UserID    string     `json:"userId"`
	User      ref        `json:"user"`
	DeletedAt *time.Time `json:"deletedAt"`
}

type yearTeacherData struct {
	Job       string     `json:"job"`
	Wage      *float64   `json:"wage"`
	YearID    string     `json:"yearId"`
	UserID    string     `json:"userId"`
	DeletedAt *time.Time `json:"deletedAt"`
}

type yearTeacherLogEntry struct {
	LogSet struct {
		ID     string  `json:"id"`
		Kind   string  `json:"kind"`
		YearID *string `json:"yearId"`
	} `json:"logSet"`
	EntityType string           `json:"entityType"`
	Entity     ref              `json:"entity"`
	Prev       *yearTeacherData `json:"prev"`
	New        yearTeacherData  `json:"new"`
}

func yearTeacherUsers(items []yearTeacher) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.UserID)
	}
	return ids
}

// TestYearStaff состав года: значения по умолчанию из другого года, повтор, смена должности при часах,
// удаление и восстановление строки, история
func TestYearStaff(t *testing.T) {
	const unknownID = "01900000-0000-7000-8000-000000000000"
	c := newClient(t)
	e := newRecordEnv(t, c)
	person := createUser(t, c, "Кузнецов К. К.")
	staffPath := "/years/" + e.year + "/users"
	rowPath := staffPath + "/" + person

	// строк в других годах нет: должность обязательна
	c.do(http.MethodPost, "/years/"+e.otherYear+"/users", map[string]any{"userId": person}).expectError(t, http.StatusBadRequest, "jobRequired")
	prev := addStaff(t, c, e.otherYear, person, "associateProfessor", 0.75)
	if prev.Job != "associateProfessor" || prev.Wage == nil || *prev.Wage != 0.75 || prev.YearID != e.otherYear {
		t.Fatalf("other year row: %+v", prev)
	}
	// должность и ставка - из строки другого года
	var created yearTeacher
	c.do(http.MethodPost, staffPath, map[string]any{"userId": person}).expect(t, http.StatusCreated, &created)
	if created.ID == "" || created.ID == prev.ID || created.UserID != person || created.YearID != e.year ||
		created.Job != "associateProfessor" || created.Wage == nil || *created.Wage != 0.75 || created.DeletedAt != nil ||
		created.User.ID != person || created.User.Name != "Кузнецов К. К." || created.User.DeletedAt != nil {
		t.Fatalf("created: %+v", created)
	}
	c.do(http.MethodPost, staffPath, map[string]any{"userId": person, "job": "professor"}).expectError(t, http.StatusConflict, "alreadyInYear")
	// ставка у диспетчера
	other := createUser(t, c, "Смирнов А. Б.")
	c.do(http.MethodPost, staffPath, map[string]any{"userId": other, "job": "dispatcher", "wage": 1}).expectError(t, http.StatusBadRequest, "badRequest")
	// удалённый пользователь допустим
	c.do(http.MethodDelete, "/users/"+other, nil).expect(t, http.StatusNoContent, nil)
	gone := addStaff(t, c, e.year, other, "dispatcher", nil)
	if gone.Wage != nil || gone.User.DeletedAt == nil || gone.DeletedAt != nil {
		t.Fatalf("deleted user in staff: %+v", gone)
	}

	var got yearTeacher
	c.do(http.MethodGet, rowPath, nil).expect(t, http.StatusOK, &got)
	if !reflect.DeepEqual(got, created) {
		t.Fatalf("get: %+v, want %+v", got, created)
	}

	// часы в записи года: стать диспетчером нельзя
	rec := createRecord(t, c, e.year, e.request(10, assign(person, 5, false)))
	c.do(http.MethodPut, rowPath, map[string]any{"job": "dispatcher", "wage": nil}).expectError(t, http.StatusConflict, "teacherHasHours")
	c.do(http.MethodPut, rowPath, map[string]any{"job": "dispatcher", "wage": 1}).expectError(t, http.StatusBadRequest, "badRequest")
	c.do(http.MethodPut, rowPath, map[string]any{"job": "professor", "wage": nil}).expectError(t, http.StatusBadRequest, "badRequest")
	c.do(http.MethodPut, rowPath, map[string]any{"job": "professor"}).expectError(t, http.StatusBadRequest, "badRequest")
	var updated yearTeacher
	c.do(http.MethodPut, rowPath, map[string]any{"job": "professor", "wage": 1.25}).expect(t, http.StatusOK, &updated)
	if updated.ID != created.ID || updated.Job != "professor" || *updated.Wage != 1.25 {
		t.Fatalf("updated: %+v", updated)
	}
	// строка другого года не меняется
	c.do(http.MethodGet, "/years/"+e.otherYear+"/users/"+person, nil).expect(t, http.StatusOK, &got)
	if !reflect.DeepEqual(got, prev) {
		t.Fatalf("other year row changed: %+v", got)
	}

	var list []yearTeacher
	c.do(http.MethodGet, staffPath, nil).expect(t, http.StatusOK, &list)
	if ids := yearTeacherUsers(list); len(ids) != 5 || !slices.Contains(ids, person) || !slices.Contains(ids, other) ||
		!slices.Contains(ids, e.dispatcher) {
		t.Fatalf("staff: %+v", list)
	}

	// удалить из состава года можно и при часах: у записи мягкая ошибка
	c.do(http.MethodDelete, rowPath, nil).expect(t, http.StatusNoContent, nil)
	c.do(http.MethodDelete, rowPath, nil).expectError(t, http.StatusBadRequest, "badRequest")
	if r := getRecord(t, c, rec.ID); !slices.Equal(r.Issues, []string{"deletedYearTeacher"}) {
		t.Fatalf("record issues: %+v", r.Issues)
	}
	var disciplines []yearDiscipline
	c.do(http.MethodGet, "/years/"+e.year+"/disciplines", nil).expect(t, http.StatusOK, &disciplines)
	if len(disciplines) != 1 || !disciplines[0].HasErrors {
		t.Fatalf("disciplines: %+v", disciplines)
	}
	c.do(http.MethodGet, staffPath, nil).expect(t, http.StatusOK, &list)
	if ids := yearTeacherUsers(list); len(ids) != 4 || slices.Contains(ids, person) {
		t.Fatalf("staff without deleted: %+v", list)
	}
	c.do(http.MethodGet, staffPath+"?showDeleted=true", nil).expect(t, http.StatusOK, &list)
	if len(list) != 5 {
		t.Fatalf("staff with deleted: %+v", list)
	}
	c.do(http.MethodGet, rowPath, nil).expect(t, http.StatusOK, &got)
	if got.DeletedAt == nil {
		t.Fatalf("deleted row: %+v", got)
	}
	// удалённую строку не добавляют заново, а восстанавливают
	c.do(http.MethodPost, staffPath, map[string]any{"userId": person}).expectError(t, http.StatusConflict, "alreadyInYear")
	var restored yearTeacher
	c.do(http.MethodPost, rowPath+"/restore", nil).expect(t, http.StatusOK, &restored)
	if restored.DeletedAt != nil || restored.Job != "professor" || restored.ID != created.ID {
		t.Fatalf("restored: %+v", restored)
	}
	c.do(http.MethodPost, rowPath+"/restore", nil).expectError(t, http.StatusBadRequest, "badRequest")
	if r := getRecord(t, c, rec.ID); len(r.Issues) != 0 {
		t.Fatalf("record issues after restore: %+v", r.Issues)
	}
	c.do(http.MethodGet, "/years/"+e.year+"/disciplines", nil).expect(t, http.StatusOK, &disciplines)
	if len(disciplines) != 1 || disciplines[0].HasErrors {
		t.Fatalf("disciplines after restore: %+v", disciplines)
	}

	var history []yearTeacherLogEntry
	c.do(http.MethodGet, rowPath+"/history", nil).expect(t, http.StatusOK, &history)
	kinds := []string{"create", "update", "delete", "restore"}
	if len(history) != len(kinds) {
		t.Fatalf("history: %+v", history)
	}
	for i, h := range history {
		if h.LogSet.Kind != kinds[i] || h.EntityType != "yearTeacher" || h.Entity.ID != created.ID ||
			h.Entity.Name != "Кузнецов К. К." || h.LogSet.YearID == nil || *h.LogSet.YearID != e.year ||
			h.New.UserID != person || h.New.YearID != e.year {
			t.Errorf("entry %d: %+v", i, h)
		}
	}
	if history[0].Prev != nil || history[0].New.Job != "associateProfessor" ||
		history[1].Prev == nil || history[1].Prev.Job != "associateProfessor" || history[1].New.Job != "professor" ||
		*history[1].New.Wage != 1.25 || history[2].New.DeletedAt == nil {
		t.Errorf("history prev/new: %+v", history)
	}
	// изменение строки состава в операции и в ленте года
	var ls logSet
	c.do(http.MethodGet, "/log-sets/"+history[1].LogSet.ID, nil).expect(t, http.StatusOK, &ls)
	if len(ls.Changes) != 1 || ls.Changes[0].EntityType != "yearTeacher" || ls.Changes[0].Entity.ID != created.ID ||
		ls.Changes[0].Entity.Name != "Кузнецов К. К." {
		t.Fatalf("log set: %+v", ls)
	}
	var feed []struct {
		ID string `json:"id"`
	}
	c.do(http.MethodGet, "/log-sets?yearId="+e.year, nil).expect(t, http.StatusOK, &feed)
	if !slices.ContainsFunc(feed, func(f struct {
		ID string `json:"id"`
	}) bool {
		return f.ID == history[1].LogSet.ID
	}) {
		t.Fatalf("feed: %+v", feed)
	}

	unknownRow := staffPath + "/" + unknownID
	c.do(http.MethodPost, staffPath, map[string]any{"userId": unknownID, "job": "assistant"}).expectError(t, http.StatusNotFound, "unknownUser")
	c.do(http.MethodPost, "/years/"+unknownID+"/users", map[string]any{"userId": person, "job": "assistant"}).
		expectError(t, http.StatusNotFound, "unknownYear")
	c.do(http.MethodGet, "/years/"+unknownID+"/users", nil).expectError(t, http.StatusNotFound, "unknownYear")
	c.do(http.MethodPost, staffPath, map[string]any{"userId": person, "job": "janitor"}).expectError(t, http.StatusBadRequest, "badRequest")
	c.do(http.MethodPost, staffPath, map[string]any{"userId": person, "job": "assistant", "wage": -1}).expectError(t, http.StatusBadRequest, "badRequest")
	c.do(http.MethodGet, unknownRow, nil).expectError(t, http.StatusNotFound, "unknownYearTeacher")
	c.do(http.MethodPut, unknownRow, map[string]any{"job": "assistant", "wage": 1}).expectError(t, http.StatusNotFound, "unknownYearTeacher")
	c.do(http.MethodDelete, unknownRow, nil).expectError(t, http.StatusNotFound, "unknownYearTeacher")
	c.do(http.MethodPost, unknownRow+"/restore", nil).expectError(t, http.StatusNotFound, "unknownYearTeacher")
	c.do(http.MethodGet, unknownRow+"/history", nil).expectError(t, http.StatusNotFound, "unknownYearTeacher")
}
