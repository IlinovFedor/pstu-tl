package httptransport_test

import (
	"bytes"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/IlinovFedor/pstu-tl/internal/chess/chesstest"
	httptransport "github.com/IlinovFedor/pstu-tl/internal/transport/http"
)

type fileImport struct {
	ID           string     `json:"id"`
	YearID       string     `json:"yearId"`
	Name         string     `json:"name"`
	Hash         string     `json:"hash"`
	TeacherHours bool       `json:"teacherHours"`
	DeletedAt    *time.Time `json:"deletedAt"`
}

type fileImportResult struct {
	File     fileImport `json:"file"`
	LogSetID string     `json:"logSetId"`
}

type fileImportLogEntry struct {
	LogSet struct {
		ID              string  `json:"id"`
		Kind            string  `json:"kind"`
		YearID          *string `json:"yearId"`
		RevertsLogSetID *string `json:"revertsLogSetId"`
	} `json:"logSet"`
	EntityType string      `json:"entityType"`
	Entity     entityRef   `json:"entity"`
	Prev       *fileImport `json:"prev"`
	New        fileImport  `json:"new"`
}

type importCellError struct {
	Sheet string `json:"sheet"`
	Cell  string `json:"cell"`
	Value string `json:"value"`
	Code  string `json:"code"`
}

type importError struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Cells   []importCellError `json:"cells"`
}

// upload POST multipart/form-data: файл file под именем name и teacherHours
func (c *client) upload(path, name string, data []byte, teacherHours bool) response {
	c.t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		c.t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		c.t.Fatal(err)
	}
	if err := w.WriteField("teacherHours", strconv.FormatBool(teacherHours)); err != nil {
		c.t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		c.t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, c.srv.URL+httptransport.PathPrefix+path, &body)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{Name: "session", Value: "test"})
	resp, err := c.srv.Client().Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	res, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return response{status: resp.StatusCode, header: resp.Header, body: res}
}

func createYear(t *testing.T, c *client, name int) string {
	t.Helper()
	return createWith(t, c, "/years", map[string]any{
		"name": name, "wageNormalHours": 900, "extHourlyWageTier1": 1, "extHourlyWageTier2": 2, "extHourlyWageTier3": 3, "wageTolerance": 0,
	})
}

func liveRecords(t *testing.T, c *client, yearID string) []record {
	t.Helper()
	var list []record
	c.do(http.MethodGet, "/years/"+yearID+"/records", nil).expect(t, http.StatusOK, &list)
	return list
}

func TestImport(t *testing.T) {
	c := newClient(t)
	yearID := createYear(t, c, 2024)
	otherYear := createYear(t, c, 2025)

	book := chesstest.NewBook(t)
	book.Row(chesstest.Autumn, 12, "R", 20) // Сидоров С. С. на «Информатику»
	data := book.Bytes()
	const name = "Кафедра_ТЕСТ_Шахматка (весна) 2024.xlsm"
	base := "/years/" + yearID + "/import"

	var res fileImportResult
	c.upload(base, name, data, true).expect(t, http.StatusCreated, &res)
	file := res.File
	if file.ID == "" || file.YearID != yearID || file.Name != name || file.Hash == "" || !file.TeacherHours || file.DeletedAt != nil || res.LogSetID == "" {
		t.Fatalf("imported: %+v", res)
	}

	records := liveRecords(t, c, yearID)
	if len(records) != 3 {
		t.Fatalf("records: %+v", records)
	}
	var inf *record
	for i := range records {
		if records[i].Discipline.Name == "Информатика" {
			inf = &records[i]
		}
	}
	if inf == nil || len(inf.Groups) != 2 || inf.Groups[0].Course != 4 || inf.Classroom == nil || inf.Classroom.Name != "101" ||
		inf.Hours != 32 || inf.DistributedHours != 20 || inf.IsComplete || len(inf.Teachers) != 1 ||
		inf.Teachers[0].Teacher == nil || inf.Teachers[0].Teacher.Name != "Сидоров С. С." ||
		!slices.Equal(inf.Requirements, []string{"interactiveBoard", "multimedia"}) {
		t.Fatalf("Информатика: %+v", inf)
	}
	groupNames := []string{inf.Groups[0].Group.Name, inf.Groups[1].Group.Name}
	slices.Sort(groupNames)
	if !slices.Equal(groupNames, []string{"ЭТФ РИС -21-1бз", "ЭТФ РИС -21-2бз"}) {
		t.Fatalf("group names: %v", groupNames)
	}

	// в году одна живая шахматка
	c.upload(base, "копия.xlsm", data, false).expectError(t, http.StatusConflict, "codeDuplicateFileData")
	changed := chesstest.NewBook(t)
	changed.Set(chesstest.Autumn, "F14", 9)
	c.upload(base, "новая.xlsm", changed.Bytes(), false).expectError(t, http.StatusConflict, "codeLiveFileExists")

	var files []fileImport
	c.do(http.MethodGet, base, nil).expect(t, http.StatusOK, &files)
	if len(files) != 1 || files[0] != file {
		t.Fatalf("files: %+v", files)
	}
	var got fileImport
	c.do(http.MethodGet, base+"/"+file.ID, nil).expect(t, http.StatusOK, &got)
	if got != file {
		t.Fatalf("get: %+v", got)
	}

	download := c.do(http.MethodGet, base+"/"+file.ID+"/download", nil)
	download.expect(t, http.StatusOK, nil)
	if !bytes.Equal(download.body, data) {
		t.Fatal("downloaded bytes differ")
	}
	disposition := download.header.Get("Content-Disposition")
	const wantDisposition = "attachment; filename*=UTF-8''" +
		"%D0%9A%D0%B0%D1%84%D0%B5%D0%B4%D1%80%D0%B0_%D0%A2%D0%95%D0%A1%D0%A2_" +
		"%D0%A8%D0%B0%D1%85%D0%BC%D0%B0%D1%82%D0%BA%D0%B0%20%28%D0%B2%D0%B5%D1%81%D0%BD%D0%B0%29%202024.xlsm"
	if disposition != wantDisposition {
		t.Fatalf("Content-Disposition: %q", disposition)
	}
	if _, params, err := mime.ParseMediaType(disposition); err != nil || params["filename"] != name {
		t.Fatalf("Content-Disposition %q: %v %v", disposition, params, err)
	}

	// удаление откатывает импорт: созданные записи удаляются вместе с распределением
	var deleted logSet
	c.do(http.MethodDelete, base+"/"+file.ID, nil).expect(t, http.StatusOK, &deleted)
	if deleted.Kind != "fileDelete" || deleted.RevertsLogSetID == nil || *deleted.RevertsLogSetID != res.LogSetID ||
		deleted.YearID == nil || *deleted.YearID != yearID || len(deleted.Changes) != 4 {
		t.Fatalf("delete: %+v", deleted)
	}
	entityTypes := map[string]int{}
	for _, ch := range deleted.Changes {
		entityTypes[ch.EntityType]++
		if ch.EntityType == "fileImport" && (ch.Entity.ID != file.ID || ch.Entity.Name != name) {
			t.Errorf("file change: %+v", ch)
		}
	}
	if entityTypes["record"] != 3 || entityTypes["fileImport"] != 1 {
		t.Fatalf("delete changes: %v", entityTypes)
	}
	if records := liveRecords(t, c, yearID); len(records) != 0 {
		t.Fatalf("records after delete: %+v", records)
	}
	var all []record
	c.do(http.MethodGet, "/years/"+yearID+"/records?showDeleted=true", nil).expect(t, http.StatusOK, &all)
	for _, r := range all {
		if r.Discipline.Name == "Информатика" && !slices.Contains(r.Issues, "deletedRecordWithDistribution") {
			t.Errorf("deleted record keeps distribution: %+v", r)
		}
	}
	c.do(http.MethodDelete, base+"/"+file.ID, nil).expectError(t, http.StatusBadRequest, "codeBadRequest")
	c.do(http.MethodGet, base, nil).expect(t, http.StatusOK, &files)
	if len(files) != 0 {
		t.Fatalf("deleted file listed: %+v", files)
	}
	c.do(http.MethodGet, base+"?showDeleted=true", nil).expect(t, http.StatusOK, &files)
	if len(files) != 1 || files[0].DeletedAt == nil {
		t.Fatalf("showDeleted: %+v", files)
	}

	var restored logSet
	c.do(http.MethodPost, base+"/"+file.ID+"/restore", nil).expect(t, http.StatusOK, &restored)
	if restored.Kind != "fileRestore" || restored.RevertsLogSetID == nil || *restored.RevertsLogSetID != deleted.ID || len(restored.Changes) != 4 {
		t.Fatalf("restore: %+v", restored)
	}
	if records := liveRecords(t, c, yearID); len(records) != 3 {
		t.Fatalf("records after restore: %+v", records)
	}
	c.do(http.MethodPost, base+"/"+file.ID+"/restore", nil).expectError(t, http.StatusBadRequest, "codeBadRequest")

	var history []fileImportLogEntry
	c.do(http.MethodGet, base+"/"+file.ID+"/history", nil).expect(t, http.StatusOK, &history)
	kinds := []string{"import", "fileDelete", "fileRestore"}
	if len(history) != len(kinds) {
		t.Fatalf("history: %+v", history)
	}
	for i, e := range history {
		if e.LogSet.Kind != kinds[i] || e.EntityType != "fileImport" || e.Entity.ID != file.ID || e.Entity.Name != name {
			t.Errorf("entry %d: %+v", i, e)
		}
	}
	if history[0].Prev != nil || history[0].LogSet.ID != res.LogSetID || history[1].New.DeletedAt == nil || history[2].New.DeletedAt != nil {
		t.Errorf("history prev/new: %+v", history)
	}

	// файл ищется в своём году
	const unknownID = "01900000-0000-7000-8000-000000000000"
	for _, path := range []string{"/years/" + otherYear + "/import/" + file.ID, base + "/" + unknownID} {
		c.do(http.MethodGet, path, nil).expectError(t, http.StatusNotFound, "codeFileNotFound")
		c.do(http.MethodGet, path+"/download", nil).expectError(t, http.StatusNotFound, "codeFileNotFound")
		c.do(http.MethodGet, path+"/history", nil).expectError(t, http.StatusNotFound, "codeFileNotFound")
		c.do(http.MethodDelete, path, nil).expectError(t, http.StatusNotFound, "codeFileNotFound")
		c.do(http.MethodPost, path+"/restore", nil).expectError(t, http.StatusNotFound, "codeFileNotFound")
	}
	unknownYear := "/years/" + unknownID + "/import"
	c.upload(unknownYear, name, data, false).expectError(t, http.StatusNotFound, "codeUnknownYear")
	c.do(http.MethodGet, unknownYear, nil).expectError(t, http.StatusNotFound, "codeUnknownYear")
	c.do(http.MethodGet, unknownYear+"/"+file.ID, nil).expectError(t, http.StatusNotFound, "codeUnknownYear")
	c.do(http.MethodGet, unknownYear+"/"+file.ID+"/download", nil).expectError(t, http.StatusNotFound, "codeUnknownYear")
	c.do(http.MethodGet, unknownYear+"/"+file.ID+"/history", nil).expectError(t, http.StatusNotFound, "codeUnknownYear")
	c.do(http.MethodDelete, unknownYear+"/"+file.ID, nil).expectError(t, http.StatusNotFound, "codeUnknownYear")
	c.do(http.MethodPost, unknownYear+"/"+file.ID+"/restore", nil).expectError(t, http.StatusNotFound, "codeUnknownYear")
}

func TestImport_InvalidFile(t *testing.T) {
	c := newClient(t)
	base := "/years/" + createYear(t, c, 2024) + "/import"

	var e importError
	c.upload(base, "мусор.xlsm", []byte("not a workbook"), false).expect(t, http.StatusBadRequest, &e)
	if e.Code != "codeInvalidFileData" || e.Message == "" || len(e.Cells) != 0 {
		t.Fatalf("garbage: %+v", e)
	}

	book := chesstest.NewBook(t)
	book.Set(chesstest.Autumn, "E12", "Семинар")
	book.Set(chesstest.Spring, "F12", 1.5)
	c.upload(base, "ошибки.xlsm", book.Bytes(), false).expect(t, http.StatusBadRequest, &e)
	want := []importCellError{
		{chesstest.Autumn, "E12", "Семинар", "ErrUnexpectedRecordType"},
		{chesstest.Spring, "F12", "1.5", "ErrUnparsableNumber"},
	}
	if e.Code != "codeInvalidFileData" || !slices.Equal(e.Cells, want) {
		t.Fatalf("cell errors: %+v", e)
	}

	// файл больше 20 МиБ не разбирается
	c.upload(base, "большой.xlsm", make([]byte, 20<<20+1), false).expectError(t, http.StatusBadRequest, "codeBadRequest")

	var files []fileImport
	c.do(http.MethodGet, base+"?showDeleted=true", nil).expect(t, http.StatusOK, &files)
	if len(files) != 0 {
		t.Fatalf("files after failed imports: %+v", files)
	}
}

// TestImport_TeacherNotFound часы в колонке пользователя, который в системе не преподаватель: ошибка ячейки
func TestImport_TeacherNotFound(t *testing.T) {
	c := newClient(t)
	base := "/years/" + createYear(t, c, 2024) + "/import"
	department := createRef(t, c, "/departments", "ТЕСТ")
	createWith(t, c, "/users", map[string]any{"name": "Сидоров С. С.", "role": "dispatcher", "departmentId": department, "wage": nil})

	book := chesstest.NewBook(t)
	book.Row(chesstest.Autumn, 12, "R", 20)
	var e importError
	c.upload(base, "шахматка.xlsm", book.Bytes(), true).expect(t, http.StatusBadRequest, &e)
	want := []importCellError{{chesstest.Autumn, "R12", "20", "ErrTeacherNotFound"}}
	if e.Code != "codeInvalidFileData" || !slices.Equal(e.Cells, want) {
		t.Fatalf("teacher not found: %+v", e)
	}
	// без часов преподавателей пользователь с другой ролью не мешает
	c.upload(base, "шахматка.xlsm", book.Bytes(), false).expect(t, http.StatusCreated, nil)
}
