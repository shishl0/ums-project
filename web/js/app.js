const ROLE_LABELS = { student: "Student", instructor: "Instructor", registrar: "Registrar office" };

// PAGE_ICONS gives every page its symbol in the sidebar and in the tab bar.
const PAGE_ICONS = {
  home: "home", courses: "book", schedule: "calendar", grades: "chart", transcript: "doc", complaints: "bubble",
  news: "news", search: "search", "my-courses": "book", attendance: "clipboard", rooms: "door", enrollments: "list",
  admin: "shield", transcripts: "doc", reports: "pie", log: "clock", wsp: "tray", notifications: "bell", medcenter: "medical"
};

const App = {
  layoutUser: null,
  lastPath: null,
  renders: 0,

  // The page is the part of the address after #/, without ?query.
  currentPath() {
    return location.hash.replace(/^#\/?/, "").split("?")[0];
  },

  query() {
    return new URLSearchParams(location.hash.split("?")[1] || "");
  },

  async show() {
    let user;
    try {
      user = await Auth.currentUser();
    } catch (error) {
      UI.error(error.message);
      return;
    }
    if (!user) {
      // Nobody is signed in (any more): whatever the last user had open goes, and
      // a page still loading for them stops (the ticket below).
      App.layoutUser = null;
      App.lastPath = null;
      App.renders++;
      clearInterval(App.bellTimer);
      App.closeNotifications();
      UI.closeDialog(true);
      await Views.login.render(document.getElementById("app"));
      if (Auth.user) return; // another tab signed in meanwhile: its page is drawn instead
      if (Auth.endedMessage) UI.warning(Auth.endedMessage);
      Auth.endedMessage = null;
      App.rendered("login");
      return;
    }
    Auth.endedMessage = null;

    const pages = Views[user.role].pages;
    const fresh = App.layoutUser !== user.login;
    const path = App.currentPath();
    let page = path ? pages.find((item) => item.path === path) : pages[0];
    if (!page) {
      // The address of a page of another role. Right after a login it is left from
      // the account before, so the home page opens quietly; otherwise it is refused.
      if (!fresh) UI.error(t("Access denied: that page is not available for your role."));
      page = pages[0];
      history.replaceState(null, "", `#/${page.path}`);
    }

    if (fresh) App.drawLayout(user, pages);
    App.markCurrentMenuItem(page);
    document.title = `${t(page.title)} - UMS`;
    document.getElementById("topbar-title").textContent = t(page.title);

    // A new page fades the old one out, shows a skeleton if the data is slow, and
    // lets the new one rise in. Drawing the same page again just updates it.
    const container = document.getElementById("page");
    const navigating = fresh || App.lastPath !== page.path;
    App.lastPath = page.path;
    const ticket = ++App.renders;
    // Drawing the same page again updates it in place (UI.morph): only what changed
    // is touched. A new page is drawn from scratch and slides in from the side it
    // comes from: further down the menu from the right, back up from the left.
    container.dataset.morph = navigating ? "0" : "1";
    if (navigating) {
      const visible = pages.filter((item) => !item.hidden);
      const index = visible.indexOf(page);
      const forward = App.lastIndex === undefined || index < 0 || index >= App.lastIndex;
      App.lastIndex = index;
      container.classList.remove("dir-forward", "dir-back");
      if (!App.quiet) container.classList.add(forward ? "dir-forward" : "dir-back");
    }
    if (navigating && !fresh && !App.quiet && container.children.length) {
      container.classList.add("leaving");
      await UI.wait(150);
      if (ticket !== App.renders) return;
    }
    if (navigating) window.scrollTo(0, 0);
    const oldFirst = container.firstElementChild;
    const slow = navigating
      ? setTimeout(() => {
          if (ticket === App.renders && container.firstElementChild === oldFirst) {
            container.classList.remove("leaving");
            container.innerHTML = UI.skeleton();
          }
        }, 240)
      : null;
    UI.progress.start();
    try {
      await page.render(container, user);
    } catch (error) {
      UI.error(error.message);
    } finally {
      clearTimeout(slow);
      UI.progress.done();
    }
    if (ticket !== App.renders) return; // a newer page is already on its way
    container.classList.remove("leaving");
    UI.enhance(container);
    App.watchTitle(container); // the large title is a new element after every drawing
    if (navigating && !App.quiet) UI.animateIn(container);
    App.rendered(page.path);
  },

  // rendered tells that a page is drawn: the browser tests wait for it.
  rendered(path) {
    window.umsRendered = path;
    document.dispatchEvent(new CustomEvent("ums:rendered", { detail: path }));
  },

  drawLayout(user, pages) {
    App.layoutUser = user.login;
    App.indicatorPlaced = false;
    const visible = pages.filter((item) => !item.hidden);
    const link = (item) =>
      `<a href="#/${item.path}" data-path="${item.path}">${UI.icon(PAGE_ICONS[item.path] || "doc")}<span>${UI.esc(t(item.title))}</span></a>`;
    document.getElementById("app").innerHTML = `
      <div class="shell" id="shell">
        <aside class="sidebar" id="sidebar" aria-label="${UI.esc(t("Main menu"))}">
          <a class="brand" href="#/${pages[0].path}">
            <span class="brand-icon">${UI.icon("cap")}</span>
            <span><span class="brand-name">UMS</span><span class="brand-sub">${UI.esc(t("University Management System"))}</span></span>
          </a>
          <form class="side-search" id="top-search" role="search" novalidate>
            ${UI.icon("search")}
            <input id="top-search-input" type="search" aria-label="${UI.esc(t("Search courses, people, news"))}" placeholder="${UI.esc(t("Search"))}">
          </form>
          <nav class="nav" id="nav"><span class="nav-indicator instant" id="nav-indicator" aria-hidden="true"></span>${visible.map(link).join("")}</nav>
          <div class="sidebar-foot">
            <div class="user-card">${UI.avatar(user.name)}<span class="user-text"><span class="user-name">${UI.esc(user.name)}</span><span class="user-role">${UI.esc(t(ROLE_LABELS[user.role]))}</span></span></div>
            <div class="setting"><span>${UI.esc(t("Language"))}</span>${UI.languageSwitch()}</div>
            <div class="setting"><span>${UI.esc(t("Appearance"))}</span>${UI.themeSwitch()}</div>
            <div class="side-actions">
              ${user.role === "registrar" && user.demo ? `<button type="button" class="button small" id="reset-button">${UI.icon("refresh")}<span>${UI.esc(t("Reset demo data"))}</span></button>` : ""}
              <button type="button" class="button small" id="logout-button">${UI.icon("logout")}<span>${UI.esc(t("Log out"))}</span></button>
            </div>
          </div>
        </aside>
        <div class="drawer-scrim" id="drawer-scrim"></div>
        <div class="main">
          <header class="topbar" id="topbar">
            <button type="button" class="icon-button menu-button" id="menu-button" aria-label="${UI.esc(t("Menu"))}" aria-controls="sidebar" aria-expanded="false">${UI.icon("menu")}</button>
            <span class="topbar-title" id="topbar-title"></span>
            <div class="topbar-actions" id="topbar-actions"></div>
          </header>
          <main class="page" id="page" data-morph="0"></main>
        </div>
        <nav class="tabbar" aria-label="${UI.esc(t("Main menu"))}">
          ${visible.slice(0, 4).map(link).join("")}
          <button type="button" id="tab-more" aria-controls="sidebar">${UI.icon("more")}<span>${UI.esc(t("More"))}</span></button>
        </nav>
      </div>`;

    App.morphInPlace(document.getElementById("page"));
    document.querySelectorAll("#nav a").forEach((link, index) => link.style.setProperty("--n", index));
    UI.setupTilt();
    const sidebar = document.getElementById("sidebar");
    UI.connectLanguageSwitch(sidebar);
    UI.connectThemeSwitch(sidebar);
    UI.enhance(sidebar);

    document.getElementById("top-search").onsubmit = (event) => {
      event.preventDefault();
      const text = document.getElementById("top-search-input").value.trim();
      const target = `#/search?q=${encodeURIComponent(text)}`;
      App.toggleDrawer(false);
      if (location.hash === target) App.show();
      else location.hash = target;
    };
    document.getElementById("logout-button").onclick = UI.safely(async () => {
      await Auth.logout();
      UI.clearMessage();
      App.toggleDrawer(false);
      // The address loses its page without a hashchange, which would draw the login page twice.
      history.replaceState(null, "", location.pathname + location.search);
      await App.show();
    });
    const resetButton = document.getElementById("reset-button");
    if (resetButton) resetButton.onclick = App.askToReset;

    document.getElementById("menu-button").onclick = () => App.toggleDrawer(true);
    document.getElementById("tab-more").onclick = () => App.toggleDrawer(true);
    document.getElementById("drawer-scrim").onclick = () => App.toggleDrawer(false);
    sidebar.querySelectorAll(".nav a").forEach((item) => item.addEventListener("click", () => App.toggleDrawer(false)));

    App.setupTopBar();
    if (typeof App.setupBell === "function") App.setupBell(user);
  },

  // setupBell puts the notifications bell in the top bar, with the number of unread
  // ones. Only students get notifications, so only they see it.
  setupBell(user) {
    clearInterval(App.bellTimer);
    App.notifications = null;
    if (user.role !== "student" || typeof Api.getNotifications !== "function") return;
    document.getElementById("topbar-actions").insertAdjacentHTML(
      "beforeend",
      `<button type="button" class="icon-button" id="bell" aria-label="${UI.esc(t("Notifications"))}" aria-haspopup="dialog" aria-expanded="false">${UI.icon("bell")}</button>`
    );
    document.getElementById("bell").onclick = UI.safely(App.toggleNotifications);
    App.refreshBell();
    App.bellTimer = setInterval(App.refreshBell, 30000);
  },

  async refreshBell() {
    const bell = document.getElementById("bell");
    if (!bell) return;
    let data;
    try {
      data = await Api.getNotifications();
    } catch (error) {
      return; // the bell is a hint; a failed refresh is not worth a message
    }
    App.notifications = data;
    const count = data.unread > 9 ? "9+" : String(data.unread);
    const dot = bell.querySelector(".dot");
    if (data.unread === 0 && dot) dot.remove();
    if (data.unread > 0 && (!dot || dot.textContent !== count)) {
      if (dot) dot.remove();
      bell.insertAdjacentHTML("beforeend", `<span class="dot">${count}</span>`);
    }
    const link = document.querySelector('.nav a[data-path="notifications"]');
    if (link) {
      const old = link.querySelector(".nav-count");
      if (old && (data.unread === 0 || old.textContent !== count)) old.remove();
      if (data.unread > 0 && !link.querySelector(".nav-count")) link.insertAdjacentHTML("beforeend", `<span class="nav-count">${count}</span>`);
    }
  },

  // toggleNotifications opens the latest notifications under the bell and marks them read.
  async toggleNotifications() {
    if (document.getElementById("note-popover")) {
      App.closeNotifications();
      return;
    }
    const data = App.notifications || (await Api.getNotifications());
    const icons = { retake: "refresh", attendance: "clipboard", complaint: "bubble", checkin: "check" };
    const tints = { retake: "var(--orange)", attendance: "var(--red)", complaint: "var(--indigo)", checkin: "var(--green)" };
    const items = data.items.slice(0, 12);
    const popover = document.createElement("div");
    popover.className = "popover";
    popover.id = "note-popover";
    popover.setAttribute("role", "dialog");
    popover.setAttribute("aria-label", t("Notifications"));
    popover.innerHTML = `
      <div class="popover-head">
        <h2>${UI.esc(t("Notifications"))}</h2>
        <a class="button small plain" href="#/notifications">${UI.esc(t("All"))}</a>
      </div>
      ${items.length === 0
        ? `<p class="popover-empty">${UI.esc(t("You have no notifications yet."))}</p>`
        : `<ul class="popover-list">${items
            .map((item, index) => `
              <li class="${item.read_at ? "" : "unread"}" style="--r:${index}">
                <span class="chip-icon" style="--tint:${tints[item.kind] || "var(--blue)"}">${UI.icon(icons[item.kind] || "bell")}</span>
                <span><span class="note-text">${UI.esc(notificationText(item))}</span><span class="note-time">${UI.dateTime(item.created_at)}</span></span>
              </li>`)
            .join("")}</ul>`}`;
    document.body.appendChild(popover);
    document.getElementById("bell").setAttribute("aria-expanded", "true");
    popover.querySelector("a").addEventListener("click", () => App.closeNotifications());
    setTimeout(() => document.addEventListener("click", App.closeNotificationsOutside), 0);
    document.addEventListener("keydown", App.closeNotificationsOnEscape);
    if (data.unread > 0) {
      await Api.markNotificationsRead();
      App.refreshBell();
    }
  },

  closeNotifications() {
    const popover = document.getElementById("note-popover");
    document.removeEventListener("click", App.closeNotificationsOutside);
    document.removeEventListener("keydown", App.closeNotificationsOnEscape);
    const bell = document.getElementById("bell");
    if (bell) bell.setAttribute("aria-expanded", "false");
    if (!popover) return;
    popover.removeAttribute("id");
    popover.classList.add("closing");
    setTimeout(() => popover.remove(), 180);
  },

  closeNotificationsOutside(event) {
    if (!event.target.closest(".popover") && !event.target.closest("#bell")) App.closeNotifications();
  },

  closeNotificationsOnEscape(event) {
    if (event.key === "Escape") App.closeNotifications();
  },

  // morphInPlace makes the pages' own `container.innerHTML = ...` update the page in
  // place while the same page is drawn again: the views stay as they are, and only
  // the elements that differ change. A new page still gets fresh elements.
  morphInPlace(page) {
    const native = Object.getOwnPropertyDescriptor(Element.prototype, "innerHTML");
    Object.defineProperty(page, "innerHTML", {
      configurable: true,
      get() {
        return native.get.call(this);
      },
      set(html) {
        if (this.dataset.morph === "1") UI.morph(this, html);
        else native.set.call(this, html);
      }
    });
  },

  // toggleDrawer slides the sidebar in and out on a phone.
  toggleDrawer(open) {
    const shell = document.getElementById("shell");
    if (!shell) return;
    shell.classList.toggle("drawer-open", open);
    const button = document.getElementById("menu-button");
    if (button) button.setAttribute("aria-expanded", String(open));
    if (open) {
      const first = shell.querySelector(".nav a");
      if (first) first.focus({ preventScroll: true });
    }
  },

  // setupTopBar makes the bar turn translucent once the page scrolls under it.
  setupTopBar() {
    if (App.scrollWatched) return;
    App.scrollWatched = true;
    window.addEventListener(
      "scroll",
      () => {
        const bar = document.getElementById("topbar");
        if (bar) bar.classList.toggle("scrolled", window.scrollY > 4);
      },
      { passive: true }
    );
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape") App.toggleDrawer(false);
    });
  },

  // watchTitle shows the small title in the top bar when the large one scrolls away.
  watchTitle(container) {
    if (App.titleObserver) App.titleObserver.disconnect();
    const bar = document.getElementById("topbar");
    const heading = container.querySelector(":scope > h1");
    if (!bar) return;
    if (!heading || !("IntersectionObserver" in window)) {
      bar.classList.add("show-title");
      return;
    }
    bar.classList.remove("show-title");
    App.titleObserver = new IntersectionObserver(
      ([entry]) => bar.classList.toggle("show-title", !entry.isIntersecting),
      { rootMargin: "-56px 0px 0px 0px" }
    );
    App.titleObserver.observe(heading);
  },

  markCurrentMenuItem(page) {
    document.querySelectorAll(".nav a, .tabbar a").forEach((link) => {
      if (link.dataset.path === page.path) link.setAttribute("aria-current", "page");
      else link.removeAttribute("aria-current");
    });
    const more = document.getElementById("tab-more");
    if (more) {
      const inTabs = document.querySelector(`.tabbar a[data-path="${page.path}"]`);
      if (inTabs) more.removeAttribute("aria-current");
      else more.setAttribute("aria-current", "page");
    }
    const indicator = document.getElementById("nav-indicator");
    const active = document.querySelector(`.nav a[data-path="${page.path}"]`);
    if (!indicator) return;
    if (!active) {
      indicator.style.opacity = "0";
      return;
    }
    indicator.style.opacity = "1";
    indicator.style.setProperty("--y", `${active.offsetTop}px`);
    indicator.style.setProperty("--h", `${active.offsetHeight}px`);
    if (!App.indicatorPlaced) {
      App.indicatorPlaced = true;
      void indicator.offsetWidth;
      requestAnimationFrame(() => indicator.classList.remove("instant"));
    }
  },

  askToReset() {
    const body = UI.openDialog(t("Reset demo data?"), `
      <p>${UI.esc(t("All enrollments, grades, complaints, news and other changes will be lost for everybody, and the starting data will come back."))}</p>
      <div class="dialog-actions">
        <button type="button" class="button danger" id="confirm-reset">${UI.esc(t("Reset"))}</button>
        <button type="button" class="button" id="keep-data">${UI.esc(t("Keep my changes"))}</button>
      </div>`);
    body.querySelector("#keep-data").onclick = () => UI.closeDialog();
    body.querySelector("#confirm-reset").onclick = UI.safely(async (event) => {
      const button = event.currentTarget;
      button.disabled = true; // the reset takes a few seconds; a second click must not start another
      button.classList.add("busy");
      try {
        await Api.resetDemoData();
      } finally {
        button.disabled = false;
        button.classList.remove("busy");
      }
      UI.closeDialog();
      UI.success(t("Demo data has been restored."));
      await App.show();
    });
  }
};

window.addEventListener("hashchange", async () => {
  UI.clearMessage();
  UI.closeDialog(true);
  App.toggleDrawer(false);
  App.closeNotifications();
  // A page may draw from the answers of the last half minute without asking the
  // server, so the session is checked beside it: one that ended on another device
  // opens the login page on this very click.
  if (Auth.user) Auth.check();
  await App.show();
});

App.show();
