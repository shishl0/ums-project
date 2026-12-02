// The site speaks English, Russian and Kazakh. Texts in the code are English; t()
// looks up the text in RU (js/i18n-ru.js) or KK (js/i18n-kk.js) when that language
// is chosen, and falls back to English when a text has no translation. {name} in a
// text is filled from params. The server translates its own messages: api.js sends
// the language in a header.

const LANGUAGES = ["en", "ru", "kk"];

const I18N = {
  current: "en",
  locales: { en: "en-GB", ru: "ru-RU", kk: "kk-KZ" },

  load() {
    try {
      const saved = localStorage.getItem("ums-language");
      if (LANGUAGES.includes(saved)) I18N.current = saved;
    } catch (error) {
      // Private mode or blocked storage: English it is.
    }
    document.documentElement.lang = I18N.current;
  },

  set(language) {
    I18N.current = language;
    document.documentElement.lang = language;
    try {
      localStorage.setItem("ums-language", language);
    } catch (error) {
      // The choice then lasts until the page is reloaded.
    }
  },

  locale() {
    return I18N.locales[I18N.current];
  },

  // dictionary is the table of the chosen language, or null for English. A table
  // whose file did not load counts as missing, so the page falls back to English.
  dictionary() {
    if (I18N.current === "ru" && typeof RU !== "undefined") return RU;
    if (I18N.current === "kk" && typeof KK !== "undefined") return KK;
    return null;
  }
};

function t(text, params) {
  const table = I18N.dictionary();
  let result = table && Object.prototype.hasOwnProperty.call(table, text) ? table[text] : text;
  if (params) {
    result = result.replace(/\{(\w+)\}/g, (match, name) => (name in params ? String(params[name]) : match));
  }
  return result;
}

const DAYS = {
  ru: { Mon: "Пн", Tue: "Вт", Wed: "Ср", Thu: "Чт", Fri: "Пт", Sat: "Сб", Sun: "Вс" },
  kk: { Mon: "Дс", Tue: "Сс", Wed: "Ср", Thu: "Бс", Fri: "Жм", Sat: "Сб", Sun: "Жс" }
};

// t.day translates a day of the week: Mon becomes Пн in Russian and Дс in Kazakh.
t.day = (day) => (DAYS[I18N.current] && DAYS[I18N.current][day]) || day;

// t.term translates the season in a term name: 2025-2026 Fall becomes 2025-2026 осень.
t.term = (term) => {
  const table = I18N.dictionary();
  return table ? term.replace(/\b(Fall|Spring|Summer)\b/, (season) => table[season] || season) : term;
};

I18N.load();
