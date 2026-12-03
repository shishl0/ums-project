package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"projectums/internal/db"
)

const (
	studentOne   = "25B000101"
	studentTwo   = "25B000102"
	studentThree = "24B000105"
	studentFour  = "25B000103"
	registrar    = "registrar@example.com"
	instructorA  = "instr.a@example.com"
	instructorB  = "instr.b@example.com"
	instructorD  = "instr.d@example.com"
)

// testNow is a fixed day in the middle of the term, so tests do not depend on the clock.
var testNow = time.Date(2026, 11, 6, 11, 0, 0, 0, almaty)

var (
	sharedPool *pgxpool.Pool
	poolOnce   sync.Once
)

// testPool opens the test database once. Tests use a separate database from the
// site. Without a database they are skipped: start it with `docker compose up -d db`.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	poolOnce.Do(func() {
		url := os.Getenv("UMS_TEST_DATABASE_URL")
		if url == "" {
			url = "postgres://ums:ums@127.0.0.1:5435/project_ums_test?sslmode=disable"
		}
		pool, err := pgxpool.New(context.Background(), url)
		if err == nil && pool.Ping(context.Background()) == nil {
			sharedPool = pool
		}
	})
	if sharedPool == nil {
		t.Skip("no test database; start it with: docker compose up -d db")
	}
	return sharedPool
}

// site is a running server with fresh demo data.
type site struct {
	t      *testing.T
	pool   *pgxpool.Pool
	server *Server
	url    string
}

// freshPool is the test database with the demo data and nobody signed in: the
// reset keeps sessions (the demo is shared), a test must not get those of the
// test before it.
func freshPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := testPool(t)
	if err := db.Reset(context.Background(), pool, bcrypt.MinCost); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(context.Background(), `DELETE FROM session; DELETE FROM ended_session`); err != nil {
		t.Fatal(err)
	}
	return pool
}

func newSiteWith(t *testing.T, options Options) *site {
	t.Helper()
	pool := freshPool(t)
	options.PasswordCost = bcrypt.MinCost
	options.Now = func() time.Time { return testNow }
	server := New(pool, options)
	running := httptest.NewServer(server.Handler())
	t.Cleanup(running.Close)
	return &site{t: t, pool: pool, server: server, url: running.URL}
}

func newSite(t *testing.T) *site {
	return newSiteWith(t, Options{Demo: true})
}

// client is one browser: it keeps its own session cookie. lang is the language its
// page asks for in X-Language; "" sends no header, as curl does.
type client struct {
	t    *testing.T
	site *site
	http *http.Client
	lang string
}

// speaking is the same browser with its page in another language.
func (c *client) speaking(lang string) *client {
	other := *c
	other.lang = lang
	return &other
}

func (s *site) browser() *client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		s.t.Fatal(err)
	}
	return &client{t: s.t, site: s, http: &http.Client{Jar: jar}}
}

// as is a new browser signed in with the demo password.
func (s *site) as(login string) *client {
	s.t.Helper()
	browser := s.browser()
	browser.login(login)
	return browser
}

func (c *client) login(login string) {
	c.t.Helper()
	c.post("/api/login", map[string]any{"login": login, "password": db.DemoPassword}).ok()
}

// reply is the server's answer.
type reply struct {
	t      *testing.T
	status int
	body   []byte
}

func (c *client) do(method, path string, body any) reply {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, c.site.url+path, reader)
	if err != nil {
		c.t.Fatal(err)
	}
	if c.lang != "" {
		request.Header.Set("X-Language", c.lang)
	}
	response, err := c.http.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return reply{t: c.t, status: response.StatusCode, body: data}
}

func (c *client) get(path string) reply { c.t.Helper(); return c.do(http.MethodGet, path, nil) }
func (c *client) post(path string, body any) reply {
	c.t.Helper()
	return c.do(http.MethodPost, path, body)
}
func (c *client) put(path string, body any) reply {
	c.t.Helper()
	return c.do(http.MethodPut, path, body)
}
func (c *client) delete(path string) reply { c.t.Helper(); return c.do(http.MethodDelete, path, nil) }
func (c *client) enroll(studentID, courseCode string) reply {
	c.t.Helper()
	return c.post("/api/enrollments", map[string]any{"student_id": studentID, "course_code": courseCode})
}

// ok fails the test unless the server accepted the call.
func (r reply) ok() reply {
	r.t.Helper()
	if r.status >= 300 {
		r.t.Fatalf("expected success, got %d: %s", r.status, r.body)
	}
	return r
}

// rejected fails the test unless the server refused with a message containing text.
func (r reply) rejected(text string) reply {
	r.t.Helper()
	if r.status < 400 {
		r.t.Fatalf("expected a rejection containing %q, but it succeeded: %s", text, r.body)
	}
	if message := r.message(); !strings.Contains(message, text) {
		r.t.Fatalf("wrong message: %q does not contain %q", message, text)
	}
	return r
}

func (r reply) message() string {
	var answer struct {
		Message string `json:"message"`
	}
	json.Unmarshal(r.body, &answer)
	return answer.Message
}

// decodeBody reads a JSON answer that was sent without the client helpers.
func decodeBody(response *http.Response, into any) error {
	return json.NewDecoder(response.Body).Decode(into)
}

// decode turns the answer into a Go value.
func decode[T any](r reply) T {
	r.t.Helper()
	var value T
	if err := json.Unmarshal(r.body, &value); err != nil {
		r.t.Fatalf("bad JSON %s: %v", r.body, err)
	}
	return value
}

// sql runs a statement directly in the test database.
func (s *site) sql(statement string, args ...any) {
	s.t.Helper()
	if _, err := s.pool.Exec(context.Background(), statement, args...); err != nil {
		s.t.Fatalf("%s: %v", statement, err)
	}
}

// number reads one number from the test database.
func (s *site) number(query string, args ...any) int {
	s.t.Helper()
	var value int
	if err := s.pool.QueryRow(context.Background(), query, args...).Scan(&value); err != nil {
		s.t.Fatalf("%s: %v", query, err)
	}
	return value
}

// tables is a fingerprint of the data that enrollment changes, to prove that a
// refused action changed nothing.
func (s *site) tables() string {
	s.t.Helper()
	var text string
	err := s.pool.QueryRow(context.Background(), `
		SELECT COALESCE(string_agg(e::text, ';' ORDER BY enrollment_id), '') FROM enrollment e`).Scan(&text)
	if err != nil {
		s.t.Fatal(err)
	}
	return text
}

func courseOf(t *testing.T, courses []Course, code string) Course {
	t.Helper()
	for _, course := range courses {
		if course.CourseCode == code {
			return course
		}
	}
	t.Fatalf("course %s is not in the list", code)
	return Course{}
}
