package api

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/cdproto/runtime"
	"github.com/chromedp/chromedp"

	"projectums/web"
)

// The look is tested in a real browser (Chrome or Chromium, driven by chromedp):
// every page of every role, in English, Russian and Kazakh, at the width of a
// laptop, a small laptop (where the sidebar is narrow), a tablet and a phone. On
// each page:
//
//   - the page does not scroll sideways;
//   - no element is wider than its box: nothing spills out, is cut, or needs to be
//     scrolled sideways inside a box;
//   - no element sticks out of the box it sits in;
//   - no placeholder is longer than its field.
//
// Then the Kazakh and the Russian pages are compared: Latin words that only the
// Kazakh page has are English that was left untranslated.
//
// Without a browser the test is skipped; UMS_CHROME names one that is not in the
// usual place. -short skips it too, because it visits about 360 pages.

var browserPaths = []string{
	"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	"/Applications/Chromium.app/Contents/MacOS/Chromium",
	"/usr/bin/google-chrome",
	"/usr/bin/chromium",
	"/usr/bin/chromium-browser",
}

func findBrowser() string {
	if path := os.Getenv("UMS_CHROME"); path != "" {
		return path
	}
	for _, path := range browserPaths {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

// measureStyle stops motion, so the page is measured as it ends up, and shows the
// parts that would rise in while scrolling.
const measureStyle = `
	*, *::before, *::after { animation: none !important; transition: none !important; }
	.reveal { opacity: 1 !important; transform: none !important; }`

// findProblems runs in the page and returns what does not fit, and the page's text.
const findProblems = `(() => {
	const problems = [];
	const name = (element) => {
		let text = element.tagName.toLowerCase();
		if (element.id) text += "#" + element.id;
		const classes = [...element.classList].filter((c) => !["morph-in", "morph-flash", "reveal", "revealed", "rv", "sortable"].includes(c)).slice(0, 2);
		if (classes.length) text += "." + classes.join(".");
		const words = (element.innerText || element.value || element.placeholder || "").replace(/\s+/g, " ").trim().slice(0, 48);
		return words ? text + " \"" + words + "\"" : text;
	};
	const root = document.documentElement;
	if (root.scrollWidth > root.clientWidth + 1) problems.push("the page scrolls sideways: " + root.scrollWidth + "px in " + root.clientWidth + "px");
	const shown = (element) => {
		const style = getComputedStyle(element);
		if (style.display === "none" || style.visibility === "hidden") return false;
		const box = element.getBoundingClientRect();
		return box.width > 0 && box.height > 0;
	};
	// Blocks of a timeline or a week grid are drawn to scale; a short lesson has no
	// room for its text, and its title tells it. Everything else must fit.
	const toScale = ".track .lesson, .class-block, .class-block *";
	const measure = document.createElement("canvas").getContext("2d");
	const scopes = ["#page", ".sidebar", ".topbar", ".tabbar", ".login"].map((s) => document.querySelector(s)).filter(Boolean);
	const seen = new Set();
	for (const scope of scopes) {
		if (!shown(scope)) continue;
		for (const element of [scope, ...scope.querySelectorAll("*")]) {
			if (seen.has(element)) continue;
			seen.add(element);
			if (!shown(element) || element.closest("svg, .visually-hidden, option") || element.matches(toScale)) continue;
			const style = getComputedStyle(element);
			const field = ["INPUT", "TEXTAREA", "SELECT"].includes(element.tagName);
			if (!field && style.display !== "inline" && element.scrollWidth > element.clientWidth + 1) {
				const kind = style.overflowX === "visible" ? "spills out of its box" : style.overflowX === "hidden" || style.overflowX === "clip" ? "is cut" : "needs sideways scrolling";
				problems.push(kind + ": " + name(element) + " (" + element.scrollWidth + "px in " + element.clientWidth + "px)");
				continue;
			}
			const parent = element.parentElement;
			if (parent && style.position !== "absolute" && style.position !== "fixed") {
				const box = element.getBoundingClientRect();
				const outer = parent.getBoundingClientRect();
				if (box.right > outer.right + 1.5 || box.left < outer.left - 1.5) problems.push("sticks out of its box: " + name(element) + " in " + name(parent));
			}
			if (element.tagName === "INPUT" && element.placeholder && !element.value) { // a textarea's placeholder wraps
				measure.font = style.fontWeight + " " + style.fontSize + " " + style.fontFamily;
				const room = element.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
				if (measure.measureText(element.placeholder).width > room + 1) problems.push("the placeholder is cut: " + name(element));
			}
		}
	}
	return { problems, text: (document.getElementById("page") || document.body).innerText };
})()`

// waitFor goes to a page of the site and waits until it is drawn.
const waitFor = `(async (path) => {
	const page = path.split("?")[0];
	if (location.hash !== "#/" + path) {
		window.umsRendered = null;
		location.hash = "#/" + path;
	}
	const until = Date.now() + 10000;
	while (Date.now() < until) {
		if (window.umsRendered === page) {
			await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
			return true;
		}
		await new Promise((done) => setTimeout(done, 25));
	}
	return false;
})`

type pageCheck struct {
	Problems []string `json:"problems"`
	Text     string   `json:"text"`
}

func evaluate(js string, into any) chromedp.Action {
	return chromedp.Evaluate(js, into, func(p *runtime.EvaluateParams) *runtime.EvaluateParams {
		return p.WithAwaitPromise(true)
	})
}

func TestPagesFitTheirBoxesInEveryLanguageAndWidth(t *testing.T) {
	if testing.Short() {
		t.Skip("the browser test visits about 360 pages; it is skipped with -short")
	}
	browser := findBrowser()
	if browser == "" {
		t.Skip("no Chrome or Chromium found; set UMS_CHROME to run the browser test")
	}
	s := newSiteWith(t, Options{Web: web.Files})
	options := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browser), chromedp.WindowSize(1280, 900))
	allocator, stopAllocator := chromedp.NewExecAllocator(context.Background(), options...)
	defer stopAllocator()
	ctx, stopBrowser := chromedp.NewContext(allocator)
	defer stopBrowser()
	ctx, stop := context.WithTimeout(ctx, 8*time.Minute)
	defer stop()

	problems := map[string][]string{} // problem -> where it was seen
	texts := map[string]string{}      // account|page|language -> text, at laptop width
	visited := 0
	for _, account := range []string{studentOne, instructorA, registrar} {
		var ok bool
		login := fmt.Sprintf(`fetch("/api/logout", {method: "POST"}).then(() => fetch("/api/login", {method: "POST",
			headers: {"Content-Type": "application/json"}, body: JSON.stringify({login: %q, password: "demo"})})).then((r) => r.ok)`, account)
		if err := chromedp.Run(ctx, chromedp.Navigate(s.url+"/"), evaluate(login, &ok)); err != nil || !ok {
			t.Fatalf("log in as %s: %v", account, err)
		}
		for _, width := range []int64{1280, 1024, 820, 390} {
			for _, lang := range []string{"en", "ru", "kk"} {
				setup := fmt.Sprintf(`localStorage.setItem("ums-language", %q); localStorage.setItem("ums-theme", "light"); location.hash = ""; true`, lang)
				var pages []string
				err := chromedp.Run(ctx,
					emulation.SetDeviceMetricsOverride(width, 900, 1, width < 760),
					evaluate(setup, &ok),
					chromedp.Reload(),
					evaluate(waitFor+`("home")`, &ok),
					evaluate(fmt.Sprintf(`(() => { const style = document.createElement("style"); style.textContent = %q; document.head.appendChild(style);
						return Views[Auth.user.role].pages.filter((page) => !page.hidden).map((page) => page.path).concat(["search?q=Test"]); })()`, measureStyle), &pages),
				)
				if err != nil || !ok {
					t.Fatalf("open the site as %s, %d px, %s: %v", account, width, lang, err)
				}
				for _, page := range pages {
					var check pageCheck
					if err := chromedp.Run(ctx, evaluate(waitFor+fmt.Sprintf(`(%q)`, page), &ok)); err != nil || !ok {
						t.Errorf("%s did not draw %s (%d px, %s)", account, page, width, lang)
						continue
					}
					if err := chromedp.Run(ctx, evaluate(findProblems, &check)); err != nil {
						t.Fatalf("measure %s: %v", page, err)
					}
					visited++
					where := fmt.Sprintf("%s %s %dpx %s", account, page, width, lang)
					for _, problem := range check.Problems {
						problems[problem] = append(problems[problem], where)
					}
					if width == 1280 {
						texts[account+"|"+page+"|"+lang] = check.Text
					}
				}
			}
		}
	}
	if visited < 300 {
		t.Errorf("only %d pages were visited", visited)
	}

	found := []string{}
	for problem, places := range problems {
		found = append(found, fmt.Sprintf("%s — %d times, first on %s", problem, len(places), places[0]))
	}
	slices.Sort(found)
	for i, problem := range found {
		if i == 40 {
			t.Errorf("... and %d more", len(found)-40)
			break
		}
		t.Error(problem)
	}

	// Latin words that only the Kazakh page has are untranslated English: the data
	// (names, codes, WSP) is the same in both languages.
	latin := regexp.MustCompile(`[A-Za-z][A-Za-z'’]{2,}`)
	for key, kazakh := range texts {
		if !strings.HasSuffix(key, "|kk") {
			continue
		}
		russianWords := map[string]bool{}
		for _, word := range latin.FindAllString(texts[strings.TrimSuffix(key, "|kk")+"|ru"], -1) {
			russianWords[word] = true
		}
		left := []string{}
		for _, word := range latin.FindAllString(kazakh, -1) {
			if !russianWords[word] && !slices.Contains(left, word) {
				left = append(left, word)
			}
		}
		if len(left) > 0 {
			t.Errorf("the Kazakh page %s has English that the Russian page has not: %s", strings.TrimSuffix(key, "|kk"), strings.Join(left, ", "))
		}
	}
	t.Logf("visited %d pages", visited)
}
