// Notifications: short messages the server leaves for a person, for example a
// course to retake, an attendance warning, a reply to a complaint or an open
// check-in. The server keeps only the kind and its parts; notificationText()
// writes the text in the chosen language, so a bell in the top bar can use it too.

// The label of each kind. They reach t() as variables, so web/i18n_test.go lists them.
const NOTIFICATION_KINDS = { retake: "Retake", attendance: "Attendance", complaint: "Complaint", checkin: "Check-in" };

// notificationText returns the text of one notification, { kind, params }, in the
// chosen language. An unknown kind gives its label, so a newer server cannot break the page.
function notificationText(item) {
  const p = item.params || {};
  switch (item.kind) {
    case "retake": {
      // A warning comes before the grades are published (grading.go retakeWarning);
      // without one it is the published F.
      const parts = { code: p.course_code, title: p.title, points: UI.points(p.points), needed: UI.points(p.needed) };
      if (p.warning === "risk") {
        return t("Retake risk in {code}: {points} of 30 for the 1st attestation. To be admitted to the final you need at least {needed} in the 2nd attestation.", parts);
      }
      if (p.warning === "not_admitted") {
        return t("You are not admitted to the final exam of {code}: {points} of 60 for the two attestations. The course will be an F, and you will retake it.", parts);
      }
      if (p.warning === "final") {
        return t("Your final exam of {code} is {points} of 40, which is 9.4 or less. The course will be an F, and you will retake it.", parts);
      }
      return t("You did not pass {code} {title}. You can take the course again.", parts);
    }
    case "attendance": {
      const parts = { code: p.course_code, absent: UI.hours(p.absent_hours), limit: p.limit_hours };
      return p.status === "over"
        ? t("{code}: {absent} of {limit} hours missed. You are over the absence limit.", parts)
        : t("{code}: {absent} of {limit} hours missed. You have used half of the absence limit.", parts);
    }
    case "complaint":
      return t("The registrar's office answered your complaint \"{subject}\". Status: {status}.", {
        subject: p.subject,
        status: t(p.status)
      });
    case "checkin":
      return t("Check-in for {code} is open until {time}. Type the code your instructor shows.", {
        code: p.course_code,
        time: checkinClock(p.closes_at)
      });
    default:
      return t(NOTIFICATION_KINDS[item.kind] || "Notification");
  }
}

// checkinClock writes the time of a moment, for example 10:25, on this computer's clock.
function checkinClock(isoText) {
  return new Date(isoText).toLocaleTimeString(I18N.locale(), { hour: "2-digit", minute: "2-digit" });
}

function notificationItemHtml(item) {
  const unread = !item.read_at;
  return `
    <li class="notification${unread ? " unread" : ""}">
      <div class="notification-head">
        ${UI.badge(`notify-${item.kind}`, t(NOTIFICATION_KINDS[item.kind] || "Notification"))}
        ${unread ? UI.badge("unread", t("Unread")) : ""}
        <span class="muted">${UI.dateTime(item.created_at)}</span>
      </div>
      <p>${UI.esc(notificationText(item))}</p>
      <div class="notification-actions">
        ${item.kind === "checkin" ? `<a href="#/home">${UI.esc(t("Check in"))} &rarr;</a>` : ""}
        ${unread ? `<button type="button" class="button small" data-read="${item.id}">${UI.esc(t("Mark as read"))}</button>` : ""}
      </div>
    </li>`;
}

async function renderNotifications(container) {
  const answer = await Api.getNotifications();
  container.innerHTML = `
    <h1>${UI.esc(t("Notifications"))}</h1>
    <div class="page-actions notification-summary">
      <span class="muted">${UI.esc(t("{count} unread", { count: answer.unread }))}</span>
      <button type="button" class="button" id="read-all"${answer.unread === 0 ? " disabled" : ""}>${UI.esc(t("Mark all as read"))}</button>
    </div>
    ${
      answer.items.length === 0
        ? `<p class="muted">${UI.esc(t("You have no notifications yet."))}</p>`
        : `<ul class="plain-list card notification-list">${answer.items.map(notificationItemHtml).join("")}</ul>`
    }`;

  container.querySelector("#read-all").onclick = UI.safely(async () => {
    await Api.markNotificationsRead();
    await App.show();
  });
  container.querySelectorAll("[data-read]").forEach((button) => {
    button.onclick = UI.safely(async () => {
      await Api.markNotificationsRead(Number(button.dataset.read));
      await App.show();
    });
  });
}
