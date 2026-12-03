let wspText = "";
let wspNewsText = "";

// Made-up lines in the format of a WSP timetable cell, to try the import.
const WSP_SAMPLE = [
  "Пн CS310 Operating Systems Test I. Л 301 (09:00-10:00)",
  "Пн CS310 Operating Systems Test I. Л 301 (10:00-11:00)",
  "Ср CS310 Operating Systems Test I. П 215 (14:00-15:00)",
  "Вт MA305 Линейная алгебра Test E. Л 412 (12:00-13:00)",
  "Чт PH210 Physics II Test M. Лаб 105 (15:00-16:00)",
  "Сб CS320 Saturday Seminar Test I. С 100 (10:00-11:00)",
  "This line is not a lesson"
].join("\n");

function wspResultHtml(result, isNews) {
  const rows = result.results
    .map((row) => `
      <tr>
        <td>${UI.badge(row.action)}</td>
        ${isNews ? "" : `<td>${UI.orDash(row.course_code)}</td>`}
        <td class="wsp-text">${UI.esc(row.line)}</td>
        <td>${UI.esc(row.note)}</td>
      </tr>`)
    .join("");
  const summary = t("{created} new, {updated} updated, {unchanged} unchanged, {skipped} skipped", result);

  return `
    <h2>${UI.esc(result.dry_run ? t("Check result: nothing was saved") : t("Import result"))}</h2>
    <p class="muted">${UI.esc(summary)}.</p>
    <div class="table-wrap card flush"><table>
      <thead><tr><th>${UI.esc(t("Result"))}</th>${isNews ? "" : `<th>${UI.esc(t("Course"))}</th>`}<th>${UI.esc(isNews ? t("Title") : t("Line"))}</th><th>${UI.esc(t("Note"))}</th></tr></thead>
      <tbody>${rows}</tbody>
    </table></div>`;
}

function wspHistoryHtml(history) {
  if (history.length === 0) return `<p class="muted">${UI.esc(t("No imports yet."))}</p>`;
  const rows = history
    .map((row) => `
      <tr>
        <td class="no-wrap">${UI.when(row.created_at)}</td>
        <td>${UI.esc(t(row.kind))}</td>
        <td>${UI.esc(t(row.imported_by))}</td>
        <td class="number">${row.lines}</td>
        <td class="number">${row.created}</td>
        <td class="number">${row.updated}</td>
        <td class="number">${row.unchanged}</td>
        <td class="number">${row.skipped}</td>
      </tr>`)
    .join("");
  return `
    <div class="table-wrap card flush"><table>
      <thead><tr><th>${UI.esc(t("When"))}</th><th>${UI.esc(t("What"))}</th><th>${UI.esc(t("Who"))}</th><th class="number">${UI.esc(t("Lines"))}</th><th class="number">${UI.esc(t("New"))}</th><th class="number">${UI.esc(t("Updated"))}</th><th class="number">${UI.esc(t("Unchanged"))}</th><th class="number">${UI.esc(t("Skipped"))}</th></tr></thead>
      <tbody>${rows}</tbody>
    </table></div>`;
}

async function renderWspImport(container) {
  const history = await Api.getWspImports();

  container.innerHTML = `
    <h1>${UI.esc(t("WSP import"))}</h1>
    <p class="muted">${UI.esc(t("Data comes from WSP one way: nothing is ever sent there. Check shows what would change and saves nothing."))}</p>
    <h2>${UI.esc(t("Schedule"))}</h2>
    <p class="muted">${UI.esc(t("Paste schedule lines: the day, then the text of the timetable cell. Courses and instructors are created or updated here."))}</p>
    <form id="wsp-form" class="card" novalidate>
      <label>${UI.esc(t("Schedule lines"))}
        <textarea id="wsp-text" class="wsp-text" rows="8" placeholder="Mon CS310 Operating Systems Test I. Л 301 (09:00-10:00)">${UI.esc(wspText)}</textarea>
      </label>
      <div class="dialog-actions">
        <button type="submit" class="button primary">${UI.esc(t("Check"))}</button>
        <button type="button" class="button" id="wsp-import">${UI.esc(t("Import"))}</button>
        <button type="button" class="button" id="wsp-sample">${UI.esc(t("Use sample lines"))}</button>
      </div>
    </form>
    <div id="wsp-result"></div>
    <h2>${UI.esc(t("News"))}</h2>
    <p class="muted">${UI.esc(t("Open the news page in WSP, select the whole list, copy it and paste it here. News that is already here is not added twice."))}</p>
    <form id="wsp-news-form" class="card" novalidate>
      <label>${UI.esc(t("Text of the news page"))}
        <textarea id="wsp-news-text" class="wsp-text" rows="8" placeholder="OCTOBER 30, 2026    11:16     0">${UI.esc(wspNewsText)}</textarea>
      </label>
      <div class="dialog-actions">
        <button type="submit" class="button primary">${UI.esc(t("Check"))}</button>
        <button type="button" class="button" id="wsp-news-import">${UI.esc(t("Import"))}</button>
      </div>
    </form>
    <div id="wsp-news-result"></div>
    <h2>${UI.esc(t("Import history"))}</h2>
    ${wspHistoryHtml(history)}`;

  const textBox = container.querySelector("#wsp-text");
  const newsBox = container.querySelector("#wsp-news-text");
  const showResult = (result) => {
    container.querySelector("#wsp-result").innerHTML = wspResultHtml(result, false);
  };
  const showNewsResult = (result) => {
    container.querySelector("#wsp-news-result").innerHTML = wspResultHtml(result, true);
  };

  container.querySelector("#wsp-form").onsubmit = UI.safely(async (event) => {
    event.preventDefault();
    wspText = textBox.value;
    showResult(await Api.importFromWsp(wspText, true));
  });
  container.querySelector("#wsp-import").onclick = UI.safely(async () => {
    wspText = textBox.value;
    const result = await Api.importFromWsp(wspText, false);
    await App.show();
    showResult(result);
    UI.success(t("The import is finished."));
  });
  container.querySelector("#wsp-sample").onclick = () => {
    textBox.value = WSP_SAMPLE;
  };

  container.querySelector("#wsp-news-form").onsubmit = UI.safely(async (event) => {
    event.preventDefault();
    wspNewsText = newsBox.value;
    showNewsResult(await Api.importWspNews(wspNewsText, true));
  });
  container.querySelector("#wsp-news-import").onclick = UI.safely(async () => {
    wspNewsText = newsBox.value;
    const result = await Api.importWspNews(wspNewsText, false);
    await App.show();
    showNewsResult(result);
    UI.success(t("The news import is finished."));
  });
}
