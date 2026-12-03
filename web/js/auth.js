// Login happens on the server: it checks the password hash and keeps the session.
// The browser only remembers who is signed in, to draw the right menu.
//
// One account has one session: a login on another device ends this one, and the
// server then answers 401 with the reason, which the login page shows. Tabs of
// one browser share the session cookie, so a login or a logout in one tab changes
// who is signed in in all of them: that tab tells the others (BroadcastChannel).
// A tab also asks the server again when it comes back into view, and every 15
// seconds while it is in view, so a session that ended elsewhere shows by itself.
const SESSION_CHECK_MS = 15000;

const Auth = {
  user: null,
  endedMessage: null, // why the session ended; the login page shows it
  changes: 0, // logins and logouts of this tab, so a slow check cannot undo one
  channel: "BroadcastChannel" in window ? new BroadcastChannel("ums-auth") : null,

  async login(login, password) {
    const answer = await request("POST", "/api/login", { login, password });
    Auth.changes++;
    Auth.user = answer;
    Auth.endedMessage = null;
    Auth.tellOtherTabs("login");
    return answer;
  },

  async logout() {
    await request("POST", "/api/logout");
    Auth.changes++;
    Auth.user = null;
    Auth.tellOtherTabs("logout");
  },

  // After a page reload the session cookie is still there, so the server is asked.
  // A session that is over comes back as 401 with the reason, kept for the login page.
  async currentUser() {
    if (Auth.user) return Auth.user;
    try {
      Auth.user = await request("GET", "/api/me");
    } catch (error) {
      if (error.status !== 401) throw error;
      Auth.endedMessage = error.message;
      Auth.user = null;
    }
    return Auth.user;
  },

  // refreshName asks the server again who is signed in, after a change of language:
  // the name at the top of the page comes from the data, in the page's language.
  async refreshName() {
    if (!Auth.user) return;
    try {
      const now = await request("GET", "/api/me");
      if (now && Auth.user && now.login === Auth.user.login) Auth.user = now;
    } catch (error) {
      // The old name stays; the next check of the session tells the rest.
    }
  },

  // The server said the session is over: the banner says why at once, and App.show
  // asks once more who is signed in (nobody, or another tab has just signed in).
  // The other tabs are told the reason too: the answer that brought it also made
  // the browser forget the cookie, so the server would not tell them again.
  sessionEnded(message) {
    if (!Auth.user) return;
    message = message || t("Your session has ended. Please log in again.");
    Auth.changes++;
    Auth.user = null;
    forgetAnswers();
    UI.warning(message);
    Auth.tellOtherTabs("ended", message);
    App.show();
  },

  // check asks the server who is signed in now. A session that ended elsewhere
  // answers 401, which send() hands to sessionEnded. A check asked for while one is
  // on its way runs right after it: what happened meanwhile is not missed.
  async check(signedOutMessage) {
    if (Auth.checking) {
      Auth.again = signedOutMessage || Auth.again || true;
      return;
    }
    Auth.checking = true;
    const changes = Auth.changes;
    let now;
    try {
      now = await request("GET", "/api/me");
    } catch (error) {
      now = undefined; // a 401 is handled already; without a connection, the next check tells
    }
    Auth.checking = false;
    if (now !== undefined && changes === Auth.changes) await Auth.follow(now, signedOutMessage);
    const again = Auth.again;
    Auth.again = null;
    if (again) await Auth.check(typeof again === "string" ? again : undefined);
  },

  // follow draws the page for whoever the server says is signed in, when that is
  // not who the tab shows: a login or a logout in another tab.
  async follow(now, signedOutMessage) {
    const before = Auth.user ? Auth.user.login : null;
    if ((now ? now.login : null) === before) return;
    Auth.changes++;
    forgetAnswers();
    Auth.user = now;
    if (!now) Auth.endedMessage = signedOutMessage || t("Your session has ended. Please log in again.");
    await App.show();
    if (now && before) UI.warning(t("You logged in as {name} in another tab.", { name: now.name }));
  },

  tellOtherTabs(kind, message) {
    if (Auth.channel) Auth.channel.postMessage({ kind, message });
  },

  getDemoAccounts() {
    return request("GET", "/api/demo-accounts");
  }
};

if (Auth.channel) {
  Auth.channel.onmessage = ({ data }) => {
    const signedOut = { logout: t("You logged out in another tab."), ended: data && data.message };
    Auth.check(data && signedOut[data.kind]);
  };
}
document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "visible") Auth.check();
});
setInterval(() => {
  if (document.visibilityState === "visible" && Auth.user) Auth.check();
}, SESSION_CHECK_MS);
