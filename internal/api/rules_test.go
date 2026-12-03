package api

import (
	"strconv"
	"strings"
	"testing"
)

func itoa(n int) string { return strconv.Itoa(n) }

func TestSlotsOverlapCases(t *testing.T) {
	base := Slot{"Mon", "10:00", "11:30"}
	cases := []struct {
		name string
		slot Slot
		want bool
	}{
		{"same time", Slot{"Mon", "10:00", "11:30"}, true},
		{"starts inside", Slot{"Mon", "11:00", "12:00"}, true},
		{"ends inside", Slot{"Mon", "09:00", "10:30"}, true},
		{"contains it", Slot{"Mon", "09:00", "13:00"}, true},
		{"inside it", Slot{"Mon", "10:15", "10:45"}, true},
		{"one minute overlap", Slot{"Mon", "11:29", "12:00"}, true},
		{"ends when it starts", Slot{"Mon", "09:00", "10:00"}, false},
		{"starts when it ends", Slot{"Mon", "11:30", "12:00"}, false},
		{"another day", Slot{"Tue", "10:00", "11:30"}, false},
	}
	for _, c := range cases {
		if got := slotsOverlap(base, c.slot); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
		if got := slotsOverlap(c.slot, base); got != c.want {
			t.Errorf("%s (other order): got %v", c.name, got)
		}
	}
}

func TestValidateSeats(t *testing.T) {
	for _, good := range []any{0.0, 30.0, "25"} {
		if _, err := validateSeats(good); err != nil {
			t.Errorf("%v: %v", good, err)
		}
	}
	for _, bad := range []any{nil, "", -1.0, 1.5, "abc", "NaN", 1e9} {
		if _, err := validateSeats(bad); err == nil {
			t.Errorf("%v must be rejected", bad)
		}
	}
}

func TestValidateTimeSlot(t *testing.T) {
	if err := validateTimeSlot(Slot{"Mon", "09:00", "10:00"}); err != nil {
		t.Error(err)
	}
	for _, bad := range []Slot{
		{"Xyz", "09:00", "10:00"}, {"", "09:00", "10:00"}, {"mon", "09:00", "10:00"},
		{"Mon", "9:00", "10:00"}, {"Mon", "09:00", "24:00"}, {"Mon", "09:60", "10:00"},
		{"Mon", "10:00", "10:00"}, {"Mon", "11:00", "10:00"}, {"Mon", "", ""},
	} {
		if validateTimeSlot(bad) == nil {
			t.Errorf("%+v must be rejected", bad)
		}
	}
}

func TestValidateStudentIDCases(t *testing.T) {
	if err := validateStudentID("25B000101"); err != nil {
		t.Error(err)
	}
	for _, bad := range []string{"", "25b000101", "25M000101", "5B000101", "25B00010A", " 25B000101"} {
		if validateStudentID(bad) == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
}

func TestTermOf(t *testing.T) {
	for date, want := range map[string]string{
		"2026-01-20": "2026 Spring", "2026-06-30": "2026 Spring",
		"2026-07-01": "2026 Fall", "2025-08-25": "2025 Fall", "2025-12-31": "2025 Fall",
	} {
		if got := termOf(date); got != want {
			t.Errorf("%s: got %s", date, got)
		}
	}
}

func TestGpaTrackerWeighsByCredits(t *testing.T) {
	var tracker gpaTracker
	if tracker.gpa() != nil {
		t.Error("no courses must give no GPA")
	}
	tracker.add("A", 4) // 16 points
	tracker.add("C", 2) // 4 points
	tracker.add("F", 2) // 0 points
	if got := *tracker.gpa(); got != 2.5 {
		t.Errorf("GPA = %v", got)
	}
}

func TestRequireLengthCountsCharactersNotBytes(t *testing.T) {
	if err := requireLength(strings.Repeat("ә", 10), "Title", 10); err != nil {
		t.Errorf("ten Kazakh letters fit in ten characters: %v", err)
	}
	if requireLength(strings.Repeat("a", 11), "Title", 10) == nil {
		t.Error("eleven characters must be rejected")
	}
}

func TestParseWspLine(t *testing.T) {
	lesson, err := parseWspLine("Пн CSCI3237 Введение в машинное обучение Test K. Л 414 (15:00-16:00)")
	if err != nil {
		t.Fatal(err)
	}
	want := wspLesson{
		Slot: Slot{"Mon", "15:00", "16:00"}, Code: "CSCI3237", Title: "Введение в машинное обучение",
		Teacher: "Test K.", Kind: "Л", Room: "414",
		Line: "Пн CSCI3237 Введение в машинное обучение Test K. Л 414 (15:00-16:00)",
	}
	if lesson != want {
		t.Errorf("got %+v", lesson)
	}

	good := map[string]wspLesson{
		"Mon CS310 Operating Systems Test I. Лаб 105 (9:00-10:00)": {
			Slot: Slot{"Mon", "09:00", "10:00"}, Code: "CS310", Title: "Operating Systems", Teacher: "Test I.", Kind: "Лаб", Room: "105"},
		"Fri: MA305 Algebra Test E.K. СРСП Online (12:00 - 13:00)": {
			Slot: Slot{"Fri", "12:00", "13:00"}, Code: "MA305", Title: "Algebra", Teacher: "Test E.K.", Kind: "СРСП", Room: "Online"},
		"вт PH210. Physics II Test M. Пр 2.14 (08:00-09:00)": {
			Slot: Slot{"Tue", "08:00", "09:00"}, Code: "PH210", Title: "Physics II", Teacher: "Test M.", Kind: "Пр", Room: "2.14"},
		"Вс LAN11102 English Test M. Пр 2.14 (08:00-09:00)": {
			Slot: Slot{"Sun", "08:00", "09:00"}, Code: "LAN11102", Title: "English", Teacher: "Test M.", Kind: "Пр", Room: "2.14"},
		"Сб INFТ3141. Audit Test M. Л 7 (08:00-09:00)": {
			Slot: Slot{"Sat", "08:00", "09:00"}, Code: "INFT3141", Title: "Audit", Teacher: "Test M.", Kind: "Л", Room: "7"},
		"Mon MNG1317E Marketing Test M. Л 7 (08:00-09:00)": {
			Slot: Slot{"Mon", "08:00", "09:00"}, Code: "MNG1317E", Title: "Marketing", Teacher: "Test M.", Kind: "Л", Room: "7"},
		"Mon ITMA 1001 Shipping Test M. Л 7 (08:00-09:00)": {
			Slot: Slot{"Mon", "08:00", "09:00"}, Code: "ITMA1001", Title: "Shipping", Teacher: "Test M.", Kind: "Л", Room: "7"},
	}
	for line, wantLesson := range good {
		got, err := parseWspLine(line)
		wantLesson.Line = line
		if err != nil || got != wantLesson {
			t.Errorf("%s: got %+v, %v", line, got, err)
		}
	}

	for _, bad := range []string{
		"", "CS310 Operating Systems Test I. Л 301 (09:00-10:00)", "Mon", "Xyz CS310 Systems Test I. Л 301 (09:00-10:00)",
		"Mon not a lesson", "Mon CS310 Operating Systems Test I. Л 301", "Mon CS310 Systems Test I. Л 301 (25:00-26:00)",
	} {
		if _, err := parseWspLine(bad); err == nil {
			t.Errorf("%q must be rejected", bad)
		}
	}
}

func TestJoinWspLessons(t *testing.T) {
	lesson := func(code, day, start, end, kind, room string) wspLesson {
		return wspLesson{Slot: Slot{day, start, end}, Code: code, Kind: kind, Room: room}
	}
	joined := joinWspLessons([]wspLesson{
		lesson("CS1", "Mon", "10:00", "11:00", "Л", "301"), // written out of order on purpose
		lesson("CS1", "Mon", "09:00", "10:00", "Л", "301"),
		lesson("CS1", "Mon", "11:00", "12:00", "П", "301"), // another kind
		lesson("CS1", "Mon", "13:00", "14:00", "П", "301"), // a gap
		lesson("CS2", "Mon", "14:00", "15:00", "П", "301"), // another course
		lesson("CS2", "Tue", "15:00", "16:00", "П", "401"),
		lesson("CS2", "Tue", "16:00", "17:00", "П", "402"), // another room
	})
	if len(joined) != 6 {
		t.Fatalf("got %d lessons: %+v", len(joined), joined)
	}
	if joined[0].StartTime != "09:00" || joined[0].EndTime != "11:00" {
		t.Errorf("two hours were not joined: %+v", joined[0])
	}
}
