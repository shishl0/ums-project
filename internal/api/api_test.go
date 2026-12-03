package api

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The tests in this file are the checks from the old js/tests.js, one for one.
// The expected messages did not change, which shows the rules moved unchanged.

func TestStartingDataObeysTheConstraints(t *testing.T) {
	s := newSite(t)
	courses := decode[[]Course](s.as(studentOne).get("/api/courses").ok())
	if len(courses) != 8 {
		t.Fatalf("got %d courses", len(courses))
	}
	code := regexp.MustCompile(`^[A-Z]{2}\d{3}$`)
	for _, course := range courses {
		if !code.MatchString(course.CourseCode) || course.Credits < 1 || course.Credits > 10 ||
			course.SeatsTotal < 0 || !slices.Contains(weekDays, course.DayOfWeek) ||
			course.EndTime <= course.StartTime || course.InstructorID == nil || course.FreeSeats < 0 {
			t.Errorf("bad course: %+v", course)
		}
	}
}

func TestStartingDataHasNoInstructorConflicts(t *testing.T) {
	s := newSite(t)
	courses, err := allCourses(context.Background(), s.pool)
	if err != nil {
		t.Fatal(err)
	}
	for _, course := range courses {
		problem, err := checkInstructorConflict(context.Background(), s.pool, course.InstructorID, course.Slot, course.CourseCode)
		if err != nil || problem != "" {
			t.Errorf("%s: %q %v", course.CourseCode, problem, err)
		}
	}
}

func TestAttendanceRowsFallOnTheCoursesOwnDay(t *testing.T) {
	s := newSite(t)
	wrong := s.number(`
		SELECT COUNT(*) FROM attendance a
		JOIN enrollment e ON e.enrollment_id = a.enrollment_id
		JOIN course c ON c.course_code = e.course_code
		WHERE to_char(a.class_date, 'Dy') <> c.day_of_week`)
	if wrong != 0 {
		t.Errorf("%d attendance rows are on the wrong day", wrong)
	}
}

func TestSuccessfulEnrollment(t *testing.T) {
	s := newSite(t)
	one := s.as(studentOne)
	enrollment := decode[Enrollment](one.enroll(studentOne, "MA201").ok())
	if enrollment.Status != "Confirmed" {
		t.Errorf("status = %s", enrollment.Status)
	}
	if enrollment.EnrollDate != "2026-11-06" {
		t.Errorf("enroll date = %s", enrollment.EnrollDate)
	}
	mine := decode[[]EnrollmentWithCourse](one.get("/api/students/" + studentOne + "/enrollments").ok())
	found := false
	for _, row := range mine {
		found = found || (row.CourseCode == "MA201" && row.Course.Title == "Calculus II")
	}
	if !found {
		t.Error("the new enrollment is not in the list")
	}
}

func TestFR01TimeConflictIsRejectedWithAlternatives(t *testing.T) {
	s := newSite(t)
	before := s.tables()
	answer := s.as(studentOne).enroll(studentOne, "CS150").rejected("Time conflict with CS101 (Mon 10:00-11:30)")
	if s.tables() != before {
		t.Error("data changed")
	}
	alternatives := decode[struct {
		Alternatives []Course `json:"alternatives"`
	}](answer).Alternatives
	if len(alternatives) == 0 {
		t.Fatal("no alternatives")
	}
	for _, course := range alternatives {
		if slices.Contains([]string{"CS150", "CS101", "CS201"}, course.CourseCode) {
			t.Errorf("bad alternative %s", course.CourseCode)
		}
	}
}

func TestCoursesThatOnlyTouchDoNotConflict(t *testing.T) {
	a := Slot{"Mon", "09:00", "10:30"}
	b := Slot{"Mon", "10:30", "12:00"}
	if slotsOverlap(a, b) {
		t.Error("touching slots must not overlap")
	}
}

func TestFullCourseIsRejectedWithAlternatives(t *testing.T) {
	s := newSite(t)
	answer := s.as(studentThree).enroll(studentThree, "CS101").rejected("Course is full")
	alternatives := decode[struct {
		Alternatives []Course `json:"alternatives"`
	}](answer).Alternatives
	if len(alternatives) == 0 {
		t.Fatal("no alternatives")
	}
	for _, course := range alternatives {
		if course.FreeSeats <= 0 {
			t.Errorf("alternative without seats: %s", course.CourseCode)
		}
	}
}

func TestBR01MissingPrerequisiteConfirmedIsNotCompleted(t *testing.T) {
	s := newSite(t)
	s.as(studentOne).enroll(studentOne, "CS201").rejected("CS101")
}

func TestBR01CompletedPrerequisitePasses(t *testing.T) {
	s := newSite(t)
	s.as(studentOne).enroll(studentOne, "CS210").ok()
	s.as(studentTwo).enroll(studentTwo, "CS210").rejected("CS110")
}

func TestDuplicateEnrollmentIsRejected(t *testing.T) {
	s := newSite(t)
	one := s.as(studentOne)
	one.enroll(studentOne, "CS101").rejected("already have")
	one.enroll(studentOne, "CS110").rejected("already have")
}

func TestFR03PreviewHasSeatsPrerequisitesAndInstructor(t *testing.T) {
	s := newSite(t)
	preview := decode[EnrollmentPreview](s.as(studentTwo).get("/api/courses/CS201/preview?student=" + studentTwo).ok())
	if preview.FreeSeats != 25 || preview.InstructorName != "Test Instructor A" ||
		preview.Prerequisites[0].CourseCode != "CS101" || preview.MissingPrerequisites[0].CourseCode != "CS101" {
		t.Errorf("%+v", preview)
	}
}

func TestCancellingFreesTheSeatNeedsAReasonAndIsLogged(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	office.post("/api/enrollments/2/cancel", map[string]any{"reason": "   "}).rejected("Reason is required")
	office.post("/api/enrollments/2/cancel", map[string]any{"reason": "Student asked"}).ok()

	report := decode[[]SeatRow](office.get("/api/reports/free-seats").ok())
	for _, row := range report {
		if row.CourseCode == "CS101" && row.FreeSeats != 1 {
			t.Errorf("CS101 has %d free seats", row.FreeSeats)
		}
	}
	log := decode[[]LogRow](office.get("/api/registrar-log").ok())
	if !strings.Contains(log[0].Details, "Student asked") || log[0].Registrar != "Registrar Staff" {
		t.Errorf("%+v", log[0])
	}
	office.post("/api/enrollments/2/cancel", map[string]any{"reason": "again"}).rejected("cannot be cancelled")
	office.post("/api/enrollments/4/cancel", map[string]any{"reason": "completed"}).rejected("cannot be cancelled")

	s.as(studentThree).enroll(studentThree, "CS101").ok()
}

func TestAfterCancellationStudentReenrollsOnTheSameRow(t *testing.T) {
	s := newSite(t)
	s.as(registrar).post("/api/enrollments/2/cancel", map[string]any{"reason": "Mistake"}).ok()
	enrollment := decode[Enrollment](s.as(studentTwo).enroll(studentTwo, "CS101").ok())
	if enrollment.EnrollmentID != 2 {
		t.Errorf("enrollment id = %d", enrollment.EnrollmentID)
	}
	if n := s.number(`SELECT COUNT(*) FROM enrollment WHERE student_id = $1 AND course_code = 'CS101'`, studentTwo); n != 1 {
		t.Errorf("%d rows", n)
	}
}

func changeTime(c *client, code, day, start, end string, confirm bool) reply {
	c.t.Helper()
	return c.put("/api/courses/"+code+"/time", map[string]any{"day_of_week": day, "start_time": start, "end_time": end, "confirm_conflicts": confirm})
}

func TestTimeChangeValidation(t *testing.T) {
	office := newSite(t).as(registrar)
	changeTime(office, "MA201", "Tue", "12:00", "12:00", false).rejected("later than start")
	changeTime(office, "MA201", "Tue", "12:00", "11:00", false).rejected("later than start")
	changeTime(office, "MA201", "Xyz", "09:00", "10:00", false).rejected("Day must")
	changeTime(office, "MA201", "Tue", "", "10:00", false).rejected("required")
}

func TestFR02TimeChangeIsRejectedOnAnInstructorConflict(t *testing.T) {
	office := newSite(t).as(registrar)
	changeTime(office, "CS201", "Mon", "10:00", "11:30", false).rejected("Instructor conflict")
}

func TestTimeChangeCourseDoesNotConflictWithItself(t *testing.T) {
	office := newSite(t).as(registrar)
	answer := decode[struct {
		Saved bool `json:"saved"`
	}](changeTime(office, "CS101", "Mon", "10:15", "11:45", false).ok())
	if !answer.Saved {
		t.Error("not saved")
	}
}

func TestTimeChangeStudentConflictWarnsFirst(t *testing.T) {
	office := newSite(t).as(registrar)
	type answer struct {
		Saved            bool     `json:"saved"`
		StudentConflicts []string `json:"studentConflicts"`
	}
	first := decode[answer](changeTime(office, "EN101", "Mon", "10:00", "11:00", false).ok())
	if first.Saved || !strings.Contains(first.StudentConflicts[0], studentOne) {
		t.Fatalf("no warning: %+v", first)
	}
	courses := decode[[]Course](office.get("/api/courses").ok())
	if courseOf(t, courses, "EN101").DayOfWeek != "Fri" {
		t.Fatal("saved too early")
	}
	second := decode[answer](changeTime(office, "EN101", "Mon", "10:00", "11:00", true).ok())
	if !second.Saved {
		t.Error("not saved after confirmation")
	}
}

func TestFR02AssigningABusyInstructorIsRejected(t *testing.T) {
	office := newSite(t).as(registrar)
	office.put("/api/courses/CS150/instructor", map[string]any{"instructor_id": 1}).rejected("Instructor conflict")
	office.put("/api/courses/CS150/instructor", map[string]any{"instructor_id": 4}).ok()
	if name := courseOf(t, decode[[]Course](office.get("/api/courses").ok()), "CS150").InstructorName; name != "Test Instructor D" {
		t.Errorf("instructor = %s", name)
	}
}

func TestSeatsCannotBeNegativeOrBelowConfirmed(t *testing.T) {
	office := newSite(t).as(registrar)
	for _, bad := range []any{-1, "", 1.5} {
		office.put("/api/courses/CS150/seats", map[string]any{"seats": bad}).rejected("not negative")
	}
	office.put("/api/courses/CS101/seats", map[string]any{"seats": 1}).rejected("confirmed")
	office.put("/api/courses/CS150/seats", map[string]any{"seats": 0}).ok()
	office.put("/api/courses/CS101/seats", map[string]any{"seats": 3}).ok()
}

func TestReportIsSortedFromTheSmallest(t *testing.T) {
	report := decode[[]SeatRow](newSite(t).as(registrar).get("/api/reports/free-seats").ok())
	if report[0].CourseCode != "CS101" || report[0].FreeSeats != 0 {
		t.Errorf("first row: %+v", report[0])
	}
	for i := 1; i < len(report); i++ {
		if report[i-1].FreeSeats > report[i].FreeSeats {
			t.Error("not sorted")
		}
	}
}

func TestStudentIDFormatIsValidated(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	for _, bad := range []string{"25B00010", "25X000101", "ABCDEFGHI", "25B0001011"} {
		office.get("/api/enrollments?student=" + bad).rejected("Invalid student ID")
	}
	if rows := decode[[]EnrollmentRow](office.get("/api/enrollments?student=" + studentOne).ok()); len(rows) != 3 {
		t.Errorf("%d rows for the student", len(rows))
	}
	if rows := decode[[]EnrollmentRow](office.get("/api/enrollments?course=CS101").ok()); len(rows) != 2 {
		t.Errorf("%d rows for the course", len(rows))
	}
	s.browser().post("/api/login", map[string]any{"login": "25B00", "password": "demo"}).rejected("Invalid student ID")
}

func TestGradesRangeIsValidatedAndEmptyIsNotZero(t *testing.T) {
	teacher := newSite(t).as(instructorA)
	grade := func(a1, a2, final any) reply {
		return teacher.put("/api/enrollments/2/grade", map[string]any{"attestation1": a1, "attestation2": a2, "final_exam": final})
	}
	for _, bad := range []any{31, -1, "abc", "NaN", true} {
		grade(bad, nil, nil).rejected("1st attestation must be a number from 0 to 30")
		grade(nil, bad, nil).rejected("2nd attestation must be a number from 0 to 30")
	}
	grade(nil, nil, 40.1).rejected("final exam must be a number from 0 to 40")
	grade(nil, "", "  ").rejected("Enter at least one part")
	type answer struct {
		Attestation1 *float64 `json:"attestation1"`
		Attestation2 *float64 `json:"attestation2"`
		FinalExam    *float64 `json:"final_exam"`
		Score        *float64 `json:"score"`
		Letter       *string  `json:"letter"`
	}
	// An empty part is not a zero: it is not in yet, and there is no letter yet.
	got := decode[answer](grade("27,5", "", nil).ok())
	if *got.Attestation1 != 27.5 || got.Attestation2 != nil || *got.Score != 27.5 || got.Letter != nil {
		t.Errorf("%+v", got)
	}
	got = decode[answer](grade(30, 30, 40).ok())
	if *got.Score != 100 || *got.Letter != "A" {
		t.Errorf("%+v", got)
	}
	got = decode[answer](grade(0, 0, nil).ok()) // not admitted: an F at once
	if *got.Score != 0 || *got.Letter != "F" {
		t.Errorf("%+v", got)
	}
	roster := decode[[]RosterStudent](teacher.get("/api/courses/CS101/roster").ok())
	if *roster[1].Score != 0 || roster[1].GradeNote != "not_admitted" {
		t.Errorf("roster: %+v", roster[1].Graded)
	}
}

func TestAttendanceMarkedOncePerDateOnlyOnRealClassDates(t *testing.T) {
	s := newSite(t)
	teacher := s.as(instructorA)
	dates := decode[[]string](teacher.get("/api/courses/CS101/class-dates").ok())
	if !slices.Contains(dates, "2026-09-07") {
		t.Fatalf("dates: %v", dates)
	}
	mark := func(date string, present bool) reply {
		return teacher.put("/api/enrollments/1/attendance", map[string]any{"class_date": date, "present": present})
	}
	mark("2026-09-07", false).ok()
	mark("2026-09-07", true).ok()
	if n := s.number(`SELECT COUNT(*) FROM attendance WHERE enrollment_id = 1 AND class_date = '2026-09-07'`); n != 1 {
		t.Errorf("%d rows for one date", n)
	}
	mark("2026-09-08", true).rejected("not a past class date")
	mark("2099-01-05", true).rejected("not a past class date")
}

func TestInstructorSummaryNumbers(t *testing.T) {
	courses := decode[[]InstructorCourse](newSite(t).as(instructorA).get("/api/instructors/1/courses").ok())
	find := func(code string) InstructorCourse {
		for _, course := range courses {
			if course.CourseCode == code {
				return course
			}
		}
		t.Fatalf("no %s", code)
		return InstructorCourse{}
	}
	cs101 := find("CS101")
	if cs101.StudentCount != 2 || *cs101.AverageGrade != 85 || *cs101.AttendancePercent != 75 {
		t.Errorf("%+v", cs101)
	}
	cs201 := find("CS201")
	if cs201.AverageGrade != nil || cs201.AttendancePercent != nil {
		t.Errorf("%+v", cs201)
	}
}

func TestCancelledStudentLeavesTheRosterAndCannotBeGraded(t *testing.T) {
	s := newSite(t)
	s.as(registrar).post("/api/enrollments/2/cancel", map[string]any{"reason": "Left"}).ok()
	teacher := s.as(instructorA)
	if roster := decode[[]RosterStudent](teacher.get("/api/courses/CS101/roster").ok()); len(roster) != 1 {
		t.Errorf("%d students", len(roster))
	}
	teacher.put("/api/enrollments/2/grade", map[string]any{"attestation1": 25}).rejected("no longer enrolled")
}

func TestComplaintsRequiredFieldsAndReplyReachesTheStudent(t *testing.T) {
	s := newSite(t)
	three := s.as(studentThree)
	send := func(subject, message, course string) reply {
		return three.post("/api/complaints", map[string]any{"student_id": studentThree, "subject": subject, "message": message, "course_code": course})
	}
	send(" ", "text", "").rejected("Subject is required")
	send("subject", "", "").rejected("Message is required")
	send("s", "m", "ZZ999").rejected("not found")
	complaint := decode[Complaint](send("Hello", "Please help", "").ok())
	if complaint.Status != "Open" {
		t.Errorf("status = %s", complaint.Status)
	}

	office := s.as(registrar)
	path := "/api/complaints/" + itoa(complaint.ComplaintID)
	office.put(path, map[string]any{"reply": "x", "status": "Closed"}).rejected("valid status")
	office.put(path, map[string]any{"reply": "Done", "status": "Resolved"}).ok()

	mine := decode[[]Complaint](three.get("/api/students/" + studentThree + "/complaints").ok())
	if len(mine) != 1 || mine[0].Reply != "Done" || mine[0].Status != "Resolved" {
		t.Errorf("%+v", mine)
	}
}

func TestStudentCannotActForOrReadAnotherStudent(t *testing.T) {
	one := newSite(t).as(studentOne)
	one.enroll(studentTwo, "MA201").rejected("Access denied")
	one.get("/api/students/" + studentTwo + "/enrollments").rejected("Access denied")
	one.get("/api/students/" + studentTwo + "/records").rejected("Access denied")
	one.get("/api/students/" + studentTwo + "/complaints").rejected("Access denied")
	one.post("/api/complaints", map[string]any{"student_id": studentTwo, "subject": "s", "message": "m"}).rejected("Access denied")
}

func TestStudentCannotDoRegistrarOrInstructorActions(t *testing.T) {
	one := newSite(t).as(studentOne)
	one.post("/api/enrollments/2/cancel", map[string]any{"reason": "x"}).rejected("Access denied")
	changeTime(one, "CS101", "Tue", "09:00", "10:00", false).rejected("Access denied")
	one.put("/api/courses/CS101/instructor", map[string]any{"instructor_id": 2}).rejected("Access denied")
	one.get("/api/reports/free-seats").rejected("Access denied")
	one.get("/api/complaints").rejected("Access denied")
	one.put("/api/enrollments/1/grade", map[string]any{"attestation1": 30}).rejected("Access denied")
	one.put("/api/enrollments/1/attendance", map[string]any{"class_date": "2026-09-07", "present": true}).rejected("Access denied")
}

func TestInstructorSeesAndChangesOnlyOwnCourses(t *testing.T) {
	teacher := newSite(t).as(instructorB)
	teacher.get("/api/courses/CS101/roster").rejected("Access denied")
	teacher.put("/api/enrollments/1/grade", map[string]any{"attestation1": 30}).rejected("Access denied")
	teacher.put("/api/enrollments/1/attendance", map[string]any{"class_date": "2026-09-07", "present": true}).rejected("Access denied")
	teacher.get("/api/instructors/1/courses").rejected("Access denied")
	teacher.post("/api/enrollments/3/cancel", map[string]any{"reason": "x"}).rejected("Access denied")
	teacher.put("/api/enrollments/3/grade", map[string]any{"attestation1": 27, "attestation2": 26, "final_exam": 35}).ok()
}

func TestNobodyLoggedInMeansNoAccess(t *testing.T) {
	newSite(t).browser().get("/api/courses").rejected("log in")
}

func TestLoginRejectsAWrongPassword(t *testing.T) {
	newSite(t).browser().post("/api/login", map[string]any{"login": studentOne, "password": "wrong"}).rejected("Wrong login")
}

func TestFailedEnrollmentRollsBackAndLeavesDataUnchanged(t *testing.T) {
	s := newSite(t)
	before := s.tables()
	s.as(studentThree).enroll(studentThree, "CS101").rejected("Course is full")
	if s.tables() != before {
		t.Error("a refused enrollment changed the data")
	}
}

func TestResetRestoresTheStartingData(t *testing.T) {
	s := newSite(t)
	before := s.tables()
	s.as(studentOne).enroll(studentOne, "MA201").ok()
	office := s.as(registrar)
	office.post("/api/reset", nil).ok()
	if s.tables() != before {
		t.Error("the data did not come back")
	}
	office.get("/api/complaints").ok() // the person who pressed the button stays signed in
}

// The demo is shared: when one person resets the data, the others must stay signed in
// instead of being sent back to the login page on their next click.
func TestResetKeepsEverybodySignedIn(t *testing.T) {
	s := newSite(t)
	student := s.as(studentOne)
	teacher := s.as(instructorA)
	office := s.as(registrar)
	student.enroll(studentOne, "MA201").ok()

	office.post("/api/reset", nil).ok()

	for login, browser := range map[string]*client{studentOne: student, instructorA: teacher, registrar: office} {
		if me := decode[User](browser.get("/api/me").ok()); me.Login != login {
			t.Errorf("after the reset %s is signed in as %q", login, me.Login)
		}
	}
	student.get("/api/students/" + studentOne + "/records").ok()
	teacher.get("/api/instructors/1/courses").ok()
}

// A session whose account is gone after the reset is not kept: such an account was
// made in the admin panel, and the reset removed it.
func TestResetDropsSessionsOfRemovedAccounts(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	office.post("/api/admin/students", map[string]any{
		"student_id": "25B000999", "full_name": "Reset Test", "email": "reset.test@example.com",
		"password": "a-long-password",
	}).ok()
	newcomer := s.browser()
	newcomer.post("/api/login", map[string]any{"login": "25B000999", "password": "a-long-password"}).ok()

	office.post("/api/reset", nil).ok()

	newcomer.get("/api/students/25B000999/records").rejected("log in")
	office.get("/api/complaints").ok()
}
