package api

import (
	"context"
	"testing"
)

type roomDayAnswer struct {
	Day   string    `json:"day_of_week"`
	Rooms []RoomDay `json:"rooms"`
}

func roomNamed(rooms []RoomDay, name string) *RoomDay {
	for i := range rooms {
		if rooms[i].Room == name {
			return &rooms[i]
		}
	}
	return nil
}

// The day timetable lists every room with its lessons of that day, earliest first,
// and lists a room that is free the whole day too.
func TestRoomDayListsEveryRoomWithItsLessons(t *testing.T) {
	s := newSite(t)
	monday := decode[roomDayAnswer](s.as(instructorA).get("/api/rooms/day?day=Mon").ok())
	if monday.Day != "Mon" {
		t.Fatalf("day %q", monday.Day)
	}
	room301 := roomNamed(monday.Rooms, "301")
	if room301 == nil || len(room301.Lessons) != 1 || room301.Lessons[0].CourseCode != "CS101" ||
		room301.Lessons[0].StartTime != "10:00" || room301.Lessons[0].EndTime != "11:30" ||
		room301.Lessons[0].Title != "Intro to Programming" {
		t.Errorf("room 301 on Monday: %+v", room301)
	}
	room412 := roomNamed(monday.Rooms, "412") // MA201 is on Tuesday: on Monday the room is free all day
	if room412 == nil || len(room412.Lessons) != 0 {
		t.Errorf("room 412 on Monday: %+v", room412)
	}
	for i := 1; i < len(monday.Rooms); i++ {
		if roomOrder(monday.Rooms[i-1].Room, monday.Rooms[i].Room) > 0 {
			t.Errorf("rooms out of order: %s before %s", monday.Rooms[i-1].Room, monday.Rooms[i].Room)
		}
	}
}

func TestRoomDayLeavesOutOnlineAndSportRooms(t *testing.T) {
	s := newSite(t)
	_, err := s.pool.Exec(context.Background(), `INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time, room, instructor_id)
		VALUES ('CS901', 'Online course', 3, 30, 'Sat', '12:00', '13:00', 'Online (Zoom)', 1),
		       ('CS902', 'Sport', 1, 30, 'Sat', '12:00', '13:00', 'Спортзал ОФП', 1),
		       ('CS903', 'Second building', 3, 30, 'Sat', '09:00', '10:00', '203 (Корпус №2, ул.Казыбек би 168Б)', 1)`)
	if err != nil {
		t.Fatal(err)
	}
	saturday := decode[roomDayAnswer](s.as(registrar).get("/api/rooms/day?day=Sat").ok())
	if roomNamed(saturday.Rooms, "Online (Zoom)") != nil || roomNamed(saturday.Rooms, "Спортзал ОФП") != nil {
		t.Error("an online class or a sport hall is listed as a room")
	}
	second := roomNamed(saturday.Rooms, "203 (Корпус №2, ул.Казыбек би 168Б)")
	if second == nil || second.Building != "Корпус №2, ул.Казыбек би 168Б" || len(second.Lessons) != 1 {
		t.Errorf("room of the second building: %+v", second)
	}
	if room := roomNamed(saturday.Rooms, "301"); room == nil || room.Building != "" {
		t.Errorf("a room without a building is in the main building: %+v", room)
	}
}

func TestRoomDayRules(t *testing.T) {
	s := newSite(t)
	s.as(registrar).get("/api/rooms/day?day=Monday").rejected("Day must be one of")
	s.as(studentOne).get("/api/rooms/day?day=Mon").rejected("Access denied")
	s.browser().get("/api/rooms/day?day=Mon").rejected("log in")
}

func TestBuildingOf(t *testing.T) {
	cases := map[string]string{
		"301": "",
		"203 (Корпус №2, ул.Казыбек би 168Б)": "Корпус №2, ул.Казыбек би 168Б",
		"Lab (A": "",
	}
	for room, want := range cases {
		if got := buildingOf(room); got != want {
			t.Errorf("buildingOf(%q) = %q, want %q", room, got, want)
		}
	}
}
