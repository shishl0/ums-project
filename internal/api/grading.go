package api

import (
	"context"
	"math"
	"strconv"
	"strings"
)

// Grades follow the syllabus of the university (KBTU, CSCI3237 Introduction to
// Machine Learning, Fall 2026). A course has three parts: two attestations of 30
// points each (weeks 1-8 and 9-15) and a final exam of 40, 100 points in all. The
// letter comes from the total, rounded to a whole number:
//
//	A 95-100   A- 90-94   B+ 85-89   B 80-84   B- 75-79   C+ 70-74
//	C 65-69    C- 60-64   D+ 55-59   D 50-54   F 0-49
//
// Whatever the total, a course is F when the student
//   - missed more than 30% of its hours (attendance.go);
//   - got 29.4 points or less for the two attestations: then the student is not
//     admitted to the final exam;
//   - got 9.4 points or less in the final exam. A final missed without a good
//     reason is entered as 0; with a good reason it stays empty until the retake.
const (
	attestationPoints = 30.0
	finalPoints       = 40.0
	admissionMin      = 29.4 // the two attestations at or below this: no final exam
	finalMin          = 9.4  // a final exam at or below this: F
)

// letterScale gives the lowest whole total of every letter and its GPA points.
var letterScale = []struct {
	Min    float64
	Letter string
	Points float64
}{
	{95, "A", 4.0}, {90, "A-", 3.67}, {85, "B+", 3.33}, {80, "B", 3.0}, {75, "B-", 2.67},
	{70, "C+", 2.33}, {65, "C", 2.0}, {60, "C-", 1.67}, {55, "D+", 1.33}, {50, "D", 1.0},
	{0, "F", 0},
}

// Why a course is F: GradeNote says which rule of the syllabus made it so.
const (
	noteAbsences    = "absences"
	noteNotAdmitted = "not_admitted"
	noteFinal       = "final"
)

// GradeParts are the parts of one student's grade; a part not in yet is nil.
type GradeParts struct {
	Attestation1 *float64 `json:"attestation1"`
	Attestation2 *float64 `json:"attestation2"`
	FinalExam    *float64 `json:"final_exam"`
}

// total adds up the parts that are in; nil when none is.
func (p GradeParts) total() *float64 {
	if p.Attestation1 == nil && p.Attestation2 == nil && p.FinalExam == nil {
		return nil
	}
	sum := 0.0
	for _, part := range []*float64{p.Attestation1, p.Attestation2, p.FinalExam} {
		if part != nil {
			sum += *part
		}
	}
	sum = roundTo(sum, 1)
	return &sum
}

// notAdmitted says that the two attestations are in and too low for the final.
func (p GradeParts) notAdmitted() bool {
	return p.Attestation1 != nil && p.Attestation2 != nil && roundTo(*p.Attestation1+*p.Attestation2, 1) <= admissionMin
}

// letterFor is the letter of a total of 0-100 points.
func letterFor(total float64) string {
	whole := math.Floor(total + 0.5)
	for _, step := range letterScale {
		if whole >= step.Min {
			return step.Letter
		}
	}
	return "F"
}

// gradePoints is how much a letter counts in the GPA.
func gradePoints(letter string) float64 {
	for _, step := range letterScale {
		if step.Letter == letter {
			return step.Points
		}
	}
	return 0
}

// courseResult is the letter of a course and the rule that made it F, if one did.
// The letter is nil while the result is not known yet: the final exam is not in,
// and no rule has failed the student.
func courseResult(p GradeParts, attendance AttendanceSummary) (*string, string) {
	fail := func(note string) (*string, string) {
		letter := "F"
		return &letter, note
	}
	switch {
	case attendance.Status == "over":
		return fail(noteAbsences)
	case p.notAdmitted():
		return fail(noteNotAdmitted)
	case p.FinalExam == nil:
		return nil, ""
	case *p.FinalExam <= finalMin:
		return fail(noteFinal)
	}
	letter := letterFor(*p.total())
	return &letter, ""
}

// The student is warned early when the grade so far puts the course at risk of a
// retake (retakeWarning). The warning comes before the grades are published.
const (
	warnRisk        = "risk"         // the 1st attestation is below half: under 15 of 30
	warnNotAdmitted = "not_admitted" // 29.4 or less for the two attestations: an F
	warnFinal       = "final"        // 9.4 or less in the final exam: an F
)

// retakeWarning says whether the parts so far put the course at risk of a retake.
// For warnRisk, needed is what the 2nd attestation must bring for the admission to
// the final exam (more than 29.4 for the two).
func retakeWarning(p GradeParts) (string, *float64) {
	switch {
	case p.notAdmitted():
		return warnNotAdmitted, nil
	case p.FinalExam != nil && *p.FinalExam <= finalMin:
		return warnFinal, nil
	case p.Attestation1 != nil && p.Attestation2 == nil && *p.Attestation1 < attestationPoints/2:
		needed := roundTo(admissionMin+0.1-*p.Attestation1, 1)
		return warnRisk, &needed
	}
	return "", nil
}

// Graded is the grade of one course as the pages show it: the parts, the total,
// the letter and why it is F. A published course keeps the letter it got then.
// Warning and Needed tell a running course at risk of a retake (warnRisk).
type Graded struct {
	GradeParts
	Score        *float64 `json:"score" db:"-"`
	Letter       *string  `json:"letter" db:"-"`
	GradeNote    string   `json:"grade_note" db:"-"`
	Warning      string   `json:"warning,omitempty" db:"-"`
	Needed       *float64 `json:"needed,omitempty" db:"-"`
	StoredLetter *string  `json:"-" db:"stored_letter"`
}

// settle works out Score, Letter, GradeNote and the warning of a running course.
func (g *Graded) settle(attendance AttendanceSummary) {
	g.Score = g.total()
	g.Letter, g.GradeNote = courseResult(g.GradeParts, attendance)
	if g.StoredLetter != nil {
		g.Letter = g.StoredLetter
		return
	}
	if warning, needed := retakeWarning(g.GradeParts); warning == warnRisk && g.Letter == nil {
		g.Warning, g.Needed = warning, needed
	}
}

// gradeColumns reads Graded from the grade table g.
const gradeColumns = `g.attestation1::float8 AS attestation1, g.attestation2::float8 AS attestation2,
		       g.final_exam::float8 AS final_exam, g.letter AS stored_letter`

// partOf reads one part of a grade from the form: empty means not in yet. A comma
// works as the decimal point too, as people type it in Russian and Kazakh.
func partOf(value any, max float64, message string) (*float64, error) {
	text := strings.ReplaceAll(textOf(value), ",", ".")
	if text == "" {
		return nil, nil
	}
	number, err := strconv.ParseFloat(text, 64)
	if err != nil || math.IsNaN(number) || number < 0 || number > max {
		return nil, badRequest(message)
	}
	number = roundTo(number, 1)
	return &number, nil
}

// readGradeParts checks the three parts that the instructor sent.
func readGradeParts(attestation1, attestation2, finalExam any) (GradeParts, error) {
	var parts GradeParts
	var err error
	if parts.Attestation1, err = partOf(attestation1, attestationPoints, "The 1st attestation must be a number from 0 to 30."); err != nil {
		return parts, err
	}
	if parts.Attestation2, err = partOf(attestation2, attestationPoints, "The 2nd attestation must be a number from 0 to 30."); err != nil {
		return parts, err
	}
	if parts.FinalExam, err = partOf(finalExam, finalPoints, "The final exam must be a number from 0 to 40."); err != nil {
		return parts, err
	}
	if parts.total() == nil {
		return parts, badRequest("Enter at least one part of the grade.")
	}
	if parts.notAdmitted() && parts.FinalExam != nil {
		return parts, conflict("The student is not admitted to the final exam: 29.4 points or less for the two attestations.")
	}
	return parts, nil
}

// enrollmentAttendance is the absence summary of one enrollment.
func enrollmentAttendance(ctx context.Context, q querier, enrollmentID int) (AttendanceSummary, error) {
	var slot Slot
	var absent int
	err := q.QueryRow(ctx, `
		SELECT to_char(co.start_time, 'HH24:MI'), to_char(co.end_time, 'HH24:MI'),
		       (SELECT COUNT(*)::int FROM attendance a WHERE a.enrollment_id = e.enrollment_id AND NOT a.present)
		FROM enrollment e JOIN course co ON co.course_code = e.course_code
		WHERE e.enrollment_id = $1`, enrollmentID).Scan(&slot.StartTime, &slot.EndTime, &absent)
	if err != nil {
		return AttendanceSummary{}, err
	}
	return attendanceOf(slot, absent), nil
}
