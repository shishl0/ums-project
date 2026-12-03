package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Check-in by the student, the way KBTU does it: during class the instructor opens
// a short window and shows a 4-digit code, and the students in the room type it to
// mark themselves present. The check-in is for today in Almaty, one per course and
// day, and only while the lesson goes on: a lesson that is over, another day or a
// day outside the term has none. It writes the same attendance table as the
// instructor's sheet, so the absence limit and every report count it.

const (
	checkinDefaultMinutes = 10
	checkinMinMinutes     = 2
	checkinMaxMinutes     = 30
	checkinTries          = 5 // wrong codes a student may type in one window
	// A check-in may open this long before the lesson starts, while students sit down.
	checkinEarly = 10 * time.Minute
)

// lessonEnd says when the lesson of a course that goes on now ends: on its class
// day in the term, from checkinEarly before the start until the end. At any other
// time there is no lesson, and so no check-in.
func lessonEnd(course Course, now time.Time) (time.Time, bool) {
	local := now.In(almaty)
	today := local.Format("2006-01-02")
	start, err1 := time.ParseInLocation("2006-01-02 15:04", today+" "+course.StartTime, almaty)
	end, err2 := time.ParseInLocation("2006-01-02 15:04", today+" "+course.EndTime, almaty)
	if err1 != nil || err2 != nil || local.Format("Mon") != course.DayOfWeek || today < semesterStart || today > semesterEnd {
		return time.Time{}, false
	}
	if local.Before(start.Add(-checkinEarly)) || !local.Before(end) {
		return time.Time{}, false
	}
	return end, true
}

var checkinCodePattern = regexp.MustCompile(`^[0-9]{4}$`)

// CheckinSession is today's check-in of a course, as its instructor sees it.
type CheckinSession struct {
	CheckinID   int       `json:"checkin_id"`
	ClassDate   string    `json:"class_date"`
	Code        string    `json:"code"`
	OpensAt     time.Time `json:"opens_at"`
	ClosesAt    time.Time `json:"closes_at"`
	Open        bool      `json:"open" db:"-"`
	SecondsLeft int       `json:"seconds_left" db:"-"`
}

// CheckinStudent is one Confirmed student on the check-in list. Present is today's
// mark: nil when there is none yet, false after "mark the rest absent".
type CheckinStudent struct {
	EnrollmentID int    `json:"enrollment_id"`
	StudentID    string `json:"student_id"`
	FullName     string `json:"full_name" i18n:"name"`
	Present      *bool  `json:"present"`
	CheckedIn    bool   `json:"checked_in" db:"-"`
}

// CheckinView is what the instructor's panel shows: today's check-in, if there is
// one, and who of the course's students is marked present today.
type CheckinView struct {
	CourseCode string           `json:"course_code"`
	Title      string           `json:"title" i18n:"name"`
	Today      string           `json:"today"`
	CanOpen    bool             `json:"can_open"` // the lesson goes on now (lessonEnd)
	Session    *CheckinSession  `json:"session"`
	Students   []CheckinStudent `json:"students"`
	CheckedIn  int              `json:"checked_in"`
}

// OpenCheckin is a check-in a student can use right now. It never has the code:
// the code is shown only in the classroom.
type OpenCheckin struct {
	CourseCode  string    `json:"course_code"`
	Title       string    `json:"title" i18n:"name"`
	ClosesAt    time.Time `json:"closes_at"`
	SecondsLeft int       `json:"seconds_left" db:"-"`
	CheckedIn   bool      `json:"checked_in"`
	TriesLeft   int       `json:"tries_left"`
}

// secondsUntil is the whole seconds from now to a moment, never below zero.
func secondsUntil(now, moment time.Time) int {
	return max(0, int(math.Ceil(moment.Sub(now).Seconds())))
}

// newCheckinCode makes a random 4-digit code that is not the previous one, so a
// code seen in the last window does not work in the next.
func newCheckinCode(previous string) (string, error) {
	for {
		n, err := rand.Int(rand.Reader, big.NewInt(10000))
		if err != nil {
			return "", err
		}
		if code := fmt.Sprintf("%04d", n.Int64()); code != previous {
			return code, nil
		}
	}
}

// windowMinutes reads how long a check-in stays open: 10 minutes when nothing is
// given, otherwise a whole number from 2 to 30.
func windowMinutes(value any) (int, error) {
	text := textOf(value)
	if text == "" {
		return checkinDefaultMinutes, nil
	}
	minutes, err := strconv.ParseFloat(text, 64)
	if err != nil || minutes != math.Trunc(minutes) || minutes < checkinMinMinutes || minutes > checkinMaxMinutes {
		return 0, badRequest(fmt.Sprintf("A check-in can stay open from %d to %d minutes.", checkinMinMinutes, checkinMaxMinutes))
	}
	return int(minutes), nil
}

// loadCheckinView builds the instructor's panel for today.
func (s *Server) loadCheckinView(ctx context.Context, q querier, course Course) (CheckinView, error) {
	now, today := s.now(), s.today()
	view := CheckinView{CourseCode: course.CourseCode, Title: course.Title, Today: today}
	_, view.CanOpen = lessonEnd(course, now)
	session, err := queryOne[CheckinSession](ctx, q, `
		SELECT checkin_id, to_char(class_date, 'YYYY-MM-DD') AS class_date, code, opens_at, closes_at
		FROM checkin_session WHERE course_code = $1 AND class_date = $2::date`, course.CourseCode, today)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return view, err
	default:
		session.Open = !now.Before(session.OpensAt) && now.Before(session.ClosesAt)
		if session.Open {
			session.SecondsLeft = secondsUntil(now, session.ClosesAt)
		}
		view.Session = &session
	}
	view.Students, err = queryAll[CheckinStudent](ctx, q, `
		SELECT e.enrollment_id, e.student_id, st.full_name, a.present
		FROM enrollment e
		JOIN student st ON st.student_id = e.student_id
		LEFT JOIN attendance a ON a.enrollment_id = e.enrollment_id AND a.class_date = $2::date
		WHERE e.course_code = $1 AND e.status = 'Confirmed'
		ORDER BY e.enrollment_id`, course.CourseCode, today)
	if err != nil {
		return view, err
	}
	for i, student := range view.Students {
		if student.Present != nil && *student.Present {
			view.Students[i].CheckedIn = true
			view.CheckedIn++
		}
	}
	return view, nil
}

// getCheckin is the instructor's panel: today's check-in and who is marked present.
func (s *Server) getCheckin(c *call) (any, error) {
	course, err := requireOwnCourse(c.ctx(), s.db, c.user, c.r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	return s.loadCheckinView(c.ctx(), s.db, course)
}

// openCheckin opens today's check-in of an own course for some minutes, with a
// random code. An open one is given back as it is; one that has closed opens again
// as a new window with a new code, and the wrong tries start again from zero.
// Every Confirmed student of the course gets a checkin notification when a new
// window starts.
func (s *Server) openCheckin(c *call) (any, error) {
	ctx := c.ctx()
	course, err := requireOwnCourse(ctx, s.db, c.user, c.r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	var in struct {
		Minutes any `json:"minutes"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	minutes, err := windowMinutes(in.Minutes)
	if err != nil {
		return nil, err
	}
	now, today := s.now(), s.today()
	end, ok := lessonEnd(course, now)
	if !ok {
		return nil, conflict(fmt.Sprintf("A check-in can be opened only during the lesson: %s meets on %s.",
			course.CourseCode, formatSlot(course.Slot)))
	}
	// The window closes with the lesson at the latest.
	closesAt := now.Add(time.Duration(minutes) * time.Minute)
	if closesAt.After(end) {
		closesAt = end
	}

	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		code, err := newCheckinCode("")
		if err != nil {
			return err
		}
		// ON CONFLICT makes a double click safe: the second request waits for the
		// first and then finds its row.
		var id int
		err = tx.QueryRow(ctx, `
			INSERT INTO checkin_session (course_code, class_date, code, opened_by, opens_at, closes_at)
			VALUES ($1, $2::date, $3, $4, $5, $6)
			ON CONFLICT (course_code, class_date) DO NOTHING
			RETURNING checkin_id`, course.CourseCode, today, code, c.user.InstructorID, now, closesAt).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			var oldCode string
			var oldClosesAt time.Time
			err = tx.QueryRow(ctx, `
				SELECT checkin_id, code, closes_at FROM checkin_session
				WHERE course_code = $1 AND class_date = $2::date FOR UPDATE`,
				course.CourseCode, today).Scan(&id, &oldCode, &oldClosesAt)
			if err != nil {
				return err
			}
			if now.Before(oldClosesAt) {
				return nil // still open: nothing changes, and nobody is told twice
			}
			if code, err = newCheckinCode(oldCode); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
				UPDATE checkin_session SET code = $2, opened_by = $3, opens_at = $4, closes_at = $5
				WHERE checkin_id = $1`, id, code, c.user.InstructorID, now, closesAt)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM checkin_attempt WHERE checkin_id = $1`, id); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}

		params, err := jsonText(map[string]any{"course_code": course.CourseCode, "title": course.Title, "closes_at": closesAt})
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO notification (login, kind, params)
			SELECT a.login, 'checkin', $2::jsonb
			FROM enrollment e JOIN user_account a ON a.student_id = e.student_id
			WHERE e.course_code = $1 AND e.status = 'Confirmed'
			ORDER BY e.enrollment_id`, course.CourseCode, params)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.loadCheckinView(ctx, s.db, course)
}

// closeCheckin closes today's check-in now. With {"mark_absent": true} every
// Confirmed student who has no mark for today is marked absent, which can bring
// attendance notifications. Closing a check-in that has already closed is fine:
// the instructor may still mark the rest absent after the time ran out.
func (s *Server) closeCheckin(c *call) (any, error) {
	ctx := c.ctx()
	course, err := requireOwnCourse(ctx, s.db, c.user, c.r.PathValue("code"))
	if err != nil {
		return nil, err
	}
	var in struct {
		MarkAbsent bool `json:"mark_absent"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	now, today := s.now(), s.today()
	markedAbsent := 0
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE checkin_session SET closes_at = GREATEST(opens_at, LEAST(closes_at, $3))
			WHERE course_code = $1 AND class_date = $2::date`, course.CourseCode, today, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return notFound(fmt.Sprintf("There is no check-in today for %s.", course.CourseCode))
		}
		if !in.MarkAbsent {
			return nil
		}
		// The students' rows are locked, in the order of their ids, so a mark the
		// instructor makes at the same moment waits and the counts before stay true.
		type before struct {
			EnrollmentID int
			Absent       int
		}
		students, err := queryAll[before](ctx, tx, `
			SELECT e.enrollment_id,
			       (SELECT COUNT(*)::int FROM attendance a WHERE a.enrollment_id = e.enrollment_id AND NOT a.present) AS absent
			FROM enrollment e
			WHERE e.course_code = $1 AND e.status = 'Confirmed'
			ORDER BY e.enrollment_id
			FOR UPDATE OF e`, course.CourseCode)
		if err != nil {
			return err
		}
		marked, err := queryList[int](ctx, tx, `
			INSERT INTO attendance (enrollment_id, class_date, present)
			SELECT e.enrollment_id, $2::date, FALSE FROM enrollment e
			WHERE e.course_code = $1 AND e.status = 'Confirmed'
			ORDER BY e.enrollment_id
			ON CONFLICT (enrollment_id, class_date) DO NOTHING
			RETURNING enrollment_id`, course.CourseCode, today)
		if err != nil {
			return err
		}
		markedAbsent = len(marked)
		for _, student := range students {
			if slices.Contains(marked, student.EnrollmentID) {
				if err := noteAttendanceChange(ctx, tx, student.EnrollmentID, student.Absent); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	view, err := s.loadCheckinView(ctx, s.db, course)
	if err != nil {
		return nil, err
	}
	return struct {
		CheckinView
		MarkedAbsent int `json:"marked_absent"`
	}{view, markedAbsent}, nil
}

// getOpenCheckins lists the check-ins a student can use right now: today's open
// ones of the courses the student is Confirmed in.
func (s *Server) getOpenCheckins(c *call) (any, error) {
	now := s.now()
	checkins, err := queryAll[OpenCheckin](c.ctx(), s.db, `
		SELECT cs.course_code, co.title, cs.closes_at,
		       COALESCE(a.present, FALSE) AS checked_in,
		       GREATEST(0, $4::int - COALESCE(ca.wrong, 0)) AS tries_left
		FROM checkin_session cs
		JOIN course co ON co.course_code = cs.course_code
		JOIN enrollment e ON e.course_code = cs.course_code AND e.student_id = $1 AND e.status = 'Confirmed'
		LEFT JOIN attendance a ON a.enrollment_id = e.enrollment_id AND a.class_date = cs.class_date
		LEFT JOIN checkin_attempt ca ON ca.checkin_id = cs.checkin_id AND ca.student_id = e.student_id
		WHERE cs.class_date = $2::date AND cs.opens_at <= $3 AND cs.closes_at > $3
		ORDER BY cs.closes_at, cs.course_code`, *c.user.StudentID, s.today(), now, checkinTries)
	if err != nil {
		return nil, err
	}
	for i := range checkins {
		checkins[i].SecondsLeft = secondsUntil(now, checkins[i].ClosesAt)
	}
	return checkins, nil
}

// submitCheckin marks the student present for today with the code of an open
// check-in. Checking in twice is fine: the answer says so. The refusals, in order:
// not a Confirmed course of the student, no check-in today, a closed one, no tries
// left, a wrong code. A wrong code is counted and saved before it is refused, so
// after checkinTries wrong codes the window is over for that student.
func (s *Server) submitCheckin(c *call) (any, error) {
	var in struct {
		CourseCode string `json:"course_code"`
		Code       string `json:"code"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	courseCode := strings.ToUpper(strings.TrimSpace(in.CourseCode))
	code := strings.TrimSpace(in.Code)
	if courseCode == "" {
		return nil, badRequest("Please choose a course.")
	}
	if !checkinCodePattern.MatchString(code) {
		return nil, badRequest("Enter the 4-digit code.")
	}

	ctx := c.ctx()
	now, today := s.now(), s.today()
	studentID := *c.user.StudentID
	already := false
	var refusal error // a wrong code must be saved, so its refusal comes after the commit
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		// The row lock makes the tries of one student wait for each other, so
		// sending many codes at once cannot get past the limit.
		var enrollmentID int
		err := tx.QueryRow(ctx, `
			SELECT enrollment_id FROM enrollment
			WHERE student_id = $1 AND course_code = $2 AND status = 'Confirmed' FOR UPDATE`,
			studentID, courseCode).Scan(&enrollmentID)
		if errors.Is(err, pgx.ErrNoRows) {
			return denied(fmt.Sprintf("You are not enrolled in %s, so you cannot check in.", courseCode))
		}
		if err != nil {
			return err
		}

		var checkinID int
		var rightCode string
		var closesAt time.Time
		err = tx.QueryRow(ctx, `
			SELECT checkin_id, code, closes_at FROM checkin_session
			WHERE course_code = $1 AND class_date = $2::date`, courseCode, today).Scan(&checkinID, &rightCode, &closesAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return conflict(fmt.Sprintf("There is no open check-in for %s right now.", courseCode))
		}
		if err != nil {
			return err
		}

		var present bool
		err = tx.QueryRow(ctx, `SELECT present FROM attendance WHERE enrollment_id = $1 AND class_date = $2::date`,
			enrollmentID, today).Scan(&present)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if present {
			already = true
			return nil
		}
		if !now.Before(closesAt) {
			return conflict(fmt.Sprintf("The check-in for %s is already closed.", courseCode))
		}

		var wrong int
		err = tx.QueryRow(ctx, `SELECT wrong FROM checkin_attempt WHERE checkin_id = $1 AND student_id = $2`,
			checkinID, studentID).Scan(&wrong)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if wrong >= checkinTries {
			return noTriesLeft()
		}
		if subtle.ConstantTimeCompare([]byte(code), []byte(rightCode)) != 1 {
			wrong++
			_, err = tx.Exec(ctx, `
				INSERT INTO checkin_attempt (checkin_id, student_id, wrong) VALUES ($1, $2, 1)
				ON CONFLICT (checkin_id, student_id) DO UPDATE SET wrong = checkin_attempt.wrong + 1`,
				checkinID, studentID)
			if err != nil {
				return err
			}
			if wrong >= checkinTries {
				refusal = noTriesLeft()
			} else {
				refusal = badRequest(fmt.Sprintf("Wrong code. Tries left: %d.", checkinTries-wrong))
			}
			return nil
		}

		_, err = tx.Exec(ctx, `
			INSERT INTO attendance (enrollment_id, class_date, present) VALUES ($1, $2::date, TRUE)
			ON CONFLICT (enrollment_id, class_date) DO UPDATE SET present = TRUE`, enrollmentID, today)
		return err
	})
	if err != nil {
		return nil, err
	}
	if refusal != nil {
		return nil, refusal
	}
	return map[string]any{"ok": true, "already_checked_in": already, "course_code": courseCode, "class_date": today}, nil
}

func noTriesLeft() error {
	return denied(fmt.Sprintf("You typed a wrong code %d times, so there are no more tries. Ask your instructor to mark you.", checkinTries))
}
