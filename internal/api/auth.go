package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"projectums/internal/db"
)

const (
	sessionCookie = "ums_session"
	sessionLife   = 12 * time.Hour
)

// endedMessages say why a browser was signed out. The first four are the reasons
// of ended_session: the server ended the session (endSessions). "expired" is a
// token the server does not know: the session ran out, or the server started
// again with fresh data.
var endedMessages = map[string]string{
	"replaced": "You were signed out: this account was opened on another device.",
	"password": "You were signed out: the registrar's office changed the password of this account.",
	"renamed":  "You were signed out: your login was changed. Log in with your new e-mail.",
	"deleted":  "You were signed out: this account was deleted.",
	"expired":  "Your session has ended. Please log in again.",
}

// studentIDPattern is the format YYB######: admission year, B for Bachelor, six digits.
var studentIDPattern = regexp.MustCompile(`^\d{2}B\d{6}$`)

// userColumns reads who is behind an account. The name comes from the linked student
// or instructor; the registrar's office has one shared name.
const userColumns = `
	SELECT a.login, a.role, a.student_id, a.instructor_id,
	       COALESCE(st.full_name, i.full_name, 'Registrar Staff') AS name
	FROM user_account a
	LEFT JOIN student st ON st.student_id = a.student_id
	LEFT JOIN instructor i ON i.instructor_id = a.instructor_id`

// finish fills the fields the page needs. RefID is what js/views use as user.ref_id.
func (s *Server) finish(user *User) *User {
	switch {
	case user.StudentID != nil:
		user.RefID = *user.StudentID
	case user.InstructorID != nil:
		user.RefID = *user.InstructorID
	}
	user.Demo = s.opts.Demo
	return user
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// currentUser finds who sent the request; nil means nobody is signed in. When the
// browser brings a token that no longer signs in, ended says why (endedMessages).
func (s *Server) currentUser(r *http.Request) (user *User, ended string, err error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || cookie.Value == "" {
		return nil, "", nil
	}
	hash := tokenHash(cookie.Value)
	found, err := queryOne[User](r.Context(), s.db, userColumns+`
		JOIN session ses ON ses.login = a.login
		WHERE ses.token_hash = $1 AND ses.expires_at > now()`, hash)
	if err == nil {
		return s.finish(&found), "", nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, "", err
	}
	err = s.db.QueryRow(r.Context(), `SELECT reason FROM ended_session WHERE token_hash = $1 AND expires_at > now()`,
		hash).Scan(&ended)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "expired", nil
	}
	if err != nil {
		return nil, "", err
	}
	return nil, ended, nil
}

// signedOut answers a browser whose session is over: the browser forgets the
// token, and the page shows why on the login page.
func (c *call) signedOut() error {
	http.SetCookie(c.w, endedCookie())
	return &ApiError{Status: http.StatusUnauthorized, Message: endedMessages[c.ended], Extra: map[string]any{"ended": c.ended}}
}

// endedCookie makes the browser delete the session cookie.
func endedCookie() *http.Cookie {
	return &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode}
}

// startSession signs a browser in: it gets a random token in a cookie that scripts
// cannot read, and the database keeps only the token's hash.
//
// One account has one session (session.login is UNIQUE). If the account is open
// on another device, that session ends there, and replaced is true. The session
// this browser had before, of any account, ends too: a browser holds one cookie.
func (s *Server) startSession(c *call, login string) (replaced bool, err error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return false, err
	}
	token := hex.EncodeToString(random)
	ctx := c.ctx()
	// First, each in its own short statement: the session this browser had, and the
	// rows that ran out. In the transaction below they could lock rows of other
	// accounts, and two logins at the same moment could then wait for each other.
	if cookie, err := c.r.Cookie(sessionCookie); err == nil {
		if _, err := s.db.Exec(ctx, `DELETE FROM session WHERE token_hash = $1`, tokenHash(cookie.Value)); err != nil {
			return false, err
		}
	}
	for _, table := range []string{"session", "ended_session"} {
		if _, err := s.db.Exec(ctx, `DELETE FROM `+table+` WHERE expires_at < now()`); err != nil {
			return false, err
		}
	}
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		ended, err := endSessions(ctx, tx, login, "replaced")
		if err != nil {
			return err
		}
		replaced = ended > 0
		_, err = tx.Exec(ctx, `INSERT INTO session (token_hash, login, expires_at) VALUES ($1, $2, $3)`,
			tokenHash(token), login, time.Now().Add(sessionLife))
		return err
	})
	if err != nil {
		return false, err
	}
	http.SetCookie(c.w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, MaxAge: int(sessionLife.Seconds())})
	return replaced, nil
}

// endSessions signs an account out. Its session ends, and the browser that still
// has the token learns the reason (endedMessages) on its next request. It returns
// how many sessions ended. The account row is locked first: two logins to one
// account at the same moment take turns, so only one of them stays signed in.
func endSessions(ctx context.Context, tx pgx.Tx, login, reason string) (int64, error) {
	if _, err := tx.Exec(ctx, `SELECT 1 FROM user_account WHERE login = $1 FOR UPDATE`, login); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		WITH ended AS (DELETE FROM session WHERE login = $1 RETURNING token_hash, expires_at)
		INSERT INTO ended_session (token_hash, reason, expires_at)
		SELECT token_hash, $2, expires_at FROM ended WHERE expires_at > now()
		ON CONFLICT (token_hash) DO NOTHING`, login, reason)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// endSessionsOf signs out the account of a student or an instructor before the
// record goes; the account goes with it (ON DELETE CASCADE).
func endSessionsOf(ctx context.Context, tx pgx.Tx, column string, id any) error {
	rows, err := tx.Query(ctx, `SELECT login FROM user_account WHERE `+column+` = $1`, id)
	if err != nil {
		return err
	}
	logins, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	for _, login := range logins {
		if _, err := endSessions(ctx, tx, login, "deleted"); err != nil {
			return err
		}
	}
	return nil
}

// dummyHash makes a wrong login take as long as a wrong password, so answers do
// not show which logins exist.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("not-a-real-password"), bcrypt.DefaultCost)

func (s *Server) login(c *call) (any, error) {
	var in struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	typedLogin := strings.TrimSpace(in.Login)
	if typedLogin == "" || in.Password == "" {
		return nil, badRequest("Please enter both login and password.")
	}
	if !strings.Contains(typedLogin, "@") && !studentIDPattern.MatchString(strings.ToUpper(typedLogin)) {
		return nil, badRequest("Invalid student ID format. It must look like 25B000101.")
	}

	var hash string
	err := s.db.QueryRow(c.ctx(), `SELECT password_hash FROM user_account WHERE lower(login) = lower($1)`, typedLogin).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		bcrypt.CompareHashAndPassword(dummyHash, []byte(in.Password))
		return nil, wrongLogin()
	}
	if err != nil {
		return nil, err
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(in.Password)) != nil {
		return nil, wrongLogin()
	}

	user, err := queryOne[User](c.ctx(), s.db, userColumns+` WHERE lower(a.login) = lower($1)`, typedLogin)
	if err != nil {
		return nil, err
	}
	replaced, err := s.startSession(c, user.Login)
	if err != nil {
		return nil, err
	}
	return signedIn{User: s.finish(&user), Replaced: replaced}, nil
}

// signedIn is the answer to a login. Replaced says that the account was open on
// another device, and that session has just ended.
type signedIn struct {
	*User
	Replaced bool `json:"replaced,omitempty"`
}

func wrongLogin() error {
	return &ApiError{Status: http.StatusUnauthorized, Message: "Wrong login or password."}
}

func (s *Server) logout(c *call) (any, error) {
	if cookie, err := c.r.Cookie(sessionCookie); err == nil {
		if _, err := s.db.Exec(c.ctx(), `DELETE FROM session WHERE token_hash = $1`, tokenHash(cookie.Value)); err != nil {
			return nil, err
		}
	}
	http.SetCookie(c.w, endedCookie())
	return done, nil
}

// me answers who is signed in, so a reloaded page can stay signed in. A browser
// whose session is over learns why.
func (s *Server) me(c *call) (any, error) {
	if c.user == nil && c.ended != "" {
		return nil, c.signedOut()
	}
	return c.user, nil
}

// demoAccounts lists the accounts for the login page. Only in demo mode.
func (s *Server) demoAccounts(c *call) (any, error) {
	if !s.opts.Demo {
		return []User{}, nil
	}
	accounts, err := queryAll[User](c.ctx(), s.db, userColumns+`
		WHERE a.is_demo
		ORDER BY CASE a.role WHEN 'student' THEN 1 WHEN 'instructor' THEN 2 ELSE 3 END, a.login`)
	if err != nil {
		return nil, err
	}
	for i := range accounts {
		accounts[i].Password = db.DemoPassword
	}
	return accounts, nil
}

// resetDemoData puts the starting data back. Everybody shares the data now, so
// only the registrar's office may do it.
func (s *Server) resetDemoData(c *call) (any, error) {
	if !s.opts.Demo {
		return nil, denied("Resetting the data is switched off on this server.")
	}
	s.resetMu.Lock()
	defer s.resetMu.Unlock()
	if err := db.Reset(c.ctx(), s.db, s.opts.PasswordCost); err != nil {
		return nil, err
	}
	defer s.forgetNames() // the translations were loaded again too
	if s.opts.AfterReset != nil {
		if err := s.opts.AfterReset(c.ctx()); err != nil {
			return nil, err
		}
	}
	// db.Reset keeps the sessions, so everybody stays signed in, the person who pressed the button too.
	return done, nil
}

// requireRole checks the role of the signed-in user.
func requireRole(user *User, allowedRoles ...string) error {
	if user == nil {
		return &ApiError{Status: http.StatusUnauthorized, Message: "Please log in first."}
	}
	for _, role := range allowedRoles {
		if user.Role == role {
			return nil
		}
	}
	return denied("Access denied: your role cannot do this.")
}

// requireOwnStudentData lets a student see only their own data.
func requireOwnStudentData(user *User, studentID string) error {
	if err := requireRole(user, "student", "registrar"); err != nil {
		return err
	}
	if user.Role == "student" && (user.StudentID == nil || *user.StudentID != studentID) {
		return denied("Access denied: students can see only their own data.")
	}
	return nil
}

// requireOwnCourse lets an instructor work only with their own courses.
func requireOwnCourse(ctx context.Context, q querier, user *User, courseCode string) (Course, error) {
	if err := requireRole(user, "instructor"); err != nil {
		return Course{}, err
	}
	course, err := findCourse(ctx, q, courseCode)
	if err != nil {
		return Course{}, err
	}
	if course.InstructorID == nil || user.InstructorID == nil || *course.InstructorID != *user.InstructorID {
		return Course{}, denied("Access denied: this is not one of your courses.")
	}
	return course, nil
}

// requireOwnRosterEnrollment finds an enrollment an instructor may grade or mark.
func requireOwnRosterEnrollment(ctx context.Context, q querier, user *User, enrollmentID int) (Enrollment, error) {
	enrollment, err := findEnrollment(ctx, q, enrollmentID)
	if err != nil {
		return Enrollment{}, err
	}
	if _, err := requireOwnCourse(ctx, q, user, enrollment.CourseCode); err != nil {
		return Enrollment{}, err
	}
	if enrollment.Status != "Confirmed" && enrollment.Status != "Completed" {
		return Enrollment{}, conflict("This student is no longer enrolled in the course.")
	}
	return enrollment, nil
}
