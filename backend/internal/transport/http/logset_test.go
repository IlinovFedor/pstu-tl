package httptransport_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

// feedItem операция в ленте
type feedItem struct {
	ID              string    `json:"id"`
	Author          entityRef `json:"author"`
	Kind            string    `json:"kind"`
	YearID          *string   `json:"yearId"`
	RevertsLogSetID *string   `json:"revertsLogSetId"`
	ChangesCount    int       `json:"changesCount"`
}

// anyLogChange изменение любого домена: prev и new разбираются по entityType
type anyLogChange struct {
	EntityType string          `json:"entityType"`
	Entity     entityRef       `json:"entity"`
	Prev       json.RawMessage `json:"prev"`
	New        json.RawMessage `json:"new"`
}

type fullLogSet struct {
	feedItem
	Changes []anyLogChange `json:"changes"`
}

// decodeChange разбирает prev и new изменения; prev nil, если сущность создана в операции
func decodeChange[T any](t *testing.T, ch anyLogChange) (prev *T, next T) {
	t.Helper()
	if err := json.Unmarshal(ch.Prev, &prev); err != nil {
		t.Fatalf("decode prev %s: %v", ch.Prev, err)
	}
	if err := json.Unmarshal(ch.New, &next); err != nil {
		t.Fatalf("decode new %s: %v", ch.New, err)
	}
	return prev, next
}

// feed лента года; yearID "" - лента справочников. Проверяет порядок от новых к старым
func feed(t *testing.T, c *client, yearID string) []feedItem {
	t.Helper()
	path := "/log-sets"
	if yearID != "" {
		path += "?yearId=" + yearID
	}
	var res []feedItem
	c.do(http.MethodGet, path, nil).expect(t, http.StatusOK, &res)
	for i := 1; i < len(res); i++ {
		// UUID v7 в строке упорядочен по времени
		if res[i-1].ID <= res[i].ID {
			t.Fatalf("feed order: %+v", res)
		}
	}
	for _, item := range res {
		if (yearID == "") != (item.YearID == nil) || (yearID != "" && *item.YearID != yearID) || item.Author.Name == "" {
			t.Fatalf("feed %q item: %+v", yearID, item)
		}
	}
	return res
}

// lastLogSet последняя операция ленты, она должна быть вида kind
func lastLogSet(t *testing.T, c *client, yearID, kind string) feedItem {
	t.Helper()
	items := feed(t, c, yearID)
	if len(items) == 0 || items[0].Kind != kind {
		t.Fatalf("last log set in feed %q, want %s: %+v", yearID, kind, items)
	}
	return items[0]
}

func getLogSet(t *testing.T, c *client, id string) fullLogSet {
	t.Helper()
	var res fullLogSet
	c.do(http.MethodGet, "/log-sets/"+id, nil).expect(t, http.StatusOK, &res)
	return res
}

func revert(t *testing.T, c *client, id string) fullLogSet {
	t.Helper()
	var res fullLogSet
	c.do(http.MethodPost, "/log-sets/"+id+"/revert", nil).expect(t, http.StatusOK, &res)
	if res.Kind != "revert" || res.RevertsLogSetID == nil || *res.RevertsLogSetID != id || res.ID == id {
		t.Fatalf("revert of %s: %+v", id, res)
	}
	return res
}

// singleChange единственное изменение операции, проверяет тип и сущность
func singleChange(t *testing.T, ls fullLogSet, entityType string, entity entityRef) anyLogChange {
	t.Helper()
	if len(ls.Changes) != 1 || ls.Changes[0].EntityType != entityType || ls.Changes[0].Entity != entity {
		t.Fatalf("log set %s changes, want one %s %+v: %+v", ls.Kind, entityType, entity, ls.Changes)
	}
	return ls.Changes[0]
}

func getUser(t *testing.T, c *client, id string) user {
	t.Helper()
	var res user
	c.do(http.MethodGet, "/users/"+id, nil).expect(t, http.StatusOK, &res)
	return res
}

func getYearUser(t *testing.T, c *client, yearID, userID string) yearTeacher {
	t.Helper()
	var res yearTeacher
	c.do(http.MethodGet, "/years/"+yearID+"/users/"+userID, nil).expect(t, http.StatusOK, &res)
	return res
}

func putYearUser(c *client, yearID, userID, job string, wage any) response {
	return c.do(http.MethodPut, "/years/"+yearID+"/users/"+userID, map[string]any{"job": job, "wage": wage})
}

func TestLogSets_Feed(t *testing.T) {
	c := newClient(t)
	e := newRecordEnv(t, c)

	// справочники и создание годов - в ленте справочников
	catalogs := feed(t, c, "")
	if len(catalogs) == 0 {
		t.Fatal("empty catalog feed")
	}
	for _, item := range catalogs {
		if item.Kind != "create" || item.ChangesCount != 1 || item.RevertsLogSetID != nil {
			t.Errorf("catalog item: %+v", item)
		}
	}
	// состав года - в ленте года
	staff := feed(t, c, e.year)
	if len(staff) != 3 {
		t.Fatalf("year feed before records: %+v", staff)
	}
	for _, item := range staff {
		ls := getLogSet(t, c, item.ID)
		if item.Kind != "create" || item.ChangesCount != 1 || len(ls.Changes) != 1 || ls.Changes[0].EntityType != "yearTeacher" {
			t.Errorf("staff item: %+v", ls)
		}
	}

	r1 := createRecord(t, c, e.year, e.request(10, assign(e.teacher1, 4, false)))
	createRecord(t, c, e.year, e.request(6))
	createRecord(t, c, e.otherYear, e.request(2))
	c.do(http.MethodPut, "/records/"+r1.ID, e.request(10, assign(e.teacher1, 10, false))).expect(t, http.StatusOK, nil)
	ls := batch(t, c, map[string]any{"recordIds": []string{r1.ID}, "setFlagged": true})

	items := feed(t, c, e.year)
	kinds := []string{"batchEdit", "update", "create", "create", "create", "create", "create"}
	if len(items) != len(kinds) || items[0].ID != ls.ID {
		t.Fatalf("year feed: %+v", items)
	}
	for i, item := range items {
		if item.Kind != kinds[i] || item.ChangesCount != 1 {
			t.Errorf("year feed %d: %+v", i, item)
		}
	}
	if items := feed(t, c, e.otherYear); len(items) != 1 {
		t.Fatalf("other year feed: %+v", items)
	}
	if got := feed(t, c, ""); len(got) != len(catalogs) {
		t.Fatalf("catalog feed changed by records: %d, want %d", len(got), len(catalogs))
	}

	// changesCount - число изменённых сущностей операции
	r2 := createRecord(t, c, e.year, e.request(8))
	r3 := createRecord(t, c, e.year, e.request(4))
	batch(t, c, map[string]any{"recordIds": []string{r2.ID, r3.ID}, "setFlagged": true})
	last := lastLogSet(t, c, e.year, "batchEdit")
	if last.ChangesCount != 2 || len(getLogSet(t, c, last.ID).Changes) != 2 {
		t.Fatalf("batch of two: %+v", last)
	}

	// неизвестный год - пустая лента, не год - ошибка запроса
	const unknownID = "01900000-0000-7000-8000-000000000000"
	if items := feed(t, c, unknownID); len(items) != 0 {
		t.Fatalf("unknown year feed: %+v", items)
	}
	c.do(http.MethodGet, "/log-sets?yearId=2024", nil).expectError(t, http.StatusBadRequest, "badRequest")
}

func TestLogSets_GetAndRevert(t *testing.T) {
	c := newClient(t)
	e := newRecordEnv(t, c)
	recordName := "Математика, " + e.group1Name

	// справочник: правка и её откат
	fac := createRef(t, c, "/faculties", "ГФ")
	created := getLogSet(t, c, lastLogSet(t, c, "", "create").ID)
	if prev, next := decodeChange[faculty](t, singleChange(t, created, "faculty", entityRef{fac, "ГФ"})); prev != nil || next.Name != "ГФ" {
		t.Fatalf("faculty create: %+v %+v", prev, next)
	}
	c.do(http.MethodPut, "/faculties/"+fac, map[string]any{"name": "ГНФ"}).expect(t, http.StatusOK, nil)
	update := lastLogSet(t, c, "", "update")
	ls := getLogSet(t, c, update.ID)
	if ls.feedItem != (feedItem{ID: update.ID, Author: update.Author, Kind: "update"}) {
		t.Fatalf("get faculty update: %+v, feed %+v", ls.feedItem, update)
	}
	prev, next := decodeChange[faculty](t, singleChange(t, ls, "faculty", entityRef{fac, "ГНФ"}))
	if prev == nil || prev.Name != "ГФ" || next.Name != "ГНФ" {
		t.Fatalf("faculty update: %+v %+v", prev, next)
	}

	rev := revert(t, c, update.ID)
	if rev.YearID != nil {
		t.Fatalf("catalog revert year: %+v", rev.feedItem)
	}
	prev, next = decodeChange[faculty](t, singleChange(t, rev, "faculty", entityRef{fac, "ГФ"}))
	if prev == nil || prev.Name != "ГНФ" || next.Name != "ГФ" {
		t.Fatalf("faculty revert: %+v %+v", prev, next)
	}
	var got faculty
	c.do(http.MethodGet, "/faculties/"+fac, nil).expect(t, http.StatusOK, &got)
	if got.Name != "ГФ" {
		t.Fatalf("faculty after revert: %+v", got)
	}
	if last := lastLogSet(t, c, "", "revert"); last.ID != rev.ID || last.RevertsLogSetID == nil || *last.RevertsLogSetID != update.ID ||
		last.ChangesCount != 1 {
		t.Fatalf("revert in feed: %+v", last)
	}
	// откат отката повторяет правку
	revert(t, c, rev.ID)
	c.do(http.MethodGet, "/faculties/"+fac, nil).expect(t, http.StatusOK, &got)
	if got.Name != "ГНФ" {
		t.Fatalf("faculty after revert of revert: %+v", got)
	}

	// пользователь: смена логина
	teacher := getUser(t, c, e.teacher1)
	c.do(http.MethodPut, "/users/"+e.teacher1, map[string]any{"name": teacher.Name, "login": "arkhipov"}).expect(t, http.StatusOK, nil)
	loginChange := lastLogSet(t, c, "", "update")
	prevUser, nextUser := decodeChange[user](t, singleChange(t, getLogSet(t, c, loginChange.ID), "user", entityRef{e.teacher1, "Архипов А. В."}))
	if prevUser == nil || prevUser.Login != teacher.Login || nextUser.Login != "arkhipov" || nextUser.Role != "user" {
		t.Fatalf("user update: %+v %+v", prevUser, nextUser)
	}
	revert(t, c, loginChange.ID)
	if u := getUser(t, c, e.teacher1); u.Login != teacher.Login {
		t.Fatalf("user after revert: %+v", u)
	}

	// состав года: смена должности в ленте года
	row := getYearUser(t, c, e.year, e.teacher1)
	putYearUser(c, e.year, e.teacher1, "departmentHead", 1).expect(t, http.StatusOK, nil)
	jobChange := lastLogSet(t, c, e.year, "update")
	prevRow, nextRow := decodeChange[yearTeacherData](t, singleChange(t, getLogSet(t, c, jobChange.ID), "yearTeacher", entityRef{row.ID, "Архипов А. В."}))
	if prevRow == nil || prevRow.Job != "professor" || nextRow.Job != "departmentHead" || nextRow.UserID != e.teacher1 || nextRow.YearID != e.year {
		t.Fatalf("year teacher update: %+v %+v", prevRow, nextRow)
	}
	revert(t, c, jobChange.ID)
	if got := getYearUser(t, c, e.year, e.teacher1); got.Job != "professor" {
		t.Fatalf("year teacher after revert: %+v", got)
	}

	// запись: удаление и его откат в ленте года
	r := createRecord(t, c, e.year, e.request(10, assign(e.teacher1, 4, false)))
	c.do(http.MethodDelete, "/records/"+r.ID, nil).expect(t, http.StatusNoContent, nil)
	del := lastLogSet(t, c, e.year, "delete")
	ls = getLogSet(t, c, del.ID)
	if ls.YearID == nil || *ls.YearID != e.year {
		t.Fatalf("record delete year: %+v", ls.feedItem)
	}
	prevRec, nextRec := decodeChange[recordData](t, singleChange(t, ls, "record", entityRef{r.ID, recordName}))
	if prevRec == nil || prevRec.DeletedAt != nil || nextRec.DeletedAt == nil || nextRec.Hours != 10 ||
		len(nextRec.Teachers) != 1 || nextRec.Teachers[0].Teacher == nil || nextRec.Teachers[0].Teacher.Name != "Архипов А. В." {
		t.Fatalf("record delete: %+v %+v", prevRec, nextRec)
	}
	rev = revert(t, c, del.ID)
	if rev.YearID == nil || *rev.YearID != e.year {
		t.Fatalf("record revert year: %+v", rev.feedItem)
	}
	if _, next := decodeChange[recordData](t, singleChange(t, rev, "record", entityRef{r.ID, recordName})); next.DeletedAt != nil {
		t.Fatalf("record revert: %+v", next)
	}
	if got := getRecord(t, c, r.ID); got.DeletedAt != nil || len(got.Teachers) != 1 {
		t.Fatalf("record after revert: %+v", got)
	}
	if last := lastLogSet(t, c, e.year, "revert"); last.ID != rev.ID {
		t.Fatalf("record revert in feed: %+v", last)
	}

	// откат отката повторяет удаление
	revert(t, c, rev.ID)
	if got := getRecord(t, c, r.ID); got.DeletedAt == nil {
		t.Fatalf("record after revert of revert: %+v", got)
	}
	// откат создания ставит deletedAt
	r2 := createRecord(t, c, e.year, e.request(6))
	rev = revert(t, c, lastLogSet(t, c, e.year, "create").ID)
	if _, next := decodeChange[recordData](t, singleChange(t, rev, "record", entityRef{r2.ID, recordName})); next.DeletedAt == nil {
		t.Fatalf("record create revert: %+v", next)
	}
	if got := getRecord(t, c, r2.ID); got.DeletedAt == nil {
		t.Fatalf("record after create revert: %+v", got)
	}

	const unknownID = "01900000-0000-7000-8000-000000000000"
	c.do(http.MethodGet, "/log-sets/"+unknownID, nil).expectError(t, http.StatusNotFound, "unknownLogSet")
	c.do(http.MethodPost, "/log-sets/"+unknownID+"/revert", nil).expectError(t, http.StatusNotFound, "unknownLogSet")
	c.do(http.MethodGet, "/log-sets/1", nil).expectError(t, http.StatusBadRequest, "badRequest")
}

func TestLogSets_RevertConflicts(t *testing.T) {
	c := newClient(t)
	e := newRecordEnv(t, c)

	// смену пароля откатить нельзя
	c.do(http.MethodPost, "/users/"+e.teacher1+"/change-password", map[string]any{"newPassword": "p4ss"}).expect(t, http.StatusOK, nil)
	pw := lastLogSet(t, c, "", "passwordChange")
	singleChange(t, getLogSet(t, c, pw.ID), "user", entityRef{e.teacher1, "Архипов А. В."})
	c.do(http.MethodPost, "/log-sets/"+pw.ID+"/revert", nil).expectError(t, http.StatusConflict, "cannotRevert")
	if !getUser(t, c, e.teacher1).HasPassword || lastLogSet(t, c, "", "passwordChange").ID != pw.ID {
		t.Fatal("password change reverted")
	}

	// откат смены должности оставил бы часы у dispatcher
	putYearUser(c, e.year, e.dispatcher, "assistant", 0.5).expect(t, http.StatusOK, nil)
	jobChange := lastLogSet(t, c, e.year, "update")
	r := createRecord(t, c, e.year, e.request(10, assign(e.dispatcher, 4, false)))
	recordCreate := lastLogSet(t, c, e.year, "create")
	c.do(http.MethodPost, "/log-sets/"+jobChange.ID+"/revert", nil).expectError(t, http.StatusConflict, "teacherHasHours")
	if got := getYearUser(t, c, e.year, e.dispatcher); got.Job != "assistant" {
		t.Fatalf("job after failed revert: %+v", got)
	}
	if last := lastLogSet(t, c, e.year, "create"); last.ID != recordCreate.ID {
		t.Fatalf("failed revert in feed: %+v", last)
	}
	// без часов откат проходит
	c.do(http.MethodPut, "/records/"+r.ID, e.request(10)).expect(t, http.StatusOK, nil)
	revert(t, c, jobChange.ID)
	if got := getYearUser(t, c, e.year, e.dispatcher); got.Job != "dispatcher" || got.Wage != nil {
		t.Fatalf("job after revert: %+v", got)
	}
}
