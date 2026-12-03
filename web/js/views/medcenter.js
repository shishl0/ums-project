// The university med center. A student chooses a specialist, a day and a free
// time and books an appointment. The registrar's office works as the front desk:
// it sees the appointments of a day and marks them done or cancels them.
// The server checks every rule. All times are Almaty time, and the server sends
// them ready as text (date, start_time, end_time), so the time zone of this
// computer does not matter.

let medSpecialistId = null; // the chosen specialist on the student page
let medDay = ""; // the chosen day, YYYY-MM-DD
let medSlot = ""; // the chosen start, YYYY-MM-DDTHH:MM, exactly as the server gave it
let medReason = ""; // what the student typed, kept while the page is drawn again
let medDeskDay = ""; // the day on the registrar page
let medDeskSpecialist = ""; // the specialist filter on the registrar page; "" is everybody
let medUser = ""; // whose choices these are

// medForgetOtherUser clears the choices when someone else logs in on the same
// computer: the next person must not see a reason the last one typed.
function medForgetOtherUser(user) {
  if (medUser === user.login) return;
  medUser = user.login;
  medSpecialistId = null;
  medDay = "";
  medSlot = "";
  medReason = "";
  medDeskDay = "";
  medDeskSpecialist = "";
}

// medToday is today's date in Almaty (UTC+5), whatever the time zone of this computer.
function medToday() {
  return new Date(Date.now() + 5 * 60 * 60 * 1000).toISOString().slice(0, 10);
}

// medAddDays counts days forward from a YYYY-MM-DD date.
function medAddDays(date, count) {
  const [year, month, day] = date.split("-").map(Number);
  return new Date(Date.UTC(year, month - 1, day + count)).toISOString().slice(0, 10);
}

// medWeekDay turns a YYYY-MM-DD date into Mon, Tue and so on.
function medWeekDay(date) {
  const [year, month, day] = date.split("-").map(Number);
  return WEEK_DAYS[(new Date(Date.UTC(year, month - 1, day)).getUTCDay() + 6) % 7];
}

// medDays writes working days short: Mon-Fri for three or more days in a row,
// otherwise every day (Mon, Wed, Fri).
function medDays(days) {
  const positions = days.map((day) => WEEK_DAYS.indexOf(day));
  const inRow = days.length > 2 && positions.every((position, i) => i === 0 || position === positions[i - 1] + 1);
  return inRow ? `${t.day(days[0])}-${t.day(days[days.length - 1])}` : days.map((day) => t.day(day)).join(", ");
}

// medWhen is the day and time of an appointment, for example "Mon, 9 Nov 2026, 10:00-10:20".
function medWhen(appointment) {
  return `${UI.date(appointment.date)}, ${appointment.start_time}-${appointment.end_time}`;
}

// medFirstWorkingDay is the first day from today on which the specialist works.
function medFirstWorkingDay(specialist, today) {
  for (let i = 0; i <= 14; i++) {
    const date = medAddDays(today, i);
    if (specialist.work_days.includes(medWeekDay(date))) return date;
  }
  return today;
}

function medSlotLabel(state) {
  if (state === "taken") return t("Taken");
  if (state === "past") return t("Past");
  if (state === "mine") return t("Your appointment");
  return t("Free");
}

// ---------- Student: book an appointment ----------

async function renderMedCenter(container, user) {
  medForgetOtherUser(user);
  const [specialists, appointments] = await Promise.all([Api.med.specialists(), Api.med.appointments()]);
  const specialist = specialists.find((item) => item.specialist_id === medSpecialistId) || null;
  let day = null;
  if (specialist) {
    const picked = !medDay; // the page chooses the day itself
    if (picked) medDay = medFirstWorkingDay(specialist, medToday());
    day = await Api.med.slots(specialist.specialist_id, medDay);
    let from = "";
    if (day.date < day.today || day.date > day.last_day) from = day.today; // the page stayed open overnight
    else if (picked && day.date === day.today && !day.slots.some((slot) => slot.free)) from = medAddDays(day.today, 1); // today is over
    if (from) {
      medDay = medFirstWorkingDay(specialist, from);
      day = await Api.med.slots(specialist.specialist_id, medDay);
    }
    medDay = day.date;
    if (!day.slots.some((slot) => slot.free && slot.starts_at === medSlot)) medSlot = "";
  }

  // Booked and not started yet is upcoming; everything else is history, the newest first.
  const isUpcoming = (item) => item.status === "Booked" && item.upcoming;
  const upcoming = appointments.filter(isUpcoming);
  const history = appointments.filter((item) => !isUpcoming(item)).reverse();

  container.innerHTML = `
    <h1>${UI.esc(t("Med center"))}</h1>
    <p class="muted">${UI.esc(t("Book an appointment with a specialist of the university med center. All times are Almaty time."))}</p>
    <h2>${UI.esc(t("Choose a specialist"))}</h2>
    <div class="med-cards">${specialists.map((item) => medSpecialistCard(item)).join("")}</div>
    ${specialist ? medBookingHtml(specialist, day) : `<p class="muted">${UI.esc(t("Choose a specialist to see the free times."))}</p>`}
    <h2>${UI.esc(t("My appointments"))}</h2>
    <h3>${UI.esc(t("Upcoming"))}</h3>
    ${upcoming.length === 0 ? `<p class="muted">${UI.esc(t("You have no upcoming appointments."))}</p>` : medStudentTable(upcoming)}
    <p class="muted">${UI.esc(t("You can cancel an appointment here until it starts. After that, please contact the registrar's office."))}</p>
    <h3>${UI.esc(t("Past and cancelled"))}</h3>
    ${history.length === 0 ? `<p class="muted">${UI.esc(t("Nothing to show yet."))}</p>` : medStudentTable(history)}`;

  container.querySelectorAll("[data-specialist]").forEach((button) => {
    button.onclick = () => {
      const id = Number(button.dataset.specialist);
      if (id !== medSpecialistId) {
        medSpecialistId = id;
        medDay = "";
        medSlot = "";
      }
      App.show();
    };
  });
  container.querySelectorAll("[data-day]").forEach((button) => {
    button.onclick = () => {
      medDay = button.dataset.day;
      medSlot = "";
      App.show();
    };
  });
  container.querySelectorAll("[data-slot]").forEach((button) => {
    button.onclick = () => {
      medSlot = button.dataset.slot;
      container.querySelectorAll("[data-slot]").forEach((other) => other.setAttribute("aria-pressed", String(other === button)));
      const slot = day.slots.find((item) => item.starts_at === medSlot);
      container.querySelector("#med-chosen").textContent = medChosenText(day, slot);
      container.querySelector("#med-book").disabled = false;
    };
  });
  const reasonField = container.querySelector("#med-reason");
  if (reasonField) {
    reasonField.oninput = () => {
      medReason = reasonField.value;
    };
  }
  const bookButton = container.querySelector("#med-book");
  if (bookButton) {
    bookButton.onclick = async () => {
      bookButton.disabled = true; // a double click must not send two bookings
      try {
        const booked = await Api.med.book(specialist.specialist_id, medSlot, medReason);
        medSlot = "";
        medReason = "";
        UI.success(t("Your appointment is booked: {name}, {when}.", { name: booked.specialist_name, when: medWhen(booked) }));
      } catch (error) {
        UI.error(error.message);
      }
      await App.show(); // the slots are drawn again: someone may have taken one meanwhile
    };
  }
  container.querySelectorAll("[data-cancel]").forEach((button) => {
    const appointment = appointments.find((item) => item.appointment_id === Number(button.dataset.cancel));
    button.onclick = () => openMedCancelDialog(appointment, false);
  });
}

function medSpecialistCard(specialist) {
  const chosen = specialist.specialist_id === medSpecialistId;
  return `
    <article class="card${chosen ? " med-chosen" : ""}">
      <div class="med-who">${UI.avatar(specialist.full_name)}<div><h3>${UI.esc(specialist.full_name)}</h3>
      <p class="muted">${UI.esc(t(specialist.specialty))}</p></div></div>
      <dl class="details">
        <dt>${UI.esc(t("Office"))}</dt><dd>${UI.orDash(specialist.room)}</dd>
        <dt>${UI.esc(t("Days"))}</dt><dd>${UI.esc(medDays(specialist.work_days))}</dd>
        <dt>${UI.esc(t("Hours"))}</dt><dd>${UI.esc(specialist.start_time)}-${UI.esc(specialist.end_time)}</dd>
        <dt>${UI.esc(t("Visit"))}</dt><dd>${UI.esc(t("{minutes} min", { minutes: specialist.slot_minutes }))}</dd>
      </dl>
      <button type="button" class="button small${chosen ? "" : " primary"}" data-specialist="${specialist.specialist_id}" aria-pressed="${chosen}">${UI.esc(chosen ? t("Chosen") : t("Choose"))}</button>
    </article>`;
}

function medChosenText(day, slot) {
  return slot
    ? t("You chose {day} at {time}.", { day: UI.date(day.date), time: `${slot.start_time}-${slot.end_time}` })
    : t("Choose a free time first.");
}

// medDayButtons are the days that can be booked, from today; days off cannot be chosen.
function medDayButtons(specialist, day) {
  const buttons = [];
  for (let date = day.today; date <= day.last_day && buttons.length < 31; date = medAddDays(date, 1)) {
    const works = specialist.work_days.includes(medWeekDay(date));
    const [, month, dayOfMonth] = date.split("-");
    const label = `${t.day(medWeekDay(date))} ${dayOfMonth}.${month}`; // Fri 27.11: the same in every browser
    buttons.push(`<button type="button" class="button small" data-day="${UI.esc(date)}" aria-pressed="${date === day.date}"${works ? "" : ` disabled title="${UI.esc(t("Day off"))}"`}>${UI.esc(label)}</button>`);
  }
  return buttons.join("");
}

// medSlotButtons are the slots of a day: only free ones can be pressed.
function medSlotButtons(slots) {
  return slots
    .map((slot) => {
      const label = medSlotLabel(slot.state);
      return `<button type="button" class="button small med-slot med-slot-${UI.esc(slot.state)}" data-slot="${UI.esc(slot.starts_at)}" aria-pressed="${slot.starts_at === medSlot}" title="${UI.esc(label)}"${slot.free ? "" : " disabled"}>${UI.esc(slot.start_time)}<span class="visually-hidden">, ${UI.esc(label)}</span></button>`;
    })
    .join("");
}

function medBookingHtml(specialist, day) {
  const free = day.slots.filter((slot) => slot.free).length;
  let slotsHtml;
  if (day.reason) {
    slotsHtml = `<p class="muted">${UI.esc(day.reason)}</p>`;
  } else {
    slotsHtml = `
      <p class="muted">${UI.esc(UI.date(day.date))} &middot; ${UI.esc(t("{free} of {total} free", { free, total: day.slots.length }))}</p>
      <div class="med-slots" role="group" aria-label="${UI.esc(t("Choose a time"))}">${medSlotButtons(day.slots)}</div>
      ${free === 0 ? `<p class="muted">${UI.esc(t("No free time on this day. Please choose another day."))}</p>` : ""}`;
  }
  const chosen = day.slots.find((slot) => slot.starts_at === medSlot);
  return `
    <section class="card">
      <h2>${UI.esc(t("Appointment with {name}", { name: specialist.full_name }))}</h2>
      <h3>${UI.esc(t("Choose a day"))}</h3>
      <div class="med-days" role="group" aria-label="${UI.esc(t("Choose a day"))}">${medDayButtons(specialist, day)}</div>
      <h3>${UI.esc(t("Choose a time"))}</h3>
      ${slotsHtml}
      <label>${UI.esc(t("Reason (optional)"))}
        <textarea id="med-reason" rows="2" maxlength="300" placeholder="${UI.esc(t("For example: a check-up, a toothache, a certificate for sport"))}">${UI.esc(medReason)}</textarea>
      </label>
      <p class="muted" id="med-chosen">${UI.esc(medChosenText(day, chosen))}</p>
      <button type="button" class="button primary" id="med-book"${chosen ? "" : " disabled"}>${UI.esc(t("Book"))}</button>
    </section>`;
}

function medStudentTable(appointments) {
  const rows = appointments
    .map((item) => `
      <tr>
        <td class="no-wrap"><time datetime="${UI.esc(item.date)}T${UI.esc(item.start_time)}">${UI.esc(UI.date(item.date))}</time><br><span class="muted">${UI.esc(item.start_time)}-${UI.esc(item.end_time)}</span></td>
        <td>${UI.esc(item.specialist_name)}<br><span class="muted">${UI.esc(t(item.specialty))}</span></td>
        <td>${UI.orDash(item.room)}</td>
        <td class="pre-wrap">${UI.orDash(item.reason)}</td>
        <td>${UI.badge(item.status)}</td>
        <td class="action-column">${item.can_cancel ? `<button type="button" class="button small danger" data-cancel="${item.appointment_id}">${UI.esc(t("Cancel"))}</button>` : ""}</td>
      </tr>`)
    .join("");
  return `
    <div class="table-wrap card flush"><table>
      <thead><tr><th>${UI.esc(t("When"))}</th><th>${UI.esc(t("Specialist"))}</th><th>${UI.esc(t("Office"))}</th><th>${UI.esc(t("Reason"))}</th><th>${UI.esc(t("Status"))}</th><th class="action-column"><span class="visually-hidden">${UI.esc(t("Action"))}</span></th></tr></thead>
      <tbody>${rows}</tbody>
    </table></div>`;
}

function openMedCancelDialog(appointment, forDesk) {
  const who = forDesk ? `${appointment.student_name} (${appointment.student_id}), ` : "";
  const body = UI.openDialog(t("Cancel appointment?"), `
    <p>${UI.esc(who + appointment.specialist_name)} &middot; ${UI.esc(t(appointment.specialty))}<br>${UI.esc(medWhen(appointment))}</p>
    <div id="dialog-error"></div>
    <div class="dialog-actions">
      <button type="button" class="button danger" id="confirm-med-cancel">${UI.esc(t("Cancel appointment"))}</button>
      <button type="button" class="button" id="keep-med">${UI.esc(t("Keep appointment"))}</button>
    </div>`);
  body.querySelector("#keep-med").onclick = UI.closeDialog;
  body.querySelector("#confirm-med-cancel").onclick = () =>
    runDialogAction(body, async () => {
      await Api.med.cancel(appointment.appointment_id);
      return t("The appointment has been cancelled.");
    });
}

// ---------- Registrar's office: the front desk ----------

async function renderMedDesk(container, user) {
  medForgetOtherUser(user);
  if (!medDeskDay) medDeskDay = medToday();
  const [specialists, appointments] = await Promise.all([
    Api.med.specialists(),
    Api.med.appointments(medDeskDay, medDeskSpecialist)
  ]);

  // With one specialist chosen, the desk also sees what is still free that day,
  // for a student who asks at the window or on the phone.
  let freeHtml = "";
  const specialist = specialists.find((item) => String(item.specialist_id) === medDeskSpecialist);
  if (specialist) {
    const day = await Api.med.slots(specialist.specialist_id, medDeskDay);
    const free = day.slots.filter((slot) => slot.free).map((slot) => slot.start_time);
    let text = day.reason;
    if (!text) {
      text = free.length === 0
        ? t("{name} has no free time on this day.", { name: specialist.full_name })
        : t("Free times of {name} on this day: {list}.", { name: specialist.full_name, list: free.join(", ") });
    }
    freeHtml = `<p class="muted">${UI.esc(text)}</p>`;
  }

  const options = specialists
    .map((item) => `<option value="${item.specialist_id}"${String(item.specialist_id) === medDeskSpecialist ? " selected" : ""}>${UI.esc(item.full_name)} (${UI.esc(t(item.specialty))})</option>`)
    .join("");
  const rows = appointments
    .map((item) => `
      <tr>
        <td class="no-wrap"><strong>${UI.esc(item.start_time)}-${UI.esc(item.end_time)}</strong></td>
        <td>${UI.esc(item.student_name)}<br><span class="muted">${UI.esc(item.student_id)}</span></td>
        <td>${UI.esc(item.specialist_name)}<br><span class="muted">${UI.esc(t(item.specialty))} &middot; ${UI.esc(t("Office {room}", { room: item.room }))}</span></td>
        <td class="pre-wrap">${UI.orDash(item.reason)}</td>
        <td class="no-wrap">${UI.when(item.created_at)}</td>
        <td>${UI.badge(item.status)}</td>
        <td class="no-wrap action-column">
          ${item.can_mark_done ? `<button type="button" class="button small primary" data-done="${item.appointment_id}">${UI.esc(t("Mark done"))}</button>` : ""}
          ${item.can_cancel ? `<button type="button" class="button small danger" data-cancel="${item.appointment_id}">${UI.esc(t("Cancel"))}</button>` : ""}
        </td>
      </tr>`)
    .join("");

  container.innerHTML = `
    <h1>${UI.esc(t("Med center"))}</h1>
    <p class="muted">${UI.esc(t("Appointments of the university med center. The registrar's office works as its front desk."))}</p>
    <form id="med-desk-form" class="filters" novalidate>
      <label>${UI.esc(t("Date"))} <input id="med-desk-day" type="date" value="${UI.esc(medDeskDay)}"></label>
      <label>${UI.esc(t("Specialist"))}
        <select id="med-desk-specialist"><option value="">${UI.esc(t("All specialists"))}</option>${options}</select>
      </label>
      <button type="submit" class="button primary">${UI.esc(t("Show"))}</button>
      <button type="button" class="button" id="med-desk-today">${UI.esc(t("Today"))}</button>
    </form>
    <p class="muted">${UI.esc(UI.date(medDeskDay))} &middot; ${UI.esc(t("Appointments on this day: {count}", { count: appointments.length }))}</p>
    ${freeHtml}
    ${
      appointments.length === 0
        ? `<p class="muted">${UI.esc(t("No appointments on this day."))}</p>`
        : `<div class="table-wrap card flush"><table>
             <thead><tr><th>${UI.esc(t("Time"))}</th><th>${UI.esc(t("Student"))}</th><th>${UI.esc(t("Specialist"))}</th><th>${UI.esc(t("Reason"))}</th><th>${UI.esc(t("Booked on"))}</th><th>${UI.esc(t("Status"))}</th><th class="action-column"><span class="visually-hidden">${UI.esc(t("Action"))}</span></th></tr></thead>
             <tbody>${rows}</tbody>
           </table></div>
           <p class="muted">${UI.esc(t("Mark done appears when the appointment has started."))}</p>`
    }`;

  container.querySelector("#med-desk-form").onsubmit = (event) => {
    event.preventDefault();
    medDeskDay = container.querySelector("#med-desk-day").value || medToday();
    medDeskSpecialist = container.querySelector("#med-desk-specialist").value;
    App.show();
  };
  container.querySelector("#med-desk-today").onclick = () => {
    medDeskDay = medToday();
    App.show();
  };
  container.querySelectorAll("[data-done]").forEach((button) => {
    button.onclick = UI.safely(async () => {
      button.disabled = true;
      try {
        await Api.med.markDone(Number(button.dataset.done));
      } finally {
        button.disabled = false;
      }
      UI.success(t("The appointment is marked as done."));
      await App.show();
    });
  });
  container.querySelectorAll("[data-cancel]").forEach((button) => {
    const appointment = appointments.find((item) => item.appointment_id === Number(button.dataset.cancel));
    button.onclick = () => openMedCancelDialog(appointment, true);
  });
}
