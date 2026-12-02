const Views = {};

// The icons are drawn here as simple strokes on a 24 x 24 grid, in the spirit of
// the system symbols of Apple's apps. They take the colour of the text around them.
const ICONS = {
  home: '<path d="M3.5 10.5 12 3.8l8.5 6.7"/><path d="M5.5 9.2V20h4.8v-5.6h3.4V20h4.8V9.2"/>',
  book: '<path d="M5 4.5A1.5 1.5 0 0 1 6.5 3H19v15H6.5A1.5 1.5 0 0 0 5 19.5z"/><path d="M5 19.5A1.5 1.5 0 0 0 6.5 21H19"/><path d="M9 7.5h6"/>',
  calendar: '<rect x="3.5" y="5" width="17" height="15.5" rx="3"/><path d="M3.5 10h17M8 3v4M16 3v4"/>',
  chart: '<path d="M4 20.5h16"/><path d="M7 17v-5M12 17V7M17 17v-8"/>',
  doc: '<path d="M14 3.5H7.5a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h9a2 2 0 0 0 2-2V8z"/><path d="M14 3.5V8h4.5"/><path d="M9 12.5h6M9 16h6"/>',
  bubble: '<path d="M20.5 11.5a8 8 0 0 1-11.7 7.1L4 19.8l1.3-4.3A8 8 0 1 1 20.5 11.5z"/>',
  news: '<path d="M4 5.5A1.5 1.5 0 0 1 5.5 4h10A1.5 1.5 0 0 1 17 5.5V19a1.5 1.5 0 0 0 1.5 1.5H6A2 2 0 0 1 4 18.5z"/><path d="M17 9h2.5a.5.5 0 0 1 .5.5V19a1.5 1.5 0 0 1-1.5 1.5"/><path d="M7.5 8.5h6M7.5 12h6M7.5 15.5h4"/>',
  search: '<circle cx="11" cy="11" r="6.5"/><path d="m20 20-4.2-4.2"/>',
  people: '<circle cx="9" cy="8.5" r="3.2"/><path d="M3 19.5a6 6 0 0 1 12 0"/><path d="M15.5 5.6a3.2 3.2 0 0 1 0 6.1"/><path d="M17.5 13.9a6 6 0 0 1 3.5 5.6"/>',
  door: '<path d="M6 20.5V4.5a1 1 0 0 1 1-1h10a1 1 0 0 1 1 1v16"/><path d="M3.5 20.5h17"/><path d="M14.5 12.2v.6"/>',
  shield: '<path d="M12 3.2 19 6v5.6c0 4.6-3 7.8-7 9.2-4-1.4-7-4.6-7-9.2V6z"/><path d="m9 12 2.2 2.2L15.2 10"/>',
  clock: '<circle cx="12" cy="12" r="8.5"/><path d="M12 7.5V12l3 2"/>',
  tray: '<path d="M4 13.5 6.2 6a1.5 1.5 0 0 1 1.4-1h8.8a1.5 1.5 0 0 1 1.4 1L20 13.5"/><path d="M4 13.5v5A1.5 1.5 0 0 0 5.5 20h13a1.5 1.5 0 0 0 1.5-1.5v-5h-4.5l-1.5 2.5h-4l-1.5-2.5z"/>',
  pie: '<path d="M12 3.5a8.5 8.5 0 1 0 8.5 8.5H12z"/><path d="M15 3.8A8.5 8.5 0 0 1 20.2 9H15z"/>',
  list: '<path d="M9 6.5h11M9 12h11M9 17.5h11"/><path d="M4.5 6.5h.01M4.5 12h.01M4.5 17.5h.01" stroke-width="2.8"/>',
  clipboard: '<rect x="5.5" y="4.5" width="13" height="16.5" rx="2.5"/><path d="M9 4.5v-.7a.8.8 0 0 1 .8-.8h4.4a.8.8 0 0 1 .8.8v.7"/><path d="m9 13 2.2 2.2 4-4.2"/>',
  pencil: '<path d="M4.5 19.5h4L19 9l-4-4L4.5 15.5z"/><path d="m13 7 4 4"/>',
  bell: '<path d="M6.5 16.5v-5a5.5 5.5 0 1 1 11 0v5l1.5 2h-14z"/><path d="M10 20.5a2.2 2.2 0 0 0 4 0"/>',
  medical: '<rect x="3.5" y="6.5" width="17" height="13.5" rx="3"/><path d="M9 6.5V5a1.5 1.5 0 0 1 1.5-1.5h3A1.5 1.5 0 0 1 15 5v1.5"/><path d="M12 10v6M9 13h6"/>',
  check: '<path d="m5 12.5 4.5 4.5L19 7.5"/>',
  x: '<path d="M6.5 6.5l11 11M17.5 6.5l-11 11"/>',
  warning: '<path d="M12 4 21 19.5H3z"/><path d="M12 10v4.2M12 17h.01"/>',
  "chevron-right": '<path d="m9.5 5.5 6.5 6.5-6.5 6.5"/>',
  "chevron-down": '<path d="m6 9.5 6 6 6-6"/>',
  globe: '<circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17M12 3.5c2.5 2.6 3.6 5.4 3.6 8.5s-1.1 5.9-3.6 8.5c-2.5-2.6-3.6-5.4-3.6-8.5S9.5 6.1 12 3.5z"/>',
  sun: '<circle cx="12" cy="12" r="3.8"/><path d="M12 2.8v2M12 19.2v2M4.6 4.6 6 6M18 18l1.4 1.4M2.8 12h2M19.2 12h2M4.6 19.4 6 18M18 6l1.4-1.4"/>',
  moon: '<path d="M19.5 14.3A8 8 0 0 1 9.7 4.5a8 8 0 1 0 9.8 9.8z"/>',
  auto: '<circle cx="12" cy="12" r="8.5"/><path d="M12 3.5v17a8.5 8.5 0 0 0 0-17z" fill="currentColor"/>',
  logout: '<path d="M14.5 4.5h3a2 2 0 0 1 2 2v11a2 2 0 0 1-2 2h-3"/><path d="m10 16.5 4.5-4.5L10 7.5"/><path d="M14.5 12H4"/>',
  plus: '<path d="M12 5.5v13M5.5 12h13"/>',
  menu: '<path d="M4 7h16M4 12h16M4 17h16"/>',
  more: '<circle cx="5.5" cy="12" r="1.3" fill="currentColor"/><circle cx="12" cy="12" r="1.3" fill="currentColor"/><circle cx="18.5" cy="12" r="1.3" fill="currentColor"/>',
  user: '<circle cx="12" cy="8" r="3.8"/><path d="M4.5 20.5a7.5 7.5 0 0 1 15 0"/>',
  cap: '<path d="M2.5 9.2 12 4.5l9.5 4.7L12 14z"/><path d="M6.5 11.3v4.4c0 1.4 2.5 2.8 5.5 2.8s5.5-1.4 5.5-2.8v-4.4"/><path d="M21.5 9.2v5"/>',
  download: '<path d="M12 4v11"/><path d="m7.5 10.5 4.5 4.5 4.5-4.5"/><path d="M5 20h14"/>',
  upload: '<path d="M12 15V4"/><path d="m7.5 8.5 4.5-4.5 4.5 4.5"/><path d="M5 20h14"/>',
  refresh: '<path d="M19.5 12a7.5 7.5 0 1 1-2.2-5.3"/><path d="M19.5 4.5v4h-4"/>'
};

// Theme keeps the light or dark look the person chose; "auto" follows the system.
const Theme = {
  current: "auto",

  load() {
    try {
      const saved = localStorage.getItem("ums-theme");
      if (saved === "auto" || saved === "light" || saved === "dark") Theme.current = saved;
    } catch (error) {
      // Storage is blocked: the system setting is used.
    }
    Theme.apply();
  },

  set(theme) {
    Theme.current = theme;
    try {
      localStorage.setItem("ums-theme", theme);
    } catch (error) {
      // The choice then lasts until the page is reloaded.
    }
    Theme.apply();
  },

  apply() {
    if (Theme.current === "auto") document.documentElement.removeAttribute("data-theme");
    else document.documentElement.setAttribute("data-theme", Theme.current);
  }
};

Theme.load();

const UI = {
  esc(value) {
    const box = document.createElement("div");
    box.textContent = value === null || value === undefined ? "" : String(value);
    return box.innerHTML.replace(/"/g, "&quot;");
  },

  icon(name) {
    return `<svg class="icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${ICONS[name] || ""}</svg>`;
  },

  // reducedMotion: the team chose full motion for everybody, so nothing is toned
  // down, also when the system asks for reduced motion. One place to change it back.
  reducedMotion() {
    return false;
  },

  wait(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms));
  },

  success(text) {
    UI.showMessage("success", text);
  },

  error(text) {
    UI.showMessage("error", text);
  },

  warning(text) {
    UI.showMessage("warning", text);
  },

  // showMessage drops a banner from the top, like a notification on a phone.
  showMessage(type, text) {
    const area = document.getElementById("message-area");
    // The same words again, for example from every request that a session end
    // refused: the banner that says them already stays as it is.
    const shown = area.querySelector(".message:not(.leaving) .message-text");
    if (shown && shown.textContent === text) return;
    clearTimeout(UI.messageTimer);
    const icons = { success: "check", error: "x", warning: "warning" };
    const time = type === "success" ? 4200 : 9000;
    area.innerHTML = `
      <div class="message ${type}" role="${type === "success" ? "status" : "alert"}" style="--toast-time:${time}ms">
        <span class="message-icon">${UI.icon(icons[type])}</span>
        <span class="message-text">${UI.esc(text)}</span>
        <button type="button" class="message-close" aria-label="${UI.esc(t("Close message"))}">${UI.icon("x")}</button>
      </div>`;
    area.querySelector("button").onclick = UI.clearMessage;
    UI.messageTimer = setTimeout(UI.clearMessage, time);
  },

  clearMessage() {
    clearTimeout(UI.messageTimer);
    const area = document.getElementById("message-area");
    const message = area.querySelector(".message");
    if (!message) return;
    message.classList.add("leaving");
    setTimeout(() => {
      if (message.parentNode === area) message.remove();
    }, 260);
  },

  // safely runs an action and shows its error. The button that started it shows a
  // spinner while the server works, if that takes longer than a blink.
  safely(handler) {
    return async function (event) {
      const target = event && event.currentTarget;
      const button = target && target.tagName === "BUTTON" ? target : event && event.submitter;
      const timer = button ? setTimeout(() => button.classList.add("busy"), 140) : null;
      try {
        await handler(event);
      } catch (error) {
        UI.error(error.message);
      } finally {
        clearTimeout(timer);
        if (button) button.classList.remove("busy");
      }
    };
  },

  // ---------- Updating a page in place ----------
  // morph makes the page match new HTML by changing only what differs: a word or a
  // number, a new row, a row that went. Every other element stays the same one, so
  // nothing flickers, the scroll and the focus stay, and what changed lights up.
  morphChanges: [],
  morphInserted: [],

  morph(target, html) {
    target.querySelectorAll("tbody").forEach((body) => {
      const rows = [...body.rows];
      if (rows.some((row) => row.dataset.order !== undefined)) {
        rows.sort((a, b) => Number(a.dataset.order) - Number(b.dataset.order)).forEach((row) => body.appendChild(row));
      }
    });
    const template = document.createElement("template");
    template.innerHTML = html;
    UI.morphChildren(target, template.content);
    UI.finishMorph();
  },

  morphKey(node) {
    return node.nodeType === 1 ? node.id || node.getAttribute("data-key") || "" : "";
  },

  sameKind(live, next) {
    if (live.nodeType !== next.nodeType) return false;
    if (live.nodeType !== 1) return true;
    return live.tagName === next.tagName && UI.morphKey(live) === UI.morphKey(next);
  },

  morphChildren(live, next) {
    const moving = (node) => !(node.nodeType === 1 && node.hasAttribute("data-keep"));
    const nextNodes = [...next.childNodes];
    let liveNodes = [...live.childNodes].filter(moving);
    nextNodes.forEach((nextNode, index) => {
      const liveNode = liveNodes[index];
      if (liveNode && UI.sameKind(liveNode, nextNode)) {
        UI.morphNode(liveNode, nextNode);
        return;
      }
      const key = UI.morphKey(nextNode);
      const later = key ? liveNodes.slice(index + 1).find((node) => UI.sameKind(node, nextNode)) : null;
      if (later) {
        live.insertBefore(later, liveNode || null);
        UI.morphNode(later, nextNode);
      } else {
        live.insertBefore(nextNode, liveNode || null);
        if (nextNode.nodeType === 1) UI.morphInserted.push(nextNode);
      }
      liveNodes = [...live.childNodes].filter(moving);
    });
    liveNodes.slice(nextNodes.length).forEach((node) => node.remove());
  },

  morphNode(live, next) {
    if (live.nodeType !== 1) {
      if (live.nodeValue !== next.nodeValue) {
        const before = live.nodeValue;
        live.nodeValue = next.nodeValue;
        if (live.nodeType === 3 && before.trim() !== next.nodeValue.trim()) {
          UI.morphChanges.push({ node: live, before: before.trim(), after: next.nodeValue.trim() });
        }
      }
      return;
    }
    [...live.attributes].forEach(({ name }) => {
      if (!next.hasAttribute(name)) live.removeAttribute(name);
    });
    [...next.attributes].forEach(({ name, value }) => {
      if (live.getAttribute(name) !== value) live.setAttribute(name, value);
    });
    const typing = live === document.activeElement;
    if (live.tagName === "INPUT") {
      if (live.type === "checkbox" || live.type === "radio") live.checked = next.checked;
      else if (!typing && live.value !== next.value) live.value = next.value;
      return;
    }
    if (live.tagName === "TEXTAREA") {
      if (!typing && live.value !== next.value) live.value = next.value;
      return;
    }
    UI.morphChildren(live, next);
    if (live.tagName === "SELECT" && !typing) {
      const chosen = next.querySelector("option[selected]");
      live.value = chosen ? chosen.value : next.options.length ? next.options[0].value : "";
    }
  },

  // finishMorph lights up what changed. A few changes flash and their numbers count
  // to the new value; when almost everything changed (another tab), the new rows
  // simply rise in, because flashing the whole page would say nothing.
  finishMorph() {
    const changes = UI.morphChanges.splice(0);
    const inserted = UI.morphInserted.splice(0);
    if (changes.length <= 16) {
      changes.forEach(({ node, before, after }) => {
        const element = node.parentElement;
        if (!element || element.id === "page") return;
        UI.flash(element);
        if (/^\d+$/.test(before) && /^\d+$/.test(after)) UI.tween(node, Number(before), Number(after));
      });
    }
    inserted.slice(0, 40).forEach((element, index) => {
      element.style.setProperty("--m", index);
      element.classList.add("morph-in");
      element.addEventListener("animationend", () => element.classList.remove("morph-in"), { once: true });
    });
  },

  flash(element) {
    element.classList.remove("morph-flash");
    void element.offsetWidth;
    element.classList.add("morph-flash");
    element.addEventListener("animationend", () => element.classList.remove("morph-flash"), { once: true });
  },

  // tween counts a number in a text node from one value to another.
  tween(node, from, to) {
    if (Math.abs(to - from) > 100000) return;
    const started = performance.now();
    const step = (now) => {
      const progress = Math.min(1, (now - started) / 520);
      const eased = 1 - Math.pow(1 - progress, 3);
      node.nodeValue = String(Math.round(from + (to - from) * eased));
      if (progress < 1) requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
  },

  // when writes a moment for a table cell: the person reads the local date, and the
  // sorting reads the exact moment from datetime.
  when(text) {
    return `<time datetime="${UI.esc(text)}">${UI.esc(UI.dateTime(text))}</time>`;
  },

  // ---------- Tables: sorting in three presses, and cards when too wide ----------
  // Every column of every table sorts: the first press from the largest down, the
  // second from the smallest up, the third back to the order the page gave. The
  // order is kept for the page, so it stays when the page is updated in place, and
  // the rows glide to their new places. A table that does not fit its box turns
  // into one card per row, so nothing has to be scrolled sideways.
  sortMemory: {},

  enhanceTables(root) {
    (root || document).querySelectorAll("table").forEach((table, index) => {
      const head = table.tHead;
      const body = table.tBodies[0];
      if (!head || !body || !head.rows.length) return;
      const key = `${App.currentPath ? App.currentPath() : ""}|${table.closest(".dialog") ? "dialog" : "page"}|${index}`;
      table.dataset.sortKey = key;
      [...body.rows].forEach((row, position) => {
        if (row.dataset.order === undefined) row.dataset.order = String(position);
      });
      const labels = [...head.rows[0].cells].map((cell) => {
        const hidden = cell.querySelector(".visually-hidden");
        const label = cell.textContent.replace(/\s+/g, " ").trim();
        const actionOnly = !label || (hidden && hidden.textContent.trim() === label);
        if (actionOnly || body.rows.length < 2) {
          cell.classList.remove("sortable");
          return actionOnly ? "" : label;
        }
        cell.classList.add("sortable");
        cell.dataset.column = String(cell.cellIndex);
        cell.tabIndex = 0;
        if (!cell.hasAttribute("aria-sort")) cell.setAttribute("aria-sort", "none");
        return label;
      });
      [...body.rows].forEach((row) => [...row.cells].forEach((cell, column) => {
        if (labels[column] && !cell.hasAttribute("colspan")) cell.dataset.label = labels[column];
      }));
      // Course titles come from WSP in Russian whatever the page's language. Saying
      // so lets the browser hyphenate a very long Russian word there (styles.css).
      body.querySelectorAll("td:first-child:has(> strong:first-child) + td").forEach((cell) => {
        if (/[А-Яа-яЁё]/.test(cell.textContent)) cell.lang = "ru";
      });
      const state = UI.sortMemory[key];
      if (state) UI.sortTable(table, state.column, state.direction, false);
      UI.fitTable(table);
      UI.watchFit(table);
    });
  },

  // watchFit fits a table again when its box changes width (a scroll bar that came,
  // a window made narrower) and once more after the browser has laid the page out.
  fitWatched: new WeakSet(),

  watchFit(table) {
    requestAnimationFrame(() => UI.fitTable(table));
    const box = table.closest(".table-wrap") || table.parentElement;
    if (!box || UI.fitWatched.has(box) || !("ResizeObserver" in window)) return;
    UI.fitWatched.add(box);
    let width = box.clientWidth;
    new ResizeObserver(() => {
      if (box.clientWidth === width) return;
      width = box.clientWidth;
      const current = box.querySelector("table");
      if (current) UI.fitTable(current);
    }).observe(box);
  },

  // fitTable turns a table into cards when it is wider than its box, and back.
  fitTable(table) {
    const box = table.closest(".table-wrap") || table.parentElement;
    if (!box) return;
    table.classList.remove("table-cards");
    if (table.scrollWidth > box.clientWidth + 1) table.classList.add("table-cards");
  },

  cycleSort(cell) {
    const table = cell.closest("table");
    const column = Number(cell.dataset.column);
    const key = table.dataset.sortKey;
    const state = UI.sortMemory[key];
    let direction = "descending";
    if (state && state.column === column) {
      direction = state.direction === "descending" ? "ascending" : "none";
    }
    if (direction === "none") delete UI.sortMemory[key];
    else UI.sortMemory[key] = { column, direction };
    UI.sortTable(table, column, direction, true);
  },

  sortTable(table, column, direction, animate) {
    const body = table.tBodies[0];
    const rows = [...body.rows];
    // Rows that were waiting below the fold to rise in may now come to the top:
    // after a sort every row is simply shown.
    rows.forEach((row) => {
      if (!row.classList.contains("reveal")) return;
      row.classList.remove("reveal");
      if (UI.revealObserver) UI.revealObserver.unobserve(row);
    });
    const before = animate ? new Map(rows.map((row) => [row, row.getBoundingClientRect().top])) : null;
    const order = (row) => Number(row.dataset.order);
    let sorted = rows.slice().sort((a, b) => order(a) - order(b));
    if (direction !== "none") {
      const keys = new Map(rows.map((row) => [row, UI.sortKey(row.cells[column])]));
      const sign = direction === "descending" ? -1 : 1;
      sorted = sorted.sort((a, b) => {
        const x = keys.get(a);
        const y = keys.get(b);
        if (x.empty || y.empty) return x.empty && y.empty ? order(a) - order(b) : x.empty ? 1 : -1;
        let result;
        if (x.n !== undefined && y.n !== undefined) result = x.n - y.n;
        else if (x.n !== undefined) result = -1;
        else if (y.n !== undefined) result = 1;
        else result = x.s.localeCompare(y.s, I18N.locale(), { numeric: true, sensitivity: "base" });
        return result === 0 ? order(a) - order(b) : sign * result;
      });
    }
    sorted.forEach((row) => body.appendChild(row));
    table.querySelectorAll("th.sortable").forEach((cell) => {
      cell.setAttribute("aria-sort", Number(cell.dataset.column) === column ? direction : "none");
    });
    if (before) UI.flip(sorted, before);
  },

  // sortKey reads what a cell holds: a moment, a day and time, a number or words.
  sortKey(cell) {
    if (!cell) return { empty: true };
    const moment = cell.querySelector("time[datetime]");
    if (moment) return { s: moment.getAttribute("datetime") };
    const field = cell.querySelector("input:not([type=hidden]), select");
    const raw = cell.dataset.sort !== undefined ? cell.dataset.sort : field ? field.value : cell.textContent;
    const text = String(raw).replace(/\s+/g, " ").trim();
    if (!text || /^[–—-]$/.test(text)) return { empty: true };
    if (/^\d{4}-\d{2}-\d{2}/.test(text)) return { s: text };
    const dayTime = text.match(/^(\S+?),?\s+(\d{1,2}):(\d{2})/);
    if (dayTime) {
      const day = WEEK_DAYS.findIndex((name) => name === dayTime[1] || t.day(name) === dayTime[1]);
      if (day >= 0) return { n: day * 1440 + Number(dayTime[2]) * 60 + Number(dayTime[3]) };
    }
    const clock = text.match(/^(\d{1,2}):(\d{2})/);
    if (clock) return { n: Number(clock[1]) * 60 + Number(clock[2]) };
    const number = text.match(/^[-+]?\d+(?:[.,]\d+)?/);
    if (number) return { n: Number(number[0].replace(",", ".")) };
    return { s: text.toLocaleLowerCase() };
  },

  // flip lets rows glide from where they were to where they are now.
  flip(rows, before) {
    const viewport = window.innerHeight;
    rows.forEach((row) => {
      const was = before.get(row);
      const now = row.getBoundingClientRect().top;
      const shift = was - now;
      if (!shift || (was > viewport + 300 && now > viewport + 300) || (was < -300 && now < -300)) return;
      row.animate([{ transform: `translateY(${shift}px)` }, { transform: "none" }], {
        duration: 560, easing: "cubic-bezier(0.22, 1, 0.36, 1)"
      });
    });
  },

  // ---------- Motion that follows the person ----------
  // reveal lets the parts of a long page rise in as they scroll into view.
  reveal(container) {
    if (!("IntersectionObserver" in window)) return;
    if (UI.revealObserver) UI.revealObserver.disconnect();
    UI.revealObserver = new IntersectionObserver(
      (entries) => entries.forEach((entry) => {
        if (!entry.isIntersecting) return;
        entry.target.classList.add("revealed");
        UI.revealObserver.unobserve(entry.target);
      }),
      { rootMargin: "0px 0px -6% 0px" }
    );
    const fold = window.innerHeight;
    const parts = container.querySelectorAll(":scope > *, .home-grid > *, .room-grid > *, .med-cards > *, tbody > tr");
    let rows = 0;
    parts.forEach((part) => {
      if (part.tagName === "TR" && (++rows > 400 || part.classList.contains("rv"))) return;
      if (part.getBoundingClientRect().top < fold) return;
      part.classList.add("reveal");
      UI.revealObserver.observe(part);
    });
  },

  // tilt leans a card toward the pointer and lets a soft light follow it.
  setupTilt() {
    if (UI.tiltReady || !window.matchMedia("(hover: hover) and (pointer: fine)").matches) return;
    UI.tiltReady = true;
    const selector = ".home-card, .stat, .room-tile, .med-cards .card, .checkin-card";
    let current = null;
    document.addEventListener("pointermove", (event) => {
      const card = event.target.closest && event.target.closest(selector);
      if (current && current !== card) {
        current.classList.remove("tilting");
        current.style.removeProperty("--rx");
        current.style.removeProperty("--ry");
      }
      current = card;
      if (!card || UI.reducedMotion()) return;
      const box = card.getBoundingClientRect();
      const x = (event.clientX - box.left) / box.width;
      const y = (event.clientY - box.top) / box.height;
      card.classList.add("tilting");
      card.style.setProperty("--rx", `${((0.5 - y) * 6).toFixed(2)}deg`);
      card.style.setProperty("--ry", `${((x - 0.5) * 8).toFixed(2)}deg`);
      card.style.setProperty("--mx", `${(x * 100).toFixed(1)}%`);
      card.style.setProperty("--my", `${(y * 100).toFixed(1)}%`);
    }, { passive: true });
  },

  // ring draws how much of a limit is used as a circle that fills up.
  ring(used, limit, status) {
    const share = limit > 0 ? Math.min(1, used / limit) : 0;
    const length = 2 * Math.PI * 9;
    return `<svg class="ring ring-${UI.esc(status)}" viewBox="0 0 24 24" aria-hidden="true" style="--len:${length.toFixed(2)};--off:${(length * (1 - share)).toFixed(2)}">
      <circle cx="12" cy="12" r="9" class="ring-track"/><circle cx="12" cy="12" r="9" class="ring-fill"/></svg>`;
  },

  // bar shows a share as a thin bar that grows into place.
  bar(share, tone) {
    const width = Math.max(0, Math.min(1, share)) * 100;
    return `<span class="mini-bar ${tone ? `mini-bar-${UI.esc(tone)}` : ""}" aria-hidden="true"><i style="--w:${width.toFixed(1)}%"></i></span>`;
  },

  // transition lets the browser cross-fade the page into its next look, where it
  // can (View Transitions); elsewhere the change simply happens.
  transition(change, options) {
    if (!document.startViewTransition) return Promise.resolve(change());
    const transition = document.startViewTransition(change);
    if (options && options.from && !UI.reducedMotion()) {
      const { x, y } = options.from;
      const radius = Math.hypot(Math.max(x, innerWidth - x), Math.max(y, innerHeight - y));
      document.documentElement.classList.add("circle-transition");
      transition.ready.then(() => {
        document.documentElement.animate(
          { clipPath: [`circle(0px at ${x}px ${y}px)`, `circle(${radius}px at ${x}px ${y}px)`] },
          { duration: 680, easing: "cubic-bezier(0.22, 1, 0.36, 1)", pseudoElement: "::view-transition-new(root)" }
        );
      }).catch(() => {});
      transition.finished.finally(() => document.documentElement.classList.remove("circle-transition"));
    }
    return transition.updateCallbackDone;
  },

  // openDialog opens a sheet: in the middle of a wide screen, from the bottom on a phone.
  openDialog(title, bodyHtml) {
    UI.closeDialog(true);
    UI.lastFocus = document.activeElement;
    const overlay = document.createElement("div");
    overlay.className = "dialog-overlay";
    overlay.id = "dialog";
    overlay.innerHTML = `
      <div class="dialog" role="dialog" aria-modal="true" aria-labelledby="dialog-title">
        <div class="dialog-header">
          <h2 id="dialog-title">${UI.esc(title)}</h2>
          <button type="button" class="dialog-close" aria-label="${UI.esc(t("Close dialog"))}">${UI.icon("x")}</button>
        </div>
        <div class="dialog-body">${bodyHtml}</div>
      </div>`;
    document.body.appendChild(overlay);

    overlay.querySelector(".dialog-close").onclick = () => UI.closeDialog();
    overlay.addEventListener("click", (event) => {
      if (event.target === overlay) UI.closeDialog();
    });
    document.addEventListener("keydown", UI.closeDialogOnEscape);

    const body = overlay.querySelector(".dialog-body");
    UI.staggerDialog(body);
    UI.enhance(body);
    UI.focusFirstField(body);
    return body;
  },

  staggerDialog(body) {
    [...body.children].forEach((child, index) => child.style.setProperty("--i", index));
  },

  setDialogBody(bodyHtml) {
    const body = document.querySelector("#dialog .dialog-body");
    body.innerHTML = bodyHtml;
    UI.staggerDialog(body);
    UI.enhance(body);
    UI.focusFirstField(body);
    return body;
  },

  focusFirstField(body) {
    const field = body.querySelector("input, select, textarea, button");
    if (field) field.focus({ preventScroll: true });
  },

  // closeDialog lets the sheet slide away; immediate removes it at once, for a new one.
  closeDialog(immediate) {
    const overlay = document.getElementById("dialog");
    document.removeEventListener("keydown", UI.closeDialogOnEscape);
    if (!overlay) return;
    overlay.removeAttribute("id");
    if (immediate === true) {
      overlay.remove();
    } else {
      overlay.classList.add("closing");
      setTimeout(() => overlay.remove(), 230);
    }
    if (UI.lastFocus && document.body.contains(UI.lastFocus)) UI.lastFocus.focus({ preventScroll: true });
  },

  closeDialogOnEscape(event) {
    if (event.key === "Escape") UI.closeDialog();
  },

  inlineMessage(type, text) {
    return `<div class="inline-message ${type}" role="alert">${UI.esc(text)}</div>`;
  },

  orDash(value, suffix) {
    return value === null || value === undefined || value === "" ? "&ndash;" : UI.esc(value) + (suffix || "");
  },

  // points shows points of a grade with one decimal at most, in the way of the
  // chosen language (27,5 in Russian and Kazakh); a missing value is a dash.
  points(value) {
    if (value === null || value === undefined || value === "") return "&ndash;";
    return Number(value).toLocaleString(I18N.locale(), { maximumFractionDigits: 1 });
  },

  // letter shows a letter grade as a coloured capsule: A green, B blue, C orange,
  // D amber, F red. note names the rule of the syllabus that made it an F.
  letter(letter, note) {
    if (!letter) return "&ndash;";
    const why = note && Grading.notes[note] ? `<span class="grade-why">${UI.esc(t(Grading.notes[note]))}</span>` : "";
    return `<span class="letter letter-${UI.esc(letter[0].toLowerCase())}">${UI.esc(letter)}</span>${why}`;
  },

  // slot is the day and time of a class. In a tight table the time may go under the
  // day, but the time itself stays on one line.
  slot(course) {
    return `${UI.esc(t.day(course.day_of_week))} <span class="no-wrap">${UI.esc(course.start_time)}-${UI.esc(course.end_time)}</span>`;
  },

  // slotText is the same as plain text, for a message.
  slotText(course) {
    return `${t.day(course.day_of_week)} ${course.start_time}-${course.end_time}`;
  },

  // badge shows a status in the chosen language; its colour comes from the English value.
  badge(status, label) {
    const cssName = String(status).toLowerCase().replace(/\s+/g, "-");
    return `<span class="badge badge-${cssName}">${UI.esc(label || t(status))}</span>`;
  },

  // Kazakh month names are written here, because not every browser knows them:
  // some show "M11" instead of the name.
  kazakhMonths: ["қаңтар", "ақпан", "наурыз", "сәуір", "мамыр", "маусым", "шілде", "тамыз", "қыркүйек", "қазан", "қараша", "желтоқсан"],
  kazakhDays: ["жексенбі", "дүйсенбі", "сейсенбі", "сәрсенбі", "бейсенбі", "жұма", "сенбі"],

  twoDigits(number) {
    return String(number).padStart(2, "0");
  },

  dateTime(text) {
    const date = new Date(text);
    if (I18N.current === "kk") {
      return `${date.getFullYear()} ж. ${date.getDate()} ${UI.kazakhMonths[date.getMonth()]}, ${UI.twoDigits(date.getHours())}:${UI.twoDigits(date.getMinutes())}`;
    }
    return date.toLocaleString(I18N.locale(), {
      day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit"
    });
  },

  date(text) {
    const [year, month, day] = text.split("-").map(Number);
    const date = new Date(year, month - 1, day);
    if (I18N.current === "kk") {
      return `${year} ж. ${day} ${UI.kazakhMonths[month - 1]}, ${UI.kazakhDays[date.getDay()]}`;
    }
    return date.toLocaleDateString(I18N.locale(), {
      weekday: "short", day: "numeric", month: "short", year: "numeric"
    });
  },

  // longDate is today's date for a page subtitle: Thursday, 26 November.
  longDate(date) {
    if (I18N.current === "kk") {
      const day = UI.kazakhDays[date.getDay()];
      return `${day.charAt(0).toUpperCase()}${day.slice(1)}, ${date.getDate()} ${UI.kazakhMonths[date.getMonth()]}`;
    }
    const text = date.toLocaleDateString(I18N.locale(), { weekday: "long", day: "numeric", month: "long" });
    return text.charAt(0).toUpperCase() + text.slice(1);
  },

  hours(value) {
    return Number(value).toLocaleString(I18N.locale(), { maximumFractionDigits: 2 });
  },

  // attendance shows missed hours against the limit, with a coloured status.
  attendance(summary) {
    const labels = { ok: "Within the limit", warning: "Half of the limit used", over: "Over the limit" };
    const text = t("{absent} of {limit} h missed", { absent: UI.hours(summary.absent_hours), limit: summary.limit_hours });
    return `<span class="att">${UI.ring(Number(summary.absent_hours), Number(summary.limit_hours), summary.status)}${UI.esc(text)} ${UI.badge(`att-${summary.status}`, t(labels[summary.status]))}</span>`;
  },

  // instructor shows a teacher's name; a course without one says so in the chosen language.
  instructor(name) {
    return UI.esc(name === "Not assigned" ? t("Not assigned") : name);
  },

  // filterRows hides table rows that do not contain every typed word, and writes
  // how many are shown into #row-count.
  filterRows(container, text) {
    const words = String(text || "").toLowerCase().split(/\s+/).filter(Boolean);
    const rows = [...container.querySelectorAll("tbody tr")];
    let shown = 0;
    rows.forEach((row) => {
      row.hidden = !words.every((word) => row.textContent.toLowerCase().includes(word));
      if (!row.hidden) shown += 1;
    });
    const count = container.querySelector("#row-count");
    if (count) count.textContent = t("Showing {shown} of {total}.", { shown, total: rows.length });
  },

  prerequisiteList(course) {
    return course.prerequisites.length === 0
      ? UI.esc(t("None"))
      : course.prerequisites.map((required) => UI.esc(required.course_code)).join(", ");
  },

  courseOptions(courses, selectedCode) {
    return courses
      .map((course) => {
        const selected = course.course_code === selectedCode ? " selected" : "";
        return `<option value="${UI.esc(course.course_code)}"${selected}>${UI.esc(course.course_code)} ${UI.esc(course.title)}</option>`;
      })
      .join("");
  },

  dayOptions(selectedDay) {
    return WEEK_DAYS
      .map((day) => `<option value="${day}"${day === selectedDay ? " selected" : ""}>${UI.esc(t.day(day))}</option>`)
      .join("");
  },

  // todayCode is the day of the week on this computer: Mon, Tue and so on.
  todayCode() {
    return WEEK_DAYS[(new Date().getDay() + 6) % 7];
  },

  // avatar draws round initials; the colour comes from the name, so it stays the same.
  avatar(name) {
    const palettes = [
      ["#64a6ff", "#2c5bd8"], ["#ff9f6b", "#e5484d"], ["#5fd38a", "#16955a"], ["#c38bff", "#7b4ee0"],
      ["#ffcf5c", "#f0880a"], ["#5ad6e0", "#1a8fb3"], ["#ff8ab4", "#d63384"]
    ];
    const words = String(name || "?").trim().split(/\s+/);
    const initials = (words[0][0] + (words[1] ? words[1][0] : "")).toUpperCase();
    let hash = 0;
    for (const letter of String(name)) hash = (hash * 31 + letter.charCodeAt(0)) >>> 0;
    const [a1, a2] = palettes[hash % palettes.length];
    return `<span class="avatar" style="--a1:${a1};--a2:${a2}" aria-hidden="true">${UI.esc(initials)}</span>`;
  },

  languageSwitch() {
    const button = (language, label) =>
      `<button type="button" class="lang-button" data-language="${language}" aria-pressed="${I18N.current === language}">${label}</button>`;
    return `<div class="lang-switch" data-seg-key="language" role="group" aria-label="${UI.esc(t("Language"))}">${button("en", "EN")}${button("ru", "RU")}${button("kk", "KZ")}</div>`;
  },

  connectLanguageSwitch(root) {
    root.querySelectorAll("[data-language]").forEach((button) => {
      button.onclick = async () => {
        if (button.dataset.language === I18N.current) return;
        await UI.transition(async () => {
          I18N.set(button.dataset.language);
          await Auth.refreshName(); // a name is data, and it follows the language too
          App.layoutUser = null; // the menu is drawn again in the new language
          App.quiet = true; // the cross-fade is the motion; the page does not rise in as well
          try {
            await App.show();
          } finally {
            App.quiet = false;
          }
        });
      };
    });
  },

  themeSwitch() {
    const button = (theme, icon, label) =>
      `<button type="button" data-theme-choice="${theme}" aria-pressed="${Theme.current === theme}" title="${UI.esc(t(label))}" aria-label="${UI.esc(t(label))}">${UI.icon(icon)}</button>`;
    return `<div class="segmented theme-switch" data-seg-key="theme" role="group" aria-label="${UI.esc(t("Appearance"))}">${button("auto", "auto", "Auto")}${button("light", "sun", "Light")}${button("dark", "moon", "Dark")}</div>`;
  },

  connectThemeSwitch(root) {
    root.querySelectorAll("[data-theme-choice]").forEach((button) => {
      button.onclick = (event) => {
        if (button.dataset.themeChoice === Theme.current) return;
        const from = event.clientX || event.clientY ? { x: event.clientX, y: event.clientY } : null;
        UI.transition(() => {
          Theme.set(button.dataset.themeChoice);
          root.querySelectorAll("[data-theme-choice]").forEach((other) => other.setAttribute("aria-pressed", String(other === button)));
        }, { from }).then(() => UI.enhance(root));
      };
    });
  },

  // enhance gives every segmented control (language, theme, tabs) its sliding thumb.
  // The thumb remembers where it was, so it glides even when the page is drawn again.
  segMemory: {},

  enhance(root) {
    UI.enhanceTables(root || document);
    (root || document).querySelectorAll(".lang-switch, .tabs, .segmented").forEach((group, index) => {
      const active = group.querySelector('[aria-pressed="true"]');
      let thumb = group.querySelector(":scope > .seg-thumb");
      if (!active) {
        if (thumb) thumb.style.opacity = "0";
        return;
      }
      if (!thumb) {
        thumb = document.createElement("span");
        thumb.className = "seg-thumb";
        thumb.setAttribute("aria-hidden", "true");
        thumb.setAttribute("data-keep", "");
        group.prepend(thumb);
      }
      thumb.style.opacity = "";
      const key = group.dataset.segKey || `${App.currentPath ? App.currentPath() : ""}:${group.className}:${index}`;
      const next = { x: active.offsetLeft, y: active.offsetTop, w: active.offsetWidth, h: active.offsetHeight };
      const previous = UI.segMemory[key];
      const place = (spot) => {
        thumb.style.setProperty("--x", `${spot.x}px`);
        thumb.style.setProperty("--y", `${spot.y}px`);
        thumb.style.setProperty("--w", `${spot.w}px`);
        thumb.style.setProperty("--h", `${spot.h}px`);
      };
      if (previous && !thumb.dataset.placed && (previous.x !== next.x || previous.y !== next.y || previous.w !== next.w || previous.h !== next.h) && !UI.reducedMotion()) {
        thumb.classList.add("instant");
        place(previous);
        void thumb.offsetWidth;
        thumb.classList.remove("instant");
      } else if (!thumb.dataset.placed) {
        thumb.classList.add("instant");
        place(next);
        void thumb.offsetWidth;
        thumb.classList.remove("instant");
      }
      thumb.dataset.placed = "1";
      place(next);
      UI.segMemory[key] = next;
    });
  },

  // animateIn lets a new page rise into place, its parts one after another.
  animateIn(container) {
    [...container.children].forEach((child, index) => child.style.setProperty("--i", index));
    container.querySelectorAll(".home-grid, .stat-row").forEach((grid) => {
      [...grid.children].forEach((child, index) => child.style.setProperty("--i", index));
    });
    container.querySelectorAll("tbody").forEach((body) => {
      [...body.rows].slice(0, 18).forEach((row, index) => {
        row.classList.add("rv");
        row.style.setProperty("--r", index);
      });
    });
    container.classList.remove("enter");
    void container.offsetWidth;
    container.classList.add("enter");
    clearTimeout(UI.enterTimer);
    UI.enterTimer = setTimeout(() => {
      container.classList.remove("enter", "dir-forward", "dir-back");
      container.querySelectorAll("tr.rv").forEach((row) => row.classList.remove("rv"));
    }, 1700);
    UI.countUp(container);
    UI.reveal(container);
  },

  // countUp makes the big numbers of a page count up to their value.
  countUp(container) {
    container.querySelectorAll(".stat-number, [data-count]").forEach((element) => {
      const target = Number(element.dataset.count !== undefined ? element.dataset.count : element.textContent);
      if (!Number.isInteger(target) || target <= 0 || target > 100000) return;
      const started = performance.now();
      const duration = 760;
      const step = (now) => {
        const progress = Math.min(1, (now - started) / duration);
        const eased = 1 - Math.pow(1 - progress, 3);
        element.textContent = String(Math.round(target * eased));
        if (progress < 1) requestAnimationFrame(step);
      };
      element.textContent = "0";
      requestAnimationFrame(step);
    });
  },

  // skeleton is the shimmering outline of a page that is still loading.
  skeleton() {
    return `<div class="skeleton" aria-hidden="true"><i class="sk-title"></i><i class="sk-line"></i>
      <div class="sk-row"><i class="sk-card"></i><i class="sk-card"></i><i class="sk-card"></i></div>
      <i class="sk-card"></i></div>`;
  },

  // progress is the thin blue line at the top while a page loads.
  progress: {
    bar() {
      let bar = document.querySelector(".progress");
      if (!bar) {
        bar = document.createElement("div");
        bar.className = "progress";
        bar.setAttribute("aria-hidden", "true");
        document.body.appendChild(bar);
      }
      return bar;
    },
    start() {
      const bar = UI.progress.bar();
      clearTimeout(UI.progress.timer);
      bar.style.setProperty("--o", "1");
      bar.style.setProperty("--p", "0.1");
      requestAnimationFrame(() => bar.style.setProperty("--p", "0.66"));
    },
    done() {
      const bar = UI.progress.bar();
      bar.style.setProperty("--p", "1");
      UI.progress.timer = setTimeout(() => {
        bar.style.setProperty("--o", "0");
        UI.progress.timer = setTimeout(() => bar.style.setProperty("--p", "0"), 320);
      }, 220);
    }
  }
};


// Grading mirrors internal/api/grading.go, the syllabus of the university: two
// attestations of 30 points and a final exam of 40. A typed grade shows its total
// and letter at once; the server works them out again when the grade is saved.
const Grading = {
  scale: [[95, "A"], [90, "A-"], [85, "B+"], [80, "B"], [75, "B-"], [70, "C+"], [65, "C"], [60, "C-"], [55, "D+"], [50, "D"], [0, "F"]],
  notes: {
    absences: "Over 30% of the hours missed",
    not_admitted: "Not admitted to the final",
    final: "Final exam 9.4 or less"
  },
  open: false, // whether the card that explains the grade is open

  number(text) {
    const value = String(text === null || text === undefined ? "" : text).trim().replace(",", ".");
    return value === "" ? null : Number(value);
  },

  round(value) {
    return Math.round(value * 10) / 10;
  },

  // fits says whether a typed part is empty or a number from 0 to max.
  fits(part, max) {
    return part === null || (Number.isFinite(part) && part >= 0 && part <= max);
  },

  letterFor(total) {
    const whole = Math.floor(total + 0.5);
    return Grading.scale.find(([min]) => whole >= min)[1];
  },

  // result is { total, letter, note, warning, needed } for the typed parts; letter
  // is null while the result is not known, as on the server. warning "risk" is the
  // 1st attestation below half: needed is what the 2nd must bring for admission.
  result(first, second, final, overLimit) {
    const [a1, a2, exam] = [first, second, final].map(Grading.number);
    if (!Grading.fits(a1, 30) || !Grading.fits(a2, 30) || !Grading.fits(exam, 40)) return { total: null, letter: null, note: "" };
    const notAdmitted = a1 !== null && a2 !== null && Grading.round(a1 + a2) <= 29.4;
    const counted = (notAdmitted ? [a1, a2] : [a1, a2, exam]).filter((part) => part !== null);
    const total = counted.length ? Grading.round(counted.reduce((sum, part) => sum + part, 0)) : null;
    if (overLimit) return { total, letter: "F", note: "absences" };
    if (notAdmitted) return { total, letter: "F", note: "not_admitted" };
    if (exam === null) {
      const risk = a1 !== null && a2 === null && a1 < 15;
      return { total, letter: null, note: "", warning: risk ? "risk" : "", needed: risk ? Grading.round(29.5 - a1) : null };
    }
    if (exam <= 9.4) return { total, letter: "F", note: "final" };
    return { total, letter: Grading.letterFor(total), note: "" };
  },

  // cell is what the Letter column shows: the letter with the reason of an F, or a
  // warning when a running course is at risk of a retake.
  cell(letter, note, warning, needed) {
    if (warning === "risk") {
      return `&ndash;<span class="grade-risk">${UI.esc(t("Retake risk: {needed} needed in Att. 2", { needed: UI.points(needed) }))}</span>`;
    }
    return UI.letter(letter, note);
  },

  // headersHtml is the headers of the three parts, short as in WSP ("Att. 1"),
  // with the full name in the tooltip and the points they are out of.
  headersHtml(className) {
    return [["Att. 1", "1st attestation", 30], ["Att. 2", "2nd attestation", 30], ["Final", "Final exam", 40]]
      .map(([short, full, max]) => `<th class="${className}" title="${UI.esc(t(full))}">${UI.esc(t(short)).replace(/ (\d)$/, "&nbsp;$1")} <span class="out-of">/ ${max}</span></th>`)
      .join("");
  },

  // scaleHtml is the card that explains the grade: the parts, the letters and the
  // rules that make an F. It folds away; the page remembers whether it is open.
  scaleHtml() {
    const steps = Grading.scale
      .map(([min, letter], index) => {
        const top = index === 0 ? 100 : Grading.scale[index - 1][0] - 1;
        return `<span class="scale-step">${UI.letter(letter)}<span>${min}&ndash;${top}</span></span>`;
      })
      .join("");
    return `
      <details class="card grading-card" id="grading-card"${Grading.open ? " open" : ""}>
        <summary>${UI.icon("chart")}<span>${UI.esc(t("How the grade is made"))}</span>
          <span class="grading-parts">30 + 30 + 40 = 100</span></summary>
        <p>${UI.esc(t("Two attestations of 30 points and a final exam of 40: 100 points in all."))}</p>
        <div class="scale">${steps}</div>
        <p class="muted">${UI.esc(t("The course is an F whatever the points: more than 30% of the hours missed; 29.4 points or less for the two attestations (no admission to the final); 9.4 points or less in the final exam."))}</p>
      </details>`;
  }
};

document.addEventListener("toggle", (event) => {
  if (event.target.id === "grading-card") Grading.open = event.target.open;
}, true);

document.addEventListener("click", (event) => {
  const cell = event.target.closest && event.target.closest("th.sortable");
  if (cell) UI.cycleSort(cell);
});
document.addEventListener("keydown", (event) => {
  if ((event.key === "Enter" || event.key === " ") && event.target.matches && event.target.matches("th.sortable")) {
    event.preventDefault();
    UI.cycleSort(event.target);
  }
});

window.addEventListener("resize", () => {
  clearTimeout(UI.resizeTimer);
  UI.resizeTimer = setTimeout(() => UI.enhance(document), 120);
});
