package api

import (
	"strings"
	"testing"
)

// ---------- Complaints: now in the database, with more rules ----------

func sendComplaint(c *client, studentID, subject, message, course string) reply {
	c.t.Helper()
	return c.post("/api/complaints", map[string]any{"student_id": studentID, "subject": subject, "message": message, "course_code": course})
}

func TestComplaintFromOneBrowserReachesAnother(t *testing.T) {
	s := newSite(t)
	sendComplaint(s.as(studentFour), studentFour, "Room is cold", "Please fix the heating.", "MA201").ok()
	all := decode[[]Complaint](s.as(registrar).get("/api/complaints").ok())
	if all[0].Subject != "Room is cold" || all[0].FullName != "Test Student Four" || all[0].CourseCode != "MA201" {
		t.Errorf("%+v", all[0])
	}
	if n := s.number(`SELECT COUNT(*) FROM complaint WHERE student_id = $1`, studentFour); n != 1 {
		t.Errorf("%d rows in the database", n)
	}
}

func TestComplaintWithoutCourseHasEmptyCourse(t *testing.T) {
	s := newSite(t)
	complaint := decode[Complaint](sendComplaint(s.as(studentFour), studentFour, "Hello", "Text", "").ok())
	if complaint.CourseCode != "" {
		t.Errorf("course = %q", complaint.CourseCode)
	}
}

func TestResolvedComplaintNeedsAReply(t *testing.T) {
	office := newSite(t).as(registrar)
	office.put("/api/complaints/1", map[string]any{"reply": "   ", "status": "Resolved"}).rejected("Write a reply")
	office.put("/api/complaints/1", map[string]any{"reply": "", "status": "In progress"}).ok()
	office.put("/api/complaints/1", map[string]any{"reply": "Moved to room 214.", "status": "Resolved"}).ok()
}

func TestAnsweringSavesWhoAndWhenAndIsLogged(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	office.put("/api/complaints/1", map[string]any{"reply": "Thanks", "status": "In progress"}).ok()
	mine := decode[[]Complaint](s.as(studentOne).get("/api/students/" + studentOne + "/complaints").ok())
	if mine[0].AnsweredBy != "Registrar Staff" || mine[0].AnsweredAt == nil {
		t.Errorf("%+v", mine[0])
	}
	log := decode[[]LogRow](office.get("/api/registrar-log").ok())
	if log[0].Action != "Answer complaint" || !strings.Contains(log[0].Details, "In progress") {
		t.Errorf("%+v", log[0])
	}
}

func TestComplaintsFilterByStatus(t *testing.T) {
	office := newSite(t).as(registrar)
	open := decode[[]Complaint](office.get("/api/complaints?status=Open").ok())
	if len(open) != 1 || open[0].ComplaintID != 1 {
		t.Errorf("%+v", open)
	}
	if all := decode[[]Complaint](office.get("/api/complaints").ok()); len(all) != 2 {
		t.Errorf("%d complaints", len(all))
	}
	office.get("/api/complaints?status=Closed").rejected("valid status")
}

func TestComplaintsAreNewestFirst(t *testing.T) {
	office := newSite(t).as(registrar)
	all := decode[[]Complaint](office.get("/api/complaints").ok())
	if all[0].ComplaintID != 1 || all[1].ComplaintID != 2 {
		t.Errorf("order: %d, %d", all[0].ComplaintID, all[1].ComplaintID)
	}
}

func TestComplaintLengthLimits(t *testing.T) {
	one := newSite(t).as(studentOne)
	sendComplaint(one, studentOne, strings.Repeat("a", 121), "text", "").rejected("too long")
	sendComplaint(one, studentOne, "subject", strings.Repeat("a", 4001), "").rejected("too long")
}

func TestComplaintTextIsStoredExactly(t *testing.T) {
	one := newSite(t).as(studentOne)
	text := `<script>alert(1)</script> ' OR 1=1 --`
	complaint := decode[Complaint](sendComplaint(one, studentOne, "Test", text, "").ok())
	if complaint.Message != text {
		t.Errorf("message = %q", complaint.Message)
	}
}

func TestOnlyTheOfficeReadsAndAnswersAllComplaints(t *testing.T) {
	s := newSite(t)
	teacher := s.as(instructorA)
	teacher.get("/api/complaints").rejected("Access denied")
	teacher.put("/api/complaints/1", map[string]any{"reply": "x", "status": "Open"}).rejected("Access denied")
	s.as(studentOne).put("/api/complaints/1", map[string]any{"reply": "x", "status": "Resolved"}).rejected("Access denied")
	s.as(registrar).put("/api/complaints/999", map[string]any{"reply": "x", "status": "Open"}).rejected("not found")
}

// ---------- News ----------

func TestEverybodyReadsNewsPinnedFirst(t *testing.T) {
	s := newSite(t)
	// Six news: one is for instructors only, so a student sees five.
	for login, want := range map[string]int{studentOne: 5, instructorA: 6, registrar: 6} {
		news := decode[[]News](s.as(login).get("/api/news").ok())
		if len(news) != want || !news[0].Pinned {
			t.Errorf("%s: %d news, want %d", login, len(news), want)
		}
	}
	s.browser().get("/api/news").rejected("log in")
}

func TestNewsFilterByCategory(t *testing.T) {
	one := newSite(t).as(studentOne)
	exams := decode[[]News](one.get("/api/news?category=Exams").ok())
	if len(exams) != 1 || exams[0].Category != "Exams" {
		t.Errorf("%+v", exams)
	}
	one.get("/api/news?category=Gossip").rejected("valid category")
}

func TestOnlyTheOfficeWritesNews(t *testing.T) {
	s := newSite(t)
	form := map[string]any{"title": "T", "body": "B", "category": "General"}
	for _, login := range []string{studentOne, instructorA} {
		browser := s.as(login)
		browser.post("/api/news", form).rejected("Access denied")
		browser.put("/api/news/1", form).rejected("Access denied")
		browser.delete("/api/news/1").rejected("Access denied")
	}
}

func TestNewsValidation(t *testing.T) {
	office := newSite(t).as(registrar)
	office.post("/api/news", map[string]any{"title": " ", "body": "B", "category": "General"}).rejected("Title is required")
	office.post("/api/news", map[string]any{"title": "T", "body": " ", "category": "General"}).rejected("Text is required")
	office.post("/api/news", map[string]any{"title": "T", "body": "B", "category": "Gossip"}).rejected("valid category")
	office.post("/api/news", map[string]any{"title": strings.Repeat("a", 161), "body": "B", "category": "General"}).rejected("too long")
}

func TestNewsAddEditDelete(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	added := decode[News](office.post("/api/news", map[string]any{"title": "  Exam rooms ", "body": "See the list.", "category": "Exams", "pinned": true}).ok())
	if added.Title != "Exam rooms" || added.Author != "Registrar Staff" {
		t.Errorf("%+v", added)
	}
	newest := decode[[]News](s.as(studentOne).get("/api/news").ok())[0]
	if newest.NewsID != added.NewsID {
		t.Errorf("the newest pinned item must be first: %+v", newest)
	}

	path := "/api/news/" + itoa(added.NewsID)
	office.put(path, map[string]any{"title": "Exam halls", "body": "New list.", "category": "Exams"}).ok()
	edited := decode[[]News](office.get("/api/news?category=Exams").ok())
	if edited[0].Title != "Exam halls" && edited[1].Title != "Exam halls" {
		t.Errorf("%+v", edited)
	}

	office.delete(path).ok()
	office.delete(path).rejected("not found")
	office.put(path, map[string]any{"title": "X", "body": "Y", "category": "General"}).rejected("not found")

	log := decode[[]LogRow](office.get("/api/registrar-log").ok())
	if len(log) != 3 || log[0].Action != "Delete news" || log[2].Action != "Publish news" {
		t.Errorf("%+v", log)
	}
}

// ---------- Transcript ----------

func transcriptOf(c *client, studentID string) Transcript {
	c.t.Helper()
	return decode[Transcript](c.get("/api/students/" + studentID + "/transcript").ok())
}

func TestTranscriptTermsGPAAndCredits(t *testing.T) {
	transcript := transcriptOf(newSite(t).as(studentThree), studentThree)
	if transcript.FullName != "Test Student Three" || transcript.AdmissionYear != 2024 {
		t.Errorf("%+v", transcript)
	}
	// The scale of the syllabus: CS110 2 cr B- (2.67), EN101 2 cr B+ (3.33), PH110 4 cr C- (1.67):
	// (2*2.67 + 2*3.33 + 4*1.67) / 8 = 2.34
	if *transcript.GPA != 2.34 || transcript.CreditsEarned != 8 || transcript.CreditsAttempted != 8 {
		t.Errorf("GPA %v, earned %d, attempted %d", *transcript.GPA, transcript.CreditsEarned, transcript.CreditsAttempted)
	}
	if len(transcript.Terms) != 2 || transcript.Terms[0].Term != "2025 Spring" || transcript.Terms[1].Term != "2025 Fall" {
		t.Fatalf("%+v", transcript.Terms)
	}
	if *transcript.Terms[0].GPA != 2.67 || *transcript.Terms[1].GPA != 2.22 || transcript.Terms[1].Credits != 6 {
		t.Errorf("term numbers: %+v", transcript.Terms)
	}
	// MA201 runs: 22 + 21 points so far, no letter before the final.
	if len(transcript.InProgress) != 1 || transcript.InProgress[0].CourseCode != "MA201" ||
		*transcript.InProgress[0].Score != 43 || transcript.InProgress[0].Letter != nil {
		t.Errorf("in progress: %+v", transcript.InProgress)
	}
}

func TestFailedCourseCountsInGPAButEarnsNoCredits(t *testing.T) {
	transcript := transcriptOf(newSite(t).as(studentFour), studentFour)
	if *transcript.GPA != 0 || transcript.CreditsEarned != 0 || transcript.CreditsAttempted != 2 {
		t.Errorf("%+v", transcript)
	}
}

func TestTranscriptWithoutCompletedCourses(t *testing.T) {
	transcript := transcriptOf(newSite(t).as(studentTwo), studentTwo)
	if transcript.GPA != nil || len(transcript.Terms) != 0 || len(transcript.InProgress) != 2 {
		t.Errorf("%+v", transcript)
	}
}

func TestCancelledCourseIsNotOnTheTranscript(t *testing.T) {
	s := newSite(t)
	s.as(registrar).post("/api/enrollments/2/cancel", map[string]any{"reason": "Left"}).ok()
	transcript := transcriptOf(s.as(studentTwo), studentTwo)
	if len(transcript.InProgress) != 1 || transcript.InProgress[0].CourseCode != "PH110" {
		t.Errorf("%+v", transcript.InProgress)
	}
}

func TestTranscriptAccess(t *testing.T) {
	s := newSite(t)
	s.as(studentOne).get("/api/students/" + studentTwo + "/transcript").rejected("Access denied")
	s.as(instructorA).get("/api/students/" + studentOne + "/transcript").rejected("Access denied")
	s.browser().get("/api/students/" + studentOne + "/transcript").rejected("log in")
	office := s.as(registrar)
	office.get("/api/students/" + studentOne + "/transcript").ok()
	office.get("/api/students/99B999999/transcript").rejected("not found")
}

func TestPublishedGradesReachTheTranscriptAndOpenPrerequisites(t *testing.T) {
	s := newSite(t)
	one := s.as(studentOne)
	one.enroll(studentOne, "CS201").rejected("CS101")

	result := decode[map[string]int](s.as(instructorA).post("/api/courses/CS101/publish-grades", nil).ok())
	if result["published"] != 1 || result["without_result"] != 1 {
		t.Fatalf("%v", result)
	}

	transcript := transcriptOf(one, studentOne)
	last := transcript.Terms[len(transcript.Terms)-1]
	if last.Term != "2026 Fall" || last.Courses[0].CourseCode != "CS101" || *last.Courses[0].Letter != "B+" {
		t.Errorf("%+v", transcript.Terms)
	}
	one.enroll(studentOne, "CS201").ok() // the prerequisite is completed now
}

func TestPublishingFreesTheSeat(t *testing.T) {
	s := newSite(t)
	s.as(instructorA).post("/api/courses/CS101/publish-grades", nil).ok()
	s.as(studentThree).enroll(studentThree, "CS101").ok() // student One no longer holds a seat
}

func TestPublishGradesAccess(t *testing.T) {
	s := newSite(t)
	s.as(instructorB).post("/api/courses/CS101/publish-grades", nil).rejected("Access denied")
	s.as(studentOne).post("/api/courses/CS101/publish-grades", nil).rejected("Access denied")
	s.as(registrar).post("/api/courses/CS101/publish-grades", nil).rejected("Access denied")
	s.as(instructorA).post("/api/courses/ZZ999/publish-grades", nil).rejected("not found")
}

// ---------- WSP import ----------

type wspReport struct {
	Created   int         `json:"created"`
	Updated   int         `json:"updated"`
	Unchanged int         `json:"unchanged"`
	Skipped   int         `json:"skipped"`
	Results   []WspResult `json:"results"`
}

const wspSample = `Пн CS310 Operating Systems Test I. Л 301 (09:00-10:00)
Пн CS310 Operating Systems Test I. Л 301 (10:00-11:00)
Ср CS310 Operating Systems Test I. П 215 (14:00-15:00)
Вт MA305 Линейная алгебра Test E. Л 412 (12:00-13:00)
Сб CS320 Saturday Seminar Test I. С 100 (10:00-11:00)
This line is not a lesson`

func importWsp(c *client, text string, dryRun bool) wspReport {
	c.t.Helper()
	return decode[wspReport](c.post("/api/wsp/import", map[string]any{"text": text, "dry_run": dryRun}).ok())
}

func TestWspImportCreatesCoursesAndInstructors(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	report := importWsp(office, wspSample, false)
	if report.Created != 3 || report.Skipped != 2 {
		t.Fatalf("%+v", report)
	}
	courses := decode[[]Course](office.get("/api/courses").ok())
	os := courseOf(t, courses, "CS310")
	if os.Slot != (Slot{"Mon", "09:00", "11:00"}) || os.Room != "301" || os.InstructorName != "Test I." || os.Credits != 3 || os.SeatsTotal != 30 {
		t.Errorf("two hourly cells must become one class: %+v", os)
	}
	if title := courseOf(t, courses, "MA305").Title; title != "Линейная алгебра" {
		t.Errorf("title = %s", title)
	}
	if day := courseOf(t, courses, "CS320").DayOfWeek; day != "Sat" {
		t.Errorf("WSP has Saturday classes, got %s", day)
	}
	if n := s.number(`SELECT COUNT(*) FROM instructor WHERE department = 'Imported from WSP'`); n != 2 {
		t.Errorf("%d new instructors", n)
	}
	if n := s.number(`SELECT COUNT(*) FROM user_account WHERE login LIKE '%import.local'`); n != 0 {
		t.Error("an import must not create logins")
	}
}

func TestWspImportExplainsSkippedLines(t *testing.T) {
	report := importWsp(newSite(t).as(registrar), wspSample, false)
	notes := map[string]string{}
	for _, result := range report.Results {
		if result.Action == "skipped" {
			notes[result.CourseCode+"|"+result.Line] = result.Note
		}
	}
	joined := ""
	for _, note := range notes {
		joined += note + "\n"
	}
	for _, want := range []string{"must start with a day", "one weekly slot"} {
		if !strings.Contains(joined, want) {
			t.Errorf("no note about %q in:\n%s", want, joined)
		}
	}
}

func TestWspCheckChangesNothing(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	before := s.number(`SELECT COUNT(*) FROM course`)
	report := importWsp(office, wspSample, true)
	if report.Created != 3 {
		t.Fatalf("the check must say what would happen: %+v", report)
	}
	if s.number(`SELECT COUNT(*) FROM course`) != before || s.number(`SELECT COUNT(*) FROM instructor`) != 4 {
		t.Error("a check must not save anything")
	}
	if len(decode[[]WspImport](office.get("/api/wsp/imports").ok())) != 0 {
		t.Error("a check is not an import")
	}
}

func TestWspImportTwiceChangesNothingNew(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	importWsp(office, wspSample, false)
	second := importWsp(office, wspSample, false)
	if second.Created != 0 || second.Updated != 0 || second.Unchanged != 3 {
		t.Errorf("%+v", second)
	}
	if n := s.number(`SELECT COUNT(*) FROM instructor WHERE department = 'Imported from WSP'`); n != 2 {
		t.Errorf("%d instructors after two imports", n)
	}
}

func TestWspImportUpdatesAnExistingCourse(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	report := importWsp(office, "Вт CS201 Data Structures II Test Q. Л 500 (16:00-17:00)", false)
	if report.Updated != 1 {
		t.Fatalf("%+v", report)
	}
	course := courseOf(t, decode[[]Course](office.get("/api/courses").ok()), "CS201")
	if course.Title != "Data Structures II" || course.Slot != (Slot{"Tue", "16:00", "17:00"}) || course.Room != "500" ||
		course.InstructorName != "Test Q." || course.SeatsTotal != 25 || course.Credits != 3 {
		t.Errorf("seats and credits must stay, the rest must change: %+v", course)
	}
}

func TestWspImportWarnsAboutStudentConflicts(t *testing.T) {
	office := newSite(t).as(registrar)
	report := importWsp(office, "Mon EN101 Academic English Test B. Л 220 (10:00-11:00)", false)
	if report.Updated != 1 || !strings.Contains(report.Results[0].Note, studentOne) {
		t.Errorf("%+v", report)
	}
}

func TestWspImportKeepsTheInstructorConflictRule(t *testing.T) {
	s := newSite(t)
	s.sql(`UPDATE instructor SET full_name = 'Test A.' WHERE instructor_id = 1`)
	office := s.as(registrar)
	report := importWsp(office, "Пн CS999 Clash Test A. Л 100 (10:00-11:00)", false)
	if report.Skipped != 1 || !strings.Contains(report.Results[0].Note, "Instructor conflict") {
		t.Errorf("%+v", report)
	}
}

func TestWspImportSkipsCodesThatDoNotFit(t *testing.T) {
	report := importWsp(newSite(t).as(registrar), "Пн ИНФ101 Информатика Test I. Л 100 (10:00-11:00)", false)
	if report.Skipped != 1 || !strings.Contains(report.Results[0].Note, "does not fit") {
		t.Errorf("%+v", report)
	}
}

func TestWspImportHistoryAndLog(t *testing.T) {
	office := newSite(t).as(registrar)
	importWsp(office, wspSample, false)
	history := decode[[]WspImport](office.get("/api/wsp/imports").ok())
	if len(history) != 1 || history[0].Created != 3 || history[0].ImportedBy != "Registrar Staff" ||
		history[0].Lines != 6 || history[0].Kind != "Schedule" {
		t.Errorf("%+v", history)
	}
	log := decode[[]LogRow](office.get("/api/registrar-log").ok())
	if log[0].Action != "WSP import" {
		t.Errorf("%+v", log[0])
	}
}

func TestWspImportAccessAndLimits(t *testing.T) {
	s := newSite(t)
	s.as(studentOne).post("/api/wsp/import", map[string]any{"text": wspSample}).rejected("Access denied")
	s.as(instructorA).get("/api/wsp/imports").rejected("Access denied")
	office := s.as(registrar)
	office.post("/api/wsp/import", map[string]any{"text": " \n "}).rejected("Paste the schedule")
	office.post("/api/wsp/import", map[string]any{"text": strings.Repeat("Mon x\n", wspMaxLines+1)}).rejected("Too many lines")
}
