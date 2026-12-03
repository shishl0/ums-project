package api

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"golang.org/x/crypto/bcrypt"
)

// The admin panel of the registrar's office: create, change and delete students,
// instructors, courses and accounts. A record that has history cannot be deleted,
// and the answer says what holds it. Every change goes to the registrar log.

const minPasswordLength = 8

var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// uniqueMessages turns a unique key of the database into words for the page.
var uniqueMessages = map[string]string{
	"student_pkey":         "A student with this ID already exists.",
	"student_email_key":    "This e-mail is already used by another student.",
	"instructor_email_key": "This e-mail is already used by another instructor.",
	"user_account_pkey":    "This login is already used by another account.",
	"course_pkey":          "A course with this code already exists.",
}

// friendlyError explains a broken unique key. Other errors pass through.
func friendlyError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if message, known := uniqueMessages[pgErr.ConstraintName]; known {
			return conflict(message)
		}
		return conflict("This value is already used.")
	}
	return err
}

// checkPassword applies the password rules without hashing, so the check of an
// import does not spend time on bcrypt.
func checkPassword(password string) error {
	if len([]rune(password)) < minPasswordLength {
		return badRequest(fmt.Sprintf("The password must have at least %d characters.", minPasswordLength))
	}
	if len(password) > 72 { // bcrypt reads only the first 72 bytes
		return badRequest("The password is too long: the limit is 72 bytes.")
	}
	return nil
}

func (s *Server) hashPassword(password string) (string, error) {
	if err := checkPassword(password); err != nil {
		return "", err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.opts.PasswordCost)
	return string(hash), err
}

// personForm is a student or an instructor as the admin form sends it.
type personForm struct {
	FullName   string `json:"full_name"`
	Email      string `json:"email"`
	Department string `json:"department"`
	Password   string `json:"password"`
}

func (form *personForm) check(withDepartment bool) error {
	var err error
	if form.FullName, err = requireText(form.FullName, "Full name"); err != nil {
		return err
	}
	if err := requireLength(form.FullName, "Full name", 100); err != nil {
		return err
	}
	form.Email = strings.ToLower(strings.TrimSpace(form.Email))
	if !emailPattern.MatchString(form.Email) || len(form.Email) > 100 {
		return badRequest("Please enter a valid e-mail address.")
	}
	if !withDepartment {
		return nil
	}
	if form.Department, err = requireText(form.Department, "Department"); err != nil {
		return err
	}
	return requireLength(form.Department, "Department", 60)
}

// ---------- Students ----------

type AdminStudent struct {
	StudentID     string `json:"student_id"`
	FullName      string `json:"full_name" i18n:"name"`
	Email         string `json:"email"`
	AdmissionYear int    `json:"admission_year"`
	HasAccount    bool   `json:"has_account"`
	Enrollments   int    `json:"enrollments"`
}

const adminStudentColumns = `
	SELECT st.student_id, st.full_name, st.email, st.admission_year,
	       EXISTS (SELECT 1 FROM user_account a WHERE a.student_id = st.student_id) AS has_account,
	       (SELECT COUNT(*)::int FROM enrollment e WHERE e.student_id = st.student_id) AS enrollments
	FROM student st`

func (s *Server) adminStudents(c *call) (any, error) {
	return queryAll[AdminStudent](c.ctx(), s.db, adminStudentColumns+` ORDER BY st.student_id`)
}

func (s *Server) adminAddStudent(c *call) (any, error) {
	var in struct {
		StudentID string `json:"student_id"`
		personForm
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	in.StudentID = strings.ToUpper(strings.TrimSpace(in.StudentID))
	if err := validateStudentID(in.StudentID); err != nil {
		return nil, err
	}
	if err := in.check(false); err != nil {
		return nil, err
	}
	hash, err := s.hashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	year, _ := strconv.Atoi(in.StudentID[:2]) // validateStudentID has checked the digits
	ctx := c.ctx()
	var saved AdminStudent
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO student (student_id, full_name, email, admission_year) VALUES ($1, $2, $3, $4)`,
			in.StudentID, in.FullName, in.Email, 2000+year)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO user_account (login, password_hash, role, student_id, is_demo)
			VALUES ($1, $2, 'student', $1, FALSE)`, in.StudentID, hash)
		if err != nil {
			return err
		}
		if saved, err = queryOne[AdminStudent](ctx, tx, adminStudentColumns+` WHERE st.student_id = $1`, in.StudentID); err != nil {
			return err
		}
		if err := addLatinSpellings(ctx, tx, in.FullName); err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Add student", in.StudentID+" "+in.FullName)
	})
	s.forgetNames()
	if err != nil {
		return nil, friendlyError(err)
	}
	return saved, nil
}

func (s *Server) adminEditStudent(c *call) (any, error) {
	studentID := c.r.PathValue("id")
	var form personForm
	if err := c.read(&form); err != nil {
		return nil, err
	}
	if err := form.check(false); err != nil {
		return nil, err
	}
	ctx := c.ctx()
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var storedName string
		err := tx.QueryRow(ctx, `SELECT full_name FROM student WHERE student_id = $1 FOR UPDATE`, studentID).Scan(&storedName)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound(fmt.Sprintf("Student %s was not found.", studentID))
		}
		if err != nil {
			return err
		}
		form.FullName = keepStored(ctx, storedName, form.FullName, false)
		_, err = tx.Exec(ctx, `UPDATE student SET full_name = $2, email = $3 WHERE student_id = $1`,
			studentID, form.FullName, form.Email)
		if err != nil {
			return err
		}
		if err := addLatinSpellings(ctx, tx, form.FullName); err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Edit student", studentID+" "+form.FullName)
	})
	s.forgetNames()
	if err != nil {
		return nil, friendlyError(err)
	}
	return done, nil
}

// adminDeleteStudent removes a student who has no history. Enrollments and
// complaints are history: they stay, and so does the student.
func (s *Server) adminDeleteStudent(c *call) (any, error) {
	studentID := c.r.PathValue("id")
	ctx := c.ctx()
	return done, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var name string
		var enrollments, complaints int
		err := tx.QueryRow(ctx, `
			SELECT full_name,
			       (SELECT COUNT(*)::int FROM enrollment WHERE student_id = $1),
			       (SELECT COUNT(*)::int FROM complaint WHERE student_id = $1)
			FROM student WHERE student_id = $1 FOR UPDATE`, studentID).Scan(&name, &enrollments, &complaints)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound(fmt.Sprintf("Student %s was not found.", studentID))
		}
		if err != nil {
			return err
		}
		if enrollments+complaints > 0 {
			return conflict(fmt.Sprintf("Student %s has a history (%d enrollments, %d complaints), so the record stays.",
				studentID, enrollments, complaints))
		}
		if err := endSessionsOf(ctx, tx, "student_id", studentID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM student WHERE student_id = $1`, studentID); err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Delete student", studentID+" "+name)
	})
}

// ---------- Instructors ----------

type AdminInstructor struct {
	InstructorID int    `json:"instructor_id"`
	FullName     string `json:"full_name" i18n:"name"`
	Email        string `json:"email"`
	Department   string `json:"department" i18n:"name"`
	HasAccount   bool   `json:"has_account"`
	Courses      int    `json:"courses"`
}

const adminInstructorColumns = `
	SELECT i.instructor_id, i.full_name, i.email, i.department,
	       EXISTS (SELECT 1 FROM user_account a WHERE a.instructor_id = i.instructor_id) AS has_account,
	       (SELECT COUNT(*)::int FROM course c WHERE c.instructor_id = i.instructor_id) AS courses
	FROM instructor i`

func (s *Server) adminInstructors(c *call) (any, error) {
	return queryAll[AdminInstructor](c.ctx(), s.db, adminInstructorColumns+` ORDER BY i.full_name, i.instructor_id`)
}

func (s *Server) adminAddInstructor(c *call) (any, error) {
	var form personForm
	if err := c.read(&form); err != nil {
		return nil, err
	}
	if err := form.check(true); err != nil {
		return nil, err
	}
	hash, err := s.hashPassword(form.Password)
	if err != nil {
		return nil, err
	}
	ctx := c.ctx()
	var saved AdminInstructor
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var id int
		err := tx.QueryRow(ctx, `INSERT INTO instructor (full_name, email, department) VALUES ($1, $2, $3)
			RETURNING instructor_id`, form.FullName, form.Email, form.Department).Scan(&id)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO user_account (login, password_hash, role, instructor_id, is_demo)
			VALUES ($1, $2, 'instructor', $3, FALSE)`, form.Email, hash, id)
		if err != nil {
			return err
		}
		if saved, err = queryOne[AdminInstructor](ctx, tx, adminInstructorColumns+` WHERE i.instructor_id = $1`, id); err != nil {
			return err
		}
		if err := addLatinSpellings(ctx, tx, form.FullName); err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Add instructor", form.FullName+", "+form.Department)
	})
	s.forgetNames()
	if err != nil {
		return nil, friendlyError(err)
	}
	return saved, nil
}

// adminEditInstructor changes an instructor. The login of an instructor is the
// e-mail, so a new e-mail renames the login too and ends the old sessions.
func (s *Server) adminEditInstructor(c *call) (any, error) {
	id, err := c.id()
	if err != nil {
		return nil, err
	}
	var form personForm
	if err := c.read(&form); err != nil {
		return nil, err
	}
	if err := form.check(true); err != nil {
		return nil, err
	}
	ctx := c.ctx()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var oldEmail, storedName, storedDepartment string
		err := tx.QueryRow(ctx, `SELECT email, full_name, department FROM instructor WHERE instructor_id = $1 FOR UPDATE`, id).
			Scan(&oldEmail, &storedName, &storedDepartment)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("That instructor was not found.")
		}
		if err != nil {
			return err
		}
		form.FullName = keepStored(ctx, storedName, form.FullName, false)
		form.Department = keepStored(ctx, storedDepartment, form.Department, false)
		_, err = tx.Exec(ctx, `UPDATE instructor SET full_name = $2, email = $3, department = $4 WHERE instructor_id = $1`,
			id, form.FullName, form.Email, form.Department)
		if err != nil {
			return err
		}
		if err := addLatinSpellings(ctx, tx, form.FullName); err != nil {
			return err
		}
		if form.Email != oldEmail {
			// The login is the e-mail: the session of the old login ends, with the reason.
			if _, err := endSessions(ctx, tx, oldEmail, "renamed"); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE user_account SET login = $3 WHERE instructor_id = $1 AND login = $2`,
				id, oldEmail, form.Email)
			if err != nil {
				return err
			}
		}
		return addLog(ctx, tx, c.user, "Edit instructor", form.FullName+", "+form.Department)
	})
	s.forgetNames()
	if err != nil {
		return nil, friendlyError(err)
	}
	return done, nil
}

func (s *Server) adminDeleteInstructor(c *call) (any, error) {
	id, err := c.id()
	if err != nil {
		return nil, err
	}
	ctx := c.ctx()
	return done, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var name string
		var courses int
		err := tx.QueryRow(ctx, `
			SELECT full_name, (SELECT COUNT(*)::int FROM course WHERE instructor_id = $1)
			FROM instructor WHERE instructor_id = $1 FOR UPDATE`, id).Scan(&name, &courses)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound("That instructor was not found.")
		}
		if err != nil {
			return err
		}
		if courses > 0 {
			return conflict(fmt.Sprintf("%s teaches %d courses. Give them to another instructor first.",
				namesOf(ctx).name(name), courses))
		}
		if err := endSessionsOf(ctx, tx, "instructor_id", id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM instructor WHERE instructor_id = $1`, id); err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Delete instructor", name)
	})
}

// ---------- Courses ----------

// courseForm is a course as the admin form sends it. Time, instructor and seats of
// an existing course change on the Courses page, where their own rules are checked.
type courseForm struct {
	CourseCode    string   `json:"course_code"`
	Title         string   `json:"title"`
	Credits       any      `json:"credits"`
	SeatsTotal    any      `json:"seats_total"`
	DayOfWeek     string   `json:"day_of_week"`
	StartTime     string   `json:"start_time"`
	EndTime       string   `json:"end_time"`
	Room          string   `json:"room"`
	InstructorID  *int     `json:"instructor_id"`
	Prerequisites []string `json:"prerequisites"`
}

func validateCredits(value any) (int, error) {
	credits, err := strconv.ParseFloat(textOf(value), 64)
	if err != nil || credits != math.Trunc(credits) || credits < 1 || credits > 10 {
		return 0, badRequest("Credits must be a whole number from 1 to 10.")
	}
	return int(credits), nil
}

// checkText checks the parts that adding and editing have in common.
func (form *courseForm) checkText() (int, error) {
	var err error
	if form.Title, err = requireText(form.Title, "Title"); err != nil {
		return 0, err
	}
	if err := requireLength(form.Title, "Title", 100); err != nil {
		return 0, err
	}
	form.Room = strings.TrimSpace(form.Room)
	if err := requireLength(form.Room, "Room", 60); err != nil {
		return 0, err
	}
	return validateCredits(form.Credits)
}

// savePrerequisites replaces the prerequisites of a course. A course cannot need
// itself, not even through other courses: then nobody could ever take it.
func savePrerequisites(ctx context.Context, tx pgx.Tx, courseCode string, required []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM prerequisite WHERE course_code = $1`, courseCode); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, code := range required {
		code = strings.ToUpper(strings.TrimSpace(code))
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		if code == courseCode {
			return badRequest("A course cannot be its own prerequisite.")
		}
		if _, err := findCourse(ctx, tx, code); err != nil {
			return err
		}
		var circle bool
		err := tx.QueryRow(ctx, `
			WITH RECURSIVE needs(code) AS (
				SELECT required_course_code FROM prerequisite WHERE course_code = $1
				UNION
				SELECT p.required_course_code FROM prerequisite p JOIN needs n ON p.course_code = n.code)
			SELECT EXISTS (SELECT 1 FROM needs WHERE code = $2)`, code, courseCode).Scan(&circle)
		if err != nil {
			return err
		}
		if circle {
			return badRequest(fmt.Sprintf("%s cannot be a prerequisite of %s, because %s already needs %s.",
				code, courseCode, code, courseCode))
		}
		if _, err := tx.Exec(ctx, `INSERT INTO prerequisite (course_code, required_course_code) VALUES ($1, $2)`,
			courseCode, code); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) adminAddCourse(c *call) (any, error) {
	var form courseForm
	if err := c.read(&form); err != nil {
		return nil, err
	}
	form.CourseCode = strings.ToUpper(strings.TrimSpace(form.CourseCode))
	if !courseCodePattern.MatchString(form.CourseCode) || len(form.CourseCode) > 8 {
		return nil, badRequest("Course code must be 2-4 capital letters and 3-5 digits, for example CS101.")
	}
	credits, err := form.checkText()
	if err != nil {
		return nil, err
	}
	seats, err := validateSeats(form.SeatsTotal)
	if err != nil {
		return nil, err
	}
	slot := Slot{DayOfWeek: form.DayOfWeek, StartTime: form.StartTime, EndTime: form.EndTime}
	if err := validateTimeSlot(slot); err != nil {
		return nil, err
	}
	ctx := c.ctx()
	var saved Course
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if form.InstructorID != nil {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM instructor WHERE instructor_id = $1)`,
				*form.InstructorID).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return badRequest("Please choose an instructor from the list.")
			}
			problem, err := checkInstructorConflict(ctx, tx, form.InstructorID, slot, form.CourseCode)
			if err != nil {
				return err
			}
			if problem != "" {
				return conflict(problem)
			}
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time, room, instructor_id)
			VALUES ($1, $2, $3, $4, $5, $6::time, $7::time, $8, $9)`,
			form.CourseCode, form.Title, credits, seats, slot.DayOfWeek, slot.StartTime, slot.EndTime, form.Room,
			form.InstructorID)
		if err != nil {
			return err
		}
		if err := savePrerequisites(ctx, tx, form.CourseCode, form.Prerequisites); err != nil {
			return err
		}
		if saved, err = findCourse(ctx, tx, form.CourseCode); err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Add course", form.CourseCode+" "+form.Title)
	})
	if err != nil {
		return nil, friendlyError(err)
	}
	return saved, nil
}

func (s *Server) adminEditCourse(c *call) (any, error) {
	code := c.r.PathValue("code")
	var form courseForm
	if err := c.read(&form); err != nil {
		return nil, err
	}
	credits, err := form.checkText()
	if err != nil {
		return nil, err
	}
	ctx := c.ctx()
	return done, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var storedTitle, storedRoom string
		err := tx.QueryRow(ctx, `SELECT title, room FROM course WHERE course_code = $1 FOR UPDATE`, code).
			Scan(&storedTitle, &storedRoom)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound(fmt.Sprintf("Course %s was not found.", code))
		}
		if err != nil {
			return err
		}
		form.Title = keepStored(ctx, storedTitle, form.Title, false)
		form.Room = keepStored(ctx, storedRoom, form.Room, true)
		_, err = tx.Exec(ctx, `UPDATE course SET title = $2, credits = $3, room = $4 WHERE course_code = $1`,
			code, form.Title, credits, form.Room)
		if err != nil {
			return err
		}
		// Without the field the prerequisites stay; an empty list removes them.
		if form.Prerequisites != nil {
			if err := savePrerequisites(ctx, tx, code, form.Prerequisites); err != nil {
				return err
			}
		}
		return addLog(ctx, tx, c.user, "Edit course", code+" "+form.Title)
	})
}

// adminDeleteCourse removes a course nobody has enrolled in and nothing needs.
func (s *Server) adminDeleteCourse(c *call) (any, error) {
	code := c.r.PathValue("code")
	ctx := c.ctx()
	return done, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var title string
		var enrollments int
		err := tx.QueryRow(ctx, `
			SELECT title, (SELECT COUNT(*)::int FROM enrollment WHERE course_code = $1)
			FROM course WHERE course_code = $1 FOR UPDATE`, code).Scan(&title, &enrollments)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound(fmt.Sprintf("Course %s was not found.", code))
		}
		if err != nil {
			return err
		}
		if enrollments > 0 {
			return conflict(fmt.Sprintf("%s has %d enrollments, so the course stays.", code, enrollments))
		}
		needed, err := queryList[string](ctx, tx, `SELECT course_code FROM prerequisite WHERE required_course_code = $1
			ORDER BY course_code`, code)
		if err != nil {
			return err
		}
		if len(needed) > 0 {
			return conflict(fmt.Sprintf("%s is a prerequisite of %s. Remove it there first.", code, strings.Join(needed, ", ")))
		}
		if _, err := tx.Exec(ctx, `DELETE FROM course WHERE course_code = $1`, code); err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Delete course", code+" "+title)
	})
}

// ---------- Accounts ----------

type AdminAccount struct {
	Login  string `json:"login"`
	Role   string `json:"role"`
	Name   string `json:"name" i18n:"name"`
	IsDemo bool   `json:"is_demo"`
}

func (s *Server) adminAccounts(c *call) (any, error) {
	return queryAll[AdminAccount](c.ctx(), s.db, `
		SELECT a.login, a.role, COALESCE(st.full_name, i.full_name, 'Registrar Staff') AS name, a.is_demo
		FROM user_account a
		LEFT JOIN student st ON st.student_id = a.student_id
		LEFT JOIN instructor i ON i.instructor_id = a.instructor_id
		ORDER BY CASE a.role WHEN 'registrar' THEN 1 WHEN 'instructor' THEN 2 ELSE 3 END, a.login`)
}

// adminSetPassword gives an account a new password. The account leaves the demo
// list, whose password is public, and its other sessions end.
func (s *Server) adminSetPassword(c *call) (any, error) {
	login := c.r.PathValue("login")
	var in struct {
		Password string `json:"password"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	hash, err := s.hashPassword(in.Password)
	if err != nil {
		return nil, err
	}
	ctx := c.ctx()
	return done, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE user_account SET password_hash = $2, is_demo = FALSE WHERE login = $1`, login, hash)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return notFound("That account was not found.")
		}
		if login != c.user.Login {
			if _, err := endSessions(ctx, tx, login, "password"); err != nil {
				return err
			}
		}
		return addLog(ctx, tx, c.user, "New password", login)
	})
}

func (s *Server) adminDeleteAccount(c *call) (any, error) {
	login := c.r.PathValue("login")
	if login == c.user.Login {
		return nil, conflict("You cannot delete the account you are signed in with.")
	}
	ctx := c.ctx()
	return done, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		if _, err := endSessions(ctx, tx, login, "deleted"); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM user_account WHERE login = $1`, login)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return notFound("That account was not found.")
		}
		return addLog(ctx, tx, c.user, "Delete account", login)
	})
}
