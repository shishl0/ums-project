// One search for courses, instructors and news, and for students too in the
// registrar's office. The search box in the top bar opens this page.

function searchGroupHtml(title, items, tableHtml) {
  return `
    <h2>${UI.esc(t(title))} <span class="muted">(${items.length})</span></h2>
    ${items.length === 0 ? `<p class="muted">${UI.esc(t("Nothing found."))}</p>` : tableHtml}`;
}

async function renderSearch(container, user) {
  const query = App.query().get("q") || "";
  let result = null;
  let errorHtml = "";
  if (query.trim()) {
    try {
      result = await Api.search(query);
    } catch (error) {
      errorHtml = UI.inlineMessage("error", error.message);
    }
  }

  let resultsHtml = `<p class="muted">${UI.esc(t("Type at least 2 characters: a course code, a title, a name or a word from the news."))}</p>`;
  if (result) {
    const courses = searchGroupHtml("Courses", result.courses, `
      <div class="table-wrap card flush"><table>
        <thead><tr><th>${UI.esc(t("Code"))}</th><th>${UI.esc(t("Title"))}</th><th>${UI.esc(t("Instructor"))}</th><th>${UI.esc(t("Day and time"))}</th><th class="number">${UI.esc(t("Free seats"))}</th></tr></thead>
        <tbody>${result.courses
          .map((course) => `
            <tr>
              <td>${user.role === "student"
                ? `<button type="button" class="link-button" data-course="${UI.esc(course.course_code)}">${UI.esc(course.course_code)}</button>`
                : `<strong>${UI.esc(course.course_code)}</strong>`}</td>
              <td>${UI.esc(course.title)}</td>
              <td>${UI.esc(course.instructor_name === "Not assigned" ? t("Not assigned") : course.instructor_name)}</td>
              <td>${UI.slot(course)}</td>
              <td class="number">${UI.esc(course.free_seats)}</td>
            </tr>`)
          .join("")}</tbody>
      </table></div>`);

    const canSeeWeek = user.role !== "student";
    const instructors = searchGroupHtml("Instructors", result.instructors, `
      <div class="table-wrap card flush"><table>
        <thead><tr><th>${UI.esc(t("Name"))}</th><th>${UI.esc(t("Department"))}</th><th class="number">${UI.esc(t("Courses"))}</th>${canSeeWeek ? `<th><span class="visually-hidden">${UI.esc(t("Action"))}</span></th>` : ""}</tr></thead>
        <tbody>${result.instructors
          .map((instructor) => `
            <tr>
              <td>${UI.esc(instructor.full_name)}</td>
              <td>${UI.esc(instructor.department)}</td>
              <td class="number">${instructor.courses}</td>
              ${canSeeWeek ? `<td><button type="button" class="button small" data-schedule="${instructor.instructor_id}">${UI.esc(t("Week"))}</button></td>` : ""}
            </tr>`)
          .join("")}</tbody>
      </table></div>`);

    const news = searchGroupHtml("News", result.news, `
      <div class="table-wrap card flush"><table>
        <thead><tr><th>${UI.esc(t("Title"))}</th><th>${UI.esc(t("Category"))}</th><th>${UI.esc(t("Published"))}</th></tr></thead>
        <tbody>${result.news
          .map((item) => `
            <tr>
              <td><a href="#/news">${UI.esc(item.title)}</a></td>
              <td>${UI.badge(item.category)}</td>
              <td class="no-wrap">${UI.when(item.created_at)}</td>
            </tr>`)
          .join("")}</tbody>
      </table></div>`);

    const students =
      user.role === "registrar"
        ? searchGroupHtml("Students", result.students, `
            <div class="table-wrap card flush"><table>
              <thead><tr><th>${UI.esc(t("Student ID"))}</th><th>${UI.esc(t("Name"))}</th><th>${UI.esc(t("E-mail"))}</th><th><span class="visually-hidden">${UI.esc(t("Action"))}</span></th></tr></thead>
              <tbody>${result.students
                .map((student) => `
                  <tr>
                    <td class="no-wrap">${UI.esc(student.student_id)}</td>
                    <td>${UI.esc(student.full_name)}</td>
                    <td>${UI.esc(student.email)}</td>
                    <td class="no-wrap">
                      <button type="button" class="button small" data-enrollments="${UI.esc(student.student_id)}">${UI.esc(t("Enrollments"))}</button>
                      <button type="button" class="button small" data-transcript="${UI.esc(student.student_id)}">${UI.esc(t("Transcript"))}</button>
                    </td>
                  </tr>`)
                .join("")}</tbody>
            </table></div>`)
        : "";
    resultsHtml = courses + instructors + news + students;
  }

  container.innerHTML = `
    <h1>${UI.esc(t("Search"))}</h1>
    <form id="search-page-form" class="filters" role="search" novalidate>
      <label>${UI.esc(t("Search"))} <input id="search-page-input" type="search" value="${UI.esc(query)}" placeholder="${UI.esc(t("Search courses, people, news"))}"></label>
      <button type="submit" class="button primary">${UI.esc(t("Search"))}</button>
    </form>
    ${errorHtml}
    ${resultsHtml}`;

  container.querySelector("#search-page-form").onsubmit = (event) => {
    event.preventDefault();
    location.hash = `#/search?q=${encodeURIComponent(container.querySelector("#search-page-input").value.trim())}`;
  };
  container.querySelectorAll("[data-course]").forEach((button) => {
    button.onclick = UI.safely(() => openEnrollDialog(user, button.dataset.course));
  });
  container.querySelectorAll("[data-schedule]").forEach((button) => {
    button.onclick = UI.safely(() => openScheduleDialog(Number(button.dataset.schedule)));
  });
  container.querySelectorAll("[data-enrollments]").forEach((button) => {
    button.onclick = () => {
      searchStudentId = button.dataset.enrollments;
      searchCourseCode = "";
      location.hash = "#/enrollments";
    };
  });
  container.querySelectorAll("[data-transcript]").forEach((button) => {
    button.onclick = () => {
      transcriptStudentId = button.dataset.transcript;
      location.hash = "#/transcripts";
    };
  });
}
