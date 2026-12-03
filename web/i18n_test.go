package web

import (
	"encoding/json"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The pages pass English texts to t(); js/i18n-ru.js holds their Russian versions
// and js/i18n-kk.js their Kazakh ones. These tests read the pages and both tables
// and fail when a text has no translation, so the languages cannot drift apart. Texts that come from data (statuses, kinds,
// actions of the log) are listed below, because t() gets them as variables.

var pageText = regexp.MustCompile(`\bt\(\s*"((?:[^"\\]|\\.)*)"`)
var dictionaryKey = regexp.MustCompile(`(?m)^\s*("(?:[^"\\]|\\.)*"):`)

var textsFromData = []string{
	"Home", "Courses", "My schedule", "My grades", "Transcript", "Complaints", "News", "Search", "My courses",
	"Attendance", "Grades", "Free rooms", "Enrollments", "Admin", "Transcripts", "Reports", "Activity log", "WSP import",
	"Student", "Instructor", "Registrar office",
	"Confirmed", "Waitlisted", "Rejected", "Completed", "Open", "In progress", "Resolved", "Pinned",
	"created", "updated", "unchanged", "skipped",
	"General", "Registration", "Exams", "Cancellation", "Holiday",
	"Lecture", "Practice", "Lab", "Class", "Fall", "Spring", "Summer",
	"Schedule", "Folder", "Server start",
	"Within the limit", "Half of the limit used", "Over the limit",
	"For students", "For instructors", "Everybody", "Students only", "Instructors only",
	"Students", "Instructors", "Accounts", "Add", "Save",
	"Add course", "Add instructor", "Add student", "Answer complaint", "Assign instructor", "Cancel enrollment",
	"Change course time", "Change seats", "Delete account", "Delete course", "Delete instructor", "Delete news",
	"Delete student", "Edit course", "Edit instructor", "Edit news", "Edit student", "New password", "Publish news",
	// med center: the page title, the statuses and specialties of appointments, the log actions
	"Med center", "Booked", "Cancelled", "Done", "General practitioner", "Dentist", "Psychologist", "Nurse",
	"Cancel appointment", "Appointment done",
	// notifications: the page title and the label of each kind
	"Notifications", "Notification", "Retake", "Complaint", "Check-in",
	// import and export: the log actions of an import
	"Import students", "Import instructors",
	// names in three languages: the kinds of names and the log action
	"Course", "Department", "Building", "Room", "Edit translations",
}

func readText(t *testing.T, name string) string {
	t.Helper()
	data, err := fs.ReadFile(Files, name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// keysOf returns the English keys of a translation table, in file order.
func keysOf(t *testing.T, file string) []string {
	t.Helper()
	keys := []string{}
	for _, match := range dictionaryKey.FindAllStringSubmatch(readText(t, file), -1) {
		var key string
		if err := json.Unmarshal([]byte(match[1]), &key); err != nil {
			t.Fatalf("%s: %v", match[1], err)
		}
		keys = append(keys, key)
	}
	return keys
}

func TestEveryPageTextHasARussianTranslation(t *testing.T) {
	checkEveryPageText(t, "js/i18n-ru.js", "Russian")
}

func TestEveryPageTextHasAKazakhTranslation(t *testing.T) {
	checkEveryPageText(t, "js/i18n-kk.js", "Kazakh")
}

// Both tables translate the same texts, so a text added to one is added to the other.
func TestKazakhAndRussianTranslateTheSameTexts(t *testing.T) {
	ru, kk := keysOf(t, "js/i18n-ru.js"), keysOf(t, "js/i18n-kk.js")
	slices.Sort(ru)
	slices.Sort(kk)
	if !slices.Equal(ru, kk) {
		for _, key := range ru {
			if !slices.Contains(kk, key) {
				t.Errorf("no Kazakh text for %q", key)
			}
		}
		for _, key := range kk {
			if !slices.Contains(ru, key) {
				t.Errorf("no Russian text for %q", key)
			}
		}
	}
}

func checkEveryPageText(t *testing.T, file, language string) {
	t.Helper()
	dictionary := map[string]bool{}
	for _, key := range keysOf(t, file) {
		dictionary[key] = true
	}

	texts := slices.Clone(textsFromData)
	err := fs.WalkDir(Files, "js", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".js") || strings.HasPrefix(path, "js/i18n-") {
			return err
		}
		for _, match := range pageText.FindAllStringSubmatch(readText(t, path), -1) {
			var text string
			if err := json.Unmarshal([]byte(`"`+match[1]+`"`), &text); err != nil {
				t.Errorf("%s: %v", path, err)
			}
			texts = append(texts, text)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	missing := map[string]bool{}
	for _, text := range texts {
		if !dictionary[text] {
			missing[text] = true
		}
	}
	for text := range missing {
		t.Errorf("no %s text for %q", language, text)
	}
	if len(texts) < 300 {
		t.Errorf("only %d texts were found: the pattern no longer matches the pages", len(texts))
	}
}

func TestTranslationsKeepTheirPlaceholders(t *testing.T) {
	entry := regexp.MustCompile(`(?m)^\s*("(?:[^"\\]|\\.)*"):\s*("(?:[^"\\]|\\.)*"),?$`)
	placeholder := regexp.MustCompile(`\{\w+\}`)
	for _, file := range []string{"js/i18n-ru.js", "js/i18n-kk.js"} {
		entries := entry.FindAllStringSubmatch(readText(t, file), -1)
		if len(entries) < 300 {
			t.Errorf("%s: only %d entries were read", file, len(entries))
		}
		for _, match := range entries {
			var en, translated string
			json.Unmarshal([]byte(match[1]), &en)
			json.Unmarshal([]byte(match[2]), &translated)
			if strings.TrimSpace(translated) == "" {
				t.Errorf("%s: %q has an empty translation", file, en)
			}
			want := placeholder.FindAllString(en, -1)
			got := placeholder.FindAllString(translated, -1)
			slices.Sort(want)
			slices.Sort(got)
			if !slices.Equal(want, got) {
				t.Errorf("%s: %q has %v, its translation %q has %v", file, en, want, translated, got)
			}
		}
	}
}

// No Kazakh text of the pages is the English one left as it was, except names that
// are the same in every language (GPA, WSP, ECTS and the like).
func TestKazakhPageTextsAreNotEnglish(t *testing.T) {
	entry := regexp.MustCompile(`(?m)^\s*("(?:[^"\\]|\\.)*"):\s*("(?:[^"\\]|\\.)*"),?$`)
	sameEverywhere := regexp.MustCompile(`^[A-Z0-9 ./()-]{2,12}$`)
	cyrillic := regexp.MustCompile(`\p{Cyrillic}`)
	for _, match := range entry.FindAllStringSubmatch(readText(t, "js/i18n-kk.js"), -1) {
		var en, kk string
		json.Unmarshal([]byte(match[1]), &en)
		json.Unmarshal([]byte(match[2]), &kk)
		if sameEverywhere.MatchString(en) {
			continue
		}
		if kk == en || !cyrillic.MatchString(kk) {
			t.Errorf("the Kazakh text of %q is not Kazakh: %q", en, kk)
		}
	}
}
