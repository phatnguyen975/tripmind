import { words } from "./data/messages.js";
import { createInitialState, demo, scenarioNames } from "./data/scenarios.js";

let locale = localStorage.getItem("tripmind-locale") === "en" ? "en" : "vi";
const savedReference = sessionStorage.getItem("tripmind-demo-registration");
let state = createInitialState(savedReference ? demo.email : "");
if (savedReference === "demo-google-reference") state.needsGoogleProof = true;
const main = document.querySelector("#main");
document.querySelector("#footer-year").textContent = String(
  new Date().getFullYear(),
);
const t = (key) => words[locale][key] || key;
const escapeHTML = (value) =>
  String(value).replace(
    /[&<>"']/g,
    (char) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        char
      ],
  );
const current = () => location.hash.slice(1) || "signin";
function go(page) {
  if (current() === page) render();
  else location.hash = page;
}
function field(id, label, type = "text", hint = "") {
  const pw = type === "password";
  return (
    '<div class="field"><label for="' +
    id +
    '">' +
    t(label) +
    ' <span class="required" aria-hidden="true">*</span></label><div class="' +
    (pw ? "password" : "") +
    '"><input id="' +
    id +
    '" name="' +
    id +
    '" type="' +
    type +
    '" maxlength="' +
    (id === "name" ? 120 : id === "email" ? 254 : id === "code" ? 32 : 128) +
    '" ' +
    (id === "email"
      ? 'autocomplete="email" value="' + escapeHTML(state.email) + '"'
      : id === "name"
        ? 'autocomplete="name"'
        : id === "code"
          ? 'autocomplete="one-time-code" inputmode="numeric"'
          : pw
            ? 'autocomplete="' +
              (id === "newPassword" ||
              current() === "signup" ||
              current() === "verify"
                ? "new-password"
                : "current-password") +
              '"'
            : "") +
    ' required aria-describedby="' +
    id +
    "-hint " +
    id +
    '-error">' +
    (pw
      ? '<button type="button" class="toggle-password" aria-label="' +
        t("show") +
        " " +
        t(label) +
        '">' +
        '<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Z"/><circle cx="12" cy="12" r="3"/></svg>' +
        "</button>"
      : "") +
    '</div><span class="hint" id="' +
    id +
    '-hint">' +
    (hint ? t(hint) : "") +
    '</span><span class="field-error" id="' +
    id +
    '-error"></span></div>'
  );
}
function auth(title, subtitle, content) {
  return (
    '<div class="auth"><section class="intro"><span class="eyebrow">' +
    t("eyebrow") +
    '</span><h2 class="intro-title">' +
    t("welcome") +
    '</h2><p class="muted">' +
    t("intro") +
    '</p><div class="route-line">TripMind · ' +
    t("location") +
    '</div></section><section class="card" aria-labelledby="screen-title"><h1 id="screen-title" class="card-title">' +
    title +
    "</h1><p>" +
    subtitle +
    "</p>" +
    content +
    "</section></div>"
  );
}
function form(id, fields, button, extra = "") {
  return (
    '<form id="' +
    id +
    '" class="stack" novalidate><div class="summary" tabindex="-1" hidden></div>' +
    fields +
    '<div class="actions"><button class="primary" type="submit">' +
    t(button) +
    "</button>" +
    extra +
    "</div></form>"
  );
}
function render() {
  document.documentElement.lang = locale;
  document
    .querySelector(".preferences")
    .setAttribute("aria-label", t("preferences"));
  document
    .querySelectorAll("[data-t]")
    .forEach((el) => (el.textContent = t(el.dataset.t)));
  document.querySelector("#scenario-status").textContent =
    t("selectedScenario") + ": " + t(scenarioNames[state.scenario]);
  document.querySelector("#account-menu").hidden = !state.signed;
  document
    .querySelector(".brand")
    .setAttribute("href", state.signed ? "#profile" : "#signin");
  document.querySelector("#account-trigger").innerHTML =
    '<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="10"/><circle cx="12" cy="10" r="3"/><path d="M5.5 19.5a7 7 0 0 1 13 0"/></svg><span class="account-name">' +
    escapeHTML(state.name) +
    '</span><svg class="account-chevron" aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>';
  document.querySelector("#locale-trigger span").textContent = t("localeName");
  const themes = {
    system: t("themeSystem"),
    light: t("themeLight"),
    dark: t("themeDark"),
  };
  document.querySelector("#theme-trigger span").textContent =
    themes[document.documentElement.dataset.theme];
  document
    .querySelector("#locale-trigger")
    .setAttribute(
      "aria-label",
      t("language") +
        ": " +
        document.querySelector("#locale-trigger span").textContent,
    );
  document
    .querySelector("#theme-trigger")
    .setAttribute(
      "aria-label",
      t("theme") +
        ": " +
        document.querySelector("#theme-trigger span").textContent,
    );
  document.querySelectorAll("button[data-theme]").forEach((el) => {
    el.firstChild.textContent = themes[el.dataset.theme] + " ";
    el.querySelector("span").textContent =
      el.dataset.theme === document.documentElement.dataset.theme ? "✓" : "";
    el.setAttribute(
      "aria-pressed",
      String(el.dataset.theme === document.documentElement.dataset.theme),
    );
  });
  document.querySelectorAll("[data-locale]").forEach((el) => {
    el.querySelector("span").textContent =
      el.dataset.locale === locale ? "✓" : "";
    el.setAttribute("aria-pressed", String(el.dataset.locale === locale));
  });
  const page = current();
  document.title =
    t(
      {
        signin: "signin",
        signup: "signup",
        verify: "verify",
        forgot: "forgotTitle",
        inbox: "checkInbox",
        reset: "resetTitle",
        done: "resetDone",
        expired: "expiredTitle",
        contact: "contactTitle",
        link: "linkTitle",
        profile: "profileTitle",
      }[page] || "signin",
    ) + " · TripMind";
  if (page === "signin" || page === "signup") {
    const signup = page === "signup";
    const fields =
      (signup ? field("name", "name") : "") +
      field("email", "email", "email") +
      field("password", "password", "password", signup ? "passwordHint" : "") +
      (!signup
        ? '<div class="inline-link"><a href="#forgot">' +
          t("forgot") +
          "</a></div>"
        : "");
    const google =
      '<div class="divider">' +
      t("or") +
      '</div><button class="secondary google" type="button" data-action="google"><svg class="google-mark" aria-hidden="true" viewBox="0 0 48 48"><path fill="#4285F4" d="M43.6 24.5c0-1.4-.1-2.8-.4-4.1H24v7.8h11a9.4 9.4 0 0 1-4.1 6.2v5h6.6c3.9-3.6 6.1-8.9 6.1-14.9z"/><path fill="#34A853" d="M24 44c5.5 0 10.1-1.8 13.5-4.9l-6.6-5c-1.8 1.2-4.2 1.9-6.9 1.9-5.3 0-9.8-3.6-11.4-8.4H5.8v5.2A20 20 0 0 0 24 44z"/><path fill="#FBBC05" d="M12.6 27.6a12 12 0 0 1 0-7.2v-5.2H5.8a20 20 0 0 0 0 17.6z"/><path fill="#EA4335" d="M24 12c3 0 5.7 1 7.8 3l5.8-5.8A19.3 19.3 0 0 0 24 4 20 20 0 0 0 5.8 15.2l6.8 5.2C14.2 15.6 18.7 12 24 12z"/></svg>' +
      t("google") +
      "</button>";
    main.innerHTML = auth(
      t(signup ? "signup" : "signin"),
      t(signup ? "signupSub" : "signinSub"),
      (state.linking
        ? '<div class="notice"><p>' + t("linkCopy") + "</p></div>"
        : "") +
        (state.message
          ? '<div class="notice success" role="status">' +
            escapeHTML(state.message) +
            "</div>"
          : "") +
        form(page, fields, signup ? "signup" : "signin", google) +
        '<p class="form-footer">' +
        t(signup ? "hasAccount" : "noAccount") +
        ' <a href="#' +
        (signup ? "signin" : "signup") +
        '">' +
        t(signup ? "signin" : "signup") +
        "</a></p>",
    );
  } else if (page === "verify") {
    const again =
      !state.password && !state.googlePending && !state.needsGoogleProof
        ? field("password", "password", "password", "passwordHint")
        : "";
    main.innerHTML = auth(
      t("verify"),
      t("verifySub") +
        " <strong>" +
        escapeHTML(state.email || demo.email) +
        "</strong>.",
      (state.needsGoogleProof
        ? '<div class="notice"><p>' +
          t("renewGoogleHint") +
          '</p><button type="button" class="secondary" data-action="renew-google">' +
          t("renewGoogle") +
          "</button></div>"
        : "") +
        '<p class="hint">' +
        t("verifyHint") +
        "</p>" +
        form(
          "verify",
          field("code", "code") + again,
          "verifyAction",
          '<button type="button" class="secondary" data-action="resend">' +
            t("resend") +
            "</button>",
        ) +
        '<p class="form-footer"><a href="#signup">' +
        t("changeEmail") +
        "</a></p>",
    );
  } else if (page === "forgot" || page === "contact") {
    const contact = page === "contact";
    main.innerHTML = auth(
      t(contact ? "contactTitle" : "forgotTitle"),
      t(contact ? "contactSub" : "forgotSub"),
      form(
        page,
        field("email", "email", "email"),
        contact ? "next" : "sendLink",
      ) +
        '<p class="form-footer"><a href="#signin">' +
        t("backSignin") +
        "</a></p>",
    );
  } else if (page === "reset")
    main.innerHTML = auth(
      t("resetTitle"),
      t("resetSub"),
      form(
        "reset-password",
        field("newPassword", "newPassword", "password", "passwordHint"),
        "resetAction",
      ) +
        '<p class="form-footer"><a href="#signin">' +
        t("backSignin") +
        "</a></p>",
    );
  else if (["inbox", "done", "expired", "link"].includes(page)) {
    const info = {
      inbox: [
        "checkInbox",
        "recoverySent",
        "recoveryNext",
        "forgot",
        "tryAgain",
      ],
      done: ["resetDone", "resetDoneSub", "", "signin", "signin"],
      expired: ["expiredTitle", "expiredCopy", "", "forgot", "requestNew"],
      link: ["linkTitle", "linkCopy", "", "signin", "linkAction"],
    }[page];
    main.innerHTML = auth(
      t(info[0]),
      t(info[1]),
      (info[2] ? "<p>" + t(info[2]) + "</p>" : "") +
        '<div class="actions"><a class="button-link primary" href="#' +
        info[3] +
        '" ' +
        (page === "link" ? 'data-linking="true"' : "") +
        ">" +
        t(info[4]) +
        "</a></div>",
    );
  } else if (page === "profile" && state.signed) {
    const changed = JSON.stringify(state.tags) !== JSON.stringify(state.saved);
    main.innerHTML =
      '<div class="profile"><div class="profile-head"><div><span class="eyebrow">TripMind</span><h1 id="screen-title">' +
      t("profileTitle") +
      '</h1><p class="muted">' +
      t("profileIntro") +
      "</p></div></div>" +
      (state.message
        ? '<div class="notice success" role="status">' +
          escapeHTML(state.message) +
          "</div>"
        : "") +
      '<div class="profile-grid"><section class="card profile-card"><h2>' +
      t("accountInfo") +
      '</h2><div class="identity"><div class="avatar" aria-hidden="true">' +
      escapeHTML(state.name.charAt(0).toUpperCase()) +
      "</div><div><strong>" +
      escapeHTML(state.name) +
      "</strong><p>" +
      escapeHTML(state.email || demo.email) +
      '</p><span class="hint">' +
      t(
        state.role === "admin"
          ? "adminRole"
          : state.role === "business"
            ? "businessRole"
            : "member",
      ) +
      '</span></div></div></section><section class="card profile-card"><h2>' +
      t("interests") +
      "</h2><p>" +
      t("interestsCopy") +
      '</p><div class="chips">' +
      state.tags
        .map(
          (tag, i) =>
            '<span class="chip">' +
            escapeHTML(tag) +
            ' <button type="button" data-remove="' +
            i +
            '" aria-label="' +
            t("remove") +
            " " +
            escapeHTML(tag) +
            '"><svg aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12"/></svg></button></span>',
        )
        .join("") +
      "</div>" +
      (state.tags.length ? "" : '<p class="muted">' + t("noTags") + "</p>") +
      '<form id="tag-form" novalidate><label for="tag">' +
      t("tagLabel") +
      '</label><div class="add-tag"><input id="tag" maxlength="64" placeholder="' +
      t("tagPlaceholder") +
      '" aria-describedby="tag-error"><button type="submit" class="secondary">' +
      t("add") +
      '</button></div><span id="tag-error" class="field-error" role="status"></span></form><div class="save-bar"><button class="primary" data-action="save" ' +
      (changed ? "" : "disabled") +
      ">" +
      t("save") +
      '</button><button class="secondary" data-action="discard" ' +
      (changed ? "" : "disabled") +
      ">" +
      t("discard") +
      '</button></div><p class="hint" aria-live="polite">' +
      (changed ? t("unsaved") : "") +
      "</p></section></div></div>";
    if (state.role !== "member") {
      main.querySelectorAll(".profile-card")[1].remove();
      main.querySelector(".profile-grid").classList.add("single-section");
    } else {
      const grid = main.querySelector(".profile-grid");
      const sections = [...grid.querySelectorAll(".profile-card")];
      const navigation = document.createElement("div");
      navigation.className = "profile-tabs";
      navigation.setAttribute("role", "tablist");
      navigation.setAttribute("aria-orientation", "vertical");
      navigation.setAttribute("aria-label", t("accountSections"));
      for (const [index, key] of ["account", "interests"].entries()) {
        const selected = state.profileTab === key;
        const button = document.createElement("button");
        button.type = "button";
        button.id = "tab-" + key;
        button.dataset.profileTab = key;
        button.setAttribute("role", "tab");
        button.setAttribute("aria-controls", "panel-" + key);
        button.setAttribute("aria-selected", String(selected));
        button.tabIndex = selected ? 0 : -1;
        button.textContent = t(key === "account" ? "accountInfo" : "interests");
        navigation.append(button);
        sections[index].id = "panel-" + key;
        sections[index].setAttribute("role", "tabpanel");
        sections[index].setAttribute("aria-labelledby", button.id);
        sections[index].hidden = !selected;
      }
      grid.prepend(navigation);
    }
  } else {
    go("signin");
    return;
  }
  updateCooldown();
}
function updateCooldown() {
  const b = main.querySelector('[data-action="resend"]');
  if (!b) return;
  const seconds = Math.max(0, Math.ceil((state.cooldown - Date.now()) / 1000));
  b.disabled = seconds > 0;
  b.textContent = seconds ? t("resendWait") + " " + seconds + "s" : t("resend");
}
setInterval(updateCooldown, 1000);
function setErrors(form, errors) {
  form.querySelectorAll("input").forEach((input) => {
    input.removeAttribute("aria-invalid");
    const error = document.getElementById(input.id + "-error");
    if (error) error.textContent = "";
  });
  const summary = form.querySelector(".summary");
  if (!errors.length) {
    summary.hidden = true;
    return false;
  }
  summary.hidden = true;
  errors.forEach(([id, message]) => {
    document.getElementById(id).setAttribute("aria-invalid", "true");
    document.getElementById(id + "-error").textContent = message;
  });
  document.getElementById(errors[0][0]).focus();
  return true;
}
function valid(form) {
  if (form.id === "verify" && state.needsGoogleProof) {
    const summary = form.querySelector(".summary");
    summary.className = "summary notice error";
    summary.textContent = t("renewGoogleHint");
    summary.hidden = false;
    summary.focus();
    return false;
  }
  const errors = [];
  for (const input of form.querySelectorAll("input[required]")) {
    const value = input.value.trim();
    if (!value) errors.push([input.id, t("required")]);
    else if (input.type === "email" && !input.validity.valid)
      errors.push([input.id, t("invalidEmail")]);
    else if (
      (form.id === "signup" && input.id === "password") ||
      input.id === "newPassword" ||
      (form.id === "verify" && input.id === "password")
    ) {
      if (
        !/^(?=.*[a-z])(?=.*[A-Z])(?=.*\d)(?=.*[^A-Za-z0-9\s]).{8,}$/.test(value)
      )
        errors.push([input.id, t("weak")]);
    }
  }
  return !setErrors(form, errors);
}
document.addEventListener("submit", (event) => {
  event.preventDefault();
  const form = event.target;
  if (form.id === "tag-form") {
    const input = form.elements.tag;
    const value = input.value.trim();
    if (!value || state.tags.includes(value) || state.tags.length >= 20) {
      document.querySelector("#tag-error").textContent = t("tagError");
      input.setAttribute("aria-invalid", "true");
      return;
    }
    state.tags.push(value);
    state.message = "";
    render();
    document.querySelector("#tag").focus();
    return;
  }
  if (!valid(form)) return;
  const data = Object.fromEntries(new FormData(form));
  const button = form.querySelector('[type="submit"]');
  const original = button.textContent;
  button.disabled = true;
  button.textContent = t("waiting");
  setTimeout(() => {
    if (!form.isConnected) return;
    button.disabled = false;
    button.textContent = original;
    if (state.scenario === "error") {
      state.scenario = "normal";
      const summary = form.querySelector(".summary");
      summary.className = "summary notice error";
      summary.textContent = t(
        form.id === "signin" ? "signError" : "genericError",
      );
      summary.hidden = false;
      summary.focus();
      return;
    }
    if (form.id === "signup") {
      state.name = data.name;
      state.email = data.email;
      state.password = data.password;
      state.googlePending = false;
      sessionStorage.setItem(
        "tripmind-demo-registration",
        "demo-email-reference",
      );
      state.cooldown = Date.now() + demo.cooldownMs;
      state.message = "";
      go("verify");
    }
    if (form.id === "signin") {
      state.email = data.email;
      state.signed = true;
      state.role =
        state.scenario === "admin" || state.scenario === "business"
          ? state.scenario
          : "member";
      state.scenario = "normal";
      state.message = state.linking ? t("linkComplete") : "";
      state.linking = false;
      go("profile");
    }
    if (form.id === "verify") {
      if (state.scenario === "expired") {
        state.scenario = "normal";
        setErrors(form, [["code", t("codeExpired")]]);
        return;
      }
      if (data.code !== demo.verificationCode) {
        setErrors(form, [["code", t("invalidCode")]]);
        return;
      }
      state.signed = true;
      state.password = "";
      sessionStorage.removeItem("tripmind-demo-registration");
      state.message = "";
      go("profile");
    }
    if (form.id === "forgot") {
      state.email = data.email;
      go("inbox");
    }
    if (form.id === "contact") {
      state.email = data.email;
      state.googlePending = true;
      sessionStorage.setItem(
        "tripmind-demo-registration",
        "demo-google-reference",
      );
      state.cooldown = Date.now() + demo.cooldownMs;
      go("verify");
    }
    if (form.id === "reset-password") {
      if (state.scenario === "expired") {
        state.scenario = "normal";
        go("expired");
      } else go("done");
    }
  }, demo.delayMs);
});
document.addEventListener("click", (event) => {
  const profileTab = event.target.closest("[data-profile-tab]");
  if (profileTab) {
    selectProfileTab(profileTab.dataset.profileTab);
  }
  const focus = event.target.closest("[data-focus]");
  if (focus) {
    event.preventDefault();
    document.getElementById(focus.dataset.focus)?.focus();
    return;
  }
  const a = event.target.closest("[data-action]");
  if (a?.dataset.action === "renew-google") {
    state.needsGoogleProof = false;
    state.googlePending = true;
    render();
    document.querySelector("#code").focus();
  }
  if (a?.dataset.action === "google") {
    if (state.scenario === "google-email") {
      state.scenario = "normal";
      go("contact");
    } else if (state.scenario === "google-link") {
      state.scenario = "normal";
      go("link");
    } else if (state.scenario === "error") {
      state.scenario = "normal";
      const box = main.querySelector(".summary");
      box.className = "summary notice error";
      box.textContent = t("genericError");
      box.hidden = false;
      box.focus();
    } else {
      state.signed = true;
      state.role = "member";
      state.email = demo.email;
      state.message = t("demoGoogle");
      go("profile");
    }
  }
  if (a?.dataset.action === "resend") {
    if (state.scenario === "error") {
      state.scenario = "normal";
      const box = main.querySelector(".summary");
      box.className = "summary notice error";
      box.textContent = t("genericError");
      box.hidden = false;
      box.setAttribute("role", "alert");
      return;
    }
    state.cooldown = Date.now() + demo.cooldownMs;
    updateCooldown();
    const box = main.querySelector(".summary");
    box.className = "summary notice success";
    box.textContent = t("sent");
    box.hidden = false;
    box.setAttribute("role", "status");
  }
  if (a?.dataset.action === "save") {
    if (state.scenario === "error") {
      state.scenario = "normal";
      document.querySelector("#tag-error").textContent = t("genericError");
      return;
    }
    state.saved = [...state.tags];
    state.message = t("saved");
    render();
  }
  if (a?.dataset.action === "discard") {
    state.tags = [...state.saved];
    state.message = "";
    render();
  }
  const remove = event.target.closest("[data-remove]");
  if (remove) {
    state.tags.splice(Number(remove.dataset.remove), 1);
    state.message = "";
    render();
    document.querySelector("#tag").focus();
  }
  const toggle = event.target.closest(".toggle-password");
  if (toggle) {
    const input = toggle.parentElement.querySelector("input");
    input.type = input.type === "password" ? "text" : "password";
    toggle.innerHTML =
      input.type === "password"
        ? '<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7S2 12 2 12Z"/><circle cx="12" cy="12" r="3"/></svg>'
        : '<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 3l18 18M10.6 10.6a2 2 0 0 0 2.8 2.8M9.9 5.2A11 11 0 0 1 12 5c6.5 0 10 7 10 7a15.4 15.4 0 0 1-3 3.8M6.6 6.6A16.3 16.3 0 0 0 2 12s3.5 7 10 7a10.6 10.6 0 0 0 5.4-1.6"/></svg>';
    toggle.setAttribute(
      "aria-label",
      t(input.type === "password" ? "show" : "hide") +
        " " +
        t(input.id === "newPassword" ? "newPassword" : "password"),
    );
  }
  if (event.target.closest("[data-linking]")) state.linking = true;
  const loc = event.target.closest("[data-locale]");
  if (loc) {
    const values = Array.from(main.querySelectorAll("input")).map((input) => ({
      id: input.id,
      value: input.value,
    }));
    locale = loc.dataset.locale;
    localStorage.setItem("tripmind-locale", locale);
    loc.closest("details").open = false;
    render();
    values.forEach(({ id, value }) => {
      const input = document.getElementById(id);
      if (input) input.value = value;
    });
    document.querySelector("#locale-trigger").focus();
  }
  const theme = event.target.closest("button[data-theme]");
  if (theme) {
    document.documentElement.dataset.theme = theme.dataset.theme;
    localStorage.setItem("tripmind-theme", theme.dataset.theme);
    theme.closest("details").open = false;
    const themes = {
      system: t("themeSystem"),
      light: t("themeLight"),
      dark: t("themeDark"),
    };
    document.querySelector("#theme-trigger span").textContent =
      themes[theme.dataset.theme];
    document
      .querySelector("#theme-trigger")
      .setAttribute(
        "aria-label",
        t("theme") +
          ": " +
          document.querySelector("#theme-trigger span").textContent,
      );
    document.querySelectorAll("button[data-theme]").forEach((option) => {
      const selected = option.dataset.theme === theme.dataset.theme;
      option.querySelector("span").textContent = selected ? "✓" : "";
      option.setAttribute("aria-pressed", String(selected));
    });
    document.querySelector("#theme-trigger").focus();
  }
  const scenario = event.target.closest("[data-scenario]");
  if (scenario) {
    state.scenario = scenario.dataset.scenario;
    document.querySelector("#scenario-status").textContent =
      t("selectedScenario") + ": " + scenario.textContent.trim();
    document.querySelector("#demo-panel").hidden = true;
    document
      .querySelector("#demo-toggle")
      .setAttribute("aria-expanded", "false");
    document.querySelector("#demo-toggle").focus();
  }
  const demoRoute = event.target.closest("[data-demo-route]");
  if (demoRoute) {
    document.querySelector("#demo-panel").hidden = true;
    document
      .querySelector("#demo-toggle")
      .setAttribute("aria-expanded", "false");
    go(demoRoute.dataset.demoRoute);
  }
  if (event.target.closest("#demo-toggle")) {
    const panel = document.querySelector("#demo-panel");
    panel.hidden = !panel.hidden;
    document
      .querySelector("#demo-toggle")
      .setAttribute("aria-expanded", String(!panel.hidden));
  }
  if (event.target.closest("#reset")) {
    sessionStorage.removeItem("tripmind-demo-registration");
    state = createInitialState();
    document.querySelector("#demo-panel").hidden = true;
    document
      .querySelector("#demo-toggle")
      .setAttribute("aria-expanded", "false");
    go("signin");
  }
  if (event.target.closest("#logout")) {
    state.signed = false;
    state.tags = [];
    state.saved = [];
    state.password = "";
    state.message = t("signedOut");
    document.querySelector("#account-menu").open = false;
    go("signin");
  }
});
document.addEventListener("keydown", (event) => {
  const tab = event.target.closest("[data-profile-tab]");
  if (tab && ["ArrowUp", "ArrowDown", "Home", "End"].includes(event.key)) {
    event.preventDefault();
    const next =
      event.key === "Home"
        ? "account"
        : event.key === "End"
          ? "interests"
          : tab.dataset.profileTab === "account"
            ? "interests"
            : "account";
    selectProfileTab(next);
    document.querySelector("#tab-" + next).focus();
  }
  if (event.key === "Escape") {
    document.querySelectorAll("details[open]").forEach((el) => {
      el.open = false;
      el.querySelector("summary").focus();
    });
    const panel = document.querySelector("#demo-panel");
    if (!panel.hidden) {
      panel.hidden = true;
      document
        .querySelector("#demo-toggle")
        .setAttribute("aria-expanded", "false");
      document.querySelector("#demo-toggle").focus();
    }
  }
});
function selectProfileTab(key) {
  state.profileTab = key;
  for (const tab of document.querySelectorAll("[data-profile-tab]")) {
    const selected = tab.dataset.profileTab === key;
    tab.setAttribute("aria-selected", String(selected));
    tab.tabIndex = selected ? 0 : -1;
    document.getElementById(tab.getAttribute("aria-controls")).hidden =
      !selected;
  }
}
window.addEventListener("hashchange", () => {
  render();
  const heading = document.querySelector("#screen-title");
  heading.setAttribute("tabindex", "-1");
  heading.focus({ preventScroll: true });
  window.scrollTo(0, 0);
});
render();
