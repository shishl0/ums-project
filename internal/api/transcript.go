package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// termOf names the term of an enrollment date: January to June is the spring term.
func termOf(date string) string {
	month, _ := strconv.Atoi(date[5:7])
	if month <= 6 {
		return date[:4] + " Spring"
	}
	return date[:4] + " Fall"
}

// gpaTracker adds up graded courses: GPA = sum(points x credits) / sum(credits).
type gpaTracker struct {
	points, credits float64
}

func (t *gpaTracker) add(letter string, credits int) {
	t.points += gradePoints(letter) * float64(credits)
	t.credits += float64(credits)
}

func (t *gpaTracker) gpa() *float64 {
	if t.credits == 0 {
		return nil
	}
	value := roundTo(t.points/t.credits, 2)
	return &value
}

// getTranscript builds a student's academic record. Completed courses are grouped
// by term; courses of the current term are listed apart and do not count yet.
// When WSP's official record was imported for the student, it replaces the counted one.
func (s *Server) getTranscript(c *call) (any, error) {
	return s.transcriptOf(c.ctx(), c.user, c.r.PathValue("id"))
}

// transcriptOf builds the transcript for the page and for the CSV file, with the
// same access rules: a student sees only their own, and the office cannot open the
// official record of a real student.
func (s *Server) transcriptOf(ctx context.Context, viewer *User, studentID string) (Transcript, error) {
	if err := requireOwnStudentData(viewer, studentID); err != nil {
		return Transcript{}, err
	}
	transcript := Transcript{Source: "Portal", Terms: []TranscriptTerm{}, InProgress: []TranscriptCourse{}}
	err := s.db.QueryRow(ctx, `SELECT student_id, full_name, admission_year FROM student WHERE student_id = $1`, studentID).
		Scan(&transcript.StudentID, &transcript.FullName, &transcript.AdmissionYear)
	if errors.Is(err, pgx.ErrNoRows) {
		return Transcript{}, notFound(fmt.Sprintf("Student %s was not found.", studentID))
	}
	if err != nil {
		return Transcript{}, err
	}

	courses, err := queryAll[TranscriptCourse](ctx, s.db, `
		SELECT e.course_code, co.title, co.credits, to_char(e.enroll_date, 'YYYY-MM-DD') AS enroll_date,
		       e.status, e.attempt, `+gradeColumns+`,
		       (SELECT COUNT(*)::int FROM attendance a WHERE a.enrollment_id = e.enrollment_id AND NOT a.present) AS classes_absent,
		       to_char(co.start_time, 'HH24:MI') AS start_time, to_char(co.end_time, 'HH24:MI') AS end_time
		FROM enrollment e
		JOIN course co ON co.course_code = e.course_code
		LEFT JOIN grade g ON g.enrollment_id = e.enrollment_id
		WHERE e.student_id = $1 AND e.status IN ('Completed', 'Confirmed')
		ORDER BY e.enroll_date, e.course_code`, studentID)
	if err != nil {
		return Transcript{}, err
	}

	// A retake replaces the failed attempt: the old row stays on the transcript, but
	// only the newest finished attempt of a course counts in the GPA and the credits.
	newestFinished := map[string]int{}
	for _, course := range courses {
		if course.Status == "Completed" {
			newestFinished[course.CourseCode] = max(newestFinished[course.CourseCode], course.Attempt)
		}
	}

	var total gpaTracker
	termTotals := map[string]*gpaTracker{}
	for _, course := range courses {
		course.settle(attendanceOf(Slot{StartTime: course.StartTime, EndTime: course.EndTime}, course.ClassesAbsent))
		course.Replaced = course.Status == "Completed" && course.Attempt < newestFinished[course.CourseCode]
		if course.Status == "Confirmed" {
			transcript.InProgress = append(transcript.InProgress, course)
			continue
		}

		name := termOf(course.EnrollDate)
		last := len(transcript.Terms) - 1
		if last < 0 || transcript.Terms[last].Term != name {
			transcript.Terms = append(transcript.Terms, TranscriptTerm{Term: name, Courses: []TranscriptCourse{}})
			termTotals[name] = &gpaTracker{}
			last++
		}
		term := &transcript.Terms[last]
		term.Courses = append(term.Courses, course)
		if course.Letter == nil || course.Replaced {
			continue // no score yet, or replaced by a retake: it does not count
		}
		term.Credits += course.Credits
		termTotals[name].add(*course.Letter, course.Credits)
		total.add(*course.Letter, course.Credits)
		transcript.CreditsAttempted += course.Credits
		if *course.Letter != "F" {
			transcript.CreditsEarned += course.Credits
		}
	}
	for i := range transcript.Terms {
		transcript.Terms[i].GPA = termTotals[transcript.Terms[i].Term].gpa()
	}
	transcript.GPA = total.gpa()

	if err := s.addOfficialRecord(ctx, &transcript, viewer); err != nil {
		return Transcript{}, err
	}
	return transcript, nil
}

type wspRecordRow struct {
	CreditsTaken  int
	CreditsEarned int
	EctsTaken     int
	EctsEarned    int
	GPA           float64 `db:"gpa"`
	CopiedAt      time.Time
}

type wspTermRow struct {
	TermNo        int
	Term          string
	CreditsTaken  *int
	CreditsEarned *int
	EctsTaken     *int
	EctsEarned    *int
	GPA           *float64 `db:"gpa"`
}

type wspTermCourseRow struct {
	TermNo     int
	CourseCode string
	Title      string
	Credits    int
	Ects       int
	Score      *float64
	Letter     *string
	Points     *float64
	Mark       string
}

// addOfficialRecord puts the record copied from WSP on the transcript. Its numbers
// are shown as WSP printed them. A term WSP has not closed is the running term:
// the score there is the sum so far, so no letter is worked out from it.
//
// These are a real person's grades, and the office account of the demo has a public
// password, so only the student can open them.
func (s *Server) addOfficialRecord(ctx context.Context, transcript *Transcript, viewer *User) error {
	id := transcript.StudentID
	records, err := queryAll[wspRecordRow](ctx, s.db, `
		SELECT credits_taken, credits_earned, ects_taken, ects_earned, gpa::float8 AS gpa, copied_at
		FROM wsp_record WHERE student_id = $1`, id)
	if err != nil || len(records) == 0 {
		return err
	}
	if viewer.Role != "student" {
		return denied("This is a real student's official record: only the student can open it.")
	}
	terms, err := queryAll[wspTermRow](ctx, s.db, `
		SELECT term_no, term, credits_taken, credits_earned, ects_taken, ects_earned, gpa::float8 AS gpa
		FROM wsp_term WHERE student_id = $1 ORDER BY term_no`, id)
	if err != nil {
		return err
	}
	rows, err := queryAll[wspTermCourseRow](ctx, s.db, `
		SELECT term_no, course_code, title, credits, ects, score::float8 AS score, letter,
		       points::float8 AS points, mark
		FROM wsp_term_course WHERE student_id = $1 ORDER BY term_no, position`, id)
	if err != nil {
		return err
	}

	official := []TranscriptTerm{}
	running := []TranscriptCourse{}
	for _, term := range terms {
		courses := []TranscriptCourse{}
		for _, row := range rows {
			if row.TermNo != term.TermNo {
				continue
			}
			course := TranscriptCourse{CourseCode: row.CourseCode, Title: row.Title, Credits: row.Credits,
				Graded: Graded{Score: row.Score, Letter: row.Letter}, ECTS: &row.Ects, Mark: row.Mark}
			if term.GPA != nil {
				course.Points = row.Points
			}
			courses = append(courses, course)
		}
		if term.GPA == nil {
			running = append(running, courses...)
			continue
		}
		official = append(official, TranscriptTerm{Term: term.Term, Courses: courses, GPA: term.GPA,
			Credits: *term.CreditsEarned, CreditsAttempted: term.CreditsTaken,
			ECTSEarned: term.EctsEarned, ECTSAttempted: term.EctsTaken})
	}

	// Courses taken only in this portal stay on the transcript after the official ones.
	for _, course := range transcript.InProgress {
		isRunning := func(other TranscriptCourse) bool { return other.CourseCode == course.CourseCode }
		if !slices.ContainsFunc(running, isRunning) {
			running = append(running, course)
		}
	}
	record := records[0]
	transcript.Source = "WSP"
	transcript.CopiedAt = &record.CopiedAt
	transcript.GPA = &record.GPA
	transcript.CreditsEarned = record.CreditsEarned
	transcript.CreditsAttempted = record.CreditsTaken
	transcript.ECTSEarned = &record.EctsEarned
	transcript.ECTSAttempted = &record.EctsTaken
	transcript.Terms = append(official, transcript.Terms...)
	transcript.InProgress = running
	return nil
}
