package api

import (
	"slices"
	"strings"
)

// The rooms of one day as a timetable: every room with the lessons it has that day.
// The page draws it as tiles of free rooms and as a timeline of rooms against
// hours, so a free hour can be seen at a glance instead of being asked for.

// RoomLesson is one lesson in a room.
type RoomLesson struct {
	Room       string `json:"-"`
	CourseCode string `json:"course_code"`
	Title      string `json:"title" i18n:"name"`
	StartTime  string `json:"start_time"`
	EndTime    string `json:"end_time"`
}

// RoomDay is one room and its lessons on the day, earliest first.
type RoomDay struct {
	Room     string       `json:"room" i18n:"room"`
	Building string       `json:"building" i18n:"name"`
	Lessons  []RoomLesson `json:"lessons"`
}

// roomDayQuery reads the lessons of one day. Like roomUseQuery, a course made in
// this portal has no lessons of its own and uses its weekly slot.
const roomDayQuery = `
	SELECT l.room, l.course_code, COALESCE(c.title, '') AS title,
	       to_char(l.start_time, 'HH24:MI') AS start_time, to_char(l.end_time, 'HH24:MI') AS end_time
	FROM course_lesson l LEFT JOIN course c ON c.course_code = l.course_code
	WHERE l.room <> '' AND l.day_of_week = $1
	UNION ALL
	SELECT c.room, c.course_code, c.title, to_char(c.start_time, 'HH24:MI'), to_char(c.end_time, 'HH24:MI')
	FROM course c
	WHERE c.room <> '' AND c.day_of_week = $1
	  AND NOT EXISTS (SELECT 1 FROM course_lesson l WHERE l.course_code = c.course_code)`

// buildingOf takes the building from a room name: "203 (Корпус №2, ул.Казыбек би 168Б)"
// is in "Корпус №2, ул.Казыбек би 168Б". A room without one is in the main building.
func buildingOf(room string) string {
	open := strings.Index(room, "(")
	if open < 0 || !strings.HasSuffix(room, ")") {
		return ""
	}
	return strings.TrimSpace(room[open+1 : len(room)-1])
}

func (s *Server) getRoomDay(c *call) (any, error) {
	day := c.r.URL.Query().Get("day")
	if !slices.Contains(weekDays, day) {
		return nil, badRequest("Day must be one of Mon, Tue, Wed, Thu, Fri, Sat, Sun.")
	}
	// Every room that has a lesson on any day is listed, so a room that is free
	// the whole day shows up as free instead of missing.
	uses, err := queryAll[roomUse](c.ctx(), s.db, roomUseQuery)
	if err != nil {
		return nil, err
	}
	lessons, err := queryAll[RoomLesson](c.ctx(), s.db, roomDayQuery, day)
	if err != nil {
		return nil, err
	}
	byRoom := map[string]*RoomDay{}
	for _, use := range uses {
		room := strings.TrimSpace(use.Room)
		if room == "" || isOnlineRoom(room) || byRoom[room] != nil {
			continue
		}
		byRoom[room] = &RoomDay{Room: room, Building: buildingOf(room), Lessons: []RoomLesson{}}
	}
	for _, lesson := range lessons {
		if found := byRoom[strings.TrimSpace(lesson.Room)]; found != nil {
			found.Lessons = append(found.Lessons, lesson)
		}
	}
	rooms := make([]RoomDay, 0, len(byRoom))
	for _, room := range byRoom {
		slices.SortFunc(room.Lessons, func(a, b RoomLesson) int { return strings.Compare(a.StartTime, b.StartTime) })
		rooms = append(rooms, *room)
	}
	slices.SortFunc(rooms, func(a, b RoomDay) int { return roomOrder(a.Room, b.Room) })
	return map[string]any{"day_of_week": day, "rooms": rooms}, nil
}
