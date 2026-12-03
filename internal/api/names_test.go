package api

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// Names in the data follow the language of the page (names.go): course titles,
// people, departments, rooms and news, in the answers, the messages, the search
// and the CSV files.

// ---------- Small pieces ----------

func TestLatinSpellingOfNames(t *testing.T) {
	// Made-up names with every Kazakh letter: ә ғ қ ң ө ұ ү һ і.
	for name, want := range map[string]string{
		"Тестбекова Ә.Ғ.":   "Testbekova A.G.",
		"Үлгітестов Қ.Ң.":   "Ulgitestov K.N.",
		"Өрнектестова Ұ.Һ.": "Ornektestova U.H.",
		"Мысалов Ж.Ж.":      "Mysalov Zh.Zh.",
		"Тестщиков Ю.Я.":    "Testshchikov Yu.Ya.",
		"Тестова Айгерим":   "Testova Aygerim",
		"ЖАТТЫҒУОВ":         "ZHATTYGUOV",
		"Сынақбай Тестғали": "Synakbay Testgali",
		"Test Instructor A": "Test Instructor A",
	} {
		if got := latinSpelling(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

func TestTextLanguage(t *testing.T) {
	for text, want := range map[string]string{
		"Library hours change": "en",
		"Кітапхананың жұмыс уақыты өзгерді":            "kk",
		"2027 ОҚУ ЖЫЛЫНЫҢ ТЕСТ СЕМЕСТРІ":               "kk",
		"Изменение часов работы библиотеки":            "ru",
		"Excel: тестовый анализ и визуализация данных": "ru",
		// a made-up Kazakh name in a Russian text
		"об отмене занятий старшего преподавателя Школы тестов Тұрсынтестовой Әлии Тестқызы": "ru",
		"2026-2027": "",
	} {
		if got := textLanguage(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

type namedThing struct {
	Title   string  `i18n:"name"`
	Room    string  `i18n:"room"`
	Note    string  // not a name: stays
	Teacher *string `i18n:"name"`
	Inner   []namedThing
	Any     any
	hidden  string `i18n:"name"`
}

func TestTranslateWalksEveryShapeOfAnAnswer(t *testing.T) {
	names := translator{map[string]string{
		"Базы данных": "Databases",
		"Корпус №2":   "Building 2",
		"Большой зал": "Main hall",
		"Тестов А.":   "Testov A.",
		"Зал":         "Hall",
	}}
	teacher := "Тестов А."
	thing := namedThing{
		Title: "Базы данных", Room: "414 (Корпус №2)", Note: "Базы данных", Teacher: &teacher,
		Inner:  []namedThing{{Title: "Базы данных", Room: "Большой зал"}},
		Any:    map[string]any{"list": []namedThing{{Room: "Зал (Корпус №2)"}}, "count": 3},
		hidden: "Базы данных",
	}
	got := names.translate(thing).(namedThing)
	if got.Title != "Databases" || got.Room != "414 (Building 2)" || got.Note != "Базы данных" || got.hidden != "Базы данных" {
		t.Errorf("%+v", got)
	}
	if *got.Teacher != "Testov A." || teacher != "Тестов А." {
		t.Errorf("a pointer gets a new string, the old one may be shared: %q, %q", *got.Teacher, teacher)
	}
	if got.Inner[0].Title != "Databases" || got.Inner[0].Room != "Main hall" {
		t.Errorf("a list inside: %+v", got.Inner)
	}
	if list := got.Any.(map[string]any)["list"].([]namedThing); list[0].Room != "Hall (Building 2)" {
		t.Errorf("a map inside an interface: %+v", list)
	}

	pointer := &namedThing{Title: "Базы данных"}
	names.translate(pointer)
	if pointer.Title != "Databases" {
		t.Errorf("a pointer is translated in place: %+v", pointer)
	}
	answer := map[string]any{"course": Course{Title: "Базы данных", Room: "(Корпус №2)"}, "ok": true}
	names.translate(answer)
	if course := answer["course"].(Course); course.Title != "Databases" || course.Room != "(Building 2)" {
		t.Errorf("a struct in a map is put back: %+v", course)
	}

	for room, want := range map[string]string{"301": "301", "301 (Другой корпус)": "301 (Другой корпус)", "Большой зал": "Main hall"} {
		if got := names.room(room); got != want {
			t.Errorf("room %q: %q", room, got)
		}
	}
	if same := (translator{}).translate(thing).(namedThing); same.Title != "Базы данных" {
		t.Error("without a language names stay as they are")
	}
	if plain := names.translate([]int{1, 2}); !slices.Equal(plain.([]int), []int{1, 2}) {
		t.Error("an answer without names is sent as it is")
	}
}

// ---------- The pages ----------

func TestCatalogFollowsTheLanguage(t *testing.T) {
	s := newSite(t)
	one := s.as(studentOne)
	for lang, want := range map[string][2]string{
		"":   {"Intro to Programming", "Test Instructor A"},
		"en": {"Intro to Programming", "Test Instructor A"},
		"ru": {"Введение в программирование", "Тестовый преподаватель A"},
		"kk": {"Бағдарламалауға кіріспе", "Тестілік оқытушы A"},
	} {
		courses := decode[[]Course](one.speaking(lang).get("/api/courses").ok())
		cs101 := courseOf(t, courses, "CS101")
		if cs101.Title != want[0] || cs101.InstructorName != want[1] {
			t.Errorf("%q: %s, %s", lang, cs101.Title, cs101.InstructorName)
		}
		if cs201 := courseOf(t, courses, "CS201"); lang == "ru" && cs201.Prerequisites[0].Title != "Введение в программирование" {
			t.Errorf("a prerequisite inside a course: %+v", cs201.Prerequisites)
		}
	}

	me := decode[User](one.speaking("kk").get("/api/me").ok())
	if me.Name != "Тестілік студент 1" {
		t.Errorf("the name at the top of the page: %q", me.Name)
	}
	news := decode[[]News](one.speaking("ru").get("/api/news").ok())
	if !slices.ContainsFunc(news, func(item News) bool {
		return item.Title == "Регистрация на весенний семестр" && item.Author == "Офис регистратора" &&
			strings.HasPrefix(item.Body, "Регистрация на весенние курсы")
	}) {
		t.Errorf("news in Russian: %+v", news)
	}
	records := decode[[]StudentRecord](one.speaking("ru").get("/api/students/" + studentOne + "/records").ok())
	if !slices.ContainsFunc(records, func(record StudentRecord) bool {
		return record.Title == "Академический английский"
	}) {
		t.Errorf("grades in Russian: %+v", records)
	}

	office := s.as(registrar).speaking("ru")
	rows := decode[[]EnrollmentRow](office.get("/api/enrollments?student=" + studentOne).ok())
	if rows[0].FullName != "Тестовый студент 1" {
		t.Errorf("the registrar's search: %+v", rows[0])
	}
	instructors := decode[[]AdminInstructor](office.get("/api/admin/instructors").ok())
	if !slices.ContainsFunc(instructors, func(row AdminInstructor) bool { return row.Department == "Компьютерные науки" }) {
		t.Errorf("departments in Russian: %+v", instructors)
	}

	answer, _ := one.speaking("ru").raw("GET", "/api/courses", map[string]string{"X-Language": "ru"})
	if !slices.Contains(answer.Header.Values("Vary"), "X-Language") {
		t.Errorf("a cache must keep one answer per language: %v", answer.Header)
	}
}

func TestRefusalsNameCoursesAndPeopleInTheLanguage(t *testing.T) {
	s := newSite(t)
	three := s.as(studentThree).speaking("ru")
	answer := three.enroll(studentThree, "CS101").rejected("Мест нет")
	alternatives := decode[struct {
		Alternatives []Course `json:"alternatives"`
	}](answer).Alternatives
	if len(alternatives) == 0 || slices.ContainsFunc(alternatives, func(course Course) bool {
		return !strings.ContainsFunc(course.Title, func(r rune) bool { return r >= 'а' && r <= 'я' })
	}) {
		t.Errorf("the courses suggested instead come in Russian: %+v", alternatives)
	}

	// Student Two has CS101, which Data Structures needs, but has not passed it.
	s.as(studentTwo).speaking("kk").enroll(studentTwo, "CS201").rejected("CS101 Бағдарламалауға кіріспе")

	office := s.as(registrar).speaking("ru")
	office.put("/api/courses/CS201/time", map[string]any{"day_of_week": "Mon", "start_time": "10:00", "end_time": "11:30"}).
		rejected("Тестовый преподаватель A")
	s.sql(`UPDATE course SET instructor_id = 2 WHERE course_code = 'CS201'`)
	s.sql(`INSERT INTO enrollment (student_id, course_code, enroll_date, status) VALUES ('25B000101', 'CS201', '2026-08-25', 'Confirmed')`)
	moved := decode[struct {
		Saved            bool     `json:"saved"`
		StudentConflicts []string `json:"studentConflicts"`
	}](office.put("/api/courses/CS201/time", map[string]any{"day_of_week": "Mon", "start_time": "10:00", "end_time": "11:30"}).ok())
	if moved.Saved || len(moved.StudentConflicts) != 1 || !strings.Contains(moved.StudentConflicts[0], "Тестовый студент 1") {
		t.Errorf("a student who would get a clash: %+v", moved)
	}
}

func TestNotificationTitleFollowsTheLanguage(t *testing.T) {
	s := newSite(t)
	s.sql(`INSERT INTO notification (login, kind, params)
	       VALUES ('25B000101', 'retake', '{"course_code": "CS101", "title": "Intro to Programming", "attempt": 1}')`)
	answer := decode[struct {
		Items []Notification `json:"items"`
	}](s.as(studentOne).speaking("kk").get("/api/notifications").ok())
	if len(answer.Items) == 0 || answer.Items[0].Params["title"] != "Бағдарламалауға кіріспе" {
		t.Errorf("%+v", answer.Items)
	}
}

func TestRoomsAreTranslatedByTheirBuilding(t *testing.T) {
	s := newSite(t)
	s.sql(`UPDATE course SET room = '414 (Корпус №2)' WHERE course_code = 'CS101'`)
	s.sql(`INSERT INTO translation (source, lang, text) VALUES ('Корпус №2', 'en', 'Building 2')`)
	day := decode[struct {
		Rooms []RoomDay `json:"rooms"`
	}](s.as(registrar).speaking("en").get("/api/rooms/day?day=Mon").ok())
	index := slices.IndexFunc(day.Rooms, func(room RoomDay) bool { return room.Building != "" })
	if index < 0 || day.Rooms[index].Room != "414 (Building 2)" || day.Rooms[index].Building != "Building 2" {
		t.Errorf("%+v", day.Rooms)
	}
	courses := decode[[]Course](s.as(studentOne).speaking("en").get("/api/courses").ok())
	if room := courseOf(t, courses, "CS101").Room; room != "414 (Building 2)" {
		t.Errorf("the room of a course: %q", room)
	}
}

func TestCsvFilesFollowTheLanguage(t *testing.T) {
	s := newSite(t)
	rows := s.as(studentOne).file("/api/export/courses", "ru").rows()
	if row := rowOf(t, rows, "CS101"); row[1] != "Введение в программирование" || row[7] != "Тестовый преподаватель A" {
		t.Errorf("%q", row)
	}
	transcript := s.as(studentOne).file("/api/export/students/"+studentOne+"/transcript", "kk").rows()
	if !slices.ContainsFunc(transcript, func(row []string) bool { return slices.Contains(row, "Компьютерлік сауаттылық") }) {
		t.Errorf("%q", transcript)
	}
	if rows := s.as(studentOne).file("/api/export/courses", "").rows(); rowOf(t, rows, "CS101")[1] != "Intro to Programming" {
		t.Error("English stays English")
	}
}

// ---------- Saving ----------

func TestAdminFormsKeepTheStoredName(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar).speaking("ru")
	// The forms are filled from translated rows; sent back unchanged, they keep the stored name.
	office.put("/api/admin/courses/CS101", map[string]any{"title": "Введение в программирование", "credits": 4, "room": "301"}).ok()
	office.put("/api/admin/instructors/1", map[string]any{"full_name": "Тестовый преподаватель A",
		"email": "instr.a@example.com", "department": "Компьютерные науки"}).ok()
	office.put("/api/admin/students/"+studentOne, map[string]any{"full_name": " Тестовый  студент 1 ", "email": "student.one@example.com"}).ok()
	office.put("/api/news/1", map[string]any{"title": "Регистрация на весенний семестр",
		"body":     "Регистрация на весенние курсы открывается 9 ноября и закрывается 20 ноября. Перед записью проверьте пререквизиты.",
		"category": "Registration", "pinned": true, "audience": "All"}).ok()
	stored := s.number(`SELECT COUNT(*) FROM course c, instructor i, student st, news n
		WHERE c.course_code = 'CS101' AND c.title = 'Intro to Programming' AND c.credits = 4
		  AND i.instructor_id = 1 AND i.full_name = 'Test Instructor A' AND i.department = 'Computer Science'
		  AND st.student_id = '25B000101' AND st.full_name = 'Test Student One'
		  AND n.news_id = 1 AND n.title = 'Registration for the spring term' AND n.body LIKE 'Registration for spring%'`)
	if stored != 1 {
		t.Error("a translation sent back replaced the stored name")
	}

	// A name that was really changed is saved, and a Cyrillic name gets its English spelling.
	office.put("/api/admin/courses/CS101", map[string]any{"title": "Программирование для всех", "credits": 4, "room": "301"}).ok()
	office.put("/api/admin/students/"+studentOne, map[string]any{"full_name": "Қуаныш Тестұлы", "email": "student.one@example.com"}).ok()
	if s.number(`SELECT COUNT(*) FROM course WHERE title = 'Программирование для всех'`) != 1 {
		t.Error("the new title is not saved")
	}
	if me := decode[User](s.as(studentOne).speaking("en").get("/api/me").ok()); me.Name != "Kuanysh Testuly" {
		t.Errorf("the English spelling of a new name: %q", me.Name)
	}
}

func TestTranslationsTab(t *testing.T) {
	s := newSite(t)
	office := s.as(registrar)
	answer := decode[struct {
		Items   []TranslationItem `json:"items"`
		Missing int               `json:"missing"`
	}](office.get("/api/admin/translations").ok())
	index := slices.IndexFunc(answer.Items, func(item TranslationItem) bool { return item.Source == "Intro to Programming" })
	if index < 0 {
		t.Fatalf("%+v", answer.Items)
	}
	item := answer.Items[index]
	if item.RU != "Введение в программирование" || item.EN != "" || !slices.Equal(item.Kinds, []string{"Course"}) ||
		item.Lang != "en" || item.Missing || item.Shown["en"] != "Intro to Programming" {
		t.Errorf("%+v", item)
	}

	// A course made here has no translations yet.
	s.sql(`INSERT INTO course (course_code, title, credits, seats_total, day_of_week, start_time, end_time)
	       VALUES ('HIS101', 'История Казахстана', 3, 30, 'Sat', '09:00', '10:00')`)
	answer = decode[struct {
		Items   []TranslationItem `json:"items"`
		Missing int               `json:"missing"`
	}](office.get("/api/admin/translations").ok())
	history := answer.Items[slices.IndexFunc(answer.Items, func(item TranslationItem) bool { return item.Source == "История Казахстана" })]
	if !history.Missing || history.Lang != "ru" || answer.Missing != 1 {
		t.Errorf("%d missing: %+v", answer.Missing, history)
	}

	office.put("/api/admin/translations", map[string]any{"source": "История Казахстана",
		"en": "History of Kazakhstan", "ru": "История Казахстана", "kk": " Қазақстан тарихы "}).ok()
	courses := decode[[]Course](s.as(studentOne).speaking("kk").get("/api/courses").ok())
	if title := courseOf(t, courses, "HIS101").Title; title != "Қазақстан тарихы" {
		t.Errorf("the saved translation is shown at once: %q", title)
	}
	if s.number(`SELECT COUNT(*) FROM translation WHERE source = 'История Казахстана'`) != 3 {
		t.Error("a text that is the name itself is kept: the name is the same in that language")
	}
	if s.number(`SELECT COUNT(*) FROM registrar_log WHERE action = 'Edit translations'`) != 1 {
		t.Error("the change is in the activity log")
	}
	office.put("/api/admin/translations", map[string]any{"source": "История Казахстана", "en": "", "ru": "", "kk": "Қазақстан тарихы"}).ok()
	courses = decode[[]Course](s.as(studentOne).speaking("en").get("/api/courses").ok())
	if title := courseOf(t, courses, "HIS101").Title; title != "История Казахстана" {
		t.Errorf("an emptied text is removed: %q", title)
	}

	office.put("/api/admin/translations", map[string]any{"source": " ", "en": "x"}).rejected("Choose a name")
	office.put("/api/admin/translations", map[string]any{"source": "История Казахстана", "en": strings.Repeat("x", 1001)}).rejected("too long")
	office.speaking("kk").put("/api/admin/translations", map[string]any{"source": ""}).rejected("Аударатын атауды таңдаңыз")
	s.as(studentOne).get("/api/admin/translations").rejected("Access denied")
	s.as(instructorA).put("/api/admin/translations", map[string]any{"source": "x", "en": "y"}).rejected("Access denied")
}

// ---------- WSP ----------

func TestWspFolderBringsTranslations(t *testing.T) {
	s := newSite(t)
	dir := wspFolder(t)
	report := loadFolder(t, s, dir)
	if report.Translations != 15 { // Аудит is the same in Kazakh, and that is a row too
		t.Errorf("%d rows from translations.json", report.Translations)
	}
	one := s.as(studentOne)
	english := courseOf(t, decode[[]Course](one.speaking("en").get("/api/courses").ok()), "QAT1101")
	// The real student's own section gave the course its teacher, Новый Н.Н.
	if english.Title != "Testing Fundamentals" || english.InstructorName != "Novyy N.N." {
		t.Errorf("%+v", english)
	}
	kazakh := courseOf(t, decode[[]Course](one.speaking("kk").get("/api/courses").ok()), "QAT1101")
	if kazakh.Title != "Тестілеу негіздері" || kazakh.InstructorName != "Новый Н.Н." {
		t.Errorf("Kazakh writes the name as Russian does: %+v", kazakh)
	}
	if russian := courseOf(t, decode[[]Course](one.get("/api/courses").ok()), "QAT1101"); russian.Title != "Основы тестирования" {
		t.Errorf("the stored title: %+v", russian)
	}
	instructors := decode[[]AdminInstructor](s.as(registrar).speaking("en").get("/api/admin/instructors").ok())
	if !slices.ContainsFunc(instructors, func(row AdminInstructor) bool {
		return row.FullName == "Primerov Vladimir G." // the file beats the spelling made by the import
	}) || !slices.ContainsFunc(instructors, func(row AdminInstructor) bool { return row.Department == "School of Testing" }) {
		t.Errorf("%+v", instructors)
	}
	if me := decode[User](asRealStudent(t, s, dir).speaking("en").get("/api/me").ok()); me.Name != "Testova Aygerim" {
		t.Errorf("the real student's name in English: %q", me.Name)
	}

	// The search finds a name in any language.
	found := decode[SearchResult](one.get("/api/search?q=testing+fundamentals").ok())
	if len(found.Courses) != 1 || found.Courses[0].CourseCode != "QAT1101" {
		t.Errorf("by the English title: %+v", found.Courses)
	}
	if found := decode[SearchResult](one.get("/api/search?q=testov").ok()); len(found.Instructors) != 1 {
		t.Errorf("by the English spelling: %+v", found.Instructors)
	}
	if found := decode[SearchResult](one.get("/api/search?q=основы").ok()); !slices.ContainsFunc(found.Courses, func(course Course) bool {
		return course.CourseCode == "CS150" // Web Basics is Основы веба in Russian
	}) {
		t.Errorf("by the Russian title of an English course: %+v", found.Courses)
	}
	if found := decode[SearchResult](one.get("/api/search?q=cancelled").ok()); len(found.News) == 0 {
		t.Error("news by its English title")
	}
}

// A made-up news page: one item in three languages, then two Russian ones.
const wspNewsInThreeLanguages = `
OCTOBER 29, 2026    13:05     0
Library hours change
OCTOBER 29, 2026    13:05     0
Кітапхананың жұмыс уақыты өзгерді
OCTOBER 29, 2026    13:04     0
Изменение часов работы библиотеки
OCTOBER 27, 2026    11:01     0
ОТМЕНА ЗАНЯТИЙ
Об отмене занятий преподавателя Тестова
OCTOBER 27, 2026    11:00     0
ДОПОЛНИТЕЛЬНОЕ ЗАНЯТИЕ
О дополнительном занятии преподавателя Тестова
`

func TestWspNewsVersionsBecomeTranslations(t *testing.T) {
	items := parseWspNews(wspNewsInThreeLanguages)
	if len(items) != 3 {
		t.Fatalf("one news item in three languages, then two Russian ones: %+v", items)
	}
	first := items[0]
	if first.Title != "Изменение часов работы библиотеки" || first.Published.Minute() != 4 ||
		first.Versions["en"].Title != "Library hours change" ||
		first.Versions["kk"].Title != "Кітапхананың жұмыс уақыты өзгерді" {
		t.Errorf("the Russian one stays, the others are its versions: %+v", first)
	}
	if len(items[1].Versions) != 0 || len(items[2].Versions) != 0 {
		t.Error("two news items in one language a minute apart are two news items")
	}

	s := newSite(t)
	office := s.as(registrar)
	before := s.number(`SELECT COUNT(*) FROM news`)
	result := decode[struct {
		Created int         `json:"created"`
		Results []WspResult `json:"results"`
	}](office.speaking("ru").post("/api/wsp/news", map[string]any{"text": wspNewsInThreeLanguages}).ok())
	if result.Created != 3 || s.number(`SELECT COUNT(*) FROM news`) != before+3 ||
		!strings.Contains(result.Results[0].Note, "переводами") {
		t.Errorf("%+v", result)
	}
	for lang, want := range map[string]string{
		"en": "Library hours change", "kk": "Кітапхананың жұмыс уақыты өзгерді", "ru": "Изменение часов работы библиотеки",
	} {
		news := decode[[]News](s.as(studentOne).speaking(lang).get("/api/news").ok())
		if !slices.ContainsFunc(news, func(item News) bool { return item.Title == want }) {
			t.Errorf("%s: %+v", lang, news)
		}
	}
	// A second import of the same page adds nothing.
	again := decode[struct {
		Created int `json:"created"`
	}](office.post("/api/wsp/news", map[string]any{"text": wspNewsInThreeLanguages}).ok())
	if again.Created != 0 {
		t.Errorf("%+v", again)
	}
	if gap := wspVersionGap; gap != 2*time.Minute {
		t.Errorf("WSP posts the versions within two minutes: %v", gap)
	}
}
