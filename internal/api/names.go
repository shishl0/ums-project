package api

import (
	"context"
	"log"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

// Names in the data follow the language of the page, like the texts of the page do
// (schema.sql, table translation). A field of an answer that holds such a name says
// so with a tag:
//
//	i18n:"name"  a course title, a person, a department, a news text: looked up whole
//	i18n:"room"  a room: looked up whole, or else in two parts, "414 (Корпус №2)"
//
// s.api puts every answer through translate when the page sent X-Language, so a
// handler reads the data as it is stored and the tags do the rest. Without the
// header, as with curl or the tests, names come as they are stored.

// builtinNames are names that the code itself writes into the data.
var builtinNames = map[string]map[string]string{
	"Registrar Staff": {"ru": "Офис регистратора", "kk": "Тіркеу кеңсесі"},
	wspDepartment:     {"ru": "Импорт из WSP", "kk": "WSP-ден импортталған"},
	wspFolderUser:     {"ru": "Запуск сервера", "kk": "Серверді іске қосу"},
}

// nameLanguages are the languages of the translation table.
var nameLanguages = []string{"en", "ru", "kk"}

// names is the translation table in memory: language, then name, then its text.
// It is read on first use and forgotten after every change of the table.
type names struct {
	mu         sync.Mutex
	generation int // grows at every forget: a read that raced with a change is not kept
	byLang     map[string]map[string]string
}

// namesIn returns the names of one language.
func (s *Server) namesIn(ctx context.Context, lang string) (map[string]string, error) {
	s.names.mu.Lock()
	if s.names.byLang != nil {
		dict := s.names.byLang[lang]
		s.names.mu.Unlock()
		return dict, nil
	}
	generation := s.names.generation
	s.names.mu.Unlock()

	type row struct{ Lang, Source, Text string }
	rows, err := queryAll[row](ctx, s.db, `SELECT lang, source, text FROM translation`)
	if err != nil {
		return nil, err
	}
	byLang := map[string]map[string]string{}
	for _, language := range nameLanguages {
		byLang[language] = map[string]string{}
	}
	for name, texts := range builtinNames {
		for language, text := range texts {
			byLang[language][name] = text
		}
	}
	for _, r := range rows {
		byLang[r.Lang][r.Source] = r.Text
	}

	s.names.mu.Lock()
	if s.names.generation == generation {
		s.names.byLang = byLang
	}
	s.names.mu.Unlock()
	return byLang[lang], nil
}

// forgetNames is called after every change of the translation table.
func (s *Server) forgetNames() {
	s.names.mu.Lock()
	s.names.generation++
	s.names.byLang = nil
	s.names.mu.Unlock()
}

// translator gives the names of one request in its language. The zero translator
// leaves every name as it is.
type translator struct {
	dict map[string]string
}

type translatorKey struct{}

// namesOf is the translator of the request that ctx belongs to. Messages that
// mention a course or a person use it, so the name comes in the page's language.
func namesOf(ctx context.Context) translator {
	t, _ := ctx.Value(translatorKey{}).(translator)
	return t
}

// withNames gives a request the translator of its language, when the page sent one.
func (s *Server) withNames(r *http.Request) *http.Request {
	if r.Header.Get("X-Language") == "" {
		return r
	}
	dict, err := s.namesIn(r.Context(), requestLanguage(r))
	if err != nil {
		log.Printf("read translations: %v", err) // the answer then has the names as they are
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), translatorKey{}, translator{dict}))
}

// name is a course title, a person, a department or a news text in the language.
func (t translator) name(text string) string {
	if translated, ok := t.dict[text]; ok {
		return translated
	}
	return text
}

// room is a room in the language. A room is looked up whole, and otherwise in its
// two parts: "414 (Корпус №2, ул.Казыбек би 168Б)" needs only its building.
func (t translator) room(room string) string {
	if translated, ok := t.dict[room]; ok {
		return translated
	}
	place, building := splitRoom(room)
	if building == "" {
		return room
	}
	translatedPlace, translatedBuilding := t.name(place), t.name(building)
	if translatedPlace == place && translatedBuilding == building {
		return room
	}
	if translatedPlace == "" {
		return "(" + translatedBuilding + ")"
	}
	return translatedPlace + " (" + translatedBuilding + ")"
}

// splitRoom cuts a room into the room and its building: "203 (Корпус №2)" is room
// 203 in Корпус №2. A room without a building in parentheses is in the main one.
func splitRoom(room string) (place, building string) {
	open := strings.Index(room, "(")
	if open < 0 || !strings.HasSuffix(room, ")") {
		return room, ""
	}
	return strings.TrimSpace(room[:open]), strings.TrimSpace(room[open+1 : len(room)-1])
}

// inLanguage returns value with its names in the language of the request: for a CSV
// file, which does not go through s.api as JSON.
func inLanguage[T any](ctx context.Context, value T) T {
	return namesOf(ctx).translate(value).(T)
}

// translate puts the names inside value into the language. It changes value in
// place where it can, and returns what to send.
func (t translator) translate(value any) any {
	if t.dict == nil || value == nil {
		return value
	}
	v := reflect.ValueOf(value)
	if !mayHoldNames(v.Type()) {
		return value
	}
	copied := reflect.New(v.Type()).Elem()
	copied.Set(v)
	if !t.walk(copied) {
		return value
	}
	return copied.Interface()
}

// walk translates the names in v and says whether it changed any. v can be set, or
// it is a pointer, a slice or a map, whose contents can.
func (t translator) walk(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Pointer:
		return !v.IsNil() && t.walk(v.Elem())
	case reflect.Interface:
		if v.IsNil() || !mayHoldNames(v.Elem().Type()) {
			return false
		}
		inner := reflect.New(v.Elem().Type()).Elem()
		inner.Set(v.Elem())
		if !t.walk(inner) {
			return false
		}
		if v.CanSet() {
			v.Set(inner)
		}
		return true
	case reflect.Struct:
		changed := false
		for _, field := range namePlan(v.Type()) {
			if field.kind == "" {
				changed = t.walk(v.Field(field.index)) || changed
			} else {
				changed = t.setName(v.Field(field.index), field.kind) || changed
			}
		}
		return changed
	case reflect.Slice, reflect.Array:
		if !mayHoldNames(v.Type().Elem()) {
			return false
		}
		changed := false
		for i := range v.Len() {
			changed = t.walk(v.Index(i)) || changed
		}
		return changed
	case reflect.Map:
		if !mayHoldNames(v.Type().Elem()) {
			return false
		}
		changed := false
		entries := v.MapRange()
		for entries.Next() {
			value := reflect.New(v.Type().Elem()).Elem()
			value.Set(entries.Value())
			if t.walk(value) { // a map that did not change is never written: it may be shared
				v.SetMapIndex(entries.Key(), value)
				changed = true
			}
		}
		return changed
	}
	return false
}

// setName translates one tagged field: a string, or a pointer to one.
func (t translator) setName(field reflect.Value, kind string) bool {
	text := field
	if field.Kind() == reflect.Pointer {
		if field.IsNil() {
			return false
		}
		text = field.Elem()
	}
	if text.Kind() != reflect.String {
		return false
	}
	old := text.String()
	translated := t.name(old)
	if kind == "room" {
		translated = t.room(old)
	}
	if translated == old {
		return false
	}
	if field.Kind() == reflect.Pointer {
		field.Set(reflect.ValueOf(&translated)) // a new string: the old one may be shared
	} else {
		field.SetString(translated)
	}
	return true
}

// namedField is a field of a struct that holds a name (kind "name" or "room"), or
// that may hold names deeper inside (kind "").
type namedField struct {
	index int
	kind  string
}

var namePlans sync.Map // reflect.Type → []namedField

// namePlan lists the fields of a struct type that walk must visit. It is worked out
// once per type.
func namePlan(structType reflect.Type) []namedField {
	if plan, ok := namePlans.Load(structType); ok {
		return plan.([]namedField)
	}
	plan := []namedField{}
	for i := range structType.NumField() {
		field := structType.Field(i)
		if !field.IsExported() {
			continue
		}
		if kind := field.Tag.Get("i18n"); kind == "name" || kind == "room" {
			plan = append(plan, namedField{i, kind})
		} else if mayHoldNames(field.Type) {
			plan = append(plan, namedField{i, ""})
		}
	}
	namePlans.Store(structType, plan)
	return plan
}

var namesInside sync.Map // reflect.Type → bool

// mayHoldNames tells whether a value of the type can hold a tagged field. Most
// answers are lists of plain structs, and this lets walk skip what has no names.
func mayHoldNames(t reflect.Type) bool {
	if known, ok := namesInside.Load(t); ok {
		return known.(bool)
	}
	result := holdsNames(t, map[reflect.Type]bool{})
	namesInside.Store(t, result)
	return result
}

func holdsNames(t reflect.Type, visiting map[reflect.Type]bool) bool {
	if visiting[t] {
		return false // a type inside itself: its other fields decide
	}
	visiting[t] = true
	switch t.Kind() {
	case reflect.Interface:
		return true // known only when the value is there
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		return holdsNames(t.Elem(), visiting)
	case reflect.Struct:
		for i := range t.NumField() {
			field := t.Field(i)
			if field.IsExported() && (field.Tag.Get("i18n") != "" || holdsNames(field.Type, visiting)) {
				return true
			}
		}
	}
	return false
}

// keepStored is the name to save from an admin form. The form is filled from a
// translated row, so it sends a translation back when the name was not changed:
// then the stored name stays, and with it all its translations.
func keepStored(ctx context.Context, stored, submitted string, room bool) string {
	names := namesOf(ctx)
	shown := names.name(stored)
	if room {
		shown = names.room(stored)
	}
	if strings.Join(strings.Fields(submitted), " ") == strings.Join(strings.Fields(shown), " ") {
		return stored
	}
	return submitted
}

// ---------- Writing names ----------

// kazakhLetters are the letters that Kazakh has and Russian has not.
const kazakhLetters = "әғқңөұүһіӘҒҚҢӨҰҮҺІ"

// textLanguage guesses the language of a text: Latin letters are English, Cyrillic
// is Russian, and Cyrillic with enough Kazakh letters is Kazakh. A few Kazakh
// letters in a Russian text are a Kazakh name in it, so it takes 7% of the letters.
// A text without letters has no language: "".
func textLanguage(text string) string {
	kazakh, cyrillic, latin := 0, 0, 0
	for _, r := range text {
		switch {
		case strings.ContainsRune(kazakhLetters, r):
			kazakh++
			cyrillic++
		case unicode.Is(unicode.Cyrillic, r):
			cyrillic++
		case unicode.Is(unicode.Latin, r):
			latin++
		}
	}
	switch {
	case cyrillic == 0 && latin == 0:
		return ""
	case cyrillic < latin:
		return "en"
	case kazakh*100 >= cyrillic*7:
		return "kk"
	}
	return "ru"
}

// latinLetters spell Russian and Kazakh letters in Latin, as names are usually
// written in English in Kazakhstan.
var latinLetters = map[rune]string{
	'а': "a", 'ә': "a", 'б': "b", 'в': "v", 'г': "g", 'ғ': "g", 'д': "d", 'е': "e", 'ё': "yo",
	'ж': "zh", 'з': "z", 'и': "i", 'й': "y", 'к': "k", 'қ': "k", 'л': "l", 'м': "m", 'н': "n",
	'ң': "n", 'о': "o", 'ө': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ұ': "u",
	'ү': "u", 'ф': "f", 'х': "kh", 'һ': "h", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch",
	'ъ': "", 'ы': "y", 'і': "i", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
}

// latinSpelling writes a Cyrillic name in Latin letters: Тестбекова Ә.Ғ. becomes
// Testbekova A.G. An upper-case letter that becomes two (Ж, Ш) is Zh in a name and ZH
// in a word written in capitals.
func latinSpelling(name string) string {
	var b strings.Builder
	runes := []rune(name)
	for i, r := range runes {
		lower := unicode.ToLower(r)
		latin, known := latinLetters[lower]
		switch {
		case !known:
			b.WriteRune(r)
		case lower == r || latin == "":
			b.WriteString(latin)
		case i+1 < len(runes) && unicode.IsUpper(runes[i+1]):
			b.WriteString(strings.ToUpper(latin))
		default:
			first, size := utf8.DecodeRuneInString(latin)
			b.WriteRune(unicode.ToUpper(first))
			b.WriteString(latin[size:])
		}
	}
	return b.String()
}

// hasCyrillic tells whether a text has a Russian or Kazakh letter.
func hasCyrillic(text string) bool {
	return strings.IndexFunc(text, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) >= 0
}

// translationRow is one row of the translation table.
type translationRow struct {
	Source, Lang, Text string
}

// fitsTranslation tells whether a row can be stored: the limits of schema.sql. A
// text may be the name itself: Физика is the same in Russian and Kazakh, and the
// row says that this was checked.
func fitsTranslation(row translationRow) bool {
	return strings.TrimSpace(row.Source) != "" && strings.TrimSpace(row.Text) != "" &&
		utf8.RuneCountInString(row.Source) <= 1000 && len(row.Source) <= 2400 &&
		utf8.RuneCountInString(row.Text) <= 1000
}

// saveTranslations stores rows in one statement. With keep, a name that already
// has a text in the language keeps it: a spelling made here never replaces a
// translation that a person wrote. Rows that do not fit are left out.
func saveTranslations(ctx context.Context, q querier, rows []translationRow, keep bool) error {
	var sources, langs, texts []string
	seen := map[[2]string]bool{}
	for _, row := range rows {
		key := [2]string{row.Source, row.Lang}
		if !fitsTranslation(row) || seen[key] {
			continue
		}
		seen[key] = true
		sources, langs, texts = append(sources, row.Source), append(langs, row.Lang), append(texts, row.Text)
	}
	if len(sources) == 0 {
		return nil
	}
	onConflict := `DO UPDATE SET text = EXCLUDED.text`
	if keep {
		onConflict = `DO NOTHING`
	}
	_, err := q.Exec(ctx, `
		INSERT INTO translation (source, lang, text)
		SELECT * FROM unnest($1::text[], $2::text[], $3::text[])
		ON CONFLICT (source, lang) `+onConflict, sources, langs, texts)
	return err
}

// addLatinSpellings gives Cyrillic names of people their English spelling, unless
// they have one already.
func addLatinSpellings(ctx context.Context, q querier, people ...string) error {
	rows := []translationRow{}
	for _, name := range people {
		if hasCyrillic(name) {
			rows = append(rows, translationRow{Source: name, Lang: "en", Text: latinSpelling(name)})
		}
	}
	return saveTranslations(ctx, q, rows, true)
}
