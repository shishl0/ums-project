package api

import (
	"context"
	"encoding/json"
	"time"
)

// Notifications are short messages the server leaves for one person: a course
// that can be retaken, an attendance warning, a reply to a complaint, an open
// check-in. They are made inside the transaction of the action that causes them,
// so an action that fails leaves no notification behind.
//
// Only the kind and its parts are stored. The page writes the text from them in
// the chosen language (notificationText in web/js/views/notifications.js), so one
// notification reads in English, Russian or Kazakh.

// notificationsShown is how many notifications the page gets: the newest ones.
const notificationsShown = 50

// Notification is one message for the signed-in person. ReadAt nil means unread.
type Notification struct {
	ID        int            `json:"id" db:"notification_id"`
	Kind      string         `json:"kind"`
	Params    map[string]any `json:"params"`
	CreatedAt time.Time      `json:"created_at"`
	ReadAt    *time.Time     `json:"read_at"`
}

// getNotifications returns the person's own notifications, newest first, and how
// many of all of them are unread.
func (s *Server) getNotifications(c *call) (any, error) {
	ctx := c.ctx()
	items, err := queryAll[Notification](ctx, s.db, `
		SELECT notification_id, kind, params, created_at, read_at
		FROM notification WHERE login = $1
		ORDER BY created_at DESC, notification_id DESC
		LIMIT $2`, c.user.Login, notificationsShown)
	if err != nil {
		return nil, err
	}
	// The course title was stored with the notification; the page shows it in its
	// own language like every other name.
	names := namesOf(ctx)
	for _, item := range items {
		if title, ok := item.Params["title"].(string); ok {
			item.Params["title"] = names.name(title)
		}
	}
	unread, err := unreadNotifications(ctx, s.db, c.user.Login)
	if err != nil {
		return nil, err
	}
	return map[string]any{"items": items, "unread": unread}, nil
}

func unreadNotifications(ctx context.Context, q querier, login string) (int, error) {
	var unread int
	err := q.QueryRow(ctx, `SELECT COUNT(*)::int FROM notification WHERE login = $1 AND read_at IS NULL`, login).Scan(&unread)
	return unread, err
}

// markNotificationsRead marks all the person's notifications as read, or only one
// with {"id": 7}. Nobody can mark, or find out about, another person's notification.
func (s *Server) markNotificationsRead(c *call) (any, error) {
	var in struct {
		ID *int `json:"id"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	ctx := c.ctx()
	if in.ID == nil || *in.ID == 0 {
		if _, err := s.db.Exec(ctx, `UPDATE notification SET read_at = now() WHERE login = $1 AND read_at IS NULL`,
			c.user.Login); err != nil {
			return nil, err
		}
	} else {
		tag, err := s.db.Exec(ctx, `
			UPDATE notification SET read_at = COALESCE(read_at, now())
			WHERE notification_id = $1 AND login = $2`, *in.ID, c.user.Login)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() == 0 {
			return nil, notFound("That notification was not found.")
		}
	}
	unread, err := unreadNotifications(ctx, s.db, c.user.Login)
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": true, "unread": unread}, nil
}

// jsonText turns the parts of a notification into JSON for a $n::jsonb parameter.
func jsonText(params map[string]any) (string, error) {
	data, err := json.Marshal(params)
	return string(data), err
}

// notifyStudent leaves a notification for a student's account, inside the caller's
// transaction. A student without an account gets none.
func notifyStudent(ctx context.Context, q querier, studentID, kind string, params map[string]any) error {
	data, err := jsonText(params)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO notification (login, kind, params)
		SELECT login, $2, $3::jsonb FROM user_account WHERE student_id = $1`, studentID, kind, data)
	return err
}

// attendanceLevel orders the attendance statuses from good to bad.
var attendanceLevel = map[string]int{"ok": 0, "warning": 1, "over": 2}

// noteAttendanceChange runs after a class of one enrollment was marked. When the
// status got worse (from within the limit to half of it used or over it, or from
// half used to over), the student gets an attendance notification. absentBefore
// is the number of missed classes before the mark.
//
// Each status is told once per enrollment: marking more classes while the status
// stays the same, or correcting a mark back and forth, does not repeat it. A retake
// is a new enrollment, so it is warned again.
func noteAttendanceChange(ctx context.Context, q querier, enrollmentID, absentBefore int) error {
	var studentID, courseCode, title, status, startTime, endTime string
	var attempt, absent int
	err := q.QueryRow(ctx, `
		SELECT e.student_id, e.course_code, co.title, e.status, e.attempt,
		       to_char(co.start_time, 'HH24:MI'), to_char(co.end_time, 'HH24:MI'),
		       (SELECT COUNT(*)::int FROM attendance a WHERE a.enrollment_id = e.enrollment_id AND NOT a.present)
		FROM enrollment e JOIN course co ON co.course_code = e.course_code
		WHERE e.enrollment_id = $1`, enrollmentID).Scan(&studentID, &courseCode, &title, &status, &attempt,
		&startTime, &endTime, &absent)
	if err != nil {
		return err
	}
	if status != "Confirmed" {
		return nil // a finished course has no limit to warn about
	}
	slot := Slot{StartTime: startTime, EndTime: endTime}
	before, after := attendanceOf(slot, absentBefore), attendanceOf(slot, absent)
	if attendanceLevel[after.Status] <= attendanceLevel[before.Status] {
		return nil
	}
	key, err := jsonText(map[string]any{"course_code": courseCode, "attempt": attempt, "status": after.Status})
	if err != nil {
		return err
	}
	params, err := jsonText(map[string]any{"course_code": courseCode, "title": title, "attempt": attempt,
		"status": after.Status, "absent_hours": after.AbsentHours, "limit_hours": after.LimitHours})
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO notification (login, kind, params)
		SELECT a.login, 'attendance', $2::jsonb FROM user_account a
		WHERE a.student_id = $1
		  AND NOT EXISTS (SELECT 1 FROM notification n
		                  WHERE n.login = a.login AND n.kind = 'attendance' AND n.params @> $3::jsonb)`,
		studentID, params, key)
	return err
}

// noteRetakeRisk runs after a running course's grade was saved. When the parts now
// bring a warning they did not bring before (retakeWarning), the student gets a
// retake notification with the warning in its parts, before any grade is
// published: how many points the 2nd attestation must bring, or that the course
// will be an F. A grade can be corrected either way, so any new warning counts,
// but each one is told once per enrollment.
func noteRetakeRisk(ctx context.Context, q querier, enrollment Enrollment, before, after GradeParts) error {
	was, _ := retakeWarning(before)
	warning, needed := retakeWarning(after)
	if warning == "" || warning == was {
		return nil
	}
	var title string
	if err := q.QueryRow(ctx, `SELECT title FROM course WHERE course_code = $1`, enrollment.CourseCode).Scan(&title); err != nil {
		return err
	}
	params := map[string]any{"course_code": enrollment.CourseCode, "title": title, "attempt": enrollment.Attempt, "warning": warning}
	switch warning {
	case warnRisk:
		params["points"], params["needed"] = *after.Attestation1, *needed
	case warnNotAdmitted:
		params["points"] = roundTo(*after.Attestation1+*after.Attestation2, 1)
	case warnFinal:
		params["points"] = *after.FinalExam
	}
	key, err := jsonText(map[string]any{"course_code": enrollment.CourseCode, "attempt": enrollment.Attempt, "warning": warning})
	if err != nil {
		return err
	}
	data, err := jsonText(params)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `
		INSERT INTO notification (login, kind, params)
		SELECT a.login, 'retake', $2::jsonb FROM user_account a
		WHERE a.student_id = $1
		  AND NOT EXISTS (SELECT 1 FROM notification n
		                  WHERE n.login = a.login AND n.kind = 'retake' AND n.params @> $3::jsonb)`,
		enrollment.StudentID, data, key)
	return err
}

// absencesOf counts the missed classes of an enrollment.
func absencesOf(ctx context.Context, q querier, enrollmentID int) (int, error) {
	var absent int
	err := q.QueryRow(ctx, `SELECT COUNT(*)::int FROM attendance WHERE enrollment_id = $1 AND NOT present`,
		enrollmentID).Scan(&absent)
	return absent, err
}
