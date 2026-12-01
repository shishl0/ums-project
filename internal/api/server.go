// Package api is the backend of the University Management System.
//
// The front-end used to keep all data and rules in the browser (js/api.js and
// js/store.js). They moved here: the browser now only draws pages and calls this
// JSON API, and every rule is checked on the server, where nobody can change it.
// Functions keep the names they had in api.js, so the two can be compared.
package api

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// almaty is the university's time zone; "today" always means today there.
var almaty = time.FixedZone("Almaty", 5*60*60)

// Options configure the server.
type Options struct {
	Web          fs.FS            // the front-end files
	Demo         bool             // show demo accounts on the login page, allow the reset button
	PasswordCost int              // bcrypt cost for the reset button
	Now          func() time.Time // the clock; tests set it

	AfterReset func(context.Context) error // runs after the reset button, to load WSP data again
}

// Server holds what every request needs.
type Server struct {
	db      *pgxpool.Pool
	opts    Options
	mux     *http.ServeMux
	static  map[string]*staticFile // the front-end files, read once at start
	resetMu sync.Mutex             // one reset at a time: a double click must not run two over each other
	names   names                  // the translation table in memory (names.go)
}

// New creates the server and its routes.
func New(pool *pgxpool.Pool, opts Options) *Server {
	s := &Server{db: pool, opts: opts, mux: http.NewServeMux()}
	if opts.Web != nil {
		static, err := readStaticFiles(opts.Web)
		if err != nil {
			panic(fmt.Sprintf("the front-end files cannot be read: %v", err))
		}
		s.static = static
	}
	s.routes()
	return s
}

// Handler is the router with the checks that run on every request. Answers are
// compressed last, after the other checks have set their headers.
func (s *Server) Handler() http.Handler {
	return gzipResponses(securityHeaders(sameOrigin(s.mux)))
}

func (s *Server) now() time.Time {
	if s.opts.Now != nil {
		return s.opts.Now().In(almaty)
	}
	return time.Now().In(almaty)
}

func (s *Server) today() string { return s.now().Format("2006-01-02") }

func (s *Server) routes() {
	const (
		student    = "student"
		instructor = "instructor"
		registrar  = "registrar"
	)

	s.api("POST /api/login", s.login)
	s.api("POST /api/logout", s.logout)
	s.api("GET /api/me", s.me)
	s.api("GET /api/demo-accounts", s.demoAccounts)
	s.api("POST /api/reset", s.resetDemoData, registrar)

	s.api("GET /api/courses", s.getCourses, student, instructor, registrar)
	s.api("GET /api/courses/{code}/preview", s.getEnrollmentPreview, student, registrar)
	s.api("POST /api/enrollments", s.enroll, student)
	s.api("GET /api/students/{id}/enrollments", s.getStudentEnrollments, student, registrar)
	s.api("GET /api/students/{id}/records", s.getStudentRecords, student, registrar)
	s.api("GET /api/students/{id}/transcript", s.getTranscript, student, registrar)
	s.api("GET /api/students/{id}/complaints", s.getStudentComplaints, student, registrar)
	s.api("POST /api/complaints", s.sendComplaint, student)

	s.api("GET /api/instructors/{id}/courses", s.getInstructorCourses, instructor)
	s.api("GET /api/courses/{code}/roster", s.getCourseRoster, instructor)
	s.api("GET /api/courses/{code}/class-dates", s.getClassDates, instructor)
	s.api("GET /api/courses/{code}/attendance", s.getAttendanceSheet, instructor)
	s.api("PUT /api/enrollments/{id}/attendance", s.setAttendance, instructor)
	s.api("PUT /api/enrollments/{id}/grade", s.setGrade, instructor)
	s.api("POST /api/courses/{code}/publish-grades", s.publishGrades, instructor)

	s.api("GET /api/enrollments", s.searchEnrollments, registrar)
	s.api("POST /api/enrollments/{id}/cancel", s.cancelEnrollment, registrar)
	s.api("GET /api/instructors", s.getInstructors, registrar)
	s.api("PUT /api/courses/{code}/time", s.changeCourseTime, registrar)
	s.api("PUT /api/courses/{code}/instructor", s.assignInstructor, registrar)
	s.api("PUT /api/courses/{code}/seats", s.changeCourseSeats, registrar)
	s.api("GET /api/complaints", s.getAllComplaints, registrar)
	s.api("PUT /api/complaints/{id}", s.answerComplaint, registrar)
	s.api("GET /api/reports/free-seats", s.getFreeSeatsReport, registrar)
	s.api("GET /api/registrar-log", s.getRegistrarLog, registrar)

	s.api("GET /api/news", s.getNews, student, instructor, registrar)
	s.api("POST /api/news", s.addNews, registrar)
	s.api("PUT /api/news/{id}", s.updateNews, registrar)
	s.api("DELETE /api/news/{id}", s.deleteNews, registrar)

	s.api("GET /api/search", s.search, student, instructor, registrar)
	s.api("GET /api/rooms/free", s.getFreeRooms, instructor, registrar)
	s.api("GET /api/rooms/day", s.getRoomDay, instructor, registrar)
	s.api("GET /api/instructors/{id}/schedule", s.getInstructorSchedule, instructor, registrar)
	s.api("GET /api/reports/attendance", s.getAttendanceReport, registrar)

	// Notifications of the signed-in person, and the check-in by the student.
	s.api("GET /api/notifications", s.getNotifications, student, instructor, registrar)
	s.api("POST /api/notifications/read", s.markNotificationsRead, student, instructor, registrar)
	s.api("GET /api/courses/{code}/checkin", s.getCheckin, instructor)
	s.api("POST /api/courses/{code}/checkin", s.openCheckin, instructor)
	s.api("POST /api/courses/{code}/checkin/close", s.closeCheckin, instructor)
	s.api("GET /api/checkins/open", s.getOpenCheckins, student)
	s.api("POST /api/checkins", s.submitCheckin, student)

	s.api("GET /api/admin/students", s.adminStudents, registrar)
	s.api("POST /api/admin/students", s.adminAddStudent, registrar)
	s.api("PUT /api/admin/students/{id}", s.adminEditStudent, registrar)
	s.api("DELETE /api/admin/students/{id}", s.adminDeleteStudent, registrar)
	s.api("GET /api/admin/instructors", s.adminInstructors, registrar)
	s.api("POST /api/admin/instructors", s.adminAddInstructor, registrar)
	s.api("PUT /api/admin/instructors/{id}", s.adminEditInstructor, registrar)
	s.api("DELETE /api/admin/instructors/{id}", s.adminDeleteInstructor, registrar)
	s.api("POST /api/admin/courses", s.adminAddCourse, registrar)
	s.api("PUT /api/admin/courses/{code}", s.adminEditCourse, registrar)
	s.api("DELETE /api/admin/courses/{code}", s.adminDeleteCourse, registrar)
	s.api("GET /api/admin/accounts", s.adminAccounts, registrar)
	s.api("PUT /api/admin/accounts/{login}/password", s.adminSetPassword, registrar)
	s.api("DELETE /api/admin/accounts/{login}", s.adminDeleteAccount, registrar)
	s.api("GET /api/admin/translations", s.adminTranslations, registrar)
	s.api("PUT /api/admin/translations", s.adminSaveTranslation, registrar)

	s.api("POST /api/wsp/import", s.importFromWsp, registrar)
	s.api("POST /api/wsp/news", s.importWspNews, registrar)
	s.api("GET /api/wsp/imports", s.getWspImports, registrar)

	// The med center: students are the patients, the registrar's office is the desk.
	s.api("GET /api/med/specialists", s.getMedSpecialists, student, instructor, registrar)
	s.api("GET /api/med/slots", s.getMedSlots, student, registrar)
	s.api("GET /api/med/appointments", s.getMedAppointments, student, registrar)
	s.api("POST /api/med/appointments", s.bookMedAppointment, student)
	s.api("POST /api/med/appointments/{id}/cancel", s.cancelMedAppointment, student, registrar)
	s.api("POST /api/med/appointments/{id}/done", s.markMedAppointmentDone, registrar)

	// Files: CSV for Excel (export.go) and the import of people (import.go).
	s.api("GET /api/export/courses", s.exportCourses, student, instructor, registrar)
	s.api("GET /api/export/enrollments", s.exportEnrollments, registrar)
	s.api("GET /api/export/free-seats", s.exportFreeSeats, registrar)
	s.api("GET /api/export/attendance-risk", s.exportAttendanceRisk, registrar)
	s.api("GET /api/export/courses/{code}/roster", s.exportRoster, instructor)
	s.api("GET /api/export/students/{id}/transcript", s.exportTranscript, student, registrar)
	s.api("POST /api/admin/import/students", s.importStudents, registrar)
	s.api("POST /api/admin/import/instructors", s.importInstructors, registrar)
	s.api("GET /api/admin/import/sample/students", s.importSampleStudents, registrar)
	s.api("GET /api/admin/import/sample/instructors", s.importSampleInstructors, registrar)

	s.mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": translate(requestLanguage(r), "This API address does not exist.")})
	})
	if s.static != nil {
		s.mux.HandleFunc("/", s.serveStatic)
	}
}

// call is one request. Handlers get it and return the value that becomes the
// JSON answer, or an error.
type call struct {
	w     http.ResponseWriter
	r     *http.Request
	user  *User
	ended string // why the browser's session is over, if it brought one (endedMessages)
}

func (c *call) ctx() context.Context { return c.r.Context() }

// read decodes the JSON body of the request.
func (c *call) read(into any) error {
	body := http.MaxBytesReader(c.w, c.r.Body, 1<<20) // 1 MB is far more than any form needs
	err := json.NewDecoder(body).Decode(into)
	if err != nil && !errors.Is(err, io.EOF) {
		return badRequest("The request could not be read.")
	}
	return nil
}

// id reads a number from the address, for example 7 from /api/news/7.
func (c *call) id() (int, error) {
	id, err := strconv.Atoi(c.r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, notFound("That record was not found.")
	}
	return id, nil
}

// api registers a handler. With roles, only signed-in users with one of them get
// through; without roles the address is public.
func (s *Server) api(pattern string, handler func(*call) (any, error), roles ...string) {
	s.mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
		// Names in the answer follow the page's language too, so a cache must keep one
		// answer per language.
		addVary(w.Header(), "X-Language")
		r = s.withNames(r)
		c := &call{w: w, r: r}
		result, err := func() (any, error) {
			user, ended, err := s.currentUser(r)
			if err != nil {
				return nil, err
			}
			c.user, c.ended = user, ended
			if len(roles) > 0 {
				if user == nil && ended != "" {
					return nil, c.signedOut()
				}
				if err := requireRole(user, roles...); err != nil {
					return nil, err
				}
			}
			return handler(c)
		}()
		names := namesOf(r.Context())
		if err != nil {
			var apiErr *ApiError
			if errors.As(err, &apiErr) {
				for key, value := range apiErr.Extra { // the courses suggested instead, for example
					apiErr.Extra[key] = names.translate(value)
				}
			}
			writeError(w, r, err)
			return
		}
		if file, ok := result.(download); ok {
			file.send(w)
			return
		}
		result = names.translate(result)
		if r.Method == http.MethodGet {
			writeJSONWithTag(w, r, result)
			return
		}
		writeJSON(w, http.StatusOK, result)
	})
}

// writeJSONWithTag answers a GET with an ETag: a hash of the answer. When the
// browser already has the same answer, it gets 304 Not Modified and no body, so
// data that did not change is not sent again. no-cache makes the browser ask every
// time, and private keeps the answer out of shared caches: it belongs to one person.
func writeJSONWithTag(w http.ResponseWriter, r *http.Request, value any) {
	data, err := json.Marshal(value)
	if err != nil {
		log.Printf("write answer: %v", err)
		writeError(w, r, err)
		return
	}
	data = append(data, '\n')
	sum := sha256.Sum256(data)
	tag := `W/"` + hex.EncodeToString(sum[:12]) + `"`
	header := w.Header()
	header.Set("ETag", tag)
	header.Set("Cache-Control", "private, no-cache")
	if tagMatches(r.Header.Get("If-None-Match"), tag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	header.Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

// download is an answer that is a file, not JSON: a CSV export (export.go).
type download interface {
	send(w http.ResponseWriter)
}

// ApiError is a problem the user should read. Message is shown on the page.
type ApiError struct {
	Status  int
	Message string
	Extra   map[string]any // more fields for the page, for example alternative courses
}

func (e *ApiError) Error() string { return e.Message }

func badRequest(message string) error {
	return &ApiError{Status: http.StatusBadRequest, Message: message}
}
func notFound(message string) error { return &ApiError{Status: http.StatusNotFound, Message: message} }
func conflict(message string) error { return &ApiError{Status: http.StatusConflict, Message: message} }
func denied(message string) error   { return &ApiError{Status: http.StatusForbidden, Message: message} }

func writeError(w http.ResponseWriter, r *http.Request, err error) {
	lang := requestLanguage(r)
	var apiErr *ApiError
	if errors.As(err, &apiErr) {
		answer := map[string]any{"message": translate(lang, apiErr.Message)}
		for key, value := range apiErr.Extra {
			answer[key] = value
		}
		if problems, ok := apiErr.Extra["problems"].([]string); ok {
			translated := translateAll(lang, problems)
			answer["problems"] = translated
			answer["message"] = strings.Join(translated, " ")
		}
		writeJSON(w, apiErr.Status, answer)
		return
	}
	// A bug or a database problem: the details go to the log, not to the browser.
	log.Printf("error in %s %s: %v", r.Method, r.URL.Path, err)
	writeJSON(w, http.StatusInternalServerError, map[string]any{
		"message": translate(lang, "Something went wrong on the server. Please try again.")})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write answer: %v", err)
	}
}

// done is the answer of actions that have nothing else to say.
var done = map[string]any{"ok": true}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		// The pages use small inline styles (timetable positions), but no inline scripts.
		header.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

// sameOrigin refuses changes that come from pages on other sites (CSRF).
func sameOrigin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if origin := r.Header.Get("Origin"); origin != "" {
				parsed, err := url.Parse(origin)
				if err != nil || !strings.EqualFold(parsed.Host, r.Host) {
					writeJSON(w, http.StatusForbidden, map[string]any{
						"message": translate(requestLanguage(r), "This request came from another site.")})
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// ---------- Compression ----------

// gzipThreshold: a smaller answer is sent as it is. gzip saves little on it and
// costs time at both ends.
const gzipThreshold = 1024

var gzipWriters = sync.Pool{New: func() any { return gzip.NewWriter(io.Discard) }}

// compressible tells the types that gzip makes much smaller: text, JSON, CSV,
// JavaScript and SVG. Images and archives are compressed already.
func compressible(contentType string) bool {
	mediaType, _, _ := strings.Cut(strings.ToLower(contentType), ";")
	mediaType = strings.TrimSpace(mediaType)
	return strings.HasPrefix(mediaType, "text/") || mediaType == "application/json" ||
		mediaType == "application/javascript" || mediaType == "image/svg+xml"
}

// acceptsGzip reads Accept-Encoding. "gzip" and "gzip;q=0.5" accept it, "gzip;q=0"
// refuses it, and "*" counts when gzip is not named.
func acceptsGzip(header string) bool {
	gzipQ, starQ := -1.0, -1.0
	for _, item := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(item, ";")
		q := 1.0
		for _, param := range strings.Split(params, ";") {
			key, value, found := strings.Cut(param, "=")
			if found && strings.EqualFold(strings.TrimSpace(key), "q") {
				if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
					q = parsed
				}
			}
		}
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "gzip", "x-gzip":
			gzipQ = q
		case "*":
			starQ = q
		}
	}
	if gzipQ >= 0 {
		return gzipQ > 0
	}
	return starQ > 0
}

// gzipResponses compresses answers for clients that accept gzip, when the answer
// is text-like and longer than gzipThreshold. An answer without a body (304, 204),
// an answer that is already encoded (the packed front-end files) and a HEAD request
// pass as they are. A CSV download is text, so it is compressed too: the browser
// unpacks it before it saves the file, and the file stays the same byte for byte.
func gzipResponses(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer := &gzipResponse{ResponseWriter: w,
			accepts: r.Method != http.MethodHead && acceptsGzip(r.Header.Get("Accept-Encoding"))}
		defer answer.finish()
		next.ServeHTTP(answer, r)
	})
}

// gzipResponse holds back the status and the start of the body until it knows
// whether the answer is worth compressing.
type gzipResponse struct {
	http.ResponseWriter
	accepts bool         // the client accepts gzip
	status  int          // the status the handler chose; 0 until it writes
	held    []byte       // the start of a body that may still be compressed
	mode    gzipMode     // undecided until the body is long enough or ends
	zip     *gzip.Writer // set while compressing
}

type gzipMode int

const (
	undecided gzipMode = iota
	sentAsIs
	compressed
)

func (g *gzipResponse) Unwrap() http.ResponseWriter { return g.ResponseWriter }

func (g *gzipResponse) WriteHeader(status int) {
	if g.status == 0 {
		g.status = status
	}
}

func (g *gzipResponse) Write(data []byte) (int, error) {
	if g.status == 0 {
		g.status = http.StatusOK
	}
	if g.mode == undecided && len(data) == 0 {
		return 0, nil
	}
	if g.mode == undecided && len(g.held) == 0 && !g.worthCompressing(data) {
		if err := g.start(sentAsIs); err != nil {
			return 0, err
		}
	}
	switch g.mode {
	case sentAsIs:
		return g.ResponseWriter.Write(data)
	case compressed:
		return g.zip.Write(data)
	}
	g.held = append(g.held, data...)
	if len(g.held) >= gzipThreshold {
		if err := g.start(compressed); err != nil {
			return 0, err
		}
	}
	return len(data), nil
}

// worthCompressing looks at the answer when its first bytes come. A text-like
// answer says Vary: Accept-Encoding, because its form depends on that header.
func (g *gzipResponse) worthCompressing(first []byte) bool {
	header := g.Header()
	if header.Get("Content-Type") == "" && len(first) > 0 {
		header.Set("Content-Type", http.DetectContentType(first)) // what net/http would do
	}
	if g.status < 200 || g.status == http.StatusNoContent || g.status == http.StatusNotModified ||
		header.Get("Content-Encoding") != "" || !compressible(header.Get("Content-Type")) {
		return false
	}
	addVary(header, "Accept-Encoding")
	return g.accepts
}

// addVary says that the answer depends on a header of the request, once.
func addVary(header http.Header, name string) {
	for _, value := range header.Values("Vary") {
		if strings.Contains(strings.ToLower(value), strings.ToLower(name)) {
			return
		}
	}
	header.Add("Vary", name)
}

// start sends the status and the bytes held back, compressed or as they are.
func (g *gzipResponse) start(mode gzipMode) error {
	g.mode = mode
	if mode == compressed {
		header := g.Header()
		header.Del("Content-Length")
		header.Set("Content-Encoding", "gzip")
		// The packed bytes differ from the plain ones, so a strong ETag would lie.
		if tag := header.Get("ETag"); strings.HasPrefix(tag, `"`) {
			header.Set("ETag", "W/"+tag)
		}
		g.zip = gzipWriters.Get().(*gzip.Writer)
		g.zip.Reset(g.ResponseWriter)
	}
	g.ResponseWriter.WriteHeader(g.status)
	held := g.held
	g.held = nil
	if len(held) == 0 {
		return nil
	}
	var err error
	if mode == compressed {
		_, err = g.zip.Write(held)
	} else {
		_, err = g.ResponseWriter.Write(held)
	}
	return err
}

// finish ends the answer when the handler returns.
func (g *gzipResponse) finish() {
	switch g.mode {
	case undecided:
		if g.status != 0 { // a status without a body, or a body shorter than gzipThreshold
			g.start(sentAsIs)
		}
	case compressed:
		if err := g.zip.Close(); err != nil {
			log.Printf("gzip: %v", err)
		}
		g.zip.Reset(io.Discard)
		gzipWriters.Put(g.zip)
	}
}

// ---------- The front-end files ----------

// staticFile is one front-end file, read once at start.
type staticFile struct {
	contentType string
	plain       []byte
	plainTag    string // a strong ETag: a hash of the bytes
	packed      []byte // the gzip of plain, when that is worth it
	packedTag   string
}

// staticTypes are the types of the files the site has. Other files get the type
// Go knows for their extension.
var staticTypes = map[string]string{
	".html": "text/html; charset=utf-8",
	".css":  "text/css; charset=utf-8",
	".js":   "text/javascript; charset=utf-8",
	".json": "application/json",
	".svg":  "image/svg+xml",
	".png":  "image/png",
	".ico":  "image/x-icon",
}

// readStaticFiles reads the front-end files. They are built into the program, so
// they cannot change while it runs: a hash of each file is its ETag, and a text
// file over gzipThreshold is packed once here instead of on every request.
func readStaticFiles(files fs.FS) (map[string]*staticFile, error) {
	result := map[string]*staticFile{}
	err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		file, err := newStaticFile(name, data)
		result[name] = file
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, versionIndex(result)
}

func newStaticFile(name string, data []byte) (*staticFile, error) {
	sum := sha256.Sum256(data)
	hash := hex.EncodeToString(sum[:16])
	file := &staticFile{contentType: staticTypes[path.Ext(name)], plain: data, plainTag: `"` + hash + `"`}
	if file.contentType == "" {
		file.contentType = mime.TypeByExtension(path.Ext(name))
	}
	if file.contentType == "" {
		file.contentType = http.DetectContentType(data)
	}
	if compressible(file.contentType) && len(data) > gzipThreshold {
		var packed bytes.Buffer
		zip, _ := gzip.NewWriterLevel(&packed, gzip.BestCompression)
		if _, err := zip.Write(data); err != nil {
			return nil, err
		}
		if err := zip.Close(); err != nil {
			return nil, err
		}
		file.packed, file.packedTag = packed.Bytes(), `"`+hash+`-gzip"`
	}
	return file, nil
}

// version is a short form of the file's hash; it changes whenever the file does.
func (f *staticFile) version() string {
	return strings.Trim(f.plainTag, `"`)[:12]
}

// assetReference finds the files that index.html loads: href="css/..." and src="js/...".
var assetReference = regexp.MustCompile(`(href|src)="((?:css|js)/[^"?]+)"`)

// versionIndex writes the version of every file into the addresses in index.html:
// css/styles.css becomes css/styles.css?v=1a2b3c4d5e6f. A versioned address never
// changes its content, so the browser may keep it for a year without asking again;
// a new version of the program has new addresses. Only index.html is asked for on
// every visit, and it is small.
func versionIndex(files map[string]*staticFile) error {
	index := files["index.html"]
	if index == nil {
		return nil
	}
	html := assetReference.ReplaceAllStringFunc(string(index.plain), func(reference string) string {
		parts := assetReference.FindStringSubmatch(reference)
		file := files[parts[2]]
		if file == nil {
			return reference
		}
		return parts[1] + `="` + parts[2] + "?v=" + file.version() + `"`
	})
	versioned, err := newStaticFile("index.html", []byte(html))
	if err != nil {
		return err
	}
	files["index.html"] = versioned
	return nil
}

// tagMatches tells whether If-None-Match names the tag, so the browser's copy is
// current. RFC 9110 asks for the weak comparison here: W/"x" matches "x".
func tagMatches(ifNoneMatch, tag string) bool {
	for _, candidate := range strings.Split(ifNoneMatch, ",") {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" || strings.TrimPrefix(candidate, "W/") == strings.TrimPrefix(tag, "W/") {
			return true
		}
	}
	return false
}

// serveStatic sends a front-end file. Cache-Control: no-cache lets the browser keep
// the file but makes it ask every time; when its ETag is still current, the answer
// is 304 Not Modified with no body, so a reload sends almost nothing.
func (s *Server) serveStatic(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	file := s.static[name]
	if file == nil {
		http.NotFound(w, r)
		return
	}
	header := w.Header()
	if version := r.URL.Query().Get("v"); version != "" && version == file.version() {
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		header.Set("Cache-Control", "no-cache")
	}
	body, tag := file.plain, file.plainTag
	if file.packed != nil {
		addVary(header, "Accept-Encoding")
		if acceptsGzip(r.Header.Get("Accept-Encoding")) {
			body, tag = file.packed, file.packedTag
			header.Set("Content-Encoding", "gzip")
		}
	}
	header.Set("ETag", tag)
	if tagMatches(r.Header.Get("If-None-Match"), tag) {
		header.Del("Content-Encoding") // a 304 carries no body, so it has no type and no encoding
		w.WriteHeader(http.StatusNotModified)
		return
	}
	header.Set("Content-Type", file.contentType)
	header.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		w.Write(body)
	}
}
