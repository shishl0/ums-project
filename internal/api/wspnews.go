package api

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
)

// The news page of WSP, copied as text, is a date line, the title and sometimes a
// short text:
//
//	OCTOBER 30, 2026    11:16     0
//	CLASSES ARE CANCELLED
//	Classes of lecturer Test are cancelled on Friday
//
// The number after the time is a counter on the page and means nothing here. WSP
// cannot be read from outside, so this text is the way in: the registrar pastes it
// on the import page, or it lies in the WSP folder as news.txt.

var wspNewsDatePattern = regexp.MustCompile(`(?i)^([a-z]+)\s+(\d{1,2}),\s*(\d{4})\s+(\d{1,2}:\d{2})(?:\s+\d+)?$`)

var wspPageNumber = regexp.MustCompile(`^\d+$`)

// wspNews is one item of the news page. Versions are the same news in the other
// languages, which become its translations (mergeWspVersions).
type wspNews struct {
	Title, Body string
	Published   time.Time
	Versions    map[string]wspNews
}

// wspVersionGap is how far apart WSP posts the versions of one news item.
const wspVersionGap = 2 * time.Minute

// mergeWspVersions joins the versions of one news item. WSP posts some news once in
// each language, a minute or two apart: "Library hours change", then the same in
// Kazakh and in Russian. Neighbours within wspVersionGap of the first one,
// each in a language not seen yet, are one news item: the Russian one is kept, and
// the others become its translations. Anything else stays as it is.
func mergeWspVersions(items []wspNews) []wspNews {
	merged := []wspNews{}
	for start := 0; start < len(items); {
		byLang := map[string]wspNews{}
		end := start
		for ; end < len(items); end++ {
			lang := textLanguage(items[end].Title)
			gap := items[end].Published.Sub(items[start].Published).Abs()
			if _, seen := byLang[lang]; lang == "" || seen || gap > wspVersionGap {
				break
			}
			byLang[lang] = items[end]
		}
		if end-start < 2 {
			merged = append(merged, items[start])
			start++
			continue
		}
		mainLang := "ru"
		for _, lang := range []string{"ru", "kk", "en"} {
			if _, found := byLang[lang]; found {
				mainLang = lang
				break
			}
		}
		main := byLang[mainLang]
		main.Versions = map[string]wspNews{}
		for lang, version := range byLang {
			if lang != mainLang {
				main.Versions[lang] = version
			}
		}
		merged = append(merged, main)
		start = end
	}
	return merged
}

// versionTranslations are the translations that the versions of a news item give
// its title and its text.
func (item wspNews) versionTranslations() []translationRow {
	rows := []translationRow{}
	for _, lang := range nameLanguages {
		version, found := item.Versions[lang]
		if !found {
			continue
		}
		rows = append(rows, translationRow{Source: item.Title, Lang: lang, Text: version.Title})
		if item.Body != "" && version.Body != "" {
			rows = append(rows, translationRow{Source: item.Body, Lang: lang, Text: version.Body})
		}
	}
	return rows
}

// cleanWspLine removes what the page puts between the words of a line: non-breaking
// spaces, and the icons of its font, which copy as private-use characters.
func cleanWspLine(line string) string {
	visible := strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Co, r) {
			return -1
		}
		return r
	}, line)
	return strings.Join(strings.Fields(visible), " ")
}

// parseWspNewsDate reads a date line. Times on WSP are local to the university.
func parseWspNewsDate(line string) (time.Time, bool) {
	parts := wspNewsDatePattern.FindStringSubmatch(line)
	if parts == nil {
		return time.Time{}, false
	}
	month := strings.ToUpper(parts[1][:1]) + strings.ToLower(parts[1][1:])
	published, err := time.ParseInLocation("January 2 2006 15:04",
		fmt.Sprintf("%s %s %s %s", month, parts[2], parts[3], parts[4]), almaty)
	return published, err == nil
}

// parseWspNews reads the page. Text before the first date line is the page heading.
// The versions of one news item in several languages come back as one item.
func parseWspNews(text string) []wspNews {
	return mergeWspVersions(parseWspNewsItems(text))
}

func parseWspNewsItems(text string) []wspNews {
	items := []wspNews{}
	for _, raw := range strings.Split(text, "\n") {
		line := cleanWspLine(raw)
		if line == "" {
			continue
		}
		if published, isDate := parseWspNewsDate(line); isDate {
			items = append(items, wspNews{Published: published})
			continue
		}
		if len(items) == 0 || wspPageNumber.MatchString(line) {
			continue // the page heading, or the page numbers under the list
		}
		item := &items[len(items)-1]
		switch {
		case item.Title == "":
			item.Title = line
		case item.Body == "":
			item.Body = line
		default:
			item.Body += "\n" + line
		}
	}
	return items
}

// wspNewsCategory sorts news by words in the title and the text. WSP has no
// categories of its own, and it writes in three languages.
func wspNewsCategory(item wspNews) string {
	text := strings.ToUpper(item.Title + " " + item.Body)
	has := func(words ...string) bool {
		for _, word := range words {
			if strings.Contains(text, word) {
				return true
			}
		}
		return false
	}
	switch {
	case has("ОТМЕН", "ОТРАБОТ", "ПЕРЕНОС", "CANCEL"):
		return "Cancellation"
	case has("РЕГИСТРАЦ", "ТІРКЕЛУ", "REGISTRATION"):
		return "Registration"
	case has("ЭКЗАМЕН", "ЕМТИХАН", "EXAM", "СЕССИ"):
		return "Exams"
	case has("ПРАЗДНИК", "ВЫХОДН", "МЕРЕКЕ", "КАНИКУЛ", "HOLIDAY"):
		return "Holiday"
	}
	return "General"
}

// saveWspNews saves one item and says what happened to it. The unique index on
// news makes a second import of the same page harmless.
func saveWspNews(ctx context.Context, tx pgx.Tx, item wspNews) (WspResult, error) {
	result := WspResult{Line: item.Title}
	switch length := len([]rune(item.Title)); {
	case length == 0:
		result.Action, result.Note = "skipped", "This date line has no title after it."
		return result, nil
	case length > 160:
		result.Action, result.Note = "skipped", "The title is longer than 160 characters."
		return result, nil
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO news (title, body, category, author, source, created_at, updated_at)
		VALUES ($1, $2, $3, 'WSP', 'WSP', $4, $4)
		ON CONFLICT (title, body, created_at) WHERE source = 'WSP' DO NOTHING`,
		item.Title, item.Body, wspNewsCategory(item), item.Published)
	if err != nil {
		return result, err
	}
	result.Action = "unchanged"
	if tag.RowsAffected() == 1 {
		result.Action = "created"
	}
	if len(item.Versions) > 0 {
		result.Note = "Its versions in other languages became its translations."
		if err := saveTranslations(ctx, tx, item.versionTranslations(), false); err != nil {
			return result, err
		}
	}
	return result, nil
}

// importWspNews saves the pasted news page. With dry_run the registrar sees what
// would happen, and the transaction is rolled back.
func (s *Server) importWspNews(c *call) (any, error) {
	var in struct {
		Text   string `json:"text"`
		DryRun bool   `json:"dry_run"`
	}
	if err := c.read(&in); err != nil {
		return nil, err
	}
	items := parseWspNews(in.Text)
	if len(items) == 0 {
		return nil, badRequest("No news was found. Copy the WSP news page together with its date lines.")
	}
	if len(items) > wspMaxLines {
		return nil, badRequest(fmt.Sprintf("Too many items: the limit is %d.", wspMaxLines))
	}

	ctx := c.ctx()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) // does nothing after a commit

	results := []WspResult{}
	for _, item := range items {
		result, err := saveWspNews(ctx, tx, item)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	defer s.forgetNames() // news in other languages became translations
	return finishWspImport(ctx, tx, c.user, "News", in.DryRun, len(items), translateNotes(c.lang(), results))
}
