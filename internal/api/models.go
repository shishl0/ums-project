package api

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// querier is what the pool and a transaction have in common, so one function can
// work inside or outside a transaction.
type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// queryAll returns all rows as a list of T. Struct fields are matched to columns by name.
func queryAll[T any](ctx context.Context, q querier, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByName[T])
}

// queryList returns the first column of every row, for example a list of codes.
func queryList[T any](ctx context.Context, q querier, sql string, args ...any) ([]T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[T])
}

// queryOne returns the first row; pgx.ErrNoRows means there is none.
func queryOne[T any](ctx context.Context, q querier, sql string, args ...any) (T, error) {
	rows, err := q.Query(ctx, sql, args...)
	if err != nil {
		var zero T
		return zero, err
	}
	return pgx.CollectOneRow(rows, pgx.RowToStructByName[T])
}

// User is the signed-in person, or a row of the login page's demo list.
type User struct {
	Login        string  `json:"login"`
	Role         string  `json:"role"`
	StudentID    *string `json:"-"`
	InstructorID *int    `json:"-"`
	Name         string  `json:"name" i18n:"name"`
	RefID        any     `json:"ref_id" db:"-"`
	Demo         bool    `json:"demo" db:"-"`
	Password     string  `json:"password,omitempty" db:"-"`
}

// Slot is when a course meets. Times are "HH:MM" text, which compares correctly.
type Slot struct {
	DayOfWeek string `json:"day_of_week"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
}

// CourseRef is a course mentioned in a list.
type CourseRef struct {
	CourseCode string `json:"course_code"`
	Title      string `json:"title" i18n:"name"`
}

// Course is a course with the details the pages show next to it.
type Course struct {
	CourseCode string `json:"course_code"`
	Title      string `json:"title" i18n:"name"`
	Credits    int    `json:"credits"`
	SeatsTotal int    `json:"seats_total"`
	Slot
	Room           string      `json:"room" i18n:"room"`
	InstructorID   *int        `json:"instructor_id"`
	InstructorName string      `json:"instructor_name" i18n:"name"`
	FreeSeats      int         `json:"free_seats"`
	Prerequisites  []CourseRef `json:"prerequisites"`
}

// courseColumns is the same as courseWithDetails() was in api.js.
const courseColumns = `
	SELECT c.course_code, c.title, c.credits, c.seats_total, c.day_of_week,
	       to_char(c.start_time, 'HH24:MI') AS start_time,
	       to_char(c.end_time, 'HH24:MI') AS end_time,
	       c.room, c.instructor_id,
	       COALESCE(i.full_name, 'Not assigned') AS instructor_name,
	       c.seats_total - (SELECT COUNT(*)::int FROM enrollment e
	                        WHERE e.course_code = c.course_code AND e.status = 'Confirmed') AS free_seats,
	       COALESCE((SELECT json_agg(json_build_object('course_code', r.course_code, 'title', r.title)
	                                 ORDER BY r.course_code)
	                 FROM prerequisite p JOIN course r ON r.course_code = p.required_course_code
	                 WHERE p.course_code = c.course_code), '[]'::json) AS prerequisites
	FROM course c
	LEFT JOIN instructor i ON i.instructor_id = c.instructor_id`

// EnrollmentPreview is what a student sees before confirming (FR-03).
type EnrollmentPreview struct {
	Course
	MissingPrerequisites []CourseRef    `json:"missing_prerequisites"`
	Lessons              []CourseLesson `json:"lessons"`
}

// CourseLesson is one lesson of a course in the WSP schedule. The seats are the
// numbers WSP shows; students of this portal are not counted in them.
type CourseLesson struct {
	Kind string `json:"kind"`
	Slot
	Room           string `json:"room" i18n:"room"`
	InstructorName string `json:"instructor_name" i18n:"name"`
	SeatsTaken     *int   `json:"seats_taken"`
	SeatsTotal     *int   `json:"seats_total"`
}

// Enrollment is a row of the bridge table between student and course.
type Enrollment struct {
	EnrollmentID int    `json:"enrollment_id"`
	StudentID    string `json:"student_id"`
	CourseCode   string `json:"course_code"`
	Attempt      int    `json:"attempt"` // 2 and more is a retake
	EnrollDate   string `json:"enroll_date"`
	Status       string `json:"status"`
}

const enrollmentColumns = `
	SELECT e.enrollment_id, e.student_id, e.course_code, e.attempt,
	       to_char(e.enroll_date, 'YYYY-MM-DD') AS enroll_date, e.status
	FROM enrollment e`

// EnrollmentWithCourse is one line of a student's schedule.
type EnrollmentWithCourse struct {
	Enrollment
	Course Course `json:"course"`
}

// EnrollmentRow is one line of the registrar's search.
type EnrollmentRow struct {
	Enrollment
	FullName string `json:"full_name" i18n:"name"`
	Title    string `json:"title" i18n:"name"`
}

// StudentRecord is one line of a student's grades and attendance.
type StudentRecord struct {
	CourseCode string `json:"course_code"`
	Title      string `json:"title" i18n:"name"`
	Status     string `json:"status"`
	Attempt    int    `json:"attempt"`
	Graded
	ClassesMarked     int               `json:"classes_marked"`
	ClassesPresent    int               `json:"classes_present"`
	ClassesAbsent     int               `json:"classes_absent"`
	AttendancePercent *int              `json:"attendance_percent"`
	StartTime         string            `json:"-"`
	EndTime           string            `json:"-"`
	Attendance        AttendanceSummary `json:"attendance" db:"-"`
}

// RosterStudent is one student in an instructor's course.
type RosterStudent struct {
	EnrollmentID int    `json:"enrollment_id"`
	StudentID    string `json:"student_id"`
	FullName     string `json:"full_name" i18n:"name"`
	Status       string `json:"status"`
	Attempt      int    `json:"attempt"`
	Graded
	AttendancePercent *int              `json:"attendance_percent"`
	ClassesAbsent     int               `json:"classes_absent"`
	StartTime         string            `json:"-"`
	EndTime           string            `json:"-"`
	Attendance        AttendanceSummary `json:"attendance" db:"-"`
}

// InstructorCourse is a course with its students and summary numbers.
type InstructorCourse struct {
	Course
	Students          []RosterStudent `json:"students"`
	StudentCount      int             `json:"student_count"`
	AverageGrade      *float64        `json:"average_grade"`
	AverageLetter     *string         `json:"average_letter"`
	AttendancePercent *int            `json:"attendance_percent"`
	AtRisk            int             `json:"at_risk"` // enrolled students with half of the absence limit used
}

// AttendanceMark is one student on the attendance sheet of a class date.
type AttendanceMark struct {
	EnrollmentID int    `json:"enrollment_id"`
	StudentID    string `json:"student_id"`
	FullName     string `json:"full_name" i18n:"name"`
	Present      *bool  `json:"present"`
}

// Instructor is a row of the instructor table.
type Instructor struct {
	InstructorID int    `json:"instructor_id"`
	FullName     string `json:"full_name" i18n:"name"`
	Email        string `json:"email"`
	Department   string `json:"department" i18n:"name"`
}

// Complaint is a message from a student to the registrar's office.
type Complaint struct {
	ComplaintID int        `json:"complaint_id"`
	StudentID   string     `json:"student_id"`
	FullName    string     `json:"full_name" i18n:"name"`
	CourseCode  string     `json:"course_code"`
	Subject     string     `json:"subject"`
	Message     string     `json:"message"`
	Status      string     `json:"status"`
	Reply       string     `json:"reply"`
	AnsweredBy  string     `json:"answered_by" i18n:"name"`
	AnsweredAt  *time.Time `json:"answered_at"`
	CreatedAt   time.Time  `json:"created_at"`
}

// SeatRow is one line of the free seats report.
type SeatRow struct {
	CourseCode string `json:"course_code"`
	Title      string `json:"title" i18n:"name"`
	SeatsTotal int    `json:"seats_total"`
	Confirmed  int    `json:"confirmed"`
	FreeSeats  int    `json:"free_seats"`
}

// LogRow is one line of the activity log.
type LogRow struct {
	LogID     int       `json:"log_id"`
	Registrar string    `json:"registrar" i18n:"name"`
	Action    string    `json:"action"`
	Details   string    `json:"details"`
	CreatedAt time.Time `json:"created_at"`
}

// News is one announcement.
type News struct {
	NewsID     int       `json:"news_id"`
	Title      string    `json:"title" i18n:"name"`
	Body       string    `json:"body" i18n:"name"`
	Category   string    `json:"category"`
	Pinned     bool      `json:"pinned"`
	Author     string    `json:"author" i18n:"name"`
	Source     string    `json:"source"`
	Audience   string    `json:"audience"`    // All, Students or Instructors
	CourseCode string    `json:"course_code"` // "" means the news is for everybody
	CreatedAt  time.Time `json:"created_at"`
}

// TranscriptCourse is one course on a transcript. ECTS, Points and Mark exist only
// on the official record from WSP.
type TranscriptCourse struct {
	CourseCode string `json:"course_code"`
	Title      string `json:"title" i18n:"name"`
	Credits    int    `json:"credits"`
	EnrollDate string `json:"-"`
	Status     string `json:"-"`
	Attempt    int    `json:"attempt"`
	Graded
	ClassesAbsent int      `json:"-"`
	StartTime     string   `json:"-"`
	EndTime       string   `json:"-"`
	Replaced      bool     `json:"replaced,omitempty" db:"-"` // a failed attempt that a retake replaced
	ECTS          *int     `json:"ects,omitempty" db:"-"`
	Points        *float64 `json:"points,omitempty" db:"-"`
	Mark          string   `json:"mark,omitempty" db:"-"`
}

// TranscriptTerm is the courses of one term with the term's GPA.
type TranscriptTerm struct {
	Term             string             `json:"term"`
	Courses          []TranscriptCourse `json:"courses"`
	GPA              *float64           `json:"gpa"`
	Credits          int                `json:"credits"`
	CreditsAttempted *int               `json:"credits_attempted,omitempty"`
	ECTSEarned       *int               `json:"ects_earned,omitempty"`
	ECTSAttempted    *int               `json:"ects_attempted,omitempty"`
}

// Transcript is a student's full academic record. Source says where it comes from:
// "Portal" is counted here from enrollments, "WSP" is the official record.
type Transcript struct {
	StudentID        string             `json:"student_id"`
	FullName         string             `json:"full_name" i18n:"name"`
	AdmissionYear    int                `json:"admission_year"`
	Source           string             `json:"source"`
	CopiedAt         *time.Time         `json:"copied_at,omitempty"`
	GPA              *float64           `json:"gpa"`
	CreditsEarned    int                `json:"credits_earned"`
	CreditsAttempted int                `json:"credits_attempted"`
	ECTSEarned       *int               `json:"ects_earned,omitempty"`
	ECTSAttempted    *int               `json:"ects_attempted,omitempty"`
	Terms            []TranscriptTerm   `json:"terms"`
	InProgress       []TranscriptCourse `json:"in_progress"`
}
