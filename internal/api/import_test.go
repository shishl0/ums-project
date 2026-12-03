package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// Tests for the import of students and instructors from a CSV file: a check saves
// nothing, the file may use ; or , and any order of columns, and every bad row is
// skipped with its reason while the good rows are created.

type importReport struct {
	DryRun  bool           `json:"dry_run"`
	Rows    int            `json:"rows"`
	Created int            `json:"created"`
	Skipped int            `json:"skipped"`
	Results []ImportResult `json:"results"`
}

func importFile(c *client, kind, text string, dryRun bool) reply {
	c.t.Helper()
	return c.post("/api/admin/import/"+kind, map[string]any{"csv": text, "dry_run": dryRun})
}

func importOK(c *client, kind, text string, dryRun bool) importReport {
	c.t.Helper()
	return decode[importReport](importFile(c, kind, text, dryRun).ok())
}

// notes lists "row action: note" for every row of a report.
func notes(report importReport) string {
	lines := []string{}
	for _, result := range report.Results {
		lines = append(lines, fmt.Sprintf("%d %s %s: %s", result.Row, result.Key, result.Action, result.Note))
	}
	return strings.Join(lines, "\n")
}

// people is a fingerprint of the tables an import changes.
func (s *site) people() string {
	return fmt.Sprintf("%d students, %d instructors, %d accounts, %d log lines",
		s.number(`SELECT COUNT(*) FROM student`), s.number(`SELECT COUNT(*) FROM instructor`),
		s.number(`SELECT COUNT(*) FROM user_account`), s.number(`SELECT COUNT(*) FROM registrar_log`))
}

const twoStudents = "student_id;full_name;email;password\r\n" +
	"26B000201;Import Student One;import.one@example.com;import-pass-1\r\n" +
	"26b000202;  Тестова Айгерим ;Import.Two@Example.com;import-pass-2\r\n"

func TestImportStudentsWhoCanLogIn(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	report := importOK(office, "students", twoStudents, false)
	if report.DryRun || report.Rows != 2 || report.Created != 2 || report.Skipped != 0 {
		t.Fatalf("%+v", report)
	}
	if report.Results[1].Key != "26B000202" || report.Results[1].Name != "Тестова Айгерим" || report.Results[1].Row != 3 {
		t.Errorf("%+v", report.Results[1])
	}
	students := decode[[]AdminStudent](office.get("/api/admin/students").ok())
	for _, student := range students {
		if student.StudentID == "26B000202" && (student.FullName != "Тестова Айгерим" || student.Email != "import.two@example.com" ||
			student.AdmissionYear != 2026 || !student.HasAccount) {
			t.Errorf("checked like the admin form: %+v", student)
		}
	}
	browser := s.browser()
	browser.post("/api/login", map[string]any{"login": "26B000202", "password": "import-pass-2"}).ok()
	if user := decode[User](browser.get("/api/me").ok()); user.Name != "Тестова Айгерим" || user.Role != "student" {
		t.Errorf("%+v", user)
	}
	if n := s.number(`SELECT COUNT(*) FROM user_account WHERE login LIKE '26B%' AND NOT is_demo`); n != 2 {
		t.Errorf("imported accounts are not demo accounts: %d", n)
	}
	log := decode[[]LogRow](office.get("/api/registrar-log").ok())
	if log[0].Action != "Import students" || log[0].Details != "2 rows: 2 created, 0 skipped" {
		t.Errorf("%+v", log[0])
	}
}

func TestImportCheckChangesNothing(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	before := s.people()
	report := importOK(office, "students", twoStudents, true)
	if !report.DryRun || report.Created != 2 {
		t.Errorf("the check shows what would happen: %+v", report)
	}
	instructors := importOK(office, "instructors", "full_name,email,department,password\nNew Teacher,new.t@example.com,History,import-pass-1\n", true)
	if instructors.Created != 1 {
		t.Errorf("%+v", instructors)
	}
	if after := s.people(); after != before {
		t.Errorf("a check saved something: %s, then %s", before, after)
	}
	// The same file imports for real afterwards: the check left nothing behind.
	if report := importOK(office, "students", twoStudents, false); report.Created != 2 {
		t.Errorf("%s", notes(report))
	}
}

func TestImportReadsSeparatorsBOMAndColumnOrder(t *testing.T) {
	office := newSite(t).as(registrar)
	for name, text := range map[string]string{
		"semicolon":                  "student_id;full_name;email;password\n26B000301;A Student;a@example.com;password-1\n",
		"comma and a BOM":            byteOrderMark + "student_id,full_name,email,password\r\n26B000301,A Student,a@example.com,password-1\r\n",
		"tab, copied from Excel":     "student_id\tfull_name\temail\tpassword\n26B000301\tA Student\ta@example.com\tpassword-1\n",
		"any order and case":         "EMAIL;Password;Full_Name; Student_ID \n a@example.com ;password-1;A Student;26B000301\n",
		"extra columns are ignored":  "phone;student_id;full_name;email;password;group\n+7 701;26B000301;A Student;a@example.com;password-1;IS-2\n",
		"quotes around a separator":  "student_id,full_name,email,password\n26B000301,\"Student, A\",a@example.com,password-1\n",
		"empty rows are left out":    "student_id;full_name;email;password\n\n26B000301;A Student;a@example.com;password-1\n;;;\n",
		"a comma in a semicolon row": "student_id;full_name;email;password\n26B000301;Student, A;a@example.com;password-1\n",
	} {
		report := importOK(office, "students", text, true)
		if report.Rows != 1 || report.Created != 1 || report.Results[0].Key != "26B000301" {
			t.Errorf("%s: %+v\n%s", name, report, notes(report))
		}
	}
}

func TestImportSkipsEveryBadStudentRowWithTheReason(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	text := strings.Join([]string{
		"student_id;full_name;email;password",
		"26B000401;Good Student;good@example.com;password-1",
		"26X000402;Bad Id;bad.id@example.com;password-1",
		"26B000403; ;no.name@example.com;password-1",
		"26B000404;" + strings.Repeat("N", 101) + ";long.name@example.com;password-1",
		"26B000405;Bad Mail;not-an-email;password-1",
		"26B000406;Short Password;short@example.com;short",
		"26B000407;Long Password;long@example.com;" + strings.Repeat("p", 73),
		"26B000401;Same Id;same.id@example.com;password-1",
		"26B000409;Same Mail;GOOD@example.com;password-1",
		"25B000101;Taken Id;taken.id@example.com;password-1",
		"26B000411;Taken Mail;student.one@example.com;password-1",
		"26B000412",
		"26B000413;Second Good;second@example.com;password-2",
	}, "\n")
	before := s.number(`SELECT COUNT(*) FROM student`)
	report := importOK(office, "students", text, false)
	want := strings.Join([]string{
		"2 26B000401 created: ",
		`3 26X000402 skipped: Invalid student ID "26X000402". The format is YYB###### (for example 25B000101).`,
		"4 26B000403 skipped: Full name is required.",
		"5 26B000404 skipped: Full name is too long: the limit is 100 characters.",
		"6 26B000405 skipped: Please enter a valid e-mail address.",
		"7 26B000406 skipped: The password must have at least 8 characters.",
		"8 26B000407 skipped: The password is too long: the limit is 72 bytes.",
		"9 26B000401 skipped: This student ID is already in row 2 of the file.",
		"10 26B000409 skipped: This e-mail is already in row 2 of the file.",
		"11 25B000101 skipped: A student with this ID already exists.",
		"12 26B000411 skipped: This e-mail is already used by another student.",
		"13 26B000412 skipped: Full name is required.",
		"14 26B000413 created: ",
	}, "\n")
	if got := notes(report); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if report.Rows != 13 || report.Created != 2 || report.Skipped != 11 {
		t.Errorf("%+v", report)
	}
	if after := s.number(`SELECT COUNT(*) FROM student`); after != before+2 {
		t.Errorf("only the good rows are saved: %d, then %d", before, after)
	}
	if log := decode[[]LogRow](office.get("/api/registrar-log").ok()); log[0].Details != "13 rows: 2 created, 11 skipped" {
		t.Errorf("%+v", log[0])
	}
}

func TestImportInstructorsAndTheirReasons(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	text := strings.Join([]string{
		"full_name,email,department,password",
		"New Teacher,New.Teacher@Example.com,History,password-1",
		"No Department,no.dep@example.com, ,password-1",
		"Long Department,long.dep@example.com," + strings.Repeat("D", 61) + ",password-1",
		"Same Mail,new.teacher@example.com,History,password-1",
		"Taken Mail,instr.a@example.com,History,password-1",
		"Taken Login,REGISTRAR@example.com,Office,password-1",
	}, "\n")
	report := importOK(office, "instructors", text, false)
	want := strings.Join([]string{
		"2 new.teacher@example.com created: ",
		"3 no.dep@example.com skipped: Department is required.",
		"4 long.dep@example.com skipped: Department is too long: the limit is 60 characters.",
		"5 new.teacher@example.com skipped: This e-mail is already in row 2 of the file.",
		"6 instr.a@example.com skipped: This e-mail is already used by another instructor.",
		"7 registrar@example.com skipped: This login is already used by another account.",
	}, "\n")
	if got := notes(report); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	s.browser().post("/api/login", map[string]any{"login": "new.teacher@example.com", "password": "password-1"}).ok()
	if log := decode[[]LogRow](office.get("/api/registrar-log").ok()); log[0].Action != "Import instructors" {
		t.Errorf("%+v", log[0])
	}
}

func TestImportNeedsAHeaderAndRows(t *testing.T) {
	office := newSite(t).as(registrar)
	for text, message := range map[string]string{
		"":     "Choose a CSV file or paste its text first.",
		" \n ": "Choose a CSV file or paste its text first.",
		"student_id;full_name;email\n26B000501;A;a@example.com\n": "The first line must name the columns student_id, full_name, email, password. Missing: password.",
		"26B000501;A Student;a@example.com;password-1\n":          "The first line must name the columns student_id, full_name, email, password. Missing: student_id, full_name, email, password.",
		"student_id;email;full_name;EMAIL;password\n":             "The column email is named twice in the first line.",
		"student_id;full_name;email;password\r\n":                 "The file has no rows after the first line.",
		"student_id;full_name;email;password\n;;;\n":              "The file has no rows after the first line.",
	} {
		importFile(office, "students", text, true).rejected(message)
	}
	importFile(office, "instructors", "full_name;email;password\n", true).rejected("Missing: department.")
}

func TestImportRowLimit(t *testing.T) {
	office := newSite(t).as(registrar)
	file := func(rows int) string {
		var text strings.Builder
		text.WriteString("student_id;full_name;email;password\n")
		for i := 1; i <= rows; i++ {
			fmt.Fprintf(&text, "26B%06d;Limit Student %d;limit%d@example.com;password-%d\n", i, i, i, i)
		}
		return text.String()
	}
	if report := importOK(office, "students", file(importMaxRows), true); report.Rows != 500 || report.Created != 500 {
		t.Errorf("500 rows are allowed: %+v", report.Rows)
	}
	importFile(office, "students", file(importMaxRows+1), true).rejected("The file has too many rows: the limit is 500.")
}

func TestImportAnswersInRussianAndKazakh(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	text := "student_id;full_name;email;password\n26B000601;A;a@example.com;password-1\n26B000602;B;A@example.com;password-1\n"
	send := func(lang, text string) *http.Response {
		request, _ := http.NewRequest(http.MethodPost, s.url+"/api/admin/import/students",
			strings.NewReader(fmt.Sprintf(`{"csv":%q,"dry_run":true}`, text)))
		request.Header.Set("X-Language", lang)
		response, err := office.http.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	for lang, want := range map[string]string{
		"ru": "Этот e-mail уже есть в строке 2 файла.",
		"kk": "Бұл e-mail мекенжайы файлда бұрыннан бар (жол: 2).",
	} {
		response := send(lang, text)
		var report importReport
		if err := decodeBody(response, &report); err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if report.Results[1].Note != want {
			t.Errorf("%s: %q", lang, report.Results[1].Note)
		}
	}
	response := send("ru", "student_id;email\n")
	defer response.Body.Close()
	var answer struct {
		Message string `json:"message"`
	}
	if err := decodeBody(response, &answer); err != nil {
		t.Fatal(err)
	}
	if answer.Message != "В первой строке должны быть названия столбцов: student_id, full_name, email, password. Не хватает: full_name, password." {
		t.Errorf("%q", answer.Message)
	}
}

func TestOnlyTheOfficeImports(t *testing.T) {
	s := newSite(t)
	for _, login := range []string{studentOne, instructorA} {
		browser := s.as(login)
		importFile(browser, "students", twoStudents, true).rejected("Access denied")
		importFile(browser, "instructors", twoStudents, true).rejected("Access denied")
	}
	importFile(s.browser(), "students", twoStudents, true).rejected("log in")

	// A page on another site cannot make the office's browser import people.
	office := s.as(registrar)
	request, _ := http.NewRequest(http.MethodPost, s.url+"/api/admin/import/students",
		strings.NewReader(fmt.Sprintf(`{"csv":%q,"dry_run":false}`, twoStudents)))
	request.Header.Set("Origin", "https://evil.example.com")
	response, err := office.http.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden || s.number(`SELECT COUNT(*) FROM student WHERE student_id LIKE '26B%'`) != 0 {
		t.Errorf("status %d", response.StatusCode)
	}
}

// The sample files are what the import reads: a downloaded sample imports as it is.
func TestImportSamplesImportAsTheyAre(t *testing.T) {
	office := newSite(t).as(registrar)
	for _, kind := range []string{"students", "instructors"} {
		sample := office.file("/api/admin/import/sample/"+kind, "")
		if rows := sample.rows(); strings.Join(rows[0], ",") != strings.Join(importColumns[kind], ",") || len(rows) != 3 {
			t.Errorf("%s: %q", kind, rows)
		}
		if report := importOK(office, kind, string(sample.body), false); report.Created != 2 {
			t.Errorf("%s: %s", kind, notes(report))
		}
	}
}
