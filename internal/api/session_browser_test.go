package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/chromedp/chromedp"

	"projectums/web"
)

// One session per account, seen in a real browser (Chrome, as in layout_test.go):
//
//   - two tabs of one browser share the session, so a login or a logout in one
//     tab is followed by the other at once;
//   - a login on another device ends the session here: the next click, or the
//     check every few seconds, opens the login page with the reason;
//   - after that, an account of another role logs in without "Access denied".
func TestBrowserTabsFollowTheSessionAndHearWhyItEnded(t *testing.T) {
	if testing.Short() {
		t.Skip("the browser test is skipped with -short")
	}
	browser := findBrowser()
	if browser == "" {
		t.Skip("no Chrome or Chromium found; set UMS_CHROME to run the browser test")
	}
	s := newSiteWith(t, Options{Demo: true, Web: web.Files})
	options := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(browser), chromedp.WindowSize(1280, 900))
	allocator, stopAllocator := chromedp.NewExecAllocator(context.Background(), options...)
	defer stopAllocator()
	// A newer Chrome sends events this chromedp does not know; that noise is dropped.
	quiet := chromedp.WithErrorf(func(format string, args ...any) {
		if !strings.Contains(format, "unmarshal event") {
			t.Logf(format, args...)
		}
	})
	tabA, stopA := chromedp.NewContext(allocator, quiet)
	defer stopA()

	run := func(tab context.Context, what string, actions ...chromedp.Action) {
		t.Helper()
		ctx, cancel := context.WithTimeout(tab, 30*time.Second)
		defer cancel()
		if err := chromedp.Run(ctx, actions...); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}
	// waitUntil waits until a condition in the page is true.
	waitUntil := func(tab context.Context, what, condition string) {
		t.Helper()
		var ok bool
		run(tab, what, evaluate(`(async () => {
			const until = Date.now() + 10000;
			while (Date.now() < until) {
				if (`+condition+`) return true;
				await new Promise((done) => setTimeout(done, 25));
			}
			return false;
		})()`, &ok))
		if !ok {
			var state string
			run(tab, "read the page", evaluate(`JSON.stringify({ drawn: window.umsRendered, hash: location.hash,
				user: Auth.user && Auth.user.login, message: `+shownMessage+` })`, &state))
			t.Fatalf("%s: it did not happen; the page: %s", what, state)
		}
	}
	open := func(tab context.Context, what string) {
		t.Helper()
		// The first Run makes the tab, which lives as long as the context of that
		// Run: it must not be one with a timeout.
		if err := chromedp.Run(tab); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		run(tab, what, chromedp.Navigate(s.url+"/"))
		waitUntil(tab, what, `window.umsRendered === "login" || window.umsRendered === "home"`)
	}
	// logIn presses the demo account's button on the login page.
	logIn := func(tab context.Context, login string) {
		t.Helper()
		waitUntil(tab, "the login page shows "+login, fmt.Sprintf(`!!document.querySelector('[data-login=%q]')`, login))
		var ok bool
		run(tab, "log in as "+login, evaluate(fmt.Sprintf(`document.querySelector('[data-login=%q]').click(), true`, login), &ok))
	}
	signedInAs := func(login string) string {
		return fmt.Sprintf(`window.umsRendered === "home" && Auth.user && Auth.user.login === %q && !!document.getElementById("logout-button")`, login)
	}
	onLoginPage := `window.umsRendered === "login" && !Auth.user && !!document.getElementById("login-form")`
	says := func(text string) string {
		return fmt.Sprintf(`%s.includes(%q)`, shownMessage, text)
	}

	open(tabA, "open the site in tab A")
	tabB, stopB := chromedp.NewContext(tabA) // a second tab of the same browser: same cookie
	defer stopB()
	open(tabB, "open the site in tab B")

	// A login in tab A: tab B follows.
	logIn(tabA, studentOne)
	waitUntil(tabA, "tab A is signed in", signedInAs(studentOne))
	waitUntil(tabB, "tab B follows the login of tab A", signedInAs(studentOne))

	// A logout in tab B: tab A follows and says why.
	var ok bool
	run(tabB, "log out in tab B", evaluate(`document.getElementById("logout-button").click(), true`, &ok))
	waitUntil(tabB, "tab B shows the login page", onLoginPage)
	waitUntil(tabA, "tab A follows the logout", onLoginPage+` && `+says("You logged out in another tab."))

	// The registrar logs in in tab A and opens a page of their own.
	logIn(tabA, registrar)
	waitUntil(tabA, "tab A is the registrar", signedInAs(registrar))
	waitUntil(tabB, "tab B is the registrar too", signedInAs(registrar))
	run(tabA, "open the admin page", evaluate(`location.hash = "#/admin", true`, &ok))
	waitUntil(tabA, "the admin page is drawn", `window.umsRendered === "admin"`)

	// Another device (its own cookies) logs in to the same account.
	device, stopDevice := chromedp.NewContext(tabA, chromedp.WithNewBrowserContext())
	defer stopDevice()
	open(device, "open the site on another device")
	logIn(device, registrar)
	waitUntil(device, "the other device is the registrar", signedInAs(registrar))
	waitUntil(device, "the other device is told that a session ended", says("This account was open on another device."))

	// Tab A's next click is refused with the reason; tab B hears it from tab A.
	run(tabA, "open another page in tab A", evaluate(`location.hash = "#/log", true`, &ok))
	waitUntil(tabA, "tab A shows the login page with the reason", onLoginPage+` && `+says("this account was opened on another device"))
	waitUntil(tabB, "tab B shows the login page with the reason", onLoginPage+` && `+says("this account was opened on another device"))

	// A student logs in where the registrar's page was open: no "Access denied".
	logIn(tabA, studentOne)
	waitUntil(tabA, "the student gets the home page", signedInAs(studentOne)+` && location.hash === "#/home"`)
	var message string
	run(tabA, "read the banner", evaluate(shownMessage, &message))
	if strings.Contains(message, "Access denied") {
		t.Errorf("the new login was greeted with %q", message)
	}

	// The check every few seconds (or on coming back to the tab) finds a session that
	// ended elsewhere without any click: here it is called at once.
	run(device, "log out on the other device", evaluate(`document.getElementById("logout-button").click(), true`, &ok))
	waitUntil(device, "the other device shows the login page", onLoginPage)
	logIn(device, studentOne)
	waitUntil(device, "the other device is the student", signedInAs(studentOne))
	run(tabA, "check the session in tab A", evaluate(`Auth.check(), true`, &ok))
	waitUntil(tabA, "tab A shows the login page with the reason", onLoginPage+` && `+says("this account was opened on another device"))
}

// shownMessage is the text of the banner at the top of the page.
const shownMessage = `((document.querySelector("#message-area .message:not(.leaving) .message-text") || {}).textContent || "")`
