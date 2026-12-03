package api

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// WSP is the university's real portal. It has no public API, so data comes in one
// way only. This file is the import from text: the registrar pastes schedule lines,
// and the courses and instructors in them are created or updated here. Nothing is
// ever sent to WSP. wspnews.go does the same for news, and wspfolder.go loads a
// whole folder of data collected from WSP.
//
// A line is the day followed by the text of a WSP timetable cell:
//
//	Mon CS310 Operating Systems Test I. Л 301 (09:00-10:00)
//
// WSP shows one cell per hour, so a two-hour class arrives as two lines; they are
// joined. Our course table keeps one weekly slot, so of several sessions of one
// course the lecture is kept and the others are reported as skipped.

const (
	wspMaxLines       = 2000
	wspDefaultCredits = 3
	wspDefaultSeats   = 30
	wspDepartment     = "Imported from WSP"
)

// wspLessonPattern reads a WSP cell: code, title, teacher, kind, room, (start-end).
var wspLessonPattern = regexp.MustCompile(`^(\p{L}{2,8}\s?\d{3,5}\p{L}?)\.*\s+(.*?)\s+(\S+\s+\p{L}\.\p{L}?\.*)\s+(Лаб|СРСП|Пр|Л|П|С)\s+(.+?)\s*\((\d{1,2}:\d{2})\s*-\s*(\d{1,2}:\d{2})\)\s*$`)

// wspDays maps the day names of an export to ours.
var wspDays = map[string]string{
	"mon": "Mon", "tue": "Tue", "wed": "Wed", "thu": "Thu", "fri": "Fri", "sat": "Sat", "sun": "Sun",
	"пн": "Mon", "вт": "Tue", "ср": "Wed", "чт": "Thu", "пт": "Fri", "сб": "Sat", "вс": "Sun",
}

// courseCodePattern is the format of the course table. Real WSP codes can have
// five digits (LAN11102) and a letter at the end (MNG1317E).
var courseCodePattern = regexp.MustCompile(`^[A-Z]{2,4}[0-9]{3,5}[A-Z]?$`)

// wspLookalikes are Cyrillic letters that sit by mistake inside some Latin codes
// in WSP: INFТ3141 with a Cyrillic Т looks right, but it is a different text.
var wspLookalikes = strings.NewReplacer("А", "A", "В", "B", "Е", "E", "І", "I", "К", "K",
	"М", "M", "Н", "H", "О", "O", "Р", "P", "С", "C", "Т", "T", "Х", "X")

// wspRepeatedDots is what WSP prints for a teacher with one initial: Тестбеков А..
var wspRepeatedDots = regexp.MustCompile(`\.{2,}`)

// normalizeWspTeacher makes one spelling of a teacher's short name. The schedule and
// the subject list of WSP write some names differently, and that must not make two people.
func normalizeWspTeacher(name string) string {
	return wspRepeatedDots.ReplaceAllString(strings.Join(strings.Fields(name), " "), ".")
}

// normalizeWspCode cleans a course code: spaces, dots at the end, lower case and
// Cyrillic letters that look like Latin ones.
func normalizeWspCode(code string) string {
	code = strings.ToUpper(strings.Join(strings.Fields(code), ""))
	return strings.TrimRight(wspLookalikes.Replace(code), ".")
}

// wspLesson is one lesson read from the export.
type wspLesson struct {
	Slot
	Code, Title, Teacher, Kind, Room, Line string
}

// parseWspLine reads one line of the export.
func parseWspLine(line string) (wspLesson, error) {
	line = strings.TrimSpace(line)
	dayName, cell, found := strings.Cut(line, " ")
	day, known := wspDays[strings.ToLower(strings.TrimRight(dayName, ":,."))]
	if !found || !known {
		return wspLesson{}, errors.New("The line must start with a day, for example Mon or Пн.")
	}
	parts := wspLessonPattern.FindStringSubmatch(strings.TrimSpace(cell))
	if parts == nil {
		return wspLesson{}, errors.New("This line does not look like a WSP timetable cell.")
	}
	start, startOK := normalClock(parts[6])
	end, endOK := normalClock(parts[7])
	if !startOK || !endOK {
		return wspLesson{}, errors.New("The time of this lesson is not valid.")
	}
	return wspLesson{
		Slot:    Slot{DayOfWeek: day, StartTime: start, EndTime: end},
		Code:    normalizeWspCode(parts[1]),
		Title:   strings.Join(strings.Fields(parts[2]), " "),
		Teacher: strings.TrimSpace(parts[3]),
		Kind:    parts[4],
		Room:    strings.TrimSpace(parts[5]),
		Line:    line,
	}, nil
}

// normalClock turns 9:00 into 09:00, which compares correctly as text.
func normalClock(value string) (string, bool) {
	if len(value) == 4 {
		value = "0" + value
	}
	return value, timePattern.MatchString(value)
}

// joinWspLessons joins the hourly cells of one class into one lesson.
func joinWspLessons(lessons []wspLesson) []wspLesson {
	sorted := append([]wspLesson(nil), lessons...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if a.DayOfWeek != b.DayOfWeek {
			return slices.Index(weekDays, a.DayOfWeek) < slices.Index(weekDays, b.DayOfWeek)
		}
		return a.StartTime < b.StartTime
	})
	joined := []wspLesson{}
	for _, lesson := range sorted {
		if n := len(joined); n > 0 {
			last := &joined[n-1]
			if last.DayOfWeek == lesson.DayOfWeek && last.EndTime == lesson.StartTime &&
				last.Code == lesson.Code && last.Kind == lesson.Kind && last.Room == lesson.Room {
				last.EndTime = lesson.EndTime
				continue
			}
		}
		joined = append(joined, lesson)
	}
	return joined
}

// WspResult says what happened to one line of the export.
type WspResult struct {
	Line       string `json:"line"`
	CourseCode string `json:"course_code"`
	Action     string `json:"action"` // created, updated, unchanged or skipped
	Note       string `json:"note"`
}

// WspImport is a row of the import history.
type WspImport struct {
	ImportID   int       `json:"import_id"`
	Kind       string    `json:"kind"`
	ImportedBy string    `json:"imported_by" i18n:"name"`
	Lines      int       `json:"lines"`
	Created    int       `json:"created"`
	Updated    int       `json:"updated"`
	Unchanged  int       `json:"unchanged"`
	Skipped    int       `json:"skipped"`
	CreatedAt  time.Time `json:"created_at"`
}

func (s *Server) getWspImports(c *call) (any, error) {
	return queryAll[WspImport](c.ctx(), s.db, `
		SELECT import_id, kind, imported_by, lines, created, updated, unchanged, skipped, created_at
		FROM wsp_import ORDER BY import_id DESC LIMIT 20`)
}

// importFromWsp runs the import in one transaction. With dry_run the transaction is
// rolled back: the registrar sees exactly what would happen, and nothing changes.
func (s *Server) importFromWsp(c *call) (any, error) {
	var in struct {
		Text   string `json:"text"`
		DryRun bool   `json:"dry_run"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	lines := []string{}
	for _, line := range strings.Split(in.Text, "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return nil, badRequest("Paste the schedule from WSP first.")
	}
	if len(lines) > wspMaxLines {
		return nil, badRequest(fmt.Sprintf("Too many lines: the limit is %d.", wspMaxLines))
	}

	ctx := c.ctx()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) // does nothing after a commit

	results := []WspResult{}
	lessons := []wspLesson{}
	for _, line := range lines {
		lesson, err := parseWspLine(line)
		if err != nil {
			results = append(results, WspResult{Line: strings.TrimSpace(line), Action: "skipped", Note: err.Error()})
			continue
		}
		lessons = append(lessons, lesson)
	}

	joined := joinWspLessons(lessons)
	chosen := map[string]wspLesson{} // the session of each course that becomes its weekly slot
	for _, lesson := range joined {
		current, seen := chosen[lesson.Code]
		if !seen || (lesson.Kind == "Л" && current.Kind != "Л") {
			chosen[lesson.Code] = lesson
		}
	}
	for _, lesson := range joined {
		kept := chosen[lesson.Code]
		if lesson.Slot == kept.Slot && lesson.Room == kept.Room {
			result, err := s.importLesson(ctx, tx, lesson)
			if err != nil {
				return nil, err
			}
			results = append(results, result)
		} else {
			results = append(results, WspResult{Line: lesson.Line, CourseCode: lesson.Code, Action: "skipped",
				Note: fmt.Sprintf("Another session of %s: a course keeps one weekly slot here.", lesson.Code)})
		}
	}

	defer s.forgetNames() // new teachers got their English spelling
	return finishWspImport(ctx, tx, c.user, "Schedule", in.DryRun, len(lines), translateNotes(c.lang(), results))
}

// translateNotes gives the import report in the page's language.
func translateNotes(lang string, results []WspResult) []WspResult {
	for i := range results {
		results[i].Note = translateSentences(lang, results[i].Note)
	}
	return results
}

// finishWspImport counts the results and, unless it was only a check, saves the
// import in the history and in the registrar log.
func finishWspImport(ctx context.Context, tx pgx.Tx, user *User, kind string, dryRun bool, lines int, results []WspResult) (any, error) {
	counts := map[string]int{}
	for _, result := range results {
		counts[result.Action]++
	}
	if !dryRun {
		_, err := tx.Exec(ctx, `
			INSERT INTO wsp_import (kind, imported_by, lines, created, updated, unchanged, skipped)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			kind, user.Name, lines, counts["created"], counts["updated"], counts["unchanged"], counts["skipped"])
		if err != nil {
			return nil, err
		}
		details := fmt.Sprintf("%s, %d lines: %d created, %d updated, %d unchanged, %d skipped",
			kind, lines, counts["created"], counts["updated"], counts["unchanged"], counts["skipped"])
		if err := addLog(ctx, tx, user, "WSP import", details); err != nil {
			return nil, err
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
	}
	return map[string]any{"dry_run": dryRun, "lines": lines, "created": counts["created"],
		"updated": counts["updated"], "unchanged": counts["unchanged"], "skipped": counts["skipped"],
		"results": results}, nil
}

// importLesson creates or updates the course of one lesson.
func (s *Server) importLesson(ctx context.Context, tx pgx.Tx, lesson wspLesson) (WspResult, error) {
	result := WspResult{Line: lesson.Line, CourseCode: lesson.Code}
	skip := func(note string) (WspResult, error) {
		result.Action, result.Note = "skipped", note
		return result, nil
	}
	if !courseCodePattern.MatchString(lesson.Code) || len(lesson.Code) > 8 {
		return skip(fmt.Sprintf("Course code %s does not fit our format.", lesson.Code))
	}
	if len([]rune(lesson.Title)) == 0 || len([]rune(lesson.Title)) > 100 {
		return skip("The course title is empty or too long.")
	}
	if len([]rune(lesson.Room)) > 60 {
		return skip("The room is too long.")
	}

	existing, err := findCourse(ctx, tx, lesson.Code)
	isNew := false
	var apiErr *ApiError
	if errors.As(err, &apiErr) {
		isNew = true
	} else if err != nil {
		return result, err
	}

	instructorID, teacherIsNew, err := findOrCreateWspInstructor(ctx, tx, lesson.Teacher, wspDepartment)
	if err != nil {
		return result, err
	}
	problem, err := checkInstructorConflict(ctx, tx, &instructorID, lesson.Slot, lesson.Code)
	if err != nil {
		return result, err
	}
	if problem != "" {
		return skip(problem)
	}

	if isNew {
		_, err := tx.Exec(ctx, `
			INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time, room, instructor_id)
			VALUES ($1, $2, $3, $4, $5, $6::time, $7::time, $8, $9)`,
			lesson.Code, lesson.Title, wspDefaultCredits, wspDefaultSeats, lesson.DayOfWeek,
			lesson.StartTime, lesson.EndTime, lesson.Room, instructorID)
		if err != nil {
			return result, err
		}
		result.Action = "created"
		result.Note = fmt.Sprintf("%d credits and %d seats by default: WSP does not show them.", wspDefaultCredits, wspDefaultSeats)
		if teacherIsNew {
			result.Note += " New instructor: " + strings.TrimSuffix(lesson.Teacher, ".") + "."
		}
		return result, nil
	}

	sameTeacher := existing.InstructorID != nil && *existing.InstructorID == instructorID
	if existing.Title == lesson.Title && existing.Slot == lesson.Slot && existing.Room == lesson.Room && sameTeacher {
		result.Action = "unchanged"
		return result, nil
	}
	conflicts, err := findStudentConflicts(ctx, tx, lesson.Code, lesson.Slot)
	if err != nil {
		return result, err
	}
	_, err = tx.Exec(ctx, `
		UPDATE course SET title = $2, day_of_week = $3, start_time = $4::time, end_time = $5::time, room = $6, instructor_id = $7
		WHERE course_code = $1`,
		lesson.Code, lesson.Title, lesson.DayOfWeek, lesson.StartTime, lesson.EndTime, lesson.Room, instructorID)
	if err != nil {
		return result, err
	}
	result.Action = "updated"
	if len(conflicts) > 0 {
		result.Note = "Time conflict for: " + strings.Join(conflicts, "; ") + "."
	}
	return result, nil
}

// findOrCreateWspInstructor finds a teacher by the short name WSP shows. A new
// teacher gets a placeholder e-mail and no login; the office can fill these in later.
func findOrCreateWspInstructor(ctx context.Context, tx pgx.Tx, name, department string) (id int, isNew bool, err error) {
	name = normalizeWspTeacher(name)
	err = tx.QueryRow(ctx, `SELECT instructor_id FROM instructor WHERE full_name = $1 ORDER BY instructor_id LIMIT 1`, name).Scan(&id)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, false, err
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO instructor (full_name, email, department)
		VALUES ($1::text, 'wsp-' || md5($1::text) || '@import.local', $2)
		RETURNING instructor_id`, name, department).Scan(&id)
	if err != nil {
		return 0, false, err
	}
	return id, true, addLatinSpellings(ctx, tx, name)
}
