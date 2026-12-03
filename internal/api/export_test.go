package api

import (
	"bytes"
	"encoding/csv"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// Tests for the CSV files: the format that Excel in Kazakhstan and Russia opens,
// the column names in three languages, the data of every file, and who may
// download which file.

// byteOrderMark starts every CSV file, so Excel reads it as UTF-8.
const byteOrderMark = "\xEF\xBB\xBF"

// fileAnswer is a download with its headers.
type fileAnswer struct {
	t      *testing.T
	status int
	header http.Header
	body   []byte
}

// file downloads an address in a language ("" is English), as Api.download does.
func (c *client) file(path, lang string) fileAnswer {
	c.t.Helper()
	request, err := http.NewRequest(http.MethodGet, c.site.url+path, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	if lang != "" {
		request.Header.Set("X-Language", lang)
	}
	response, err := c.http.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return fileAnswer{t: c.t, status: response.StatusCode, header: response.Header, body: body}
}

// rows checks that the answer is a CSV file and reads it back with encoding/csv.
func (f fileAnswer) rows() [][]string {
	f.t.Helper()
	if f.status != http.StatusOK {
		f.t.Fatalf("status %d: %s", f.status, f.body)
	}
	if f.header.Get("Content-Type") != "text/csv; charset=utf-8" ||
		!strings.HasPrefix(f.header.Get("Content-Disposition"), "attachment; filename=") {
		f.t.Fatalf("not a download: %v", f.header)
	}
	if !bytes.HasPrefix(f.body, []byte(byteOrderMark)) {
		f.t.Fatalf("no byte order mark: %q", f.body[:min(20, len(f.body))])
	}
	reader := csv.NewReader(bytes.NewReader(f.body[len(byteOrderMark):]))
	reader.Comma = ';'
	rows, err := reader.ReadAll()
	if err != nil {
		f.t.Fatalf("not a valid CSV file: %v\n%s", err, f.body)
	}
	return rows
}

func (f fileAnswer) refused(text string) {
	f.t.Helper()
	answer := reply{t: f.t, status: f.status, body: f.body}
	answer.rejected(text)
}

func rowOf(t *testing.T, rows [][]string, first string) []string {
	t.Helper()
	for _, row := range rows {
		if len(row) > 0 && row[0] == first {
			return row
		}
	}
	t.Fatalf("no row starts with %q in %v", first, rows)
	return nil
}

// ---------- The format ----------

func TestCSVFormatForExcel(t *testing.T) {
	file := &csvFile{name: "test.csv", rows: [][]string{
		{"Code", "Title"},
		{"CS101", `Intro; "basics"`},
		{"MA201", "Line one\nline two"},
		{"KZ101", "Қазақ тілі; Русский"},
		{"EN101", "plain"},
	}}
	got := string(file.bytes())
	want := byteOrderMark + "Code;Title\r\n" +
		`CS101;"Intro; ""basics"""` + "\r\n" +
		"MA201;\"Line one\r\nline two\"\r\n" +
		"KZ101;\"Қазақ тілі; Русский\"\r\n" +
		"EN101;plain\r\n"
	if got != want {
		t.Errorf("got\n%q\nwant\n%q", got, want)
	}

	// The file reads back to the same cells, as RFC 4180 promises.
	reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(got, byteOrderMark)))
	reader.Comma = ';'
	back, err := reader.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.EqualFunc(back, file.rows, slices.Equal[[]string]) {
		t.Errorf("read back %q", back)
	}
}

func TestCSVCellsForExcel(t *testing.T) {
	for text, want := range map[string]string{
		"=HYPERLINK(\"x\")": "'=HYPERLINK(\"x\")", // a formula is shown as text, not run
		"+7 701 000 00 00":  "'+7 701 000 00 00",
		"@SUM(A1)":          "'@SUM(A1)",
		"-cmd":              "'-cmd",
		"\t=1+1":            "'\t=1+1",
		"-105":              "-105", // a number is not a formula
		"-1,5":              "-1,5",
		"Test Student One":  "Test Student One",
		"":                  "",
	} {
		if got := csvText(text); got != want {
			t.Errorf("csvText(%q) = %q, want %q", text, got, want)
		}
	}
	for value, want := range map[float64]string{4.5: "4,5", 85: "85", -1.5: "-1,5", 3.05: "3,05"} {
		if got := csvNumber(value); got != want {
			t.Errorf("csvNumber(%v) = %q, want %q", value, got, want)
		}
	}
}

// ---------- The files ----------

func TestExportCoursesInThreeLanguages(t *testing.T) {
	one := newSite(t).as(studentOne)
	answer := one.file("/api/export/courses", "")
	if disposition := answer.header.Get("Content-Disposition"); disposition != `attachment; filename=courses-2026-11-06.csv` {
		t.Errorf("%q", disposition)
	}
	english := answer.rows()
	if strings.Join(english[0], ";") != "Code;Title;Credits;Day;Start;End;Room;Instructor;Seats;Free seats;Prerequisites" {
		t.Errorf("%q", english[0])
	}
	if len(english) != 9 {
		t.Errorf("8 courses and the header, got %d rows", len(english))
	}
	if row := rowOf(t, english, "CS201"); strings.Join(row, ";") != "CS201;Data Structures;3;Wed;10:00;11:30;301;Test Instructor A;25;25;CS101" {
		t.Errorf("%q", row)
	}

	russian := one.file("/api/export/courses", "ru").rows()
	if strings.Join(russian[0], ";") != "Код;Название;Кредиты;День;Начало;Конец;Аудитория;Преподаватель;Места;Свободные места;Пререквизиты" {
		t.Errorf("%q", russian[0])
	}
	if row := rowOf(t, russian, "CS101"); row[3] != "Пн" || row[9] != "0" {
		t.Errorf("the day in Russian, CS101 is full: %q", row)
	}

	kazakh := one.file("/api/export/courses", "kk").rows()
	if kazakh[0][0] != "Код" || kazakh[0][1] != "Атауы" || kazakh[0][9] != "Бос орындар" {
		t.Errorf("%q", kazakh[0])
	}
	if row := rowOf(t, kazakh, "MA201"); row[3] != "Сс" {
		t.Errorf("Tuesday in Kazakh: %q", row)
	}
}

func TestExportCourseWithoutInstructorAndCyrillicTitle(t *testing.T) {
	s := newSite(t)
	s.sql(`INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time, room)
	       VALUES ('KAZ101', 'Қазақ тілі; деңгей "А1"', 2, 10, 'Sat', '09:00', '10:00', '')`)
	rows := s.as(registrar).file("/api/export/courses", "ru").rows()
	row := rowOf(t, rows, "KAZ101")
	if row[1] != `Қазақ тілі; деңгей "А1"` || row[3] != "Сб" || row[7] != "Не назначен" {
		t.Errorf("%q", row)
	}
}

func TestExportEnrollmentsUsesTheSearchFilters(t *testing.T) {
	office := newSite(t).as(registrar)
	all := office.file("/api/export/enrollments?student=&course=", "").rows()
	if len(all) != 13 || strings.Join(all[0], ";") != "Student ID;Full name;Course;Title;Attempt;Enrolled on;Status" {
		t.Errorf("12 enrollments and the header: %q", all)
	}

	answer := office.file("/api/export/enrollments?student=25B000101&course=", "ru")
	if !strings.Contains(answer.header.Get("Content-Disposition"), "enrollments-25B000101-2026-11-06.csv") {
		t.Errorf("%q", answer.header.Get("Content-Disposition"))
	}
	rows := answer.rows()
	if len(rows) != 4 {
		t.Fatalf("Student One has 3 enrollments: %q", rows)
	}
	for _, row := range rows[1:] {
		if row[0] != studentOne {
			t.Errorf("%q", row)
		}
	}
	if row := rowOf(t, rows[1:], studentOne); row[2] != "CS101" || row[6] != "подтверждена" {
		t.Errorf("the status in Russian: %q", row)
	}

	course := office.file("/api/export/enrollments?student=&course=CS101", "").rows()
	if len(course) != 3 || course[1][2] != "CS101" || course[2][2] != "CS101" {
		t.Errorf("%q", course)
	}
	office.file("/api/export/enrollments?student=bad", "").refused("Invalid student ID")
}

func TestExportReports(t *testing.T) {
	office := newSite(t).as(registrar)
	seats := office.file("/api/export/free-seats", "").rows()
	report := decode[[]SeatRow](office.get("/api/reports/free-seats").ok())
	if len(seats) != len(report)+1 || strings.Join(seats[0], ";") != "Code;Title;Total seats;Confirmed enrollments;Free seats" {
		t.Fatalf("%q", seats)
	}
	for i, row := range report {
		if seats[i+1][0] != row.CourseCode || seats[i+1][4] != itoa(row.FreeSeats) {
			t.Errorf("row %d: %q, report %+v", i, seats[i+1], row)
		}
	}

	risks := office.file("/api/export/attendance-risk", "").rows()
	if len(risks) != 2 {
		t.Fatalf("%q", risks)
	}
	if strings.Join(risks[1], ";") != "25B000103;Test Student Four;MA201;Calculus II;4,5;6;1,5;Half of the limit used" {
		t.Errorf("%q", risks[1])
	}
	if russian := office.file("/api/export/attendance-risk", "ru").rows(); russian[1][7] != "Использована половина лимита" ||
		russian[0][4] != "Пропущено часов" {
		t.Errorf("%q", russian)
	}
}

func TestExportRosterOfOwnCourse(t *testing.T) {
	teacher := newSite(t).as(instructorB)
	answer := teacher.file("/api/export/courses/MA201/roster", "")
	if !strings.Contains(answer.header.Get("Content-Disposition"), "roster-MA201-2026-11-06.csv") {
		t.Errorf("%q", answer.header.Get("Content-Disposition"))
	}
	rows := answer.rows()
	if strings.Join(rows[0], ";") != "Student ID;Full name;Status;Attempt;1st attestation;2nd attestation;Final exam;Total;Letter;Attendance, %;Missed hours;Absence limit, hours;Hours left;Attendance status" {
		t.Errorf("%q", rows[0])
	}
	if row := rowOf(t, rows, studentThree); strings.Join(row, ";") != "24B000105;Test Student Three;Confirmed;1;22;21;;43;;100;0;6;6;Within the limit" {
		t.Errorf("%q", row)
	}
	if row := rowOf(t, rows, studentFour); strings.Join(row, ";") != "25B000103;Test Student Four;Confirmed;1;;;;;;25;4,5;6;1,5;Half of the limit used" {
		t.Errorf("no score yet: %q", row)
	}
}

func TestExportTranscript(t *testing.T) {
	s := newSite(t)
	rows := s.as(studentThree).file("/api/export/students/"+studentThree+"/transcript", "ru").rows()
	if strings.Join(rows[0], ";") != "Семестр;Код;Название;Кредиты;Балл;Буквенная оценка;Примечание" {
		t.Errorf("%q", rows[0])
	}
	terms := []string{}
	for _, row := range rows[1:5] {
		terms = append(terms, row[0]+" "+row[1])
	}
	if strings.Join(terms, ", ") != "2025 весна CS110, 2025 осень EN101, 2025 осень PH110, Текущий семестр MA201" {
		t.Errorf("%v", terms)
	}
	if row := rowOf(t, rows, "GPA"); row[1] != "2,34" {
		t.Errorf("(2*2.67 + 2*3.33 + 4*1.67) / 8 = 2,34: %q", row)
	}
	if row := rowOf(t, rows, "Кредитов засчитано"); row[1] != "8" {
		t.Errorf("%q", row)
	}
	if row := rowOf(t, rows, "ID студента"); row[1] != studentThree {
		t.Errorf("%q", row)
	}
	for _, row := range rows {
		if len(row) != len(rows[0]) {
			t.Errorf("every line has the same number of fields: %q", row)
		}
	}
}

func TestExportTranscriptShowsRetakes(t *testing.T) {
	s := newSite(t)
	four := s.as(studentFour)
	retake := decode[Enrollment](four.enroll(studentFour, "CS110").ok())
	teacher := s.as(instructorA)
	teacher.put("/api/enrollments/"+itoa(retake.EnrollmentID)+"/grade", map[string]any{"attestation1": 27, "attestation2": 26, "final_exam": 32}).ok()
	teacher.post("/api/courses/CS110/publish-grades", nil).ok()

	rows := four.file("/api/export/students/"+studentFour+"/transcript", "").rows()
	notes := []string{}
	for _, row := range rows[1:] {
		if row[1] == "CS110" {
			notes = append(notes, row[0]+": "+row[4]+" "+row[6])
		}
	}
	if strings.Join(notes, " | ") != "2026 Spring: 52 Replaced by retake | 2026 Fall: 85 Retake 2" {
		t.Errorf("%v", notes)
	}
	if kazakh := four.file("/api/export/students/"+studentFour+"/transcript", "kk").rows(); kazakh[2][0] != "2026 күз" ||
		kazakh[1][6] != "Қайта тапсырумен ауыстырылды" || kazakh[2][6] != "Қайта тапсыру 2" {
		t.Errorf("%q", kazakh[:3])
	}
}

// The official record of a real student: only the student downloads it, with the
// numbers of WSP.
func TestExportOfficialTranscriptOnlyForTheStudent(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	loadFolder(t, s, dir)
	s.as(registrar).file("/api/export/students/"+realStudent+"/transcript", "").refused("only the student can open it")

	rows := asRealStudent(t, s, dir).file("/api/export/students/"+realStudent+"/transcript", "").rows()
	if strings.Join(rows[0], ";") != "Term;Code;Title;Credits;ECTS;Score;Letter;Points;Mark" {
		t.Errorf("%q", rows[0])
	}
	transcript := transcriptOf(asRealStudent(t, s, dir), realStudent)
	if row := rowOf(t, rows, "GPA"); row[1] != csvNumber(*transcript.GPA) {
		t.Errorf("%q, GPA %v", row, *transcript.GPA)
	}
	if row := rowOf(t, rows, "ECTS earned"); row[1] != itoa(*transcript.ECTSEarned) {
		t.Errorf("%q", row)
	}
}

// ---------- Who may download what ----------

func TestExportAccess(t *testing.T) {
	s := newSite(t)
	browsers := map[string]*client{"": s.browser()}
	for _, login := range []string{studentOne, instructorA, instructorB, registrar} {
		browsers[login] = s.as(login)
	}
	for _, check := range []struct {
		login, path string
		status      int
	}{
		{"", "/api/export/courses", 401},
		{studentOne, "/api/export/courses", 200},
		{instructorA, "/api/export/courses", 200},
		{registrar, "/api/export/courses", 200},

		{studentOne, "/api/export/enrollments", 403},
		{instructorA, "/api/export/enrollments", 403},
		{registrar, "/api/export/enrollments", 200},
		{studentOne, "/api/export/free-seats", 403},
		{instructorA, "/api/export/free-seats", 403},
		{registrar, "/api/export/free-seats", 200},
		{studentOne, "/api/export/attendance-risk", 403},
		{instructorA, "/api/export/attendance-risk", 403},
		{registrar, "/api/export/attendance-risk", 200},

		{instructorA, "/api/export/courses/CS101/roster", 200},
		{instructorB, "/api/export/courses/CS101/roster", 403}, // not his course
		{studentOne, "/api/export/courses/CS101/roster", 403},
		{registrar, "/api/export/courses/CS101/roster", 403},
		{instructorA, "/api/export/courses/ZZ999/roster", 404},

		{studentOne, "/api/export/students/" + studentOne + "/transcript", 200},
		{studentOne, "/api/export/students/" + studentTwo + "/transcript", 403},
		{instructorA, "/api/export/students/" + studentOne + "/transcript", 403},
		{registrar, "/api/export/students/" + studentOne + "/transcript", 200},
		{registrar, "/api/export/students/99B999999/transcript", 404},
		{"", "/api/export/students/" + studentOne + "/transcript", 401},

		{registrar, "/api/admin/import/sample/students", 200},
		{registrar, "/api/admin/import/sample/instructors", 200},
		{studentOne, "/api/admin/import/sample/students", 403},
		{instructorA, "/api/admin/import/sample/instructors", 403},
	} {
		answer := browsers[check.login].file(check.path, "")
		if answer.status != check.status {
			t.Errorf("%s %s: %d, want %d: %s", check.login, check.path, answer.status, check.status, answer.body)
		}
		if check.status != 200 && answer.header.Get("Content-Type") != "application/json; charset=utf-8" {
			t.Errorf("%s %s: a refusal is a JSON message for the page: %v", check.login, check.path, answer.header)
		}
	}
}

func TestRefusedExportSpeaksTheLanguage(t *testing.T) {
	answer := newSite(t).as(studentOne).file("/api/export/students/"+studentTwo+"/transcript", "ru")
	answer.refused("Доступ запрещён: студент видит только свои данные.")
}

// Every column name and every word the files translate has a Russian and a Kazakh
// text. TestEveryMessageHasARussianTranslation does not see them, because they are
// not messages of errors.
func TestEveryCSVTextHasBothTranslations(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	loadFolder(t, s, dir)
	texts := []string{"Not assigned", "Within the limit", "Half of the limit used", "Over the limit",
		"Current term", "Replaced by retake", "Retake %d", "%s Fall", "%s Spring", "%s Summer",
		"Student ID", "Full name", "GPA", "Credits earned", "Credits attempted", "ECTS earned", "ECTS attempted"}
	for login, paths := range map[string][]string{
		registrar: {"/api/export/courses", "/api/export/enrollments", "/api/export/free-seats",
			"/api/export/attendance-risk", "/api/export/students/" + studentOne + "/transcript"},
		instructorA: {"/api/export/courses/CS101/roster"},
	} {
		browser := s.as(login)
		for _, path := range paths {
			texts = append(texts, browser.file(path, "").rows()[0]...)
		}
	}
	texts = append(texts, asRealStudent(t, s, dir).file("/api/export/students/"+realStudent+"/transcript", "").rows()[0]...)

	inCatalog := func(catalog [][2]string, text string) bool {
		return slices.ContainsFunc(catalog, func(pair [2]string) bool { return pair[0] == text })
	}
	for _, text := range texts {
		if !inCatalog(russianCatalog, text) {
			t.Errorf("no Russian text for %q", text)
		}
		if !inCatalog(kazakhCatalog, text) {
			t.Errorf("no Kazakh text for %q", text)
		}
	}
}
