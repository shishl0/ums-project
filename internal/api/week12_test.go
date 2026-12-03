package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Tests for what team 12 promised for week 12: the admin panel, attendance with
// the absence limit, retakes, news for the right people, two languages, search,
// and the free rooms and teachers' weeks from the WSP schedule.

// ---------- Attendance: the absence limit ----------

func TestAbsenceLimitFollowsTheUniversityRule(t *testing.T) {
	// 30% of the nominal hours, rounded down: the university's own table.
	for length, want := range map[string]int{"10:00": 4, "10:30": 6, "11:00": 9, "12:00": 13} {
		if got := attendanceOf(Slot{StartTime: "09:00", EndTime: length}, 0).LimitHours; got != want {
			t.Errorf("a class until %s: limit %d, want %d", length, got, want)
		}
	}
	slot := Slot{StartTime: "09:00", EndTime: "10:30"} // 1.5 hours, the limit is 6
	for absent, want := range map[int]string{0: "ok", 1: "ok", 2: "warning", 4: "warning", 5: "over"} {
		if got := attendanceOf(slot, absent).Status; got != want {
			t.Errorf("%d missed classes: %s, want %s", absent, got, want)
		}
	}
	if summary := attendanceOf(slot, 3); summary.AbsentHours != 4.5 || summary.HoursLeft != 1.5 {
		t.Errorf("%+v", summary)
	}
}

func TestStudentSeesTheHoursLeft(t *testing.T) {
	records := decode[[]StudentRecord](newSite(t).as(studentFour).get("/api/students/" + studentFour + "/records").ok())
	for _, record := range records {
		if record.CourseCode != "MA201" {
			continue
		}
		got := record.Attendance
		if got.AbsentHours != 4.5 || got.LimitHours != 6 || got.HoursLeft != 1.5 || got.Status != "warning" {
			t.Errorf("%+v", got)
		}
		return
	}
	t.Fatal("no MA201")
}

func TestInstructorSeesStudentsAtRisk(t *testing.T) {
	s := newSite(t)
	courses := decode[[]InstructorCourse](s.as(instructorB).get("/api/instructors/2/courses").ok())
	for _, course := range courses {
		if course.CourseCode == "MA201" && course.AtRisk != 1 {
			t.Errorf("MA201 at risk: %d", course.AtRisk)
		}
	}
	roster := decode[[]RosterStudent](s.as(instructorB).get("/api/courses/MA201/roster").ok())
	for _, student := range roster {
		if student.StudentID == studentFour && student.Attendance.Status != "warning" {
			t.Errorf("%+v", student.Attendance)
		}
	}
}

func TestAttendanceReportPutsTheWorstFirst(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	risks := decode[[]AttendanceRisk](office.get("/api/reports/attendance").ok())
	if len(risks) != 1 || risks[0].StudentID != studentFour || risks[0].CourseCode != "MA201" {
		t.Fatalf("%+v", risks)
	}

	// Student Two misses CS101 five times: 7.5 of 6 hours, over the limit.
	teacher := s.as(instructorA)
	for _, date := range []string{"2026-09-21", "2026-09-28", "2026-10-05", "2026-10-12"} {
		teacher.put("/api/enrollments/2/attendance", map[string]any{"class_date": date, "present": false}).ok()
	}
	risks = decode[[]AttendanceRisk](office.get("/api/reports/attendance").ok())
	if len(risks) != 2 || risks[0].StudentID != studentTwo || risks[0].Attendance.Status != "over" {
		t.Errorf("the one over the limit must come first: %+v", risks)
	}
}

func TestOnlyTheOfficeReadsTheAttendanceReport(t *testing.T) {
	s := newSite(t)
	s.as(studentOne).get("/api/reports/attendance").rejected("Access denied")
	s.as(instructorA).get("/api/reports/attendance").rejected("Access denied")
}

// ---------- Retakes ----------

func TestRetakeAfterAnF(t *testing.T) {
	s := newSite(t)
	retake := decode[Enrollment](s.as(studentFour).enroll(studentFour, "CS110").ok())
	if retake.Attempt != 2 || retake.Status != "Confirmed" || retake.EnrollmentID == 12 {
		t.Errorf("a retake is a new row with attempt 2: %+v", retake)
	}
	if n := s.number(`SELECT COUNT(*) FROM enrollment WHERE student_id = $1 AND course_code = 'CS110'`, studentFour); n != 2 {
		t.Errorf("the failed attempt must stay: %d rows", n)
	}
}

func TestNoRetakeAfterAPassOrWhileTakingIt(t *testing.T) {
	s := newSite(t)
	s.as(studentOne).enroll(studentOne, "CS110").rejected("already have")
	four := s.as(studentFour)
	four.enroll(studentFour, "CS110").ok()
	four.enroll(studentFour, "CS110").rejected("already have")
}

func TestFailedCourseIsNotAPrerequisite(t *testing.T) {
	s := newSite(t)
	four := s.as(studentFour)
	four.enroll(studentFour, "CS210").rejected("CS110")

	retake := decode[Enrollment](four.enroll(studentFour, "CS110").ok())
	teacher := s.as(instructorA)
	teacher.put("/api/enrollments/"+itoa(retake.EnrollmentID)+"/grade", map[string]any{"attestation1": 24, "attestation2": 23, "final_exam": 28}).ok()
	teacher.post("/api/courses/CS110/publish-grades", nil).ok()
	four.enroll(studentFour, "CS210").ok()
}

func TestRetakeReplacesTheFInTheGPA(t *testing.T) {
	s := newSite(t)
	four := s.as(studentFour)
	retake := decode[Enrollment](four.enroll(studentFour, "CS110").ok())

	before := transcriptOf(four, studentFour)
	if *before.GPA != 0 {
		t.Errorf("while the retake runs, the F still counts: %v", *before.GPA)
	}

	teacher := s.as(instructorA)
	teacher.put("/api/enrollments/"+itoa(retake.EnrollmentID)+"/grade", map[string]any{"attestation1": 25, "attestation2": 25, "final_exam": 32}).ok() // 82, a B
	teacher.post("/api/courses/CS110/publish-grades", nil).ok()

	after := transcriptOf(four, studentFour)
	if *after.GPA != 3 || after.CreditsEarned != 2 || after.CreditsAttempted != 2 {
		t.Errorf("only the B counts now: GPA %v, %d of %d", *after.GPA, after.CreditsEarned, after.CreditsAttempted)
	}
	if len(after.Terms) != 2 {
		t.Fatalf("%+v", after.Terms)
	}
	old, retaken := after.Terms[0].Courses[0], after.Terms[1].Courses[0]
	if !old.Replaced || old.Attempt != 1 || retaken.Replaced || retaken.Attempt != 2 || *retaken.Letter != "B" {
		t.Errorf("old %+v, new %+v", old, retaken)
	}
	if after.Terms[0].GPA != nil || after.Terms[0].Credits != 0 {
		t.Errorf("a term with only a replaced course counts nothing: %+v", after.Terms[0])
	}
}

func TestCancelledRetakeIsUsedAgain(t *testing.T) {
	s := newSite(t)
	four := s.as(studentFour)
	first := decode[Enrollment](four.enroll(studentFour, "CS110").ok())
	s.as(registrar).post("/api/enrollments/"+itoa(first.EnrollmentID)+"/cancel", map[string]any{"reason": "Changed mind"}).ok()
	again := decode[Enrollment](four.enroll(studentFour, "CS110").ok())
	if again.EnrollmentID != first.EnrollmentID || again.Attempt != 2 {
		t.Errorf("%+v then %+v", first, again)
	}
}

func TestDatabaseAllowsOneRunningAttempt(t *testing.T) {
	s := newSite(t)
	_, err := s.pool.Exec(context.Background(), `
		INSERT INTO enrollment (student_id, course_code, attempt, enroll_date, status)
		VALUES ('25B000101', 'CS101', 2, '2026-09-01', 'Confirmed')`)
	if err == nil {
		t.Error("two running attempts of one course were accepted")
	}
}

func TestRejectionSaysWhetherAlternativesWereLookedFor(t *testing.T) {
	s := newSite(t)
	answer := decode[map[string]any](s.as(studentOne).enroll(studentOne, "CS201").rejected("CS101"))
	if answer["alternatives_searched"] != false {
		t.Errorf("a missing prerequisite has no alternatives: %v", answer)
	}
	answer = decode[map[string]any](s.as(studentOne).enroll(studentOne, "CS150").rejected("Time conflict"))
	if answer["alternatives_searched"] != true {
		t.Errorf("%v", answer)
	}
}

// ---------- News for the right people ----------

func newsTitles(news []News) string {
	titles := []string{}
	for _, item := range news {
		titles = append(titles, item.Title)
	}
	return strings.Join(titles, " | ")
}

func TestNewsForMeKeepsOwnCoursesOnly(t *testing.T) {
	s := newSite(t)
	mine := newsTitles(decode[[]News](s.as(studentOne).get("/api/news?scope=mine").ok()))
	if !strings.Contains(mine, "CS101 moves") {
		t.Errorf("Student One takes CS101: %s", mine)
	}
	three := s.as(studentThree)
	if mine := newsTitles(decode[[]News](three.get("/api/news?scope=mine").ok())); strings.Contains(mine, "CS101 moves") {
		t.Errorf("Student Three does not take CS101: %s", mine)
	}
	if all := newsTitles(decode[[]News](three.get("/api/news").ok())); !strings.Contains(all, "CS101 moves") {
		t.Errorf("all news shows it: %s", all)
	}
	if teacher := newsTitles(decode[[]News](s.as(instructorB).get("/api/news?scope=mine").ok())); strings.Contains(teacher, "CS101 moves") ||
		!strings.Contains(teacher, "Final grades") {
		t.Errorf("Instructor B does not teach CS101, but gets news for instructors: %s", teacher)
	}
}

func TestStudentsNeverSeeNewsForInstructors(t *testing.T) {
	s := newSite(t)
	one := s.as(studentOne)
	if all := newsTitles(decode[[]News](one.get("/api/news").ok())); strings.Contains(all, "Final grades") {
		t.Error(all)
	}
	if found := decode[SearchResult](one.get("/api/search?q=final+grades").ok()); len(found.News) != 0 {
		t.Errorf("search must not show it either: %+v", found.News)
	}
	if found := decode[SearchResult](s.as(instructorA).get("/api/search?q=final+grades").ok()); len(found.News) != 1 {
		t.Errorf("%+v", found.News)
	}
}

func TestOfficeWritesNewsForSomeone(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	added := decode[News](office.post("/api/news", map[string]any{"title": "CS201 quiz", "body": "Bring a pen.",
		"category": "Exams", "audience": "Students", "course_code": "cs201"}).ok())
	if added.Audience != "Students" || added.CourseCode != "CS201" {
		t.Errorf("%+v", added)
	}
	office.post("/api/news", map[string]any{"title": "T", "body": "B", "category": "General", "audience": "Parents"}).rejected("who the news is for")
	office.post("/api/news", map[string]any{"title": "T", "body": "B", "category": "General", "course_code": "ZZ999"}).rejected("not found")
	office.put("/api/news/"+itoa(added.NewsID), map[string]any{"title": "CS201 quiz", "body": "Bring two pens.",
		"category": "Exams", "audience": "All"}).ok()
	if news := decode[[]News](s.as(instructorA).get("/api/news").ok()); !strings.Contains(newsTitles(news), "CS201 quiz") {
		t.Error("after the edit the news is for everybody")
	}
}

// ---------- Admin panel ----------

func TestAdminAddsAStudentWhoCanLogIn(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	added := decode[AdminStudent](office.post("/api/admin/students", map[string]any{
		"student_id": "26b000201", "full_name": "  New Student ", "email": "New.Student@Example.com", "password": "testpass123"}).ok())
	if added.StudentID != "26B000201" || added.FullName != "New Student" || added.Email != "new.student@example.com" ||
		added.AdmissionYear != 2026 || !added.HasAccount {
		t.Errorf("%+v", added)
	}
	browser := s.browser()
	browser.post("/api/login", map[string]any{"login": "26B000201", "password": "testpass123"}).ok()
	if user := decode[User](browser.get("/api/me").ok()); user.Name != "New Student" || user.Role != "student" {
		t.Errorf("%+v", user)
	}
	for _, account := range decode[[]User](s.browser().get("/api/demo-accounts").ok()) {
		if account.Login == "26B000201" {
			t.Error("an account with its own password is not a demo account")
		}
	}
	if log := decode[[]LogRow](office.get("/api/registrar-log").ok()); log[0].Action != "Add student" {
		t.Errorf("%+v", log[0])
	}
}

func TestAdminChecksTheStudentForm(t *testing.T) {
	office := newSite(t).as(registrar)
	form := func(id, name, email, password string) map[string]any {
		return map[string]any{"student_id": id, "full_name": name, "email": email, "password": password}
	}
	office.post("/api/admin/students", form("26X000201", "A", "a@b.cc", "testpass123")).rejected("Invalid student ID")
	office.post("/api/admin/students", form("26B000201", " ", "a@b.cc", "testpass123")).rejected("Full name is required")
	office.post("/api/admin/students", form("26B000201", "A", "not-an-email", "testpass123")).rejected("valid e-mail")
	office.post("/api/admin/students", form("26B000201", "A", "a@b.cc", "short")).rejected("at least 8")
	office.post("/api/admin/students", form(studentOne, "A", "a@b.cc", "testpass123")).rejected("already exists")
	office.post("/api/admin/students", form("26B000201", "A", "student.one@example.com", "testpass123")).rejected("e-mail is already used")
}

func TestAdminEditsAndDeletesStudents(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	office.put("/api/admin/students/"+studentOne, map[string]any{"full_name": "Renamed One", "email": "one@example.com"}).ok()
	if user := decode[User](s.as(studentOne).get("/api/me").ok()); user.Name != "Renamed One" {
		t.Errorf("%+v", user)
	}
	office.put("/api/admin/students/99B999999", map[string]any{"full_name": "X", "email": "x@x.xx"}).rejected("not found")

	office.delete("/api/admin/students/" + studentOne).rejected("has a history")
	office.post("/api/admin/students", map[string]any{"student_id": "26B000201", "full_name": "Temp", "email": "t@e.st", "password": "testpass123"}).ok()
	office.delete("/api/admin/students/26B000201").ok()
	if n := s.number(`SELECT COUNT(*) FROM user_account WHERE login = '26B000201'`); n != 0 {
		t.Error("the account must go with the student")
	}
}

func TestAdminInstructorLifecycle(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	added := decode[AdminInstructor](office.post("/api/admin/instructors", map[string]any{
		"full_name": "New Teacher", "email": "new.teacher@example.com", "department": "History", "password": "testpass123"}).ok())
	teacher := s.browser()
	teacher.post("/api/login", map[string]any{"login": "new.teacher@example.com", "password": "testpass123"}).ok()

	office.put("/api/admin/instructors/"+itoa(added.InstructorID), map[string]any{
		"full_name": "New Teacher", "email": "renamed@example.com", "department": "History"}).ok()
	teacher.get("/api/courses").rejected("your login was changed") // the old login and its session are gone
	s.browser().post("/api/login", map[string]any{"login": "renamed@example.com", "password": "testpass123"}).ok()

	office.delete("/api/admin/instructors/1").rejected("teaches 4 courses")
	office.delete("/api/admin/instructors/" + itoa(added.InstructorID)).ok()
	office.post("/api/admin/instructors", map[string]any{"full_name": "X", "email": "instr.a@example.com",
		"department": "Y", "password": "testpass123"}).rejected("already used")
}

func TestAdminCourseLifecycle(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	course := map[string]any{"course_code": "cs301", "title": "Operating Systems", "credits": 4, "seats_total": 25,
		"day_of_week": "Tue", "start_time": "13:00", "end_time": "14:30", "room": "305", "instructor_id": 1,
		"prerequisites": []string{"CS201", "cs201"}}
	added := decode[Course](office.post("/api/admin/courses", course).ok())
	if added.CourseCode != "CS301" || added.Credits != 4 || len(added.Prerequisites) != 1 || added.InstructorName != "Test Instructor A" {
		t.Errorf("%+v", added)
	}
	office.post("/api/admin/courses", course).rejected("already exists")

	clash := map[string]any{"course_code": "CS302", "title": "Clash", "credits": 3, "seats_total": 5,
		"day_of_week": "Mon", "start_time": "10:00", "end_time": "11:00", "instructor_id": 1}
	office.post("/api/admin/courses", clash).rejected("Instructor conflict")
	clash["course_code"] = "C1"
	office.post("/api/admin/courses", clash).rejected("Course code must be")
	clash["course_code"], clash["credits"] = "CS303", 11
	office.post("/api/admin/courses", clash).rejected("Credits must be")

	// CS201 needs CS101, so CS101 cannot need CS201: nobody could start.
	office.put("/api/admin/courses/CS101", map[string]any{"title": "Intro to Programming", "credits": 3,
		"prerequisites": []string{"CS201"}}).rejected("already needs")
	office.put("/api/admin/courses/CS101", map[string]any{"title": "Intro to Programming", "credits": 3,
		"prerequisites": []string{"CS101"}}).rejected("its own prerequisite")
	office.put("/api/admin/courses/CS301", map[string]any{"title": "Operating Systems II", "credits": 5, "room": "306"}).ok()

	office.delete("/api/admin/courses/CS101").rejected("enrollments")
	office.delete("/api/admin/courses/CS201").rejected("prerequisite of CS301")
	office.delete("/api/admin/courses/CS301").ok()
	office.delete("/api/admin/courses/CS201").ok() // nothing needs it now, and nobody took it
}

func TestAdminAccounts(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	if accounts := decode[[]AdminAccount](office.get("/api/admin/accounts").ok()); len(accounts) != 9 || accounts[0].Role != "registrar" {
		t.Errorf("%+v", accounts)
	}
	two := s.as(studentTwo)
	office.put("/api/admin/accounts/"+studentTwo+"/password", map[string]any{"password": "brand-new-pass"}).ok()
	two.get("/api/courses").rejected("changed the password of this account")
	s.browser().post("/api/login", map[string]any{"login": studentTwo, "password": "demo"}).rejected("Wrong login")
	s.browser().post("/api/login", map[string]any{"login": studentTwo, "password": "brand-new-pass"}).ok()
	if accounts := decode[[]User](s.browser().get("/api/demo-accounts").ok()); len(accounts) != 8 {
		t.Errorf("the account with a new password left the demo list: %d", len(accounts))
	}

	office.delete("/api/admin/accounts/" + registrar).rejected("signed in with")
	office.delete("/api/admin/accounts/" + studentThree).ok()
	office.delete("/api/admin/accounts/" + studentThree).rejected("not found")
	if n := s.number(`SELECT COUNT(*) FROM student WHERE student_id = $1`, studentThree); n != 1 {
		t.Error("the student stays without an account")
	}
}

func TestOnlyTheOfficeUsesTheAdminPanel(t *testing.T) {
	s := newSite(t)
	for _, login := range []string{studentOne, instructorA} {
		browser := s.as(login)
		browser.get("/api/admin/students").rejected("Access denied")
		browser.post("/api/admin/students", map[string]any{}).rejected("Access denied")
		browser.delete("/api/admin/instructors/1").rejected("Access denied")
		browser.post("/api/admin/courses", map[string]any{}).rejected("Access denied")
		browser.put("/api/admin/accounts/"+studentOne+"/password", map[string]any{"password": "x"}).rejected("Access denied")
	}
	s.browser().get("/api/admin/accounts").rejected("log in")
}

// ---------- Search ----------

func TestSearchFindsSeveralKinds(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	found := decode[SearchResult](office.get("/api/search?q=test+student").ok())
	if len(found.Students) != 4 {
		t.Errorf("%d students", len(found.Students))
	}
	found = decode[SearchResult](office.get("/api/search?q=Instructor+A").ok())
	if len(found.Instructors) != 1 || len(found.Courses) != 4 {
		t.Errorf("%d instructors, %d courses", len(found.Instructors), len(found.Courses))
	}
	if student := decode[SearchResult](s.as(studentOne).get("/api/search?q=test+student").ok()); len(student.Students) != 0 {
		t.Error("students do not search other students")
	}
}

func TestSearchIgnoresCaseInRussianToo(t *testing.T) {
	s := newSite(t)
	loadFolder(t, s, wspFolder(t))
	found := decode[SearchResult](s.as(studentOne).get("/api/search?q=ТЕСТИРОВАНИЯ").ok())
	if len(found.Courses) != 1 || found.Courses[0].CourseCode != "QAT1101" {
		t.Errorf("%+v", found.Courses)
	}
}

func TestSearchRules(t *testing.T) {
	one := newSite(t).as(studentOne)
	one.get("/api/search?q=a").rejected("at least 2")
	one.get("/api/search?q=" + strings.Repeat("a", 101)).rejected("too long")
	if found := decode[SearchResult](one.get("/api/search?q=%25%25").ok()); len(found.Courses)+len(found.News) != 0 {
		t.Error("% is a character, not a wildcard")
	}
}

// ---------- Free rooms and teachers' weeks ----------

type freeRooms struct {
	KnownRooms int        `json:"known_rooms"`
	Free       []FreeRoom `json:"free"`
}

func TestFreeRooms(t *testing.T) {
	teacher := newSite(t).as(instructorA)
	monday := decode[freeRooms](teacher.get("/api/rooms/free?day=Mon&start=10:00&end=11:00").ok())
	rooms := []string{}
	for _, room := range monday.Free {
		rooms = append(rooms, room.Room)
	}
	if monday.KnownRooms != 5 || strings.Join(rooms, ",") != "105,220,412" {
		t.Errorf("301 and 214 have classes then: %d known, free %v", monday.KnownRooms, rooms)
	}
	early := decode[freeRooms](teacher.get("/api/rooms/free?day=Mon&start=08:00&end=09:00").ok())
	until := map[string]string{}
	for _, room := range early.Free {
		until[room.Room] = room.FreeUntil
	}
	if len(early.Free) != 5 || until["301"] != "10:00" || until["214"] != "10:30" || until["412"] != "" {
		t.Errorf("%+v", early.Free)
	}
}

func TestFreeRoomsLeaveOutOnlineAndSportRooms(t *testing.T) {
	s := newSite(t)
	loadFolder(t, s, wspFolder(t))
	s.sql(`INSERT INTO course_lesson (course_code, kind, day_of_week, start_time, end_time, room)
	       VALUES ('QAT1101', 'Practice', 'Sat', '08:00', '09:00', 'ДМиС ОФП (футбол)')`)
	result := decode[freeRooms](s.as(registrar).get("/api/rooms/free?day=Sat&start=12:00&end=13:00").ok())
	for _, room := range result.Free {
		if room.Room == "UniX" || strings.Contains(room.Room, "ДМиС") {
			t.Errorf("%s is not a room for a class", room.Room)
		}
	}
}

func TestFreeRoomsAreForStaff(t *testing.T) {
	s := newSite(t)
	s.as(studentOne).get("/api/rooms/free?day=Mon&start=10:00&end=11:00").rejected("Access denied")
	s.as(studentOne).get("/api/instructors/1/schedule").rejected("Access denied")
	s.as(registrar).get("/api/rooms/free?day=Mon&start=11:00&end=10:00").rejected("later than start")
}

func TestInstructorWeekKnowsWhatIsNext(t *testing.T) {
	week := decode[struct {
		Lessons []TeacherLesson `json:"lessons"`
		Now     *int            `json:"now"`
		Next    *int            `json:"next"`
		Today   string          `json:"today"`
	}](newSite(t).as(registrar).get("/api/instructors/1/schedule").ok())
	codes := []string{}
	for _, lesson := range week.Lessons {
		codes = append(codes, lesson.CourseCode)
	}
	if strings.Join(codes, ",") != "CS101,CS201,CS210,CS110" || week.Lessons[0].Kind != "Class" {
		t.Errorf("%v", codes)
	}
	// The tests run on Friday 11:00: no class now, CS110 at 13:00 is next.
	if week.Today != "Fri" || week.Now != nil || week.Next == nil || week.Lessons[*week.Next].CourseCode != "CS110" {
		t.Errorf("today %s, now %v, next %v", week.Today, week.Now, week.Next)
	}
}

func TestInstructorWeekFromWspLessons(t *testing.T) {
	s := newSite(t)
	loadFolder(t, s, wspFolder(t))
	id := s.number(`SELECT instructor_id FROM instructor WHERE full_name = 'Тестов А.Б.'`)
	week := decode[struct {
		Lessons []TeacherLesson `json:"lessons"`
	}](s.as(instructorA).get("/api/instructors/" + itoa(id) + "/schedule").ok())
	if len(week.Lessons) != 4 || week.Lessons[0].Kind != "Lecture" {
		t.Errorf("%+v", week.Lessons)
	}
	s.as(instructorA).get("/api/instructors/9999/schedule").rejected("not found")
}

// ---------- Two languages ----------

func TestServerAnswersInRussianWhenAsked(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	request, _ := http.NewRequest(http.MethodPost, s.url+"/api/admin/students",
		strings.NewReader(`{"student_id":"25B000101","full_name":"A","email":"a@b.cc","password":"testpass123"}`))
	request.Header.Set("X-Language", "ru")
	response, err := office.http.Do(request)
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
	if answer.Message != "Студент с таким ID уже есть." {
		t.Errorf("%q", answer.Message)
	}
}

func TestImportNotesFollowTheLanguage(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	request, _ := http.NewRequest(http.MethodPost, s.url+"/api/wsp/import",
		strings.NewReader(`{"text":"Hello world\nПн CS310 Operating Systems Test I. Л 301 (09:00-10:00)","dry_run":true}`))
	request.Header.Set("X-Language", "ru")
	response, err := office.http.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var report wspReport
	if err := decodeBody(response, &report); err != nil {
		t.Fatal(err)
	}
	notes := report.Results[0].Note + " / " + report.Results[1].Note
	if !strings.Contains(notes, "Строка должна начинаться с дня") || !strings.Contains(notes, "Новый преподаватель: Test I.") {
		t.Errorf("%s", notes)
	}
}
