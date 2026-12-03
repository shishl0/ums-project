package api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// messagesInCode reads the Go files of this package and collects the texts that
// reach people: the messages of badRequest, notFound, conflict and denied, the
// problems that the check functions return, and the notes of the WSP import.
func messagesInCode(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	add := func(expr ast.Expr) {
		switch e := expr.(type) {
		case *ast.BasicLit:
			if text, err := strconv.Unquote(e.Value); err == nil && e.Kind == token.STRING {
				found[text] = true
			}
		case *ast.CallExpr:
			if sel, ok := e.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Sprintf" && len(e.Args) > 0 {
				if lit, ok := e.Args[0].(*ast.BasicLit); ok {
					if text, err := strconv.Unquote(lit.Value); err == nil {
						found[text] = true
					}
				}
			}
		}
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") || strings.HasPrefix(file, "i18n") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.CallExpr:
				if ident, ok := n.Fun.(*ast.Ident); ok && len(n.Args) > 0 &&
					slices.Contains([]string{"badRequest", "notFound", "conflict", "denied", "skip"}, ident.Name) {
					add(n.Args[0])
				}
				if sel, ok := n.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "New" && len(n.Args) == 1 {
					if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "errors" {
						if lit, ok := n.Args[0].(*ast.BasicLit); ok {
							text, _ := strconv.Unquote(lit.Value)
							if text != "" && strings.ToUpper(text[:1]) == text[:1] { // internal errors start in lower case
								add(lit)
							}
						}
					}
				}
			case *ast.KeyValueExpr:
				if key, ok := n.Key.(*ast.Ident); ok && (key.Name == "Note" || key.Name == "Message") {
					add(n.Value)
				}
			case *ast.AssignStmt:
				for i, lhs := range n.Lhs {
					if sel, ok := lhs.(*ast.SelectorExpr); ok && sel.Sel.Name == "Note" && i < len(n.Rhs) {
						add(n.Rhs[i])
					}
				}
			case *ast.FuncDecl:
				if strings.HasPrefix(n.Name.Name, "check") || n.Name.Name == "findStudentConflicts" {
					ast.Inspect(n.Body, func(inner ast.Node) bool {
						if ret, ok := inner.(*ast.ReturnStmt); ok && len(ret.Results) > 0 {
							add(ret.Results[0])
						}
						return true
					})
				}
			}
			return true
		})
	}
	messages := []string{}
	for text := range found {
		if text != "" && strings.ContainsAny(text[:1], "ABCDEFGHIJKLMNOPQRSTUVWXYZ%") {
			messages = append(messages, text)
		}
	}
	slices.Sort(messages)
	return messages
}

func TestEveryMessageHasARussianTranslation(t *testing.T) {
	catalog := map[string]bool{}
	for _, pair := range russianCatalog {
		catalog[pair[0]] = true
	}
	missing := []string{}
	for _, message := range messagesInCode(t) {
		if !catalog[message] {
			missing = append(missing, message)
		}
	}
	if len(missing) > 0 {
		if os.Getenv("SHOW_MISSING") != "" {
			for _, message := range missing {
				t.Logf("%q", message)
			}
		}
		t.Errorf("%d messages have no Russian translation (run with SHOW_MISSING=1 to list them)", len(missing))
	}
}

func TestCatalogEntriesHaveTheSameParts(t *testing.T) {
	for _, pair := range russianCatalog {
		en := strings.Count(pair[0], "%s") + strings.Count(pair[0], "%d") + strings.Count(pair[0], "%q")
		ru := strings.Count(pair[1], "%s")
		if en != ru || strings.Contains(pair[1], "%d") || strings.Contains(pair[1], "%q") {
			t.Errorf("%q has %d parts, its translation %q has %d (use only %%s there)", pair[0], en, pair[1], ru)
		}
	}
}

func TestTranslateFillsTheParts(t *testing.T) {
	got := translate("ru", "Time conflict with CS101 (Mon 10:00-11:30).")
	if got != "Накладка по времени с CS101 (Пн 10:00-11:30)." {
		t.Errorf("%q", got)
	}
	if got := translate("ru", "You already have an enrollment in CS101 (status: Confirmed)."); got != "У вас уже есть запись на CS101 (статус: подтверждена)." {
		t.Errorf("%q", got)
	}
	if got := translate("en", "Time conflict with CS101 (Mon 10:00-11:30)."); got != "Time conflict with CS101 (Mon 10:00-11:30)." {
		t.Errorf("English must not change: %q", got)
	}
	if got := translate("ru", "A message nobody wrote down."); got != "A message nobody wrote down." {
		t.Errorf("an unknown message stays as it is: %q", got)
	}
	if got := translate("ru", "Subject is required."); got != "Поле «Тема» обязательно." {
		t.Errorf("%q", got)
	}
}

func TestRussianAnswersFromTheServer(t *testing.T) {
	s := newSite(t)
	one := s.as(studentOne)
	request, _ := http.NewRequest(http.MethodPost, s.url+"/api/enrollments",
		strings.NewReader(`{"student_id":"25B000101","course_code":"CS150"}`))
	request.Header.Set("X-Language", "ru")
	response, err := one.http.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var answer struct {
		Message  string   `json:"message"`
		Problems []string `json:"problems"`
	}
	if err := decodeBody(response, &answer); err != nil {
		t.Fatal(err)
	}
	if answer.Message != "Накладка по времени с CS101 (Пн 10:00-11:30)." || answer.Problems[0] != answer.Message {
		t.Errorf("%+v", answer)
	}
	// Without the header the answer stays English, as the old tests expect.
	one.enroll(studentOne, "CS150").rejected("Time conflict with CS101 (Mon 10:00-11:30)")
}

// The Kazakh catalog translates the same messages as the Russian one, in the same
// order, so the test above covers both languages.
func TestKazakhCatalogHasTheSameMessages(t *testing.T) {
	if len(kazakhCatalog) != len(russianCatalog) {
		t.Fatalf("Kazakh has %d messages, Russian %d", len(kazakhCatalog), len(russianCatalog))
	}
	for i, pair := range kazakhCatalog {
		if pair[0] != russianCatalog[i][0] {
			t.Errorf("message %d: Kazakh has %q, Russian %q", i, pair[0], russianCatalog[i][0])
		}
	}
}

// A Kazakh text names its parts %[1]s, %[2]s... and uses each part exactly once.
func TestKazakhTextsUseEveryPartOnce(t *testing.T) {
	for _, pair := range kazakhCatalog {
		parts := strings.Count(pair[0], "%s") + strings.Count(pair[0], "%d") + strings.Count(pair[0], "%q")
		rest := pair[1]
		for n := 1; n <= parts; n++ {
			ref := "%[" + strconv.Itoa(n) + "]s"
			if strings.Count(pair[1], ref) != 1 {
				t.Errorf("%q: its translation %q must use %s once", pair[0], pair[1], ref)
			}
			rest = strings.ReplaceAll(rest, ref, "")
		}
		if strings.Contains(rest, "%") {
			t.Errorf("%q: its translation %q has a part that does not exist", pair[0], pair[1])
		}
		if strings.TrimSpace(pair[1]) == "" {
			t.Errorf("%q has no Kazakh text", pair[0])
		}
	}
}

func TestTranslateToKazakh(t *testing.T) {
	english := "Time conflict with CS101 (Mon 10:00-11:30)."
	got := translate("kk", english)
	if got == english || !strings.Contains(got, "CS101") || !strings.Contains(got, "Дс 10:00-11:30") {
		t.Errorf("%q", got)
	}
	if got := translate("kk", "You already have an enrollment in CS101 (status: Confirmed)."); !strings.Contains(got, "CS101") || !strings.Contains(got, "расталған") {
		t.Errorf("%q", got)
	}
	if got := translate("kk", "Subject is required."); !strings.Contains(got, "Тақырып") {
		t.Errorf("%q", got)
	}
	if got := translate("kk", "A message nobody wrote down."); got != "A message nobody wrote down." {
		t.Errorf("an unknown message stays as it is: %q", got)
	}
}

func TestKazakhAnswersFromTheServer(t *testing.T) {
	s := newSite(t)
	one := s.as(studentOne)
	request, _ := http.NewRequest(http.MethodPost, s.url+"/api/enrollments",
		strings.NewReader(`{"student_id":"25B000101","course_code":"CS150"}`))
	request.Header.Set("X-Language", "kk")
	response, err := one.http.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var answer struct {
		Message  string   `json:"message"`
		Problems []string `json:"problems"`
	}
	if err := decodeBody(response, &answer); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(answer.Message, "Дс 10:00-11:30") || strings.Contains(answer.Message, "Time conflict") ||
		len(answer.Problems) == 0 || answer.Problems[0] != answer.Message {
		t.Errorf("%+v", answer)
	}
}

// A note of the WSP import can hold several messages, and a name with an initial
// ("Test I.") must not break one of them in two: then it stayed in English.
func TestTranslateSentencesKeepsNamesWithInitials(t *testing.T) {
	note := "Instructor conflict: Test I. already teaches CS101 (Mon 10:00-11:30). New instructor: Test I.."
	for lang, want := range map[string][]string{
		"ru": {"Накладка у преподавателя: Test I. уже ведёт CS101 (Пн 10:00-11:30).", "Test I.."},
		"kk": {"Оқытушының уақыт қайшылығы: Test I. бұл уақытта CS101 курсын (Дс 10:00-11:30) жүргізеді.", "Test I.."},
	} {
		got := translateSentences(lang, note)
		for _, part := range want {
			if !strings.Contains(got, part) {
				t.Errorf("%s: %q does not contain %q", lang, got, part)
			}
		}
		if strings.Contains(got, "already teaches") || strings.Contains(got, "New instructor") {
			t.Errorf("%s: a message stayed in English: %q", lang, got)
		}
	}
	if got := translateSentences("en", note); got != note {
		t.Errorf("English must not change: %q", got)
	}
}

// acronym is a name that is the same in every language, such as GPA or ECTS.
var acronym = regexp.MustCompile(`^[A-Z]{2,6}$`)

// No Kazakh text of the server is an English text left as it was: once the parts
// are taken out, something Kazakh must remain.
func TestKazakhTextsAreNotEnglish(t *testing.T) {
	parts := regexp.MustCompile(`%\[\d+\]s|%[sdq]`)
	for _, pair := range kazakhCatalog {
		if acronym.MatchString(pair[0]) {
			continue
		}
		english := strings.TrimSpace(parts.ReplaceAllString(pair[0], ""))
		kazakh := strings.TrimSpace(parts.ReplaceAllString(pair[1], ""))
		if english != "" && kazakh == english {
			t.Errorf("%q is not translated", pair[0])
		}
		if english != "" && !regexp.MustCompile(`[\p{Cyrillic}]`).MatchString(kazakh) {
			t.Errorf("%q has no Kazakh words: %q", pair[0], pair[1])
		}
	}
}

// Every message the server can send comes back in Kazakh when Kazakh is asked
// for, and in Russian when Russian is: the two languages work the same way.
func TestEveryMessageTranslatesToKazakhAndRussian(t *testing.T) {
	sample := regexp.MustCompile(`%[sdq]`)
	for _, pair := range russianCatalog {
		if acronym.MatchString(pair[0]) {
			continue
		}
		message := sample.ReplaceAllStringFunc(pair[0], func(verb string) string {
			if verb == "%d" {
				return "7"
			}
			if verb == "%q" {
				return `"X1"`
			}
			return "CS101"
		})
		for _, lang := range []string{"ru", "kk"} {
			if got := translate(lang, message); got == message {
				t.Errorf("%s: %q stays English", lang, message)
			}
		}
	}
}
