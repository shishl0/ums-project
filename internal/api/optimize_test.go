package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"projectums/web"
)

// Tests for the optimization: answers are compressed with gzip, front-end files
// have ETags and answer 304, and the queries that replaced N+1 loops give exactly
// what the loops gave.

// raw sends a request through a client that does not unpack gzip itself, so the
// test sees the bytes and headers that went over the wire.
func (c *client) raw(method, path string, headers map[string]string) (*http.Response, []byte) {
	c.t.Helper()
	request, err := http.NewRequest(method, c.site.url+path, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	rawClient := &http.Client{Jar: c.http.Jar, Transport: &http.Transport{DisableCompression: true}}
	response, err := rawClient.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return response, body
}

func gunzip(t *testing.T, data []byte) []byte {
	t.Helper()
	reader, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("not gzip: %v", err)
	}
	plain, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return plain
}

// ---------- gzip ----------

func TestLargeAnswersAreCompressed(t *testing.T) {
	office := newSite(t).as(registrar)
	plainAnswer, plain := office.raw("GET", "/api/courses", map[string]string{"Accept-Encoding": "identity"})
	if plainAnswer.Header.Get("Content-Encoding") != "" || len(plain) < gzipThreshold {
		t.Fatalf("the course list is %d bytes, sent as %q", len(plain), plainAnswer.Header.Get("Content-Encoding"))
	}
	packedAnswer, packed := office.raw("GET", "/api/courses", map[string]string{"Accept-Encoding": "gzip, deflate, br"})
	// An answer of the API depends on the page's language too (names.go).
	if packedAnswer.Header.Get("Content-Encoding") != "gzip" ||
		!slices.Equal(packedAnswer.Header.Values("Vary"), []string{"X-Language", "Accept-Encoding"}) {
		t.Fatalf("%v", packedAnswer.Header)
	}
	if packedAnswer.Header.Get("Content-Type") != "application/json; charset=utf-8" {
		t.Errorf("the type stays: %v", packedAnswer.Header)
	}
	if !bytes.Equal(gunzip(t, packed), plain) || len(packed) >= len(plain)/2 {
		t.Errorf("%d bytes packed to %d", len(plain), len(packed))
	}
}

func TestSmallAnswersAndOtherClientsAreNotCompressed(t *testing.T) {
	office := newSite(t).as(registrar)
	for _, check := range []struct{ path, acceptEncoding string }{
		{"/api/me", "gzip"},             // shorter than the threshold
		{"/api/courses", ""},            // the client does not accept gzip
		{"/api/courses", "gzip;q=0, *"}, // the client refuses gzip
		{"/api/nothing-here", "gzip"},   // a short error message
	} {
		answer, body := office.raw("GET", check.path, map[string]string{"Accept-Encoding": check.acceptEncoding})
		if answer.Header.Get("Content-Encoding") != "" || !looksLikeJSON(body) {
			t.Errorf("%s with %q: %v %q", check.path, check.acceptEncoding, answer.Header, body)
		}
	}
	if answer, _ := office.raw("HEAD", "/api/courses", map[string]string{"Accept-Encoding": "gzip"}); answer.Header.Get("Content-Encoding") != "" {
		t.Errorf("HEAD has no body to compress: %v", answer.Header)
	}
}

func looksLikeJSON(body []byte) bool { return len(body) > 0 && (body[0] == '{' || body[0] == '[') }

func TestAcceptEncodingIsReadWithQValues(t *testing.T) {
	for header, want := range map[string]bool{
		"gzip": true, "GZIP": true, "deflate, gzip;q=0.5": true, "*": true, "br;q=1, *;q=0.1": true,
		"": false, "identity": false, "gzip;q=0": false, "gzip;q=0, *": false, "*;q=0": false, "deflate, br": false,
	} {
		if got := acceptsGzip(header); got != want {
			t.Errorf("%q: %v, want %v", header, got, want)
		}
	}
}

// A CSV download is compressed on the way and arrives byte for byte, with its
// name and its byte order mark.
func TestCompressedCSVDownloadStaysTheSame(t *testing.T) {
	s := newSite(t)
	s.sql(`INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time, room)
	       SELECT 'GZ' || (100 + i), 'Курс для сжатия ' || i, 3, 30, 'Sat', '09:00', '10:00', '100'
	       FROM generate_series(1, 40) i`)
	office := s.as(registrar)
	plainAnswer, plain := office.raw("GET", "/api/export/courses", map[string]string{"X-Language": "kk"})
	packedAnswer, packed := office.raw("GET", "/api/export/courses", map[string]string{"X-Language": "kk", "Accept-Encoding": "gzip"})
	if plainAnswer.Header.Get("Content-Encoding") != "" || packedAnswer.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("%v / %v", plainAnswer.Header, packedAnswer.Header)
	}
	if plainAnswer.Header.Get("Content-Length") != itoa(len(plain)) || packedAnswer.Header.Get("Content-Length") == itoa(len(plain)) {
		t.Errorf("the length of the plain file must not be sent with the packed one: %v", packedAnswer.Header)
	}
	for _, name := range []string{"Content-Type", "Content-Disposition"} {
		if packedAnswer.Header.Get(name) != plainAnswer.Header.Get(name) {
			t.Errorf("%s: %q, then %q", name, plainAnswer.Header.Get(name), packedAnswer.Header.Get(name))
		}
	}
	unpacked := gunzip(t, packed)
	if !bytes.Equal(unpacked, plain) || !bytes.HasPrefix(unpacked, []byte(byteOrderMark)) {
		t.Errorf("the file changed on the way")
	}
	// The normal Go client unpacks it by itself, as browsers do.
	rows := office.file("/api/export/courses", "kk").rows()
	if len(rows) != 49 || rowOf(t, rows, "GZ140")[1] != "Курс для сжатия 40" {
		t.Errorf("%d rows", len(rows))
	}
}

// ---------- The front-end files: ETag and 304 ----------

func tagOf(data string) string {
	sum := sha256.Sum256([]byte(data))
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

func TestFrontEndFilesHaveETagsAndAnswer304(t *testing.T) {
	big := strings.Repeat("console.log('UMS');\n", 100) // longer than the threshold
	files := fstest.MapFS{
		"index.html":  {Data: []byte("<h1>UMS</h1>")},
		"js/app.js":   {Data: []byte(big)},
		"css/app.css": {Data: []byte("body { margin: 0; }")},
	}
	s := newSiteWith(t, Options{Web: files})
	browser := s.browser()

	first, body := browser.raw("GET", "/", nil)
	if first.StatusCode != 200 || string(body) != "<h1>UMS</h1>" || first.Header.Get("ETag") != tagOf("<h1>UMS</h1>") ||
		first.Header.Get("Cache-Control") != "no-cache" || first.Header.Get("Content-Type") != "text/html; charset=utf-8" {
		t.Fatalf("%d %v %q", first.StatusCode, first.Header, body)
	}
	again, body := browser.raw("GET", "/", map[string]string{"If-None-Match": first.Header.Get("ETag")})
	if again.StatusCode != http.StatusNotModified || len(body) != 0 || again.Header.Get("ETag") != first.Header.Get("ETag") ||
		again.Header.Get("Content-Type") != "" || again.Header.Get("Cache-Control") != "no-cache" {
		t.Errorf("%d %v %q", again.StatusCode, again.Header, body)
	}
	for _, ifNoneMatch := range []string{"W/" + tagOf("<h1>UMS</h1>"), "*", `"other", ` + tagOf("<h1>UMS</h1>")} {
		if answer, _ := browser.raw("GET", "/index.html", map[string]string{"If-None-Match": ifNoneMatch}); answer.StatusCode != 304 {
			t.Errorf("%q: %d", ifNoneMatch, answer.StatusCode)
		}
	}
	if answer, _ := browser.raw("GET", "/", map[string]string{"If-None-Match": `"old"`}); answer.StatusCode != 200 {
		t.Errorf("a changed file is sent again: %d", answer.StatusCode)
	}

	css, _ := browser.raw("GET", "/css/app.css", map[string]string{"Accept-Encoding": "gzip"})
	if css.Header.Get("Content-Type") != "text/css; charset=utf-8" || css.Header.Get("Content-Encoding") != "" {
		t.Errorf("a small file is sent as it is: %v", css.Header)
	}

	// A big text file is packed once at start; each form has its own ETag.
	packed, packedBody := browser.raw("GET", "/js/app.js", map[string]string{"Accept-Encoding": "gzip"})
	plain, plainBody := browser.raw("GET", "/js/app.js", nil)
	if packed.Header.Get("Content-Encoding") != "gzip" || string(gunzip(t, packedBody)) != big ||
		packed.Header.Get("Content-Type") != "text/javascript; charset=utf-8" || packed.Header.Get("Vary") != "Accept-Encoding" {
		t.Errorf("%v", packed.Header)
	}
	if plain.Header.Get("Content-Encoding") != "" || string(plainBody) != big || plain.Header.Get("ETag") != tagOf(big) {
		t.Errorf("%v", plain.Header)
	}
	if packed.Header.Get("ETag") == plain.Header.Get("ETag") || packed.Header.Get("Content-Length") != itoa(len(packedBody)) {
		t.Errorf("packed %v, plain %v", packed.Header, plain.Header)
	}
	notModified, body := browser.raw("GET", "/js/app.js", map[string]string{"Accept-Encoding": "gzip", "If-None-Match": packed.Header.Get("ETag")})
	if notModified.StatusCode != 304 || len(body) != 0 || notModified.Header.Get("Content-Encoding") != "" ||
		notModified.Header.Get("Vary") != "Accept-Encoding" {
		t.Errorf("%d %v", notModified.StatusCode, notModified.Header)
	}

	for path, status := range map[string]int{"/missing.js": 404, "/js/": 404, "/js/../index.html": 200, "/js/app.js?v=2": 200} {
		if answer, _ := browser.raw("GET", path, nil); answer.StatusCode != status {
			t.Errorf("%s: %d, want %d", path, answer.StatusCode, status)
		}
	}
	if answer, _ := browser.raw("DELETE", "/index.html", nil); answer.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("%d", answer.StatusCode)
	}
}

// The real front-end: every file has its type, and a reload costs nothing.
func TestRealFrontEndIsServedWithTypesAndETags(t *testing.T) {
	browser := newSiteWith(t, Options{Web: web.Files}).browser()
	for path, contentType := range map[string]string{
		"/":               "text/html; charset=utf-8",
		"/css/styles.css": "text/css; charset=utf-8",
		"/css/files.css":  "text/css; charset=utf-8",
		"/js/app.js":      "text/javascript; charset=utf-8",
		"/js/files.js":    "text/javascript; charset=utf-8",
	} {
		first, _ := browser.raw("GET", path, map[string]string{"Accept-Encoding": "gzip"})
		if first.StatusCode != 200 || first.Header.Get("Content-Type") != contentType || first.Header.Get("ETag") == "" {
			t.Errorf("%s: %d %v", path, first.StatusCode, first.Header)
			continue
		}
		again, body := browser.raw("GET", path, map[string]string{"Accept-Encoding": "gzip", "If-None-Match": first.Header.Get("ETag")})
		if again.StatusCode != 304 || len(body) != 0 {
			t.Errorf("%s: %d", path, again.StatusCode)
		}
	}
	// The security headers stay on every answer, also on 304.
	answer, _ := browser.raw("GET", "/", map[string]string{"If-None-Match": "*"})
	if answer.Header.Get("X-Content-Type-Options") != "nosniff" || answer.Header.Get("Content-Security-Policy") == "" {
		t.Errorf("%v", answer.Header)
	}
}

// ---------- The queries that replaced N+1 loops ----------

// naiveAlternatives is findAlternatives as it was: three checks per course, each
// a query. The new one reads the student's data once and must give the same list.
func naiveAlternatives(ctx context.Context, q querier, studentID, rejected string) ([]string, error) {
	courses, err := allCourses(ctx, q)
	if err != nil {
		return nil, err
	}
	department := courseDepartment(rejected)
	slices.SortStableFunc(courses, func(a, b Course) int {
		return boolOrder(courseDepartment(b.CourseCode) == department) - boolOrder(courseDepartment(a.CourseCode) == department)
	})
	codes := []string{}
	for _, course := range courses {
		if len(codes) == alternativesLimit {
			break
		}
		if course.CourseCode == rejected || checkFreeSeats(course) != "" {
			continue
		}
		timeProblem, err := checkTimeConflict(ctx, q, studentID, course)
		if err != nil {
			return nil, err
		}
		prerequisiteProblem, err := checkPrerequisites(ctx, q, studentID, course.CourseCode)
		if err != nil {
			return nil, err
		}
		duplicateProblem, err := checkNoDuplicate(ctx, q, studentID, course.CourseCode)
		if err != nil {
			return nil, err
		}
		if timeProblem == "" && prerequisiteProblem == "" && duplicateProblem == "" {
			codes = append(codes, course.CourseCode)
		}
	}
	return codes, nil
}

func TestAlternativesAreTheSameAsCheckingEachCourse(t *testing.T) {
	s := newSite(t)
	loadFolder(t, s, wspFolder(t))
	// More cases: a full course, a course that needs a passed one, a cancelled
	// enrollment and a retake.
	s.sql(`UPDATE course SET seats_total = 1 WHERE course_code = 'PH110'`)
	s.sql(`INSERT INTO prerequisite VALUES ('EN101', 'CS110')`)
	s.sql(`UPDATE enrollment SET status = 'Rejected' WHERE enrollment_id = 5`)
	ctx := context.Background()
	courses, err := allCourses(ctx, s.pool)
	if err != nil {
		t.Fatal(err)
	}
	compared := 0
	for _, student := range []string{studentOne, studentTwo, studentThree, studentFour, realStudent} {
		for _, rejected := range courses {
			fast, err := findAlternatives(ctx, s.pool, student, rejected.CourseCode)
			if err != nil {
				t.Fatal(err)
			}
			codes := []string{}
			for _, course := range fast {
				codes = append(codes, course.CourseCode)
			}
			slow, err := naiveAlternatives(ctx, s.pool, student, rejected.CourseCode)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(codes, slow) {
				t.Errorf("%s instead of %s: %v, before %v", student, rejected.CourseCode, codes, slow)
			}
			compared++
		}
	}
	if compared < 40 {
		t.Errorf("only %d cases", compared)
	}
}

// naiveStudentConflicts is findStudentConflicts as it was: a query per student.
func naiveStudentConflicts(ctx context.Context, q querier, courseCode string, slot Slot) ([]string, error) {
	type student struct {
		StudentID string
		FullName  string
	}
	students, err := queryAll[student](ctx, q, `
		SELECT e.student_id, st.full_name
		FROM enrollment e JOIN student st ON st.student_id = e.student_id
		WHERE e.course_code = $1 AND e.status = 'Confirmed'
		ORDER BY e.enrollment_id`, courseCode)
	if err != nil {
		return nil, err
	}
	conflicts := []string{}
	for _, row := range students {
		mine, err := confirmedCoursesOf(ctx, q, row.StudentID)
		if err != nil {
			return nil, err
		}
		for _, other := range mine {
			if other.CourseCode != courseCode && slotsOverlap(other.Slot, slot) {
				conflicts = append(conflicts, other.CourseCode+" "+row.StudentID+" "+row.FullName+" "+formatSlot(other.Slot))
				break
			}
		}
	}
	return conflicts, nil
}

func TestStudentConflictsAreTheSameAsBefore(t *testing.T) {
	s := newSite(t)
	ids := addStudents(s, 6)
	for i, id := range ids { // more students in CS101 and EN101, with other courses
		s.sql(`INSERT INTO enrollment (student_id, course_code, enroll_date, status) VALUES ($1, 'EN101', '2026-09-01', 'Confirmed')`, id)
		s.sql(`INSERT INTO enrollment (student_id, course_code, enroll_date, status) VALUES ($1, $2, '2026-09-01', 'Confirmed')`,
			id, []string{"MA201", "PH110", "CS150", "CS210", "CS201", "CS110"}[i])
	}
	ctx := context.Background()
	courses, err := allCourses(ctx, s.pool)
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, course := range courses {
		for _, day := range weekDays[:5] {
			for _, hours := range [][2]string{{"08:00", "20:00"}, {"10:00", "11:00"}, {"13:30", "14:00"}} {
				slot := Slot{DayOfWeek: day, StartTime: hours[0], EndTime: hours[1]}
				fast, err := findStudentConflicts(ctx, s.pool, course.CourseCode, slot)
				if err != nil {
					t.Fatal(err)
				}
				slow, err := naiveStudentConflicts(ctx, s.pool, course.CourseCode, slot)
				if err != nil {
					t.Fatal(err)
				}
				if len(fast) != len(slow) {
					t.Fatalf("%s to %v: %v, before %v", course.CourseCode, slot, fast, slow)
				}
				for i := range fast {
					parts := strings.Fields(slow[i]) // course, student, name..., slot
					if !strings.HasPrefix(fast[i], parts[1]+" ") || !strings.Contains(fast[i], "(has "+parts[0]+", ") {
						t.Errorf("%s to %v: %q, before %q", course.CourseCode, slot, fast[i], slow[i])
					}
				}
				found += len(fast)
			}
		}
	}
	if found < 20 {
		t.Errorf("only %d conflicts were compared", found)
	}
}

// The instructor's page reads all courses at once; the numbers stay those of the
// roster of each course.
func TestInstructorCoursesMatchTheirRosters(t *testing.T) {
	s := newSite(t)
	teacher := s.as(instructorA)
	teacher.put("/api/enrollments/2/attendance", map[string]any{"class_date": "2026-09-21", "present": false}).ok()
	courses := decode[[]InstructorCourse](teacher.get("/api/instructors/1/courses").ok())
	if len(courses) != 4 {
		t.Fatalf("%d courses", len(courses))
	}
	for _, course := range courses {
		roster := decode[[]RosterStudent](teacher.get("/api/courses/" + course.CourseCode + "/roster").ok())
		if len(roster) != len(course.Students) || course.StudentCount != len(roster) {
			t.Errorf("%s: %d students, roster %d", course.CourseCode, len(course.Students), len(roster))
			continue
		}
		for i := range roster {
			if roster[i].StudentID != course.Students[i].StudentID || roster[i].Attendance != course.Students[i].Attendance {
				t.Errorf("%s: %+v, roster %+v", course.CourseCode, course.Students[i], roster[i])
			}
		}
	}
	if cs101 := courses[0]; cs101.CourseCode != "CS101" || *cs101.AttendancePercent != 60 || cs101.AtRisk != 1 {
		t.Errorf("3 of 5 marks present, Student Two has missed 3 of 6 hours: %+v", cs101)
	}
	if empty := courses[1]; empty.CourseCode != "CS110" || empty.AttendancePercent != nil || len(empty.Students) != 3 {
		t.Errorf("CS110 has three finished students and no marks: %+v", empty)
	}
}
