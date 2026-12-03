// The first page of every role: what matters today, in one place, with links to
// the pages where the work is done.

// homeCard is one card of a home page: a coloured symbol, a title, the content and
// a link to the page where the work is done.
function homeCard(icon, tint, title, bodyHtml, link, linkText) {
  return `
    <section class="card home-card">
      <h2><span class="chip-icon" style="--tint:${tint}">${UI.icon(icon)}</span>${UI.esc(title)}</h2>
      ${bodyHtml}
      ${link ? `<p class="home-link"><a href="${link}">${UI.esc(linkText)}${UI.icon("chevron-right")}</a></p>` : ""}
    </section>`;
}

// greeting says good morning, afternoon or evening, by the clock of this computer.
function greeting(name) {
  const hour = new Date().getHours();
  if (hour < 12) return t("Good morning, {name}", { name });
  if (hour < 18) return t("Good afternoon, {name}", { name });
  return t("Good evening, {name}", { name });
}

function homeHeading(user) {
  return `<h1>${UI.esc(greeting(user.name))}</h1><p class="muted">${UI.esc(UI.longDate(new Date()))}</p>`;
}

function newsListHtml(news) {
  if (news.length === 0) return `<p class="muted">${UI.esc(t("There is no news for you."))}</p>`;
  return `<ul class="plain-list">${news
    .slice(0, 3)
    .map((item) => `<li><strong>${UI.esc(item.title)}</strong><br><span class="muted">${UI.dateTime(item.created_at)}</span></li>`)
    .join("")}</ul>`;
}

function lessonListHtml(lessons, emptyText) {
  if (lessons.length === 0) return `<p class="muted">${UI.esc(emptyText)}</p>`;
  return `<ul class="plain-list">${lessons
    .map((lesson) => `
      <li><strong>${UI.esc(lesson.start_time)}-${UI.esc(lesson.end_time)}</strong> ${UI.esc(lesson.course_code)} ${UI.esc(lesson.title)}
      ${lesson.room ? `<span class="muted">&middot; ${UI.esc(t("room {room}", { room: lesson.room }))}</span>` : ""}</li>`)
    .join("")}</ul>`;
}

async function renderStudentHome(container, user) {
  const [enrollments, records, news, complaints, checkins] = await Promise.all([
    Api.getStudentEnrollments(user.ref_id),
    Api.getStudentRecords(user.ref_id),
    Api.getNews("", "mine"),
    Api.getStudentComplaints(user.ref_id),
    Api.getOpenCheckins()
  ]);
  const today = UI.todayCode();
  const lessons = enrollments
    .filter((row) => row.status === "Confirmed" && row.course.day_of_week === today)
    .map((row) => ({ ...row.course }))
    .sort((a, b) => a.start_time.localeCompare(b.start_time));
  const alerts = records.filter((row) => row.status === "Confirmed" && row.attendance.status !== "ok");
  const alertsHtml =
    alerts.length === 0
      ? `<p class="muted">${UI.esc(t("You are within the absence limit in all courses."))}</p>`
      : `<ul class="plain-list">${alerts
          .map((row) => `<li><strong>${UI.esc(row.course_code)}</strong> ${UI.attendance(row.attendance)}</li>`)
          .join("")}</ul>`;
  const replies = complaints.filter((complaint) => complaint.reply).slice(0, 2);
  const repliesHtml =
    replies.length === 0
      ? `<p class="muted">${UI.esc(t("No replies yet."))}</p>`
      : `<ul class="plain-list">${replies
          .map((complaint) => `<li><strong>${UI.esc(complaint.subject)}</strong> ${UI.badge(complaint.status)}<br><span class="muted">${UI.esc(complaint.reply)}</span></li>`)
          .join("")}</ul>`;

  container.innerHTML = `
    ${homeHeading(user)}
    ${checkinCardsHtml(checkins)}
    <div class="home-grid">
      ${homeCard("calendar", "var(--red)", t("Today, {day}", { day: t.day(today) }), lessonListHtml(lessons, t("No classes today.")), "#/schedule", t("My schedule"))}
      ${homeCard("clipboard", "var(--green)", t("Attendance"), alertsHtml, "#/grades", t("My grades and attendance"))}
      ${homeCard("news", "var(--orange)", t("News for you"), newsListHtml(news), "#/news", t("All news"))}
      ${homeCard("bubble", "var(--indigo)", t("Replies to my complaints"), repliesHtml, "#/complaints", t("Complaints"))}
    </div>`;
  connectCheckinCards(container);
}

async function renderInstructorHome(container, user) {
  const [schedule, courses, news] = await Promise.all([
    Api.getInstructorSchedule(user.ref_id),
    Api.getInstructorCourses(user.ref_id),
    Api.getNews("", "mine")
  ]);
  const lessons = schedule.lessons.filter((lesson) => lesson.day_of_week === schedule.today);
  const atRisk = [];
  courses.forEach((course) =>
    course.students
      .filter((student) => student.status === "Confirmed" && student.attendance.status !== "ok")
      .forEach((student) => atRisk.push({ course, student }))
  );
  const riskHtml =
    atRisk.length === 0
      ? `<p class="muted">${UI.esc(t("No student is close to the absence limit."))}</p>`
      : `<ul class="plain-list">${atRisk
          .map(({ course, student }) => `<li><strong>${UI.esc(student.full_name)}</strong> &middot; ${UI.esc(course.course_code)}<br>${UI.attendance(student.attendance)}</li>`)
          .join("")}</ul>`;

  container.innerHTML = `
    ${homeHeading(user)}
    <div class="home-grid">
      ${homeCard("calendar", "var(--red)", t("Today, {day}", { day: t.day(schedule.today) }), lessonListHtml(lessons, t("No classes today.")), "#/rooms", t("Free rooms"))}
      ${homeCard("warning", "var(--orange)", t("Students at risk"), riskHtml, "#/attendance", t("Attendance"))}
      ${homeCard("news", "var(--teal)", t("News for you"), newsListHtml(news), "#/news", t("All news"))}
    </div>`;
}

async function renderRegistrarHome(container, user) {
  const [openComplaints, seats, risks, imports, log] = await Promise.all([
    Api.getAllComplaints("Open"),
    Api.getFreeSeatsReport(),
    Api.getAttendanceReport(),
    Api.getWspImports(),
    Api.getRegistrarLog()
  ]);
  const fullCourses = seats.filter((row) => row.free_seats <= 0).length;
  const stat = (number, label, link) =>
    `<a class="stat card" href="${link}"><span class="stat-number">${number}</span><span>${UI.esc(label)}</span></a>`;
  const lastImport = imports[0];
  const logHtml =
    log.length === 0
      ? `<p class="muted">${UI.esc(t("No registrar actions yet."))}</p>`
      : `<ul class="plain-list">${log
          .slice(0, 4)
          .map((row) => `<li><strong>${UI.esc(t(row.action))}</strong> ${UI.esc(row.details)}<br><span class="muted">${UI.dateTime(row.created_at)} &middot; ${UI.esc(row.registrar)}</span></li>`)
          .join("")}</ul>`;

  container.innerHTML = `
    ${homeHeading(user)}
    <div class="stat-row">
      ${stat(openComplaints.length, t("open complaints"), "#/complaints")}
      ${stat(fullCourses, t("full courses"), "#/reports")}
      ${stat(risks.length, t("students at risk"), "#/reports")}
    </div>
    <div class="home-grid">
      ${homeCard("tray", "var(--teal)", t("Last import from WSP"),
        lastImport
          ? `<p>${UI.esc(t(lastImport.kind))}, ${UI.dateTime(lastImport.created_at)}<br><span class="muted">${UI.esc(t("{created} new, {skipped} skipped", { created: lastImport.created, skipped: lastImport.skipped }))}</span></p>`
          : `<p class="muted">${UI.esc(t("No imports yet."))}</p>`,
        "#/wsp", t("WSP import"))}
      ${homeCard("clock", "var(--indigo)", t("Latest actions"), logHtml, "#/log", t("Activity log"))}
    </div>`;
}
