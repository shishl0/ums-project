// Check-in by the student, the way KBTU does it. The instructor opens a short
// window during class and shows a 4-digit code; the students in the room type it
// on their home page and are marked present. The server checks the code, the time
// and the course; these functions only draw the cards and the panel.

let checkinTimer = null; // the one timer of the check-in cards or panel on the page

function stopCheckinTimer() {
  clearInterval(checkinTimer);
  checkinTimer = null;
}

function minutesLeftText(secondsLeft) {
  return t("{minutes} min left", { minutes: Math.max(0, Math.ceil(secondsLeft / 60)) });
}

// ---------- Student: a card on the home page for each open check-in ----------

function checkinCardsHtml(checkins) {
  if (checkins.length === 0) return "";
  return `<div class="checkin-cards" id="checkin-cards">${checkins.map(checkinCardHtml).join("")}</div>`;
}

function checkinCardHtml(item) {
  let body;
  if (item.checked_in) {
    body = UI.inlineMessage("success", t("You are marked present."));
  } else if (item.tries_left <= 0) {
    body = UI.inlineMessage("error", t("No tries left. Ask your instructor to mark you."));
  } else {
    body = `
      <form class="checkin-form" data-course="${UI.esc(item.course_code)}" novalidate>
        <label>${UI.esc(t("Check-in code"))}
          <input class="checkin-code" inputmode="numeric" autocomplete="off" maxlength="4" placeholder="0000">
        </label>
        <button type="submit" class="button primary">${UI.esc(t("Check in"))}</button>
      </form>`;
  }
  return `
    <section class="card checkin-card">
      <h2>${UI.esc(t("Check-in: {code}", { code: item.course_code }))}</h2>
      <p class="muted">${UI.esc(item.title)}<br>${UI.esc(t("Open until {time}", { time: checkinClock(item.closes_at) }))}
        &middot; <span data-seconds-left="${item.seconds_left}">${UI.esc(minutesLeftText(item.seconds_left))}</span></p>
      ${body}
    </section>`;
}

// connectCheckinCards makes the cards of checkinCardsHtml work: the Check in
// buttons and the minutes left.
function connectCheckinCards(container) {
  stopCheckinTimer();
  const cards = container.querySelector("#checkin-cards");
  if (!cards) return;
  cards.querySelectorAll(".checkin-form").forEach((form) => {
    form.onsubmit = async (event) => {
      event.preventDefault();
      const courseCode = form.dataset.course;
      form.querySelector("button").disabled = true;
      try {
        const result = await Api.checkIn(courseCode, form.querySelector("input").value);
        UI.success(
          result.already_checked_in
            ? t("You had already checked in for {code}.", { code: courseCode })
            : t("You are checked in for {code}. You are marked present.", { code: courseCode })
        );
      } catch (error) {
        UI.error(error.message);
      }
      await App.show();
    };
  });

  // The minutes left count down; when the window ends, its card cannot be used any more.
  const started = Date.now();
  const timer = setInterval(() => {
    const labels = [...cards.querySelectorAll("[data-seconds-left]")];
    if (!cards.isConnected || labels.length === 0) {
      if (checkinTimer === timer) stopCheckinTimer();
      return;
    }
    labels.forEach((label) => {
      const left = Number(label.dataset.secondsLeft) - (Date.now() - started) / 1000;
      if (left > 0) {
        label.textContent = minutesLeftText(left);
        return;
      }
      label.removeAttribute("data-seconds-left");
      label.textContent = t("The check-in is closed.");
      const form = label.closest(".checkin-card").querySelector(".checkin-form");
      if (form) form.remove();
    });
  }, 1000);
  checkinTimer = timer;
}

// ---------- Instructor: the check-in panel on the attendance page ----------

function checkinStudentsHtml(view) {
  if (view.students.length === 0) return `<p class="muted">${UI.esc(t("No students are enrolled in this course."))}</p>`;
  const rows = view.students
    .map((student) => {
      let mark = UI.badge("not-marked", t("Not yet"));
      if (student.checked_in) mark = UI.badge("att-ok", t("Checked in"));
      else if (student.present === false) mark = UI.badge("att-over", t("Absent"));
      return `<tr><td class="no-wrap">${UI.esc(student.student_id)}</td><td>${UI.esc(student.full_name)}</td><td>${mark}</td></tr>`;
    })
    .join("");
  return `
    <p><strong>${UI.esc(t("{checked} of {total} checked in", { checked: view.checked_in, total: view.students.length }))}</strong></p>
    <div class="table-wrap"><table>
      <thead><tr><th>${UI.esc(t("Student ID"))}</th><th>${UI.esc(t("Name"))}</th><th>${UI.esc(t("Status"))}</th></tr></thead>
      <tbody>${rows}</tbody>
    </table></div>`;
}

function unmarkedCount(view) {
  return view.students.filter((student) => student.present === null).length;
}

// drawCheckinPanel draws today's check-in of a course: the code and who checked in
// while it is open, otherwise a button that opens it.
function drawCheckinPanel(panel, course, view) {
  stopCheckinTimer();
  const session = view.session;
  if (session && session.open) {
    panel.innerHTML = `
      <div class="checkin-head">
        <div>
          <h2>${UI.esc(t("Check-in"))}</h2>
          <p class="muted">${UI.esc(t("Code for students"))}</p>
          <p class="checkin-big-code">${UI.esc(session.code)}</p>
          <p class="muted">${UI.esc(t("Open until {time}", { time: checkinClock(session.closes_at) }))}
            &middot; <strong data-seconds-left="${session.seconds_left}">${UI.esc(minutesLeftText(session.seconds_left))}</strong></p>
        </div>
        <div class="checkin-actions">
          <button type="button" class="button" id="checkin-close">${UI.esc(t("Close"))}</button>
          <button type="button" class="button danger" id="checkin-close-absent">${UI.esc(t("Close and mark the rest absent"))}</button>
        </div>
      </div>
      <div class="checkin-students">${checkinStudentsHtml(view)}</div>`;
    panel.querySelector("#checkin-close").onclick = UI.safely(() => closeCheckinNow(course, false));
    panel.querySelector("#checkin-close-absent").onclick = () => confirmMarkAbsent(course, unmarkedCount(view), true);
    watchCheckin(panel, course, session.seconds_left);
    return;
  }

  const unmarked = unmarkedCount(view);
  // The check-in belongs to a lesson that goes on now; at other times the panel says
  // when the lesson is instead of offering the button.
  const markAbsentButton = session && unmarked > 0
    ? `<button type="button" class="button" id="checkin-mark-absent">${UI.esc(t("Mark the rest absent ({count})", { count: unmarked }))}</button>`
    : "";
  panel.innerHTML = `
    <h2>${UI.esc(t("Check-in"))}</h2>
    <p class="muted">${UI.esc(t("Students mark themselves present with a code during class. The code works only for a few minutes."))}</p>
    ${session ? `<p>${UI.esc(t("The check-in is closed."))}</p>${checkinStudentsHtml(view)}` : `<p>${UI.esc(t("No check-in today yet."))}</p>`}
    ${
      view.can_open
        ? `<form class="checkin-open-form" id="checkin-open-form" novalidate>
             <label>${UI.esc(t("Minutes (2-30)"))} <input type="number" id="checkin-minutes" min="2" max="30" step="1" value="10"></label>
             <button type="submit" class="button primary">${UI.esc(session ? t("Open again") : t("Open check-in"))}</button>
             ${markAbsentButton}
           </form>`
        : `<p class="muted checkin-when">${UI.icon("clock")} ${UI.esc(t("A check-in opens only during the lesson: {lesson}.", { lesson: UI.slotText(course) }))}</p>
           ${markAbsentButton ? `<div class="checkin-open-form">${markAbsentButton}</div>` : ""}`
    }`;

  const openForm = panel.querySelector("#checkin-open-form");
  if (openForm) openForm.onsubmit = UI.safely(async (event) => {
    event.preventDefault();
    const opened = await Api.openCheckin(course.course_code, panel.querySelector("#checkin-minutes").value);
    UI.success(t("Check-in is open: code {code}.", { code: opened.session.code }));
    drawCheckinPanel(panel, course, opened);
  });
  const markAbsent = panel.querySelector("#checkin-mark-absent");
  if (markAbsent) markAbsent.onclick = () => confirmMarkAbsent(course, unmarked, false);
}

// watchCheckin keeps an open panel fresh: the minutes left every second, and who
// checked in every 5 seconds. It stops when the panel leaves the page or closes.
function watchCheckin(panel, course, secondsLeft) {
  const started = Date.now();
  let lastRefresh = started;
  let busy = false;
  const timer = setInterval(async () => {
    if (!panel.isConnected) {
      if (checkinTimer === timer) stopCheckinTimer();
      return;
    }
    const left = secondsLeft - (Date.now() - started) / 1000;
    const label = panel.querySelector("[data-seconds-left]");
    if (label) label.textContent = minutesLeftText(left);
    if (busy || (left > 0 && Date.now() - lastRefresh < 5000)) return;
    busy = true;
    lastRefresh = Date.now();
    try {
      const view = await Api.getCheckin(course.course_code);
      if (checkinTimer !== timer || !panel.isConnected) return; // the page changed meanwhile
      if (view.session && view.session.open) {
        panel.querySelector(".checkin-students").innerHTML = checkinStudentsHtml(view);
        panel.querySelector("#checkin-close-absent").onclick = () => confirmMarkAbsent(course, unmarkedCount(view), true);
      } else {
        drawCheckinPanel(panel, course, view); // the time ran out, or another tab closed it
      }
    } catch (error) {
      // A short network problem: the next refresh tries again.
    } finally {
      busy = false;
    }
  }, 1000);
  checkinTimer = timer;
}

// confirmMarkAbsent asks before the students without a mark for today are marked
// absent. open says whether the window is still open: then it closes too.
function confirmMarkAbsent(course, count, open) {
  const text = open
    ? t("Students without a mark for today: {count}. They will be marked absent, and the check-in closes.", { count })
    : t("Students without a mark for today: {count}. They will be marked absent.", { count });
  const body = UI.openDialog(t("Mark the rest absent?"), `
    <p>${UI.esc(text)}</p>
    <div class="dialog-actions">
      <button type="button" class="button danger" id="confirm-absent">${UI.esc(open ? t("Close and mark the rest absent") : t("Mark the rest absent"))}</button>
      <button type="button" class="button" id="cancel-absent">${UI.esc(t("Cancel"))}</button>
    </div>`);
  body.querySelector("#cancel-absent").onclick = UI.closeDialog;
  body.querySelector("#confirm-absent").onclick = UI.safely(async () => {
    UI.closeDialog();
    await closeCheckinNow(course, true);
  });
}

async function closeCheckinNow(course, markAbsent) {
  const result = await Api.closeCheckin(course.course_code, markAbsent);
  UI.success(
    markAbsent
      ? t("Check-in closed. Marked absent: {count}.", { count: result.marked_absent })
      : t("The check-in is closed.")
  );
  await App.show(); // the attendance sheet below shows the new marks
}
