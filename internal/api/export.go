package api

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"
)

// Export to files. Excel in Kazakhstan and Russia opens a CSV file straight away
// when the file is UTF-8 with a byte order mark and has ; between the columns,
// because the comma is the decimal separator there. Lines end with CRLF, and
// quoting follows RFC 4180, which encoding/csv does: a cell with ; or " or a line
// break is put in quotes, and a " inside is doubled. The column names come in the
// language of the page; days and statuses too, as in the messages.

// csvFile is a table that is sent as a CSV file. The first row is the header.
type csvFile struct {
	name string
	rows [][]string
}

// newCSV starts a file whose header is translated into the language of the request.
func newCSV(c *call, name string, header ...string) *csvFile {
	row := make([]string, len(header))
	for i, title := range header {
		row[i] = translate(c.lang(), title)
	}
	return &csvFile{name: name, rows: [][]string{row}}
}

func (f *csvFile) add(cells ...string) { f.rows = append(f.rows, cells) }

// addPair adds a line of two cells, "label; value", padded to the width of the
// header, so that every line has the same number of fields.
func (f *csvFile) addPair(label, value string) {
	row := make([]string, len(f.rows[0]))
	row[0], row[1] = label, value
	f.add(row...)
}

// bytes writes the file: a byte order mark, then the rows.
func (f *csvFile) bytes() []byte {
	var body bytes.Buffer
	body.WriteString("\uFEFF")
	writer := csv.NewWriter(&body)
	writer.Comma = ';'
	writer.UseCRLF = true
	writer.WriteAll(f.rows) // a bytes.Buffer does not fail
	return body.Bytes()
}

// send answers with the file. The browser saves it under its name.
func (f *csvFile) send(w http.ResponseWriter) {
	body := f.bytes()
	header := w.Header()
	header.Set("Content-Type", "text/csv; charset=utf-8")
	header.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": f.name}))
	header.Set("Cache-Control", "no-store") // personal data: no copies in caches
	header.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	w.Write(body)
}

// csvText guards text against formula injection: Excel runs a cell that starts
// with = + - @ (or a tab or CR before them) as a formula, so such text gets an
// apostrophe in front. A number like -105 is not a formula and stays as it is.
func csvText(text string) string {
	if text == "" || !strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return text
	}
	if _, err := strconv.ParseFloat(strings.Replace(text, ",", ".", 1), 64); err == nil {
		return text
	}
	return "'" + text
}

// csvNumber writes a number with a decimal comma, which Excel in Kazakhstan and
// Russia reads as a number. With a point, 4.5 would become the date 4 May there.
func csvNumber(value float64) string {
	return strings.Replace(strconv.FormatFloat(value, 'f', -1, 64), ".", ",", 1)
}

func csvOptional(value *float64) string {
	if value == nil {
		return ""
	}
	return csvNumber(*value)
}

func csvOptionalInt(value *int) string {
	if value == nil {
		return ""
	}
	return strconv.Itoa(*value)
}

func csvOptionalText(value *string) string {
	if value == nil {
		return ""
	}
	return csvText(*value)
}

// csvWord translates a value that comes from data, a day or a status, the way the
// messages of the server do.
func csvWord(lang, value string) string {
	if l := languages[lang]; l != nil {
		if word, known := l.words[value]; known {
			return word
		}
	}
	return value
}

// attendanceStatusText names a status of the absence limit, as the pages do.
var attendanceStatusText = map[string]string{
	"ok": "Within the limit", "warning": "Half of the limit used", "over": "Over the limit",
}

// termName translates the season in a term name: 2025-2026 Fall.
func termName(lang, term string) string {
	for _, season := range []string{"Fall", "Spring", "Summer"} {
		if year, found := strings.CutSuffix(term, " "+season); found {
			return translate(lang, year+" "+season)
		}
	}
	return term
}

// fileName is a name that says what is in the file and when it was made.
func (s *Server) fileName(parts ...string) string {
	return strings.Join(append(parts, s.today()), "-") + ".csv"
}

// ---------- The files ----------

// exportCourses is the course catalog, for everybody who sees the Courses page.
func (s *Server) exportCourses(c *call) (any, error) {
	courses, err := allCourses(c.ctx(), s.db)
	if err != nil {
		return nil, err
	}
	courses = inLanguage(c.ctx(), courses)
	lang := c.lang()
	file := newCSV(c, s.fileName("courses"), "Code", "Title", "Credits", "Day", "Start", "End", "Room",
		"Instructor", "Seats", "Free seats", "Prerequisites")
	for _, course := range courses {
		required := make([]string, len(course.Prerequisites))
		for i, prerequisite := range course.Prerequisites {
			required[i] = prerequisite.CourseCode
		}
		instructor := course.InstructorName
		if course.InstructorID == nil {
			instructor = translate(lang, "Not assigned")
		}
		file.add(course.CourseCode, csvText(course.Title), strconv.Itoa(course.Credits), csvWord(lang, course.DayOfWeek),
			course.StartTime, course.EndTime, csvText(course.Room), csvText(instructor), strconv.Itoa(course.SeatsTotal),
			strconv.Itoa(course.FreeSeats), strings.Join(required, ", "))
	}
	return file, nil
}

// exportEnrollments is the registrar's search of enrollments, with its filters.
func (s *Server) exportEnrollments(c *call) (any, error) {
	rows, err := s.findEnrollments(c)
	if err != nil {
		return nil, err
	}
	rows = inLanguage(c.ctx(), rows)
	parts := []string{"enrollments"}
	if student := c.r.URL.Query().Get("student"); student != "" {
		parts = append(parts, student) // findEnrollments has checked the format
	}
	if course := c.r.URL.Query().Get("course"); courseCodePattern.MatchString(course) {
		parts = append(parts, course)
	}
	lang := c.lang()
	file := newCSV(c, s.fileName(parts...), "Student ID", "Full name", "Course", "Title", "Attempt", "Enrolled on", "Status")
	for _, row := range rows {
		file.add(row.StudentID, csvText(row.FullName), row.CourseCode, csvText(row.Title), strconv.Itoa(row.Attempt),
			row.EnrollDate, csvWord(lang, row.Status))
	}
	return file, nil
}

// exportFreeSeats is the free seats report.
func (s *Server) exportFreeSeats(c *call) (any, error) {
	rows, err := freeSeatsReport(c.ctx(), s.db)
	if err != nil {
		return nil, err
	}
	rows = inLanguage(c.ctx(), rows)
	file := newCSV(c, s.fileName("free-seats"), "Code", "Title", "Total seats", "Confirmed enrollments", "Free seats")
	for _, row := range rows {
		file.add(row.CourseCode, csvText(row.Title), strconv.Itoa(row.SeatsTotal), strconv.Itoa(row.Confirmed),
			strconv.Itoa(row.FreeSeats))
	}
	return file, nil
}

// exportAttendanceRisk is the report of students at risk of the absence limit.
func (s *Server) exportAttendanceRisk(c *call) (any, error) {
	risks, err := attendanceRisks(c.ctx(), s.db)
	if err != nil {
		return nil, err
	}
	risks = inLanguage(c.ctx(), risks)
	lang := c.lang()
	file := newCSV(c, s.fileName("attendance-risk"), "Student ID", "Full name", "Course", "Title", "Missed hours",
		"Absence limit, hours", "Hours left", "Attendance status")
	for _, row := range risks {
		file.add(row.StudentID, csvText(row.FullName), row.CourseCode, csvText(row.Title),
			csvNumber(row.Attendance.AbsentHours), strconv.Itoa(row.Attendance.LimitHours),
			csvNumber(row.Attendance.HoursLeft), translate(lang, attendanceStatusText[row.Attendance.Status]))
	}
	return file, nil
}

// exportRoster is one course's students with attendance and grade, for its instructor.
func (s *Server) exportRoster(c *call) (any, error) {
	course, err := requireOwnCourse(c.ctx(), s.db, c.user, c.r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	students, err := rosterOf(c.ctx(), s.db, course.CourseCode)
	if err != nil {
		return nil, err
	}
	students = inLanguage(c.ctx(), students)
	lang := c.lang()
	file := newCSV(c, s.fileName("roster", course.CourseCode), "Student ID", "Full name", "Status", "Attempt",
		"1st attestation", "2nd attestation", "Final exam", "Total", "Letter",
		"Attendance, %", "Missed hours", "Absence limit, hours", "Hours left", "Attendance status")
	for _, student := range students {
		file.add(student.StudentID, csvText(student.FullName), csvWord(lang, student.Status), strconv.Itoa(student.Attempt),
			csvOptional(student.Attestation1), csvOptional(student.Attestation2), csvOptional(student.FinalExam),
			csvOptional(student.Score), csvOptionalText(student.Letter), csvOptionalInt(student.AttendancePercent),
			csvNumber(student.Attendance.AbsentHours), strconv.Itoa(student.Attendance.LimitHours),
			csvNumber(student.Attendance.HoursLeft), translate(lang, attendanceStatusText[student.Attendance.Status]))
	}
	return file, nil
}

// exportTranscript is a student's transcript, with the same access rules as the
// page: the student, or the office for students without an official WSP record.
// A line per course, then the totals.
func (s *Server) exportTranscript(c *call) (any, error) {
	transcript, err := s.transcriptOf(c.ctx(), c.user, c.r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	transcript = inLanguage(c.ctx(), transcript)
	lang := c.lang()
	official := transcript.Source == "WSP"
	header := []string{"Term", "Code", "Title", "Credits", "Score", "Letter", "Note"}
	if official {
		header = []string{"Term", "Code", "Title", "Credits", "ECTS", "Score", "Letter", "Points", "Mark"}
	}
	file := newCSV(c, s.fileName("transcript", transcript.StudentID), header...)
	addCourse := func(term string, course TranscriptCourse) {
		if official {
			file.add(term, course.CourseCode, csvText(course.Title), strconv.Itoa(course.Credits), csvOptionalInt(course.ECTS),
				csvOptional(course.Score), csvOptionalText(course.Letter), csvOptional(course.Points), csvText(course.Mark))
			return
		}
		note := ""
		switch {
		case course.Replaced:
			note = translate(lang, "Replaced by retake")
		case course.Attempt > 1:
			note = translate(lang, fmt.Sprintf("Retake %d", course.Attempt))
		}
		file.add(term, course.CourseCode, csvText(course.Title), strconv.Itoa(course.Credits),
			csvOptional(course.Score), csvOptionalText(course.Letter), note)
	}
	for _, term := range transcript.Terms {
		for _, course := range term.Courses {
			addCourse(termName(lang, term.Term), course)
		}
	}
	for _, course := range transcript.InProgress {
		addCourse(translate(lang, "Current term"), course)
	}

	file.add(make([]string, len(header))...)
	file.addPair(translate(lang, "Student ID"), transcript.StudentID)
	file.addPair(translate(lang, "Full name"), csvText(transcript.FullName))
	file.addPair(translate(lang, "GPA"), csvOptional(transcript.GPA))
	file.addPair(translate(lang, "Credits earned"), strconv.Itoa(transcript.CreditsEarned))
	file.addPair(translate(lang, "Credits attempted"), strconv.Itoa(transcript.CreditsAttempted))
	if official {
		file.addPair(translate(lang, "ECTS earned"), csvOptionalInt(transcript.ECTSEarned))
		file.addPair(translate(lang, "ECTS attempted"), csvOptionalInt(transcript.ECTSAttempted))
	}
	return file, nil
}

// ---------- Samples for the import ----------

// The sample files show the columns the import needs. The data is made up.
func (s *Server) importSampleStudents(c *call) (any, error) {
	return &csvFile{name: "students-sample.csv", rows: [][]string{
		importColumns["students"],
		{"26B000201", "Test Import One", "import.one@example.com", "ChangeMe-2026"},
		{"26B000202", "Тестова Айгерим", "import.two@example.com", "ChangeMe-2026"},
	}}, nil
}

func (s *Server) importSampleInstructors(c *call) (any, error) {
	return &csvFile{name: "instructors-sample.csv", rows: [][]string{
		importColumns["instructors"],
		{"Test Import Teacher", "import.teacher@example.com", "Computer Science", "ChangeMe-2026"},
		{"Тестов Арман", "import.arman@example.com", "Mathematics", "ChangeMe-2026"},
	}}, nil
}
