package api

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func (s *Server) getCourses(c *call) (any, error) {
	return allCourses(c.ctx(), s.db)
}

// getEnrollmentPreview is FR-03: seats, prerequisites and instructor before confirming.
func (s *Server) getEnrollmentPreview(c *call) (any, error) {
	studentID := c.r.URL.Query().Get("student")
	if err := requireOwnStudentData(c.user, studentID); err != nil {
		return nil, err
	}
	course, err := findCourse(c.ctx(), s.db, c.r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	missing, err := findMissingPrerequisites(c.ctx(), s.db, studentID, course.CourseCode)
	if err != nil {
		return nil, err
	}
	lessons, err := queryAll[CourseLesson](c.ctx(), s.db, `
		SELECT l.kind, l.day_of_week,
		       to_char(l.start_time, 'HH24:MI') AS start_time,
		       to_char(l.end_time, 'HH24:MI') AS end_time,
		       l.room, COALESCE(i.full_name, 'Not assigned') AS instructor_name,
		       l.seats_taken, l.seats_total
		FROM course_lesson l
		LEFT JOIN instructor i ON i.instructor_id = l.instructor_id
		WHERE l.course_code = $1
		ORDER BY array_position($2::text[], l.day_of_week::text), l.start_time, l.kind, l.room`,
		course.CourseCode, weekDays)
	if err != nil {
		return nil, err
	}
	return EnrollmentPreview{Course: course, MissingPrerequisites: missing, Lessons: lessons}, nil
}

// enroll registers a student for a course. The whole action is one transaction:
// either every check passes and the row is saved, or nothing changes (ROLLBACK).
//
// Row locks make the checks safe when many students press Enroll at the same
// moment. FOR UPDATE on the student stops two parallel enrollments of one student
// from both passing the time check; FOR UPDATE on the course stops two students
// from taking the last seat. Locks are always taken in the same order (student,
// then course), so two requests can never wait for each other forever.
func (s *Server) enroll(c *call) (any, error) {
	var in struct {
		StudentID  string `json:"student_id"`
		CourseCode string `json:"course_code"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	if err := requireOwnStudentData(c.user, in.StudentID); err != nil {
		return nil, err
	}
	if err := validateStudentID(in.StudentID); err != nil {
		return nil, err
	}

	ctx := c.ctx()
	var saved Enrollment
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var locked string
		err := tx.QueryRow(ctx, `SELECT student_id FROM student WHERE student_id = $1 FOR UPDATE`, in.StudentID).Scan(&locked)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound(fmt.Sprintf("Student %s was not found.", in.StudentID))
		}
		if err != nil {
			return err
		}
		err = tx.QueryRow(ctx, `SELECT course_code FROM course WHERE course_code = $1 FOR UPDATE`, in.CourseCode).Scan(&locked)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound(fmt.Sprintf("Course %s was not found.", in.CourseCode))
		}
		if err != nil {
			return err
		}
		course, err := findCourse(ctx, tx, in.CourseCode)
		if err != nil {
			return err
		}

		duplicateProblem, err := checkNoDuplicate(ctx, tx, in.StudentID, in.CourseCode)
		if err != nil {
			return err
		}
		if duplicateProblem != "" {
			return conflict(duplicateProblem)
		}

		prerequisiteProblem, err := checkPrerequisites(ctx, tx, in.StudentID, in.CourseCode)
		if err != nil {
			return err
		}
		seatsProblem := checkFreeSeats(course)
		timeProblem, err := checkTimeConflict(ctx, tx, in.StudentID, course)
		if err != nil {
			return err
		}

		problems := []string{}
		for _, problem := range []string{prerequisiteProblem, seatsProblem, timeProblem} {
			if problem != "" {
				problems = append(problems, problem)
			}
		}
		if len(problems) > 0 {
			alternatives := []Course{}
			if seatsProblem != "" || timeProblem != "" {
				if alternatives, err = findAlternatives(ctx, tx, in.StudentID, in.CourseCode); err != nil {
					return err
				}
			}
			message := problems[0]
			for _, problem := range problems[1:] {
				message += " " + problem
			}
			return &ApiError{Status: 409, Message: message,
				Extra: map[string]any{"problems": problems, "alternatives": alternatives,
					"alternatives_searched": seatsProblem != "" || timeProblem != ""}}
		}

		// A cancelled enrollment is used again. A course finished with an F gets a
		// new row with the next attempt number: the old one stays on the transcript.
		var lastID, lastAttempt int
		var lastStatus string
		err = tx.QueryRow(ctx, `
			SELECT enrollment_id, attempt, status FROM enrollment
			WHERE student_id = $1 AND course_code = $2 ORDER BY attempt DESC LIMIT 1`,
			in.StudentID, in.CourseCode).Scan(&lastID, &lastAttempt, &lastStatus)
		savedID := lastID
		insert := `INSERT INTO enrollment (student_id, course_code, attempt, enroll_date, status)
			VALUES ($1, $2, $3, $4, 'Confirmed') RETURNING enrollment_id`
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			err = tx.QueryRow(ctx, insert, in.StudentID, in.CourseCode, 1, s.today()).Scan(&savedID)
		case err != nil:
			return err
		case lastStatus == "Rejected":
			_, err = tx.Exec(ctx, `UPDATE enrollment SET status = 'Confirmed', enroll_date = $2 WHERE enrollment_id = $1`,
				lastID, s.today())
		default: // Completed with an F: checkNoDuplicate allowed a retake
			err = tx.QueryRow(ctx, insert, in.StudentID, in.CourseCode, lastAttempt+1, s.today()).Scan(&savedID)
		}
		if err != nil {
			return err
		}
		saved, err = queryOne[Enrollment](ctx, tx, enrollmentColumns+` WHERE e.enrollment_id = $1`, savedID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

func (s *Server) getStudentEnrollments(c *call) (any, error) {
	studentID := c.r.PathValue("id")
	if err := requireOwnStudentData(c.user, studentID); err != nil {
		return nil, err
	}
	enrollments, err := queryAll[Enrollment](c.ctx(), s.db, enrollmentColumns+`
		WHERE e.student_id = $1 ORDER BY e.enrollment_id`, studentID)
	if err != nil {
		return nil, err
	}
	// Only the student's own courses: the whole catalog has hundreds.
	courses, err := queryAll[Course](c.ctx(), s.db, courseColumns+`
		WHERE c.course_code IN (SELECT course_code FROM enrollment WHERE student_id = $1)`, studentID)
	if err != nil {
		return nil, err
	}
	byCode := map[string]Course{}
	for _, course := range courses {
		byCode[course.CourseCode] = course
	}
	rows := make([]EnrollmentWithCourse, len(enrollments))
	for i, enrollment := range enrollments {
		rows[i] = EnrollmentWithCourse{Enrollment: enrollment, Course: byCode[enrollment.CourseCode]}
	}
	return rows, nil
}

func (s *Server) getStudentRecords(c *call) (any, error) {
	studentID := c.r.PathValue("id")
	if err := requireOwnStudentData(c.user, studentID); err != nil {
		return nil, err
	}
	records, err := queryAll[StudentRecord](c.ctx(), s.db, `
		SELECT e.course_code, co.title, e.status, e.attempt, `+gradeColumns+`,
		       COUNT(a.class_date)::int AS classes_marked,
		       (COUNT(a.class_date) FILTER (WHERE a.present))::int AS classes_present,
		       (COUNT(a.class_date) FILTER (WHERE NOT a.present))::int AS classes_absent,
		       round(100.0 * COUNT(a.class_date) FILTER (WHERE a.present) / NULLIF(COUNT(a.class_date), 0))::int AS attendance_percent,
		       to_char(co.start_time, 'HH24:MI') AS start_time, to_char(co.end_time, 'HH24:MI') AS end_time
		FROM enrollment e
		JOIN course co ON co.course_code = e.course_code
		LEFT JOIN grade g ON g.enrollment_id = e.enrollment_id
		LEFT JOIN attendance a ON a.enrollment_id = e.enrollment_id
		WHERE e.student_id = $1 AND e.status IN ('Confirmed', 'Completed')
		GROUP BY e.enrollment_id, co.title, co.start_time, co.end_time, g.enrollment_id
		ORDER BY e.enrollment_id`, studentID)
	if err != nil {
		return nil, err
	}
	for i := range records {
		slot := Slot{StartTime: records[i].StartTime, EndTime: records[i].EndTime}
		records[i].Attendance = attendanceOf(slot, records[i].ClassesAbsent)
		records[i].settle(records[i].Attendance)
	}
	return records, nil
}
