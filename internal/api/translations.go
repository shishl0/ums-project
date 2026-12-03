package api

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// The Translations tab of the admin panel: every name that the data uses, with its
// texts in English, Russian and Kazakh (schema.sql, table translation). The office
// fills in what is missing, for example the titles of a course made here.

// TranslationItem is one name of the data. The texts are the rows of the table, as
// they are; Shown is what the pages show in each language, a room translated by its
// building too. Lang is the language of the name, as far as its letters tell.
type TranslationItem struct {
	Source  string            `json:"source"`
	Kinds   []string          `json:"kinds"` // where the name is used: Course, Instructor...
	EN      string            `json:"en"`
	RU      string            `json:"ru"`
	KK      string            `json:"kk"`
	Shown   map[string]string `json:"shown" db:"-"`
	Lang    string            `json:"lang" db:"-"`
	Missing bool              `json:"missing" db:"-"`
}

// translationItemsQuery lists the names that the data uses. A room is listed when
// it has letters, and so is the building in the parentheses after a room number:
// "Корпус №2" is translated once for all its rooms. A news text too long for the
// table is left out.
const translationItemsQuery = `
	WITH rooms AS (
		SELECT room FROM course UNION SELECT room FROM course_lesson UNION SELECT room FROM med_specialist
	), used (source, kind) AS (
		SELECT title, 'Course' FROM course
		UNION SELECT department, 'Department' FROM instructor
		UNION SELECT full_name, 'Instructor' FROM instructor
		UNION SELECT full_name, 'Student' FROM student
		UNION SELECT full_name, 'Med center' FROM med_specialist
		UNION SELECT btrim(substring(room FROM '\(([^()]*)\)\s*$')), 'Building' FROM rooms
		      WHERE room ~ '^[^(]*[0-9][^(]*\([^()]*[[:alpha:]][^()]*\)\s*$'
		UNION SELECT room, 'Room' FROM rooms WHERE room ~ '[[:alpha:]]'
		UNION SELECT title, 'News' FROM news
		UNION SELECT body, 'News' FROM news WHERE body <> '' AND char_length(body) <= 1000
	)
	SELECT u.source, array_agg(DISTINCT u.kind ORDER BY u.kind) AS kinds,
	       COALESCE(en.text, '') AS en, COALESCE(ru.text, '') AS ru, COALESCE(kk.text, '') AS kk
	FROM used u
	LEFT JOIN translation en ON en.source = u.source AND en.lang = 'en'
	LEFT JOIN translation ru ON ru.source = u.source AND ru.lang = 'ru'
	LEFT JOIN translation kk ON kk.source = u.source AND kk.lang = 'kk'
	WHERE btrim(u.source) <> '' AND octet_length(u.source) <= 2400
	GROUP BY u.source, en.text, ru.text, kk.text
	ORDER BY min(CASE u.kind WHEN 'Course' THEN 1 WHEN 'Department' THEN 2 WHEN 'Instructor' THEN 3
	                         WHEN 'Student' THEN 4 WHEN 'Med center' THEN 5 WHEN 'Building' THEN 6
	                         WHEN 'Room' THEN 7 ELSE 8 END), u.source`

// personKinds are the kinds of names that belong to people.
var personKinds = []string{"Instructor", "Student", "Med center"}

// translationMissing tells whether a language that needs a text has none: no row,
// and the page would show the name as it is. A Cyrillic name of a person needs only
// its English spelling, as Russian and Kazakh write names alike; a Latin one needs
// nothing. Rooms are mostly numbers and never count.
func translationMissing(item TranslationItem) bool {
	if item.Lang == "" || slices.Equal(item.Kinds, []string{"Room"}) {
		return false
	}
	person := !slices.ContainsFunc(item.Kinds, func(kind string) bool { return !slices.Contains(personKinds, kind) })
	texts := map[string]string{"en": item.EN, "ru": item.RU, "kk": item.KK}
	for _, lang := range nameLanguages {
		if lang == item.Lang || (person && lang != "en") {
			continue
		}
		if texts[lang] == "" && item.Shown[lang] == item.Source {
			return true
		}
	}
	return false
}

func (s *Server) adminTranslations(c *call) (any, error) {
	ctx := c.ctx()
	items, err := queryAll[TranslationItem](ctx, s.db, translationItemsQuery)
	if err != nil {
		return nil, err
	}
	dicts := map[string]translator{}
	for _, lang := range nameLanguages {
		dict, err := s.namesIn(ctx, lang)
		if err != nil {
			return nil, err
		}
		dicts[lang] = translator{dict}
	}
	missing := 0
	for i := range items {
		item := &items[i]
		item.Lang = textLanguage(item.Source)
		item.Shown = map[string]string{}
		for _, lang := range nameLanguages {
			if slices.Contains(item.Kinds, "Room") {
				item.Shown[lang] = dicts[lang].room(item.Source)
			} else {
				item.Shown[lang] = dicts[lang].name(item.Source)
			}
		}
		item.Missing = translationMissing(*item)
		if item.Missing {
			missing++
		}
	}
	return map[string]any{"items": items, "missing": missing}, nil
}

// adminSaveTranslation keeps the texts of one name. An empty text removes the row:
// the pages then show the name as it is. A text that is the name itself is kept, as
// a sign that the name is the same in that language.
func (s *Server) adminSaveTranslation(c *call) (any, error) {
	var in struct {
		Source string `json:"source"`
		EN     string `json:"en"`
		RU     string `json:"ru"`
		KK     string `json:"kk"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Source) == "" {
		return nil, badRequest("Choose a name to translate.")
	}
	if utf8.RuneCountInString(in.Source) > 1000 || len(in.Source) > 2400 {
		return nil, badRequest("This name is too long to be translated: the limit is 1000 characters.")
	}
	texts := map[string]string{"en": strings.TrimSpace(in.EN), "ru": strings.TrimSpace(in.RU), "kk": strings.TrimSpace(in.KK)}
	for _, text := range texts {
		if utf8.RuneCountInString(text) > 1000 {
			return nil, badRequest("A translation is too long: the limit is 1000 characters.")
		}
	}
	ctx := c.ctx()
	err := pgx.BeginFunc(ctx, s.db, func(tx pgx.Tx) error {
		for _, lang := range nameLanguages {
			text := texts[lang]
			if text == "" {
				if _, err := tx.Exec(ctx, `DELETE FROM translation WHERE source = $1 AND lang = $2`, in.Source, lang); err != nil {
					return err
				}
				continue
			}
			_, err := tx.Exec(ctx, `
				INSERT INTO translation (source, lang, text) VALUES ($1, $2, $3)
				ON CONFLICT (source, lang) DO UPDATE SET text = EXCLUDED.text`, in.Source, lang, text)
			if err != nil {
				return err
			}
		}
		return addLog(ctx, tx, c.user, "Edit translations", in.Source)
	})
	s.forgetNames()
	if err != nil {
		return nil, err
	}
	return done, nil
}
