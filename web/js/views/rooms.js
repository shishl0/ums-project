// Free rooms and an instructor's week, from the real WSP schedule: the unique
// feature of this portal. WSP itself cannot answer these questions. For staff only.
//
// The chosen day is drawn two ways: tiles of the rooms that are free in the chosen
// time, each with a bar of its whole day, and a timeline of every room against the
// hours, where a free hour is seen at a glance.

let roomsDay = null;
let roomsWindow = "08:00-10:00";
let roomsStart = "08:00";
let roomsEnd = "10:00";
let roomsView = "tiles";
let roomsFilter = "";
let roomsCache = null;
let teacherQuery = "";

const ROOM_WINDOWS = ["08:00-10:00", "10:00-12:00", "12:00-14:00", "14:00-16:00", "16:00-18:00", "18:00-20:00"];

function minutesOfTime(time) {
  const [hours, minutes] = time.split(":").map(Number);
  return hours * 60 + minutes;
}

function timeOfMinutes(minutes) {
  return `${String(Math.floor(minutes / 60)).padStart(2, "0")}:${String(minutes % 60).padStart(2, "0")}`;
}

// nowWindow is the coming hour by the clock of this computer.
function nowWindow() {
  const now = new Date();
  const start = Math.min(now.getHours() * 60 + now.getMinutes(), 22 * 60);
  return [timeOfMinutes(start), timeOfMinutes(Math.min(start + 60, 23 * 60 + 59))];
}

// roomFree tells whether a room has no lesson in the chosen time, and until when it stays free.
function roomFree(room) {
  const busy = room.lessons.some((lesson) => lesson.start_time < roomsEnd && roomsStart < lesson.end_time);
  const next = room.lessons.find((lesson) => lesson.start_time >= roomsEnd);
  return { busy, until: next ? next.start_time : "" };
}

// The short name of a room leaves out its building, which heads the group instead.
function shortRoom(room) {
  return room.building ? room.room.slice(0, room.room.indexOf("(")).trim() : room.room;
}

function byBuilding(rooms) {
  const groups = new Map();
  rooms.forEach((room) => {
    if (!groups.has(room.building)) groups.set(room.building, []);
    groups.get(room.building).push(room);
  });
  return [...groups.entries()].sort(([a], [b]) => (a === "" ? -1 : b === "" ? 1 : a.localeCompare(b)));
}

function buildingTitle(building) {
  return `<h3 class="building-title">${UI.icon("door")}${UI.esc(building || t("Main building"))}</h3>`;
}

// span places a stretch of time on a bar that runs from `from` to `to` minutes.
function span(start, end, from, to) {
  const left = ((minutesOfTime(start) - from) / (to - from)) * 100;
  const width = ((minutesOfTime(end) - minutesOfTime(start)) / (to - from)) * 100;
  return `left:${Math.max(0, left)}%;width:${Math.max(0.6, width)}%`;
}

function tilesHtml(rooms) {
  const free = rooms.filter((room) => !roomFree(room).busy);
  if (free.length === 0) return `<p class="muted">${UI.esc(t("No room matches."))}</p>`;
  const from = 8 * 60;
  const to = 21 * 60;
  return byBuilding(free)
    .map(([building, list]) => `
      ${buildingTitle(building)}
      <div class="room-grid">${list
        .map((room, index) => {
          const state = roomFree(room);
          return `
            <article class="room-tile" data-key="${UI.esc(room.room)}" style="--i:${index}" data-room="${UI.esc(room.room.toLowerCase())}" title="${UI.esc(room.room)}">
              <strong>${UI.esc(shortRoom(room))}</strong>
              <span class="free-until">${UI.esc(state.until ? t("until {time}", { time: state.until }) : t("to the end of the day"))}</span>
              <span class="mini-track" aria-hidden="true">
                ${room.lessons.map((lesson) => `<i style="${span(lesson.start_time, lesson.end_time, from, to)}"></i>`).join("")}
                <b style="${span(roomsStart, roomsEnd, from, to)}"></b>
              </span>
              <span class="lessons-count">${UI.esc(t("Lessons that day: {count}", { count: room.lessons.length }))}</span>
            </article>`;
        })
        .join("")}</div>`)
    .join("");
}

function timelineHtml(rooms) {
  if (rooms.length === 0) return `<p class="muted">${UI.esc(t("No room matches."))}</p>`;
  let from = 8 * 60;
  let to = 20 * 60;
  rooms.forEach((room) => room.lessons.forEach((lesson) => {
    from = Math.min(from, Math.floor(minutesOfTime(lesson.start_time) / 60) * 60);
    to = Math.max(to, Math.ceil(minutesOfTime(lesson.end_time) / 60) * 60);
  }));
  const hours = (to - from) / 60;
  const labels = Array.from({ length: hours + 1 }, (_, index) => {
    const minutes = from + index * 60;
    return `<span style="left:${(index / hours) * 100}%">${UI.esc(timeOfMinutes(minutes))}</span>`;
  }).join("");
  const now = new Date();
  const nowMinutes = now.getHours() * 60 + now.getMinutes();
  const nowLine = roomsDay === UI.todayCode() && nowMinutes > from && nowMinutes < to
    ? `<span class="now-line" style="--at:${((nowMinutes - from) / (to - from)) * 100}" aria-hidden="true"></span>`
    : "";
  const rows = byBuilding(rooms)
    .map(([building, list]) => `
      <div class="timeline-group">${UI.esc(building || t("Main building"))}</div>
      ${list
        .map((room) => {
          const state = roomFree(room);
          return `
            <div class="timeline-row ${state.busy ? "" : "is-free"}" data-key="${UI.esc(room.room)}" data-room="${UI.esc(room.room.toLowerCase())}">
              <span class="timeline-room" title="${UI.esc(room.room)}">${UI.esc(shortRoom(room))}</span>
              <span class="track">
                <span class="window" style="${span(roomsStart, roomsEnd, from, to)}"></span>
                ${room.lessons
                  .map((lesson) => {
                    const clash = lesson.start_time < roomsEnd && roomsStart < lesson.end_time;
                    const label = `${lesson.course_code} ${lesson.title}, ${lesson.start_time}-${lesson.end_time}`;
                    return `<span class="lesson ${clash ? "in-window" : ""}" style="${span(lesson.start_time, lesson.end_time, from, to)}" title="${UI.esc(label)}">${UI.esc(lesson.course_code)}</span>`;
                  })
                  .join("")}
              </span>
            </div>`;
        })
        .join("")}`)
    .join("");
  return `
    <div class="card flush timeline">
      <div class="timeline-inner" style="--hours:${hours}">
        <div class="timeline-head"><span class="timeline-room">${UI.esc(t("Room"))}</span><span class="timeline-hours">${labels}</span></div>
        <div class="timeline-body">${nowLine}${rows}</div>
      </div>
    </div>`;
}

function segmentedHtml(key, label, items, current) {
  return `
    <div class="segmented" data-seg-key="${key}" role="group" aria-label="${UI.esc(label)}">
      ${items.map(([value, text]) => `<button type="button" data-${key}="${UI.esc(value)}" aria-pressed="${value === current}">${UI.esc(text)}</button>`).join("")}
    </div>`;
}

async function renderRooms(container) {
  if (!roomsDay) roomsDay = UI.todayCode();
  if (roomsWindow === "now") [roomsStart, roomsEnd] = nowWindow();
  if (!roomsCache || roomsCache.day !== roomsDay) {
    const data = await Api.getRoomDay(roomsDay);
    roomsCache = { day: roomsDay, rooms: data.rooms };
  }
  const rooms = roomsCache.rooms;
  const freeCount = rooms.filter((room) => !roomFree(room).busy).length;

  let teacherHtml = "";
  if (teacherQuery.length >= 2) {
    try {
      const found = await Api.search(teacherQuery);
      teacherHtml =
        found.instructors.length === 0
          ? `<p class="muted">${UI.esc(t("Nothing found."))}</p>`
          : `<div class="table-wrap card flush"><table>
               <thead><tr><th>${UI.esc(t("Name"))}</th><th>${UI.esc(t("Department"))}</th><th><span class="visually-hidden">${UI.esc(t("Action"))}</span></th></tr></thead>
               <tbody>${found.instructors
                 .map((instructor) => `
                   <tr>
                     <td>${UI.avatar(instructor.full_name)} ${UI.esc(instructor.full_name)}</td>
                     <td>${UI.esc(instructor.department)}</td>
                     <td class="number"><button type="button" class="button small" data-schedule="${instructor.instructor_id}">${UI.icon("calendar")}${UI.esc(t("Week"))}</button></td>
                   </tr>`)
                 .join("")}</tbody>
             </table></div>`;
    } catch (error) {
      teacherHtml = UI.inlineMessage("error", error.message);
    }
  }

  const windows = [["now", t("Now")], ...ROOM_WINDOWS.map((window) => [window, window.replace("-", "–")]), ["custom", t("Custom")]];
  container.innerHTML = `
    <h1>${UI.esc(t("Free rooms"))}</h1>
    <p class="muted">${UI.esc(t("Rooms with no lesson at this time, from the WSP schedule. Online classes and sport halls are left out."))}</p>
    <section class="card rooms-controls">
      <div class="control-row"><span class="control-label">${UI.esc(t("Day"))}</span>${segmentedHtml("day", t("Day"), WEEK_DAYS.map((day) => [day, t.day(day)]), roomsDay)}</div>
      <div class="control-row"><span class="control-label">${UI.esc(t("Time"))}</span>${segmentedHtml("window", t("Time"), windows, roomsWindow)}
        <form class="custom-time" id="custom-time" ${roomsWindow === "custom" ? "" : "hidden"} novalidate>
          <input id="rooms-start" type="time" value="${UI.esc(roomsStart)}" aria-label="${UI.esc(t("From"))}">
          <span class="muted">–</span>
          <input id="rooms-end" type="time" value="${UI.esc(roomsEnd)}" aria-label="${UI.esc(t("To"))}">
          <button type="submit" class="button small primary">${UI.esc(t("Show free rooms"))}</button>
        </form>
      </div>
      <div class="control-row"><span class="control-label">${UI.esc(t("Show as"))}</span>${segmentedHtml("view", t("Show as"), [["tiles", t("Tiles")], ["timeline", t("Timeline")]], roomsView)}
        <label class="room-find"><span class="visually-hidden">${UI.esc(t("Find a room"))}</span><input id="room-find" type="search" placeholder="${UI.esc(t("Find a room"))}" value="${UI.esc(roomsFilter)}"></label>
      </div>
    </section>
    <p class="rooms-summary"><strong data-count="${freeCount}">${freeCount}</strong><span>${UI.esc(t("{free} of {known} rooms are free.", { free: freeCount, known: rooms.length }))} &middot; ${UI.esc(t.day(roomsDay))} ${UI.esc(roomsStart)}–${UI.esc(roomsEnd)}</span></p>
    <div id="rooms-result">${roomsView === "tiles" ? tilesHtml(rooms) : timelineHtml(rooms)}</div>
    <h2>${UI.esc(t("Where is an instructor"))}</h2>
    <form id="teacher-form" class="filters" novalidate>
      <label>${UI.esc(t("Name or department"))} <input id="teacher-query" type="search" value="${UI.esc(teacherQuery)}"></label>
      <button type="submit" class="button">${UI.icon("search")}${UI.esc(t("Find"))}</button>
    </form>
    ${teacherHtml}`;

  const applyFilter = () => {
    const words = roomsFilter.toLowerCase().split(/\s+/).filter(Boolean);
    container.querySelectorAll("#rooms-result [data-room]").forEach((item) => {
      item.hidden = !words.every((word) => item.dataset.room.includes(word));
    });
  };
  applyFilter();

  container.querySelectorAll("[data-day]").forEach((button) => {
    button.onclick = () => {
      roomsDay = button.dataset.day;
      App.show();
    };
  });
  container.querySelectorAll("[data-window]").forEach((button) => {
    button.onclick = () => {
      roomsWindow = button.dataset.window;
      if (roomsWindow !== "now" && roomsWindow !== "custom") [roomsStart, roomsEnd] = roomsWindow.split("-");
      App.show();
    };
  });
  container.querySelectorAll("[data-view]").forEach((button) => {
    button.onclick = () => {
      roomsView = button.dataset.view;
      App.show();
    };
  });
  container.querySelector("#custom-time").onsubmit = (event) => {
    event.preventDefault();
    const start = container.querySelector("#rooms-start").value;
    const end = container.querySelector("#rooms-end").value;
    if (!start || !end || end <= start) {
      UI.error(t("End time must be later than start time."));
      return;
    }
    [roomsStart, roomsEnd] = [start, end];
    App.show();
  };
  container.querySelector("#room-find").oninput = (event) => {
    roomsFilter = event.target.value;
    applyFilter();
  };
  container.querySelector("#teacher-form").onsubmit = (event) => {
    event.preventDefault();
    teacherQuery = container.querySelector("#teacher-query").value.trim();
    App.show();
  };
  container.querySelectorAll("[data-schedule]").forEach((button) => {
    button.onclick = UI.safely(() => openScheduleDialog(Number(button.dataset.schedule)));
  });
}

// openScheduleDialog shows an instructor's week, with the lesson going on now.
async function openScheduleDialog(instructorId) {
  const data = await Api.getInstructorSchedule(instructorId);
  const describe = (index) => {
    const lesson = data.lessons[index];
    return `${UI.slot(lesson)} &middot; ${UI.esc(lesson.course_code)} ${UI.esc(lesson.title)}${lesson.room ? ` &middot; ${UI.esc(t("room {room}", { room: lesson.room }))}` : ""}`;
  };
  const rows = data.lessons
    .map((lesson, index) => `
      <tr class="${index === data.now ? "row-now" : ""}">
        <td>${UI.slot(lesson)}</td>
        <td><strong>${UI.esc(lesson.course_code)}</strong> ${UI.esc(lesson.title)}</td>
        <td>${UI.esc(t(lesson.kind))}</td>
        <td>${UI.orDash(lesson.room)}</td>
      </tr>`)
    .join("");
  UI.openDialog(data.instructor.full_name, `
    <p class="muted">${UI.esc(data.instructor.department)}</p>
    <dl class="details">
      <dt>${UI.esc(t("Now"))}</dt><dd>${data.now === null ? UI.esc(t("No lesson right now")) : describe(data.now)}</dd>
      <dt>${UI.esc(t("Next"))}</dt><dd>${data.next === null ? "&ndash;" : describe(data.next)}</dd>
    </dl>
    ${data.lessons.length === 0
      ? `<p class="muted">${UI.esc(t("No lessons this term."))}</p>`
      : `<div class="table-wrap lessons-list"><table>
           <thead><tr><th>${UI.esc(t("Day and time"))}</th><th>${UI.esc(t("Course"))}</th><th>${UI.esc(t("Kind"))}</th><th>${UI.esc(t("Room"))}</th></tr></thead>
           <tbody>${rows}</tbody>
         </table></div>`}`);
}
