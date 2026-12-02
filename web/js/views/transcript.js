let transcriptStudentId = "";

// WSP prints its numbers with two decimals, and the official record keeps that look.
function officialNumber(value) {
  return UI.orDash(value === null || value === undefined ? value : Number(value).toLocaleString(I18N.locale(), { minimumFractionDigits: 2, maximumFractionDigits: 2 }));
}

function courseNoteHtml(course) {
  if (course.replaced) return ` ${UI.badge("replaced", t("Replaced by retake"))}`;
  if (course.attempt > 1) return ` ${UI.badge("retake", t("Retake {attempt}", { attempt: course.attempt }))}`;
  return "";
}

function transcriptRowsHtml(courses, official) {
  const score = official ? officialNumber : UI.points;
  return courses
    .map((course) => `
      <tr class="${course.replaced ? "row-replaced" : ""}">
        <td><strong>${UI.esc(course.course_code)}</strong>${courseNoteHtml(course)}</td>
        <td>${UI.esc(course.title)}</td>
        <td class="number">${UI.esc(course.credits)}</td>
        ${official ? `<td class="number">${UI.orDash(course.ects)}</td>` : ""}
        <td class="number">${score(course.score)}</td>
        <td>${UI.letter(course.letter, course.grade_note)}</td>
        ${official ? `<td class="number">${officialNumber(course.points)}</td><td>${UI.orDash(course.mark)}</td>` : ""}
      </tr>`)
    .join("");
}

function transcriptTableHtml(courses, official) {
  const ects = official ? `<th class="number">ECTS</th>` : "";
  const extra = official ? `<th class="number">${UI.esc(t("Points"))}</th><th>${UI.esc(t("Mark"))}</th>` : "";
  return `
    <div class="table-wrap card flush"><table>
      <thead><tr><th>${UI.esc(t("Code"))}</th><th>${UI.esc(t("Title"))}</th><th class="number">${UI.esc(t("Credits"))}</th>${ects}<th class="number">${UI.esc(t("Score"))}</th><th>${UI.esc(t("Letter"))}</th>${extra}</tr></thead>
      <tbody>${transcriptRowsHtml(courses, official)}</tbody>
    </table></div>`;
}

function termSummaryHtml(term, official) {
  if (!official || term.credits_attempted === undefined) {
    return UI.esc(t("Term GPA: {gpa}. Credits: {credits}.", { gpa: term.gpa === null ? "-" : term.gpa, credits: term.credits }));
  }
  return UI.esc(t("Term GPA: {gpa}. Credits: {credits} of {attempted}. ECTS: {ects} of {ectsAttempted}.", {
    gpa: term.gpa === null ? "-" : Number(term.gpa).toLocaleString(I18N.locale(), { minimumFractionDigits: 2 }),
    credits: term.credits,
    attempted: term.credits_attempted,
    ects: term.ects_earned,
    ectsAttempted: term.ects_attempted
  }));
}

function transcriptHtml(transcript) {
  const official = transcript.source === "WSP";
  const terms = transcript.terms
    .map((term) => `
      <h2>${UI.esc(t.term(term.term))}</h2>
      ${transcriptTableHtml(term.courses, official)}
      <p class="muted">${termSummaryHtml(term, official)}</p>`)
    .join("");

  const inProgress =
    transcript.in_progress.length === 0
      ? ""
      : `<h2>${UI.esc(t("In progress"))}</h2>
         ${transcriptTableHtml(transcript.in_progress, official)}
         <p class="muted">${UI.esc(
           official
             ? t("WSP shows the score so far. The final letter appears when WSP closes the term.")
             : t("These courses do not count in the GPA until the final grades are published.")
         )}</p>`;

  const ects = official
    ? `<div><dt>${UI.esc(t("ECTS earned"))}</dt><dd>${UI.esc(transcript.ects_earned)}</dd></div>
       <div><dt>${UI.esc(t("ECTS attempted"))}</dt><dd>${UI.esc(transcript.ects_attempted)}</dd></div>`
    : "";
  const sourceNote = official
    ? `<p class="muted">${UI.badge("WSP")} ${UI.esc(t("Official record from WSP, read on {date}. The numbers are shown as WSP prints them.", { date: UI.dateTime(transcript.copied_at) }))}</p>`
    : "";
  const scale = official
    ? ""
    : `<p class="muted">${UI.esc(t("Scale: A 4.0 (from 90), B 3.0 (from 80), C 2.0 (from 70), D 1.0 (from 60), F 0. After a retake only the new grade counts."))}</p>`;

  return `
    <p class="muted">${UI.esc(t("{name}, {id}, admitted in {year}", { name: transcript.full_name, id: transcript.student_id, year: transcript.admission_year }))}</p>
    ${sourceNote}
    <dl class="summary">
      <div><dt>GPA</dt><dd>${official ? officialNumber(transcript.gpa) : UI.orDash(transcript.gpa)}</dd></div>
      <div><dt>${UI.esc(t("Credits earned"))}</dt><dd>${UI.esc(transcript.credits_earned)}</dd></div>
      <div><dt>${UI.esc(t("Credits attempted"))}</dt><dd>${UI.esc(transcript.credits_attempted)}</dd></div>
      ${ects}
    </dl>
    ${terms || `<p class="muted">${UI.esc(t("No completed courses yet."))}</p>`}
    ${inProgress}
    ${scale}
    <div class="page-actions no-print">
      <button type="button" class="button" id="print-transcript">${UI.esc(t("Print"))}</button>
      ${Files.exportButton("export-transcript")}
    </div>`;
}

// connectPrintButton connects Print and the export of the shown transcript.
function connectPrintButton(container, studentId) {
  const button = container.querySelector("#print-transcript");
  if (button) button.onclick = () => window.print();
  if (studentId) Files.connectExport(container, "export-transcript", () => Api.exportTranscript(studentId));
}

async function renderTranscript(container, user) {
  const transcript = await Api.getTranscript(user.ref_id);
  container.innerHTML = `<h1>${UI.esc(t("Transcript"))}</h1>${transcriptHtml(transcript)}`;
  connectPrintButton(container, transcript.student_id);
}

// The registrar's office can open the transcript of any student, except the
// official record of a real student: only that student sees it.
async function renderRegistrarTranscript(container) {
  let resultHtml = `<p class="muted">${UI.esc(t("Enter a student ID to open the transcript."))}</p>`;
  let shownId = "";
  if (transcriptStudentId) {
    try {
      const transcript = await Api.getTranscript(transcriptStudentId);
      resultHtml = transcriptHtml(transcript);
      shownId = transcript.student_id;
    } catch (error) {
      resultHtml = UI.inlineMessage("error", error.message);
    }
  }

  container.innerHTML = `
    <h1>${UI.esc(t("Transcripts"))}</h1>
    <form id="transcript-form" class="filters no-print" novalidate>
      <label>${UI.esc(t("Student ID"))} <input id="transcript-student" placeholder="24B000105" value="${UI.esc(transcriptStudentId)}"></label>
      <button type="submit" class="button primary">${UI.esc(t("Show"))}</button>
    </form>
    ${resultHtml}`;

  container.querySelector("#transcript-form").onsubmit = (event) => {
    event.preventDefault();
    transcriptStudentId = container.querySelector("#transcript-student").value.trim().toUpperCase();
    App.show();
  };
  connectPrintButton(container, shownId);
}
