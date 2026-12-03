package api

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// The term the university is in. Attendance can be marked only on its class dates.
const (
	semesterStart = "2026-09-07"
	semesterEnd   = "2026-12-18"
)

var (
	weekDays          = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"} // WSP has weekend classes too
	complaintStatuses = []string{"Open", "In progress", "Resolved"}
	newsCategories    = []string{"General", "Registration", "Exams", "Cancellation", "Holiday"}
	timePattern       = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

func findCourse(ctx context.Context, q querier, courseCode string) (Course, error) {
	course, err := queryOne[Course](ctx, q, courseColumns+` WHERE c.course_code = $1`, courseCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return Course{}, notFound(fmt.Sprintf("Course %s was not found.", courseCode))
	}
	return course, err
}

func findEnrollment(ctx context.Context, q querier, enrollmentID int) (Enrollment, error) {
	enrollment, err := queryOne[Enrollment](ctx, q, enrollmentColumns+` WHERE e.enrollment_id = $1`, enrollmentID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Enrollment{}, notFound("That enrollment was not found.")
	}
	return enrollment, err
}

func allCourses(ctx context.Context, q querier) ([]Course, error) {
	return queryAll[Course](ctx, q, courseColumns+` ORDER BY c.course_code`)
}

// formatSlot writes a time slot the way messages show it: Mon 10:00-11:30.
func formatSlot(slot Slot) string {
	return fmt.Sprintf("%s %s-%s", slot.DayOfWeek, slot.StartTime, slot.EndTime)
}

// slotsOverlap is the core of FR-01 and FR-02. Courses that only touch
// (one ends at 10:30, the other starts at 10:30) do not overlap.
func slotsOverlap(a, b Slot) bool {
	return a.DayOfWeek == b.DayOfWeek && a.StartTime < b.EndTime && b.StartTime < a.EndTime
}

func confirmedCoursesOf(ctx context.Context, q querier, studentID string) ([]Course, error) {
	return queryAll[Course](ctx, q, courseColumns+`
		WHERE c.course_code IN (SELECT course_code FROM enrollment
		                        WHERE student_id = $1 AND status = 'Confirmed')
		ORDER BY c.course_code`, studentID)
}

// roundTo rounds a number to a number of decimals.
func roundTo(value float64, decimals int) float64 {
	factor := math.Pow(10, float64(decimals))
	return math.Round(value*factor) / factor
}

// textOf turns a value from JSON into trimmed text; a missing value is empty.
func textOf(value any) string {
	if value == nil {
		return ""
	}
	if number, ok := value.(float64); ok {
		return strconv.FormatFloat(number, 'f', -1, 64)
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

func requireText(value, fieldName string) (string, error) {
	text := strings.TrimSpace(value)
	if text == "" {
		return "", badRequest(fieldName + " is required.")
	}
	return text, nil
}

// requireLength stops text that does not fit its column, with a clear message.
func requireLength(text, fieldName string, limit int) error {
	if len([]rune(text)) > limit {
		return badRequest(fmt.Sprintf("%s is too long: the limit is %d characters.", fieldName, limit))
	}
	return nil
}

func validateStudentID(studentID string) error {
	if !studentIDPattern.MatchString(studentID) {
		return badRequest(fmt.Sprintf("Invalid student ID %q. The format is YYB###### (for example 25B000101).", studentID))
	}
	return nil
}

// validateScore accepts a number or a number as text. An empty box is not a 0.
func validateTimeSlot(slot Slot) error {
	if !slices.Contains(weekDays, slot.DayOfWeek) {
		return badRequest("Day must be one of Mon, Tue, Wed, Thu, Fri, Sat, Sun.")
	}
	if !timePattern.MatchString(slot.StartTime) || !timePattern.MatchString(slot.EndTime) {
		return badRequest("Start time and end time are required, in the format HH:MM.")
	}
	if slot.EndTime <= slot.StartTime {
		return badRequest("End time must be later than start time.")
	}
	return nil
}

func validateSeats(value any) (int, error) {
	seats, err := strconv.ParseFloat(textOf(value), 64)
	if err != nil || seats != math.Trunc(seats) || seats < 0 || seats > 100000 {
		return 0, badRequest("Seats must be a whole number that is not negative.")
	}
	return int(seats), nil
}

// The check functions return the problem as text, or "" when there is none.

// checkNoDuplicate refuses a second enrollment in a course. A cancelled one does
// not count, and a course finished with an F may be taken again: that is a retake.
func checkNoDuplicate(ctx context.Context, q querier, studentID, courseCode string) (string, error) {
	var status string
	var letter *string
	err := q.QueryRow(ctx, `
		SELECT e.status, g.letter FROM enrollment e
		LEFT JOIN grade g ON g.enrollment_id = e.enrollment_id
		WHERE e.student_id = $1 AND e.course_code = $2 AND e.status <> 'Rejected'
		ORDER BY e.attempt DESC LIMIT 1`, studentID, courseCode).Scan(&status, &letter)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if status == "Completed" && letter != nil && *letter == "F" {
		return "", nil // a retake
	}
	return fmt.Sprintf("You already have an enrollment in %s (status: %s).", courseCode, status), nil
}

// findMissingPrerequisites is BR-01: only a passed course counts. Confirmed is not
// finished yet, and an F is finished but not passed.
func findMissingPrerequisites(ctx context.Context, q querier, studentID, courseCode string) ([]CourseRef, error) {
	return queryAll[CourseRef](ctx, q, `
		SELECT r.course_code, r.title
		FROM prerequisite p
		JOIN course r ON r.course_code = p.required_course_code
		WHERE p.course_code = $2
		  AND NOT EXISTS (SELECT 1 FROM enrollment e
		                  LEFT JOIN grade g ON g.enrollment_id = e.enrollment_id
		                  WHERE e.student_id = $1 AND e.course_code = r.course_code AND e.status = 'Completed'
		                    AND g.letter IS DISTINCT FROM 'F')
		ORDER BY r.course_code`, studentID, courseCode)
}

func checkPrerequisites(ctx context.Context, q querier, studentID, courseCode string) (string, error) {
	missing, err := findMissingPrerequisites(ctx, q, studentID, courseCode)
	if err != nil || len(missing) == 0 {
		return "", err
	}
	names := make([]string, len(missing))
	for i, course := range missing {
		names[i] = course.CourseCode + " " + namesOf(ctx).name(course.Title)
	}
	return fmt.Sprintf("Missing prerequisite (you must pass it first): %s.", strings.Join(names, ", ")), nil
}

func checkFreeSeats(course Course) string {
	if course.FreeSeats <= 0 {
		return fmt.Sprintf("Course is full: %s has 0 free seats.", course.CourseCode)
	}
	return ""
}

// checkTimeConflict is FR-01.
func checkTimeConflict(ctx context.Context, q querier, studentID string, course Course) (string, error) {
	mine, err := confirmedCoursesOf(ctx, q, studentID)
	if err != nil {
		return "", err
	}
	for _, other := range mine {
		if other.CourseCode != course.CourseCode && slotsOverlap(other.Slot, course.Slot) {
			return fmt.Sprintf("Time conflict with %s (%s).", other.CourseCode, formatSlot(other.Slot)), nil
		}
	}
	return "", nil
}

// checkInstructorConflict is FR-02: an instructor cannot be in two places at once.
func checkInstructorConflict(ctx context.Context, q querier, instructorID *int, slot Slot, courseCode string) (string, error) {
	if instructorID == nil {
		return "", nil
	}
	courses, err := queryAll[Course](ctx, q, courseColumns+` WHERE c.instructor_id = $1 ORDER BY c.course_code`, *instructorID)
	if err != nil {
		return "", err
	}
	for _, other := range courses {
		if other.CourseCode != courseCode && slotsOverlap(other.Slot, slot) {
			return fmt.Sprintf("Instructor conflict: %s already teaches %s (%s).",
				namesOf(ctx).name(other.InstructorName), other.CourseCode, formatSlot(other.Slot)), nil
		}
	}
	return "", nil
}

// findStudentConflicts lists enrolled students who would get a clash if the course
// moved. One query brings every other confirmed course of every enrolled student,
// in the order of enrollment and then of course code; the first clash of a student
// is reported.
func findStudentConflicts(ctx context.Context, q querier, courseCode string, slot Slot) ([]string, error) {
	type otherCourse struct {
		StudentID  string
		FullName   string
		CourseCode string
		Slot
	}
	others, err := queryAll[otherCourse](ctx, q, `
		SELECT e.student_id, st.full_name, o.course_code, o.day_of_week,
		       to_char(o.start_time, 'HH24:MI') AS start_time, to_char(o.end_time, 'HH24:MI') AS end_time
		FROM enrollment e
		JOIN student st ON st.student_id = e.student_id
		JOIN enrollment oe ON oe.student_id = e.student_id AND oe.status = 'Confirmed' AND oe.course_code <> e.course_code
		JOIN course o ON o.course_code = oe.course_code
		WHERE e.course_code = $1 AND e.status = 'Confirmed'
		ORDER BY e.enrollment_id, o.course_code`, courseCode)
	if err != nil {
		return nil, err
	}
	conflicts := []string{}
	reported := map[string]bool{}
	for _, other := range others {
		if !reported[other.StudentID] && slotsOverlap(other.Slot, slot) {
			reported[other.StudentID] = true
			conflicts = append(conflicts, fmt.Sprintf("%s %s (has %s, %s)",
				other.StudentID, namesOf(ctx).name(other.FullName), other.CourseCode, formatSlot(other.Slot)))
		}
	}
	return conflicts, nil
}

// alternativesLimit keeps the list short: the real catalog has hundreds of courses.
const alternativesLimit = 8

// findAlternatives suggests only courses the student could really enroll in,
// courses of the same department first. What the student has is read once, and
// the rules of checkTimeConflict, checkPrerequisites and checkNoDuplicate are then
// applied to every course here, without a query per course.
func findAlternatives(ctx context.Context, q querier, studentID, rejectedCourseCode string) ([]Course, error) {
	courses, err := allCourses(ctx, q)
	if err != nil {
		return nil, err
	}
	mine, err := confirmedCoursesOf(ctx, q, studentID)
	if err != nil {
		return nil, err
	}
	// BR-01: a course counts as passed when it is Completed without an F.
	passed, err := queryList[string](ctx, q, `
		SELECT DISTINCT e.course_code FROM enrollment e
		LEFT JOIN grade g ON g.enrollment_id = e.enrollment_id
		WHERE e.student_id = $1 AND e.status = 'Completed' AND g.letter IS DISTINCT FROM 'F'`,
		studentID)
	if err != nil {
		return nil, err
	}
	// The newest attempt of every course the student has not cancelled.
	type attempt struct {
		CourseCode string
		Status     string
		Letter     *string
	}
	latest, err := queryAll[attempt](ctx, q, `
		SELECT DISTINCT ON (e.course_code) e.course_code, e.status, g.letter
		FROM enrollment e LEFT JOIN grade g ON g.enrollment_id = e.enrollment_id
		WHERE e.student_id = $1 AND e.status <> 'Rejected'
		ORDER BY e.course_code, e.attempt DESC`, studentID)
	if err != nil {
		return nil, err
	}
	taken := map[string]bool{} // checkNoDuplicate would refuse these
	for _, row := range latest {
		retake := row.Status == "Completed" && row.Letter != nil && *row.Letter == "F"
		taken[row.CourseCode] = !retake
	}

	department := courseDepartment(rejectedCourseCode)
	slices.SortStableFunc(courses, func(a, b Course) int {
		return boolOrder(courseDepartment(b.CourseCode) == department) - boolOrder(courseDepartment(a.CourseCode) == department)
	})
	alternatives := []Course{}
	for _, course := range courses {
		if len(alternatives) == alternativesLimit {
			break
		}
		if course.CourseCode == rejectedCourseCode || checkFreeSeats(course) != "" || taken[course.CourseCode] {
			continue
		}
		clash := slices.ContainsFunc(mine, func(other Course) bool {
			return other.CourseCode != course.CourseCode && slotsOverlap(other.Slot, course.Slot)
		})
		missing := slices.ContainsFunc(course.Prerequisites, func(required CourseRef) bool {
			return !slices.Contains(passed, required.CourseCode)
		})
		if !clash && !missing {
			alternatives = append(alternatives, course)
		}
	}
	return alternatives, nil
}

// courseDepartment is the letters at the start of a course code: CS from CS101.
func courseDepartment(code string) string {
	return code[:strings.IndexFunc(code+"0", func(r rune) bool { return r >= '0' && r <= '9' })]
}

func boolOrder(value bool) int {
	if value {
		return 1
	}
	return 0
}

// classDatesOf lists the past class dates of a course, newest first. Dates that
// already have marks stay in the list even if the course moved to another day.
func classDatesOf(ctx context.Context, q querier, course Course, today string) ([]string, error) {
	dates := map[string]bool{}
	lastDate := min(today, semesterEnd)
	first, err := time.Parse("2006-01-02", semesterStart)
	if err != nil {
		return nil, err
	}
	for day := first; day.Format("2006-01-02") <= lastDate; day = day.AddDate(0, 0, 1) {
		if day.Format("Mon") == course.DayOfWeek {
			dates[day.Format("2006-01-02")] = true
		}
	}

	rows, err := q.Query(ctx, `
		SELECT DISTINCT to_char(a.class_date, 'YYYY-MM-DD')
		FROM attendance a JOIN enrollment e ON e.enrollment_id = a.enrollment_id
		WHERE e.course_code = $1 AND e.status IN ('Confirmed', 'Completed')`, course.CourseCode)
	if err != nil {
		return nil, err
	}
	marked, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, date := range marked {
		dates[date] = true
	}

	list := make([]string, 0, len(dates))
	for date := range dates {
		list = append(list, date)
	}
	slices.Sort(list)
	slices.Reverse(list)
	return list, nil
}

// addLog writes one line of the activity log, inside the same transaction as the change.
func addLog(ctx context.Context, q querier, user *User, action, details string) error {
	_, err := q.Exec(ctx, `INSERT INTO registrar_log (registrar, action, details) VALUES ($1, $2, $3)`,
		user.Name, action, details)
	return err
}
