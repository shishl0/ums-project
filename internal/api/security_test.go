package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"golang.org/x/crypto/bcrypt"
)

func TestPasswordsAreStoredOnlyAsHashes(t *testing.T) {
	s := newSite(t)
	var hash string
	if err := s.pool.QueryRow(context.Background(), `SELECT password_hash FROM user_account WHERE login = $1`, studentOne).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if hash == "demo" || bcrypt.CompareHashAndPassword([]byte(hash), []byte("demo")) != nil {
		t.Errorf("the stored value is not a bcrypt hash: %q", hash)
	}
}

func TestLoginDoesNotShowWhichAccountsExist(t *testing.T) {
	browser := newSite(t).browser()
	wrongPassword := browser.post("/api/login", map[string]any{"login": studentOne, "password": "wrong"}).message()
	noAccount := browser.post("/api/login", map[string]any{"login": "nobody@example.com", "password": "wrong"}).message()
	if wrongPassword != noAccount {
		t.Errorf("%q and %q differ", wrongPassword, noAccount)
	}
}

func TestLoginIgnoresCaseAndSpaces(t *testing.T) {
	browser := newSite(t).browser()
	browser.post("/api/login", map[string]any{"login": "  25b000101 ", "password": "demo"}).ok()
	if user := decode[User](browser.get("/api/me").ok()); user.Login != studentOne {
		t.Errorf("%+v", user)
	}
}

func TestLoginNeedsBothFields(t *testing.T) {
	browser := newSite(t).browser()
	browser.post("/api/login", map[string]any{"login": "", "password": "x"}).rejected("both login and password")
	browser.post("/api/login", map[string]any{"login": studentOne, "password": ""}).rejected("both login and password")
}

func TestMeAnswersWhoIsSignedIn(t *testing.T) {
	s := newSite(t)
	if body := strings.TrimSpace(string(s.browser().get("/api/me").ok().body)); body != "null" {
		t.Errorf("anonymous: %s", body)
	}
	student := decode[User](s.as(studentOne).get("/api/me").ok())
	if student.Role != "student" || student.RefID != studentOne || student.Name != "Test Student One" {
		t.Errorf("%+v", student)
	}
	teacher := decode[User](s.as(instructorA).get("/api/me").ok())
	if teacher.RefID != float64(1) {
		t.Errorf("%+v", teacher)
	}
	office := decode[User](s.as(registrar).get("/api/me").ok())
	if office.RefID != nil || office.Name != "Registrar Staff" {
		t.Errorf("%+v", office)
	}
}

func TestSessionCookieIsProtected(t *testing.T) {
	s := newSite(t)
	response, err := http.Post(s.url+"/api/login", "application/json", strings.NewReader(`{"login":"25B000101","password":"demo"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	cookies := response.Cookies()
	if len(cookies) != 1 || !cookies[0].HttpOnly || cookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("%+v", cookies)
	}
	if n := s.number(`SELECT COUNT(*) FROM session WHERE token_hash = $1`, cookies[0].Value); n != 0 {
		t.Error("the database must keep only a hash of the token")
	}
	if n := s.number(`SELECT COUNT(*) FROM session WHERE token_hash = $1`, tokenHash(cookies[0].Value)); n != 1 {
		t.Error("the session is not in the database")
	}
}

func cookieRequest(t *testing.T, s *site, token string) int {
	t.Helper()
	request, _ := http.NewRequest(http.MethodGet, s.url+"/api/courses", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	return response.StatusCode
}

func TestForgedSessionIsRefused(t *testing.T) {
	s := newSite(t)
	if status := cookieRequest(t, s, "made-up-token"); status != http.StatusUnauthorized {
		t.Errorf("status = %d", status)
	}
}

func TestExpiredSessionIsRefused(t *testing.T) {
	s := newSite(t)
	browser := s.as(studentOne)
	browser.get("/api/courses").ok()
	s.sql(`UPDATE session SET expires_at = now() - interval '1 minute'`)
	browser.get("/api/courses").rejected("log in")
}

func TestLogoutEndsTheSessionOnTheServer(t *testing.T) {
	s := newSite(t)
	response, err := http.Post(s.url+"/api/login", "application/json", strings.NewReader(`{"login":"25B000101","password":"demo"}`))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	token := response.Cookies()[0].Value

	request, _ := http.NewRequest(http.MethodPost, s.url+"/api/logout", nil)
	request.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()

	// A copy of the old cookie must be useless now.
	if status := cookieRequest(t, s, token); status != http.StatusUnauthorized {
		t.Errorf("status = %d", status)
	}
}

func TestSessionsOfDifferentPeopleAreSeparate(t *testing.T) {
	s := newSite(t)
	one, two := s.as(studentOne), s.as(studentTwo)
	if user := decode[User](one.get("/api/me").ok()); user.Login != studentOne {
		t.Errorf("%+v", user)
	}
	if user := decode[User](two.get("/api/me").ok()); user.Login != studentTwo {
		t.Errorf("%+v", user)
	}
}

func TestRequestsFromOtherSitesAreRefused(t *testing.T) {
	s := newSite(t)
	request, _ := http.NewRequest(http.MethodPost, s.url+"/api/login", strings.NewReader(`{}`))
	request.Header.Set("Origin", "https://evil.example")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Errorf("status = %d", response.StatusCode)
	}
}

func TestSqlInjectionDoesNothing(t *testing.T) {
	s := newSite(t)
	attack := `' OR '1'='1'; DROP TABLE student; --`
	s.browser().post("/api/login", map[string]any{"login": attack + "@x", "password": "x"}).rejected("Wrong login")
	office := s.as(registrar)
	if rows := decode[[]EnrollmentRow](office.get("/api/enrollments?course=" + url.QueryEscape(attack)).ok()); len(rows) != 0 {
		t.Errorf("%d rows", len(rows))
	}
	if n := s.number(`SELECT COUNT(*) FROM student`); n != 4 {
		t.Errorf("%d students", n)
	}
}

func TestBrokenRequestsGetAClearAnswer(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	request, _ := http.NewRequest(http.MethodPost, s.url+"/api/login", strings.NewReader(`{not json`))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d", response.StatusCode)
	}
	office.get("/api/nothing/here").rejected("does not exist")
	office.post("/api/enrollments/abc/cancel", map[string]any{"reason": "x"}).rejected("not found")
	office.post("/api/enrollments/999/cancel", map[string]any{"reason": "x"}).rejected("not found")
	office.put("/api/courses/ZZ999/seats", map[string]any{"seats": 5}).rejected("not found")
	office.put("/api/courses/CS150/instructor", map[string]any{"instructor_id": 999}).rejected("choose an instructor")
}

func TestDemoFeaturesAreOffWithoutDemoMode(t *testing.T) {
	s := newSiteWith(t, Options{})
	if accounts := decode[[]User](s.browser().get("/api/demo-accounts").ok()); len(accounts) != 0 {
		t.Errorf("%d accounts", len(accounts))
	}
	s.as(registrar).post("/api/reset", nil).rejected("switched off")
}

func TestDemoAccountsListHasNoHashes(t *testing.T) {
	s := newSite(t)
	answer := s.browser().get("/api/demo-accounts").ok()
	if strings.Contains(string(answer.body), "$2a$") {
		t.Error("a password hash left the server")
	}
	if accounts := decode[[]User](answer); len(accounts) != 9 || accounts[0].Role != "student" || accounts[8].Role != "registrar" {
		t.Errorf("%+v", accounts)
	}
}

func TestOnlyTheOfficeResetsTheData(t *testing.T) {
	s := newSite(t)
	s.browser().post("/api/reset", nil).rejected("log in")
	s.as(studentOne).post("/api/reset", nil).rejected("Access denied")
	s.as(instructorA).post("/api/reset", nil).rejected("Access denied")
}

func TestPagesAreServedWithSecurityHeaders(t *testing.T) {
	s := newSiteWith(t, Options{Web: fstest.MapFS{"index.html": {Data: []byte("<h1>UMS</h1>")}}})
	response, err := http.Get(s.url + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", response.StatusCode)
	}
	if !strings.Contains(response.Header.Get("Content-Security-Policy"), "default-src 'self'") ||
		response.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("%v", response.Header)
	}
}

// ---------- The database protects itself, even from a bug in the Go code ----------

func TestDatabaseRefusesBadRows(t *testing.T) {
	s := newSite(t)
	for name, statement := range map[string]string{
		"student id format":       `INSERT INTO student VALUES ('25X000101', 'A', 'a@x', 2025)`,
		"duplicate e-mail":        `INSERT INTO student VALUES ('25B000999', 'A', 'student.one@example.com', 2025)`,
		"course code format":      `INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time) VALUES ('cs1', 'A', 3, 1, 'Mon', '10:00', '11:00')`,
		"credits range":           `UPDATE course SET credits = 11 WHERE course_code = 'CS101'`,
		"negative seats":          `UPDATE course SET seats_total = -1 WHERE course_code = 'CS101'`,
		"end before start":        `UPDATE course SET end_time = '09:00' WHERE course_code = 'CS101'`,
		"unknown day":             `UPDATE course SET day_of_week = 'Xyz' WHERE course_code = 'CS101'`,
		"unknown instructor":      `UPDATE course SET instructor_id = 999 WHERE course_code = 'CS101'`,
		"self prerequisite":       `INSERT INTO prerequisite VALUES ('CS101', 'CS101')`,
		"second enrollment":       `INSERT INTO enrollment (student_id, course_code, enroll_date, status) VALUES ('25B000101', 'CS101', '2026-09-01', 'Confirmed')`,
		"unknown status":          `UPDATE enrollment SET status = 'Maybe' WHERE enrollment_id = 1`,
		"unknown student":         `INSERT INTO enrollment (student_id, course_code, enroll_date, status) VALUES ('99B999999', 'CS101', '2026-09-01', 'Confirmed')`,
		"score over 100":          `UPDATE grade SET score = 101 WHERE enrollment_id = 1`,
		"negative score":          `UPDATE grade SET score = -1 WHERE enrollment_id = 1`,
		"empty complaint":         `INSERT INTO complaint (student_id, subject, message) VALUES ('25B000101', '  ', 'text')`,
		"resolved without reply":  `UPDATE complaint SET status = 'Resolved' WHERE complaint_id = 1`,
		"unknown complaint state": `UPDATE complaint SET status = 'Closed' WHERE complaint_id = 1`,
		"unknown news category":   `INSERT INTO news (title, body, category, author) VALUES ('T', 'B', 'Gossip', 'A')`,
		"account without student": `INSERT INTO user_account (login, role) VALUES ('x', 'student')`,
		"delete student history":  `DELETE FROM student WHERE student_id = '25B000101'`,
		"delete taught course":    `DELETE FROM course WHERE course_code = 'CS101'`,
		"delete busy instructor":  `DELETE FROM instructor WHERE instructor_id = 1`,
	} {
		if _, err := s.pool.Exec(context.Background(), statement); err == nil {
			t.Errorf("%s: the database accepted it", name)
		}
	}
}

// ---------- Many people at the same moment ----------

// addStudents creates students with accounts, so many browsers can sign in.
func addStudents(s *site, count int) []string {
	s.t.Helper()
	ids := make([]string, count)
	for i := range ids {
		ids[i] = fmt.Sprintf("26B%06d", i+1)
		s.sql(`INSERT INTO student VALUES ($1, 'Race Student', $2, 2026)`, ids[i], ids[i]+"@example.com")
		s.sql(`INSERT INTO user_account (login, password_hash, role, student_id)
		       SELECT $1, password_hash, 'student', $1 FROM user_account WHERE login = '25B000101'`, ids[i])
	}
	return ids
}

func TestLastSeatGoesToExactlyOneStudent(t *testing.T) {
	s := newSite(t)
	s.sql(`UPDATE course SET seats_total = 1 WHERE course_code = 'CS110'`)
	ids := addStudents(s, 20)
	browsers := make([]*client, len(ids))
	for i, id := range ids {
		browsers[i] = s.as(id)
	}

	var wait sync.WaitGroup
	statuses := make([]int, len(ids))
	for i := range ids {
		wait.Add(1)
		go func() {
			defer wait.Done()
			statuses[i] = browsers[i].enroll(ids[i], "CS110").status
		}()
	}
	wait.Wait()

	winners := 0
	for _, status := range statuses {
		if status == http.StatusOK {
			winners++
		}
	}
	if winners != 1 {
		t.Errorf("%d students got the last seat", winners)
	}
	if n := s.number(`SELECT COUNT(*) FROM enrollment WHERE course_code = 'CS110' AND status = 'Confirmed'`); n != 1 {
		t.Errorf("%d confirmed rows for one seat", n)
	}
}

func TestParallelEnrollmentsCannotCreateATimeConflict(t *testing.T) {
	s := newSite(t)
	two := s.as(studentFour)

	// CS101 and CS150 overlap on Monday. Student Four has neither; CS101 gets a free seat.
	s.sql(`UPDATE course SET seats_total = 10 WHERE course_code = 'CS101'`)
	for round := range 10 {
		s.sql(`DELETE FROM enrollment WHERE student_id = $1 AND course_code IN ('CS101', 'CS150')`, studentFour)
		var wait sync.WaitGroup
		for _, code := range []string{"CS101", "CS150"} {
			wait.Add(1)
			go func() {
				defer wait.Done()
				two.enroll(studentFour, code)
			}()
		}
		wait.Wait()
		if n := s.number(`SELECT COUNT(*) FROM enrollment WHERE student_id = $1 AND course_code IN ('CS101', 'CS150')`, studentFour); n != 1 {
			t.Fatalf("round %d: the student got %d overlapping courses", round, n)
		}
	}
}

func TestDoubleClickEnrollsOnce(t *testing.T) {
	s := newSite(t)
	four := s.as(studentFour)
	var wait sync.WaitGroup
	for range 8 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			four.enroll(studentFour, "CS210")
		}()
	}
	wait.Wait()
	if n := s.number(`SELECT COUNT(*) FROM enrollment WHERE student_id = $1 AND course_code = 'CS210'`, studentFour); n > 1 {
		t.Errorf("%d rows", n)
	}
}
