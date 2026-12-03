package api

import (
	"testing"
)

// Grades as in the syllabus (grading.go): two attestations of 30, a final of 40,
// the letter scale A..F, and the three rules that make a course an F.

func points(value float64) *float64 { return &value }

func TestLetterScaleOfTheSyllabus(t *testing.T) {
	for total, want := range map[float64]string{
		100: "A", 95: "A", 94.5: "A", 94.4: "A-", 90: "A-", 89: "B+", 85: "B+", 84: "B", 80: "B",
		79: "B-", 75: "B-", 74: "C+", 70: "C+", 69: "C", 65: "C", 64: "C-", 60: "C-",
		59: "D+", 55: "D+", 54: "D", 50: "D", 49.5: "D", 49.4: "F", 0: "F",
	} {
		if got := letterFor(total); got != want {
			t.Errorf("%v points: got %s, want %s", total, got, want)
		}
	}
}

func TestGradePointsOfTheSyllabus(t *testing.T) {
	for letter, want := range map[string]float64{
		"A": 4, "A-": 3.67, "B+": 3.33, "B": 3, "B-": 2.67, "C+": 2.33, "C": 2, "C-": 1.67, "D+": 1.33, "D": 1, "F": 0,
	} {
		if got := gradePoints(letter); got != want {
			t.Errorf("%s: got %v, want %v", letter, got, want)
		}
	}
}

func TestCourseResultFollowsTheRulesOfTheSyllabus(t *testing.T) {
	ok := AttendanceSummary{Status: "ok"}
	over := AttendanceSummary{Status: "over"}
	cases := []struct {
		name       string
		parts      GradeParts
		attendance AttendanceSummary
		letter     string // "" for no letter yet
		note       string
	}{
		{"nothing in yet", GradeParts{}, ok, "", ""},
		{"only the 1st attestation", GradeParts{Attestation1: points(25)}, ok, "", ""},
		{"29.4 for the attestations: not admitted", GradeParts{Attestation1: points(15), Attestation2: points(14.4)}, ok, "F", noteNotAdmitted},
		{"29.5 is admitted, waiting for the final", GradeParts{Attestation1: points(15), Attestation2: points(14.5)}, ok, "", ""},
		{"a final of 9.4 fails 69.4 points", GradeParts{Attestation1: points(30), Attestation2: points(30), FinalExam: points(9.4)}, ok, "F", noteFinal},
		{"a final of 9.5 passes: 69.5 is a C+", GradeParts{Attestation1: points(30), Attestation2: points(30), FinalExam: points(9.5)}, ok, "C+", ""},
		{"a missed final entered as 0", GradeParts{Attestation1: points(28), Attestation2: points(28), FinalExam: points(0)}, ok, "F", noteFinal},
		{"too many absences fail 100 points", GradeParts{Attestation1: points(30), Attestation2: points(30), FinalExam: points(40)}, over, "F", noteAbsences},
		{"too many absences come first", GradeParts{Attestation1: points(10), Attestation2: points(10)}, over, "F", noteAbsences},
		{"too many absences without any grade", GradeParts{}, over, "F", noteAbsences},
		{"a full course", GradeParts{Attestation1: points(27), Attestation2: points(26), FinalExam: points(32)}, ok, "B+", ""},
	}
	for _, c := range cases {
		letter, note := courseResult(c.parts, c.attendance)
		got := ""
		if letter != nil {
			got = *letter
		}
		if got != c.letter || note != c.note {
			t.Errorf("%s: got %q (%s), want %q (%s)", c.name, got, note, c.letter, c.note)
		}
	}
}

func TestGradePartsAreCheckedOneByOne(t *testing.T) {
	if part, err := partOf("27,5", attestationPoints, "bad"); err != nil || *part != 27.5 {
		t.Errorf("a comma is a decimal point: %v, %v", part, err)
	}
	if part, err := partOf(" ", attestationPoints, "bad"); err != nil || part != nil {
		t.Errorf("empty is not in yet: %v, %v", part, err)
	}
	if part, _ := partOf(12.345, attestationPoints, "bad"); *part != 12.3 {
		t.Errorf("one decimal is kept: %v", *part)
	}
	for _, bad := range []any{30.01, -0.5, "abc", "NaN", "Infinity", true} {
		if _, err := partOf(bad, attestationPoints, "bad"); err == nil {
			t.Errorf("%v must be refused", bad)
		}
	}
	if _, err := readGradeParts(15, 14, 30); err == nil {
		t.Error("a final for a student who is not admitted must be refused")
	}
	if _, err := readGradeParts(nil, "", nil); err == nil {
		t.Error("a grade with no part must be refused")
	}
}

// Publishing fixes the letter of everybody whose result is known; the others stay.
func TestPublishingFollowsTheSyllabus(t *testing.T) {
	s := newSite(t)
	teacher := s.as(instructorA)
	// Student One has 27 + 26 + 32 in the demo data: 85, a B+. Student Two is not
	// admitted to the final: an F, with a retake notification.
	teacher.put("/api/enrollments/2/grade", map[string]any{"attestation1": 15, "attestation2": 14}).ok()
	teacher.put("/api/enrollments/2/grade", map[string]any{"attestation1": 15, "attestation2": 14, "final_exam": 35}).
		rejected("not admitted to the final exam")

	result := decode[map[string]int](teacher.post("/api/courses/CS101/publish-grades", nil).ok())
	if result["published"] != 2 || result["without_result"] != 0 {
		t.Errorf("%v", result)
	}
	if n := s.number(`SELECT COUNT(*) FROM grade WHERE (enrollment_id, letter) IN ((1, 'B+'), (2, 'F'))`); n != 2 {
		t.Error("the published letters are not B+ and F")
	}
	// Student Two was warned when the attestations were saved, and told of the F now.
	if n := s.number(`SELECT COUNT(*) FROM notification WHERE kind = 'retake' AND NOT params ? 'warning'`); n != 1 {
		t.Errorf("%d retake notices, want 1", n)
	}
	if n := s.number(`SELECT COUNT(*) FROM notification WHERE params->>'warning' = 'not_admitted'`); n != 1 {
		t.Errorf("%d warnings before the publishing, want 1", n)
	}

	// The transcript counts the B+ with its points: CS110 A- (3.67) and CS101 B+ (3.33).
	one := transcriptOf(s.as(studentOne), studentOne)
	if one.GPA == nil || *one.GPA < 3.33 || *one.GPA > 3.67 {
		t.Errorf("GPA %v", one.GPA)
	}
}

// An admitted student without the final stays enrolled: the result is not known.
func TestStudentWithoutTheFinalStaysEnrolled(t *testing.T) {
	s := newSite(t)
	teacher := s.as(instructorA)
	teacher.put("/api/enrollments/2/grade", map[string]any{"attestation1": 25, "attestation2": 24}).ok()
	result := decode[map[string]int](teacher.post("/api/courses/CS101/publish-grades", nil).ok())
	if result["published"] != 1 || result["without_result"] != 1 {
		t.Errorf("%v", result)
	}
	if n := s.number(`SELECT COUNT(*) FROM enrollment WHERE enrollment_id = 2 AND status = 'Confirmed'`); n != 1 {
		t.Error("the student without the final must stay Confirmed")
	}
}

// More than 30% of the hours missed is an F, even without a single grade.
func TestTooManyAbsencesMeanAnF(t *testing.T) {
	s := newSite(t)
	// CS101 meets 1.5 hours a week: the limit is 6 hours, and 5 classes are 7.5.
	s.sql(`INSERT INTO attendance (enrollment_id, class_date, present)
		SELECT 2, d::date, FALSE FROM generate_series('2026-09-21'::date, '2026-10-19', '7 days') AS d
		ON CONFLICT (enrollment_id, class_date) DO UPDATE SET present = FALSE`)
	records := decode[[]StudentRecord](s.as(studentTwo).get("/api/students/" + studentTwo + "/records").ok())
	for _, record := range records {
		if record.CourseCode == "CS101" && (record.Letter == nil || *record.Letter != "F" || record.GradeNote != noteAbsences) {
			t.Errorf("CS101 with 7.5 missed hours: %+v", record.Graded)
		}
	}
	s.as(instructorA).post("/api/courses/CS101/publish-grades", nil).ok()
	if n := s.number(`SELECT COUNT(*) FROM grade WHERE enrollment_id = 2 AND letter = 'F' AND score = 0`); n != 1 {
		t.Error("the student over the absence limit must be published with an F")
	}
}

// The pages get every part, the total and the letter.
func TestGradesPageShowsThePartsAndTheResult(t *testing.T) {
	s := newSite(t)
	records := decode[[]StudentRecord](s.as(studentThree).get("/api/students/" + studentThree + "/records").ok())
	byCode := map[string]StudentRecord{}
	for _, record := range records {
		byCode[record.CourseCode] = record
	}
	running := byCode["MA201"] // 22 + 21, the final is to come
	if *running.Attestation1 != 22 || *running.Attestation2 != 21 || running.FinalExam != nil ||
		*running.Score != 43 || running.Letter != nil {
		t.Errorf("MA201: %+v", running.Graded)
	}
	if done := byCode["CS110"]; *done.Score != 78 || *done.Letter != "B-" {
		t.Errorf("CS110: %+v", done.Graded)
	}
	four := decode[[]StudentRecord](s.as(studentFour).get("/api/students/" + studentFour + "/records").ok())
	for _, record := range four {
		if record.CourseCode == "CS110" && (*record.Score != 52 || *record.Letter != "F" || record.GradeNote != noteFinal) {
			t.Errorf("52 points with a final of 8 is an F: %+v", record.Graded)
		}
	}
}

// A student is warned before the grades are published when the points so far put
// the course at risk of a retake, once per warning.
func TestRetakeRiskIsToldBeforeThePublishing(t *testing.T) {
	s := newSite(t)
	teacher := s.as(instructorA)
	grade := func(enrollment int, parts map[string]any) {
		t.Helper()
		teacher.put("/api/enrollments/"+itoa(enrollment)+"/grade", parts).ok()
	}
	warnings := func() []map[string]any {
		t.Helper()
		list := notificationsOf(s.as(studentTwo))
		found := []map[string]any{}
		for _, item := range list.Items {
			if item.Kind == "retake" {
				found = append(found, item.Params)
			}
		}
		return found
	}

	grade(1, map[string]any{"attestation1": 25}) // Student One: fine, no warning
	if n := s.number(`SELECT COUNT(*) FROM notification`); n != 0 {
		t.Errorf("a good grade warned somebody: %d", n)
	}

	grade(2, map[string]any{"attestation1": 12}) // Student Two: below half of 30
	got := warnings()
	if len(got) != 1 || got[0]["warning"] != warnRisk || got[0]["points"] != 12.0 || got[0]["needed"] != 17.5 {
		t.Fatalf("the risk warning: %+v", got)
	}
	records := decode[[]StudentRecord](s.as(studentTwo).get("/api/students/" + studentTwo + "/records").ok())
	for _, record := range records {
		if record.CourseCode == "CS101" && (record.Warning != warnRisk || record.Needed == nil || *record.Needed != 17.5) {
			t.Errorf("the grades page must show the risk: %+v", record.Graded)
		}
	}
	grade(2, map[string]any{"attestation1": 12}) // saved again: nobody is told twice
	grade(2, map[string]any{"attestation1": 13})
	if got := warnings(); len(got) != 1 {
		t.Errorf("the same warning came again: %+v", got)
	}

	grade(2, map[string]any{"attestation1": 13, "attestation2": 10}) // 23: no admission to the final
	got = warnings()
	if len(got) != 2 || got[0]["warning"] != warnNotAdmitted || got[0]["points"] != 23.0 {
		t.Fatalf("the not-admitted warning: %+v", got)
	}

	// Student One is admitted (25 + 20) but gets 9 in the final: an F before publishing.
	grade(1, map[string]any{"attestation1": 25, "attestation2": 20, "final_exam": 9})
	one := notificationsOf(s.as(studentOne))
	if len(one.Items) != 1 || one.Items[0].Params["warning"] != warnFinal || one.Items[0].Params["points"] != 9.0 {
		t.Errorf("the low final warning: %+v", one.Items)
	}
}

func TestRetakeWarningRules(t *testing.T) {
	for _, c := range []struct {
		parts   GradeParts
		warning string
		needed  float64
	}{
		{GradeParts{}, "", 0},
		{GradeParts{Attestation1: points(15)}, "", 0},
		{GradeParts{Attestation1: points(14.9)}, warnRisk, 14.6},
		{GradeParts{Attestation1: points(0)}, warnRisk, 29.5},
		{GradeParts{Attestation1: points(14), Attestation2: points(16)}, "", 0},
		{GradeParts{Attestation1: points(14), Attestation2: points(15.4)}, warnNotAdmitted, 0},
		{GradeParts{Attestation1: points(20), Attestation2: points(20), FinalExam: points(9.4)}, warnFinal, 0},
		{GradeParts{Attestation1: points(20), Attestation2: points(20), FinalExam: points(9.5)}, "", 0},
	} {
		warning, needed := retakeWarning(c.parts)
		if warning != c.warning || (needed != nil && *needed != c.needed) || (needed == nil) != (c.needed == 0) {
			t.Errorf("%+v: got %q %v, want %q %v", c.parts, warning, needed, c.warning, c.needed)
		}
	}
}

// A corrected grade can bring a new warning: from "not admitted" back to "at risk".
// Each warning is still told only once.
func TestCorrectedGradeBringsItsOwnWarning(t *testing.T) {
	s := newSite(t)
	teacher := s.as(instructorA)
	for _, parts := range []map[string]any{
		{"attestation1": 15, "attestation2": 14}, // not admitted
		{"attestation1": 12},                     // corrected: the 2nd is not in yet, at risk
		{"attestation1": 15, "attestation2": 14}, // back again: told already
	} {
		teacher.put("/api/enrollments/2/grade", parts).ok()
	}
	for warning, want := range map[string]int{warnNotAdmitted: 1, warnRisk: 1} {
		if n := s.number(`SELECT COUNT(*) FROM notification WHERE params->>'warning' = $1`, warning); n != want {
			t.Errorf("%s: %d notifications, want %d", warning, n, want)
		}
	}
}
