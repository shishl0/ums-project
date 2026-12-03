package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"golang.org/x/crypto/bcrypt"

	"projectums/internal/db"
	"projectums/web"
)

// The load test times the busiest addresses of the site with the amount of data a
// real faculty has: 400 courses with 2400 lessons, 3000 students with accounts,
// 18000 enrollments and a term of attendance marks. It is not part of the normal
// run, because it takes about a minute:
//
//	UMS_LOAD=1 UMS_TEST_DATABASE_URL=... go test -run TestLoadTimes -count=1 -v ./internal/api
//
// For every address it sends UMS_LOAD_N requests (30 by default) one after another
// and prints the median and the slowest time, the bytes that went over the wire
// (the client accepts gzip, as browsers do) and how many SQL statements the server
// sent for one request. Then it loads all front-end files twice, as a first and a
// repeated visit, and runs a mixed load with 8 browsers at once. Last come the
// addresses of the CSV files and a real import of 500 students.

// queryCounter counts the SQL statements of the server, which shows N+1 loops.
type queryCounter struct{ n atomic.Int64 }

func (q *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	q.n.Add(1)
	return ctx
}

func (q *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// loadData adds the made-up faculty to the demo data. Every number is fixed, so
// two runs measure the same data.
const loadData = `
INSERT INTO instructor (full_name, email, department)
SELECT 'Load Teacher ' || lpad(i::text, 3, '0'), 'load.teacher' || i || '@example.com',
       (ARRAY['Computer Science', 'Mathematics', 'Physics', 'Economics', 'Languages', 'History'])[1 + i % 6]
FROM generate_series(1, 60) i;

INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time, room, instructor_id)
SELECT 'LD' || (1000 + i), 'Load Course ' || i, 3, 60,
       (ARRAY['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'])[1 + i % 6],
       time '08:00' + (i % 8) * interval '1 hour',
       time '08:00' + (i % 8) * interval '1 hour' + interval '90 minutes',
       (100 + i % 150)::text,
       CASE WHEN i % 50 = 0 THEN 1 ELSE 5 + i % 60 END
FROM generate_series(0, 399) i;

INSERT INTO course_lesson (course_code, kind, day_of_week, start_time, end_time, room, instructor_id, seats_taken, seats_total)
SELECT 'LD' || (1000 + i), (ARRAY['Lecture', 'Practice', 'Lab'])[1 + k % 3],
       (ARRAY['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'])[1 + (i + k) % 6],
       time '08:00' + ((i * 3 + k) % 10) * interval '1 hour',
       time '08:00' + ((i * 3 + k) % 10) * interval '1 hour' + interval '50 minutes',
       (100 + (i * 7 + k * 13) % 150)::text,
       CASE WHEN i % 50 = 0 THEN 1 ELSE 5 + i % 60 END, 20, 30
FROM generate_series(0, 399) i, generate_series(0, 5) k;

INSERT INTO prerequisite (course_code, required_course_code)
SELECT 'LD' || (1000 + i), 'LD' || (999 + i) FROM generate_series(1, 399) i WHERE i % 10 = 5;

INSERT INTO student (student_id, full_name, email, admission_year)
SELECT '27B' || lpad(i::text, 6, '0'), 'Load Student ' || i, 'load.student' || i || '@example.com', 2027
FROM generate_series(1, 3000) i;

INSERT INTO user_account (login, password_hash, role, student_id, is_demo)
SELECT '27B' || lpad(i::text, 6, '0'), (SELECT password_hash FROM user_account WHERE login = '25B000101'),
       'student', '27B' || lpad(i::text, 6, '0'), FALSE
FROM generate_series(1, 3000) i;

INSERT INTO enrollment (student_id, course_code, attempt, enroll_date, status)
SELECT '27B' || lpad(i::text, 6, '0'), 'LD' || (1000 + (i * 7 + k * 53) % 400), 1,
       CASE WHEN k = 5 THEN date '2026-01-20' ELSE date '2026-08-25' END,
       CASE WHEN k = 5 THEN 'Completed' ELSE 'Confirmed' END
FROM generate_series(1, 3000) i, generate_series(0, 5) k;

INSERT INTO grade (enrollment_id, score)
SELECT e.enrollment_id, 50 + (e.enrollment_id * 13) % 50
FROM enrollment e WHERE e.student_id LIKE '27B%' AND (e.status = 'Completed' OR e.enrollment_id % 3 = 0);

INSERT INTO attendance (enrollment_id, class_date, present)
SELECT e.enrollment_id, date '2026-09-07' + 7 * w, (e.enrollment_id::bigint * 2654435761 + w * 40503) % 1000 >= 50
FROM enrollment e, generate_series(0, 7) w
WHERE e.student_id LIKE '27B%' AND e.status = 'Confirmed';

INSERT INTO news (title, body, category, author, created_at)
SELECT 'Load news ' || i, repeat('News text for the load test. ', 8),
       (ARRAY['General', 'Registration', 'Exams', 'Cancellation', 'Holiday'])[1 + i % 5],
       'Registrar Staff', timestamptz '2026-09-01 09:00+05' + i * interval '3 hours'
FROM generate_series(1, 300) i;
`

// loadCall is one address of the test.
type loadCall struct {
	name, login, method, path, body string
	want                            int // the expected status
}

// loadCalls are the addresses behind the busiest pages. A refused enrollment and a
// time change that only warns change nothing, so they can be repeated.
var loadCalls = []loadCall{
	{"Course catalog", studentOne, "GET", "/api/courses", "", 200},
	{"Student: my schedule", studentOne, "GET", "/api/students/" + studentOne + "/enrollments", "", 200},
	{"Student: grades and attendance", studentOne, "GET", "/api/students/" + studentOne + "/records", "", 200},
	{"Student: transcript", studentOne, "GET", "/api/students/" + studentOne + "/transcript", "", 200},
	{"News", studentOne, "GET", "/api/news", "", 200},
	{"Enrollment refused, with alternatives", studentOne, "POST", "/api/enrollments",
		`{"student_id":"` + studentOne + `","course_code":"CS150"}`, 409},
	{"Instructor: my courses", instructorA, "GET", "/api/instructors/1/courses", "", 200},
	{"Instructor: roster", instructorA, "GET", "/api/courses/LD1000/roster", "", 200},
	{"Instructor: attendance sheet", instructorA, "GET", "/api/courses/LD1000/attendance?date=2026-11-02", "", 200},
	{"Free rooms", instructorA, "GET", "/api/rooms/free?day=Mon&start=10:00&end=12:00", "", 200},
	{"Instructor's week", registrar, "GET", "/api/instructors/1/schedule", "", 200},
	{"Search", registrar, "GET", "/api/search?q=load", "", 200},
	{"Enrollments of one course", registrar, "GET", "/api/enrollments?student=&course=LD1000", "", 200},
	{"All enrollments", registrar, "GET", "/api/enrollments?student=&course=", "", 200},
	{"Free seats report", registrar, "GET", "/api/reports/free-seats", "", 200},
	{"Attendance report", registrar, "GET", "/api/reports/attendance", "", 200},
	{"Time change that warns", registrar, "PUT", "/api/courses/LD1000/time",
		`{"day_of_week":"Tue","start_time":"08:00","end_time":"20:00","confirm_conflicts":false}`, 200},
	{"Admin: students", registrar, "GET", "/api/admin/students", "", 200},
	{"Admin: instructors", registrar, "GET", "/api/admin/instructors", "", 200},
}

// newCalls are the addresses this work added: the CSV files and a check of an
// import of 500 students. They are timed after the table above and are not part of
// the mixed load, so that the numbers of the old addresses stay comparable.
var newCalls = []loadCall{
	{"Export: course catalog", studentOne, "GET", "/api/export/courses", "", 200},
	{"Export: all enrollments", registrar, "GET", "/api/export/enrollments?student=&course=", "", 200},
	{"Export: free seats", registrar, "GET", "/api/export/free-seats", "", 200},
	{"Export: attendance risk", registrar, "GET", "/api/export/attendance-risk", "", 200},
	{"Export: roster", instructorA, "GET", "/api/export/courses/LD1000/roster", "", 200},
	{"Export: transcript", studentOne, "GET", "/api/export/students/" + studentOne + "/transcript", "", 200},
	{"Import check, 500 students", registrar, "POST", "/api/admin/import/students", importFileOf(500), 200},
}

// importFileOf is the request body of an import of n made-up students.
func importFileOf(n int) string {
	var text strings.Builder
	text.WriteString("student_id;full_name;email;password\n")
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&text, "28B%06d;Import Student %d;import%d@example.com;password-%d\n", i, i, i, i)
	}
	body, _ := json.Marshal(map[string]any{"csv": text.String(), "dry_run": true})
	return string(body)
}

// loadBrowser is a signed-in browser that accepts gzip and counts the bytes it gets.
type loadBrowser struct {
	t    *testing.T
	base string
	http *http.Client
}

func newLoadBrowser(t *testing.T, base, login string) *loadBrowser {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	// DisableCompression: the client does not unpack gzip itself, so the bytes
	// counted are the bytes that went over the wire.
	transport := &http.Transport{DisableCompression: true, MaxIdleConnsPerHost: 4}
	b := &loadBrowser{t: t, base: base, http: &http.Client{Jar: jar, Transport: transport}}
	body := fmt.Sprintf(`{"login":%q,"password":%q}`, login, db.DemoPassword)
	if status, _, _ := b.send("POST", "/api/login", body, nil); status != 200 {
		t.Fatalf("login %s: %d", login, status)
	}
	return b
}

// send makes one request and returns the status, the bytes of the body and the headers.
func (b *loadBrowser) send(method, path, body string, headers map[string]string) (int, int64, http.Header) {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request, err := http.NewRequest(method, b.base+path, reader)
	if err != nil {
		b.t.Fatal(err)
	}
	request.Header.Set("Accept-Encoding", "gzip")
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := b.http.Do(request)
	if err != nil {
		b.t.Fatal(err)
	}
	defer response.Body.Close()
	size, err := io.Copy(io.Discard, response.Body)
	if err != nil {
		b.t.Fatal(err)
	}
	return response.StatusCode, size, response.Header
}

// loadResult is one line of the printed table.
type loadResult struct {
	name            string
	median, slowest time.Duration
	bytes           int64
	queries         int64
}

func millis(d time.Duration) string {
	return strconv.FormatFloat(float64(d.Microseconds())/1000, 'f', 2, 64)
}

func TestLoadTimes(t *testing.T) {
	if os.Getenv("UMS_LOAD") == "" {
		t.Skip("the load test runs only with UMS_LOAD=1")
	}
	rounds := 30
	if n, err := strconv.Atoi(os.Getenv("UMS_LOAD_N")); err == nil && n > 0 {
		rounds = n
	}

	s := newSiteWith(t, Options{Demo: true, Web: web.Files})
	started := time.Now()
	s.sql(loadData)
	s.sql(`ANALYZE`)
	t.Logf("load data added in %s: %d courses, %d lessons, %d students, %d enrollments, %d attendance marks",
		time.Since(started).Round(time.Millisecond), s.number(`SELECT COUNT(*) FROM course`),
		s.number(`SELECT COUNT(*) FROM course_lesson`), s.number(`SELECT COUNT(*) FROM student`),
		s.number(`SELECT COUNT(*) FROM enrollment`), s.number(`SELECT COUNT(*) FROM attendance`))

	// A second server on a pool that counts the SQL statements. The data and the
	// sessions are the same, because both use the test database.
	config, err := pgxpool.ParseConfig(s.pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	counter := &queryCounter{}
	config.ConnConfig.Tracer = counter
	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	server := New(pool, Options{Demo: true, Web: web.Files, PasswordCost: s.server.opts.PasswordCost, Now: s.server.opts.Now})
	running := httptest.NewServer(server.Handler())
	t.Cleanup(running.Close)

	browsers := map[string]*loadBrowser{}
	browserOf := func(login string) *loadBrowser {
		if browsers[login] == nil {
			browsers[login] = newLoadBrowser(t, running.URL, login)
		}
		return browsers[login]
	}

	results := []loadResult{}
	for _, call := range append(slices.Clone(loadCalls), newCalls...) {
		browser := browserOf(call.login)
		for range 3 { // warm up: connections, prepared statements, caches
			if status, _, _ := browser.send(call.method, call.path, call.body, nil); status != call.want {
				t.Fatalf("%s: status %d, want %d", call.name, status, call.want)
			}
		}
		times := make([]time.Duration, rounds)
		var size int64
		before := counter.n.Load()
		for i := range times {
			start := time.Now()
			status, bytes, _ := browser.send(call.method, call.path, call.body, nil)
			times[i] = time.Since(start)
			if status != call.want {
				t.Fatalf("%s: status %d, want %d", call.name, status, call.want)
			}
			size = bytes
		}
		queries := (counter.n.Load() - before) / int64(rounds)
		slices.Sort(times)
		results = append(results, loadResult{call.name, times[len(times)/2], times[len(times)-1], size, queries})
	}

	// The front-end files: a first visit, then a repeated one that sends back the
	// ETag the first visit got, as a browser does.
	files := []string{}
	err = fs.WalkDir(web.Files, ".", func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			files = append(files, "/"+strings.TrimSuffix(path, "index.html"))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	visitor := browserOf(studentOne)
	// visit loads every file once per round. It sends the ETags in send, keeps the
	// ETags it gets in keep, and returns the median round.
	visit := func(send, keep map[string]string) (time.Duration, int64, int) {
		type round struct {
			took        time.Duration
			bytes       int64
			notModified int
		}
		runs := make([]round, rounds)
		for i := range runs {
			for _, file := range files {
				headers := map[string]string{}
				if tag := send[file]; tag != "" {
					headers["If-None-Match"] = tag
				}
				start := time.Now()
				status, size, header := visitor.send("GET", file, "", headers)
				runs[i].took += time.Since(start)
				runs[i].bytes += size
				switch {
				case status == http.StatusNotModified:
					runs[i].notModified++
				case status != http.StatusOK:
					t.Fatalf("%s: %d", file, status)
				}
				if keep != nil && header.Get("ETag") != "" {
					keep[file] = header.Get("ETag")
				}
			}
		}
		slices.SortFunc(runs, func(a, b round) int { return int(a.took - b.took) })
		middle := runs[len(runs)/2]
		return middle.took, middle.bytes, middle.notModified
	}
	tags := map[string]string{}
	firstTime, firstBytes, _ := visit(nil, tags)
	againTime, againBytes, notModified := visit(tags, nil)

	// Mixed load: 8 browsers at once, each going round the GET addresses above.
	gets := []loadCall{}
	for _, call := range loadCalls {
		if call.method == "GET" && call.name != "All enrollments" {
			gets = append(gets, call)
		}
	}
	mixed := []*loadBrowser{}
	for i := range 8 {
		mixed = append(mixed, newLoadBrowser(t, running.URL, []string{studentOne, instructorA, registrar}[i%3]))
	}
	var done atomic.Int64
	var wait sync.WaitGroup
	stop := time.Now().Add(3 * time.Second)
	for i, browser := range mixed {
		wait.Add(1)
		go func() {
			defer wait.Done()
			role := []string{studentOne, instructorA, registrar}[i%3]
			for n := 0; time.Now().Before(stop); n++ {
				call := gets[n%len(gets)]
				if call.login != role {
					continue
				}
				if status, _, _ := browser.send(call.method, call.path, call.body, nil); status == call.want {
					done.Add(1)
				}
			}
		}()
	}
	wait.Wait()

	var table strings.Builder
	fmt.Fprintf(&table, "\n%d requests per address, one after another; median and slowest in ms\n\n", rounds)
	fmt.Fprintf(&table, "| Address | Median, ms | Slowest, ms | Body bytes | SQL statements |\n|---|---|---|---|---|\n")
	for _, r := range results {
		fmt.Fprintf(&table, "| %s | %s | %s | %d | %d |\n", r.name, millis(r.median), millis(r.slowest), r.bytes, r.queries)
	}
	fmt.Fprintf(&table, "\nFront-end, %d files: first visit %s ms, %d bytes; repeated visit %s ms, %d bytes, %d answered 304 Not Modified\n",
		len(files), millis(firstTime), firstBytes, millis(againTime), againBytes, notModified)
	fmt.Fprintf(&table, "Mixed load, 8 browsers for 3 s: %.0f requests per second\n", float64(done.Load())/3)
	t.Log(table.String())

	// A real import of 500 students with the cost of bcrypt that the server uses.
	// It changes the data, so it runs last and once.
	real := New(pool, Options{Demo: true, PasswordCost: bcrypt.DefaultCost, Now: s.server.opts.Now})
	realServer := httptest.NewServer(real.Handler())
	t.Cleanup(realServer.Close)
	office := newLoadBrowser(t, realServer.URL, registrar)
	body := strings.Replace(importFileOf(500), `"dry_run":true`, `"dry_run":false`, 1)
	start := time.Now()
	if status, _, _ := office.send("POST", "/api/admin/import/students", body, nil); status != 200 {
		t.Fatalf("import: %d", status)
	}
	took := time.Since(start)
	hashes := make([]time.Duration, 5)
	for i := range hashes {
		start := time.Now()
		if _, err := bcrypt.GenerateFromPassword([]byte("password-1"), bcrypt.DefaultCost); err != nil {
			t.Fatal(err)
		}
		hashes[i] = time.Since(start)
	}
	slices.Sort(hashes)
	t.Logf("Import of 500 students, bcrypt cost %d, %d processors: %s; one hash alone takes %s (median of 5)",
		bcrypt.DefaultCost, runtime.NumCPU(), took.Round(time.Millisecond), hashes[2].Round(time.Millisecond))
	if n := s.number(`SELECT COUNT(*) FROM student WHERE student_id LIKE '28B%'`); n != 500 {
		t.Errorf("%d students were imported", n)
	}
}
