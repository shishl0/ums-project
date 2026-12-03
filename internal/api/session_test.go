package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"projectums/internal/db"
)

// One account, one session: a login on a second device ends the session on the
// first, and the first device is told why.

// loginAnswer is what /api/login answers, with the flag that another device was
// signed out.
type loginAnswer struct {
	Login    string `json:"login"`
	Replaced bool   `json:"replaced"`
}

func (c *client) loginAnswer(login string) loginAnswer {
	c.t.Helper()
	return decode[loginAnswer](c.post("/api/login", map[string]any{"login": login, "password": db.DemoPassword}).ok())
}

func TestNewLoginEndsTheSessionOnTheOtherDevice(t *testing.T) {
	s := newSite(t)
	phone, laptop := s.browser(), s.browser()
	if answer := phone.loginAnswer(studentOne); answer.Replaced {
		t.Error("the first login says that it signed another device out")
	}
	phone.get("/api/students/" + studentOne + "/records").ok()

	if answer := laptop.loginAnswer(studentOne); !answer.Replaced || answer.Login != studentOne {
		t.Errorf("the second login must say that the phone was signed out: %+v", answer)
	}

	// The phone's next request is refused with the reason, and the phone forgets the token.
	refused := phone.get("/api/students/" + studentOne + "/records").rejected("opened on another device")
	if refused.status != http.StatusUnauthorized {
		t.Errorf("status = %d", refused.status)
	}
	if ended := decode[map[string]any](refused)["ended"]; ended != "replaced" {
		t.Errorf("ended = %v", ended)
	}
	if body := strings.TrimSpace(string(phone.get("/api/me").ok().body)); body != "null" {
		t.Errorf("the phone must have forgotten the token: /api/me = %s", body)
	}

	if me := decode[User](laptop.get("/api/me").ok()); me.Login != studentOne {
		t.Errorf("the laptop is signed in as %q", me.Login)
	}
	if n := s.number(`SELECT COUNT(*) FROM session WHERE login = $1`, studentOne); n != 1 {
		t.Errorf("%d sessions for one account", n)
	}
}

// A page that is reloaded asks /api/me first: it learns the reason there too.
func TestMeTellsWhyTheSessionEnded(t *testing.T) {
	s := newSite(t)
	phone := s.as(registrar)
	s.as(registrar)
	refused := phone.get("/api/me").rejected("opened on another device")
	if refused.status != http.StatusUnauthorized {
		t.Errorf("status = %d", refused.status)
	}
	phone.get("/api/complaints").rejected("Please log in first.")

	// A token the server does not know (the server started again with fresh data).
	stale := s.browser()
	stale.login(studentTwo)
	s.sql(`DELETE FROM session WHERE login = $1`, studentTwo)
	stale.get("/api/me").rejected("Your session has ended. Please log in again.")
}

func TestTheDatabaseKeepsOneSessionPerAccount(t *testing.T) {
	s := newSite(t)
	for range 3 {
		s.as(instructorA)
	}
	if n := s.number(`SELECT COUNT(*) FROM session WHERE login = $1`, instructorA); n != 1 {
		t.Errorf("%d sessions after three logins", n)
	}
	if n := s.number(`SELECT COUNT(*) FROM ended_session WHERE reason = 'replaced'`); n != 2 {
		t.Errorf("%d ended sessions remember their reason, want 2", n)
	}
	// Even a bug in the Go code could not add a second one: login is UNIQUE.
	_, err := s.pool.Exec(context.Background(),
		`INSERT INTO session (token_hash, login, expires_at) VALUES (repeat('a', 64), $1, now() + interval '1 hour')`, instructorA)
	var problem *pgconn.PgError
	if !errors.As(err, &problem) || problem.Code != "23505" {
		t.Errorf("a second session was not refused by the database: %v", err)
	}
}

// Ten people press "Log in" for one account at the same moment: all logins work,
// one after another, and exactly one browser stays signed in.
func TestLoginsAtTheSameMomentLeaveOneSession(t *testing.T) {
	s := newSite(t)
	browsers := make([]*client, 10)
	for i := range browsers {
		browsers[i] = s.browser()
	}
	var wait sync.WaitGroup
	statuses := make([]int, len(browsers))
	for i := range browsers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			statuses[i] = browsers[i].post("/api/login", map[string]any{"login": registrar, "password": db.DemoPassword}).status
		}()
	}
	wait.Wait()
	for i, status := range statuses {
		if status != http.StatusOK {
			t.Errorf("login %d: status %d", i, status)
		}
	}
	signedIn := 0
	for _, browser := range browsers {
		if browser.get("/api/complaints").status == http.StatusOK {
			signedIn++
		}
	}
	if signedIn != 1 {
		t.Errorf("%d browsers are signed in to one account", signedIn)
	}
	if n := s.number(`SELECT COUNT(*) FROM session WHERE login = $1`, registrar); n != 1 {
		t.Errorf("%d sessions for one account", n)
	}
}

// A browser holds one cookie. Logging in again in the same browser is not another
// device, and a login to another account ends the session of the first.
func TestLoginInTheSameBrowserIsNotAnotherDevice(t *testing.T) {
	s := newSite(t)
	browser := s.browser()
	browser.loginAnswer(studentOne)
	if answer := browser.loginAnswer(studentOne); answer.Replaced {
		t.Error("logging in again in the same browser signed out \"another device\"")
	}
	if answer := browser.loginAnswer(studentTwo); answer.Replaced {
		t.Error("switching accounts in one browser signed out \"another device\"")
	}
	if n := s.number(`SELECT COUNT(*) FROM session WHERE login = $1`, studentOne); n != 0 {
		t.Errorf("the first account keeps %d sessions after the browser switched to another", n)
	}
	if n := s.number(`SELECT COUNT(*) FROM ended_session`); n != 0 {
		t.Errorf("%d sessions were recorded as ended by another device", n)
	}
	if answer := s.browser().loginAnswer(studentOne); answer.Replaced {
		t.Error("studentOne was not signed in anywhere, yet the login signed someone out")
	}
}

// The registrar's office ends sessions too: a new password, a new login (the
// e-mail of an instructor), a deleted account. Each browser learns why.
func TestSignedOutAccountsLearnTheReason(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)

	student := s.as(studentOne)
	office.put("/api/admin/accounts/"+studentOne+"/password", map[string]any{"password": "a-long-new-password"}).ok()
	student.get("/api/me").rejected("changed the password of this account")

	teacher := s.as(instructorA)
	office.put("/api/admin/instructors/1", map[string]any{"full_name": "Test Instructor A",
		"email": "instr.a.new@example.com", "department": "Computer Science"}).ok()
	teacher.get("/api/instructors/1/courses").rejected("your login was changed")

	office.post("/api/admin/students", map[string]any{"student_id": "25B000998", "full_name": "Leaving Student",
		"email": "leaving@example.com", "password": "a-long-password"}).ok()
	leaving := s.browser()
	leaving.post("/api/login", map[string]any{"login": "25B000998", "password": "a-long-password"}).ok()
	office.delete("/api/admin/accounts/25B000998").ok()
	leaving.get("/api/me").rejected("this account was deleted")

	office.post("/api/admin/students", map[string]any{"student_id": "25B000997", "full_name": "Removed Student",
		"email": "removed@example.com", "password": "a-long-password"}).ok()
	removed := s.browser()
	removed.post("/api/login", map[string]any{"login": "25B000997", "password": "a-long-password"}).ok()
	office.delete("/api/admin/students/25B000997").ok()
	removed.get("/api/me").rejected("this account was deleted")

	// The office changing its own password stays signed in.
	office.put("/api/admin/accounts/"+registrar+"/password", map[string]any{"password": "another-long-password"}).ok()
	office.get("/api/complaints").ok()
}

// Pressing "Reset demo data" keeps the reasons: a device that was signed out
// before the reset is still told why.
func TestResetKeepsTheReasonOfEndedSessions(t *testing.T) {
	s := newSite(t)
	phone := s.as(studentOne)
	s.as(studentOne)
	s.as(registrar).post("/api/reset", nil).ok()
	phone.get("/api/me").rejected("opened on another device")
}

// An ended session is remembered only until it would have expired; a later login
// clears it away.
func TestEndedSessionsAreClearedWhenTheyExpire(t *testing.T) {
	s := newSite(t)
	phone := s.as(studentOne)
	s.as(studentOne)
	s.sql(`UPDATE ended_session SET expires_at = now() - interval '1 minute'`)
	s.as(studentTwo)
	if n := s.number(`SELECT COUNT(*) FROM ended_session`); n != 0 {
		t.Errorf("%d expired rows stay in ended_session", n)
	}
	phone.get("/api/me").rejected("Your session has ended.")
}

// The reasons come in the language of the page, like every other message.
func TestSignOutReasonsAreTranslated(t *testing.T) {
	for reason, message := range endedMessages {
		for _, lang := range []string{"ru", "kk"} {
			if translate(lang, message) == message {
				t.Errorf("%s: the reason %q has no translation", lang, reason)
			}
		}
	}
}
