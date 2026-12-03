let catalogSearch = "";

// Hides the rows that do not match. Every word must be found, in any order.
function filterCatalog(container) {
  const words = catalogSearch.toLowerCase().split(/\s+/).filter(Boolean);
  const rows = [...container.querySelectorAll("tbody tr")];
  let shown = 0;
  rows.forEach((row) => {
    row.hidden = !words.every((word) => row.dataset.search.includes(word));
    if (!row.hidden) shown += 1;
  });
  container.querySelector("#catalog-count").textContent = t("Showing {shown} of {total} courses.", { shown, total: rows.length });
}

// latestRecords keeps the newest attempt of every course: after a retake the
// old F is history, and the new attempt is what counts.
function latestRecords(records) {
  const byCode = {};
  records.forEach((record) => {
    if (!byCode[record.course_code] || byCode[record.course_code].attempt < record.attempt) byCode[record.course_code] = record;
  });
  return byCode;
}

function isFailed(record) {
  return record && record.status === "Completed" && record.letter === "F";
}

async function renderCatalog(container, user) {
  const [courses, enrollments, records] = await Promise.all([
    Api.getCourses(),
    Api.getStudentEnrollments(user.ref_id),
    Api.getStudentRecords(user.ref_id)
  ]);
  const latest = latestRecords(records);

  const rows = courses
    .map((course) => {
      const mine = enrollments.filter((row) => row.course_code === course.course_code).pop();
      let status = mine && mine.status !== "Rejected" ? UI.badge(mine.status) : "";
      if (isFailed(latest[course.course_code]) && (!mine || mine.status !== "Confirmed")) {
        status = UI.badge("retake", t("Retake possible"));
      }
      const searchText = `${course.course_code} ${course.title} ${course.instructor_name}`.toLowerCase();
      return `
        <tr data-search="${UI.esc(searchText)}">
          <td><strong>${UI.esc(course.course_code)}</strong></td>
          <td>${UI.esc(course.title)}</td>
          <td class="number">${UI.esc(course.credits)}</td>
          <td>${UI.instructor(course.instructor_name)}</td>
          <td>${UI.slot(course)}</td>
          <td class="number no-wrap ${course.free_seats <= 0 ? "seats-none" : ""}">${UI.esc(course.free_seats)}${UI.bar(course.seats_total > 0 ? course.free_seats / course.seats_total : 0, course.free_seats <= 0 ? "none" : course.free_seats / Math.max(course.seats_total, 1) < 0.2 ? "low" : "")}</td>
          <td>${UI.prerequisiteList(course)}</td>
          <td class="no-wrap action-column">
            ${status}
            <button type="button" class="button small primary" data-enroll="${UI.esc(course.course_code)}">${UI.esc(t("Enroll"))}</button>
          </td>
        </tr>`;
    })
    .join("");

  container.innerHTML = `
    <h1>${UI.esc(t("Courses"))}</h1>
    <p class="muted">${UI.esc(t("Press Enroll to see the course details before you confirm."))}</p>
    <div class="filters">
      <label>${UI.esc(t("Search"))} <input id="catalog-search" type="search" placeholder="${UI.esc(t("Code, title or instructor"))}" value="${UI.esc(catalogSearch)}"></label>
      ${Files.exportButton("export-courses")}
    </div>
    <p class="muted" id="catalog-count"></p>
    <div class="table-wrap card flush">
      <table>
        <thead>
          <tr><th>${UI.esc(t("Code"))}</th><th>${UI.esc(t("Title"))}</th><th class="number">${UI.esc(t("Credits"))}</th><th>${UI.esc(t("Instructor"))}</th><th>${UI.esc(t("Day and time"))}</th><th class="number">${UI.esc(t("Free seats"))}</th><th>${UI.esc(t("Prerequisites"))}</th><th class="action-column"><span class="visually-hidden">${UI.esc(t("Action"))}</span></th></tr>
        </thead>
        <tbody>${rows}</tbody>
      </table>
    </div>`;

  container.querySelectorAll("[data-enroll]").forEach((button) => {
    button.onclick = UI.safely(() => openEnrollDialog(user, button.dataset.enroll));
  });
  container.querySelector("#catalog-search").oninput = (event) => {
    catalogSearch = event.target.value;
    filterCatalog(container);
  };
  filterCatalog(container);
  Files.connectExport(container, "export-courses", Api.exportCourses);
}

// All the lessons of a course in the WSP schedule. A course from the demo data has none.
function courseLessonsHtml(lessons) {
  if (lessons.length === 0) return "";
  const rows = lessons
    .map((lesson) => `
      <tr>
        <td>${UI.esc(t(lesson.kind))}</td>
        <td>${UI.slot(lesson)}</td>
        <td>${UI.orDash(lesson.room)}</td>
        <td>${UI.instructor(lesson.instructor_name)}</td>
        <td class="number no-wrap">${lesson.seats_total === null ? "-" : `${UI.esc(lesson.seats_taken)}/${UI.esc(lesson.seats_total)}`}</td>
      </tr>`)
    .join("");
  return `
    <h3>${UI.esc(t("Lessons in WSP"))}</h3>
    <p class="muted">${UI.esc(t("All sections of this course. The seats are the numbers in WSP."))}</p>
    <div class="table-wrap lessons-list">
      <table>
        <thead><tr><th>${UI.esc(t("Kind"))}</th><th>${UI.esc(t("Day and time"))}</th><th>${UI.esc(t("Room"))}</th><th>${UI.esc(t("Instructor"))}</th><th class="number">${UI.esc(t("Seats"))}</th></tr></thead>
        <tbody>${rows}</tbody>
      </table>
    </div>`;
}

async function openEnrollDialog(user, courseCode) {
  const [course, records] = await Promise.all([
    Api.getEnrollmentPreview(user.ref_id, courseCode),
    Api.getStudentRecords(user.ref_id)
  ]);
  const previous = latestRecords(records)[courseCode];
  const missingCodes = course.missing_prerequisites.map((required) => required.course_code);
  const prerequisites =
    course.prerequisites.length === 0
      ? UI.esc(t("None"))
      : course.prerequisites
          .map((required) => {
            const label = missingCodes.includes(required.course_code) ? t("not passed") : t("passed");
            return `${UI.esc(required.course_code)} ${UI.esc(required.title)} (${UI.esc(label)})`;
          })
          .join("<br>");

  const body = UI.openDialog(t("Enroll in {code}", { code: course.course_code }), `
    ${isFailed(previous) ? UI.inlineMessage("warning", t("This is a retake: attempt {attempt}. The new grade will replace the F in your GPA.", { attempt: previous.attempt + 1 })) : ""}
    <dl class="details">
      <dt>${UI.esc(t("Course"))}</dt><dd>${UI.esc(course.title)}</dd>
      <dt>${UI.esc(t("Credits"))}</dt><dd>${UI.esc(course.credits)}</dd>
      <dt>${UI.esc(t("Day and time"))}</dt><dd>${UI.slot(course)}</dd>
      <dt>${UI.esc(t("Room"))}</dt><dd>${UI.orDash(course.room)}</dd>
      <dt>${UI.esc(t("Instructor"))}</dt><dd>${UI.instructor(course.instructor_name)}</dd>
      <dt>${UI.esc(t("Free seats"))}</dt><dd>${UI.esc(t("{free} of {total}", { free: course.free_seats, total: course.seats_total }))}</dd>
      <dt>${UI.esc(t("Prerequisites"))}</dt><dd>${prerequisites}</dd>
    </dl>
    ${courseLessonsHtml(course.lessons)}
    <div class="dialog-actions">
      <button type="button" class="button primary" id="confirm-enroll">${UI.esc(t("Confirm enrollment"))}</button>
      <button type="button" class="button" id="cancel-enroll">${UI.esc(t("Cancel"))}</button>
    </div>`);

  body.querySelector("#cancel-enroll").onclick = UI.closeDialog;
  body.querySelector("#confirm-enroll").onclick = () => confirmEnroll(user, course);
}

async function confirmEnroll(user, course) {
  try {
    await Api.enroll(user.ref_id, course.course_code);
    UI.closeDialog();
    UI.success(t("You are now enrolled in {code} {title}.", { code: course.course_code, title: course.title }));
    await App.show();
  } catch (error) {
    showEnrollRejection(user, course, error);
  }
}

function showEnrollRejection(user, course, error) {
  const reasons = (error.problems || [error.message]).map((text) => UI.inlineMessage("error", text)).join("");

  let alternativesHtml = "";
  if (error.alternatives) {
    const items = error.alternatives
      .map((other) => `
        <tr>
          <td><strong>${UI.esc(other.course_code)}</strong> ${UI.esc(other.title)}</td>
          <td>${UI.slot(other)}</td>
          <td class="number">${UI.esc(other.free_seats)}</td>
          <td><button type="button" class="button small" data-alternative="${UI.esc(other.course_code)}">${UI.esc(t("Choose"))}</button></td>
        </tr>`)
      .join("");
    if (error.alternatives.length > 0) {
      alternativesHtml = `
        <h3>${UI.esc(t("Alternative courses"))}</h3>
        <p class="muted">${UI.esc(t("These have free seats and fit your schedule."))}</p>
        <div class="table-wrap">
          <table>
            <thead><tr><th>${UI.esc(t("Course"))}</th><th>${UI.esc(t("Day and time"))}</th><th class="number">${UI.esc(t("Free seats"))}</th><th><span class="visually-hidden">${UI.esc(t("Action"))}</span></th></tr></thead>
            <tbody>${items}</tbody>
          </table>
        </div>`;
    } else if (error.alternatives_searched) {
      alternativesHtml = `<p class="muted">${UI.esc(t("No other course with free seats fits your schedule right now."))}</p>`;
    }
  }

  const body = UI.setDialogBody(`
    <p class="muted">${UI.esc(t("You were not enrolled in {code}. Nothing has changed.", { code: course.course_code }))}</p>
    ${reasons}
    ${alternativesHtml}
    <div class="dialog-actions"><button type="button" class="button" id="close-rejection">${UI.esc(t("Close"))}</button></div>`);

  body.querySelector("#close-rejection").onclick = UI.closeDialog;
  body.querySelectorAll("[data-alternative]").forEach((button) => {
    button.onclick = UI.safely(() => openEnrollDialog(user, button.dataset.alternative));
  });
}

const HOUR_HEIGHT = 56;

function toMinutes(timeText) {
  const [hours, minutes] = timeText.split(":").map(Number);
  return hours * 60 + minutes;
}

function dayColumnHtml(day, courses, firstHour) {
  const sorted = courses
    .filter((course) => course.day_of_week === day)
    .sort((a, b) => a.start_time.localeCompare(b.start_time));

  const blocks = sorted
    .map((course) => {
      const overlapping = sorted.filter((other) => slotsTouch(other, course));
      const clash = overlapping.length > 1;
      const lane = overlapping.indexOf(course);
      const top = ((toMinutes(course.start_time) - firstHour * 60) / 60) * HOUR_HEIGHT;
      const height = ((toMinutes(course.end_time) - toMinutes(course.start_time)) / 60) * HOUR_HEIGHT;
      const width = 100 / overlapping.length;
      return `
        <div class="class-block ${clash ? "clash" : ""}" style="top:${top}px;height:${height}px;left:${lane * width}%;width:${width}%">
          <strong>${UI.esc(course.course_code)}</strong>
          <span>${UI.esc(course.title)}</span>
          <span>${UI.esc(course.start_time)}-${UI.esc(course.end_time)}</span>
        </div>`;
    })
    .join("");
  return `<div class="day-column">${blocks}</div>`;
}

function slotsTouch(a, b) {
  return a.start_time < b.end_time && b.start_time < a.end_time;
}

function timetableHtml(courses) {
  let firstHour = 8;
  let lastHour = 18;
  courses.forEach((course) => {
    firstHour = Math.min(firstHour, Math.floor(toMinutes(course.start_time) / 60));
    lastHour = Math.max(lastHour, Math.ceil(toMinutes(course.end_time) / 60));
  });

  let hourLabels = "";
  for (let hour = firstHour; hour < lastHour; hour++) {
    hourLabels += `<div class="hour-label">${String(hour).padStart(2, "0")}:00</div>`;
  }
  // Saturday and Sunday appear only for students who have classes on those days.
  const days = WEEK_DAYS.filter((day, index) => index < 5 || courses.some((course) => course.day_of_week === day));
  const headings = days.map((day) => `<div class="day-heading">${UI.esc(t.day(day))}</div>`).join("");
  const columns = days.map((day) => dayColumnHtml(day, courses, firstHour)).join("");

  return `
    <div class="timetable-wrap card flush" tabindex="0" aria-label="${UI.esc(t("Weekly timetable"))}">
      <div class="timetable" style="--hour-height:${HOUR_HEIGHT}px;--hours:${lastHour - firstHour};--days:${days.length}">
        <div class="day-heading"></div>${headings}
        <div class="hour-column">${hourLabels}</div>${columns}
      </div>
    </div>
    ${courses.length ? dayListHtml(courses, days) : ""}`;
}

// dayListHtml is the same week as a list by day. A phone shows it instead of the
// grid, which would not fit without scrolling sideways.
function dayListHtml(courses, days) {
  return `<div class="day-list card">${days
    .map((day) => {
      const lessons = courses.filter((course) => course.day_of_week === day).sort((a, b) => a.start_time.localeCompare(b.start_time));
      if (lessons.length === 0) return "";
      return `
        <section class="day-group">
          <h3>${UI.esc(t.day(day))}</h3>
          <ul class="plain-list">${lessons
            .map((course) => `<li><strong>${UI.esc(course.start_time)}–${UI.esc(course.end_time)}</strong> ${UI.esc(course.course_code)} ${UI.esc(course.title)}${course.room ? ` <span class="muted">&middot; ${UI.esc(t("room {room}", { room: course.room }))}</span>` : ""}</li>`)
            .join("")}</ul>
        </section>`;
    })
    .join("")}</div>`;
}

function attemptLabel(attempt) {
  return attempt > 1 ? ` ${UI.badge("retake", t("Retake {attempt}", { attempt }))}` : "";
}

async function renderSchedule(container, user) {
  const enrollments = await Api.getStudentEnrollments(user.ref_id);
  const confirmed = enrollments.filter((row) => row.status === "Confirmed").map((row) => row.course);

  const rows = enrollments
    .map((row) => `
      <tr>
        <td><strong>${UI.esc(row.course_code)}</strong>${attemptLabel(row.attempt)}</td>
        <td>${UI.esc(row.course.title)}</td>
        <td>${UI.slot(row.course)}</td>
        <td>${UI.orDash(row.course.room)}</td>
        <td>${UI.instructor(row.course.instructor_name)}</td>
        <td class="no-wrap">${UI.esc(row.enroll_date)}</td>
        <td>${UI.badge(row.status)}</td>
      </tr>`)
    .join("");

  container.innerHTML = `
    <h1>${UI.esc(t("My schedule"))}</h1>
    ${confirmed.length === 0 ? `<p class="muted">${UI.esc(t("You have no confirmed courses yet."))}</p>` : ""}
    ${timetableHtml(confirmed)}
    <h2>${UI.esc(t("My enrollments"))}</h2>
    ${
      enrollments.length === 0
        ? `<p class="muted">${UI.esc(t("No enrollments yet. Open Courses to enroll."))}</p>`
        : `<div class="table-wrap card flush"><table>
             <thead><tr><th>${UI.esc(t("Code"))}</th><th>${UI.esc(t("Title"))}</th><th>${UI.esc(t("Day and time"))}</th><th>${UI.esc(t("Room"))}</th><th>${UI.esc(t("Instructor"))}</th><th>${UI.esc(t("Enrolled on"))}</th><th>${UI.esc(t("Status"))}</th></tr></thead>
             <tbody>${rows}</tbody>
           </table></div>
           <p class="muted">${UI.esc(t("Status \"Rejected\" means the registrar's office cancelled the enrollment."))}</p>`
    }`;
}

async function renderGrades(container, user) {
  const records = await Api.getStudentRecords(user.ref_id);
  // Two tables, so that neither has to squeeze: the grade by the parts of the
  // syllabus, and the attendance of the running courses.
  const gradeRows = records
    .map((row) => `
      <tr data-key="${UI.esc(row.course_code)}-${row.attempt}">
        <td><strong>${UI.esc(row.course_code)}</strong>${attemptLabel(row.attempt)}</td>
        <td>${UI.esc(row.title)}</td>
        <td>${UI.badge(row.status)}</td>
        <td class="number">${UI.points(row.attestation1)}</td>
        <td class="number">${UI.points(row.attestation2)}</td>
        <td class="number">${UI.points(row.final_exam)}</td>
        <td class="number"><strong>${UI.points(row.score)}</strong></td>
        <td class="grade-letter">${Grading.cell(row.letter, row.grade_note, row.warning, row.needed)}</td>
      </tr>`)
    .join("");
  const running = records.filter((row) => row.status === "Confirmed");
  const attendanceRows = running
    .map((row) => `
      <tr data-key="${UI.esc(row.course_code)}">
        <td><strong>${UI.esc(row.course_code)}</strong></td>
        <td>${UI.esc(row.title)}</td>
        <td class="number">${row.classes_marked === 0 ? "&ndash;" : UI.esc(t("{present} of {marked}", { present: row.classes_present, marked: row.classes_marked }))}</td>
        <td class="number">${UI.orDash(row.attendance_percent, "%")}</td>
        <td>${UI.attendance(row.attendance)}</td>
        <td class="number">${UI.esc(t("{hours} h", { hours: UI.hours(row.attendance.hours_left) }))}</td>
      </tr>`)
    .join("");

  container.innerHTML = `
    <h1>${UI.esc(t("My grades and attendance"))}</h1>
    ${
      records.length === 0
        ? `<p class="muted">${UI.esc(t("Nothing to show yet."))}</p>`
        : `${Grading.scaleHtml()}
           <h2>${UI.esc(t("Grades"))}</h2>
           <div class="table-wrap card flush"><table>
             <thead><tr><th>${UI.esc(t("Code"))}</th><th>${UI.esc(t("Title"))}</th><th>${UI.esc(t("Status"))}</th>
               ${Grading.headersHtml("number")}
               <th class="number">${UI.esc(t("Total"))}</th><th class="grade-letter">${UI.esc(t("Letter"))}</th></tr></thead>
             <tbody>${gradeRows}</tbody>
           </table></div>
           ${
             running.length === 0
               ? ""
               : `<h2>${UI.esc(t("Attendance"))}</h2>
                  <div class="table-wrap card flush"><table>
                    <thead><tr><th>${UI.esc(t("Code"))}</th><th>${UI.esc(t("Title"))}</th><th class="number">${UI.esc(t("Classes attended"))}</th><th class="number">${UI.esc(t("Attendance"))}</th><th>${UI.esc(t("Absences"))}</th><th class="number">${UI.esc(t("Hours left"))}</th></tr></thead>
                    <tbody>${attendanceRows}</tbody>
                  </table></div>
                  <p class="muted">${UI.esc(t("You may miss at most 30% of a course's hours: hours a week x 15 weeks x 30%, rounded down. A missed class counts its full length."))}</p>`
           }`
    }`;
}

async function renderComplaints(container, user) {
  const [courses, complaints, enrollments] = await Promise.all([
    Api.getCourses(),
    Api.getStudentComplaints(user.ref_id),
    Api.getStudentEnrollments(user.ref_id)
  ]);

  // The catalog is long, so the student's own courses come first.
  const myCodes = enrollments.map((row) => row.course_code);
  const myCourses = courses.filter((course) => myCodes.includes(course.course_code));
  const otherCourses = courses.filter((course) => !myCodes.includes(course.course_code));
  const courseChoices =
    myCourses.length === 0
      ? UI.courseOptions(courses)
      : `<optgroup label="${UI.esc(t("My courses"))}">${UI.courseOptions(myCourses)}</optgroup>
         <optgroup label="${UI.esc(t("All courses"))}">${UI.courseOptions(otherCourses)}</optgroup>`;

  const list = complaints
    .map((complaint) => `
      <article class="card complaint">
        <div class="complaint-header">
          <h3>${UI.esc(complaint.subject)}</h3>
          ${UI.badge(complaint.status)}
        </div>
        <p class="muted">${UI.dateTime(complaint.created_at)}${complaint.course_code ? ` &middot; ${UI.esc(complaint.course_code)}` : ""}</p>
        <p class="pre-wrap">${UI.esc(complaint.message)}</p>
        ${
          complaint.reply
            ? `<div class="reply"><strong>${UI.esc(t("Reply from the registrar's office"))}</strong>${complaint.answered_at ? ` <span class="muted">${UI.dateTime(complaint.answered_at)}</span>` : ""}<p class="pre-wrap">${UI.esc(complaint.reply)}</p></div>`
            : `<p class="muted">${UI.esc(t("No reply yet."))}</p>`
        }
      </article>`)
    .join("");

  container.innerHTML = `
    <h1>${UI.esc(t("Complaints"))}</h1>
    <form id="complaint-form" class="card form-narrow" novalidate>
      <h2>${UI.esc(t("Send a complaint to the registrar's office"))}</h2>
      <label>${UI.esc(t("Subject"))} <input id="complaint-subject" maxlength="120"></label>
      <label>${UI.esc(t("Related course (optional)"))}
        <select id="complaint-course"><option value="">${UI.esc(t("No course"))}</option>${courseChoices}</select>
      </label>
      <label>${UI.esc(t("Message"))} <textarea id="complaint-message" rows="4"></textarea></label>
      <button type="submit" class="button primary">${UI.esc(t("Send complaint"))}</button>
    </form>
    <h2>${UI.esc(t("My complaints"))}</h2>
    ${list || `<p class="muted">${UI.esc(t("You have not sent any complaints."))}</p>`}`;

  container.querySelector("#complaint-form").onsubmit = UI.safely(async (event) => {
    event.preventDefault();
    await Api.sendComplaint(
      user.ref_id,
      container.querySelector("#complaint-subject").value,
      container.querySelector("#complaint-message").value,
      container.querySelector("#complaint-course").value
    );
    UI.success(t("Your complaint has been sent."));
    await App.show();
  });
}

Views.student = {
  pages: [
    { path: "home", title: "Home", render: renderStudentHome },
    { path: "courses", title: "Courses", render: renderCatalog },
    { path: "schedule", title: "My schedule", render: renderSchedule },
    { path: "grades", title: "My grades", render: renderGrades },
    { path: "transcript", title: "Transcript", render: renderTranscript },
    { path: "complaints", title: "Complaints", render: renderComplaints },
    { path: "news", title: "News", render: renderNews },
    { path: "medcenter", title: "Med center", render: renderMedCenter },
    { path: "notifications", title: "Notifications", render: renderNotifications },
    { path: "search", title: "Search", render: renderSearch, hidden: true }
  ]
};
