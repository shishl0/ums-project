package api

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// The folder in testdata is made up, in the format of the real files. The real
// data is never used in tests and never lies in the repository.

const realStudent = "26B000999"

func wspFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/wsp")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func loadFolder(t *testing.T, s *site, dir string) WspFolderReport {
	t.Helper()
	report, err := ImportWspFolder(context.Background(), s.pool, dir, bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func passwordIn(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "password.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(data))
}

// asRealStudent signs in with the password from the folder.
func asRealStudent(t *testing.T, s *site, dir string) *client {
	t.Helper()
	browser := s.browser()
	browser.post("/api/login", map[string]any{"login": realStudent, "password": passwordIn(t, dir)}).ok()
	return browser
}

// ---------- Small pieces ----------

func TestNormalizeWspTeacher(t *testing.T) {
	for raw, want := range map[string]string{
		"Тестбеков А..":             "Тестбеков А.",
		"Тестов А.Б.":               "Тестов А.Б.",
		"  Двойная   Фамилия А.Б. ": "Двойная Фамилия А.Б.",
		"Testov K.": "Testov K.",
	} {
		if got := normalizeWspTeacher(raw); got != want {
			t.Errorf("%q: got %q", raw, got)
		}
	}
}

func TestCleanWspLine(t *testing.T) {
	line := "OCTOBER 30, 2026\u00a0\u00a0\u00a0\u00a011:16\u00a0\u00a0\u00a0\u00a0\uf0e6 0"
	if got := cleanWspLine(line); got != "OCTOBER 30, 2026 11:16 0" {
		t.Errorf("%q", got)
	}
	if _, isDate := parseWspNewsDate(cleanWspLine(line)); !isDate {
		t.Error("the date line of the real page was not recognised")
	}
	if got := cleanWspLine("  Ақпарат  \t"); got != "Ақпарат" {
		t.Errorf("Kazakh letters must stay: %q", got)
	}
}

func TestNormalizeWspCode(t *testing.T) {
	for raw, want := range map[string]string{
		"CSCI3237":   "CSCI3237",
		"INFT4111.":  "INFT4111",
		"HUM1101...": "HUM1101",
		"ITMA 1001":  "ITMA1001",
		"CSE1110a":   "CSE1110A",
		"INFТ3141":   "INFT3141", // Cyrillic Т
		"ECО1209":    "ECO1209",  // Cyrillic О
		"FІN1308":    "FIN1308",  // Cyrillic І
		"СHE1212":    "CHE1212",  // Cyrillic С
		"HUM1101К":   "HUM1101K", // Cyrillic К
	} {
		got := normalizeWspCode(raw)
		if got != want {
			t.Errorf("%s: got %s, want %s", raw, got, want)
		}
		if !courseCodePattern.MatchString(got) {
			t.Errorf("%s does not fit the course code rule", got)
		}
	}
	if courseCodePattern.MatchString(normalizeWspCode("ИНФ101")) {
		t.Error("a truly Cyrillic code cannot be repaired and must stay refused")
	}
}

func TestParseWspTotals(t *testing.T) {
	totals, found := parseWspTotals("Взято кредитов 91. Засчитано кредитов 65. Взято ECTS 150. Засчитано ECTS 107. GPA 2.15.")
	if !found || totals != (wspTotals{91, 65, 150, 107, 2.15}) {
		t.Errorf("%+v", totals)
	}
	if _, found := parseWspTotals(""); found {
		t.Error("a term without totals is still running")
	}
}

func TestParseWspNumber(t *testing.T) {
	if got := parseWspNumber(" 63,50 "); got == nil || *got != 63.5 {
		t.Errorf("%v", got)
	}
	if parseWspNumber("") != nil {
		t.Error("an empty cell is no number")
	}
}

func TestWspTermName(t *testing.T) {
	for raw, want := range map[string]string{
		"2024-2025 (Осенний)":  "2024-2025 Fall",
		"2024-2025 (Весенний)": "2024-2025 Spring",
		"2024-2025 (Летний)":   "2024-2025 Summer",
		"2024-2025 (Зимний)":   "2024-2025 (Зимний)",
		"Something else":       "Something else",
	} {
		if got := wspTermName(raw); got != want {
			t.Errorf("%s: got %s", raw, got)
		}
	}
}

func TestWspSlotOf(t *testing.T) {
	if slot, ok := wspSlotOf(6, 540, 615); !ok || slot != (Slot{"Sun", "09:00", "10:15"}) {
		t.Errorf("%+v", slot)
	}
	for _, bad := range [][3]int{{7, 540, 600}, {-1, 540, 600}, {0, 600, 600}, {0, 600, 540}, {0, -5, 600}, {0, 600, 1440}} {
		if _, ok := wspSlotOf(bad[0], bad[1], bad[2]); ok {
			t.Errorf("%v must be refused", bad)
		}
	}
}

func TestCatalogLessonIsReadFromAnArray(t *testing.T) {
	var lessons []wspCatalogLesson
	if err := json.Unmarshal([]byte(`[[1, 600, 720, "QAT1101", "Практика", "215", 10, null]]`), &lessons); err != nil {
		t.Fatal(err)
	}
	lesson := lessons[0]
	if lesson.Day != 1 || lesson.End != 720 || lesson.Code != "QAT1101" || *lesson.Taken != 10 || lesson.Seats != nil {
		t.Errorf("%+v", lesson)
	}
}

func TestParseWspNewsPage(t *testing.T) {
	data, err := os.ReadFile("testdata/wsp/news.txt")
	if err != nil {
		t.Fatal(err)
	}
	items := parseWspNews(string(data))
	if len(items) != 4 {
		t.Fatalf("%+v", items)
	}
	first := items[0]
	if first.Title != "ОТМЕНА ЗАНЯТИЙ" || first.Body != "Об отмене занятий преподавателя Тестова" {
		t.Errorf("%+v", first)
	}
	if want := time.Date(2026, 11, 3, 9, 5, 0, 0, almaty); !first.Published.Equal(want) {
		t.Errorf("published %v", first.Published)
	}
	if items[1].Body != "" {
		t.Errorf("WSP lists some news with a title only: %+v", items[1])
	}
	if items[2].Body != "Первая строка\nВторая строка" {
		t.Errorf("%q", items[2].Body)
	}
	if items[3].Published.Hour() != 8 {
		t.Errorf("a date in normal letters and a short hour: %+v", items[3])
	}
	if items[3].Body != "" {
		t.Errorf("the page number under the list is not news: %q", items[3].Body)
	}
	withPages := parseWspNews("MAY 1, 2026 10:00 0\nПраздник\nТекст\n112\n")
	if withPages[0].Body != "Текст" {
		t.Errorf("the page number under the list is not news: %q", withPages[0].Body)
	}
	if len(parseWspNews("no dates in this text\nat all")) != 0 {
		t.Error("text without dates has no news")
	}
}

func TestWspNewsCategory(t *testing.T) {
	for title, want := range map[string]string{
		"ОТМЕНА ЗАНЯТИЙ":                      "Cancellation",
		"ОБ ОТРАБОТКЕ ЗАНЯТИЙ":                "Cancellation",
		"РЕГИСТРАЦИЯ НА ДИСЦИПЛИНЫ":           "Registration",
		"ПӘНДЕРІНЕ ТІРКЕЛУ":                   "Registration",
		"Exam timetable":                      "Exams",
		"Расписание экзаменов":                "Exams",
		"Новогодние выходные":                 "Holiday",
		"Information for First-Year Students": "General",
	} {
		if got := wspNewsCategory(wspNews{Title: title}); got != want {
			t.Errorf("%s: got %s", title, got)
		}
	}
}

// ---------- Loading the folder ----------

func TestWspCatalogBecomesCoursesLessonsAndInstructors(t *testing.T) {
	s := newSite(t)
	report := loadFolder(t, s, wspFolder(t))
	// Four subjects in the catalog, and one that only the student's own schedule has.
	if !report.Found || report.Courses != 4 || report.Lessons != 7 || report.Instructors != 2 || report.Skipped != 2 {
		t.Fatalf("%+v", report)
	}
	courses := decode[[]Course](s.as(studentOne).get("/api/courses").ok())

	audit := courseOf(t, courses, "INFT3141")
	if audit.Title != "Аудит" || audit.Slot != (Slot{"Sat", "08:00", "10:00"}) || audit.Room != "UniX" || audit.SeatsTotal != wspDefaultSeats {
		t.Errorf("a lesson with no seats gets the default, and weekends are kept: %+v", audit)
	}
	english := courseOf(t, courses, "LAN11102")
	if english.DayOfWeek != "Sun" || english.Room != "Большой зал имени Первого Президента" || english.SeatsTotal != 12 {
		t.Errorf("%+v", english)
	}
	if !strings.Contains(string(s.as(registrar).get("/api/instructors").ok().body), "Школа тестов") {
		t.Error("a teacher keeps the school from WSP")
	}
	if n := s.number(`SELECT COUNT(*) FROM instructor WHERE full_name = 'Примеров В.Г.' AND department = $1`, wspDepartment); n != 1 {
		t.Error("a teacher without a school gets the default department")
	}
	if n := s.number(`SELECT COUNT(*) FROM user_account WHERE instructor_id IS NOT NULL AND NOT is_demo`); n != 0 {
		t.Error("an imported teacher must not get a login")
	}
}

func TestLectureBecomesTheWeeklySlot(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	os.RemoveAll(filepath.Join(dir, "students"))
	loadFolder(t, s, dir)
	courses := decode[[]Course](s.as(studentOne).get("/api/courses").ok())
	main := courseOf(t, courses, "QAT1101")
	if main.Title != "Основы тестирования" || main.Slot != (Slot{"Mon", "09:00", "11:00"}) || main.Room != "301" ||
		main.SeatsTotal != 40 || main.InstructorName != "Тестов А.Б." {
		t.Errorf("the Monday lecture comes before the earlier-listed practice: %+v", main)
	}
}

func TestPreviewListsEveryLessonInWeekOrder(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	os.RemoveAll(filepath.Join(dir, "students"))
	loadFolder(t, s, dir)
	preview := decode[EnrollmentPreview](s.as(studentOne).get("/api/courses/QAT1101/preview?student=" + studentOne).ok())
	if len(preview.Lessons) != 3 {
		t.Fatalf("%+v", preview.Lessons)
	}
	first, last := preview.Lessons[0], preview.Lessons[2]
	if first.Kind != "Lecture" || first.DayOfWeek != "Mon" || first.InstructorName != "Тестов А.Б." || *first.SeatsTaken != 20 || *first.SeatsTotal != 40 {
		t.Errorf("%+v", first)
	}
	if last.Kind != "Lab" || last.DayOfWeek != "Wed" || last.InstructorName != "Примеров В.Г." {
		t.Errorf("%+v", last)
	}
	demo := decode[EnrollmentPreview](s.as(studentTwo).get("/api/courses/CS201/preview?student=" + studentTwo).ok())
	if demo.Lessons == nil || len(demo.Lessons) != 0 {
		t.Errorf("a demo course has an empty list, not null: %+v", demo.Lessons)
	}
}

func TestWspFolderMissingIsFine(t *testing.T) {
	s := newSite(t)
	before := s.number(`SELECT COUNT(*) FROM course`)
	report := loadFolder(t, s, filepath.Join(t.TempDir(), "nothing-here"))
	if report.Found || s.number(`SELECT COUNT(*) FROM course`) != before {
		t.Errorf("%+v", report)
	}
	if n := s.number(`SELECT COUNT(*) FROM wsp_import`); n != 0 {
		t.Error("nothing was imported, so nothing goes to the history")
	}
}

func TestWspFolderWithSomeFilesMissing(t *testing.T) {
	s := newSite(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "news.txt"), []byte("MAY 1, 2026 10:00 0\nПраздник\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	report := loadFolder(t, s, dir)
	if report.News != 1 || report.Courses != 0 || report.Students != 0 {
		t.Errorf("%+v", report)
	}
	if _, err := os.Stat(filepath.Join(dir, "password.txt")); err == nil {
		t.Error("no real students, so no password is needed")
	}
}

func TestLoadingTheFolderTwiceChangesNothing(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	first := loadFolder(t, s, dir)
	count := func() string {
		return fmt.Sprint(s.number(`SELECT COUNT(*) FROM course`), s.number(`SELECT COUNT(*) FROM course_lesson`),
			s.number(`SELECT COUNT(*) FROM instructor`), s.number(`SELECT COUNT(*) FROM enrollment`),
			s.number(`SELECT COUNT(*) FROM news`), s.number(`SELECT COUNT(*) FROM wsp_term_course`))
	}
	before := count()
	second := loadFolder(t, s, dir)
	if count() != before {
		t.Errorf("%s became %s", before, count())
	}
	if first.Instructors != 2 || second.Instructors != 0 {
		t.Errorf("teachers were created again: %+v", second)
	}
}

func TestBrokenFileChangesNothing(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	path := filepath.Join(dir, "students", realStudent+".json")
	if err := os.WriteFile(path, []byte(`{"schedule": [`), 0o600); err != nil {
		t.Fatal(err)
	}
	before := s.number(`SELECT COUNT(*) FROM course`)
	if _, err := ImportWspFolder(context.Background(), s.pool, dir, bcrypt.MinCost); err == nil {
		t.Fatal("a broken file must stop the import")
	}
	if s.number(`SELECT COUNT(*) FROM course`) != before {
		t.Error("the catalog was saved although the import failed")
	}
}

func TestStudentFileMustBeNamedAfterTheStudent(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	students := filepath.Join(dir, "students")
	if err := os.Rename(filepath.Join(students, realStudent+".json"), filepath.Join(students, "somebody.json")); err != nil {
		t.Fatal(err)
	}
	_, err := ImportWspFolder(context.Background(), s.pool, dir, bcrypt.MinCost)
	if err == nil || !strings.Contains(err.Error(), "student ID") {
		t.Errorf("%v", err)
	}
}

func TestTranscriptWithWrongColumnsStopsTheImport(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	path := filepath.Join(dir, "students", realStudent+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(data), `"1,67", "Удовлетворительно"]`, `"1,67"]`, 1)
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ImportWspFolder(context.Background(), s.pool, dir, bcrypt.MinCost); err == nil || !strings.Contains(err.Error(), "columns") {
		t.Errorf("a changed format must not be saved as garbage: %v", err)
	}
}

func TestWspDataSitsNextToTheDemoData(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	before := decode[[]Course](office.get("/api/courses").ok())
	loadFolder(t, s, wspFolder(t))
	after := decode[[]Course](office.get("/api/courses").ok())
	if len(after) != len(before)+5 {
		t.Errorf("%d courses became %d", len(before), len(after))
	}
	for _, course := range before {
		if got := courseOf(t, after, course.CourseCode); got.Slot != course.Slot || got.InstructorName != course.InstructorName {
			t.Errorf("demo course changed: %+v", got)
		}
	}
	s.as(studentOne).enroll(studentOne, "CS101").rejected("already have") // the demo rules still work
	s.as(studentOne).enroll(studentOne, "CS150").rejected("Time conflict")
}

func TestResetLoadsWspDataAgain(t *testing.T) {
	dir := wspFolder(t)
	var s *site
	s = newSiteWith(t, Options{Demo: true, AfterReset: func(ctx context.Context) error {
		_, err := ImportWspFolder(ctx, s.pool, dir, bcrypt.MinCost)
		return err
	}})
	s.as(registrar).post("/api/reset", nil).ok()
	if n := s.number(`SELECT COUNT(*) FROM course WHERE course_code = 'QAT1101'`); n != 1 {
		t.Error("the reset button lost the WSP data")
	}
	asRealStudent(t, s, dir).get("/api/me").ok()
}

func TestFolderImportIsInTheHistory(t *testing.T) {
	s := newSite(t)
	loadFolder(t, s, wspFolder(t))
	history := decode[[]WspImport](s.as(registrar).get("/api/wsp/imports").ok())
	if len(history) != 1 || history[0].Kind != "Folder" || history[0].ImportedBy != wspFolderUser || history[0].Skipped != 2 {
		t.Errorf("%+v", history)
	}
}

// ---------- A real student ----------

func TestRealStudentIsNotOnTheLoginPage(t *testing.T) {
	s := newSite(t)
	loadFolder(t, s, wspFolder(t))
	accounts := decode[[]User](s.browser().get("/api/demo-accounts").ok())
	if len(accounts) != 9 {
		t.Errorf("%d accounts", len(accounts))
	}
	for _, account := range accounts {
		if account.Login == realStudent {
			t.Error("a real account must not be listed")
		}
	}
}

func TestRealStudentDoesNotUseTheDemoPassword(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	loadFolder(t, s, dir)
	s.browser().post("/api/login", map[string]any{"login": realStudent, "password": "demo"}).rejected("Wrong login")
	user := decode[User](asRealStudent(t, s, dir).get("/api/me").ok())
	if user.Name != "Тестова Айгерим" || user.Role != "student" || user.RefID != realStudent {
		t.Errorf("%+v", user)
	}
}

func TestRealPasswordIsPrivateAndStaysTheSame(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	loadFolder(t, s, dir)
	first := passwordIn(t, dir)
	if len(first) < 16 {
		t.Errorf("a weak password of %d characters", len(first))
	}
	info, err := os.Stat(filepath.Join(dir, "password.txt"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("only the owner may read the password: %v, %v", info.Mode(), err)
	}
	loadFolder(t, s, dir)
	if passwordIn(t, dir) != first {
		t.Error("the password changed")
	}
	asRealStudent(t, s, dir)
}

func TestRealStudentGetsAdmissionYearAndNoNameFallsBackToTheID(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	path := filepath.Join(dir, "students", realStudent+".json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(string(data), `"full_name": "Тестова Айгерим",`, "", 1)
	if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	loadFolder(t, s, dir)
	transcript := transcriptOf(asRealStudent(t, s, dir), realStudent)
	if transcript.FullName != realStudent || transcript.AdmissionYear != 2026 {
		t.Errorf("%+v", transcript)
	}
}

func TestStudentsOwnLessonsDecideTheirCourses(t *testing.T) {
	s := newSite(t)
	loadFolder(t, s, wspFolder(t))
	courses := decode[[]Course](s.as(studentOne).get("/api/courses").ok())

	main := courseOf(t, courses, "QAT1101")
	if main.Slot != (Slot{"Thu", "09:00", "10:00"}) || main.Room != "999" || main.InstructorName != "Новый Н.Н." {
		t.Errorf("the student's own lecture must win: %+v", main)
	}
	if main.SeatsTotal != 40 {
		t.Errorf("the seats of the catalog must stay: %d", main.SeatsTotal)
	}
	if practice := courseOf(t, courses, "QAT2202"); practice.Slot != (Slot{"Thu", "15:00", "16:00"}) {
		t.Errorf("%+v", practice)
	}
	created := courseOf(t, courses, "NEW5005")
	if created.Title != "Новый предмет" || created.SeatsTotal != wspDefaultSeats {
		t.Errorf("a subject missing from the catalog is created: %+v", created)
	}
}

func TestOneTeacherIsNotImportedTwice(t *testing.T) {
	s := newSite(t)
	loadFolder(t, s, wspFolder(t))
	if n := s.number(`SELECT COUNT(*) FROM instructor WHERE full_name LIKE 'Примеров%'`); n != 1 {
		t.Errorf("the schedule writes the name with two dots, the catalog with one: %d people", n)
	}
	if name := s.number(`SELECT COUNT(*) FROM instructor WHERE full_name LIKE '%..'`); name != 0 {
		t.Error("a name with two dots was saved")
	}
}

func TestRunningTermBecomesEnrollmentsWithRealCredits(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	loadFolder(t, s, dir)
	mine := decode[[]EnrollmentWithCourse](asRealStudent(t, s, dir).get("/api/students/" + realStudent + "/enrollments").ok())
	if len(mine) != 2 {
		t.Fatalf("%+v", mine)
	}
	credits := map[string]int{}
	for _, row := range mine {
		if row.Status != "Confirmed" {
			t.Errorf("%+v", row)
		}
		credits[row.CourseCode] = row.Course.Credits
	}
	if credits["QAT1101"] != 4 || credits["QAT2202"] != 2 {
		t.Errorf("credits from the transcript: %v", credits)
	}
}

func TestOfficialTranscriptIsShownAsWspPrintsIt(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	loadFolder(t, s, dir)
	transcript := transcriptOf(asRealStudent(t, s, dir), realStudent)

	if transcript.Source != "WSP" || !transcript.CopiedAt.Equal(time.Unix(1790000000, 0)) {
		t.Errorf("the date is when WSP was read, not when the site loaded the file: %+v", transcript)
	}
	if *transcript.GPA != 1.7 || transcript.CreditsEarned != 6 || transcript.CreditsAttempted != 10 ||
		*transcript.ECTSEarned != 10 || *transcript.ECTSAttempted != 16 {
		t.Errorf("totals: %+v", transcript)
	}
	if len(transcript.Terms) != 2 || transcript.Terms[0].Term != "2025-2026 Fall" || transcript.Terms[1].Term != "2025-2026 Spring" {
		t.Fatalf("%+v", transcript.Terms)
	}
	fall := transcript.Terms[0]
	if *fall.GPA != 2.84 || fall.Credits != 6 || *fall.CreditsAttempted != 6 || *fall.ECTSEarned != 10 {
		t.Errorf("%+v", fall)
	}
	course := fall.Courses[0]
	if course.CourseCode != "LAN1198" || course.Title != "Английский язык" || *course.Score != 63.5 ||
		*course.Letter != "C-" || *course.Points != 1.67 || *course.ECTS != 5 || course.Mark != "Удовлетворительно" {
		t.Errorf("%+v", course)
	}
	if spring := transcript.Terms[1]; *spring.GPA != 0 || spring.Credits != 0 || *spring.CreditsAttempted != 4 {
		t.Errorf("a failed term keeps a GPA of zero and still counts as closed: %+v", spring)
	}
}

func TestRunningTermHasScoreSoFarButNoLetter(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	loadFolder(t, s, dir)
	transcript := transcriptOf(asRealStudent(t, s, dir), realStudent)
	if len(transcript.InProgress) != 2 {
		t.Fatalf("each course once, not again from the enrollments: %+v", transcript.InProgress)
	}
	course := transcript.InProgress[0]
	if course.CourseCode != "QAT1101" || *course.Score != 6 || course.Letter != nil || course.Points != nil || course.Credits != 4 {
		t.Errorf("a score of 6 so far must not turn into an F: %+v", course)
	}
}

func TestCourseTakenInThePortalStaysOnTheOfficialTranscript(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	loadFolder(t, s, dir)
	student := asRealStudent(t, s, dir)
	student.enroll(realStudent, "MA201").ok()
	transcript := transcriptOf(student, realStudent)
	if len(transcript.InProgress) != 3 || transcript.InProgress[2].CourseCode != "MA201" {
		t.Errorf("%+v", transcript.InProgress)
	}
}

func TestDemoStudentsKeepTheCountedTranscript(t *testing.T) {
	s := newSite(t)
	loadFolder(t, s, wspFolder(t))
	transcript := transcriptOf(s.as(studentThree), studentThree)
	if transcript.Source != "Portal" || *transcript.GPA != 2.34 || transcript.ECTSEarned != nil {
		t.Errorf("%+v", transcript)
	}
}

func TestOfficialTranscriptIsPrivate(t *testing.T) {
	s := newSite(t)
	loadFolder(t, s, wspFolder(t))
	path := "/api/students/" + realStudent + "/transcript"
	s.browser().get(path).rejected("log in")
	s.as(studentOne).get(path).rejected("Access denied")
	s.as(instructorA).get(path).rejected("Access denied")
	// The office account of the demo has a public password, so it must not see real grades.
	s.as(registrar).get(path).rejected("only the student")
}

// ---------- Rules that changed because of the real data ----------

func TestWeekendCourseWorksLikeAnyOther(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	changeTime(office, "EN101", "Sun", "10:00", "11:00", false).ok()
	s.as(instructorA).get("/api/courses/CS101/class-dates").ok()

	teacher := s.as(instructorB)
	dates := decode[[]string](teacher.get("/api/courses/EN101/class-dates").ok())
	if len(dates) == 0 {
		t.Fatal("no class dates")
	}
	for _, date := range dates {
		day, err := time.Parse("2006-01-02", date)
		if err != nil || day.Weekday() != time.Sunday {
			t.Errorf("%s is not a Sunday", date)
		}
	}

	// Two weekend courses at one time are a real conflict.
	changeTime(office, "CS210", "Sun", "10:00", "11:00", false).ok()
	s.as(studentOne).enroll(studentOne, "CS210").rejected("Time conflict with EN101")
}

func TestTimetableRuleRefusesAnUnknownDay(t *testing.T) {
	changeTime(newSite(t).as(registrar), "MA201", "Xyz", "09:00", "10:00", false).rejected("Sat, Sun")
}

func TestAlternativesAreShortAndStartWithTheSameDepartment(t *testing.T) {
	s := newSite(t)
	s.sql(`INSERT INTO instructor (full_name, email, department) VALUES ('Busy', 'busy@example.com', 'X')`)
	// Eleven courses that sort before CS, and two more of the same department as the rejected one.
	for i := range 11 {
		s.sql(`INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time)
		       VALUES ($1, 'Other', 3, 5, 'Sat', $2::time, $3::time)`,
			fmt.Sprintf("AA%03d", i), fmt.Sprintf("%02d:00", 8+i), fmt.Sprintf("%02d:50", 8+i))
	}
	for i := range 2 {
		s.sql(`INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time)
		       VALUES ($1, 'Same department', 3, 5, 'Sun', $2::time, $3::time)`,
			fmt.Sprintf("CS9%02d", i), fmt.Sprintf("%02d:00", 8+i), fmt.Sprintf("%02d:50", 8+i))
	}
	answer := s.as(studentOne).enroll(studentOne, "CS150").rejected("Time conflict")
	alternatives := decode[struct {
		Alternatives []Course `json:"alternatives"`
	}](answer).Alternatives
	if len(alternatives) != alternativesLimit {
		t.Fatalf("%d alternatives", len(alternatives))
	}
	if !strings.HasPrefix(alternatives[0].CourseCode, "CS") {
		t.Errorf("first came %s", alternatives[0].CourseCode)
	}
	if strings.HasPrefix(alternatives[alternativesLimit-1].CourseCode, "CS") {
		t.Errorf("other departments must fill the rest: %s", alternatives[alternativesLimit-1].CourseCode)
	}
}

func TestCourseDepartment(t *testing.T) {
	for code, want := range map[string]string{"CS101": "CS", "CSCI3237": "CSCI", "MNG1317E": "MNG", "": "", "ABC": "ABC"} {
		if got := courseDepartment(code); got != want {
			t.Errorf("%q: got %q", code, got)
		}
	}
}

// ---------- News from WSP on the site ----------

func importNews(c *client, text string, dryRun bool) wspReport {
	c.t.Helper()
	return decode[wspReport](c.post("/api/wsp/news", map[string]any{"text": text, "dry_run": dryRun}).ok())
}

const newsPage = "Жаңалықтар\nNOVEMBER 3, 2026    09:05     0\nОТМЕНА ЗАНЯТИЙ\nТекст\nOCTOBER 30, 2026    11:16     2\nInformation\n"

func TestNewsFileIsLoaded(t *testing.T) {
	s := newSite(t)
	report := loadFolder(t, s, wspFolder(t))
	if report.News != 4 {
		t.Fatalf("%+v", report)
	}
	news := decode[[]News](s.as(studentOne).get("/api/news").ok())
	titles := []string{}
	for _, item := range news {
		if item.Source == "WSP" {
			titles = append(titles, item.Title)
		}
	}
	if len(titles) != 4 || titles[0] != "ОТМЕНА ЗАНЯТИЙ" {
		t.Errorf("%v", titles)
	}
}

func TestWspNewsReachesEverybody(t *testing.T) {
	s := newSite(t)
	importNews(s.as(registrar), newsPage, false)
	item := decode[[]News](s.as(studentOne).get("/api/news?category=Cancellation").ok())[0] // the newest
	if item.Source != "WSP" || item.Author != "WSP" || item.Title != "ОТМЕНА ЗАНЯТИЙ" || item.Body != "Текст" {
		t.Errorf("%+v", item)
	}
	if want := time.Date(2026, 11, 3, 9, 5, 0, 0, almaty); !item.CreatedAt.Equal(want) {
		t.Errorf("the date of WSP must be kept: %v", item.CreatedAt)
	}
}

func TestWspNewsSortsByItsOwnDate(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	office.post("/api/news", map[string]any{"title": "Fresh", "body": "Written today", "category": "General"}).ok()
	importNews(office, newsPage, false)
	s.sql(`UPDATE news SET pinned = FALSE`)
	news := decode[[]News](office.get("/api/news").ok())
	for i := 1; i < len(news); i++ {
		if news[i-1].CreatedAt.Before(news[i].CreatedAt) {
			t.Errorf("not newest first: %v before %v", news[i-1].CreatedAt, news[i].CreatedAt)
		}
	}
}

func TestWspNewsCheckSavesNothing(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	before := s.number(`SELECT COUNT(*) FROM news`)
	report := importNews(office, newsPage, true)
	if report.Created != 2 {
		t.Fatalf("the check must say what would happen: %+v", report)
	}
	if s.number(`SELECT COUNT(*) FROM news`) != before {
		t.Error("a check must not save anything")
	}
	if len(decode[[]WspImport](office.get("/api/wsp/imports").ok())) != 0 {
		t.Error("a check is not an import")
	}
}

func TestWspNewsImportedTwiceIsOneCopy(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	importNews(office, newsPage, false)
	second := importNews(office, newsPage, false)
	if second.Created != 0 || second.Unchanged != 2 {
		t.Errorf("%+v", second)
	}
	history := decode[[]WspImport](office.get("/api/wsp/imports").ok())
	if len(history) != 2 || history[0].Kind != "News" {
		t.Errorf("%+v", history)
	}
	log := decode[[]LogRow](office.get("/api/registrar-log").ok())
	if log[0].Action != "WSP import" || !strings.Contains(log[0].Details, "News") {
		t.Errorf("%+v", log[0])
	}
}

func TestWspNewsSkipsWhatCannotBeSaved(t *testing.T) {
	office := newSite(t).as(registrar)
	page := "MAY 1, 2026 10:00 0\n" + strings.Repeat("Т", 161) + "\nMAY 2, 2026 10:00 0\n"
	report := importNews(office, page, false)
	if report.Skipped != 2 || !strings.Contains(report.Results[0].Note, "160") || !strings.Contains(report.Results[1].Note, "no title") {
		t.Errorf("%+v", report)
	}
}

func TestWspNewsNeedsDateLines(t *testing.T) {
	office := newSite(t).as(registrar)
	office.post("/api/wsp/news", map[string]any{"text": "just some text"}).rejected("No news was found")
	office.post("/api/wsp/news", map[string]any{"text": ""}).rejected("No news was found")
}

func TestOnlyTheOfficeImportsNews(t *testing.T) {
	s := newSite(t)
	body := map[string]any{"text": newsPage}
	s.as(studentOne).post("/api/wsp/news", body).rejected("Access denied")
	s.as(instructorA).post("/api/wsp/news", body).rejected("Access denied")
	s.browser().post("/api/wsp/news", body).rejected("log in")
}

func TestWspNewsCanBeRemovedButNotEdited(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	importNews(office, newsPage, false)
	item := decode[[]News](office.get("/api/news?category=Cancellation").ok())[0]
	path := "/api/news/" + itoa(item.NewsID)
	office.put(path, map[string]any{"title": "Changed", "body": "Changed", "category": "General"}).rejected("cannot be edited")
	office.delete(path).ok()
}

func TestNewsWrittenHereStillNeedsText(t *testing.T) {
	s := newSite(t)
	if _, err := s.pool.Exec(context.Background(), `INSERT INTO news (title, body, author) VALUES ('T', '  ', 'A')`); err == nil {
		t.Error("the database accepted news without text")
	}
}

// ---------- The new tables protect themselves too ----------

func TestDatabaseRefusesBadWspRows(t *testing.T) {
	s := newSite(t)
	loadFolder(t, s, wspFolder(t))
	for name, statement := range map[string]string{
		"lesson on unknown day":          `INSERT INTO course_lesson (course_code, kind, day_of_week, start_time, end_time) VALUES ('CS101', 'Lab', 'Xyz', '10:00', '11:00')`,
		"lesson ending before it starts": `INSERT INTO course_lesson (course_code, kind, day_of_week, start_time, end_time) VALUES ('CS101', 'Lab', 'Mon', '11:00', '10:00')`,
		"lesson of unknown course":       `INSERT INTO course_lesson (course_code, kind, day_of_week, start_time, end_time) VALUES ('ZZ999', 'Lab', 'Mon', '10:00', '11:00')`,
		"negative seats":                 `UPDATE course_lesson SET seats_total = -1`,
		"second copy of WSP news":        `INSERT INTO news (title, body, author, source, created_at) SELECT title, body, author, source, created_at FROM news WHERE source = 'WSP' LIMIT 1`,
		"unknown news source":            `UPDATE news SET source = 'Blog'`,
		"record of unknown student":      `INSERT INTO wsp_record VALUES ('99B999999', 1, 1, 1, 1, 2.0)`,
		"GPA over 4":                     `UPDATE wsp_record SET gpa = 4.5`,
		"term of no record":              `INSERT INTO wsp_term (student_id, term_no, term) VALUES ('25B000101', 0, 'x')`,
		"score over 100":                 `UPDATE wsp_term_course SET score = 101`,
		"points over 4":                  `UPDATE wsp_term_course SET points = 4.5`,
		"course of no term":              `INSERT INTO wsp_term_course (student_id, term_no, position, course_code, title, credits, ects) VALUES ('26B000999', 77, 0, 'X', 'X', 1, 1)`,
		"unknown import kind":            `INSERT INTO wsp_import (kind, imported_by, lines, created, updated, unchanged, skipped) VALUES ('Other', 'x', 0, 0, 0, 0, 0)`,
	} {
		if _, err := s.pool.Exec(context.Background(), statement); err == nil {
			t.Errorf("%s: the database accepted it", name)
		}
	}
}

func TestDeletingARealStudentRemovesTheirRecord(t *testing.T) {
	s := newSite(t)
	loadFolder(t, s, wspFolder(t))
	s.sql(`DELETE FROM enrollment WHERE student_id = $1`, realStudent)
	s.sql(`DELETE FROM student WHERE student_id = $1`, realStudent)
	for _, table := range []string{"wsp_record", "wsp_term", "wsp_term_course", "user_account"} {
		if n := s.number(`SELECT COUNT(*) FROM ` + table + ` WHERE student_id = '` + realStudent + `'`); n != 0 {
			t.Errorf("%s still has %d rows", table, n)
		}
	}
}
