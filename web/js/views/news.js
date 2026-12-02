let newsCategoryFilter = "";
let newsScope = "mine";

// newsCardHtml shows one news item. News from WSP is shown as WSP published it,
// so the office can remove it but not edit it.
function newsCardHtml(item, canEdit) {
  const fromWsp = item.source === "WSP";
  const audience = { Students: "For students", Instructors: "For instructors" }[item.audience];
  return `
    <article class="card">
      <div class="complaint-header">
        <h3>${UI.esc(item.title)}</h3>
        <div class="news-badges">
          ${item.pinned ? UI.badge("Pinned") : ""}
          ${fromWsp ? UI.badge("WSP") : ""}
          ${item.course_code ? UI.badge("course", item.course_code) : ""}
          ${audience ? UI.badge("audience", t(audience)) : ""}
          ${UI.badge(item.category)}
        </div>
      </div>
      <p class="muted">${UI.dateTime(item.created_at)} &middot; ${UI.esc(item.author)}</p>
      ${item.body ? `<p class="pre-wrap">${UI.esc(item.body)}</p>` : ""}
      ${
        canEdit
          ? `<div class="actions">
               ${fromWsp ? "" : `<button type="button" class="button small" data-edit="${item.news_id}">${UI.esc(t("Edit"))}</button>`}
               <button type="button" class="button small danger" data-delete="${item.news_id}">${UI.esc(t("Delete"))}</button>
             </div>`
          : ""
      }
    </article>`;
}

// Everybody reads the news; only the registrar's office writes it. Students and
// instructors see by default only news for everybody and for their own courses.
async function renderNews(container, user) {
  const canEdit = user.role === "registrar";
  const scope = canEdit ? "" : newsScope;
  const news = await Api.getNews(newsCategoryFilter, scope);
  const categoryOptions = NEWS_CATEGORIES
    .map((category) => `<option value="${category}"${category === newsCategoryFilter ? " selected" : ""}>${UI.esc(t(category))}</option>`)
    .join("");
  const scopeChoice = canEdit
    ? ""
    : `<label>${UI.esc(t("Show"))}
         <select id="news-scope">
           <option value="mine"${newsScope === "mine" ? " selected" : ""}>${UI.esc(t("News for me"))}</option>
           <option value=""${newsScope === "" ? " selected" : ""}>${UI.esc(t("All news"))}</option>
         </select>
       </label>`;

  container.innerHTML = `
    <h1>${UI.esc(t("News"))}</h1>
    <div class="filters">
      ${scopeChoice}
      <label>${UI.esc(t("Category"))} <select id="news-category"><option value="">${UI.esc(t("All"))}</option>${categoryOptions}</select></label>
      ${canEdit ? `<button type="button" class="button primary" id="add-news">${UI.esc(t("Add news"))}</button>` : ""}
    </div>
    ${!canEdit && newsScope === "mine" ? `<p class="muted">${UI.esc(t("News for everybody and for your own courses."))}</p>` : ""}
    ${news.map((item) => newsCardHtml(item, canEdit)).join("") || `<p class="muted">${UI.esc(t("There is no news in this category."))}</p>`}`;

  container.querySelector("#news-category").onchange = (event) => {
    newsCategoryFilter = event.target.value;
    App.show();
  };
  const scopeSelect = container.querySelector("#news-scope");
  if (scopeSelect) {
    scopeSelect.onchange = (event) => {
      newsScope = event.target.value;
      App.show();
    };
  }
  if (!canEdit) return;

  const courses = await Api.getCourses();
  const itemOf = (button, field) => news.find((item) => item.news_id === Number(button.dataset[field]));
  container.querySelector("#add-news").onclick = () => openNewsDialog(null, courses);
  container.querySelectorAll("[data-edit]").forEach((button) => {
    button.onclick = () => openNewsDialog(itemOf(button, "edit"), courses);
  });
  container.querySelectorAll("[data-delete]").forEach((button) => {
    button.onclick = () => openDeleteNewsDialog(itemOf(button, "delete"));
  });
}

function openNewsDialog(item, courses) {
  const current = item || { title: "", body: "", category: "General", pinned: false, audience: "All", course_code: "" };
  const categoryOptions = NEWS_CATEGORIES
    .map((category) => `<option value="${category}"${category === current.category ? " selected" : ""}>${UI.esc(t(category))}</option>`)
    .join("");
  const audienceLabels = { All: "Everybody", Students: "Students only", Instructors: "Instructors only" };
  const audienceOptions = NEWS_AUDIENCES
    .map((audience) => `<option value="${audience}"${audience === current.audience ? " selected" : ""}>${UI.esc(t(audienceLabels[audience]))}</option>`)
    .join("");

  const body = UI.openDialog(item ? t("Edit news") : t("Add news"), `
    <div id="dialog-error"></div>
    <label>${UI.esc(t("Title"))} <input id="news-title" maxlength="160" value="${UI.esc(current.title)}"></label>
    <div class="field-row">
      <label>${UI.esc(t("Category"))} <select id="news-form-category">${categoryOptions}</select></label>
      <label>${UI.esc(t("For whom"))} <select id="news-audience">${audienceOptions}</select></label>
      <label>${UI.esc(t("Course"))}
        <select id="news-course"><option value="">${UI.esc(t("All courses"))}</option>${UI.courseOptions(courses, current.course_code)}</select>
      </label>
    </div>
    <label>${UI.esc(t("Text"))} <textarea id="news-body" rows="6">${UI.esc(current.body)}</textarea></label>
    <label class="choice-line"><input type="checkbox" id="news-pinned"${current.pinned ? " checked" : ""}> ${UI.esc(t("Keep at the top of the list"))}</label>
    <div class="dialog-actions">
      <button type="button" class="button primary" id="save-news">${UI.esc(item ? t("Save") : t("Publish"))}</button>
      <button type="button" class="button" id="cancel-news">${UI.esc(t("Cancel"))}</button>
    </div>`);

  body.querySelector("#cancel-news").onclick = UI.closeDialog;
  body.querySelector("#save-news").onclick = () =>
    runDialogAction(body, async () => {
      const form = {
        title: body.querySelector("#news-title").value,
        body: body.querySelector("#news-body").value,
        category: body.querySelector("#news-form-category").value,
        audience: body.querySelector("#news-audience").value,
        course_code: body.querySelector("#news-course").value,
        pinned: body.querySelector("#news-pinned").checked
      };
      if (item) {
        await Api.updateNews(item.news_id, form);
        return t("The news has been saved.");
      }
      await Api.addNews(form);
      return t("The news has been published.");
    });
}

function openDeleteNewsDialog(item) {
  const body = UI.openDialog(t("Delete news?"), `
    <p><strong>${UI.esc(item.title)}</strong></p>
    <div id="dialog-error"></div>
    <div class="dialog-actions">
      <button type="button" class="button danger" id="confirm-delete">${UI.esc(t("Delete"))}</button>
      <button type="button" class="button" id="keep-news">${UI.esc(t("Keep"))}</button>
    </div>`);

  body.querySelector("#keep-news").onclick = UI.closeDialog;
  body.querySelector("#confirm-delete").onclick = () =>
    runDialogAction(body, async () => {
      await Api.deleteNews(item.news_id);
      return t("The news has been deleted.");
    });
}
