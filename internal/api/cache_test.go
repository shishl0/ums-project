package api

import (
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"projectums/web"
)

// fetch sends a GET with extra headers through the client's own cookies.
func (c *client) fetch(path string, headers map[string]string) (*http.Response, []byte) {
	c.t.Helper()
	request, err := http.NewRequest(http.MethodGet, c.site.url+path, nil)
	if err != nil {
		c.t.Fatal(err)
	}
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := c.http.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		c.t.Fatal(err)
	}
	return response, body
}

// index.html names every file it loads with its version, and a versioned address
// may be kept by the browser for a year: a reload then asks for nothing but the page.
func TestPageFilesAreVersionedAndKeptForAYear(t *testing.T) {
	browser := newSiteWith(t, Options{Web: web.Files}).browser()
	_, index := browser.fetch("/", nil)
	match := regexp.MustCompile(`href="css/styles\.css\?v=([0-9a-f]{12})"`).FindSubmatch(index)
	if match == nil {
		t.Fatalf("index.html does not version styles.css: %s", index)
	}
	if !strings.Contains(string(index), `src="js/app.js?v=`) {
		t.Error("index.html does not version app.js")
	}
	versioned, _ := browser.fetch("/css/styles.css?v="+string(match[1]), nil)
	if got := versioned.Header.Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
		t.Errorf("a versioned file is kept as %q", got)
	}
	for _, address := range []string{"/css/styles.css", "/css/styles.css?v=000000000000", "/"} {
		answer, _ := browser.fetch(address, nil)
		if got := answer.Header.Get("Cache-Control"); got != "no-cache" {
			t.Errorf("%s is kept as %q, want no-cache", address, got)
		}
	}
}

// A GET of data carries an ETag. When the browser sends it back and nothing has
// changed, the answer is 304 with no body; after a change the tag is different.
func TestDataAnswersAreNotSentAgainWhenUnchanged(t *testing.T) {
	s := newSite(t)
	student := s.as(studentOne)
	first, body := student.fetch("/api/students/"+studentOne+"/records", nil)
	tag := first.Header.Get("ETag")
	if first.StatusCode != http.StatusOK || !strings.HasPrefix(tag, `W/"`) || len(body) == 0 {
		t.Fatalf("status %d, ETag %q", first.StatusCode, tag)
	}
	if got := first.Header.Get("Cache-Control"); got != "private, no-cache" {
		t.Errorf("Cache-Control %q", got)
	}
	again, body := student.fetch("/api/students/"+studentOne+"/records", map[string]string{"If-None-Match": tag})
	if again.StatusCode != http.StatusNotModified || len(body) != 0 {
		t.Errorf("unchanged data: status %d with %d bytes", again.StatusCode, len(body))
	}
	student.enroll(studentOne, "MA201").ok()
	changed, body := student.fetch("/api/students/"+studentOne+"/records", map[string]string{"If-None-Match": tag})
	if changed.StatusCode != http.StatusOK || changed.Header.Get("ETag") == tag || len(body) == 0 {
		t.Errorf("changed data: status %d, same tag %v", changed.StatusCode, changed.Header.Get("ETag") == tag)
	}
}

// The tag is a hash of the answer, so another person or another language, whose
// answer is different, never gets 304 for someone else's copy.
func TestDataTagsDifferByPersonAndLanguage(t *testing.T) {
	s := newSite(t)
	one, _ := s.as(studentOne).fetch("/api/me", nil)
	two, _ := s.as(studentTwo).fetch("/api/me", nil)
	if one.Header.Get("ETag") == two.Header.Get("ETag") {
		t.Error("two people got the same tag for /api/me")
	}
	office := s.as(registrar)
	english, _ := office.fetch("/api/rooms/day?day=Monday", nil)
	russian, _ := office.fetch("/api/rooms/day?day=Monday", map[string]string{"X-Language": "ru"})
	if english.StatusCode != http.StatusBadRequest || russian.StatusCode != http.StatusBadRequest {
		t.Fatalf("statuses %d and %d", english.StatusCode, russian.StatusCode)
	}
	if english.Header.Get("ETag") != "" {
		t.Error("an error answer has an ETag")
	}
	news, _ := office.fetch("/api/news", nil)
	newsRU, _ := office.fetch("/api/news", map[string]string{"X-Language": "ru"})
	if news.Header.Get("ETag") == "" || newsRU.Header.Get("ETag") == "" {
		t.Error("the news answer has no tag")
	}
}
