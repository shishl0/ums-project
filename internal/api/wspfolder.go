package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// The WSP folder holds real data collected from WSP. It is loaded on top of the demo
// data, and it is not in the repository, because it has real people's data in it.
//
//	catalog.json                the semester: subjects, teachers and every lesson
//	students/<student id>.json  one student's own lessons and official transcript
//	news.txt                    the text of the WSP news page, see wspnews.go
//	translations.json           names of the catalog and the news in other languages
//	password.txt                the password of those students, made here on first use
//
// Any of the files can be missing. Teachers get no login. A real student gets a
// login with its own password and is not listed on the login page. The official
// record is closed to everybody else, even the office: see addOfficialRecord.

const wspFolderUser = "Server start"

// WspFolderReport says what was loaded.
type WspFolderReport struct {
	Found                                                                bool
	Courses, Lessons, Instructors, Students, News, Translations, Skipped int
}

// wspCatalog is catalog.json.
type wspCatalog struct {
	Teachers map[string]wspCatalogTeacher `json:"teachers"`
}

type wspCatalogTeacher struct {
	Short    string             `json:"short"`
	Depts    []string           `json:"depts"`
	Subjects map[string]string  `json:"subjects"`
	Lessons  []wspCatalogLesson `json:"lessons"`
}

// wspCatalogLesson is a row of the file: an array, not an object. Day 0 is Monday;
// times are minutes from midnight.
type wspCatalogLesson struct {
	Day, Start, End  int
	Code, Kind, Room string
	Taken, Seats     *int
}

func (l *wspCatalogLesson) UnmarshalJSON(data []byte) error {
	return json.Unmarshal(data, &[]any{&l.Day, &l.Start, &l.End, &l.Code, &l.Kind, &l.Room, &l.Taken, &l.Seats})
}

// wspStudentFile is students/<student id>.json.
type wspStudentFile struct {
	FullName string `json:"full_name"`
	Schedule []struct {
		Day     int    `json:"day"`
		Start   int    `json:"start"`
		End     int    `json:"end"`
		Code    string `json:"code"`
		Title   string `json:"title"`
		Teacher string `json:"teacher"`
		Kind    string `json:"kind"`
		Room    string `json:"room"`
	} `json:"schedule"`
	Transcript struct {
		At   float64 `json:"at"` // when it was read from WSP, in seconds
		Data struct {
			Semesters []struct {
				Semester string     `json:"semester"`
				Rows     [][]string `json:"rows"`
				Summary  string     `json:"summary"`
			} `json:"semesters"`
			Total string `json:"total"`
		} `json:"data"`
	} `json:"transcript"`
}

// wspTotals is what WSP prints under a term and under the whole record.
type wspTotals struct {
	CreditsTaken, CreditsEarned, ECTSTaken, ECTSEarned int
	GPA                                                float64
}

var wspTotalsPattern = regexp.MustCompile(`Взято кредитов (\d+)\.\s*Засчитано кредитов (\d+)\.\s*Взято ECTS (\d+)\.\s*Засчитано ECTS (\d+)\.\s*GPA (\d+[.,]\d+)`)

func parseWspTotals(text string) (wspTotals, bool) {
	parts := wspTotalsPattern.FindStringSubmatch(text)
	if parts == nil {
		return wspTotals{}, false
	}
	numbers := [4]int{}
	for i := range numbers {
		numbers[i], _ = strconv.Atoi(parts[i+1]) // the pattern lets only digits through
	}
	gpa := parseWspNumber(parts[5])
	return wspTotals{numbers[0], numbers[1], numbers[2], numbers[3], *gpa}, true
}

// parseWspNumber reads 63,50. An empty cell is no number at all.
func parseWspNumber(text string) *float64 {
	value, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(text), ",", "."), 64)
	if err != nil {
		return nil
	}
	return &value
}

var wspTermPattern = regexp.MustCompile(`^(\d{4}-\d{4})\s*\((\p{L}+)\)$`)

// wspTermName turns 2025-2026 (Осенний) into 2025-2026 Fall.
func wspTermName(text string) string {
	parts := wspTermPattern.FindStringSubmatch(strings.TrimSpace(text))
	if parts == nil {
		return strings.TrimSpace(text)
	}
	seasons := map[string]string{"Осенний": "Fall", "Весенний": "Spring", "Летний": "Summer"}
	if season, known := seasons[parts[2]]; known {
		return parts[1] + " " + season
	}
	return strings.TrimSpace(text)
}

// wspKindName translates the kind of a lesson for the pages.
func wspKindName(kind string) string {
	names := map[string]string{"Лекция": "Lecture", "Практика": "Practice", "Лаборатория": "Lab"}
	if name, known := names[kind]; known {
		return name
	}
	return kind
}

func clockOf(minutes int) string {
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

// wspSlotOf turns the numbers of a file into a slot. Bad numbers give ok = false.
func wspSlotOf(day, start, end int) (slot Slot, ok bool) {
	if day < 0 || day >= len(weekDays) || start < 0 || end <= start || end > 24*60-1 {
		return Slot{}, false
	}
	return Slot{DayOfWeek: weekDays[day], StartTime: clockOf(start), EndTime: clockOf(end)}, true
}

// readWspFile reads a JSON file. A missing file is fine: found is false.
func readWspFile(path string, into any) (found bool, err error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(data, into); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, nil
}

// ImportWspFolder loads the folder in one transaction, so a broken file changes
// nothing. A missing folder is not an error: the site then runs on the demo data.
func ImportWspFolder(ctx context.Context, pool *pgxpool.Pool, dir string, passwordCost int) (WspFolderReport, error) {
	report := WspFolderReport{}
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return report, nil
	}
	report.Found = true
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if err := importWspCatalog(ctx, tx, filepath.Join(dir, "catalog.json"), &report); err != nil {
			return err
		}
		if err := importWspStudents(ctx, tx, dir, passwordCost, &report); err != nil {
			return err
		}
		if err := importWspNewsFile(ctx, tx, filepath.Join(dir, "news.txt"), &report); err != nil {
			return err
		}
		if err := importWspTranslations(ctx, tx, filepath.Join(dir, "translations.json"), &report); err != nil {
			return err
		}
		lines := report.Courses + report.Students + report.News
		_, err := tx.Exec(ctx, `
			INSERT INTO wsp_import (kind, imported_by, lines, created, updated, unchanged, skipped)
			VALUES ('Folder', $1, $2, $3, 0, 0, $4)`, wspFolderUser, lines+report.Skipped, lines, report.Skipped)
		return err
	})
	return report, err
}

// wspCatalogRow is a lesson with what its teacher adds to it.
type wspCatalogRow struct {
	wspCatalogLesson
	Slot         Slot
	Title        string
	InstructorID int
}

// mainLessonFirst orders the lessons of a course. The first one becomes the weekly
// slot of the course: a lecture if there is one, then the earliest lesson.
func mainLessonFirst(a, b wspCatalogRow) int {
	isPractice := func(row wspCatalogRow) bool { return row.Kind != "Лекция" }
	if a, b := isPractice(a), isPractice(b); a != b {
		return boolOrder(a) - boolOrder(b)
	}
	return cmp.Or(cmp.Compare(a.Day, b.Day), cmp.Compare(a.Start, b.Start),
		cmp.Compare(a.End, b.End), cmp.Compare(a.Room, b.Room))
}

// importWspCatalog saves the teachers, a course per subject and all the lessons.
func importWspCatalog(ctx context.Context, tx pgx.Tx, path string, report *WspFolderReport) error {
	var catalog wspCatalog
	if found, err := readWspFile(path, &catalog); err != nil || !found {
		return err
	}

	courses := map[string][]wspCatalogRow{}
	for _, key := range slices.Sorted(maps.Keys(catalog.Teachers)) {
		teacher := catalog.Teachers[key]
		department := wspDepartment
		if len(teacher.Depts) > 0 {
			department = teacher.Depts[0]
		}
		instructorID, isNew, err := findOrCreateWspInstructor(ctx, tx, teacher.Short, department)
		if err != nil {
			return err
		}
		if isNew {
			report.Instructors++
		}
		for _, lesson := range teacher.Lessons {
			code := normalizeWspCode(lesson.Code)
			title := strings.Join(strings.Fields(teacher.Subjects[lesson.Code]), " ")
			slot, validSlot := wspSlotOf(lesson.Day, lesson.Start, lesson.End)
			if !validSlot || !courseCodePattern.MatchString(code) || len(code) > 8 || title == "" ||
				len([]rune(title)) > 100 || len([]rune(lesson.Room)) > 60 {
				report.Skipped++
				continue
			}
			courses[code] = append(courses[code], wspCatalogRow{lesson, slot, title, instructorID})
		}
	}

	for _, code := range slices.Sorted(maps.Keys(courses)) {
		rows := courses[code]
		slices.SortFunc(rows, mainLessonFirst)
		main := rows[0]
		seats := wspDefaultSeats
		if main.Seats != nil && *main.Seats > 0 {
			seats = *main.Seats
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time, room, instructor_id)
			VALUES ($1, $2, $3, $4, $5, $6::time, $7::time, $8, $9)
			ON CONFLICT (course_code) DO UPDATE SET title = EXCLUDED.title, seats_total = EXCLUDED.seats_total,
				day_of_week = EXCLUDED.day_of_week, start_time = EXCLUDED.start_time, end_time = EXCLUDED.end_time,
				room = EXCLUDED.room, instructor_id = EXCLUDED.instructor_id`,
			code, main.Title, wspDefaultCredits, seats, main.Slot.DayOfWeek, main.Slot.StartTime, main.Slot.EndTime,
			main.Room, main.InstructorID)
		if err != nil {
			return fmt.Errorf("course %s: %w", code, err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM course_lesson WHERE course_code = $1`, code); err != nil {
			return err
		}
		for _, row := range rows {
			_, err := tx.Exec(ctx, `
				INSERT INTO course_lesson (course_code, kind, day_of_week, start_time, end_time, room, instructor_id, seats_taken, seats_total)
				VALUES ($1, $2, $3, $4::time, $5::time, $6, $7, $8, $9)`,
				code, wspKindName(row.Kind), row.Slot.DayOfWeek, row.Slot.StartTime, row.Slot.EndTime, row.Room,
				row.InstructorID, row.Taken, row.Seats)
			if err != nil {
				return fmt.Errorf("lesson of %s: %w", code, err)
			}
		}
		report.Courses++
		report.Lessons += len(rows)
	}
	return nil
}

// wspPassword reads the password of the real student accounts, or makes one and
// keeps it in the folder, so it stays the same after every reset.
func wspPassword(dir string) (string, error) {
	path := filepath.Join(dir, "password.txt")
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if password := strings.TrimSpace(string(data)); password != "" {
		return password, nil
	}
	random := make([]byte, 12)
	if _, err := rand.Read(random); err != nil {
		return "", err
	}
	password := base64.RawURLEncoding.EncodeToString(random)
	return password, os.WriteFile(path, []byte(password+"\n"), 0o600)
}

func importWspStudents(ctx context.Context, tx pgx.Tx, dir string, passwordCost int, report *WspFolderReport) error {
	paths, err := filepath.Glob(filepath.Join(dir, "students", "*.json"))
	if err != nil || len(paths) == 0 {
		return err
	}
	password, err := wspPassword(dir)
	if err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), passwordCost)
	if err != nil {
		return err
	}
	for _, path := range paths {
		if err := importWspStudent(ctx, tx, path, string(hash)); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		report.Students++
	}
	return nil
}

// importWspStudent saves one real student: the account, the courses of the running
// term, and the official record.
func importWspStudent(ctx context.Context, tx pgx.Tx, path, passwordHash string) error {
	studentID := strings.TrimSuffix(filepath.Base(path), ".json")
	if err := validateStudentID(studentID); err != nil {
		return errors.New("the file must be named after the student ID")
	}
	var file wspStudentFile
	if _, err := readWspFile(path, &file); err != nil {
		return err
	}
	name := strings.TrimSpace(file.FullName)
	if name == "" {
		name = studentID
	}
	year, _ := strconv.Atoi(studentID[:2]) // validateStudentID has checked the digits
	_, err := tx.Exec(ctx, `
		INSERT INTO student (student_id, full_name, email, admission_year) VALUES ($1, $2, $3, $4)
		ON CONFLICT (student_id) DO UPDATE SET full_name = EXCLUDED.full_name`,
		studentID, name, strings.ToLower(studentID)+"@import.local", 2000+year)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO user_account (login, password_hash, role, student_id, is_demo) VALUES ($1, $2, 'student', $1, FALSE)
		ON CONFLICT (login) DO UPDATE SET password_hash = EXCLUDED.password_hash`, studentID, passwordHash)
	if err != nil {
		return err
	}
	if err := addLatinSpellings(ctx, tx, name); err != nil {
		return err
	}
	if err := saveWspStudentSlots(ctx, tx, file); err != nil {
		return err
	}
	return saveWspRecord(ctx, tx, studentID, file)
}

// saveWspStudentSlots gives the courses of this student the lessons the student
// really attends: a course has many sections in WSP, and the catalog chose one.
func saveWspStudentSlots(ctx context.Context, tx pgx.Tx, file wspStudentFile) error {
	rows := map[string][]wspCatalogRow{}
	teachers := map[string]string{}
	for _, lesson := range file.Schedule {
		slot, valid := wspSlotOf(lesson.Day, lesson.Start, lesson.End)
		code := normalizeWspCode(lesson.Code)
		if !valid || !courseCodePattern.MatchString(code) || len(code) > 8 {
			continue
		}
		rows[code] = append(rows[code], wspCatalogRow{
			wspCatalogLesson: wspCatalogLesson{Day: lesson.Day, Start: lesson.Start, End: lesson.End, Kind: lesson.Kind, Room: lesson.Room},
			Slot:             slot,
			Title:            strings.Join(strings.Fields(lesson.Title), " "),
		})
		teachers[code+"|"+slot.DayOfWeek+slot.StartTime] = strings.TrimSpace(lesson.Teacher)
	}
	for _, code := range slices.Sorted(maps.Keys(rows)) {
		slices.SortFunc(rows[code], mainLessonFirst)
		main := rows[code][0]
		teacher := teachers[code+"|"+main.Slot.DayOfWeek+main.Slot.StartTime]
		instructorID, _, err := findOrCreateWspInstructor(ctx, tx, teacher, wspDepartment)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time, room, instructor_id)
			VALUES ($1, $2, $3, $4, $5, $6::time, $7::time, $8, $9)
			ON CONFLICT (course_code) DO UPDATE SET day_of_week = EXCLUDED.day_of_week, start_time = EXCLUDED.start_time,
				end_time = EXCLUDED.end_time, room = EXCLUDED.room, instructor_id = EXCLUDED.instructor_id`,
			code, main.Title, wspDefaultCredits, wspDefaultSeats, main.Slot.DayOfWeek, main.Slot.StartTime,
			main.Slot.EndTime, main.Room, instructorID)
		if err != nil {
			return fmt.Errorf("course %s: %w", code, err)
		}
	}
	return nil
}

// saveWspRecord replaces the official record. A term without totals is the running
// one: its courses become enrollments, and they tell the real credits of the course.
func saveWspRecord(ctx context.Context, tx pgx.Tx, studentID string, file wspStudentFile) error {
	transcript := file.Transcript.Data
	total, found := parseWspTotals(transcript.Total)
	if !found {
		return nil // no official record for this student
	}
	if _, err := tx.Exec(ctx, `DELETE FROM wsp_record WHERE student_id = $1`, studentID); err != nil {
		return err
	}
	copiedAt := time.Now()
	if file.Transcript.At > 0 {
		copiedAt = time.Unix(int64(file.Transcript.At), 0)
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO wsp_record (student_id, credits_taken, credits_earned, ects_taken, ects_earned, gpa, copied_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		studentID, total.CreditsTaken, total.CreditsEarned, total.ECTSTaken, total.ECTSEarned, total.GPA, copiedAt)
	if err != nil {
		return err
	}

	for termNo, term := range transcript.Semesters {
		totals, finished := parseWspTotals(term.Summary)
		var taken, earned, ectsTaken, ectsEarned *int
		var gpa *float64
		if finished {
			taken, earned, ectsTaken, ectsEarned = &totals.CreditsTaken, &totals.CreditsEarned, &totals.ECTSTaken, &totals.ECTSEarned
			gpa = &totals.GPA
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO wsp_term (student_id, term_no, term, credits_taken, credits_earned, ects_taken, ects_earned, gpa)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
			studentID, termNo, wspTermName(term.Semester), taken, earned, ectsTaken, ectsEarned, gpa)
		if err != nil {
			return err
		}
		for position, row := range term.Rows {
			if len(row) != 8 {
				return fmt.Errorf("a transcript row has %d columns instead of 8", len(row))
			}
			code := normalizeWspCode(row[0])
			credits, creditsErr := strconv.Atoi(strings.TrimSpace(row[2]))
			ects, ectsErr := strconv.Atoi(strings.TrimSpace(row[3]))
			if creditsErr != nil || ectsErr != nil {
				return fmt.Errorf("the credits of %s are not numbers", code)
			}
			var letter *string
			if text := strings.TrimSpace(row[5]); text != "" {
				letter = &text
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO wsp_term_course (student_id, term_no, position, course_code, title, credits, ects, score, letter, points, mark)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
				studentID, termNo, position, code, strings.Join(strings.Fields(row[1]), " "), credits, ects,
				parseWspNumber(row[4]), letter, parseWspNumber(row[6]), strings.TrimSpace(row[7]))
			if err != nil {
				return err
			}
			if finished {
				continue
			}
			if _, err := tx.Exec(ctx, `UPDATE course SET credits = $2 WHERE course_code = $1`, code, credits); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO enrollment (student_id, course_code, enroll_date, status)
				SELECT $1, course_code, $3::date, 'Confirmed' FROM course WHERE course_code = $2
				ON CONFLICT DO NOTHING`, studentID, code, semesterStart)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

func importWspNewsFile(ctx context.Context, tx pgx.Tx, path string, report *WspFolderReport) error {
	text, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, item := range parseWspNews(string(text)) {
		result, err := saveWspNews(ctx, tx, item)
		if err != nil {
			return err
		}
		if result.Action == "skipped" {
			report.Skipped++
			continue
		}
		report.News++
	}
	return nil
}

// importWspTranslations reads translations.json: names of the catalog and the news in
// the other languages of the site, {"Базы данных": {"en": "Databases", "kk": "Деректер қоры"}}.
// WSP has them, but the bot that collects the catalog reads only the Russian page,
// so the file is made by hand next to catalog.json. A text in it replaces the one
// that is stored, a spelling of a name made by the import too.
func importWspTranslations(ctx context.Context, tx pgx.Tx, path string, report *WspFolderReport) error {
	var file map[string]map[string]string
	if found, err := readWspFile(path, &file); err != nil || !found {
		return err
	}
	rows := []translationRow{}
	for _, source := range slices.Sorted(maps.Keys(file)) {
		for _, lang := range nameLanguages {
			if text := strings.TrimSpace(file[source][lang]); text != "" {
				row := translationRow{Source: source, Lang: lang, Text: text}
				if fitsTranslation(row) {
					rows = append(rows, row)
				}
			}
		}
	}
	report.Translations = len(rows)
	return saveTranslations(ctx, tx, rows, false)
}
