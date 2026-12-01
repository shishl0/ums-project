let instructorCourseCode = null;
let attendanceDate = null;

function currentInstructorCourse(courses) {
  const chosen = courses.find((course) => course.course_code === instructorCourseCode);
  const course = chosen || courses[0];
  instructorCourseCode = course.course_code;
  return course;
}

function noCoursesHtml() {
  return `<p class="muted">${UI.esc(t("You are not teaching any courses at the moment."))}</p>`;
}

function studentListHtml(students) {
  if (students.length === 0) return `<p class="muted">${UI.esc(t("No students are enrolled yet."))}</p>`;
  const rows = students
    .map((student) => `
      <tr>
        <td class="no-wrap">${UI.esc(student.student_id)}</td>
        <td>${UI.esc(student.full_name)}${student.attempt > 1 ? ` ${UI.badge("retake", t("Retake {attempt}", { attempt: student.attempt }))}` : ""}</td>
        <td>${UI.badge(student.status)}</td>
        <td>${student.status === "Confirmed" ? UI.attendance(student.attendance) : "&ndash;"}</td>
      </tr>`)
    .join("");
  return `
    <div class="table-wrap">
      <table>
        <thead><tr><th>${UI.esc(t("Student ID"))}</th><th>${UI.esc(t("Name"))}</th><th>${UI.esc(t("Status"))}</th><th>${UI.esc(t("Absences"))}</th></tr></thead>
        <tbody>${rows}</tbody>
      </table>
    </div>`;
}

async function renderInstructorCourses(container, user) {
  const courses = await Api.getInstructorCourses(user.ref_id);
  const cards = courses
    .map((course) => {
      const average = course.average_grade === null ? "&ndash;" : `${UI.esc(UI.points(course.average_grade))} (${UI.esc(course.average_letter)})`;
      return `
        <section class="card">
          <h2>${UI.esc(course.course_code)} ${UI.esc(course.title)}</h2>
          <p class="muted">${UI.slot(course)}${course.room ? ` &middot; ${UI.esc(t("room {room}", { room: course.room }))}` : ""}</p>
          <dl class="summary">
            <div><dt>${UI.esc(t("Students"))}</dt><dd>${course.student_count}</dd></div>
            <div><dt>${UI.esc(t("Average grade"))}</dt><dd>${average}</dd></div>
            <div><dt>${UI.esc(t("Attendance"))}</dt><dd>${UI.orDash(course.attendance_percent, "%")}</dd></div>
            <div><dt>${UI.esc(t("At risk"))}</dt><dd class="${course.at_risk > 0 ? "risk-number" : ""}">${course.at_risk}</dd></div>
          </dl>
          ${studentListHtml(course.students)}
          <div class="actions">${Files.exportButton(`export-roster-${course.course_code}`)}</div>
        </section>`;
    })
    .join("");
  container.innerHTML = `<h1>${UI.esc(t("My courses"))}</h1>${cards || noCoursesHtml()}`;
  courses.forEach((course) => {
    Files.connectExport(container, `export-roster-${course.course_code}`, () => Api.exportRoster(course.course_code));
  });
}

async function renderAttendance(container, user) {
  const courses = await Api.getInstructorCourses(user.ref_id);
  if (courses.length === 0) {
    container.innerHTML = `<h1>${UI.esc(t("Attendance"))}</h1>${noCoursesHtml()}`;
    return;
  }
  const course = currentInstructorCourse(courses);
  const [dates, checkin] = await Promise.all([Api.getClassDates(course.course_code), Api.getCheckin(course.course_code)]);
  if (!dates.includes(attendanceDate)) attendanceDate = dates[0] || null;
  const sheet = attendanceDate ? await Api.getAttendanceSheet(course.course_code, attendanceDate) : [];
  const summaryOf = (enrollmentId) => {
    const student = course.students.find((item) => item.enrollment_id === enrollmentId);
    return student && student.status === "Confirmed" ? UI.attendance(student.attendance) : "&ndash;";
  };

  const dateOptions = dates
    .map((date) => `<option value="${date}"${date === attendanceDate ? " selected" : ""}>${UI.date(date)}</option>`)
    .join("");
  const rows = sheet
    .map((student) => `
      <tr>
        <td class="no-wrap">${UI.esc(student.student_id)}</td>
        <td>${UI.esc(student.full_name)}</td>
        <td class="no-wrap">
          <label class="choice"><input type="radio" name="mark-${student.enrollment_id}" value="present" data-enrollment="${student.enrollment_id}"${student.present === true ? " checked" : ""}> ${UI.esc(t("Present"))}</label>
          <label class="choice"><input type="radio" name="mark-${student.enrollment_id}" value="absent" data-enrollment="${student.enrollment_id}"${student.present === false ? " checked" : ""}> ${UI.esc(t("Absent"))}</label>
        </td>
        <td>${summaryOf(student.enrollment_id)}</td>
      </tr>`)
    .join("");

  let sheetHtml;
  if (dates.length === 0) {
    sheetHtml = `<p class="muted">${UI.esc(t("This course has had no classes yet."))}</p>`;
  } else if (sheet.length === 0) {
    sheetHtml = `<p class="muted">${UI.esc(t("No students are enrolled in this course."))}</p>`;
  } else {
    const unmarked = sheet.filter((student) => student.present === null).length;
    sheetHtml = `
      <div class="page-actions">
        <button type="button" class="button" id="mark-all"${unmarked === 0 ? " disabled" : ""}>${UI.esc(t("Mark the rest present ({count})", { count: unmarked }))}</button>
      </div>
      <div class="table-wrap card flush"><table>
        <thead><tr><th>${UI.esc(t("Student ID"))}</th><th>${UI.esc(t("Name"))}</th><th>${UI.esc(t("Attendance"))}</th><th>${UI.esc(t("Absences"))}</th></tr></thead>
        <tbody>${rows}</tbody>
      </table></div>
      <p class="muted">${UI.esc(t("Each choice is saved at once. A student may miss at most 30% of the course's hours."))}</p>`;
  }

  container.innerHTML = `
    <h1>${UI.esc(t("Attendance"))}</h1>
    <div class="filters">
      <label>${UI.esc(t("Course"))} <select id="course-select">${UI.courseOptions(courses, course.course_code)}</select></label>
      ${dates.length > 0 ? `<label>${UI.esc(t("Class date"))} <select id="date-select">${dateOptions}</select></label>` : ""}
    </div>
    <section class="card checkin-panel" id="checkin-panel"></section>
    ${sheetHtml}`;

  drawCheckinPanel(container.querySelector("#checkin-panel"), course, checkin);
  container.querySelector("#course-select").onchange = (event) => {
    instructorCourseCode = event.target.value;
    App.show();
  };
  const dateSelect = container.querySelector("#date-select");
  if (dateSelect) {
    dateSelect.onchange = (event) => {
      attendanceDate = event.target.value;
      App.show();
    };
  }
  const markAll = container.querySelector("#mark-all");
  if (markAll) {
    markAll.onclick = UI.safely(async () => {
      for (const student of sheet.filter((item) => item.present === null)) {
        await Api.setAttendance(student.enrollment_id, attendanceDate, true);
      }
      UI.success(t("Attendance saved."));
      await App.show();
    });
  }
  container.querySelectorAll("input[type=radio]").forEach((radio) => {
    radio.onchange = async () => {
      try {
        await Api.setAttendance(Number(radio.dataset.enrollment), attendanceDate, radio.value === "present");
        UI.success(t("Attendance saved."));
        await App.show();
      } catch (error) {
        UI.error(error.message);
        await App.show();
      }
    };
  });
}

async function renderInstructorGrades(container, user) {
  const courses = await Api.getInstructorCourses(user.ref_id);
  if (courses.length === 0) {
    container.innerHTML = `<h1>${UI.esc(t("Grades"))}</h1>${noCoursesHtml()}`;
    return;
  }
  const course = currentInstructorCourse(courses);
  // One row per student: the two attestations and the final exam are typed in, and
  // the total and the letter follow at once (Grading, ui.js). The server checks
  // again when the row is saved.
  const field = (student, name, label) => `
    <input class="grade-input" type="text" inputmode="decimal" autocomplete="off" form="grade-${student.enrollment_id}"
      name="${name}" value="${student[name] === null ? "" : UI.esc(UI.points(student[name]))}"
      aria-label="${UI.esc(`${t(label)}: ${student.full_name}`)}">`;
  const rows = course.students
    .map((student) => `
      <tr data-key="${student.enrollment_id}" data-over="${student.attendance.status === "over" ? "1" : ""}">
        <td class="no-wrap">${UI.esc(student.student_id)}</td>
        <td>${UI.esc(student.full_name)}</td>
        <td class="grade-cell">${field(student, "attestation1", "1st attestation")}</td>
        <td class="grade-cell">${field(student, "attestation2", "2nd attestation")}</td>
        <td class="grade-cell">${field(student, "final_exam", "Final exam")}</td>
        <td class="number grade-total">${UI.points(student.score)}</td>
        <td class="grade-letter">${Grading.cell(student.letter, student.grade_note, student.warning, student.needed)}</td>
        <td class="action-column"><form id="grade-${student.enrollment_id}" class="grade-form" novalidate>
          <button type="submit" class="button small">${UI.esc(t("Save"))}</button></form></td>
      </tr>`)
    .join("");

  container.innerHTML = `
    <h1>${UI.esc(t("Grades"))}</h1>
    <div class="filters">
      <label>${UI.esc(t("Course"))} <select id="course-select">${UI.courseOptions(courses, course.course_code)}</select></label>
      ${Files.exportButton("export-roster")}
    </div>
    ${Grading.scaleHtml()}
    ${
      course.students.length === 0
        ? `<p class="muted">${UI.esc(t("No students are enrolled in this course."))}</p>`
        : `<div class="table-wrap card flush"><table class="grades-table">
             <thead><tr><th>${UI.esc(t("Student ID"))}</th><th>${UI.esc(t("Name"))}</th>
               ${Grading.headersHtml("grade-cell")}
               <th class="number">${UI.esc(t("Total"))}</th><th class="grade-letter">${UI.esc(t("Letter"))}</th><th></th></tr></thead>
             <tbody>${rows}</tbody>
           </table></div>
           <p class="muted">${UI.esc(t("Average grade"))}: ${course.average_grade === null ? "&ndash;" : `${UI.esc(UI.points(course.average_grade))} (${UI.esc(course.average_letter)})`}</p>
           <button type="button" class="button" id="publish-grades">${UI.esc(t("Publish final grades"))}</button>`
    }`;

  container.querySelector("#course-select").onchange = (event) => {
    instructorCourseCode = event.target.value;
    App.show();
  };
  Files.connectExport(container, "export-roster", () => Api.exportRoster(course.course_code));
  const publishButton = container.querySelector("#publish-grades");
  if (publishButton) publishButton.onclick = () => openPublishDialog(course);
  container.querySelectorAll(".grades-table tbody tr").forEach((row) => {
    const inputs = row.querySelectorAll(".grade-input");
    const preview = () => {
      const [first, second, final] = [...inputs].map((input) => input.value);
      // A part out of its range is outlined in red; the server would refuse it.
      inputs.forEach((input, index) => input.classList.toggle("invalid", !Grading.fits(Grading.number(input.value), index === 2 ? 40 : 30)));
      const result = Grading.result(first, second, final, row.dataset.over === "1");
      inputs[2].disabled = result.note === "not_admitted";
      row.querySelector(".grade-total").innerHTML = UI.points(result.total);
      row.querySelector(".grade-letter").innerHTML = Grading.cell(result.letter, result.note, result.warning, result.needed);
    };
    inputs.forEach((input) => input.addEventListener("input", preview));
    inputs[2].disabled = Grading.result(inputs[0].value, inputs[1].value, "", false).note === "not_admitted";
  });
  container.querySelectorAll(".grade-form").forEach((form) => {
    form.onsubmit = UI.safely(async (event) => {
      event.preventDefault();
      const parts = {};
      for (const input of container.querySelectorAll(`[form="${form.id}"]`)) parts[input.name] = input.disabled ? "" : input.value;
      const result = await Api.setGrade(Number(form.id.replace("grade-", "")), parts);
      UI.success(
        result.letter
          ? t("Grade saved: {score} ({letter}).", { score: UI.points(result.score), letter: result.letter })
          : t("Grade saved: {score} points so far.", { score: UI.points(result.score) })
      );
      await App.show();
    });
  });
}

function openPublishDialog(course) {
  const body = UI.openDialog(t("Publish final grades of {code}", { code: course.course_code }), `
    <p>${UI.esc(t("Students with a final result finish the course: the letter is fixed and the course moves to the transcript. A D or better counts as a passed prerequisite; with an F the student can take the course again. Students without the final stay enrolled."))}</p>
    <div id="dialog-error"></div>
    <div class="dialog-actions">
      <button type="button" class="button primary" id="confirm-publish">${UI.esc(t("Publish"))}</button>
      <button type="button" class="button" id="cancel-publish">${UI.esc(t("Cancel"))}</button>
    </div>`);
  body.querySelector("#cancel-publish").onclick = UI.closeDialog;
  body.querySelector("#confirm-publish").onclick = () =>
    runDialogAction(body, async () => {
      const result = await Api.publishGrades(course.course_code);
      return t("Published {published} final grades. {without} students have no final result yet.", {
        published: result.published,
        without: result.without_result
      });
    });
}

Views.instructor = {
  pages: [
    { path: "home", title: "Home", render: renderInstructorHome },
    { path: "my-courses", title: "My courses", render: renderInstructorCourses },
    { path: "attendance", title: "Attendance", render: renderAttendance },
    { path: "grades", title: "Grades", render: renderInstructorGrades },
    { path: "rooms", title: "Free rooms", render: renderRooms },
    { path: "news", title: "News", render: renderNews },
    { path: "search", title: "Search", render: renderSearch, hidden: true }
  ]
};
