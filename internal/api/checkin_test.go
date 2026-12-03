package api

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// Tests for the check-in by the student (week 13): the instructor opens a short
// window with a 4-digit code, the students in the room type it and are marked
// present. A check-in opens only while the lesson goes on, so the tests run on
// Monday 9 November at 10:05, during CS101 (Mon 10:00-11:30); the ones about time
// passing move their own clock.

// checkinNow is a moment during CS101.
var checkinNow = time.Date(2026, 11, 9, 10, 5, 0, 0, almaty)

// newCheckinSite is a site whose clock stands at checkinNow.
func newCheckinSite(t *testing.T) *site {
	t.Helper()
	return newSiteAt(t, &testClock{now: checkinNow})
}

// testClock is a clock a test moves forward itself. The server reads it from
// other goroutines, so it is guarded by a lock.
type testClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *testClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// newSiteAt is newSite with a clock that the test moves.
func newSiteAt(t *testing.T, clock *testClock) *site {
	t.Helper()
	pool := freshPool(t)
	server := New(pool, Options{Demo: true, PasswordCost: bcrypt.MinCost, Now: clock.Now})
	running := httptest.NewServer(server.Handler())
	t.Cleanup(running.Close)
	return &site{t: t, pool: pool, server: server, url: running.URL}
}

func openCheckinOf(c *client, course string, body any) CheckinView {
	c.t.Helper()
	view := decode[CheckinView](c.post("/api/courses/"+course+"/checkin", body).ok())
	if view.Session == nil || !view.Session.Open {
		c.t.Fatalf("the check-in of %s is not open: %+v", course, view)
	}
	return view
}

func checkinOf(c *client, course string) CheckinView {
	c.t.Helper()
	return decode[CheckinView](c.get("/api/courses/" + course + "/checkin").ok())
}

func checkIn(c *client, course, code string) reply {
	c.t.Helper()
	return c.post("/api/checkins", map[string]any{"course_code": course, "code": code})
}

func openCheckinsOf(c *client) []OpenCheckin {
	c.t.Helper()
	return decode[[]OpenCheckin](c.get("/api/checkins/open").ok())
}

// otherCode is a 4-digit code that is surely wrong.
func otherCode(code string) string {
	n, _ := strconv.Atoi(code)
	return fmt.Sprintf("%04d", (n+1)%10000)
}

type closedCheckin struct {
	CheckinView
	MarkedAbsent int `json:"marked_absent"`
}

// ---------- The instructor opens and closes ----------

func TestInstructorOpensACheckin(t *testing.T) {
	s := newCheckinSite(t)
	teacher := s.as(instructorA)
	view := openCheckinOf(teacher, "CS101", nil)
	session := view.Session
	if !checkinCodePattern.MatchString(session.Code) || session.SecondsLeft != 600 || session.ClassDate != "2026-11-09" ||
		!session.OpensAt.Equal(checkinNow) || !session.ClosesAt.Equal(checkinNow.Add(10*time.Minute)) {
		t.Errorf("10 minutes by default: %+v", session)
	}
	if view.Today != "2026-11-09" || view.CheckedIn != 0 || len(view.Students) != 2 ||
		view.Students[0].StudentID != studentOne || view.Students[1].StudentID != studentTwo ||
		view.Students[0].CheckedIn || view.Students[0].Present != nil {
		t.Errorf("the two Confirmed students, nobody marked yet: %+v", view)
	}
	if got := checkinOf(teacher, "CS101"); got.Session == nil || got.Session.Code != session.Code || !got.Session.Open {
		t.Errorf("%+v", got.Session)
	}

	// Opening again while it is open gives the same window back.
	same := openCheckinOf(teacher, "CS101", map[string]any{"minutes": 30})
	if same.Session.Code != session.Code || !same.Session.ClosesAt.Equal(session.ClosesAt) {
		t.Errorf("%+v", same.Session)
	}
	if n := s.number(`SELECT COUNT(*) FROM checkin_session`); n != 1 {
		t.Errorf("%d check-ins", n)
	}
	if view := checkinOf(teacher, "CS110"); view.Session != nil || len(view.Students) != 0 {
		t.Errorf("CS110 has no check-in and no running students: %+v", view)
	}
}

func TestCheckinMinutesMustFit(t *testing.T) {
	s := newCheckinSite(t)
	teacher := s.as(instructorA)
	for _, minutes := range []any{1, 31, 2.5, "ten", true} {
		teacher.post("/api/courses/CS101/checkin", map[string]any{"minutes": minutes}).rejected("from 2 to 30 minutes")
	}
	if n := s.number(`SELECT COUNT(*) FROM checkin_session`); n != 0 {
		t.Fatalf("a refused check-in was saved: %d", n)
	}
	if view := openCheckinOf(teacher, "CS101", map[string]any{"minutes": 30}); view.Session.SecondsLeft != 1800 {
		t.Errorf("%+v", view.Session)
	}
	teacher.post("/api/courses/CS101/checkin/close", nil).ok()
	if view := openCheckinOf(teacher, "CS101", map[string]any{"minutes": "2"}); view.Session.SecondsLeft != 120 {
		t.Errorf("%+v", view.Session)
	}
}

func TestDoubleClickOpensOneCheckin(t *testing.T) {
	s := newCheckinSite(t)
	teacher := s.as(instructorA)
	var wait sync.WaitGroup
	answers := make([]reply, 8)
	for i := range answers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			answers[i] = teacher.post("/api/courses/CS101/checkin", nil)
		}()
	}
	wait.Wait()
	codes := []string{}
	for _, answer := range answers {
		codes = append(codes, decode[CheckinView](answer.ok()).Session.Code)
	}
	for _, code := range codes {
		if code != codes[0] {
			t.Fatalf("every click must get the same check-in: %v", codes)
		}
	}
	if n := s.number(`SELECT COUNT(*) FROM checkin_session`); n != 1 {
		t.Errorf("%d check-ins", n)
	}
	if n := s.number(`SELECT COUNT(*) FROM notification WHERE kind = 'checkin'`); n != 2 {
		t.Errorf("each of the 2 students must be told once: %d", n)
	}
}

func TestCheckinNotificationsGoToConfirmedStudents(t *testing.T) {
	s := newCheckinSite(t)
	teacher := s.as(instructorA)
	openCheckinOf(teacher, "CS101", map[string]any{"minutes": 5})
	for _, login := range []string{studentOne, studentTwo} {
		list := notificationsOf(s.as(login))
		if len(list.Items) != 1 || list.Items[0].Kind != "checkin" {
			t.Fatalf("%s: %+v", login, list.Items)
		}
		params := list.Items[0].Params
		closesAt, err := time.Parse(time.RFC3339, fmt.Sprint(params["closes_at"]))
		if err != nil || params["course_code"] != "CS101" || params["title"] != "Intro to Programming" ||
			!closesAt.Equal(checkinNow.Add(5*time.Minute)) {
			t.Errorf("%s: %v (%v)", login, params, err)
		}
	}
	for _, login := range []string{studentThree, studentFour} {
		if list := notificationsOf(s.as(login)); len(list.Items) != 0 {
			t.Errorf("%s does not take CS101: %+v", login, list.Items)
		}
	}

	// The same window tells nobody twice; a new window tells everybody again.
	openCheckinOf(teacher, "CS101", nil)
	if n := s.number(`SELECT COUNT(*) FROM notification`); n != 2 {
		t.Errorf("%d notifications", n)
	}
	teacher.post("/api/courses/CS101/checkin/close", nil).ok()
	openCheckinOf(teacher, "CS101", nil)
	if n := s.number(`SELECT COUNT(*) FROM notification WHERE kind = 'checkin'`); n != 4 {
		t.Errorf("%d notifications", n)
	}
}

func TestCloseAndMarkTheRestAbsent(t *testing.T) {
	s := newCheckinSite(t)
	teacher := s.as(instructorA)
	code := openCheckinOf(teacher, "CS101", nil).Session.Code
	checkIn(s.as(studentOne), "CS101", code).ok()

	closed := decode[closedCheckin](teacher.post("/api/courses/CS101/checkin/close", map[string]any{"mark_absent": true}).ok())
	if closed.MarkedAbsent != 1 || closed.Session == nil || closed.Session.Open || closed.CheckedIn != 1 ||
		!closed.Session.ClosesAt.Equal(checkinNow) {
		t.Fatalf("%+v", closed)
	}
	one, two := closed.Students[0], closed.Students[1]
	if !one.CheckedIn || two.CheckedIn || two.Present == nil || *two.Present {
		t.Errorf("Student One checked in, Student Two is absent: %+v %+v", one, two)
	}
	if n := s.number(`SELECT COUNT(*) FROM attendance WHERE enrollment_id = 2 AND class_date = '2026-11-09' AND NOT present`); n != 1 {
		t.Errorf("Student Two must be marked absent: %d", n)
	}

	// Student Two had missed one class; today's absence makes 3 of 6 hours, half of
	// the limit, so the mark brings an attendance notification.
	if kinds := kindsOf(notificationsOf(s.as(studentTwo))); kinds != "attendance,checkin" {
		t.Errorf("%s", kinds)
	}
	if kinds := kindsOf(notificationsOf(s.as(studentOne))); kinds != "checkin" {
		t.Errorf("%s", kinds)
	}

	// Doing it again marks nobody new, and the code no longer works.
	again := decode[closedCheckin](teacher.post("/api/courses/CS101/checkin/close", map[string]any{"mark_absent": true}).ok())
	if again.MarkedAbsent != 0 {
		t.Errorf("%+v", again)
	}
	checkIn(s.as(studentTwo), "CS101", code).rejected("already closed")
}

func TestCloseWithoutMarkingKeepsTheMarks(t *testing.T) {
	s := newCheckinSite(t)
	teacher := s.as(instructorA)
	teacher.post("/api/courses/CS101/checkin/close", nil).rejected("There is no check-in today for CS101")
	teacher.post("/api/courses/CS101/checkin/close", map[string]any{"mark_absent": true}).rejected("no check-in today")

	openCheckinOf(teacher, "CS101", nil)
	closed := decode[closedCheckin](teacher.post("/api/courses/CS101/checkin/close", nil).ok())
	if closed.MarkedAbsent != 0 || closed.Session.Open {
		t.Errorf("%+v", closed)
	}
	if n := s.number(`SELECT COUNT(*) FROM attendance WHERE class_date = '2026-11-09'`); n != 0 {
		t.Errorf("a plain close marks nobody: %d", n)
	}
}

// ---------- The student checks in ----------

func TestStudentChecksInWithTheCode(t *testing.T) {
	s := newCheckinSite(t)
	teacher := s.as(instructorA)
	code := openCheckinOf(teacher, "CS101", nil).Session.Code
	one := s.as(studentOne)

	open := openCheckinsOf(one)
	if len(open) != 1 || open[0].CourseCode != "CS101" || open[0].Title != "Intro to Programming" || open[0].CheckedIn ||
		open[0].TriesLeft != 5 || open[0].SecondsLeft != 600 {
		t.Fatalf("%+v", open)
	}
	for _, item := range decode[[]map[string]any](one.get("/api/checkins/open").ok()) {
		if _, has := item["code"]; has {
			t.Fatalf("a student must never get the code: %v", item)
		}
	}

	answer := decode[map[string]any](checkIn(one, " cs101 ", code).ok())
	if answer["already_checked_in"] != false || answer["class_date"] != "2026-11-09" || answer["course_code"] != "CS101" {
		t.Errorf("%v", answer)
	}
	if n := s.number(`SELECT COUNT(*) FROM attendance WHERE enrollment_id = 1 AND class_date = '2026-11-09' AND present`); n != 1 {
		t.Errorf("Student One must be marked present: %d", n)
	}

	// Twice is fine: the answer says so. Once present, the code does not matter.
	for _, typed := range []string{code, otherCode(code)} {
		if answer := decode[map[string]any](checkIn(one, "CS101", typed).ok()); answer["already_checked_in"] != true {
			t.Errorf("%v", answer)
		}
	}
	if open := openCheckinsOf(one); len(open) != 1 || !open[0].CheckedIn {
		t.Errorf("%+v", open)
	}
	view := checkinOf(teacher, "CS101")
	if view.CheckedIn != 1 || !view.Students[0].CheckedIn || view.Students[1].CheckedIn {
		t.Errorf("%+v", view)
	}
	// Friday is not a CS101 day, but the date has a mark now, so the sheet shows it.
	if dates := decode[[]string](teacher.get("/api/courses/CS101/class-dates").ok()); dates[0] != "2026-11-09" {
		t.Errorf("%v", dates)
	}
	if n := s.number(`SELECT COUNT(*) FROM attendance WHERE class_date = '2026-11-09'`); n != 1 {
		t.Errorf("%d marks", n)
	}
}

func TestCheckinRefusals(t *testing.T) {
	s := newCheckinSite(t)
	teacher := s.as(instructorA)
	code := openCheckinOf(teacher, "CS101", nil).Session.Code
	one, two := s.as(studentOne), s.as(studentTwo)

	checkIn(s.as(studentThree), "CS101", code).rejected("You are not enrolled in CS101")
	checkIn(one, "CS110", code).rejected("You are not enrolled in CS110") // finished last term
	checkIn(one, "ZZ999", code).rejected("You are not enrolled in ZZ999")
	checkIn(one, "", code).rejected("Please choose a course")
	for _, typed := range []string{"", "12a4", "123", "12345", "١٢٣٤"} {
		checkIn(one, "CS101", typed).rejected("Enter the 4-digit code")
	}
	checkIn(one, "EN101", code).rejected("There is no open check-in for EN101") // Instructor B opened nothing
	checkIn(two, "CS101", otherCode(code)).rejected("Wrong code. Tries left: 4.")

	teacher.post("/api/courses/CS101/checkin/close", nil).ok()
	checkIn(two, "CS101", code).rejected("The check-in for CS101 is already closed")

	if n := s.number(`SELECT COUNT(*) FROM attendance WHERE class_date = '2026-11-09'`); n != 0 {
		t.Errorf("a refused check-in marked somebody: %d", n)
	}
}

func TestFiveWrongCodesEndTheTries(t *testing.T) {
	s := newCheckinSite(t)
	teacher := s.as(instructorA)
	code := openCheckinOf(teacher, "CS101", nil).Session.Code
	wrong := otherCode(code)
	two := s.as(studentTwo)

	for left := 4; left >= 1; left-- {
		checkIn(two, "CS101", wrong).rejected(fmt.Sprintf("Wrong code. Tries left: %d.", left))
	}
	checkIn(two, "CS101", wrong).rejected("no more tries") // the fifth
	checkIn(two, "CS101", code).rejected("no more tries")  // even the right code now
	if n := s.number(`SELECT wrong FROM checkin_attempt WHERE student_id = $1`, studentTwo); n != 5 {
		t.Errorf("%d wrong codes saved", n)
	}
	if open := openCheckinsOf(two); len(open) != 1 || open[0].TriesLeft != 0 || open[0].CheckedIn {
		t.Errorf("%+v", open)
	}
	checkIn(s.as(studentOne), "CS101", code).ok() // the others are not affected

	// A new window has a new code, and the tries start again.
	teacher.post("/api/courses/CS101/checkin/close", nil).ok()
	newCode := openCheckinOf(teacher, "CS101", nil).Session.Code
	if newCode == code {
		t.Fatalf("the new window kept the code %s", code)
	}
	checkIn(two, "CS101", code).rejected("Wrong code. Tries left: 4.") // the old code is over
	checkIn(two, "CS101", newCode).ok()
	if n := s.number(`SELECT COUNT(*) FROM checkin_session`); n != 1 {
		t.Errorf("the new window is the same row: %d", n)
	}
}

func TestManyWrongCodesAtOnceStopAtFive(t *testing.T) {
	s := newCheckinSite(t)
	code := openCheckinOf(s.as(instructorA), "CS101", nil).Session.Code
	two := s.as(studentTwo)
	var wait sync.WaitGroup
	for range 12 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			checkIn(two, "CS101", otherCode(code))
		}()
	}
	wait.Wait()
	if n := s.number(`SELECT wrong FROM checkin_attempt WHERE student_id = $1`, studentTwo); n != 5 {
		t.Errorf("%d wrong codes counted", n)
	}
	checkIn(two, "CS101", code).rejected("no more tries")
}

func TestStudentsSeeOnlyTheirOwnOpenCheckins(t *testing.T) {
	clock := &testClock{now: checkinNow}
	s := newSiteAt(t, clock)
	courses := func(login string) string {
		codes := []string{}
		for _, item := range openCheckinsOf(s.as(login)) {
			codes = append(codes, item.CourseCode)
		}
		return strings.Join(codes, ",")
	}
	expect := func(want map[string]string) {
		t.Helper()
		for login, course := range want {
			if got := courses(login); got != course {
				t.Errorf("%s sees %q, want %q", login, got, course)
			}
		}
	}
	openCheckinOf(s.as(instructorA), "CS101", nil) // Monday, during CS101
	expect(map[string]string{studentOne: "CS101", studentTwo: "CS101", studentThree: "", studentFour: ""})
	clock.add(23 * time.Hour) // Tuesday 09:05, during MA201
	openCheckinOf(s.as(instructorB), "MA201", nil)
	expect(map[string]string{studentOne: "", studentTwo: "", studentThree: "MA201", studentFour: "MA201"})
}

// ---------- Time ----------

func TestCheckinWindowEndsOnItsOwn(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 11, 9, 10, 5, 0, 0, almaty)} // Monday, during CS101
	s := newSiteAt(t, clock)
	teacher := s.as(instructorA)
	code := openCheckinOf(teacher, "CS101", map[string]any{"minutes": 2}).Session.Code

	clock.add(90 * time.Second)
	if view := checkinOf(teacher, "CS101"); !view.Session.Open || view.Session.SecondsLeft != 30 {
		t.Errorf("%+v", view.Session)
	}
	checkIn(s.as(studentOne), "CS101", code).ok()

	clock.add(30 * time.Second) // the closing moment itself
	two := s.as(studentTwo)
	checkIn(two, "CS101", code).rejected("already closed")
	if open := openCheckinsOf(two); len(open) != 0 {
		t.Errorf("%+v", open)
	}
	if view := checkinOf(teacher, "CS101"); view.Session.Open || view.Session.SecondsLeft != 0 || view.CheckedIn != 1 {
		t.Errorf("%+v", view)
	}

	// After the time ran out, the rest can still be marked absent; the closing time stays.
	closed := decode[closedCheckin](teacher.post("/api/courses/CS101/checkin/close", map[string]any{"mark_absent": true}).ok())
	if closed.MarkedAbsent != 1 || !closed.Session.ClosesAt.Equal(time.Date(2026, 11, 9, 10, 7, 0, 0, almaty)) {
		t.Errorf("%+v", closed)
	}

	// Opening again later is a new window from now, and a late student can still come in.
	clock.add(time.Minute)
	again := openCheckinOf(teacher, "CS101", nil).Session
	if again.Code == code || !again.OpensAt.Equal(clock.Now()) || again.SecondsLeft != 600 {
		t.Errorf("%+v", again)
	}
	checkIn(two, "CS101", again.Code).ok()
	if n := s.number(`SELECT COUNT(*) FROM attendance WHERE enrollment_id = 2 AND class_date = '2026-11-09' AND present`); n != 1 {
		t.Errorf("the absent mark must turn into present: %d", n)
	}
}

func TestCheckinIsForToday(t *testing.T) {
	clock := &testClock{now: time.Date(2026, 11, 9, 10, 5, 0, 0, almaty)}
	s := newSiteAt(t, clock)
	teacher := s.as(instructorA)
	code := openCheckinOf(teacher, "CS101", map[string]any{"minutes": 30}).Session.Code

	clock.add(7 * 24 * time.Hour) // the next Monday, during CS101 again
	one := s.as(studentOne)
	checkIn(one, "CS101", code).rejected("no open check-in")
	if open := openCheckinsOf(one); len(open) != 0 {
		t.Errorf("%+v", open)
	}
	if view := checkinOf(teacher, "CS101"); view.Today != "2026-11-16" || view.Session != nil {
		t.Errorf("last week's check-in is not today's: %+v", view)
	}
	openCheckinOf(teacher, "CS101", nil)
	if n := s.number(`SELECT COUNT(*) FROM checkin_session WHERE course_code = 'CS101'`); n != 2 {
		t.Errorf("one check-in per day: %d", n)
	}
}

// A check-in belongs to a lesson that goes on: on the course's day, from 10 minutes
// before the start to the end, and it closes with the lesson at the latest. A lesson
// that is over, another day or a day outside the term has none.
func TestCheckinOpensOnlyDuringTheLesson(t *testing.T) {
	clock := &testClock{now: testNow} // Friday 11:00: CS101 meets on Mondays
	s := newSiteAt(t, clock)
	teacher := s.as(instructorA)
	at := func(day, clockTime string) {
		moment, err := time.ParseInLocation("2006-01-02 15:04", day+" "+clockTime, almaty)
		if err != nil {
			t.Fatal(err)
		}
		clock.mu.Lock()
		clock.now = moment
		clock.mu.Unlock()
	}
	refused := func(when string) {
		t.Helper()
		teacher.post("/api/courses/CS101/checkin", nil).rejected("only during the lesson: CS101 meets on Mon 10:00-11:30")
		if checkinOf(teacher, "CS101").CanOpen {
			t.Errorf("%s: the panel offers to open a check-in", when)
		}
	}
	refused("another day")
	at("2026-11-09", "09:49")
	refused("11 minutes before the start")
	at("2026-11-09", "11:30")
	refused("when the lesson has ended")
	at("2026-12-21", "10:05") // a Monday after the term
	refused("after the term")
	if n := s.number(`SELECT COUNT(*) FROM checkin_session`); n != 0 {
		t.Fatalf("a refused check-in was saved: %d", n)
	}

	at("2026-11-09", "09:50") // 10 minutes before: students come in
	if view := openCheckinOf(teacher, "CS101", nil); !view.CanOpen || view.Session.SecondsLeft != 600 {
		t.Errorf("%+v", view)
	}
	teacher.post("/api/courses/CS101/checkin/close", nil).ok()
	at("2026-11-09", "11:25") // 5 minutes before the end: the window ends with the lesson
	if view := openCheckinOf(teacher, "CS101", map[string]any{"minutes": 10}); view.Session.SecondsLeft != 300 {
		t.Errorf("the window must close at 11:30: %+v", view.Session)
	}
	at("2026-11-09", "11:31")
	refused("opening again after the lesson")
}

// ---------- Roles and rules ----------

func TestCheckinRoles(t *testing.T) {
	s := newCheckinSite(t)
	other := s.as(instructorB) // teaches MA201 and EN101, not CS101
	other.post("/api/courses/CS101/checkin", nil).rejected("not one of your courses")
	other.get("/api/courses/CS101/checkin").rejected("not one of your courses")
	other.post("/api/courses/CS101/checkin/close", map[string]any{"mark_absent": true}).rejected("not one of your courses")
	s.as(instructorA).post("/api/courses/ZZ999/checkin", nil).rejected("not found")

	for _, login := range []string{studentOne, registrar} {
		browser := s.as(login)
		browser.post("/api/courses/CS101/checkin", nil).rejected("Access denied")
		browser.get("/api/courses/CS101/checkin").rejected("Access denied")
		browser.post("/api/courses/CS101/checkin/close", nil).rejected("Access denied")
	}
	for _, login := range []string{instructorA, registrar} {
		browser := s.as(login)
		browser.get("/api/checkins/open").rejected("Access denied")
		checkIn(browser, "CS101", "1234").rejected("Access denied")
	}
	nobody := s.browser()
	nobody.get("/api/checkins/open").rejected("log in")
	checkIn(nobody, "CS101", "1234").rejected("log in")
	nobody.post("/api/courses/CS101/checkin", nil).rejected("log in")

	if n := s.number(`SELECT COUNT(*) FROM checkin_session`); n != 0 {
		t.Errorf("a refused call opened a check-in: %d", n)
	}
}

func TestCheckinTablesRefuseBadRows(t *testing.T) {
	s := newCheckinSite(t)
	s.sql(`INSERT INTO checkin_session (course_code, class_date, code, opens_at, closes_at)
	       VALUES ('CS101', '2026-11-09', '0042', now(), now() + interval '10 minutes')`)
	for name, statement := range map[string]string{
		"code with a letter":    `INSERT INTO checkin_session (course_code, class_date, code, opens_at, closes_at) VALUES ('CS201', '2026-11-09', '12a4', now(), now())`,
		"code of 3 digits":      `INSERT INTO checkin_session (course_code, class_date, code, opens_at, closes_at) VALUES ('CS201', '2026-11-09', '123', now(), now())`,
		"two on one day":        `INSERT INTO checkin_session (course_code, class_date, code, opens_at, closes_at) VALUES ('CS101', '2026-11-09', '1234', now(), now())`,
		"closes before opening": `INSERT INTO checkin_session (course_code, class_date, code, opens_at, closes_at) VALUES ('CS201', '2026-11-09', '1234', now(), now() - interval '1 minute')`,
		"sixth wrong code":      `INSERT INTO checkin_attempt (checkin_id, student_id, wrong) SELECT checkin_id, '25B000101', 6 FROM checkin_session`,
	} {
		if _, err := s.pool.Exec(context.Background(), statement); err == nil {
			t.Errorf("%s: the database accepted it", name)
		}
	}
}

func TestCheckinMessagesInRussianAndKazakh(t *testing.T) {
	if got := translate("ru", "Wrong code. Tries left: 4."); got != "Неверный код. Осталось попыток: 4." {
		t.Errorf("%q", got)
	}
	if got := translate("kk", "Wrong code. Tries left: 4."); got != "Код қате. Қалған әрекет саны: 4." {
		t.Errorf("%q", got)
	}
	if got := translate("kk", "You are not enrolled in CS101, so you cannot check in."); !strings.Contains(got, "CS101 курсына") {
		t.Errorf("%q", got)
	}
	if got := translate("ru", "A check-in can stay open from 2 to 30 minutes."); got != "Отметка может быть открыта от 2 до 30 минут." {
		t.Errorf("%q", got)
	}

	s := newCheckinSite(t)
	one := s.as(studentOne)
	request, _ := http.NewRequest(http.MethodPost, s.url+"/api/checkins", strings.NewReader(`{"course_code":"CS101","code":"12"}`))
	request.Header.Set("X-Language", "kk")
	response, err := one.http.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var answer struct {
		Message string `json:"message"`
	}
	if err := decodeBody(response, &answer); err != nil {
		t.Fatal(err)
	}
	if answer.Message != "4 цифрлы кодты енгізіңіз." {
		t.Errorf("%q", answer.Message)
	}
}
