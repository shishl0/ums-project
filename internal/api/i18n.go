package api

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// Messages for people are written in English in the code. When the page asks for
// Russian or Kazakh with the X-Language header, the answer is translated here, in
// one place: the rules keep one text each, and the tests keep checking the English one.
//
// A catalog entry is a pair of format strings. The English one becomes a pattern,
// so "Time conflict with %s (%s)." matches the real message and gives back its
// parts. A Russian text takes them with %s in the same order; a Kazakh text names
// them %[1]s, %[2]s..., because Kazakh often puts them in another order.

// requestLanguage is "ru" or "kk" when the page asked for Russian or Kazakh, otherwise "en".
func requestLanguage(r *http.Request) string {
	header := strings.ToLower(r.Header.Get("X-Language"))
	switch {
	case strings.HasPrefix(header, "ru"):
		return "ru"
	case strings.HasPrefix(header, "kk"), strings.HasPrefix(header, "kz"):
		return "kk"
	}
	return "en"
}

func (c *call) lang() string { return requestLanguage(c.r) }

type translation struct {
	pattern *regexp.Regexp
	text    string
}

// language is one translation of the messages: its catalog, the words for the parts
// that come from data, and how it says "(has " inside a conflict that is itself a part.
type language struct {
	entries []translation
	words   map[string]string
	has     string
}

var languages = map[string]*language{}

func compileCatalog(catalog [][2]string) []translation {
	entries := make([]translation, 0, len(catalog))
	for _, pair := range catalog {
		pattern := regexp.QuoteMeta(pair[0])
		pattern = strings.NewReplacer(`%s`, `(.+?)`, `%d`, `(-?\d+)`, `%q`, `"(.*?)"`).Replace(pattern)
		entries = append(entries, translation{pattern: regexp.MustCompile("^" + pattern + "$"), text: pair[1]})
	}
	return entries
}

func init() {
	languages["ru"] = &language{entries: compileCatalog(russianCatalog), words: russianWords, has: "(уже есть "}
	languages["kk"] = &language{entries: compileCatalog(kazakhCatalog), words: kazakhWords, has: "(сабағы бар: "}
}

// russianWords translates the parts that come from data: days, statuses, field
// names. Course codes, names and numbers stay as they are.
var russianWords = map[string]string{
	"Mon": "Пн", "Tue": "Вт", "Wed": "Ср", "Thu": "Чт", "Fri": "Пт", "Sat": "Сб", "Sun": "Вс",
	"Confirmed": "подтверждена", "Completed": "завершена", "Rejected": "отменена", "Waitlisted": "в очереди",
	"Open": "открыта", "In progress": "в работе", "Resolved": "решена",
	"Subject": "Тема", "Message": "Сообщение", "Reason": "Причина", "Title": "Заголовок", "Text": "Текст",
	"Full name": "ФИО", "Department": "Кафедра", "Room": "Аудитория", "Reply": "Ответ",
}

// kazakhWords are the same words in Kazakh. Statuses are written as they read in
// the middle of a sentence, field names as the name of a form field.
var kazakhWords = map[string]string{
	"Mon": "Дс", "Tue": "Сс", "Wed": "Ср", "Thu": "Бс", "Fri": "Жм", "Sat": "Сб", "Sun": "Жс",
	"Confirmed": "расталған", "Completed": "аяқталған", "Rejected": "болдырылмаған", "Waitlisted": "күту тізімінде",
	"Open": "ашық", "In progress": "қаралуда", "Resolved": "шешілген",
	"Subject": "Тақырып", "Message": "Хабарлама", "Reason": "Себеп", "Title": "Тақырыбы", "Text": "Мәтін",
	"Full name": "Аты-жөні", "Department": "Кафедра", "Room": "Аудитория", "Reply": "Жауап",
}

var dayPattern = regexp.MustCompile(`\b(Mon|Tue|Wed|Thu|Fri|Sat|Sun)\b`)

// numberedPart is %[1]s in a Kazakh text.
var numberedPart = regexp.MustCompile(`%\[(\d+)\]s`)

func (l *language) part(part string) string {
	if word, known := l.words[part]; known {
		return word
	}
	part = strings.ReplaceAll(part, "(has ", l.has)
	return dayPattern.ReplaceAllStringFunc(part, func(day string) string { return l.words[day] })
}

// translate returns the message in the language; an unknown message stays English.
func translate(lang, message string) string {
	l := languages[lang]
	if l == nil {
		return message
	}
	for _, entry := range l.entries {
		match := entry.pattern.FindStringSubmatch(message)
		if match == nil {
			continue
		}
		parts := match[1:]
		if numberedPart.MatchString(entry.text) {
			return numberedPart.ReplaceAllStringFunc(entry.text, func(ref string) string {
				n, _ := strconv.Atoi(numberedPart.FindStringSubmatch(ref)[1])
				if n < 1 || n > len(parts) {
					return ref
				}
				return l.part(parts[n-1])
			})
		}
		text := entry.text
		for _, part := range parts {
			text = strings.Replace(text, "%s", l.part(part), 1)
		}
		return text
	}
	return message
}

// translateSentences translates a text of several messages, one sentence at a time.
func translateSentences(lang, text string) string {
	if languages[lang] == nil || text == "" {
		return text
	}
	// A name with an initial ("Test I.") also ends in ". ", so cutting at every
	// ". " can break one message in two. The longest run of pieces that the
	// catalog knows is taken as one message.
	pieces := strings.SplitAfter(text, ". ")
	translated := []string{}
	for start := 0; start < len(pieces); {
		taken := 1
		message := strings.TrimSpace(pieces[start])
		for end := len(pieces); end > start; end-- {
			candidate := strings.TrimSpace(strings.Join(pieces[start:end], ""))
			if translate(lang, candidate) != candidate {
				taken, message = end-start, candidate
				break
			}
		}
		translated = append(translated, translate(lang, message))
		start += taken
	}
	return strings.Join(translated, " ")
}

func translateAll(lang string, messages []string) []string {
	translated := make([]string, len(messages))
	for i, message := range messages {
		translated[i] = translate(lang, message)
	}
	return translated
}
