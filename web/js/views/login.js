Views.login = {
  async render(container) {
    document.title = `${t("Log in")} - UMS`;
    const accounts = await Auth.getDemoAccounts().catch(() => []);
    if (Auth.user) return; // somebody signed in meanwhile, in another tab: their page is drawn instead
    const rows = accounts
      .map((account, index) => `
        <button type="button" class="account" style="--r:${index}" data-login="${UI.esc(account.login)}" data-password="${UI.esc(account.password)}">
          ${UI.avatar(account.name)}
          <span class="account-text"><strong>${UI.esc(account.name)}</strong><span>${UI.esc(account.login)}</span></span>
          <span class="role-chip">${UI.esc(t(ROLE_LABELS[account.role]))}</span>
          <span class="chev">${UI.icon("chevron-right")}</span>
        </button>`)
      .join("");

    container.innerHTML = `
      <main class="login">
        <div class="login-bg" aria-hidden="true"><span></span><span></span><span></span></div>
        <section class="login-panel">
          <div class="login-top">
            <span class="brand-icon big">${UI.icon("cap")}</span>
            ${UI.languageSwitch()}
          </div>
          <h1>${UI.esc(t("University Management System"))}</h1>
          <p>${UI.esc(t("Students, instructors and the registrar's office in one place."))}</p>
          <form id="login-form" class="login-form" novalidate>
            <div id="login-error"></div>
            <label>${UI.esc(t("Login (student ID or email)"))}
              <input id="login-name" autocomplete="username" placeholder="25B000101">
            </label>
            <label>${UI.esc(t("Password"))}
              <input id="login-password" type="password" autocomplete="current-password" placeholder="demo">
            </label>
            <button type="submit" class="button primary wide" id="login-submit">${UI.esc(t("Log in"))}</button>
          </form>
        </section>
        <section class="login-accounts" ${accounts.length === 0 ? "hidden" : ""}>
          <h2>${UI.esc(t("Demo accounts"))}</h2>
          <p class="muted">${t("Every password is {password}. Press a button to log in at once.", { password: "<strong>demo</strong>" })}</p>
          <div class="account-list">${rows}</div>
        </section>
      </main>`;

    UI.connectLanguageSwitch(container);
    UI.enhance(container);

    async function tryLogin(login, password, button) {
      if (button) button.classList.add("busy");
      try {
        const answer = await Auth.login(login, password);
        UI.clearMessage();
        await App.show();
        if (answer.replaced) UI.warning(t("This account was open on another device. The session there has ended."));
      } catch (error) {
        if (button) button.classList.remove("busy");
        container.querySelector("#login-error").innerHTML = UI.inlineMessage("error", error.message);
      }
    }

    container.querySelector("#login-form").onsubmit = (event) => {
      event.preventDefault();
      tryLogin(container.querySelector("#login-name").value, container.querySelector("#login-password").value, container.querySelector("#login-submit"));
    };
    container.querySelectorAll("[data-login]").forEach((button) => {
      button.onclick = () => tryLogin(button.dataset.login, button.dataset.password, button);
    });
  }
};
