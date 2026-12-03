package api

import (
	"context"
	"strings"
	"testing"
)

// Tests for the notifications of week 13: a retake, an attendance warning and a
// reply to a complaint each leave exactly one notification, at the right moment,
// and each person sees and marks only their own. The checkin notifications are
// tested in checkin_test.go.

type notificationList struct {
	Items  []Notification `json:"items"`
	Unread int            `json:"unread"`
}

func notificationsOf(c *client) notificationList {
	c.t.Helper()
	return decode[notificationList](c.get("/api/notifications").ok())
}

// ofKind keeps the notifications of one kind, newest first.
func ofKind(list notificationList, kind string) []Notification {
	found := []Notification{}
	for _, item := range list.Items {
		if item.Kind == kind {
			found = append(found, item)
		}
	}
	return found
}

func kindsOf(list notificationList) string {
	kinds := []string{}
	for _, item := range list.Items {
		kinds = append(kinds, item.Kind)
	}
	return strings.Join(kinds, ",")
}

// ---------- Retake ----------

func TestRetakeNotificationBelowThePassingScore(t *testing.T) {
	s := newSite(t)
	teacher := s.as(instructorA)
	// Student One: 50 points, a D, passed. Student Two: 49 points, an F.
	teacher.put("/api/enrollments/1/grade", map[string]any{"attestation1": 20, "attestation2": 15, "final_exam": 15}).ok()
	teacher.put("/api/enrollments/2/grade", map[string]any{"attestation1": 20, "attestation2": 15, "final_exam": 14}).ok()
	teacher.post("/api/courses/CS101/publish-grades", nil).ok()

	two := notificationsOf(s.as(studentTwo))
	if len(two.Items) != 1 || two.Unread != 1 {
		t.Fatalf("%+v", two)
	}
	retake := two.Items[0]
	if retake.Kind != "retake" || retake.Params["course_code"] != "CS101" || retake.Params["title"] != "Intro to Programming" ||
		retake.ReadAt != nil {
		t.Errorf("%+v", retake)
	}
	if one := notificationsOf(s.as(studentOne)); len(one.Items) != 0 {
		t.Errorf("50 passes, so there is nothing to retake: %+v", one.Items)
	}

	// Publishing again finds nothing new to publish, so nobody is told twice.
	teacher.post("/api/courses/CS101/publish-grades", nil).ok()
	if n := s.number(`SELECT COUNT(*) FROM notification WHERE kind = 'retake'`); n != 1 {
		t.Errorf("%d retake notifications", n)
	}
}

func TestRetakeNotificationNeedsAPublishedGrade(t *testing.T) {
	s := newSite(t)
	// 29 points for the two attestations: not admitted to the final, an F at once.
	s.as(instructorA).put("/api/enrollments/2/grade", map[string]any{"attestation1": 15, "attestation2": 14}).ok()
	// The student is warned at once, but the retake notice itself waits for the publishing.
	if n := s.number(`SELECT COUNT(*) FROM notification WHERE NOT params ? 'warning'`); n != 0 {
		t.Errorf("a saved grade is not final yet: %d notifications", n)
	}
	if n := s.number(`SELECT COUNT(*) FROM notification WHERE params->>'warning' = 'not_admitted'`); n != 1 {
		t.Errorf("the warning before the publishing: %d", n)
	}
	// A student without an account cannot be told, and publishing still works.
	s.sql(`DELETE FROM user_account WHERE login = $1`, studentTwo)
	result := decode[map[string]int](s.as(instructorA).post("/api/courses/CS101/publish-grades", nil).ok())
	if result["published"] != 2 {
		t.Errorf("%v", result)
	}
	if n := s.number(`SELECT COUNT(*) FROM notification`); n != 0 {
		t.Errorf("%d notifications", n)
	}
}

// ---------- Attendance ----------

func TestAttendanceNotificationWhenTheStatusGetsWorse(t *testing.T) {
	s := newSite(t)
	teacher := s.as(instructorA)
	two := s.as(studentTwo)
	// CS101 meets 1.5 hours a week, so the limit is 6 hours. Student Two has
	// missed one class (1.5 hours) in the demo data: within the limit.
	mark := func(date string, present bool) {
		t.Helper()
		teacher.put("/api/enrollments/2/attendance", map[string]any{"class_date": date, "present": present}).ok()
	}
	warnings := func() []Notification {
		t.Helper()
		return ofKind(notificationsOf(two), "attendance")
	}

	mark("2026-09-21", true)
	mark("2026-09-28", false) // 3 of 6 hours: half of the limit
	got := warnings()
	if len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	if p := got[0].Params; p["course_code"] != "CS101" || p["title"] != "Intro to Programming" || p["status"] != "warning" ||
		p["absent_hours"] != 3.0 || p["limit_hours"] != 6.0 {
		t.Errorf("%+v", p)
	}

	mark("2026-10-05", false) // 4.5 hours: still half used
	mark("2026-10-05", false) // the same mark again
	mark("2026-10-12", false) // 6 hours: the limit itself is not over it
	if got := warnings(); len(got) != 1 {
		t.Fatalf("the same status must not be told twice: %+v", got)
	}

	mark("2026-10-19", false) // 7.5 hours: over the limit
	got = warnings()
	if len(got) != 2 || got[0].Params["status"] != "over" || got[0].Params["absent_hours"] != 7.5 {
		t.Fatalf("%+v", got)
	}

	mark("2026-10-19", true)  // corrected: back to half used, which is better
	mark("2026-10-19", false) // and over again, which the student already knows
	if got := warnings(); len(got) != 2 {
		t.Errorf("going back and forth must not repeat it: %+v", got)
	}
	if others := notificationsOf(s.as(studentOne)); len(others.Items) != 0 {
		t.Errorf("Student One was not marked: %+v", others.Items)
	}
}

func TestNoAttendanceNotificationForAFinishedCourse(t *testing.T) {
	s := newSite(t)
	teacher := s.as(instructorA)
	// Enrollment 12 is Student Four's CS110 of last term, Completed with an F.
	for _, date := range []string{"2026-09-11", "2026-09-18", "2026-09-25", "2026-10-02", "2026-10-09"} {
		teacher.put("/api/enrollments/12/attendance", map[string]any{"class_date": date, "present": false}).ok()
	}
	if n := s.number(`SELECT COUNT(*) FROM notification`); n != 0 {
		t.Errorf("a finished course has no limit to warn about: %d notifications", n)
	}
}

// ---------- Complaint ----------

func TestComplaintNotificationWhenTheOfficeAnswers(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	one := s.as(studentOne)
	answer := func(reply, status string) {
		t.Helper()
		office.put("/api/complaints/1", map[string]any{"reply": reply, "status": status}).ok()
	}
	count := func() int {
		t.Helper()
		return len(ofKind(notificationsOf(one), "complaint"))
	}

	answer("", "In progress") // no reply yet: nothing to tell
	office.put("/api/complaints/1", map[string]any{"reply": " ", "status": "Resolved"}).rejected("Write a reply")
	if n := count(); n != 0 {
		t.Fatalf("%d notifications before a reply", n)
	}

	answer("We are looking for a bigger room.", "In progress")
	list := notificationsOf(one)
	if len(list.Items) != 1 || list.Items[0].Kind != "complaint" || list.Items[0].Params["subject"] != "Classroom is too small" ||
		list.Items[0].Params["status"] != "In progress" {
		t.Fatalf("%+v", list.Items)
	}

	answer("We are looking for a bigger room.", "In progress") // saved again, nothing new
	if n := count(); n != 1 {
		t.Errorf("the same answer was told %d times", n)
	}
	answer("We are looking for a bigger room.", "Resolved") // a new status
	answer("Moved to room 214.", "Resolved")                // a new reply
	got := ofKind(notificationsOf(one), "complaint")
	if len(got) != 3 || got[0].Params["status"] != "Resolved" {
		t.Errorf("%+v", got)
	}
	if two := notificationsOf(s.as(studentTwo)); len(two.Items) != 0 {
		t.Errorf("the complaint is Student One's: %+v", two.Items)
	}
}

// ---------- Reading and marking ----------

func TestNotificationsAreNewestFirstAndAtMostFifty(t *testing.T) {
	s := newSite(t)
	s.sql(`INSERT INTO notification (login, kind, params, created_at)
	       SELECT $1, 'retake', jsonb_build_object('course_code', 'CS' || n), now() - n * interval '1 minute'
	       FROM generate_series(1, 55) n`, studentOne)
	list := notificationsOf(s.as(studentOne))
	if len(list.Items) != 50 || list.Unread != 55 {
		t.Fatalf("%d items, %d unread", len(list.Items), list.Unread)
	}
	if list.Items[0].Params["course_code"] != "CS1" || list.Items[49].Params["course_code"] != "CS50" {
		t.Errorf("newest first: %v ... %v", list.Items[0].Params, list.Items[49].Params)
	}
}

func TestMarkingNotificationsAsRead(t *testing.T) {
	s := newSite(t)
	s.sql(`INSERT INTO notification (login, kind, created_at) VALUES
	       ($1, 'retake', now() - interval '2 minutes'), ($1, 'checkin', now() - interval '1 minute'), ($2, 'retake', now())`,
		studentOne, studentTwo)
	one := s.as(studentOne)
	list := notificationsOf(one)
	if len(list.Items) != 2 || list.Unread != 2 || kindsOf(list) != "checkin,retake" {
		t.Fatalf("%+v", list)
	}

	newest := list.Items[0].ID
	answer := decode[map[string]any](one.post("/api/notifications/read", map[string]any{"id": newest}).ok())
	if answer["unread"] != 1.0 {
		t.Errorf("%v", answer)
	}
	list = notificationsOf(one)
	if list.Items[0].ReadAt == nil || list.Items[1].ReadAt != nil || list.Unread != 1 {
		t.Errorf("only the chosen one is read: %+v", list)
	}
	one.post("/api/notifications/read", map[string]any{"id": newest}).ok() // marking it again is fine

	// Another person's notification looks the same as one that does not exist.
	theirs := s.number(`SELECT notification_id FROM notification WHERE login = $1`, studentTwo)
	one.post("/api/notifications/read", map[string]any{"id": theirs}).rejected("not found")
	one.post("/api/notifications/read", map[string]any{"id": 999999}).rejected("not found")
	one.post("/api/notifications/read", map[string]any{"id": "all"}).rejected("could not be read")

	answer = decode[map[string]any](one.post("/api/notifications/read", nil).ok()) // no id: all of mine
	if answer["unread"] != 0.0 {
		t.Errorf("%v", answer)
	}
	if list := notificationsOf(one); list.Unread != 0 || list.Items[1].ReadAt == nil {
		t.Errorf("%+v", list)
	}
	if two := notificationsOf(s.as(studentTwo)); two.Unread != 1 || two.Items[0].ReadAt != nil {
		t.Errorf("Student Two's notification must stay unread: %+v", two)
	}
}

func TestEverybodySeesOnlyTheirOwnNotifications(t *testing.T) {
	s := newSite(t)
	s.sql(`INSERT INTO notification (login, kind, params) VALUES ($1, 'retake', '{"course_code": "CS101"}')`, studentOne)
	if list := notificationsOf(s.as(studentOne)); len(list.Items) != 1 {
		t.Errorf("%+v", list)
	}
	for _, login := range []string{studentTwo, instructorA, registrar} {
		answer := s.as(login).get("/api/notifications").ok()
		if !strings.Contains(string(answer.body), `"items":[]`) || decode[notificationList](answer).Unread != 0 {
			t.Errorf("%s: %s", login, answer.body)
		}
	}
	s.browser().get("/api/notifications").rejected("log in")
	s.browser().post("/api/notifications/read", nil).rejected("log in")
}

func TestNotificationTableRules(t *testing.T) {
	s := newSite(t)
	for name, statement := range map[string]string{
		"unknown kind":      `INSERT INTO notification (login, kind) VALUES ('25B000101', 'spam')`,
		"params not object": `INSERT INTO notification (login, kind, params) VALUES ('25B000101', 'retake', '[1, 2]')`,
		"unknown login":     `INSERT INTO notification (login, kind) VALUES ('nobody', 'retake')`,
	} {
		if _, err := s.pool.Exec(context.Background(), statement); err == nil {
			t.Errorf("%s: the database accepted it", name)
		}
	}

	// The notifications go with the account, and follow it when the login is renamed.
	s.sql(`INSERT INTO notification (login, kind) VALUES ($1, 'retake'), ($2, 'checkin')`, studentThree, instructorA)
	office := s.as(registrar)
	office.delete("/api/admin/accounts/" + studentThree).ok()
	office.put("/api/admin/instructors/1", map[string]any{"full_name": "Test Instructor A",
		"email": "renamed.a@example.com", "department": "Computer Science"}).ok()
	if n := s.number(`SELECT COUNT(*) FROM notification WHERE login = $1`, studentThree); n != 0 {
		t.Errorf("%d notifications of a deleted account", n)
	}
	if n := s.number(`SELECT COUNT(*) FROM notification WHERE login = 'renamed.a@example.com'`); n != 1 {
		t.Errorf("the renamed login lost its notification: %d", n)
	}
}
