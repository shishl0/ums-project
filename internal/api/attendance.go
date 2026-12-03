package api

import (
	"context"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The university's rule for missed classes: a student may miss at most 30% of a
// course's contact hours, rounded down. The hours are nominal, hours a week times
// the weeks of the term, and not the real calendar, so a holiday does not lower
// the limit. 3 hours a week for 15 weeks is 45 hours, and 13 of them may be missed.
const (
	semesterWeeks = 15
	absenceShare  = 0.30
)

// AttendanceSummary is what a student, an instructor and the office see about
// missed classes. Every missed class costs the length of the class in hours.
type AttendanceSummary struct {
	HoursPerWeek float64 `json:"hours_per_week"`
	AbsentHours  float64 `json:"absent_hours"`
	LimitHours   int     `json:"limit_hours"`
	HoursLeft    float64 `json:"hours_left"`
	Status       string  `json:"status"` // ok; warning when half of the limit is used; over
}

func minutesOf(clock string) int {
	hours, minutes, _ := strings.Cut(clock, ":")
	h, _ := strconv.Atoi(hours)
	m, _ := strconv.Atoi(minutes)
	return h*60 + m
}

// attendanceOf works out the limit for a course that meets once a week in slot.
func attendanceOf(slot Slot, absentClasses int) AttendanceSummary {
	hours := float64(minutesOf(slot.EndTime)-minutesOf(slot.StartTime)) / 60
	limit := int(math.Floor(hours*semesterWeeks*absenceShare + 1e-9))
	absent := hours * float64(absentClasses)
	summary := AttendanceSummary{
		HoursPerWeek: roundTo(hours, 2),
		AbsentHours:  roundTo(absent, 2),
		LimitHours:   limit,
		HoursLeft:    roundTo(float64(limit)-absent, 2),
		Status:       "ok",
	}
	switch {
	case absent > float64(limit):
		summary.Status = "over"
	case absent > 0 && absent*2 >= float64(limit):
		summary.Status = "warning"
	}
	return summary
}

// AttendanceRisk is a student who has used half of the absence limit or more.
type AttendanceRisk struct {
	StudentID     string            `json:"student_id"`
	FullName      string            `json:"full_name" i18n:"name"`
	CourseCode    string            `json:"course_code"`
	Title         string            `json:"title" i18n:"name"`
	ClassesAbsent int               `json:"classes_absent"`
	StartTime     string            `json:"-"`
	EndTime       string            `json:"-"`
	Attendance    AttendanceSummary `json:"attendance" db:"-"`
}

// getAttendanceReport lists the students at risk in all running courses, the ones
// over the limit first, then by the hours they have left.
func (s *Server) getAttendanceReport(c *call) (any, error) {
	return attendanceRisks(c.ctx(), s.db)
}

// attendanceRisks is the report of students at risk, for the page and the CSV file.
// Only missed classes are read (an index keeps them apart): a student who has missed
// nothing cannot be at risk, and most marks of a term are "present".
func attendanceRisks(ctx context.Context, q querier) ([]AttendanceRisk, error) {
	rows, err := queryAll[AttendanceRisk](ctx, q, `
		SELECT e.student_id, st.full_name, e.course_code, co.title, COUNT(*)::int AS classes_absent,
		       to_char(co.start_time, 'HH24:MI') AS start_time, to_char(co.end_time, 'HH24:MI') AS end_time
		FROM attendance a
		JOIN enrollment e ON e.enrollment_id = a.enrollment_id
		JOIN student st ON st.student_id = e.student_id
		JOIN course co ON co.course_code = e.course_code
		WHERE NOT a.present AND e.status = 'Confirmed'
		GROUP BY e.enrollment_id, st.full_name, co.title, co.start_time, co.end_time`)
	if err != nil {
		return nil, err
	}
	risks := []AttendanceRisk{}
	for _, row := range rows {
		row.Attendance = attendanceOf(Slot{StartTime: row.StartTime, EndTime: row.EndTime}, row.ClassesAbsent)
		if row.Attendance.Status != "ok" {
			risks = append(risks, row)
		}
	}
	slices.SortStableFunc(risks, func(a, b AttendanceRisk) int {
		if overA, overB := a.Attendance.Status == "over", b.Attendance.Status == "over"; overA != overB {
			return boolOrder(overB) - boolOrder(overA)
		}
		switch {
		case a.Attendance.HoursLeft < b.Attendance.HoursLeft:
			return -1
		case a.Attendance.HoursLeft > b.Attendance.HoursLeft:
			return 1
		}
		return strings.Compare(a.StudentID+a.CourseCode, b.StudentID+b.CourseCode)
	})
	return risks, nil
}
