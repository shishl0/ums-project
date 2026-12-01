package api

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
)

// Import of students and instructors from a CSV file, for the admin panel. It works
// like the WSP import: Check runs everything in a transaction and rolls it back, so
// the office sees what would happen and nothing changes; Import commits. Every row
// is checked like the admin form checks one person, and creates the person and the
// account. A bad row is skipped with the reason and does not stop the others.

const importMaxRows = 500

// importColumns are the columns each kind of file needs, in the order of the samples.
var importColumns = map[string][]string{
	"students":    {"student_id", "full_name", "email", "password"},
	"instructors": {"full_name", "email", "department", "password"},
}

// ImportResult says what happened to one row of the file.
type ImportResult struct {
	Row    int    `json:"row"`    // the line of the file where the row starts; the header is line 1
	Key    string `json:"key"`    // the student ID, or the e-mail of an instructor
	Name   string `json:"name"`   // the full name as the file has it
	Action string `json:"action"` // created or skipped
	Note   string `json:"note"`   // why a row was skipped
}

// importRow is a row of the file by column name.
type importRow struct {
	line   int
	fields map[string]string
}

// separatorOf finds the separator in the header line: ; or , (a CSV file), or a
// tab (cells copied from Excel). The one that appears most often wins.
func separatorOf(header string) rune {
	best, count := ',', 0
	for _, separator := range []rune{';', ',', '\t'} {
		if n := strings.Count(header, string(separator)); n > count {
			best, count = separator, n
		}
	}
	return best
}

// readImportFile reads the text of a CSV file. A byte order mark is removed, the
// separator comes from the header line, and the header must name the columns, in
// any order and any case. Empty rows are left out.
func readImportFile(text string, columns []string) ([]importRow, error) {
	text = strings.TrimPrefix(text, "\uFEFF")
	if strings.TrimSpace(text) == "" {
		return nil, badRequest("Choose a CSV file or paste its text first.")
	}
	headerLine, _, _ := strings.Cut(text, "\n")
	reader := csv.NewReader(strings.NewReader(text))
	reader.Comma = separatorOf(headerLine)
	reader.FieldsPerRecord = -1 // a short row is checked like a form with empty fields
	reader.LazyQuotes = true    // a stray " is part of the text, as Excel writes it

	header, err := reader.Read()
	if err != nil {
		return nil, badRequest("Choose a CSV file or paste its text first.")
	}
	position := map[string]int{}
	for i, name := range header {
		name = strings.ToLower(strings.TrimSpace(name))
		if name == "" {
			continue
		}
		if _, twice := position[name]; twice {
			return nil, badRequest(fmt.Sprintf("The column %s is named twice in the first line.", name))
		}
		position[name] = i
	}
	missing := []string{}
	for _, name := range columns {
		if _, found := position[name]; !found {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return nil, badRequest(fmt.Sprintf("The first line must name the columns %s. Missing: %s.",
			strings.Join(columns, ", "), strings.Join(missing, ", ")))
	}

	rows := []importRow{}
	for {
		fields, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			line := 0
			var parseErr *csv.ParseError
			if errors.As(err, &parseErr) {
				line = parseErr.StartLine
			}
			return nil, badRequest(fmt.Sprintf("Line %d of the file could not be read.", line))
		}
		if strings.TrimSpace(strings.Join(fields, "")) == "" {
			continue // Excel writes empty rows as ;;;
		}
		if len(rows) == importMaxRows {
			return nil, badRequest(fmt.Sprintf("The file has too many rows: the limit is %d.", importMaxRows))
		}
		line, _ := reader.FieldPos(0)
		row := importRow{line: line, fields: map[string]string{}}
		for _, name := range columns {
			if i := position[name]; i < len(fields) {
				row.fields[name] = fields[i]
			}
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, badRequest("The file has no rows after the first line.")
	}
	return rows, nil
}

// person is a row that is checked and ready to be saved.
type person struct {
	index     int    // the place of the row in the results
	studentID string // students only
	form      personForm
	hash      string
}

func (s *Server) importStudents(c *call) (any, error) { return s.importPeople(c, "students") }

func (s *Server) importInstructors(c *call) (any, error) { return s.importPeople(c, "instructors") }

// importPeople reads the file, checks every row, and saves the good ones in one
// transaction, each in its own savepoint, so that a row the database refuses is
// skipped and the rest go on. A check (dry_run) rolls the transaction back.
func (s *Server) importPeople(c *call, kind string) (any, error) {
	var in struct {
		CSV    string `json:"csv"`
		DryRun bool   `json:"dry_run"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	rows, err := readImportFile(in.CSV, importColumns[kind])
	if err != nil {
		return nil, err
	}
	students := kind == "students"
	lang := c.lang()
	results := make([]ImportResult, len(rows))
	skipRow := func(i int, err error) error {
		var apiErr *ApiError
		if !errors.As(err, &apiErr) {
			return err // a database problem: the whole import stops
		}
		results[i].Action, results[i].Note = "skipped", translate(lang, apiErr.Message)
		return nil
	}

	// 1. Every row alone: the checks of the admin form, then the rows before it.
	people := []person{}
	firstLine := map[string]int{} // a student ID or an e-mail, and the row that has it
	for i, row := range rows {
		f := row.fields
		results[i] = ImportResult{Row: row.line, Name: strings.TrimSpace(f["full_name"]), Action: "created"}
		p := person{index: i, form: personForm{FullName: f["full_name"], Email: f["email"],
			Department: f["department"], Password: f["password"]}}
		if students {
			p.studentID = strings.ToUpper(strings.TrimSpace(f["student_id"]))
			results[i].Key = p.studentID
		} else {
			results[i].Key = strings.ToLower(strings.TrimSpace(f["email"]))
		}
		err := checkImportRow(&p, students, firstLine)
		if err == nil {
			people = append(people, p)
			if students {
				firstLine["id:"+p.studentID] = row.line
			}
			firstLine["email:"+p.form.Email] = row.line
			continue
		}
		if err := skipRow(i, err); err != nil {
			return nil, err
		}
	}

	ctx := c.ctx()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) // does nothing after a commit

	// 2. The rows against the database, before any password is hashed.
	people, err = withoutTakenOnes(ctx, tx, people, students, skipRow)
	if err != nil {
		return nil, err
	}

	// 3. The passwords, only for a real import: bcrypt is slow on purpose, so the
	// hashes are made side by side on all processors. A check needs none.
	if !in.DryRun {
		if err := s.hashPasswords(people); err != nil {
			return nil, err
		}
	}

	// 4. Save, one savepoint per row.
	for _, p := range people {
		err := pgx.BeginFunc(ctx, tx, func(row pgx.Tx) error { return savePerson(ctx, row, p, students) })
		if err := skipRow(p.index, friendlyError(err)); err != nil {
			return nil, err
		}
	}

	counts := map[string]int{}
	for _, result := range results {
		counts[result.Action]++
	}
	if !in.DryRun {
		action := map[bool]string{true: "Import students", false: "Import instructors"}[students]
		details := fmt.Sprintf("%d rows: %d created, %d skipped", len(rows), counts["created"], counts["skipped"])
		if err := addLog(ctx, tx, c.user, action, details); err != nil {
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
		s.forgetNames()
	}
	return map[string]any{"dry_run": in.DryRun, "rows": len(rows), "created": counts["created"],
		"skipped": counts["skipped"], "results": results}, nil
}

// checkImportRow checks one row as the admin form does, and then that no row
// before it in the file has the same student ID or e-mail.
func checkImportRow(p *person, students bool, firstLine map[string]int) error {
	if students {
		if err := validateStudentID(p.studentID); err != nil {
			return err
		}
	}
	if err := p.form.check(!students); err != nil {
		return err
	}
	if err := checkPassword(p.form.Password); err != nil {
		return err
	}
	if line, seen := firstLine["id:"+p.studentID]; students && seen {
		return badRequest(fmt.Sprintf("This student ID is already in row %d of the file.", line))
	}
	if line, seen := firstLine["email:"+p.form.Email]; seen {
		return badRequest(fmt.Sprintf("This e-mail is already in row %d of the file.", line))
	}
	return nil
}

// withoutTakenOnes skips the rows whose student ID, e-mail or login the database
// already has, with the messages of the admin form. A login is compared without
// case, because signing in ignores case too.
func withoutTakenOnes(ctx context.Context, tx pgx.Tx, people []person, students bool,
	skipRow func(int, error) error) ([]person, error) {
	ids, emails, logins := []string{}, []string{}, []string{}
	for _, p := range people {
		ids = append(ids, p.studentID)
		emails = append(emails, p.form.Email)
		logins = append(logins, strings.ToLower(loginOf(p, students)))
	}
	var takenIDs, takenEmails []string
	var err error
	if students {
		takenIDs, err = queryList[string](ctx, tx, `SELECT student_id FROM student WHERE student_id = ANY($1)`, ids)
		if err == nil {
			takenEmails, err = queryList[string](ctx, tx, `SELECT email FROM student WHERE email = ANY($1)`, emails)
		}
	} else {
		takenEmails, err = queryList[string](ctx, tx, `SELECT email FROM instructor WHERE email = ANY($1)`, emails)
	}
	if err != nil {
		return nil, err
	}
	takenLogins, err := queryList[string](ctx, tx, `SELECT lower(login) FROM user_account WHERE lower(login) = ANY($1)`, logins)
	if err != nil {
		return nil, err
	}
	emailTaken := "This e-mail is already used by another instructor."
	if students {
		emailTaken = "This e-mail is already used by another student."
	}
	free := []person{}
	for _, p := range people {
		var problem error
		switch {
		case students && slices.Contains(takenIDs, p.studentID):
			problem = conflict("A student with this ID already exists.")
		case slices.Contains(takenEmails, p.form.Email):
			problem = conflict(emailTaken)
		case slices.Contains(takenLogins, strings.ToLower(loginOf(p, students))):
			problem = conflict("This login is already used by another account.")
		}
		if problem == nil {
			free = append(free, p)
		} else if err := skipRow(p.index, problem); err != nil {
			return nil, err
		}
	}
	return free, nil
}

// loginOf is the login of a new account: the student ID, or the instructor's e-mail.
func loginOf(p person, students bool) string {
	if students {
		return p.studentID
	}
	return p.form.Email
}

// hashPasswords makes the bcrypt hashes of the rows on all processors at once.
func (s *Server) hashPasswords(people []person) error {
	work := make(chan int)
	errs := make([]error, len(people))
	var wait sync.WaitGroup
	for range min(runtime.NumCPU(), len(people)) {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for i := range work {
				people[i].hash, errs[i] = s.hashPassword(people[i].form.Password)
			}
		}()
	}
	for i := range people {
		work <- i
	}
	close(work)
	wait.Wait()
	return errors.Join(errs...)
}

// savePerson creates the person and the account, as the admin form does. A check
// has no hash: the transaction is rolled back, so the account never exists.
func savePerson(ctx context.Context, tx pgx.Tx, p person, students bool) error {
	if students {
		year, _ := strconv.Atoi(p.studentID[:2]) // validateStudentID has checked the digits
		_, err := tx.Exec(ctx, `INSERT INTO student (student_id, full_name, email, admission_year) VALUES ($1, $2, $3, $4)`,
			p.studentID, p.form.FullName, p.form.Email, 2000+year)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO user_account (login, password_hash, role, student_id, is_demo)
			VALUES ($1, $2, 'student', $1, FALSE)`, p.studentID, p.hash)
		if err != nil {
			return err
		}
		return addLatinSpellings(ctx, tx, p.form.FullName)
	}
	var id int
	err := tx.QueryRow(ctx, `INSERT INTO instructor (full_name, email, department) VALUES ($1, $2, $3)
		RETURNING instructor_id`, p.form.FullName, p.form.Email, p.form.Department).Scan(&id)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO user_account (login, password_hash, role, instructor_id, is_demo)
		VALUES ($1, $2, 'instructor', $3, FALSE)`, p.form.Email, p.hash, id)
	if err != nil {
		return err
	}
	return addLatinSpellings(ctx, tx, p.form.FullName)
}
