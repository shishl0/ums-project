package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// rosterSelect lists the students of courses with their grade and attendance; a
// condition on the course completes it. Cancelled students are not in it.
//
// The condition takes one plain value (a course code or an instructor), not a
// list: PostgreSQL then keeps one plan for the query and reuses it, while a list
// parameter (= ANY($1)) makes it plan the query again on every call. Measured on
// the load data, the list form was slower than the old query per course.
const rosterSelect = `
		SELECT e.course_code, e.enrollment_id, e.student_id, st.full_name, e.status, e.attempt, ` + gradeColumns + `,
		       round(100.0 * COUNT(a.class_date) FILTER (WHERE a.present) / NULLIF(COUNT(a.class_date), 0))::int AS attendance_percent,
		       (COUNT(a.class_date) FILTER (WHERE NOT a.present))::int AS classes_absent,
		       to_char(co.start_time, 'HH24:MI') AS start_time, to_char(co.end_time, 'HH24:MI') AS end_time
		FROM enrollment e
		JOIN student st ON st.student_id = e.student_id
		JOIN course co ON co.course_code = e.course_code
		LEFT JOIN grade g ON g.enrollment_id = e.enrollment_id
		LEFT JOIN attendance a ON a.enrollment_id = e.enrollment_id
		WHERE e.status IN ('Confirmed', 'Completed') AND `

const rosterGroup = `
		GROUP BY e.enrollment_id, st.full_name, co.start_time, co.end_time, g.enrollment_id
		ORDER BY e.enrollment_id`

// rosters runs rosterSelect with a condition and gives the students by course code.
func rosters(ctx context.Context, q querier, condition string, value any) (map[string][]RosterStudent, error) {
	type rosterRow struct {
		CourseCode string
		RosterStudent
	}
	rows, err := queryAll[rosterRow](ctx, q, rosterSelect+condition+rosterGroup, value)
	if err != nil {
		return nil, err
	}
	byCourse := map[string][]RosterStudent{}
	for _, row := range rows {
		student := row.RosterStudent
		student.Attendance = attendanceOf(Slot{StartTime: student.StartTime, EndTime: student.EndTime}, student.ClassesAbsent)
		student.settle(student.Attendance)
		byCourse[row.CourseCode] = append(byCourse[row.CourseCode], student)
	}
	return byCourse, nil
}

// rosterOf lists the students of one course.
func rosterOf(ctx context.Context, q querier, courseCode string) ([]RosterStudent, error) {
	byCourse, err := rosters(ctx, q, `e.course_code = $1`, courseCode)
	if err != nil {
		return nil, err
	}
	if byCourse[courseCode] == nil {
		return []RosterStudent{}, nil
	}
	return byCourse[courseCode], nil
}

func (s *Server) getCourseRoster(c *call) (any, error) {
	course, err := requireOwnCourse(c.ctx(), s.db, c.user, c.r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	return rosterOf(c.ctx(), s.db, course.CourseCode)
}

// getInstructorCourses returns the instructor's courses with the summary numbers.
// The students and the attendance of all the courses come in one query each, not
// in two queries per course.
func (s *Server) getInstructorCourses(c *call) (any, error) {
	instructorID, err := strconv.Atoi(c.r.PathValue("id"))
	if err != nil || c.user.InstructorID == nil || *c.user.InstructorID != instructorID {
		return nil, denied("Access denied: instructors can see only their own courses.")
	}
	ctx := c.ctx()
	courses, err := queryAll[Course](ctx, s.db, courseColumns+` WHERE c.instructor_id = $1 ORDER BY c.course_code`, instructorID)
	if err != nil {
		return nil, err
	}
	byCourse, err := rosters(ctx, s.db, `co.instructor_id = $1`, instructorID)
	if err != nil {
		return nil, err
	}
	type coursePercent struct {
		CourseCode string
		Percent    *int
	}
	percents, err := queryAll[coursePercent](ctx, s.db, `
		SELECT e.course_code, round(100.0 * COUNT(*) FILTER (WHERE a.present) / NULLIF(COUNT(*), 0))::int AS percent
		FROM attendance a
		JOIN enrollment e ON e.enrollment_id = a.enrollment_id
		JOIN course co ON co.course_code = e.course_code
		WHERE co.instructor_id = $1 AND e.status IN ('Confirmed', 'Completed')
		GROUP BY e.course_code`, instructorID)
	if err != nil {
		return nil, err
	}
	percentOf := map[string]*int{}
	for _, row := range percents {
		percentOf[row.CourseCode] = row.Percent
	}

	results := make([]InstructorCourse, len(courses))
	for i, course := range courses {
		students := byCourse[course.CourseCode]
		if students == nil {
			students = []RosterStudent{}
		}
		result := InstructorCourse{Course: course, Students: students, StudentCount: len(students),
			AttendancePercent: percentOf[course.CourseCode]}
		for _, student := range students {
			if student.Status == "Confirmed" && student.Attendance.Status != "ok" {
				result.AtRisk++
			}
		}

		// The average of the totals of students whose result is known.
		total, graded := 0.0, 0
		for _, student := range students {
			if student.Letter != nil && student.Score != nil {
				total += *student.Score
				graded++
			}
		}
		if graded > 0 {
			average := roundTo(total/float64(graded), 1)
			letter := letterFor(average)
			result.AverageGrade = &average
			result.AverageLetter = &letter
		}
		results[i] = result
	}
	return results, nil
}

func (s *Server) getClassDates(c *call) (any, error) {
	course, err := requireOwnCourse(c.ctx(), s.db, c.user, c.r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	return classDatesOf(c.ctx(), s.db, course, s.today())
}

func (s *Server) getAttendanceSheet(c *call) (any, error) {
	course, err := requireOwnCourse(c.ctx(), s.db, c.user, c.r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	classDate := c.r.URL.Query().Get("date")
	dates, err := classDatesOf(c.ctx(), s.db, course, s.today())
	if err != nil {
		return nil, err
	}
	if !slices.Contains(dates, classDate) {
		return nil, badRequest(fmt.Sprintf("%s is not a past class date of %s.", classDate, course.CourseCode))
	}
	return queryAll[AttendanceMark](c.ctx(), s.db, `
		SELECT e.enrollment_id, e.student_id, st.full_name, a.present
		FROM enrollment e
		JOIN student st ON st.student_id = e.student_id
		LEFT JOIN attendance a ON a.enrollment_id = e.enrollment_id AND a.class_date = $2::date
		WHERE e.course_code = $1 AND e.status IN ('Confirmed', 'Completed')
		ORDER BY e.enrollment_id`, course.CourseCode, classDate)
}

func (s *Server) setAttendance(c *call) (any, error) {
	enrollmentID, err := c.id()
	if err != nil {
		return nil, err
	}
	var in struct {
		ClassDate string `json:"class_date"`
		Present   any    `json:"present"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	enrollment, err := requireOwnRosterEnrollment(c.ctx(), s.db, c.user, enrollmentID)
	if err != nil {
		return nil, err
	}
	course, err := findCourse(c.ctx(), s.db, enrollment.CourseCode)
	if err != nil {
		return nil, err
	}
	dates, err := classDatesOf(c.ctx(), s.db, course, s.today())
	if err != nil {
		return nil, err
	}
	if !slices.Contains(dates, in.ClassDate) {
		return nil, badRequest(fmt.Sprintf("%s is not a past class date of %s.", in.ClassDate, enrollment.CourseCode))
	}
	present, isBool := in.Present.(bool)
	if !isBool {
		return nil, badRequest("Attendance must be present or absent.")
	}
	ctx := c.ctx()
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// The row lock makes two marks of one student wait for each other, so the
		// count before a mark is always the one the last mark left.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM enrollment WHERE enrollment_id = $1 FOR UPDATE`, enrollmentID); err != nil {
			return err
		}
		absentBefore, err := absencesOf(ctx, tx, enrollmentID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO attendance (enrollment_id, class_date, present) VALUES ($1, $2::date, $3)
			ON CONFLICT (enrollment_id, class_date) DO UPDATE SET present = EXCLUDED.present`,
			enrollmentID, in.ClassDate, present)
		if err != nil {
			return err
		}
		return noteAttendanceChange(ctx, tx, enrollmentID, absentBefore)
	})
	if err != nil {
		return nil, err
	}
	return done, nil
}

// setGrade saves the parts of one student's grade: the two attestations and the
// final exam (grading.go). A course that is published already gets its letter
// again, from the new parts and the absences.
func (s *Server) setGrade(c *call) (any, error) {
	enrollmentID, err := c.id()
	if err != nil {
		return nil, err
	}
	var in struct {
		Attestation1 any `json:"attestation1"`
		Attestation2 any `json:"attestation2"`
		FinalExam    any `json:"final_exam"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	parts, err := readGradeParts(in.Attestation1, in.Attestation2, in.FinalExam)
	if err != nil {
		return nil, err
	}
	ctx := c.ctx()
	enrollment, err := requireOwnRosterEnrollment(ctx, s.db, c.user, enrollmentID)
	if err != nil {
		return nil, err
	}
	attendance, err := enrollmentAttendance(ctx, s.db, enrollmentID)
	if err != nil {
		return nil, err
	}
	graded := Graded{GradeParts: parts}
	graded.settle(attendance)
	var stored *string // the letter of a published course; in progress it is worked out each time
	if enrollment.Status == "Completed" {
		stored = graded.Letter
	}
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		before, err := queryOne[GradeParts](ctx, tx, `
			SELECT attestation1::float8 AS attestation1, attestation2::float8 AS attestation2,
			       final_exam::float8 AS final_exam
			FROM grade WHERE enrollment_id = $1 FOR UPDATE`, enrollmentID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO grade (enrollment_id, attestation1, attestation2, final_exam, letter) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (enrollment_id) DO UPDATE SET attestation1 = EXCLUDED.attestation1,
				attestation2 = EXCLUDED.attestation2, final_exam = EXCLUDED.final_exam, letter = EXCLUDED.letter`,
			enrollmentID, parts.Attestation1, parts.Attestation2, parts.FinalExam, stored)
		if err != nil {
			return err
		}
		if enrollment.Status != "Confirmed" {
			return nil // a published course had its retake notice then
		}
		return noteRetakeRisk(ctx, tx, enrollment, before, parts)
	})
	if err != nil {
		return nil, err
	}
	return graded, nil
}

// publishGrades ends the course for the students whose result is known: the final
// exam is in, or a rule of the syllabus has made the course an F (absences, or no
// admission to the final). Their enrollment becomes Completed with the letter fixed,
// so the course moves to the transcript; a D or better counts as a passed
// prerequisite. Everybody else stays Confirmed. An F brings a retake notification.
func (s *Server) publishGrades(c *call) (any, error) {
	ctx := c.ctx()
	course, err := requireOwnCourse(ctx, s.db, c.user, c.r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	published, withoutResult := 0, 0
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// Two publishings at once must not both work: the course row is locked.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM course WHERE course_code = $1 FOR UPDATE`, course.CourseCode); err != nil {
			return err
		}
		roster, err := rosterOf(ctx, tx, course.CourseCode)
		if err != nil {
			return err
		}
		var ids, failed []int
		var letters []string
		for _, student := range roster {
			if student.Status != "Confirmed" {
				continue
			}
			if student.Letter == nil {
				withoutResult++
				continue
			}
			ids = append(ids, student.EnrollmentID)
			letters = append(letters, *student.Letter)
			if *student.Letter == "F" {
				failed = append(failed, student.EnrollmentID)
			}
		}
		published = len(ids)
		if published == 0 {
			return nil
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO grade (enrollment_id, letter)
			SELECT id, letter FROM unnest($1::int[], $2::text[]) AS fixed(id, letter)
			ON CONFLICT (enrollment_id) DO UPDATE SET letter = EXCLUDED.letter`, ids, letters); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE enrollment SET status = 'Completed' WHERE enrollment_id = ANY($1)`, ids); err != nil {
			return err
		}
		params, err := jsonText(map[string]any{"course_code": course.CourseCode, "title": course.Title})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO notification (login, kind, params)
			SELECT a.login, 'retake', $2::jsonb
			FROM enrollment e
			JOIN user_account a ON a.student_id = e.student_id
			WHERE e.enrollment_id = ANY($1)
			ORDER BY e.enrollment_id`, failed, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"published": published, "without_result": withoutResult}, nil
}
