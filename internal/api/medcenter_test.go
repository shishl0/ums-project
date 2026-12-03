package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Tests of the med center: the slots of a day, booking and every refusal, the
// limits, cancelling, Done, the roles, the languages and the database rules.
//
// The tests start on Friday, 2026-11-06, at 11:00 in Almaty (testNow). So today is
// Friday, the last day that can be booked is Friday 2026-11-20, and the specialists
// of seed.sql work like this:
const (
	medDoctor       = 1 // Test Doctor A, general practitioner: Mon-Fri 09:00-17:00, 20 minutes
	medDentist      = 2 // Test Doctor B, dentist: Mon, Wed, Fri 10:00-16:00, 30 minutes
	medPsychologist = 3 // Test Psychologist C: Tue, Thu 12:00-18:00, 45 minutes
	medNurse        = 4 // Test Nurse D: Mon-Sat 08:30-13:00, 15 minutes
)

// medClock is the clock of a med center test. It starts at testNow and can move.
type medClock struct{ nanos atomic.Int64 }

func (c *medClock) now() time.Time  { return time.Unix(0, c.nanos.Load()).In(almaty) }
func (c *medClock) set(t time.Time) { c.nanos.Store(t.UnixNano()) }

// medAt is a time in Almaty, for example medAt("2026-11-06", "12:00").
func medAt(day, clock string) time.Time {
	t, err := time.ParseInLocation("2006-01-02 15:04", day+" "+clock, almaty)
	if err != nil {
		panic(err)
	}
	return t
}

// newMedSite is a site with a clock the test can move, and without the example
// appointments of the seed: they are counted from the real date, not from testNow.
func newMedSite(t *testing.T) (*site, *medClock) {
	t.Helper()
	s := newSite(t)
	clock := &medClock{}
	clock.set(testNow)
	s.server.opts.Now = clock.now
	s.sql(`DELETE FROM med_appointment`)
	return s, clock
}

// medSlotsAnswer is the answer of GET /api/med/slots.
type medSlotsAnswer struct {
	Specialist MedSpecialist `json:"specialist"`
	Date       string        `json:"date"`
	DayOfWeek  string        `json:"day_of_week"`
	Today      string        `json:"today"`
	LastDay    string        `json:"last_day"`
	Reason     string        `json:"reason"`
	Slots      []MedSlot     `json:"slots"`
}

func (c *client) medBook(specialistID int, startsAt, reason string) reply {
	c.t.Helper()
	return c.post("/api/med/appointments", map[string]any{"specialist_id": specialistID, "starts_at": startsAt, "reason": reason})
}

func (c *client) medSlots(specialistID int, date string) medSlotsAnswer {
	c.t.Helper()
	return decode[medSlotsAnswer](c.get("/api/med/slots?specialist=" + itoa(specialistID) + "&date=" + date).ok())
}

func (c *client) medList(query string) []MedAppointment {
	c.t.Helper()
	return decode[[]MedAppointment](c.get("/api/med/appointments" + query).ok())
}

func (c *client) medCancel(id int) reply {
	c.t.Helper()
	return c.post("/api/med/appointments/"+itoa(id)+"/cancel", nil)
}

func (c *client) medDone(id int) reply {
	c.t.Helper()
	return c.post("/api/med/appointments/"+itoa(id)+"/done", nil)
}

// medDoIn sends a request in a language, as the page does with X-Language.
func (c *client) medDoIn(language, method, path string, body any) reply {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			c.t.Fatal(err)
		}
		reader = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, c.site.url+path, reader)
	if err != nil {
		c.t.Fatal(err)
	}
	request.Header.Set("X-Language", language)
	response, err := c.http.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return reply{t: c.t, status: response.StatusCode, body: data}
}

// medSlotStates maps the start of every slot to its state: free, taken, mine or past.
func medSlotStates(day medSlotsAnswer) map[string]string {
	states := map[string]string{}
	for _, slot := range day.Slots {
		states[slot.StartTime] = slot.State
		if slot.Free != (slot.State == "free") {
			states[slot.StartTime] = "free does not match the state"
		}
	}
	return states
}

func medCountStates(day medSlotsAnswer) map[string]int {
	counts := map[string]int{}
	for _, state := range medSlotStates(day) {
		counts[state]++
	}
	return counts
}

// ---------- Specialists and slots ----------

func TestMedSpecialistsAreForEveryone(t *testing.T) {
	s := newSite(t)
	for _, login := range []string{studentOne, instructorA, registrar} {
		specialists := decode[[]MedSpecialist](s.as(login).get("/api/med/specialists").ok())
		if len(specialists) != 4 {
			t.Fatalf("%s: %+v", login, specialists)
		}
		specialties := []string{}
		for _, specialist := range specialists {
			specialties = append(specialties, specialist.Specialty)
		}
		if strings.Join(specialties, ",") != "General practitioner,Dentist,Psychologist,Nurse" {
			t.Errorf("%v", specialties)
		}
		doctor := specialists[0]
		if doctor.FullName != "Test Doctor A" || doctor.Room != "101" || strings.Join(doctor.WorkDays, ",") != "Mon,Tue,Wed,Thu,Fri" ||
			doctor.StartTime != "09:00" || doctor.EndTime != "17:00" || doctor.SlotMinutes != 20 {
			t.Errorf("%+v", doctor)
		}
	}
	s.browser().get("/api/med/specialists").rejected("log in")
}

func TestMedSlotsOfToday(t *testing.T) {
	s, _ := newMedSite(t)
	two := s.as(studentTwo)
	day := two.medSlots(medDoctor, "2026-11-06")
	if day.Date != "2026-11-06" || day.DayOfWeek != "Fri" || day.Today != "2026-11-06" || day.LastDay != "2026-11-20" ||
		day.Reason != "" || day.Specialist.FullName != "Test Doctor A" {
		t.Errorf("%+v", day)
	}
	if len(day.Slots) != 24 {
		t.Fatalf("09:00-17:00 in 20 minutes is 24 slots, got %d", len(day.Slots))
	}
	first, last := day.Slots[0], day.Slots[23]
	if first.StartsAt != "2026-11-06T09:00" || first.StartTime != "09:00" || first.EndTime != "09:20" ||
		last.StartTime != "16:40" || last.EndTime != "17:00" {
		t.Errorf("first %+v, last %+v", first, last)
	}
	// It is 11:00: the slots until 11:00 have started, so they are not free.
	states := medSlotStates(day)
	if counts := medCountStates(day); counts["past"] != 7 || counts["free"] != 17 {
		t.Errorf("%v", counts)
	}
	if states["10:40"] != "past" || states["11:00"] != "past" || states["11:20"] != "free" {
		t.Errorf("%v", states)
	}
	// Without a date the answer is about today.
	if today := two.medSlots(medDoctor, ""); today.Date != "2026-11-06" || len(today.Slots) != 24 {
		t.Errorf("%+v", today)
	}
	// Other specialists have other lengths.
	psychologist := two.medSlots(medPsychologist, "2026-11-10")
	if len(psychologist.Slots) != 8 || psychologist.Slots[7].StartTime != "17:15" || psychologist.Slots[7].EndTime != "18:00" {
		t.Errorf("12:00-18:00 in 45 minutes: %+v", psychologist.Slots)
	}
	if nurse := two.medSlots(medNurse, "2026-11-07"); len(nurse.Slots) != 18 || nurse.Slots[0].StartTime != "08:30" {
		t.Errorf("the nurse works on Saturday, 08:30-13:00 in 15 minutes: %+v", nurse.Slots)
	}
}

func TestMedSlotsShowTakenAndMine(t *testing.T) {
	s, _ := newMedSite(t)
	two, three := s.as(studentTwo), s.as(studentThree)
	two.medBook(medDoctor, "2026-11-09T10:00", "").ok() // 10:00-10:20

	if state := medSlotStates(three.medSlots(medDoctor, "2026-11-09"))["10:00"]; state != "taken" {
		t.Errorf("another student sees %q", state)
	}
	doctor := medSlotStates(two.medSlots(medDoctor, "2026-11-09"))
	if doctor["10:00"] != "mine" || doctor["09:40"] != "free" || doctor["10:20"] != "free" {
		t.Errorf("%v", doctor)
	}
	// Student Two is busy from 10:00 to 10:20 at every specialist.
	nurse := medSlotStates(two.medSlots(medNurse, "2026-11-09"))
	if nurse["10:00"] != "mine" || nurse["10:15"] != "mine" || nurse["09:45"] != "free" || nurse["10:30"] != "free" {
		t.Errorf("%v", nurse)
	}
	// The office sees the slot taken and nothing of its own.
	office := s.as(registrar).medSlots(medDoctor, "2026-11-09")
	if states := medSlotStates(office); states["10:00"] != "taken" || medCountStates(office)["mine"] != 0 {
		t.Errorf("%v", states)
	}
}

func TestMedSlotsOnADayOff(t *testing.T) {
	s, _ := newMedSite(t)
	two := s.as(studentTwo)
	answer := two.get("/api/med/slots?specialist=1&date=2026-11-07").ok()
	saturday := decode[medSlotsAnswer](answer)
	if len(saturday.Slots) != 0 || saturday.DayOfWeek != "Sat" ||
		saturday.Reason != "The specialist does not work on this day (Sat)." {
		t.Errorf("%+v", saturday)
	}
	if !strings.Contains(string(answer.body), `"slots":[]`) {
		t.Errorf("an empty list, not null: %s", answer.body)
	}
	if monday := two.medSlots(medPsychologist, "2026-11-09"); len(monday.Slots) != 0 ||
		monday.Reason != "The specialist does not work on this day (Mon)." {
		t.Errorf("%+v", monday)
	}
}

func TestMedSlotsOnlyFourteenDaysAhead(t *testing.T) {
	s, _ := newMedSite(t)
	two := s.as(studentTwo)
	if last := two.medSlots(medDoctor, "2026-11-20"); len(last.Slots) != 24 || medCountStates(last)["free"] != 24 {
		t.Errorf("the 14th day can be booked: %+v", last)
	}
	beyond := two.medSlots(medDoctor, "2026-11-23")
	if len(beyond.Slots) != 0 || beyond.Reason != "Appointments can be booked at most 14 days ahead: the last day is 2026-11-20." {
		t.Errorf("%+v", beyond)
	}
}

func TestMedSlotsOfAPastDayAreNotFree(t *testing.T) {
	s, _ := newMedSite(t)
	if day := s.as(studentTwo).medSlots(medDoctor, "2026-11-05"); len(day.Slots) != 24 || medCountStates(day)["past"] != 24 {
		t.Errorf("%v", medCountStates(day))
	}
}

func TestMedSlotsCheckTheRequest(t *testing.T) {
	s, _ := newMedSite(t)
	two := s.as(studentTwo)
	two.get("/api/med/slots").rejected("Please choose a specialist.")
	two.get("/api/med/slots?specialist=abc").rejected("Please choose a specialist.")
	two.get("/api/med/slots?specialist=-1").rejected("Please choose a specialist.")
	if answer := two.get("/api/med/slots?specialist=99").rejected("That specialist was not found."); answer.status != http.StatusNotFound {
		t.Errorf("%d", answer.status)
	}
	if answer := two.get("/api/med/slots?specialist=1&date=2026-13-01").rejected("format YYYY-MM-DD"); answer.status != http.StatusBadRequest {
		t.Errorf("%d", answer.status)
	}
	two.get("/api/med/slots?specialist=1&date=09.11.2026").rejected("format YYYY-MM-DD")
	s.as(instructorA).get("/api/med/slots?specialist=1").rejected("Access denied")
	s.browser().get("/api/med/slots?specialist=1").rejected("log in")
}

// ---------- Booking ----------

func TestMedStudentBooksAnAppointment(t *testing.T) {
	s, _ := newMedSite(t)
	two := s.as(studentTwo)
	booked := decode[MedAppointment](two.medBook(medDentist, "2026-11-09T10:30", "  Toothache on the left  ").ok())
	if booked.SpecialistID != medDentist || booked.SpecialistName != "Test Doctor B" || booked.Specialty != "Dentist" ||
		booked.Room != "104" || booked.StudentID != studentTwo || booked.StudentName != "Test Student Two" ||
		booked.Status != "Booked" || booked.Reason != "Toothache on the left" {
		t.Errorf("%+v", booked)
	}
	if booked.StartsAt != "2026-11-09T10:30" || booked.Date != "2026-11-09" || booked.DayOfWeek != "Mon" ||
		booked.StartTime != "10:30" || booked.EndTime != "11:00" || !booked.Upcoming || !booked.CanCancel || booked.CanMarkDone {
		t.Errorf("%+v", booked)
	}
	// 10:30 in Almaty is 05:30 in UTC: the database keeps the real moment.
	if n := s.number(`SELECT COUNT(*) FROM med_appointment WHERE starts_at = '2026-11-09 05:30:00+00' AND status = 'Booked'`); n != 1 {
		t.Errorf("%d rows at that moment", n)
	}
	if mine := two.medList(""); len(mine) != 1 || mine[0].AppointmentID != booked.AppointmentID {
		t.Errorf("%+v", mine)
	}
	two.medBook(medDoctor, "2026-11-10T09:00", "").ok() // the reason is optional
}

func TestMedBookingRefusesTimesOutsideTheRules(t *testing.T) {
	s, _ := newMedSite(t)
	two := s.as(studentTwo)
	for _, test := range []struct {
		specialist int
		startsAt   string
		want       string
	}{
		{medDoctor, "2026-11-06T10:00", "This time has already passed."},
		{medDoctor, "2026-11-06T11:00", "This time has already passed."}, // it starts right now
		{medDoctor, "2026-11-23T10:00", "Appointments can be booked at most 14 days ahead: the last day is 2026-11-20."},
		{medDoctor, "2026-11-07T10:00", "The specialist does not work on this day (Sat)."},
		{medPsychologist, "2026-11-09T12:00", "The specialist does not work on this day (Mon)."},
		{medDoctor, "2026-11-09T08:40", "This time is outside the working hours (09:00-17:00)."},
		{medDoctor, "2026-11-09T16:50", "This time is outside the working hours (09:00-17:00)."}, // it would end at 17:10
		{medDoctor, "2026-11-09T17:00", "This time is outside the working hours (09:00-17:00)."},
		{medDoctor, "2026-11-09T09:10", "Please choose a time from the list: appointments start every 20 minutes from 09:00."},
		{medPsychologist, "2026-11-10T12:30", "appointments start every 45 minutes from 12:00."},
	} {
		answer := two.medBook(test.specialist, test.startsAt, "").rejected(test.want)
		if answer.status != http.StatusBadRequest {
			t.Errorf("%s: %d", test.startsAt, answer.status)
		}
	}
	if n := s.number(`SELECT COUNT(*) FROM med_appointment`); n != 0 {
		t.Errorf("a refused booking saves nothing: %d rows", n)
	}
}

func TestMedBookingChecksTheForm(t *testing.T) {
	s, _ := newMedSite(t)
	two := s.as(studentTwo)
	// Only Almaty time in one form: what the list of slots gives.
	for _, startsAt := range []string{"2026-11-09 10:00", "2026-11-09T10:00:00+05:00", "09.11.2026 10:00", "2026-11-09T9:00", ""} {
		two.medBook(medDoctor, startsAt, "").rejected("The time must be in the format YYYY-MM-DDTHH:MM (Almaty time).")
	}
	two.medBook(0, "2026-11-09T10:00", "").rejected("Please choose a specialist.")
	two.medBook(99, "2026-11-09T10:00", "").rejected("That specialist was not found.")
	two.medBook(medDoctor, "2026-11-09T10:00", strings.Repeat("a", 301)).rejected("Reason is too long: the limit is 300 characters.")
	two.post("/api/med/appointments", map[string]any{"specialist_id": "1", "starts_at": "2026-11-09T10:00"}).rejected("could not be read")
	if n := s.number(`SELECT COUNT(*) FROM med_appointment`); n != 0 {
		t.Errorf("%d rows", n)
	}
}

func TestMedBookingAcceptsTheEdges(t *testing.T) {
	s, _ := newMedSite(t)
	s.as(studentTwo).medBook(medDoctor, "2026-11-06T11:20", "").ok()   // the first free slot today
	s.as(studentThree).medBook(medDoctor, "2026-11-20T16:40", "").ok() // the last slot of the last day
	// 300 letters is the limit, also for Cyrillic letters of two bytes.
	booked := decode[MedAppointment](s.as(studentFour).medBook(medNurse, "2026-11-09T12:45", strings.Repeat("ж", 300)).ok())
	if len([]rune(booked.Reason)) != 300 || booked.EndTime != "13:00" {
		t.Errorf("%d letters, ends %s", len([]rune(booked.Reason)), booked.EndTime)
	}
}

func TestMedTakenSlotIsRefusedAndFreedByCancel(t *testing.T) {
	s, _ := newMedSite(t)
	two, three := s.as(studentTwo), s.as(studentThree)
	first := decode[MedAppointment](two.medBook(medDoctor, "2026-11-09T10:00", "").ok())
	if answer := three.medBook(medDoctor, "2026-11-09T10:00", "").rejected("This time is already taken. Please choose another one."); answer.status != http.StatusConflict {
		t.Errorf("%d", answer.status)
	}
	two.medCancel(first.AppointmentID).ok()
	if state := medSlotStates(three.medSlots(medDoctor, "2026-11-09"))["10:00"]; state != "free" {
		t.Errorf("a cancelled appointment frees its time: %q", state)
	}
	three.medBook(medDoctor, "2026-11-09T10:00", "").ok()
	// The cancelled row stays as history next to the new booking.
	if n := s.number(`SELECT COUNT(*) FROM med_appointment WHERE starts_at = '2026-11-09 10:00+05'`); n != 2 {
		t.Errorf("%d rows", n)
	}
}

func TestMedStudentIsNotInTwoPlacesAtOnce(t *testing.T) {
	s, _ := newMedSite(t)
	two := s.as(studentTwo)
	two.medBook(medDoctor, "2026-11-09T10:00", "").ok() // 10:00-10:20
	two.medBook(medDentist, "2026-11-09T10:00", "").rejected("You already have an appointment at this time (Test Doctor A, 10:00-10:20).")
	// The nurse's 10:15-10:30 does not start at 10:00, but it overlaps.
	two.medBook(medNurse, "2026-11-09T10:15", "").rejected("You already have an appointment at this time (Test Doctor A, 10:00-10:20).")
	two.medBook(medNurse, "2026-11-09T09:45", "").ok() // 09:45-10:00 only touches it
}

func TestMedOneAppointmentPerSpecialist(t *testing.T) {
	s, _ := newMedSite(t)
	two := s.as(studentTwo)
	first := decode[MedAppointment](two.medBook(medDoctor, "2026-11-09T10:00", "").ok())
	two.medBook(medDoctor, "2026-11-10T10:00", "").rejected("You already have an appointment with Test Doctor A on 2026-11-09 10:00. Cancel it first")
	two.medCancel(first.AppointmentID).ok()
	two.medBook(medDoctor, "2026-11-10T10:00", "").ok()

	// A visit whose time has passed does not count, even before the desk marks it done.
	s.sql(`INSERT INTO med_appointment (specialist_id, student_id, starts_at) VALUES (1, $1, '2026-11-05 10:00+05')`, studentThree)
	s.as(studentThree).medBook(medDoctor, "2026-11-09T10:20", "").ok()
}

func TestMedAtMostThreeBookedAppointments(t *testing.T) {
	s, _ := newMedSite(t)
	two := s.as(studentTwo)
	dentist := decode[MedAppointment](two.medBook(medDentist, "2026-11-09T10:00", "").ok())
	two.medBook(medDoctor, "2026-11-10T09:00", "").ok()
	two.medBook(medPsychologist, "2026-11-10T12:00", "").ok()
	two.medBook(medNurse, "2026-11-11T09:00", "").rejected("You can have at most 3 booked appointments at a time. Cancel one to book another.")
	two.medCancel(dentist.AppointmentID).ok()
	two.medBook(medNurse, "2026-11-11T09:00", "").ok()
}

func TestMedParallelBookingsOfOneSlot(t *testing.T) {
	s, _ := newMedSite(t)
	ids := addStudents(s, 10)
	browsers := make([]*client, len(ids))
	for i, id := range ids {
		browsers[i] = s.as(id)
	}
	var wait sync.WaitGroup
	statuses := make([]int, len(ids))
	for i := range ids {
		wait.Add(1)
		go func() {
			defer wait.Done()
			statuses[i] = browsers[i].medBook(medDoctor, "2026-11-09T10:00", "").status
		}()
	}
	wait.Wait()
	winners := 0
	for _, status := range statuses {
		if status == http.StatusOK {
			winners++
		}
	}
	if winners != 1 {
		t.Errorf("%d students got one slot", winners)
	}
	if n := s.number(`SELECT COUNT(*) FROM med_appointment WHERE status = 'Booked'`); n != 1 {
		t.Errorf("%d booked rows", n)
	}
}

func TestMedDoubleClickBooksOnce(t *testing.T) {
	s, _ := newMedSite(t)
	four := s.as(studentFour)
	var wait sync.WaitGroup
	for range 8 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			four.medBook(medDentist, "2026-11-09T10:00", "")
		}()
	}
	wait.Wait()
	if n := s.number(`SELECT COUNT(*) FROM med_appointment WHERE student_id = $1`, studentFour); n != 1 {
		t.Errorf("%d rows", n)
	}
}

// ---------- Lists ----------

func TestMedStudentSeesOnlyOwnAppointments(t *testing.T) {
	s, _ := newMedSite(t)
	two, three := s.as(studentTwo), s.as(studentThree)
	two.medBook(medDoctor, "2026-11-09T10:00", "").ok()
	three.medBook(medNurse, "2026-11-10T09:00", "").ok()
	three.medBook(medDoctor, "2026-11-09T10:20", "").ok()
	if mine := two.medList(""); len(mine) != 1 || mine[0].StudentID != studentTwo {
		t.Errorf("%+v", mine)
	}
	theirs := three.medList("")
	if len(theirs) != 2 || theirs[0].StudentID != studentThree || theirs[0].StartsAt != "2026-11-09T10:20" ||
		theirs[1].StartsAt != "2026-11-10T09:00" {
		t.Errorf("own appointments, in time order: %+v", theirs)
	}
	// A filter cannot widen the list of a student.
	if mine := two.medList("?date=2026-11-09"); len(mine) != 1 || mine[0].StudentID != studentTwo {
		t.Errorf("%+v", mine)
	}
}

func TestMedRegistrarFiltersAppointments(t *testing.T) {
	s, _ := newMedSite(t)
	s.as(studentTwo).medBook(medDoctor, "2026-11-09T10:00", "").ok()
	three := s.as(studentThree)
	three.medBook(medDentist, "2026-11-09T11:00", "").ok()
	three.medBook(medNurse, "2026-11-10T09:00", "").ok()
	// 04:00 in Almaty is still the evening before in UTC: the day is Almaty's.
	s.sql(`INSERT INTO med_appointment (specialist_id, student_id, starts_at) VALUES (4, $1, '2026-11-09 04:00+05')`, studentFour)

	office := s.as(registrar)
	if all := office.medList(""); len(all) != 4 {
		t.Errorf("%d", len(all))
	}
	monday := office.medList("?date=2026-11-09")
	if len(monday) != 3 || monday[0].StartTime != "04:00" || monday[0].StudentName != "Test Student Four" ||
		monday[1].StudentID != studentTwo || monday[2].SpecialistName != "Test Doctor B" {
		t.Errorf("%+v", monday)
	}
	if sunday := office.get("/api/med/appointments?date=2026-11-08").ok(); strings.TrimSpace(string(sunday.body)) != "[]" {
		t.Errorf("%s", sunday.body)
	}
	if dentist := office.medList("?specialist=2"); len(dentist) != 1 || dentist[0].StudentID != studentThree {
		t.Errorf("%+v", dentist)
	}
	if both := office.medList("?date=2026-11-10&specialist=4"); len(both) != 1 || both[0].StartsAt != "2026-11-10T09:00" {
		t.Errorf("%+v", both)
	}
	if none := office.medList("?date=2026-11-10&specialist=1"); len(none) != 0 {
		t.Errorf("%+v", none)
	}
	office.get("/api/med/appointments?date=tomorrow").rejected("Please choose a date in the format YYYY-MM-DD.")
	office.get("/api/med/appointments?specialist=x").rejected("Please choose a specialist.")
	office.get("/api/med/appointments?specialist=99").rejected("That specialist was not found.")
}

// ---------- Cancel and Done ----------

// medFind is the appointment with this id in a list.
func medFind(t *testing.T, list []MedAppointment, id int) MedAppointment {
	t.Helper()
	for _, appointment := range list {
		if appointment.AppointmentID == id {
			return appointment
		}
	}
	t.Fatalf("appointment %d is not in the list", id)
	return MedAppointment{}
}

func TestMedStudentCancelsUntilTheStart(t *testing.T) {
	s, clock := newMedSite(t)
	two := s.as(studentTwo)
	// The next free time, booked a minute ago, can be cancelled too.
	soon := decode[MedAppointment](two.medBook(medDoctor, "2026-11-06T11:20", "").ok()) // in 20 minutes
	if !soon.CanCancel {
		t.Error("a visit in 20 minutes can still be cancelled")
	}
	cancelled := decode[MedAppointment](two.medCancel(soon.AppointmentID).ok())
	if cancelled.Status != "Cancelled" || cancelled.CanCancel {
		t.Errorf("%+v", cancelled)
	}
	two.medCancel(soon.AppointmentID).rejected("This appointment is already cancelled.")

	appointment := decode[MedAppointment](two.medBook(medDoctor, "2026-11-06T12:00", "").ok())
	clock.set(medAt("2026-11-06", "11:59")) // a minute before
	if !medFind(t, two.medList(""), appointment.AppointmentID).CanCancel {
		t.Error("a minute before the start, the page must offer Cancel")
	}
	clock.set(medAt("2026-11-06", "12:00")) // it starts
	if medFind(t, two.medList(""), appointment.AppointmentID).CanCancel {
		t.Error("once the visit starts, the page must not offer Cancel")
	}
	two.medCancel(appointment.AppointmentID).rejected("It is too late to cancel online: the appointment has already started.")
	if !medFind(t, s.as(registrar).medList(""), appointment.AppointmentID).CanCancel {
		t.Error("the desk can still cancel")
	}
}

func TestMedStudentCannotCancelAnotherStudentsAppointment(t *testing.T) {
	s, _ := newMedSite(t)
	appointment := decode[MedAppointment](s.as(studentTwo).medBook(medDoctor, "2026-11-09T10:00", "").ok())
	three := s.as(studentThree)
	if answer := three.medCancel(appointment.AppointmentID).rejected("Access denied: this is not your appointment."); answer.status != http.StatusForbidden {
		t.Errorf("%d", answer.status)
	}
	three.medCancel(9999).rejected("That appointment was not found.")
	three.post("/api/med/appointments/abc/cancel", nil).rejected("not found")
	if n := s.number(`SELECT COUNT(*) FROM med_appointment WHERE status = 'Booked'`); n != 1 {
		t.Errorf("nothing changed, but %d booked", n)
	}
}

func TestMedRegistrarCancelsAnyBookedAppointment(t *testing.T) {
	s, clock := newMedSite(t)
	two, office := s.as(studentTwo), s.as(registrar)
	late := decode[MedAppointment](two.medBook(medDoctor, "2026-11-06T11:20", "").ok())
	clock.set(medAt("2026-11-06", "11:25")) // the visit has started
	two.medCancel(late.AppointmentID).rejected("It is too late to cancel online")
	if cancelled := decode[MedAppointment](office.medCancel(late.AppointmentID).ok()); cancelled.Status != "Cancelled" {
		t.Errorf("%+v", cancelled)
	}
	log := decode[[]LogRow](office.get("/api/registrar-log").ok())
	if log[0].Action != "Cancel appointment" || !strings.Contains(log[0].Details, studentTwo) ||
		!strings.Contains(log[0].Details, "Test Doctor A, 2026-11-06 11:20") {
		t.Errorf("%+v", log[0])
	}
	// What a student cancels alone does not go to the office's log.
	own := decode[MedAppointment](two.medBook(medNurse, "2026-11-09T09:00", "").ok())
	two.medCancel(own.AppointmentID).ok()
	if again := decode[[]LogRow](office.get("/api/registrar-log").ok()); len(again) != len(log) {
		t.Errorf("%d log rows, then %d", len(log), len(again))
	}
}

func TestMedRegistrarMarksDoneOnlyAfterTheStart(t *testing.T) {
	s, clock := newMedSite(t)
	two, office := s.as(studentTwo), s.as(registrar)
	appointment := decode[MedAppointment](two.medBook(medDoctor, "2026-11-06T12:00", "Sore throat").ok())
	if answer := office.medDone(appointment.AppointmentID).rejected("The appointment has not started yet"); answer.status != http.StatusConflict {
		t.Errorf("%d", answer.status)
	}
	if desk := office.medList("?date=2026-11-06"); desk[0].CanMarkDone || !desk[0].CanCancel {
		t.Errorf("%+v", desk[0])
	}
	two.medDone(appointment.AppointmentID).rejected("Access denied")

	clock.set(medAt("2026-11-06", "12:00")) // it starts now
	if desk := office.medList("?date=2026-11-06"); !desk[0].CanMarkDone {
		t.Errorf("%+v", desk[0])
	}
	done := decode[MedAppointment](office.medDone(appointment.AppointmentID).ok())
	if done.Status != "Done" || done.CanMarkDone || done.CanCancel || done.Upcoming {
		t.Errorf("%+v", done)
	}
	office.medDone(appointment.AppointmentID).rejected("This appointment is already done.")
	office.medCancel(appointment.AppointmentID).rejected("This appointment is already done.")
	two.medCancel(appointment.AppointmentID).rejected("This appointment is already done.")
	if log := decode[[]LogRow](office.get("/api/registrar-log").ok()); log[0].Action != "Appointment done" {
		t.Errorf("%+v", log[0])
	}

	// A cancelled appointment is never done.
	other := decode[MedAppointment](two.medBook(medNurse, "2026-11-06T12:45", "").ok())
	office.medCancel(other.AppointmentID).ok()
	office.medDone(other.AppointmentID).rejected("A cancelled appointment cannot be marked as done.")
}

// ---------- Roles, languages, the database and the seed ----------

func TestMedCenterRoles(t *testing.T) {
	s, _ := newMedSite(t)
	appointment := decode[MedAppointment](s.as(studentTwo).medBook(medDoctor, "2026-11-09T10:00", "").ok())
	teacher := s.as(instructorA)
	teacher.get("/api/med/appointments").rejected("Access denied")
	teacher.medBook(medDoctor, "2026-11-09T10:20", "").rejected("Access denied")
	teacher.medCancel(appointment.AppointmentID).rejected("Access denied")
	teacher.medDone(appointment.AppointmentID).rejected("Access denied")
	// The desk does not book for itself: students are the patients.
	s.as(registrar).medBook(medDoctor, "2026-11-09T10:20", "").rejected("Access denied")
	nobody := s.browser()
	nobody.get("/api/med/appointments").rejected("log in")
	nobody.medBook(medDoctor, "2026-11-09T10:20", "").rejected("log in")
	nobody.medCancel(appointment.AppointmentID).rejected("log in")
	if n := s.number(`SELECT COUNT(*) FROM med_appointment WHERE status = 'Booked'`); n != 1 {
		t.Errorf("%d", n)
	}
}

func TestMedCenterAnswersInRussianAndKazakh(t *testing.T) {
	s, _ := newMedSite(t)
	two := s.as(studentTwo)
	saturday := map[string]any{"specialist_id": medDoctor, "starts_at": "2026-11-07T10:00"}
	if got := two.medDoIn("ru", http.MethodPost, "/api/med/appointments", saturday).message(); got != "Специалист не принимает в этот день (Сб)." {
		t.Errorf("%q", got)
	}
	if got := two.medDoIn("kk", http.MethodPost, "/api/med/appointments", saturday).message(); got != "Маман бұл күні қабылдамайды (Сб)." {
		t.Errorf("%q", got)
	}
	far := map[string]any{"specialist_id": medDoctor, "starts_at": "2026-11-23T10:00"}
	if got := two.medDoIn("kk", http.MethodPost, "/api/med/appointments", far).message(); !strings.Contains(got, "14 күн") || !strings.Contains(got, "2026-11-20") {
		t.Errorf("%q", got)
	}
	// The reason of an empty day is translated too.
	day := decode[medSlotsAnswer](two.medDoIn("ru", http.MethodGet, "/api/med/slots?specialist=3&date=2026-11-09", nil).ok())
	if day.Reason != "Специалист не принимает в этот день (Пн)." {
		t.Errorf("%q", day.Reason)
	}
}

func TestMedDatabaseProtectsTheRules(t *testing.T) {
	s, _ := newMedSite(t)
	s.sql(`INSERT INTO med_appointment (specialist_id, student_id, starts_at) VALUES (1, '25B000101', '2026-11-09 10:00+05')`)
	for name, statement := range map[string]string{
		"one slot, two students":       `INSERT INTO med_appointment (specialist_id, student_id, starts_at) VALUES (1, '25B000102', '2026-11-09 10:00+05')`,
		"one student, two specialists": `INSERT INTO med_appointment (specialist_id, student_id, starts_at) VALUES (2, '25B000101', '2026-11-09 10:00+05')`,
		"unknown status":               `UPDATE med_appointment SET status = 'Maybe'`,
		"reason over 300 characters":   `INSERT INTO med_appointment (specialist_id, student_id, starts_at, reason) VALUES (3, '25B000103', '2026-11-10 12:00+05', repeat('a', 301))`,
		"unknown specialist":           `INSERT INTO med_appointment (specialist_id, student_id, starts_at) VALUES (99, '25B000103', '2026-11-10 12:00+05')`,
		"unknown student":              `INSERT INTO med_appointment (specialist_id, student_id, starts_at) VALUES (3, '99B999999', '2026-11-10 12:00+05')`,
		"specialist with no days":      `INSERT INTO med_specialist (full_name, specialty, work_days, start_time, end_time) VALUES ('X', 'Y', '{}', '09:00', '10:00')`,
		"specialist on a made-up day":  `INSERT INTO med_specialist (full_name, specialty, work_days, start_time, end_time) VALUES ('X', 'Y', '{Mon,Xyz}', '09:00', '10:00')`,
		"specialist ends before start": `INSERT INTO med_specialist (full_name, specialty, work_days, start_time, end_time) VALUES ('X', 'Y', '{Mon}', '10:00', '09:00')`,
		"day shorter than one visit":   `INSERT INTO med_specialist (full_name, specialty, work_days, start_time, end_time) VALUES ('X', 'Y', '{Mon}', '09:00', '09:10')`,
		"delete a busy specialist":     `DELETE FROM med_specialist WHERE specialist_id = 1`,
	} {
		if _, err := s.pool.Exec(context.Background(), statement); err == nil {
			t.Errorf("%s: the database accepted it", name)
		}
	}
	// Only Booked holds a time: after a cancellation the same time can be booked again.
	s.sql(`UPDATE med_appointment SET status = 'Cancelled'`)
	s.sql(`INSERT INTO med_appointment (specialist_id, student_id, starts_at) VALUES (1, '25B000102', '2026-11-09 10:00+05')`)
	s.sql(`INSERT INTO med_appointment (specialist_id, student_id, starts_at) VALUES (2, '25B000101', '2026-11-09 10:00+05')`)
}

func TestMedUniqueIndexesHaveClearMessages(t *testing.T) {
	s, _ := newMedSite(t)
	for index, want := range map[string]string{
		"med_one_booking_per_specialist_time": "This time is already taken.",
		"med_one_booking_per_student_time":    "You already have another appointment at this time.",
	} {
		if n := s.number(`SELECT COUNT(*) FROM pg_indexes WHERE indexname = $1`, index); n != 1 {
			t.Errorf("schema.sql has no index %s", index)
		}
		var apiErr *ApiError
		err := medFriendlyError(&pgconn.PgError{Code: "23505", ConstraintName: index})
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusConflict || !strings.HasPrefix(apiErr.Message, want) {
			t.Errorf("%s: %v", index, err)
		}
	}
	other := errors.New("connection lost")
	if medFriendlyError(other) != other {
		t.Error("other errors pass through")
	}
}

func TestMedDeletingAStudentDeletesTheirAppointments(t *testing.T) {
	s, _ := newMedSite(t)
	office := s.as(registrar)
	office.post("/api/admin/students", map[string]any{"student_id": "26B000301", "full_name": "Med Student",
		"email": "med.student@example.com", "password": "testpass123"}).ok()
	patient := s.browser()
	patient.post("/api/login", map[string]any{"login": "26B000301", "password": "testpass123"}).ok()
	patient.medBook(medDoctor, "2026-11-09T10:00", "").ok()
	office.delete("/api/admin/students/26B000301").ok()
	if n := s.number(`SELECT COUNT(*) FROM med_appointment WHERE student_id = '26B000301'`); n != 0 {
		t.Errorf("%d appointments are left", n)
	}
}

// The seed makes its example appointments from the day of the reset, so this test
// uses the real clock: they must be bookable times, in the days just ahead.
func TestMedSeedHasExampleAppointmentsThatFollowTheRules(t *testing.T) {
	s := newSite(t)
	s.server.opts.Now = time.Now
	now := time.Now()
	byID := map[int]MedSpecialist{}
	for _, specialist := range decode[[]MedSpecialist](s.as(registrar).get("/api/med/specialists").ok()) {
		byID[specialist.SpecialistID] = specialist
	}

	// The next working day always comes before the next Tuesday or Thursday afternoon.
	mine := s.as(studentOne).medList("")
	if len(mine) != 2 || mine[0].Specialty != "General practitioner" || mine[1].Specialty != "Psychologist" {
		t.Fatalf("%+v", mine)
	}
	for _, appointment := range mine {
		start, err := time.ParseInLocation(medTimeLayout, appointment.StartsAt, almaty)
		if err != nil {
			t.Fatal(err)
		}
		if appointment.Status != "Booked" || !appointment.Upcoming || !appointment.CanCancel ||
			checkMedWindow(start, now) != "" || checkMedSlotTime(byID[appointment.SpecialistID], start) != "" {
			t.Errorf("not a bookable time: %+v", appointment)
		}
		if days := medMidnight(start).Sub(medMidnight(now)).Hours() / 24; days < 1 || days > 5 {
			t.Errorf("%s is %v days ahead", appointment.StartsAt, days)
		}
	}

	// The desk's example: Student Two at the nurse today (yesterday on a Sunday), not marked yet.
	two := s.as(studentTwo).medList("")
	if len(two) != 1 || two[0].SpecialistID != medNurse || two[0].StartTime != "08:30" || two[0].Status != "Booked" {
		t.Fatalf("%+v", two)
	}
	start, _ := time.ParseInLocation(medTimeLayout, two[0].StartsAt, almaty)
	if checkMedSlotTime(byID[medNurse], start) != "" || medMidnight(now).Sub(medMidnight(start)) > 48*time.Hour {
		t.Errorf("%+v", two[0])
	}
}
