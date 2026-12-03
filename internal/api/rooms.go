package api

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"
)

// Free rooms and an instructor's week, from the real schedule of WSP. WSP itself
// cannot answer "which room is free on Thursday from 14 to 16" or "where is this
// teacher now", and these are the questions instructors and the office ask.
// Students do not get these pages: they are for staff.

// onlineRoomWords mark rooms that are not rooms: online classes and platforms.
var onlineRoomWords = []string{"unix", "coursera", "online", "онлайн", "offline", "оффлайн", "zoom", "teams",
	"дистанц", "платформ"}

// sportRoomWords mark gyms and sport halls: a free gym is no place for a class.
var sportRoomWords = []string{"дмис", "офп", "бокс", "борьб", "футбол", "волейбол", "баскетбол", "тренажер",
	"тренажёр", "танц", "теннис", "плаван", "фитнес", "шахмат", "gym"}

// isOnlineRoom tells rooms that cannot host a class: online platforms and sport halls.
func isOnlineRoom(room string) bool {
	lower := strings.ToLower(room)
	for _, word := range append(onlineRoomWords, sportRoomWords...) {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

// roomUse is one weekly lesson in one room.
type roomUse struct {
	Room string
	Slot
}

// A course from WSP has its lessons in course_lesson; a course made here has only
// its weekly slot, so that slot is used instead.
const roomUseQuery = `
	SELECT room, day_of_week, to_char(start_time, 'HH24:MI') AS start_time, to_char(end_time, 'HH24:MI') AS end_time
	FROM course_lesson WHERE room <> ''
	UNION ALL
	SELECT c.room, c.day_of_week, to_char(c.start_time, 'HH24:MI'), to_char(c.end_time, 'HH24:MI')
	FROM course c
	WHERE c.room <> '' AND NOT EXISTS (SELECT 1 FROM course_lesson l WHERE l.course_code = c.course_code)`

// FreeRoom is a room with no lesson in the asked time.
type FreeRoom struct {
	Room           string `json:"room" i18n:"room"`
	FreeUntil      string `json:"free_until"` // the next lesson that day; "" means free to the end of the day
	LessonsThatDay int    `json:"lessons_that_day"`
}

// roomOrder puts rooms in natural order: 2, 105, 301, then names.
func roomOrder(a, b string) int {
	numberOf := func(room string) (int, bool) {
		digits := strings.TrimRightFunc(room, func(r rune) bool { return !unicode.IsDigit(r) })
		n, err := strconv.Atoi(digits)
		return n, err == nil && digits == room
	}
	na, okA := numberOf(a)
	nb, okB := numberOf(b)
	switch {
	case okA && okB:
		return na - nb
	case okA != okB:
		return boolOrder(okB) - boolOrder(okA)
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

func (s *Server) getFreeRooms(c *call) (any, error) {
	query := c.r.URL.Query()
	asked := Slot{DayOfWeek: query.Get("day"), StartTime: query.Get("start"), EndTime: query.Get("end")}
	if err := validateTimeSlot(asked); err != nil {
		return nil, err
	}
	uses, err := queryAll[roomUse](c.ctx(), s.db, roomUseQuery)
	if err != nil {
		return nil, err
	}
	byRoom := map[string][]Slot{}
	for _, use := range uses {
		room := strings.TrimSpace(use.Room)
		if room == "" || isOnlineRoom(room) {
			continue
		}
		byRoom[room] = append(byRoom[room], use.Slot)
	}

	free := []FreeRoom{}
	for room, slots := range byRoom {
		busy := false
		result := FreeRoom{Room: room}
		for _, slot := range slots {
			if slot.DayOfWeek != asked.DayOfWeek {
				continue
			}
			result.LessonsThatDay++
			if slotsOverlap(slot, asked) {
				busy = true
			}
			if slot.StartTime >= asked.EndTime && (result.FreeUntil == "" || slot.StartTime < result.FreeUntil) {
				result.FreeUntil = slot.StartTime
			}
		}
		if !busy {
			free = append(free, result)
		}
	}
	slices.SortFunc(free, func(a, b FreeRoom) int { return roomOrder(a.Room, b.Room) })
	return map[string]any{"day_of_week": asked.DayOfWeek, "start_time": asked.StartTime, "end_time": asked.EndTime,
		"known_rooms": len(byRoom), "free": free}, nil
}

// TeacherLesson is one weekly lesson of an instructor.
type TeacherLesson struct {
	CourseCode string `json:"course_code"`
	Title      string `json:"title" i18n:"name"`
	Kind       string `json:"kind"`
	Room       string `json:"room" i18n:"room"`
	Slot
}

// getInstructorSchedule returns the week of an instructor, and which lesson is
// going on now and which comes next, by the university's clock.
func (s *Server) getInstructorSchedule(c *call) (any, error) {
	id, err := c.id()
	if err != nil {
		return nil, err
	}
	ctx := c.ctx()
	instructor, err := queryOne[InstructorHit](ctx, s.db, `
		SELECT i.instructor_id, i.full_name, i.department,
		       (SELECT COUNT(*)::int FROM course c WHERE c.instructor_id = i.instructor_id) AS courses
		FROM instructor i WHERE i.instructor_id = $1`, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notFound("That instructor was not found.")
	}
	if err != nil {
		return nil, err
	}
	lessons, err := queryAll[TeacherLesson](ctx, s.db, `
		SELECT * FROM (
			SELECT l.course_code, co.title, l.kind, l.room, l.day_of_week,
			       to_char(l.start_time, 'HH24:MI') AS start_time, to_char(l.end_time, 'HH24:MI') AS end_time
			FROM course_lesson l JOIN course co ON co.course_code = l.course_code
			WHERE l.instructor_id = $1
			UNION ALL
			SELECT c.course_code, c.title, 'Class', c.room, c.day_of_week,
			       to_char(c.start_time, 'HH24:MI'), to_char(c.end_time, 'HH24:MI')
			FROM course c
			WHERE c.instructor_id = $1 AND NOT EXISTS (SELECT 1 FROM course_lesson l WHERE l.course_code = c.course_code)
		) week
		ORDER BY array_position($2::text[], day_of_week::text), start_time, course_code`, id, weekDays)
	if err != nil {
		return nil, err
	}

	now := s.now()
	today := weekDays[(int(now.Weekday())+6)%7] // Go counts from Sunday, the week here starts on Monday
	clock := now.Format("15:04")
	var current, next *int
	position := func(lesson TeacherLesson) int {
		return slices.Index(weekDays, lesson.DayOfWeek)*24*60 + minutesOf(lesson.StartTime)
	}
	nowPosition := slices.Index(weekDays, today)*24*60 + minutesOf(clock)
	for i, lesson := range lessons {
		if lesson.DayOfWeek == today && lesson.StartTime <= clock && clock < lesson.EndTime && current == nil {
			current = &i
		}
		if position(lesson) > nowPosition && next == nil {
			next = &i
		}
	}
	if next == nil && len(lessons) > 0 {
		first := 0 // the week starts again
		next = &first
	}
	return map[string]any{"instructor": instructor, "lessons": lessons, "now": current, "next": next,
		"today": today, "clock": clock}, nil
}
