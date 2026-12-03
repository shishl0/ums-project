let searchStudentId = "";
let searchCourseCode = "";

async function renderEnrollments(container) {
  const courses = await Api.getCourses();
  let enrollments = [];
  let searchError = "";
  try {
    enrollments = await Api.searchEnrollments(searchStudentId, searchCourseCode);
  } catch (error) {
    searchError = error.message;
  }

  const rows = enrollments
    .map((row) => `
      <tr>
        <td class="no-wrap">${UI.esc(row.student_id)}</td>
        <td>${UI.esc(row.full_name)}</td>
        <td><strong>${UI.esc(row.course_code)}</strong> ${UI.esc(row.title)}${row.attempt > 1 ? ` ${UI.badge("retake", t("Retake {attempt}", { attempt: row.attempt }))}` : ""}</td>
        <td class="no-wrap">${UI.esc(row.enroll_date)}</td>
        <td>${UI.badge(row.status)}</td>
        <td class="action-column">${
          row.status === "Confirmed" || row.status === "Waitlisted"
            ? `<button type="button" class="button small danger" data-cancel="${row.enrollment_id}">${UI.esc(t("Cancel"))}</button>`
            : ""
        }</td>
      </tr>`)
    .join("");

  let resultsHtml;
  if (searchError) {
    resultsHtml = UI.inlineMessage("error", searchError);
  } else if (enrollments.length === 0) {
    resultsHtml = `<p class="muted">${UI.esc(t("No enrollments match this search."))}</p>`;
  } else {
    resultsHtml = `
      <div class="table-wrap card flush"><table>
        <thead><tr><th>${UI.esc(t("Student ID"))}</th><th>${UI.esc(t("Name"))}</th><th>${UI.esc(t("Course"))}</th><th>${UI.esc(t("Enrolled on"))}</th><th>${UI.esc(t("Status"))}</th><th class="action-column"><span class="visually-hidden">${UI.esc(t("Action"))}</span></th></tr></thead>
        <tbody>${rows}</tbody>
      </table></div>`;
  }

  container.innerHTML = `
    <h1>${UI.esc(t("Enrollments"))}</h1>
    <form id="search-form" class="filters" novalidate>
      <label>${UI.esc(t("Student ID"))} <input id="search-student" placeholder="25B000101" value="${UI.esc(searchStudentId)}"></label>
      <label>${UI.esc(t("Course"))}
        <select id="search-course"><option value="">${UI.esc(t("All courses"))}</option>${UI.courseOptions(courses, searchCourseCode)}</select>
      </label>
      <button type="submit" class="button primary">${UI.esc(t("Search"))}</button>
      <button type="button" class="button" id="clear-search">${UI.esc(t("Clear"))}</button>
      ${Files.exportButton("export-enrollments")}
    </form>
    ${resultsHtml}`;

  container.querySelector("#search-form").onsubmit = (event) => {
    event.preventDefault();
    searchStudentId = container.querySelector("#search-student").value.trim().toUpperCase();
    searchCourseCode = container.querySelector("#search-course").value;
    App.show();
  };
  container.querySelector("#clear-search").onclick = () => {
    searchStudentId = "";
    searchCourseCode = "";
    App.show();
  };
  container.querySelectorAll("[data-cancel]").forEach((button) => {
    const row = enrollments.find((item) => item.enrollment_id === Number(button.dataset.cancel));
    button.onclick = () => openCancelDialog(row);
  });
  // The file has the rows of the search that is shown, not of what is typed now.
  Files.connectExport(container, "export-enrollments", () => Api.exportEnrollments(searchStudentId, searchCourseCode));
}

function openCancelDialog(row) {
  const body = UI.openDialog(t("Cancel enrollment"), `
    <p>${UI.esc(t("{name} ({id}) from {course}. The seat becomes free again.", { name: row.full_name, id: row.student_id, course: `${row.course_code} ${row.title}` }))}</p>
    <div id="dialog-error"></div>
    <label>${UI.esc(t("Reason"))} <textarea id="cancel-reason" rows="3"></textarea></label>
    <div class="dialog-actions">
      <button type="button" class="button danger" id="confirm-cancel">${UI.esc(t("Cancel enrollment"))}</button>
      <button type="button" class="button" id="keep-enrollment">${UI.esc(t("Keep enrollment"))}</button>
    </div>`);

  body.querySelector("#keep-enrollment").onclick = UI.closeDialog;
  body.querySelector("#confirm-cancel").onclick = () =>
    runDialogAction(body, async () => {
      await Api.cancelEnrollment(row.enrollment_id, body.querySelector("#cancel-reason").value);
      return t("Enrollment cancelled: {id} from {code}.", { id: row.student_id, code: row.course_code });
    });
}

async function runDialogAction(body, action) {
  try {
    const successText = await action();
    UI.closeDialog();
    UI.success(successText);
    await App.show();
  } catch (error) {
    body.querySelector("#dialog-error").innerHTML = UI.inlineMessage("error", error.message);
  }
}

let registrarCourseFilter = "";

async function renderRegistrarCourses(container) {
  const [courses, instructors] = await Promise.all([Api.getCourses(), Api.getInstructors()]);

  const rows = courses
    .map((course) => `
      <tr>
        <td><strong>${UI.esc(course.course_code)}</strong></td>
        <td>${UI.esc(course.title)}</td>
        <td>${UI.slot(course)}</td>
        <td>${UI.instructor(course.instructor_name)}</td>
        <td class="number">${UI.esc(course.seats_total)}</td>
        <td class="number ${course.free_seats <= 0 ? "seats-none" : ""}">${UI.esc(course.free_seats)}</td>
        <td class="no-wrap">
          <button type="button" class="button small" data-time="${UI.esc(course.course_code)}">${UI.esc(t("Time"))}</button>
          <button type="button" class="button small" data-instructor="${UI.esc(course.course_code)}">${UI.esc(t("Instructor"))}</button>
          <button type="button" class="button small" data-seats="${UI.esc(course.course_code)}">${UI.esc(t("Seats"))}</button>
        </td>
      </tr>`)
    .join("");

  container.innerHTML = `
    <h1>${UI.esc(t("Courses"))}</h1>
    <div class="filters">
      <label>${UI.esc(t("Filter"))} <input id="course-filter" type="search" value="${UI.esc(registrarCourseFilter)}" placeholder="${UI.esc(t("Code, title or instructor"))}"></label>
      <a class="button" href="#/admin">${UI.esc(t("Add or delete courses"))}</a>
      ${Files.exportButton("export-courses")}
    </div>
    <p class="muted" id="row-count"></p>
    <div class="table-wrap card flush"><table>
      <thead><tr><th>${UI.esc(t("Code"))}</th><th>${UI.esc(t("Title"))}</th><th>${UI.esc(t("Day and time"))}</th><th>${UI.esc(t("Instructor"))}</th><th class="number">${UI.esc(t("Seats"))}</th><th class="number">${UI.esc(t("Free"))}</th><th>${UI.esc(t("Change"))}</th></tr></thead>
      <tbody>${rows}</tbody>
    </table></div>`;

  const filter = container.querySelector("#course-filter");
  filter.oninput = () => {
    registrarCourseFilter = filter.value;
    UI.filterRows(container, registrarCourseFilter);
  };
  UI.filterRows(container, registrarCourseFilter);

  Files.connectExport(container, "export-courses", Api.exportCourses);

  const courseOf = (code) => courses.find((course) => course.course_code === code);
  container.querySelectorAll("[data-time]").forEach((button) => {
    button.onclick = () => openTimeDialog(courseOf(button.dataset.time));
  });
  container.querySelectorAll("[data-instructor]").forEach((button) => {
    button.onclick = () => openInstructorDialog(courseOf(button.dataset.instructor), instructors);
  });
  container.querySelectorAll("[data-seats]").forEach((button) => {
    button.onclick = () => openSeatsDialog(courseOf(button.dataset.seats));
  });
}

function openTimeDialog(course) {
  const body = UI.openDialog(t("Change time of {code}", { code: course.course_code }), `
    <p class="muted">${UI.esc(t("Now"))}: ${UI.slot(course)}, ${UI.esc(t("taught by {name}", { name: course.instructor_name === "Not assigned" ? t("Not assigned") : course.instructor_name }))}.</p>
    <div id="dialog-error"></div>
    <div class="field-row">
      <label>${UI.esc(t("Day"))} <select id="new-day">${UI.dayOptions(course.day_of_week)}</select></label>
      <label>${UI.esc(t("Start"))} <input id="new-start" type="time" value="${UI.esc(course.start_time)}"></label>
      <label>${UI.esc(t("End"))} <input id="new-end" type="time" value="${UI.esc(course.end_time)}"></label>
    </div>
    <div class="dialog-actions">
      <button type="button" class="button primary" id="save-time">${UI.esc(t("Save"))}</button>
      <button type="button" class="button" id="cancel-time">${UI.esc(t("Cancel"))}</button>
    </div>`);

  let warningAccepted = false;
  const saveButton = body.querySelector("#save-time");
  const errorBox = body.querySelector("#dialog-error");

  body.querySelectorAll("select, input").forEach((field) => {
    field.oninput = () => {
      warningAccepted = false;
      errorBox.innerHTML = "";
      saveButton.textContent = t("Save");
    };
  });
  body.querySelector("#cancel-time").onclick = UI.closeDialog;

  saveButton.onclick = async () => {
    try {
      const result = await Api.changeCourseTime(
        course.course_code,
        body.querySelector("#new-day").value,
        body.querySelector("#new-start").value,
        body.querySelector("#new-end").value,
        warningAccepted
      );
      if (!result.saved) {
        errorBox.innerHTML = UI.inlineMessage(
          "warning",
          t("Warning: enrolled students would get a time conflict: {list}.", { list: result.studentConflicts.join("; ") })
        );
        warningAccepted = true;
        saveButton.textContent = t("Save anyway");
        return;
      }
      UI.closeDialog();
      if (result.studentConflicts.length > 0) {
        UI.warning(t("{code} moved, but these students now have a conflict: {list}.", { code: course.course_code, list: result.studentConflicts.join("; ") }));
      } else {
        UI.success(t("{code} has a new time.", { code: course.course_code }));
      }
      await App.show();
    } catch (error) {
      errorBox.innerHTML = UI.inlineMessage("error", error.message);
    }
  };
}

function openInstructorDialog(course, instructors) {
  const options = instructors
    .map((instructor) => {
      const selected = instructor.instructor_id === course.instructor_id ? " selected" : "";
      return `<option value="${instructor.instructor_id}"${selected}>${UI.esc(instructor.full_name)} (${UI.esc(instructor.department)})</option>`;
    })
    .join("");
  const body = UI.openDialog(t("Instructor of {code}", { code: course.course_code }), `
    <p class="muted">${UI.esc(course.title)}, ${UI.slot(course)}.</p>
    <div id="dialog-error"></div>
    <label>${UI.esc(t("Instructor"))} <select id="new-instructor">${options}</select></label>
    <div class="dialog-actions">
      <button type="button" class="button primary" id="save-instructor">${UI.esc(t("Save"))}</button>
      <button type="button" class="button" id="cancel-instructor">${UI.esc(t("Cancel"))}</button>
    </div>`);

  body.querySelector("#cancel-instructor").onclick = UI.closeDialog;
  body.querySelector("#save-instructor").onclick = () =>
    runDialogAction(body, async () => {
      await Api.assignInstructor(course.course_code, Number(body.querySelector("#new-instructor").value));
      return t("Instructor of {code} has been saved.", { code: course.course_code });
    });
}

function openSeatsDialog(course) {
  const body = UI.openDialog(t("Seats of {code}", { code: course.course_code }), `
    <p class="muted">${UI.esc(course.title)}: ${UI.esc(t("{count} confirmed students.", { count: course.seats_total - course.free_seats }))}</p>
    <div id="dialog-error"></div>
    <label>${UI.esc(t("Total seats"))} <input id="new-seats" type="number" min="0" step="1" value="${UI.esc(course.seats_total)}"></label>
    <div class="dialog-actions">
      <button type="button" class="button primary" id="save-seats">${UI.esc(t("Save"))}</button>
      <button type="button" class="button" id="cancel-seats">${UI.esc(t("Cancel"))}</button>
    </div>`);

  body.querySelector("#cancel-seats").onclick = UI.closeDialog;
  body.querySelector("#save-seats").onclick = () =>
    runDialogAction(body, async () => {
      await Api.changeCourseSeats(course.course_code, body.querySelector("#new-seats").value);
      return t("Seats of {code} have been saved.", { code: course.course_code });
    });
}

let complaintStatusFilter = "";

async function renderRegistrarComplaints(container) {
  const complaints = await Api.getAllComplaints(complaintStatusFilter);
  const statusOptions = COMPLAINT_STATUSES
    .map((status) => `<option value="${UI.esc(status)}"${status === complaintStatusFilter ? " selected" : ""}>${UI.esc(t(status))}</option>`)
    .join("");
  const rows = complaints
    .map((complaint) => `
      <tr>
        <td class="no-wrap">${UI.when(complaint.created_at)}</td>
        <td>${UI.esc(complaint.full_name)}<br><span class="muted">${UI.esc(complaint.student_id)}</span></td>
        <td>${UI.esc(complaint.subject)}</td>
        <td>${UI.orDash(complaint.course_code)}</td>
        <td>${UI.badge(complaint.status)}</td>
        <td><button type="button" class="button small" data-open="${complaint.complaint_id}">${UI.esc(t("View"))}</button></td>
      </tr>`)
    .join("");

  container.innerHTML = `
    <h1>${UI.esc(t("Complaints"))}</h1>
    <div class="filters">
      <label>${UI.esc(t("Status"))} <select id="status-filter"><option value="">${UI.esc(t("All"))}</option>${statusOptions}</select></label>
    </div>
    ${
      complaints.length === 0
        ? `<p class="muted">${UI.esc(t("There are no complaints."))}</p>`
        : `<div class="table-wrap card flush"><table>
             <thead><tr><th>${UI.esc(t("Sent"))}</th><th>${UI.esc(t("Student"))}</th><th>${UI.esc(t("Subject"))}</th><th>${UI.esc(t("Course"))}</th><th>${UI.esc(t("Status"))}</th><th><span class="visually-hidden">${UI.esc(t("Action"))}</span></th></tr></thead>
             <tbody>${rows}</tbody>
           </table></div>`
    }`;

  container.querySelector("#status-filter").onchange = (event) => {
    complaintStatusFilter = event.target.value;
    App.show();
  };
  container.querySelectorAll("[data-open]").forEach((button) => {
    const complaint = complaints.find((item) => item.complaint_id === Number(button.dataset.open));
    button.onclick = () => openComplaintDialog(complaint);
  });
}

function openComplaintDialog(complaint) {
  const statusOptions = COMPLAINT_STATUSES
    .map((status) => `<option value="${UI.esc(status)}"${status === complaint.status ? " selected" : ""}>${UI.esc(t(status))}</option>`)
    .join("");
  const body = UI.openDialog(complaint.subject, `
    <p class="muted">${UI.esc(complaint.full_name)} (${UI.esc(complaint.student_id)}), ${UI.dateTime(complaint.created_at)}${complaint.course_code ? `, ${UI.esc(complaint.course_code)}` : ""}</p>
    <p class="pre-wrap">${UI.esc(complaint.message)}</p>
    ${complaint.answered_by ? `<p class="muted">${UI.esc(t("Last answered by {name}", { name: complaint.answered_by }))}${complaint.answered_at ? `, ${UI.dateTime(complaint.answered_at)}` : ""}</p>` : ""}
    <div id="dialog-error"></div>
    <label>${UI.esc(t("Reply"))} <textarea id="complaint-reply" rows="4">${UI.esc(complaint.reply)}</textarea></label>
    <label>${UI.esc(t("Status"))} <select id="complaint-status">${statusOptions}</select></label>
    <div class="dialog-actions">
      <button type="button" class="button primary" id="save-complaint">${UI.esc(t("Save"))}</button>
      <button type="button" class="button" id="cancel-complaint">${UI.esc(t("Cancel"))}</button>
    </div>`);

  body.querySelector("#cancel-complaint").onclick = UI.closeDialog;
  body.querySelector("#save-complaint").onclick = () =>
    runDialogAction(body, async () => {
      await Api.answerComplaint(
        complaint.complaint_id,
        body.querySelector("#complaint-reply").value,
        body.querySelector("#complaint-status").value
      );
      return t("The complaint has been updated.");
    });
}

// Reports: the students at risk of the absence limit, and free seats per course.
async function renderReports(container) {
  const [risks, report] = await Promise.all([Api.getAttendanceReport(), Api.getFreeSeatsReport()]);
  const riskRows = risks
    .map((row) => `
      <tr class="${row.attendance.status === "over" ? "row-full" : ""}">
        <td class="no-wrap">${UI.esc(row.student_id)}</td>
        <td>${UI.esc(row.full_name)}</td>
        <td><strong>${UI.esc(row.course_code)}</strong> ${UI.esc(row.title)}</td>
        <td>${UI.attendance(row.attendance)}</td>
        <td class="number">${UI.esc(t("{hours} h", { hours: UI.hours(row.attendance.hours_left) }))}</td>
      </tr>`)
    .join("");
  const seatRows = report
    .map((row) => `
      <tr class="${row.free_seats <= 0 ? "row-full" : ""}">
        <td><strong>${UI.esc(row.course_code)}</strong></td>
        <td>${UI.esc(row.title)}</td>
        <td class="number">${UI.esc(row.seats_total)}</td>
        <td class="number">${UI.esc(row.confirmed)}</td>
        <td class="number"><strong>${UI.esc(row.free_seats)}</strong>${row.free_seats <= 0 ? ` ${UI.esc(t("Full"))}` : ""}</td>
      </tr>`)
    .join("");

  container.innerHTML = `
    <h1>${UI.esc(t("Reports"))}</h1>
    <h2>${UI.esc(t("Students at risk of the absence limit"))}</h2>
    <p class="muted">${UI.esc(t("Students who have used half of the limit or more. The limit is 30% of a course's hours, rounded down."))}</p>
    <div class="page-actions">${Files.exportButton("export-attendance-risk")}</div>
    ${
      risks.length === 0
        ? `<p class="muted">${UI.esc(t("No student is close to the absence limit."))}</p>`
        : `<div class="table-wrap card flush"><table>
             <thead><tr><th>${UI.esc(t("Student ID"))}</th><th>${UI.esc(t("Name"))}</th><th>${UI.esc(t("Course"))}</th><th>${UI.esc(t("Absences"))}</th><th class="number">${UI.esc(t("Hours left"))}</th></tr></thead>
             <tbody>${riskRows}</tbody>
           </table></div>`
    }
    <h2>${UI.esc(t("Free seats per course"))}</h2>
    <p class="muted">${UI.esc(t("Free seats = total seats minus confirmed enrollments, sorted from the smallest."))}</p>
    <div class="page-actions">${Files.exportButton("export-free-seats")}</div>
    <div class="table-wrap card flush"><table>
      <thead><tr><th>${UI.esc(t("Code"))}</th><th>${UI.esc(t("Title"))}</th><th class="number">${UI.esc(t("Total seats"))}</th><th class="number">${UI.esc(t("Confirmed"))}</th><th class="number">${UI.esc(t("Free seats"))}</th></tr></thead>
      <tbody>${seatRows}</tbody>
    </table></div>`;
  Files.connectExport(container, "export-attendance-risk", Api.exportAttendanceRisk);
  Files.connectExport(container, "export-free-seats", Api.exportFreeSeats);
}

async function renderLog(container) {
  const log = await Api.getRegistrarLog();
  const rows = log
    .map((row) => `
      <tr>
        <td class="no-wrap">${UI.when(row.created_at)}</td>
        <td>${UI.esc(row.registrar)}</td>
        <td>${UI.esc(t(row.action))}</td>
        <td>${UI.esc(row.details)}</td>
      </tr>`)
    .join("");

  container.innerHTML = `
    <h1>${UI.esc(t("Activity log"))}</h1>
    ${
      log.length === 0
        ? `<p class="muted">${UI.esc(t("No registrar actions yet. Cancelling an enrollment or changing a course will appear here."))}</p>`
        : `<div class="table-wrap card flush"><table>
             <thead><tr><th>${UI.esc(t("When"))}</th><th>${UI.esc(t("Who"))}</th><th>${UI.esc(t("Action"))}</th><th>${UI.esc(t("Details"))}</th></tr></thead>
             <tbody>${rows}</tbody>
           </table></div>`
    }`;
}

Views.registrar = {
  pages: [
    { path: "home", title: "Home", render: renderRegistrarHome },
    { path: "enrollments", title: "Enrollments", render: renderEnrollments },
    { path: "courses", title: "Courses", render: renderRegistrarCourses },
    { path: "admin", title: "Admin", render: renderAdmin },
    { path: "complaints", title: "Complaints", render: renderRegistrarComplaints },
    { path: "news", title: "News", render: renderNews },
    { path: "transcripts", title: "Transcripts", render: renderRegistrarTranscript },
    { path: "reports", title: "Reports", render: renderReports },
    { path: "rooms", title: "Free rooms", render: renderRooms },
    { path: "log", title: "Activity log", render: renderLog },
    { path: "wsp", title: "WSP import", render: renderWspImport },
    { path: "search", title: "Search", render: renderSearch, hidden: true },
    { path: "medcenter", title: "Med center", render: renderMedDesk }
  ]
};
