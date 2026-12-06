package httptransport_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/IlinovFedor/pstu-tl/internal/app"
	"github.com/IlinovFedor/pstu-tl/internal/storage"
	"github.com/IlinovFedor/pstu-tl/internal/testdb"
	httptransport "github.com/IlinovFedor/pstu-tl/internal/transport/http"
)

// Тесты ходят в API по HTTP на настоящей БД (testdb): проверяют маршруты, разбор запросов ogen,
// сборку ответов и коды ошибок

var pg *testdb.Postgres

func TestMain(m *testing.M) {
	os.Exit(runTests(m))
}

func runTests(m *testing.M) int {
	var err error
	pg, err = testdb.Start(context.Background())
	defer pg.Close()
	if err != nil {
		log.Print(err)
		return 1
	}
	slog.SetDefault(slog.New(slog.DiscardHandler))
	return m.Run()
}

type plainHasher struct{}

func (plainHasher) Hash(password string) (string, error) { return "hash:" + password, nil }

// client сервер API на чистой базе
type client struct {
	t   *testing.T
	srv *httptest.Server
}

func newClient(t *testing.T) *client {
	t.Helper()
	db, _ := pg.NewDB(t)
	files, err := storage.NewLocalFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h, err := httptransport.NewServer(app.NewServices(db, files, plainHasher{}))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &client{t: t, srv: srv}
}

// response ответ API
type response struct {
	status int
	header http.Header
	body   []byte
}

// apiError тело Error
type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// do запрос с кукой сессии. body - значение для JSON или []byte как есть
func (c *client) do(method, path string, body any) response {
	c.t.Helper()
	return c.request(method, path, body, true)
}

func (c *client) request(method, path string, body any, withSession bool) response {
	c.t.Helper()
	var r io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		r = bytes.NewReader(b)
	default:
		data, err := json.Marshal(b)
		if err != nil {
			c.t.Fatal(err)
		}
		r = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, c.srv.URL+httptransport.PathPrefix+path, r)
	if err != nil {
		c.t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if withSession {
		req.AddCookie(&http.Cookie{Name: "session", Value: "test"})
	}
	resp, err := c.srv.Client().Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return response{status: resp.StatusCode, header: resp.Header, body: data}
}

// expect проверяет статус и разбирает тело в out (если не nil)
func (r response) expect(t *testing.T, status int, out any) {
	t.Helper()
	if r.status != status {
		t.Fatalf("status %d, want %d: %s", r.status, status, r.body)
	}
	if out != nil {
		if err := json.Unmarshal(r.body, out); err != nil {
			t.Fatalf("decode %s: %v", r.body, err)
		}
	}
}

// expectError проверяет статус и код Error
func (r response) expectError(t *testing.T, status int, code string) {
	t.Helper()
	var e apiError
	r.expect(t, status, &e)
	if e.Code != code {
		t.Fatalf("code %q, want %q: %s", e.Code, code, r.body)
	}
}
