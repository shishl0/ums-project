package api

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// The university med center: a student books an appointment with a doctor, the
// psychologist or the nurse, and the registrar's office, which works as the front
// desk, sees the appointments of a day and marks them done or cancels them.
//
// Every time is Almaty time, and it travels as "YYYY-MM-DDTHH:MM" text both ways:
// the list of slots gives starts_at in this form, and the page sends it back as
// it is. So the time zone of a browser can never move an appointment.
//
// The database keeps the two most important rules even if this code had a bug:
// one booked appointment per specialist and start time, and one per student and
// start time (partial unique indexes in schema.sql).

const (
	medTimeLayout = "2006-01-02T15:04" // every time of this API
	medDateLayout = "2006-01-02"
	medDaysAhead  = 14 // the last day that can be booked is today + 14 days
	medMaxBooked  = 3  // booked appointments a student may hold at once
)

// MedSpecialist is a doctor, a psychologist or a nurse of the med center.
type MedSpecialist struct {
	SpecialistID int      `json:"specialist_id"`
	FullName     string   `json:"full_name" i18n:"name"`
	Specialty    string   `json:"specialty"`
	Room         string   `json:"room" i18n:"room"`
	WorkDays     []string `json:"work_days"` // Mon, Tue...
	StartTime    string   `json:"start_time"`
	EndTime      string   `json:"end_time"`
	SlotMinutes  int      `json:"slot_minutes"` // the length of one visit
}

const medSpecialistColumns = `
	SELECT specialist_id, full_name, specialty, room, work_days,
	       to_char(start_time, 'HH24:MI') AS start_time, to_char(end_time, 'HH24:MI') AS end_time, slot_minutes
	FROM med_specialist`

// MedSlot is one possible visit on a day.
type MedSlot struct {
	StartsAt  string `json:"starts_at"` // what POST /api/med/appointments takes
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time"`
	State     string `json:"state"` // free, taken, mine (the student is busy then) or past
	Free      bool   `json:"free"`
}

// MedAppointment is one visit of a student to a specialist.
type MedAppointment struct {
	AppointmentID  int       `json:"appointment_id"`
	SpecialistID   int       `json:"specialist_id"`
	SpecialistName string    `json:"specialist_name" i18n:"name"`
	Specialty      string    `json:"specialty"`
	Room           string    `json:"room" i18n:"room"`
	SlotMinutes    int       `json:"slot_minutes"`
	StudentID      string    `json:"student_id"`
	StudentName    string    `json:"student_name" i18n:"name"`
	Start          time.Time `json:"-" db:"starts_at"`
	Reason         string    `json:"reason"`
	Status         string    `json:"status"` // Booked, Cancelled or Done
	CreatedAt      time.Time `json:"created_at"`

	// The Almaty time of the visit, so the page needs no time zone.
	StartsAt  string `json:"starts_at" db:"-"` // 2026-11-09T10:00
	Date      string `json:"date" db:"-"`
	DayOfWeek string `json:"day_of_week" db:"-"`
	StartTime string `json:"start_time" db:"-"`
	EndTime   string `json:"end_time" db:"-"`
	// What the person who asked may do now, by the university's clock.
	Upcoming    bool `json:"upcoming" db:"-"` // it has not started yet
	CanCancel   bool `json:"can_cancel" db:"-"`
	CanMarkDone bool `json:"can_mark_done" db:"-"`
}

const medAppointmentColumns = `
	SELECT a.appointment_id, a.specialist_id, sp.full_name AS specialist_name, sp.specialty, sp.room,
	       sp.slot_minutes, a.student_id, st.full_name AS student_name, a.starts_at, a.reason, a.status, a.created_at
	FROM med_appointment a
	JOIN med_specialist sp ON sp.specialist_id = a.specialist_id
	JOIN student st ON st.student_id = a.student_id`

// fill writes the Almaty times and what user may do with the appointment at now.
func (a *MedAppointment) fill(user *User, now time.Time) {
	start := a.Start.In(almaty)
	a.StartsAt = start.Format(medTimeLayout)
	a.Date = start.Format(medDateLayout)
	a.DayOfWeek = start.Format("Mon")
	a.StartTime = start.Format("15:04")
	a.EndTime = start.Add(time.Duration(a.SlotMinutes) * time.Minute).Format("15:04")
	a.Upcoming = start.After(now)
	booked := a.Status == "Booked"
	switch user.Role {
	case "registrar":
		a.CanCancel = booked
		a.CanMarkDone = booked && !start.After(now)
	case "student":
		a.CanCancel = booked && now.Before(start) // until the appointment starts
	}
}

// medPeriod is the time a booked appointment holds: from its start for one slot.
type medPeriod struct {
	FullName string
	StartsAt time.Time
	EndsAt   time.Time
}

// medPeriodQuery finds booked appointments that overlap the time from $1 to $2.
// Visits that only touch (one ends at 10:20, the next starts at 10:20) do not overlap.
const medPeriodQuery = `
	SELECT sp.full_name, a.starts_at, a.starts_at + make_interval(mins => sp.slot_minutes) AS ends_at
	FROM med_appointment a JOIN med_specialist sp ON sp.specialist_id = a.specialist_id
	WHERE a.status = 'Booked' AND a.starts_at < $2 AND a.starts_at + make_interval(mins => sp.slot_minutes) > $1`

func medOverlapsAny(periods []medPeriod, start, end time.Time) bool {
	return slices.ContainsFunc(periods, func(p medPeriod) bool { return p.StartsAt.Before(end) && start.Before(p.EndsAt) })
}

// medMidnight is the start of the Almaty day of t.
func medMidnight(t time.Time) time.Time {
	year, month, day := t.In(almaty).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, almaty)
}

// medLastDay is the last day that can be booked at now.
func medLastDay(now time.Time) time.Time {
	return medMidnight(now).AddDate(0, 0, medDaysAhead)
}

// medSpecialistID reads the id of a specialist from the address.
func medSpecialistID(text string) (int, error) {
	id, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || id <= 0 {
		return 0, badRequest("Please choose a specialist.")
	}
	return id, nil
}

// medDay reads a date such as 2026-11-09 as the start of that day in Almaty.
func medDay(text string) (time.Time, error) {
	day, err := time.ParseInLocation(medDateLayout, strings.TrimSpace(text), almaty)
	if err != nil {
		return time.Time{}, badRequest("Please choose a date in the format YYYY-MM-DD.")
	}
	return day, nil
}

func findMedSpecialist(ctx context.Context, q querier, id int, forUpdate bool) (MedSpecialist, error) {
	query := medSpecialistColumns + ` WHERE specialist_id = $1`
	if forUpdate {
		query += ` FOR UPDATE`
	}
	specialist, err := queryOne[MedSpecialist](ctx, q, query, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return MedSpecialist{}, notFound("That specialist was not found.")
	}
	return specialist, err
}

func findMedAppointment(ctx context.Context, q querier, id int, forUpdate bool) (MedAppointment, error) {
	query := medAppointmentColumns + ` WHERE a.appointment_id = $1`
	if forUpdate {
		query += ` FOR UPDATE OF a`
	}
	appointment, err := queryOne[MedAppointment](ctx, q, query, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return MedAppointment{}, notFound("That appointment was not found.")
	}
	return appointment, err
}

// ---------- The rules of a booking ----------

// The check functions return the problem as text, or "" when there is none.

// checkMedWindow: an appointment starts in the future, at most medDaysAhead days ahead.
func checkMedWindow(start, now time.Time) string {
	if !start.After(now) {
		return "This time has already passed. Please choose a later one."
	}
	if last := medLastDay(now); !start.Before(last.AddDate(0, 0, 1)) {
		return fmt.Sprintf("Appointments can be booked at most %d days ahead: the last day is %s.",
			medDaysAhead, last.Format(medDateLayout))
	}
	return ""
}

// checkMedWorkingDay: the specialist sees patients on that day of the week.
func checkMedWorkingDay(specialist MedSpecialist, day time.Time) string {
	weekDay := day.In(almaty).Format("Mon")
	if !slices.Contains(specialist.WorkDays, weekDay) {
		return fmt.Sprintf("The specialist does not work on this day (%s).", weekDay)
	}
	return ""
}

// checkMedSlotTime: the start is one of the specialist's slots, on a working day,
// inside the working hours and on the grid of the slot length.
func checkMedSlotTime(specialist MedSpecialist, start time.Time) string {
	if problem := checkMedWorkingDay(specialist, start); problem != "" {
		return problem
	}
	local := start.In(almaty)
	minute := local.Hour()*60 + local.Minute()
	from, until := minutesOf(specialist.StartTime), minutesOf(specialist.EndTime)
	if minute < from || minute+specialist.SlotMinutes > until {
		return fmt.Sprintf("This time is outside the working hours (%s-%s).", specialist.StartTime, specialist.EndTime)
	}
	if (minute-from)%specialist.SlotMinutes != 0 {
		return fmt.Sprintf("Please choose a time from the list: appointments start every %d minutes from %s.",
			specialist.SlotMinutes, specialist.StartTime)
	}
	return ""
}

// checkMedLimits: one booked appointment with a specialist, and medMaxBooked in all.
// Only appointments that have not started count: once its time has passed, a visit
// does not hold the student back, even before the desk marks it done.
func checkMedLimits(ctx context.Context, q querier, studentID string, specialist MedSpecialist, now time.Time) (string, error) {
	type booking struct {
		SpecialistID int
		StartsAt     time.Time
	}
	upcoming, err := queryAll[booking](ctx, q, `
		SELECT specialist_id, starts_at FROM med_appointment
		WHERE student_id = $1 AND status = 'Booked' AND starts_at > $2
		ORDER BY starts_at`, studentID, now)
	if err != nil {
		return "", err
	}
	for _, other := range upcoming {
		if other.SpecialistID == specialist.SpecialistID {
			return fmt.Sprintf("You already have an appointment with %s on %s. Cancel it first to choose another time.",
				specialist.FullName, other.StartsAt.In(almaty).Format("2006-01-02 15:04")), nil
		}
	}
	if len(upcoming) >= medMaxBooked {
		return fmt.Sprintf("You can have at most %d booked appointments at a time. Cancel one to book another.", medMaxBooked), nil
	}
	return "", nil
}

// checkMedSlotFree: nobody else has booked the specialist at this time.
func checkMedSlotFree(ctx context.Context, q querier, specialist MedSpecialist, start, end time.Time) (string, error) {
	var taken bool
	err := q.QueryRow(ctx, `SELECT EXISTS (`+medPeriodQuery+` AND a.specialist_id = $3)`,
		start, end, specialist.SpecialistID).Scan(&taken)
	if err != nil || !taken {
		return "", err
	}
	return "This time is already taken. Please choose another one.", nil
}

// checkMedStudentFree: the student has no other appointment at this time, with
// any specialist. Visits of different lengths can overlap without the same start.
func checkMedStudentFree(ctx context.Context, q querier, studentID string, start, end time.Time) (string, error) {
	other, err := queryAll[medPeriod](ctx, q, medPeriodQuery+` AND a.student_id = $3 ORDER BY a.starts_at LIMIT 1`,
		start, end, studentID)
	if err != nil || len(other) == 0 {
		return "", err
	}
	return fmt.Sprintf("You already have an appointment at this time (%s, %s).", namesOf(ctx).name(other[0].FullName),
		other[0].StartsAt.In(almaty).Format("15:04")+"-"+other[0].EndsAt.In(almaty).Format("15:04")), nil
}

// medUniqueMessages explain the unique indexes of med_appointment. The row locks of
// bookMedAppointment already keep two bookings apart; the indexes are the last guard.
var medUniqueMessages = map[string]string{
	"med_one_booking_per_specialist_time": "This time is already taken. Please choose another one.",
	"med_one_booking_per_student_time":    "You already have another appointment at this time.",
}

func medFriendlyError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		if message, known := medUniqueMessages[pgErr.ConstraintName]; known {
			return conflict(message)
		}
	}
	return err
}

// ---------- Handlers ----------

func (s *Server) getMedSpecialists(c *call) (any, error) {
	return queryAll[MedSpecialist](c.ctx(), s.db, medSpecialistColumns+` ORDER BY specialist_id`)
}

// getMedSlots lists the slots of a specialist on a day (?date=, today by default),
// each free, taken or past. A student also sees "mine" where they are busy already.
// A day the specialist does not work, or one too far ahead, has no slots and a reason.
func (s *Server) getMedSlots(c *call) (any, error) {
	query := c.r.URL.Query()
	id, err := medSpecialistID(query.Get("specialist"))
	if err != nil {
		return nil, err
	}
	ctx := c.ctx()
	specialist, err := findMedSpecialist(ctx, s.db, id, false)
	if err != nil {
		return nil, err
	}
	now := s.now()
	today, lastDay := medMidnight(now), medLastDay(now)
	day := today
	if text := query.Get("date"); text != "" {
		if day, err = medDay(text); err != nil {
			return nil, err
		}
	}
	reason := checkMedWorkingDay(specialist, day)
	if day.After(lastDay) {
		reason = checkMedWindow(day, now)
	}
	slots := []MedSlot{}
	if reason == "" {
		var studentID *string
		if c.user.Role == "student" {
			studentID = c.user.StudentID
		}
		if slots, err = s.medSlotsOf(ctx, specialist, day, now, studentID); err != nil {
			return nil, err
		}
	}
	return map[string]any{"specialist": specialist, "date": day.Format(medDateLayout), "day_of_week": day.Format("Mon"),
		"today": today.Format(medDateLayout), "last_day": lastDay.Format(medDateLayout),
		"slots": slots, "reason": translate(c.lang(), reason)}, nil
}

func (s *Server) medSlotsOf(ctx context.Context, specialist MedSpecialist, day, now time.Time, studentID *string) ([]MedSlot, error) {
	next := day.AddDate(0, 0, 1)
	taken, err := queryAll[medPeriod](ctx, s.db, medPeriodQuery+` AND a.specialist_id = $3`, day, next, specialist.SpecialistID)
	if err != nil {
		return nil, err
	}
	busy := []medPeriod{}
	if studentID != nil {
		if busy, err = queryAll[medPeriod](ctx, s.db, medPeriodQuery+` AND a.student_id = $3`, day, next, *studentID); err != nil {
			return nil, err
		}
	}
	length := time.Duration(specialist.SlotMinutes) * time.Minute
	from := day.Add(time.Duration(minutesOf(specialist.StartTime)) * time.Minute)
	until := day.Add(time.Duration(minutesOf(specialist.EndTime)) * time.Minute)
	slots := []MedSlot{}
	for start := from; !start.Add(length).After(until); start = start.Add(length) {
		end := start.Add(length)
		slot := MedSlot{StartsAt: start.Format(medTimeLayout), StartTime: start.Format("15:04"),
			EndTime: end.Format("15:04"), State: "free"}
		switch {
		case !start.After(now): // a slot that has started is not free any more
			slot.State = "past"
		case medOverlapsAny(busy, start, end):
			slot.State = "mine"
		case medOverlapsAny(taken, start, end):
			slot.State = "taken"
		}
		slot.Free = slot.State == "free"
		slots = append(slots, slot)
	}
	return slots, nil
}

// getMedAppointments: a student gets their own appointments, the office all of them.
// ?date=2026-11-09 keeps one Almaty day, ?specialist=2 one specialist.
func (s *Server) getMedAppointments(c *call) (any, error) {
	query := c.r.URL.Query()
	ctx := c.ctx()
	studentID := ""
	if c.user.Role == "student" {
		studentID = *c.user.StudentID
	}
	specialistID := 0
	if text := query.Get("specialist"); text != "" {
		id, err := medSpecialistID(text)
		if err != nil {
			return nil, err
		}
		if _, err := findMedSpecialist(ctx, s.db, id, false); err != nil {
			return nil, err
		}
		specialistID = id
	}
	var from, until *time.Time
	if text := query.Get("date"); text != "" {
		day, err := medDay(text)
		if err != nil {
			return nil, err
		}
		next := day.AddDate(0, 0, 1)
		from, until = &day, &next
	}
	appointments, err := queryAll[MedAppointment](ctx, s.db, medAppointmentColumns+`
		WHERE ($1 = '' OR a.student_id = $1) AND ($2 = 0 OR a.specialist_id = $2)
		  AND ($3::timestamptz IS NULL OR a.starts_at >= $3) AND ($4::timestamptz IS NULL OR a.starts_at < $4)
		ORDER BY a.starts_at, sp.full_name, a.appointment_id`, studentID, specialistID, from, until)
	if err != nil {
		return nil, err
	}
	now := s.now()
	for i := range appointments {
		appointments[i].fill(c.user, now)
	}
	return appointments, nil
}

// bookMedAppointment books a visit for the signed-in student. The body is
// {"specialist_id": 2, "starts_at": "2026-11-09T10:00", "reason": "..."}, with
// starts_at in Almaty time, as the list of slots gives it.
//
// Like enroll, it is one transaction with row locks: first the student, then the
// specialist, always in this order. The lock on the student keeps two bookings of
// one student apart (the limits, the overlap), the lock on the specialist two
// bookings of one slot.
func (s *Server) bookMedAppointment(c *call) (any, error) {
	var in struct {
		SpecialistID int    `json:"specialist_id"`
		StartsAt     string `json:"starts_at"`
		Reason       string `json:"reason"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	if in.SpecialistID <= 0 {
		return nil, badRequest("Please choose a specialist.")
	}
	// Written back, the time must be the same text: Go would also read 9:00 as 09:00.
	text := strings.TrimSpace(in.StartsAt)
	start, err := time.ParseInLocation(medTimeLayout, text, almaty)
	if err != nil || start.Format(medTimeLayout) != text {
		return nil, badRequest("The time must be in the format YYYY-MM-DDTHH:MM (Almaty time).")
	}
	reason := strings.TrimSpace(in.Reason)
	if err := requireLength(reason, "Reason", 300); err != nil {
		return nil, err
	}

	studentID := *c.user.StudentID
	ctx := c.ctx()
	now := s.now()
	var saved MedAppointment
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		var locked string
		if err := tx.QueryRow(ctx, `SELECT student_id FROM student WHERE student_id = $1 FOR UPDATE`, studentID).Scan(&locked); err != nil {
			return err
		}
		specialist, err := findMedSpecialist(ctx, tx, in.SpecialistID, true)
		if err != nil {
			return err
		}
		if problem := checkMedWindow(start, now); problem != "" {
			return badRequest(problem)
		}
		if problem := checkMedSlotTime(specialist, start); problem != "" {
			return badRequest(problem)
		}
		end := start.Add(time.Duration(specialist.SlotMinutes) * time.Minute)
		problem, err := checkMedLimits(ctx, tx, studentID, specialist, now)
		if err == nil && problem == "" {
			problem, err = checkMedSlotFree(ctx, tx, specialist, start, end)
		}
		if err == nil && problem == "" {
			problem, err = checkMedStudentFree(ctx, tx, studentID, start, end)
		}
		if err != nil {
			return err
		}
		if problem != "" {
			return conflict(problem)
		}
		var id int
		err = tx.QueryRow(ctx, `INSERT INTO med_appointment (specialist_id, student_id, starts_at, reason)
			VALUES ($1, $2, $3, $4) RETURNING appointment_id`, specialist.SpecialistID, studentID, start, reason).Scan(&id)
		if err != nil {
			return err
		}
		saved, err = findMedAppointment(ctx, tx, id, false)
		return err
	})
	if err != nil {
		return nil, medFriendlyError(err)
	}
	saved.fill(c.user, now)
	return saved, nil
}

// medLogDetails is one appointment in the activity log.
func medLogDetails(a MedAppointment) string {
	return fmt.Sprintf("#%d %s %s, %s, %s", a.AppointmentID, a.StudentID, a.StudentName, a.SpecialistName,
		a.Start.In(almaty).Format("2006-01-02 15:04"))
}

// cancelMedAppointment frees the time of a booked appointment. A student cancels
// their own until it starts, also one booked a minute ago for the next free time;
// later only the desk can, and the desk may cancel any booked appointment.
func (s *Server) cancelMedAppointment(c *call) (any, error) {
	return s.changeMedAppointment(c, func(ctx context.Context, tx pgx.Tx, appointment MedAppointment, now time.Time) error {
		if c.user.Role == "student" && appointment.StudentID != *c.user.StudentID {
			return denied("Access denied: this is not your appointment.")
		}
		switch appointment.Status {
		case "Cancelled":
			return conflict("This appointment is already cancelled.")
		case "Done":
			return conflict("This appointment is already done.")
		}
		if c.user.Role == "student" && !now.Before(appointment.Start) {
			return conflict("It is too late to cancel online: the appointment has already started. Please contact the registrar's office.")
		}
		if _, err := tx.Exec(ctx, `UPDATE med_appointment SET status = 'Cancelled' WHERE appointment_id = $1`,
			appointment.AppointmentID); err != nil {
			return err
		}
		if c.user.Role != "registrar" {
			return nil // the activity log is the office's
		}
		return addLog(ctx, tx, c.user, "Cancel appointment", medLogDetails(appointment))
	})
}

// markMedAppointmentDone is for the desk: the student came. Only a booked
// appointment that has started can be done.
func (s *Server) markMedAppointmentDone(c *call) (any, error) {
	return s.changeMedAppointment(c, func(ctx context.Context, tx pgx.Tx, appointment MedAppointment, now time.Time) error {
		switch appointment.Status {
		case "Cancelled":
			return conflict("A cancelled appointment cannot be marked as done.")
		case "Done":
			return conflict("This appointment is already done.")
		}
		if appointment.Start.After(now) {
			return conflict("The appointment has not started yet, so it cannot be marked as done.")
		}
		if _, err := tx.Exec(ctx, `UPDATE med_appointment SET status = 'Done' WHERE appointment_id = $1`,
			appointment.AppointmentID); err != nil {
			return err
		}
		return addLog(ctx, tx, c.user, "Appointment done", medLogDetails(appointment))
	})
}

// changeMedAppointment locks the appointment of the address, runs change in the same
// transaction and answers with the appointment as it is afterwards.
func (s *Server) changeMedAppointment(c *call, change func(context.Context, pgx.Tx, MedAppointment, time.Time) error) (any, error) {
	id, err := c.id()
	if err != nil {
		return nil, err
	}
	ctx := c.ctx()
	now := s.now()
	var saved MedAppointment
	err = pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		appointment, err := findMedAppointment(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if err := change(ctx, tx, appointment, now); err != nil {
			return err
		}
		saved, err = findMedAppointment(ctx, tx, id, false)
		return err
	})
	if err != nil {
		return nil, err
	}
	saved.fill(c.user, now)
	return saved, nil
}
