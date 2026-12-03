package api

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func (s *Server) searchEnrollments(c *call) (any, error) {
	return s.findEnrollments(c)
}

// findEnrollments is the registrar's search: ?student= and ?course= narrow it. The
// page and the CSV file use the same filters.
func (s *Server) findEnrollments(c *call) ([]EnrollmentRow, error) {
	studentID := c.r.URL.Query().Get("student")
	courseCode := c.r.URL.Query().Get("course")
	if studentID != "" {
		if err := validateStudentID(studentID); err != nil {
			return nil, err
		}
	}
	return queryAll[EnrollmentRow](c.ctx(), s.db, `
		SELECT e.enrollment_id, e.student_id, e.course_code, e.attempt,
		       to_char(e.enroll_date, 'YYYY-MM-DD') AS enroll_date, e.status,
		       st.full_name, co.title
		FROM enrollment e
		JOIN student st ON st.student_id = e.student_id
		JOIN course co ON co.course_code = e.course_code
		WHERE ($1 = '' OR e.student_id = $1) AND ($2 = '' OR e.course_code = $2)
		ORDER BY e.course_code, e.student_id`, studentID, courseCode)
}

func (s *Server) cancelEnrollment(c *call) (any, error) {
	enrollmentID, err := c.id()
	if err != nil {
		return nil, err
	}
	var in struct {
		Reason string `json:"reason"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	reason, err := requireText(in.Reason, "Reason")
	if err != nil {
		return nil, err
	}
	ctx := c.ctx()
	return done, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		enrollment, err := findEnrollment(ctx, tx, enrollmentID)
		if err != nil {
			return err
		}
		if enrollment.Status != "Confirmed" && enrollment.Status != "Waitlisted" {
			return conflict(fmt.Sprintf("An enrollment with status %s cannot be cancelled.", enrollment.Status))
		}
		if _, err := tx.Exec(ctx, `UPDATE enrollment SET status = 'Rejected' WHERE enrollment_id = $1`, enrollmentID); err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Cancel enrollment",
			fmt.Sprintf("%s from %s. Reason: %s", enrollment.StudentID, enrollment.CourseCode, reason))
	})
}

func (s *Server) getInstructors(c *call) (any, error) {
	return queryAll[Instructor](c.ctx(), s.db, `
		SELECT instructor_id, full_name, email, department FROM instructor ORDER BY instructor_id`)
}

// changeCourseTime moves a course. An instructor conflict blocks the change. A
// conflict of enrolled students only warns: the first call returns saved=false with
// the list, and the change is saved when the registrar confirms it.
func (s *Server) changeCourseTime(c *call) (any, error) {
	answer, err := s.changeCourseTimeIn(c)
	if result, ok := answer.(map[string]any); ok {
		if conflicts, ok := result["studentConflicts"].([]string); ok {
			result["studentConflicts"] = translateAll(c.lang(), conflicts)
		}
	}
	return answer, err
}

func (s *Server) changeCourseTimeIn(c *call) (any, error) {
	var in struct {
		Slot
		ConfirmConflicts bool `json:"confirm_conflicts"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	if err := validateTimeSlot(in.Slot); err != nil {
		return nil, err
	}
	ctx := c.ctx()
	var answer map[string]any
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		course, err := findCourse(ctx, tx, c.r.PathValue("code"))
		if err != nil {
			return err
		}
		instructorProblem, err := checkInstructorConflict(ctx, tx, course.InstructorID, in.Slot, course.CourseCode)
		if err != nil {
			return err
		}
		if instructorProblem != "" {
			return conflict(instructorProblem)
		}
		studentConflicts, err := findStudentConflicts(ctx, tx, course.CourseCode, in.Slot)
		if err != nil {
			return err
		}
		if len(studentConflicts) > 0 && !in.ConfirmConflicts {
			answer = map[string]any{"saved": false, "studentConflicts": studentConflicts}
			return nil
		}
		_, err = tx.Exec(ctx, `UPDATE course SET day_of_week = $2, start_time = $3::time, end_time = $4::time WHERE course_code = $1`,
			course.CourseCode, in.DayOfWeek, in.StartTime, in.EndTime)
		if err != nil {
			return err
		}
		answer = map[string]any{"saved": true, "studentConflicts": studentConflicts}
		return addLog(ctx, tx, c.user, "Change course time",
			fmt.Sprintf("%s from %s to %s", course.CourseCode, formatSlot(course.Slot), formatSlot(in.Slot)))
	})
	if err != nil {
		return nil, err
	}
	return answer, nil
}

func (s *Server) assignInstructor(c *call) (any, error) {
	var in struct {
		InstructorID int `json:"instructor_id"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	ctx := c.ctx()
	return done, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		course, err := findCourse(ctx, tx, c.r.PathValue("code"))
		if err != nil {
			return err
		}
		var name string
		err = tx.QueryRow(ctx, `SELECT full_name FROM instructor WHERE instructor_id = $1`, in.InstructorID).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return badRequest("Please choose an instructor.")
		}
		if err != nil {
			return err
		}
		problem, err := checkInstructorConflict(ctx, tx, &in.InstructorID, course.Slot, course.CourseCode)
		if err != nil {
			return err
		}
		if problem != "" {
			return conflict(problem)
		}
		if _, err := tx.Exec(ctx, `UPDATE course SET instructor_id = $2 WHERE course_code = $1`, course.CourseCode, in.InstructorID); err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Assign instructor", fmt.Sprintf("%s is now taught by %s", course.CourseCode, name))
	})
}

func (s *Server) changeCourseSeats(c *call) (any, error) {
	var in struct {
		Seats any `json:"seats"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	seats, err := validateSeats(in.Seats)
	if err != nil {
		return nil, err
	}
	ctx := c.ctx()
	return done, pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var locked string
		err := tx.QueryRow(ctx, `SELECT course_code FROM course WHERE course_code = $1 FOR UPDATE`, c.r.PathValue("code")).Scan(&locked)
		if errors.Is(err, pgx.ErrNoRows) {
			return notFound(fmt.Sprintf("Course %s was not found.", c.r.PathValue("code")))
		}
		if err != nil {
			return err
		}
		course, err := findCourse(ctx, tx, c.r.PathValue("code"))
		if err != nil {
			return err
		}
		confirmed := course.SeatsTotal - course.FreeSeats
		if seats < confirmed {
			return conflict(fmt.Sprintf("%s already has %d confirmed students, so seats cannot be %d.", course.CourseCode, confirmed, seats))
		}
		if _, err := tx.Exec(ctx, `UPDATE course SET seats_total = $2 WHERE course_code = $1`, course.CourseCode, seats); err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Change seats", fmt.Sprintf("%s from %d to %d", course.CourseCode, course.SeatsTotal, seats))
	})
}

func (s *Server) getFreeSeatsReport(c *call) (any, error) {
	return freeSeatsReport(c.ctx(), s.db)
}

// freeSeatsReport is the project's main SQL query: seats minus confirmed
// enrollments, from the fewest free seats.
func freeSeatsReport(ctx context.Context, q querier) ([]SeatRow, error) {
	return queryAll[SeatRow](ctx, q, `
		SELECT c.course_code, c.title, c.seats_total,
		       COUNT(e.enrollment_id)::int AS confirmed,
		       c.seats_total - COUNT(e.enrollment_id)::int AS free_seats
		FROM course c
		LEFT JOIN enrollment e ON e.course_code = c.course_code AND e.status = 'Confirmed'
		GROUP BY c.course_code, c.title, c.seats_total
		ORDER BY free_seats, c.course_code`)
}

func (s *Server) getRegistrarLog(c *call) (any, error) {
	return queryAll[LogRow](c.ctx(), s.db, `
		SELECT log_id, registrar, action, details, created_at FROM registrar_log ORDER BY log_id DESC`)
}
