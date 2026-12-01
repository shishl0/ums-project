// The admin panel of the registrar's office: students, instructors, courses,
// accounts and the translations of names. The server checks every rule; a record
// with history cannot be deleted, and the message says why.

let adminTab = "students";
let adminFilter = "";
// The import form keeps its text and its last result while the page is drawn again.
let adminImport = { kind: null, text: "", result: null };

const ADMIN_TABS = [
  { id: "students", title: "Students" },
  { id: "instructors", title: "Instructors" },
  { id: "courses", title: "Courses" },
  { id: "accounts", title: "Accounts" },
  { id: "translations", title: "Translations" }
];

function yesNo(value) {
  return UI.esc(value ? t("Yes") : t("No"));
}

function adminTable(headers, rowsHtml, tableClass) {
  return `
    <div class="table-wrap card flush"><table${tableClass ? ` class="${tableClass}"` : ""}>
      <thead><tr>${headers.map((header) => `<th>${header}</th>`).join("")}</tr></thead>
      <tbody>${rowsHtml}</tbody>
    </table></div>`;
}

// adminList holds the table that the filter works on, with the count of shown rows.
function adminList(tableHtml) {
  return `<div id="admin-list"><p class="muted" id="row-count"></p>${tableHtml}</div>`;
}

async function renderAdmin(container, user) {
  const tabs = ADMIN_TABS
    .map((tab) => `<button type="button" class="tab" data-tab="${tab.id}" aria-pressed="${tab.id === adminTab}">${UI.esc(t(tab.title))}</button>`)
    .join("");

  let content;
  let connect;
  if (adminTab === "students") [content, connect] = await adminStudentsTab();
  else if (adminTab === "instructors") [content, connect] = await adminInstructorsTab();
  else if (adminTab === "courses") [content, connect] = await adminCoursesTab();
  else if (adminTab === "translations") [content, connect] = await adminTranslationsTab();
  else [content, connect] = await adminAccountsTab(user);

  container.innerHTML = `
    <h1>${UI.esc(t("Admin panel"))}</h1>
    <div class="tabs" role="group" aria-label="${UI.esc(t("Sections"))}">${tabs}</div>
    ${content}`;

  container.querySelectorAll("[data-tab]").forEach((button) => {
    button.onclick = () => {
      adminTab = button.dataset.tab;
      adminFilter = "";
      adminImport = { kind: null, text: "", result: null };
      App.show();
    };
  });
  const filter = container.querySelector("#admin-filter");
  if (filter) {
    const list = container.querySelector("#admin-list") || container; // not the rows of an import result
    filter.oninput = () => {
      adminFilter = filter.value;
      UI.filterRows(list, adminFilter);
    };
    UI.filterRows(list, adminFilter);
  }
  connect(container);
}

function adminToolbar(addLabel, note, importKind) {
  return `
    <div class="filters">
      <label>${UI.esc(t("Filter"))} <input id="admin-filter" type="search" value="${UI.esc(adminFilter)}"></label>
      <button type="button" class="button primary" id="admin-add">${UI.esc(t(addLabel))}</button>
      ${importKind ? `<button type="button" class="button" id="admin-import" aria-expanded="${adminImport.kind === importKind}">${UI.esc(t("Import from a file"))}</button>` : ""}
    </div>
    ${note ? `<p class="muted">${UI.esc(note)}</p>` : ""}`;
}

function confirmDelete(title, text, action) {
  const body = UI.openDialog(title, `
    <p>${UI.esc(text)}</p>
    <div id="dialog-error"></div>
    <div class="dialog-actions">
      <button type="button" class="button danger" id="confirm-delete">${UI.esc(t("Delete"))}</button>
      <button type="button" class="button" id="keep-record">${UI.esc(t("Keep"))}</button>
    </div>`);
  body.querySelector("#keep-record").onclick = UI.closeDialog;
  body.querySelector("#confirm-delete").onclick = () => runDialogAction(body, action);
}

function dialogActions(saveLabel) {
  return `
    <div class="dialog-actions">
      <button type="button" class="button primary" id="save-form">${UI.esc(t(saveLabel))}</button>
      <button type="button" class="button" id="cancel-form">${UI.esc(t("Cancel"))}</button>
    </div>`;
}

function fieldValue(body, id) {
  return body.querySelector(`#${id}`).value;
}

// ---------- Students ----------

async function adminStudentsTab() {
  const students = await Api.admin.students();
  const rows = students
    .map((student) => `
      <tr>
        <td class="no-wrap">${UI.esc(student.student_id)}</td>
        <td>${UI.esc(student.full_name)}</td>
        <td>${UI.esc(student.email)}</td>
        <td class="number">${student.admission_year}</td>
        <td>${yesNo(student.has_account)}</td>
        <td class="number">${student.enrollments}</td>
        <td class="no-wrap">
          <button type="button" class="button small" data-edit="${UI.esc(student.student_id)}">${UI.esc(t("Edit"))}</button>
          <button type="button" class="button small danger" data-delete="${UI.esc(student.student_id)}">${UI.esc(t("Delete"))}</button>
        </td>
      </tr>`)
    .join("");
  const content =
    adminToolbar("Add student", "", "students") +
    importCardHtml("students") +
    adminList(adminTable(
      [t("Student ID"), t("Name"), t("E-mail"), t("Year"), t("Account"), t("Enrollments"), `<span class="visually-hidden">${UI.esc(t("Action"))}</span>`].map((text) => (text.startsWith("<") ? text : UI.esc(text))),
      rows
    ));

  const connect = (container) => {
    connectImport(container, "students");
    const find = (id) => students.find((student) => student.student_id === id);
    container.querySelector("#admin-add").onclick = () => openStudentDialog(null);
    container.querySelectorAll("[data-edit]").forEach((button) => {
      button.onclick = () => openStudentDialog(find(button.dataset.edit));
    });
    container.querySelectorAll("[data-delete]").forEach((button) => {
      const student = find(button.dataset.delete);
      button.onclick = () =>
        confirmDelete(t("Delete student?"), `${student.student_id} ${student.full_name}`, async () => {
          await Api.admin.deleteStudent(student.student_id);
          return t("The student has been deleted.");
        });
    });
  };
  return [content, connect];
}

function openStudentDialog(student) {
  const body = UI.openDialog(student ? t("Edit student") : t("Add student"), `
    <div id="dialog-error"></div>
    ${student
      ? `<p class="muted">${UI.esc(student.student_id)}</p>`
      : `<label>${UI.esc(t("Student ID"))} <input id="form-id" placeholder="26B000201" maxlength="9"></label>`}
    <label>${UI.esc(t("Full name"))} <input id="form-name" maxlength="100" value="${UI.esc(student ? student.full_name : "")}"></label>
    <label>${UI.esc(t("E-mail"))} <input id="form-email" type="email" maxlength="100" value="${UI.esc(student ? student.email : "")}"></label>
    ${student ? "" : `<label>${UI.esc(t("Password (at least 8 characters)"))} <input id="form-password" type="password" autocomplete="new-password"></label>`}
    ${dialogActions(student ? "Save" : "Add")}`);
  body.querySelector("#cancel-form").onclick = UI.closeDialog;
  body.querySelector("#save-form").onclick = () =>
    runDialogAction(body, async () => {
      const form = { full_name: fieldValue(body, "form-name"), email: fieldValue(body, "form-email") };
      if (student) {
        await Api.admin.editStudent(student.student_id, form);
        return t("The student has been saved.");
      }
      await Api.admin.addStudent({ ...form, student_id: fieldValue(body, "form-id"), password: fieldValue(body, "form-password") });
      return t("The student has been added. The login is the student ID.");
    });
}

// ---------- Instructors ----------

async function adminInstructorsTab() {
  const instructors = await Api.admin.instructors();
  const rows = instructors
    .map((instructor) => `
      <tr>
        <td>${UI.esc(instructor.full_name)}</td>
        <td>${UI.esc(instructor.email)}</td>
        <td>${UI.esc(instructor.department)}</td>
        <td class="number">${instructor.courses}</td>
        <td>${yesNo(instructor.has_account)}</td>
        <td class="no-wrap">
          <button type="button" class="button small" data-edit="${instructor.instructor_id}">${UI.esc(t("Edit"))}</button>
          <button type="button" class="button small danger" data-delete="${instructor.instructor_id}">${UI.esc(t("Delete"))}</button>
        </td>
      </tr>`)
    .join("");
  const content =
    adminToolbar("Add instructor", t("The login of an instructor is the e-mail."), "instructors") +
    importCardHtml("instructors") +
    adminList(adminTable(
      [UI.esc(t("Name")), UI.esc(t("E-mail")), UI.esc(t("Department")), UI.esc(t("Courses")), UI.esc(t("Account")), `<span class="visually-hidden">${UI.esc(t("Action"))}</span>`],
      rows
    ));
  const connect = (container) => {
    connectImport(container, "instructors");
    const find = (id) => instructors.find((instructor) => instructor.instructor_id === Number(id));
    container.querySelector("#admin-add").onclick = () => openInstructorFormDialog(null);
    container.querySelectorAll("[data-edit]").forEach((button) => {
      button.onclick = () => openInstructorFormDialog(find(button.dataset.edit));
    });
    container.querySelectorAll("[data-delete]").forEach((button) => {
      const instructor = find(button.dataset.delete);
      button.onclick = () =>
        confirmDelete(t("Delete instructor?"), instructor.full_name, async () => {
          await Api.admin.deleteInstructor(instructor.instructor_id);
          return t("The instructor has been deleted.");
        });
    });
  };
  return [content, connect];
}

function openInstructorFormDialog(instructor) {
  const body = UI.openDialog(instructor ? t("Edit instructor") : t("Add instructor"), `
    <div id="dialog-error"></div>
    <label>${UI.esc(t("Full name"))} <input id="form-name" maxlength="100" value="${UI.esc(instructor ? instructor.full_name : "")}"></label>
    <label>${UI.esc(t("E-mail"))} <input id="form-email" type="email" maxlength="100" value="${UI.esc(instructor ? instructor.email : "")}"></label>
    <label>${UI.esc(t("Department"))} <input id="form-department" maxlength="60" value="${UI.esc(instructor ? instructor.department : "")}"></label>
    ${instructor ? "" : `<label>${UI.esc(t("Password (at least 8 characters)"))} <input id="form-password" type="password" autocomplete="new-password"></label>`}
    ${dialogActions(instructor ? "Save" : "Add")}`);
  body.querySelector("#cancel-form").onclick = UI.closeDialog;
  body.querySelector("#save-form").onclick = () =>
    runDialogAction(body, async () => {
      const form = {
        full_name: fieldValue(body, "form-name"),
        email: fieldValue(body, "form-email"),
        department: fieldValue(body, "form-department")
      };
      if (instructor) {
        await Api.admin.editInstructor(instructor.instructor_id, form);
        return t("The instructor has been saved.");
      }
      await Api.admin.addInstructor({ ...form, password: fieldValue(body, "form-password") });
      return t("The instructor has been added.");
    });
}

// ---------- Import from a file ----------

// The columns each file needs. The server checks them too and names any that is missing.
const IMPORT_COLUMNS = {
  students: ["student_id", "full_name", "email", "password"],
  instructors: ["full_name", "email", "department", "password"]
};

// importCardHtml is the import form, like the WSP import: choose a file or paste
// its text, Check shows what would happen to every row, Import saves.
function importCardHtml(kind) {
  if (adminImport.kind !== kind) return "";
  const title = kind === "students" ? t("Import students from a file") : t("Import instructors from a file");
  const columns = IMPORT_COLUMNS[kind].join(", ");
  return `
    <section class="card import-card" aria-labelledby="import-title">
      <h2 id="import-title">${UI.esc(title)}</h2>
      <p class="muted">${UI.esc(t("The first line names the columns: {columns}. The separator can be ; or , and the order of the columns does not matter. At most {limit} rows.", { columns, limit: 500 }))}</p>
      <p class="muted">${UI.esc(t("Check shows what would happen to every row and saves nothing. Import creates the people and their accounts."))}</p>
      <label>${UI.esc(t("CSV file"))} <input id="import-file" type="file" accept=".csv,.txt,text/csv,text/plain"></label>
      <label>${UI.esc(t("Or paste the text of the file"))}
        <textarea id="import-text" class="wsp-text" rows="6" placeholder="${UI.esc(IMPORT_COLUMNS[kind].join(";"))}">${UI.esc(adminImport.text)}</textarea>
      </label>
      <div class="dialog-actions">
        <button type="button" class="button primary" id="import-check">${UI.esc(t("Check"))}</button>
        <button type="button" class="button" id="import-run">${UI.esc(t("Import"))}</button>
        <button type="button" class="button" id="import-sample">${UI.esc(t("Download a sample"))}</button>
        <button type="button" class="button" id="import-close">${UI.esc(t("Close"))}</button>
      </div>
      <div id="import-result">${adminImport.result ? importResultHtml(adminImport.result, kind) : ""}</div>
    </section>`;
}

function importResultHtml(result, kind) {
  const rows = result.results
    .map((row) => `
      <tr>
        <td class="number">${row.row}</td>
        <td>${UI.badge(row.action)}</td>
        <td class="no-wrap">${UI.orDash(row.key)}</td>
        <td>${UI.orDash(row.name)}</td>
        <td>${UI.esc(row.note)}</td>
      </tr>`)
    .join("");
  return `
    <h3>${UI.esc(result.dry_run ? t("Check result: nothing was saved") : t("Import result"))}</h3>
    <p class="muted">${UI.esc(t("{created} new, {skipped} skipped", result))}.</p>
    <div class="table-wrap card flush import-results"><table>
      <thead><tr><th class="number">${UI.esc(t("Row"))}</th><th>${UI.esc(t("Result"))}</th><th>${UI.esc(kind === "students" ? t("Student ID") : t("E-mail"))}</th><th>${UI.esc(t("Name"))}</th><th>${UI.esc(t("Note"))}</th></tr></thead>
      <tbody>${rows}</tbody>
    </table></div>`;
}

function connectImport(container, kind) {
  container.querySelector("#admin-import").onclick = () => {
    adminImport = { kind: adminImport.kind === kind ? null : kind, text: "", result: null };
    App.show();
  };
  const card = container.querySelector(".import-card");
  if (!card) return;
  const textBox = card.querySelector("#import-text");
  const buttons = [...card.querySelectorAll(".dialog-actions button")];
  // busy keeps the buttons off while the server works, so Import cannot run twice.
  const busy = (action) =>
    UI.safely(async () => {
      buttons.forEach((button) => { button.disabled = true; });
      try {
        await action();
      } finally {
        buttons.forEach((button) => { button.disabled = false; });
      }
    });
  const send = async (dryRun) => {
    adminImport.text = textBox.value;
    adminImport.result = await Api.admin.importPeople(kind, adminImport.text, dryRun);
    if (dryRun) {
      card.querySelector("#import-result").innerHTML = importResultHtml(adminImport.result, kind);
      return;
    }
    await App.show(); // the table shows the new people, the form keeps the result
    UI.success(t("The import is finished."));
  };

  card.querySelector("#import-file").onchange = UI.safely(async (event) => {
    const file = event.target.files[0];
    if (!file) return;
    textBox.value = await Files.readText(file);
    adminImport.text = textBox.value;
  });
  card.querySelector("#import-check").onclick = busy(() => send(true));
  card.querySelector("#import-run").onclick = busy(() => send(false));
  card.querySelector("#import-sample").onclick = busy(() => Api.admin.importSample(kind));
  card.querySelector("#import-close").onclick = () => {
    adminImport = { kind: null, text: "", result: null };
    App.show();
  };
}

// ---------- Courses ----------

async function adminCoursesTab() {
  const [courses, instructors] = await Promise.all([Api.getCourses(), Api.getInstructors()]);
  const rows = courses
    .map((course) => `
      <tr>
        <td><strong>${UI.esc(course.course_code)}</strong></td>
        <td>${UI.esc(course.title)}</td>
        <td class="number">${course.credits}</td>
        <td>${UI.slot(course)}</td>
        <td>${UI.orDash(course.room)}</td>
        <td>${UI.instructor(course.instructor_name)}</td>
        <td>${UI.prerequisiteList(course)}</td>
        <td class="no-wrap">
          <button type="button" class="button small" data-edit="${UI.esc(course.course_code)}">${UI.esc(t("Edit"))}</button>
          <button type="button" class="button small danger" data-delete="${UI.esc(course.course_code)}">${UI.esc(t("Delete"))}</button>
        </td>
      </tr>`)
    .join("");
  const content =
    adminToolbar("Add course", t("Time, instructor and seats of a course are changed on the Courses page, where their rules are checked.")) +
    adminList(adminTable(
      [t("Code"), t("Title"), t("Credits"), t("Day and time"), t("Room"), t("Instructor"), t("Prerequisites")].map(UI.esc).concat(`<span class="visually-hidden">${UI.esc(t("Action"))}</span>`),
      rows
    ));
  const connect = (container) => {
    const find = (code) => courses.find((course) => course.course_code === code);
    container.querySelector("#admin-add").onclick = () => openCourseFormDialog(null, instructors);
    container.querySelectorAll("[data-edit]").forEach((button) => {
      button.onclick = () => openCourseFormDialog(find(button.dataset.edit), instructors);
    });
    container.querySelectorAll("[data-delete]").forEach((button) => {
      const course = find(button.dataset.delete);
      button.onclick = () =>
        confirmDelete(t("Delete course?"), `${course.course_code} ${course.title}`, async () => {
          await Api.admin.deleteCourse(course.course_code);
          return t("The course has been deleted.");
        });
    });
  };
  return [content, connect];
}

function openCourseFormDialog(course, instructors) {
  const prerequisites = course ? course.prerequisites.map((required) => required.course_code).join(", ") : "";
  const instructorOptions = instructors
    .map((instructor) => `<option value="${instructor.instructor_id}">${UI.esc(instructor.full_name)} (${UI.esc(instructor.department)})</option>`)
    .join("");
  const body = UI.openDialog(course ? t("Edit course {code}", { code: course.course_code }) : t("Add course"), `
    <div id="dialog-error"></div>
    ${course ? "" : `<label>${UI.esc(t("Code"))} <input id="form-code" placeholder="CS301" maxlength="8"></label>`}
    <label>${UI.esc(t("Title"))} <input id="form-title" maxlength="100" value="${UI.esc(course ? course.title : "")}"></label>
    <div class="field-row">
      <label>${UI.esc(t("Credits"))} <input id="form-credits" type="number" min="1" max="10" step="1" value="${UI.esc(course ? course.credits : 3)}"></label>
      <label>${UI.esc(t("Room"))} <input id="form-room" maxlength="60" value="${UI.esc(course ? course.room : "")}"></label>
      ${course ? "" : `<label>${UI.esc(t("Seats"))} <input id="form-seats" type="number" min="0" step="1" value="30"></label>`}
    </div>
    ${course
      ? ""
      : `<div class="field-row">
           <label>${UI.esc(t("Day"))} <select id="form-day">${UI.dayOptions("Mon")}</select></label>
           <label>${UI.esc(t("Start"))} <input id="form-start" type="time" value="09:00"></label>
           <label>${UI.esc(t("End"))} <input id="form-end" type="time" value="10:30"></label>
         </div>
         <label>${UI.esc(t("Instructor"))} <select id="form-instructor"><option value="">${UI.esc(t("Not assigned"))}</option>${instructorOptions}</select></label>`}
    <label>${UI.esc(t("Prerequisites (course codes separated by commas)"))} <input id="form-prerequisites" value="${UI.esc(prerequisites)}" placeholder="CS101, CS110"></label>
    ${dialogActions(course ? "Save" : "Add")}`);
  body.querySelector("#cancel-form").onclick = UI.closeDialog;
  body.querySelector("#save-form").onclick = () =>
    runDialogAction(body, async () => {
      const form = {
        title: fieldValue(body, "form-title"),
        credits: fieldValue(body, "form-credits"),
        room: fieldValue(body, "form-room"),
        prerequisites: fieldValue(body, "form-prerequisites").split(",").map((code) => code.trim()).filter(Boolean)
      };
      if (course) {
        await Api.admin.editCourse(course.course_code, form);
        return t("The course has been saved.");
      }
      const instructor = fieldValue(body, "form-instructor");
      await Api.admin.addCourse({
        ...form,
        course_code: fieldValue(body, "form-code"),
        seats_total: fieldValue(body, "form-seats"),
        day_of_week: fieldValue(body, "form-day"),
        start_time: fieldValue(body, "form-start"),
        end_time: fieldValue(body, "form-end"),
        instructor_id: instructor ? Number(instructor) : null
      });
      return t("The course has been added.");
    });
}

// ---------- Accounts ----------

async function adminAccountsTab(user) {
  const accounts = await Api.admin.accounts();
  const rows = accounts
    .map((account) => `
      <tr>
        <td class="login-cell">${UI.esc(account.login)}</td>
        <td>${UI.esc(t(ROLE_LABELS[account.role]))}</td>
        <td>${UI.esc(account.name)}</td>
        <td>${yesNo(account.is_demo)}</td>
        <td class="no-wrap">
          <button type="button" class="button small" data-password="${UI.esc(account.login)}">${UI.esc(t("New password"))}</button>
          ${account.login === user.login ? "" : `<button type="button" class="button small danger" data-delete="${UI.esc(account.login)}">${UI.esc(t("Delete"))}</button>`}
        </td>
      </tr>`)
    .join("");
  const content = `
    <div class="filters">
      <label>${UI.esc(t("Filter"))} <input id="admin-filter" type="search" value="${UI.esc(adminFilter)}"></label>
    </div>
    <p class="muted">${UI.esc(t("A new password takes the account off the demo list and signs it out everywhere."))}</p>
    ${adminList(adminTable([t("Login"), t("Role"), t("Name"), t("Demo")].map(UI.esc).concat(`<span class="visually-hidden">${UI.esc(t("Action"))}</span>`), rows))}`;
  const connect = (container) => {
    container.querySelectorAll("[data-password]").forEach((button) => {
      button.onclick = () => openPasswordDialog(button.dataset.password);
    });
    container.querySelectorAll("[data-delete]").forEach((button) => {
      const login = button.dataset.delete;
      button.onclick = () =>
        confirmDelete(t("Delete account?"), t("{login} will not be able to log in. The person's records stay.", { login }), async () => {
          await Api.admin.deleteAccount(login);
          return t("The account has been deleted.");
        });
    });
  };
  return [content, connect];
}

function openPasswordDialog(login) {
  const body = UI.openDialog(t("New password for {login}", { login }), `
    <div id="dialog-error"></div>
    <label>${UI.esc(t("Password (at least 8 characters)"))} <input id="form-password" type="password" autocomplete="new-password"></label>
    ${dialogActions("Save")}`);
  body.querySelector("#cancel-form").onclick = UI.closeDialog;
  body.querySelector("#save-form").onclick = () =>
    runDialogAction(body, async () => {
      await Api.admin.setPassword(login, fieldValue(body, "form-password"));
      return t("The password has been changed.");
    });
}

// ---------- Translations ----------

// Names in the data follow the language of the page: a course title, a person, a
// department, a room. The server keeps them in its translation table; this tab
// shows every name the data uses and lets the office fill in what is missing.
const NAME_LANGUAGES = [
  { id: "en", title: "English" },
  { id: "ru", title: "Russian" },
  { id: "kk", title: "Kazakh" }
];
let adminMissingOnly = false;

async function adminTranslationsTab() {
  const answer = await Api.admin.translations();
  const items = adminMissingOnly ? answer.items.filter((item) => item.missing) : answer.items;
  // A language without its own text shows, greyed, what the pages show instead:
  // the name as it is, or a room translated by its building.
  const textCell = (item, language) => item[language.id]
    ? `<td lang="${language.id}">${UI.esc(item[language.id])}</td>`
    : `<td class="muted" lang="${language.id}">${UI.esc(item.shown[language.id])}</td>`;
  const rows = items
    .map((item) => `
      <tr>
        <td${item.lang ? ` lang="${item.lang}"` : ""}>${UI.esc(item.source)}${item.missing ? `<br>${UI.badge("att-warning", t("Missing"))}` : ""}</td>
        <td>${UI.esc(item.kinds.map((kind) => t(kind)).join(", "))}</td>
        ${NAME_LANGUAGES.map((language) => textCell(item, language)).join("")}
        <td class="no-wrap"><button type="button" class="button small" data-translate="${answer.items.indexOf(item)}">${UI.esc(t("Edit"))}</button></td>
      </tr>`)
    .join("");
  const content = `
    <div class="filters">
      <label>${UI.esc(t("Filter"))} <input id="admin-filter" type="search" value="${UI.esc(adminFilter)}"></label>
      <label class="choice-line"><input type="checkbox" id="missing-only"${adminMissingOnly ? " checked" : ""}> ${UI.esc(t("Only missing"))}</label>
    </div>
    <p class="muted">${UI.esc(t("Names of courses, people, departments and rooms in the three languages of the site. Missing translations: {count}.", { count: answer.missing }))}</p>
    ${adminList(adminTable(
      [t("Name"), t("Used in"), ...NAME_LANGUAGES.map((language) => t(language.title))].map(UI.esc)
        .concat(`<span class="visually-hidden">${UI.esc(t("Action"))}</span>`),
      rows,
      "translations-table"
    ))}`;
  const connect = (container) => {
    container.querySelector("#missing-only").onchange = (event) => {
      adminMissingOnly = event.target.checked;
      App.show();
    };
    container.querySelectorAll("[data-translate]").forEach((button) => {
      button.onclick = () => openTranslationDialog(answer.items[Number(button.dataset.translate)]);
    });
  };
  return [content, connect];
}

function openTranslationDialog(item) {
  const long = item.source.length > 80;
  const fields = NAME_LANGUAGES
    .map((language) => {
      const attributes = `id="form-${language.id}" lang="${language.id}" maxlength="1000" placeholder="${UI.esc(item.shown[language.id])}"`;
      const field = long
        ? `<textarea ${attributes} rows="3">${UI.esc(item[language.id])}</textarea>`
        : `<input ${attributes} value="${UI.esc(item[language.id])}">`;
      return `<label>${UI.esc(t(language.title))} ${field}</label>`;
    })
    .join("");
  const body = UI.openDialog(t("Translations of a name"), `
    <div id="dialog-error"></div>
    <p><strong>${UI.esc(item.source)}</strong><br><span class="muted">${UI.esc(item.kinds.map((kind) => t(kind)).join(", "))}</span></p>
    ${fields}
    <p class="muted">${UI.esc(t("An empty field shows the name as it is. A name that is the same in a language, like Физика in Kazakh, is written there too."))}</p>
    ${dialogActions("Save")}`);
  body.querySelector("#cancel-form").onclick = UI.closeDialog;
  body.querySelector("#save-form").onclick = () =>
    runDialogAction(body, async () => {
      await Api.admin.saveTranslation({
        source: item.source,
        en: fieldValue(body, "form-en"),
        ru: fieldValue(body, "form-ru"),
        kk: fieldValue(body, "form-kk")
      });
      return t("The translations have been saved.");
    });
}
