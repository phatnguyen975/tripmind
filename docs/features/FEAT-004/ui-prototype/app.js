// FEAT-004 prototype: Manual Mode planning sessions, the schedule editor, the
// spending review, Save and saved schedules. Design-time demonstration only;
// the service is simulated in the browser.
import { createService, addDays, localDate } from "./data/service.js";
import { words } from "./data/messages.js";
import { ids, SAIGON } from "./data/fixtures.js";
import { typeLabelsEn } from "../../FEAT-002/ui-prototype/data/messages.js";

const service = createService();
const SESSION = "tripmind-004-session";
const NOTICE = "tripmind-004-notice";
const main = document.querySelector("#main");
const announcer = document.querySelector("#announcer");
const dialog = document.querySelector("#dialog");

let locale = localStorage.getItem("tripmind-locale") === "en" ? "en" : "vi";
let session = sessionStorage.getItem(SESSION);
let lastTrigger = null;
service.setLocale(locale);

// ---------- Helpers ----------

const t = (key, values = {}) =>
  String(words[locale][key] ?? key).replace(
    /\{(\w+)\}/g,
    (_, k) => values[k] ?? "",
  );
const esc = (value) =>
  String(value ?? "").replace(/[&<>"']/g, (c) => `&#${c.charCodeAt(0)};`);
const tag = () => (locale === "vi" ? "vi-VN" : "en-GB");
const zone = { timeZone: "Asia/Ho_Chi_Minh" };
const fmtDay = (date, opts = { dateStyle: "medium" }) =>
  new Intl.DateTimeFormat(tag(), { ...opts, timeZone: "UTC" }).format(
    new Date(`${date}T00:00:00Z`),
  );
const fmtWhen = (iso) =>
  new Intl.DateTimeFormat(tag(), {
    ...zone,
    dateStyle: "medium",
    timeStyle: "short",
  }).format(new Date(iso));
const fmtClock = (iso) =>
  new Intl.DateTimeFormat(tag(), { ...zone, timeStyle: "short" }).format(
    new Date(iso),
  );
const vnd = (n) =>
  new Intl.NumberFormat(tag(), {
    style: "currency",
    currency: "VND",
    maximumFractionDigits: 0,
  }).format(n);
const hhmm = (minute) => {
  const m = ((minute % 1440) + 1440) % 1440;
  return `${String(Math.floor(m / 60)).padStart(2, "0")}:${String(m % 60).padStart(2, "0")}`;
};
const clockText = (minute) =>
  `${hhmm(minute)}${minute >= 1440 ? ` ${t("plusDay")}` : ""}`;
const toMinute = (value) => {
  const [h, m] = value.split(":").map(Number);
  return h * 60 + m;
};
const placeName = (p) => (locale === "en" ? (p.nameEn ?? p.nameVi) : p.nameVi);
const typeLabel = (p) =>
  locale === "en" ? (typeLabelsEn[p.type] ?? p.type) : p.typeVi;
const account = () => (session ? service.state.accounts[session] : null);
const isMember = () => account()?.role === "member";
const api = (name, ...args) => service.call(name, session, ...args);
const icon = (paths) =>
  `<svg class="icon" aria-hidden="true" viewBox="0 0 24 24">${paths}</svg>`;
const BACK = icon('<path d="m15 18-6-6 6-6" />');
const CLOSE = icon('<path d="M18 6 6 18M6 6l12 12" />');
const UP = icon('<path d="m18 15-6-6-6 6" />');
const DOWN = icon('<path d="m6 9 6 6 6-6" />');
const GRIP = icon(
  '<circle cx="9" cy="6" r="1"/><circle cx="15" cy="6" r="1"/><circle cx="9" cy="12" r="1"/><circle cx="15" cy="12" r="1"/><circle cx="9" cy="18" r="1"/><circle cx="15" cy="18" r="1"/>',
);
const PLUS = icon('<path d="M12 5v14M5 12h14" />');
const TRASH = icon('<path d="M3 6h18M8 6V4h8v2M19 6l-1 14H6L5 6" />');

function announce(message) {
  announcer.textContent = "";
  setTimeout(() => (announcer.textContent = message), 50);
}
function setTitle(title) {
  document.title = `${title} · TripMind`;
}
// The first render leaves focus at the document start so the skip link comes
// first; later route changes move focus to the new page heading.
let initialRender = true;
function focusHeading() {
  const h1 = main.querySelector("h1");
  if (h1) h1.tabIndex = -1;
  if (initialRender) {
    initialRender = false;
    return;
  }
  h1?.focus();
}
function go(hash) {
  if (location.hash === hash) route();
  else location.hash = hash;
}
function expireSession() {
  service.state.mode = "normal";
  session = null;
  sessionStorage.removeItem(SESSION);
  announce(t("sessionExpired"));
  renderHeader();
  go("#/sign-in");
}
// Shared handling for access and server problems. Returns true when handled.
function handleCommon(res, retry) {
  if (res.status === 401) {
    expireSession();
    return true;
  }
  if (res.status === 403) {
    statePage({ title: t("ineligibleTitle"), body: t("ineligibleBody") });
    return true;
  }
  if (res.status === 500 && retry) {
    retryPage(t("serverErrorTitle"), t("serverErrorBody"), retry);
    return true;
  }
  return false;
}

// ---------- Dialog ----------

let lastTriggerKey = null;
// Where focus goes after the dialog closes, when not the trigger.
let focusAfterClose = null;
function openDialog({ title, body = "", html = "", actions, onOpen }) {
  // A follow-up dialog, such as a changed estimate, keeps the first trigger.
  if (!dialog.open) {
    lastTrigger = document.activeElement;
    lastTriggerKey = lastTrigger?.dataset?.key ?? null;
  }
  dialog.innerHTML = `<div class="dialog-head"><h2 id="dialog-title">${esc(title)}</h2>
      <button class="close icon-button" data-close aria-label="${t("close")}">${CLOSE}</button></div>
    <div class="dialog-body">${body ? `<p>${esc(body)}</p>` : ""}${html}</div>
    <div class="dialog-actions">${actions
      .map(
        (a, i) =>
          `<button data-action="${i}" class="${a.primary ? "primary" : ""} ${a.destructive ? "destructive" : ""}">${esc(a.label)}</button>`,
      )
      .join("")}</div>`;
  dialog.querySelector("[data-close]").onclick = () => dialog.close();
  actions.forEach((a, i) => {
    dialog.querySelector(`[data-action="${i}"]`).onclick = () => {
      if (!a.keepOpen) dialog.close();
      a.onClick?.();
    };
  });
  if (!dialog.open) dialog.showModal();
  onOpen?.();
  if (!onOpen) dialog.querySelector(".primary")?.focus();
}
dialog.addEventListener("close", () => {
  dialog.innerHTML = "";
  if (focusAfterClose) {
    const target = main.querySelector(focusAfterClose);
    focusAfterClose = null;
    if (target) return target.focus();
  }
  // A re-render may have replaced the trigger; find its successor by key.
  const successor = lastTriggerKey
    ? main.querySelector(`[data-key="${lastTriggerKey}"]`)
    : null;
  if (lastTrigger?.isConnected) lastTrigger.focus();
  else if (successor) successor.focus();
  else main.querySelector("h1")?.focus();
});

// ---------- Header ----------

function renderHeader() {
  document.documentElement.lang = locale;
  document
    .querySelectorAll("[data-t]")
    .forEach((el) => (el.textContent = t(el.dataset.t)));
  document.querySelector("#site-nav").setAttribute("aria-label", t("mainNav"));
  document
    .querySelectorAll(".member-only")
    .forEach((el) => (el.hidden = !isMember()));
  const path = location.hash.split("?")[0];
  document.querySelectorAll("[data-nav]").forEach((a) => {
    const current =
      (a.dataset.nav === "plans" &&
        (path.startsWith("#/plans") || path.startsWith("#/schedules"))) ||
      (a.dataset.nav === "groups" && path.startsWith("#/groups"));
    if (current) a.setAttribute("aria-current", "page");
    else a.removeAttribute("aria-current");
  });
  const localeLabel = locale === "vi" ? "Tiếng Việt" : "English";
  document.querySelector("#locale-value").textContent = localeLabel;
  document
    .querySelector("#locale-trigger")
    .setAttribute("aria-label", `${t("language")}: ${localeLabel}`);
  document
    .querySelectorAll("[data-locale]")
    .forEach((b) =>
      b.setAttribute("aria-pressed", b.dataset.locale === locale),
    );
  const theme = document.documentElement.dataset.theme;
  const themeLabel = t(
    { system: "themeSystem", light: "themeLight", dark: "themeDark" }[theme],
  );
  document.querySelector("#theme-value").textContent = themeLabel;
  document
    .querySelector("#theme-trigger")
    .setAttribute("aria-label", `${t("theme")}: ${themeLabel}`);
  document
    .querySelectorAll("[data-theme-choice]")
    .forEach((b) =>
      b.setAttribute("aria-pressed", b.dataset.themeChoice === theme),
    );
  const slot = document.querySelector("#account");
  const acc = account();
  slot.innerHTML = acc
    ? `<details class="account-menu"><summary aria-label="${esc(t("accountMenu", { name: acc.name }))}">
         <span class="avatar">${esc(acc.name[0])}</span></summary>
         <div class="menu"><div class="menu-name">${esc(acc.name)}</div>
         <a class="menu-item" href="#/account">${t("account")}</a>
         <button id="sign-out">${t("signOut")}</button></div></details>`
    : `<a class="button" href="#/sign-in">${t("signIn")}</a>`;
  slot.querySelector("#sign-out")?.addEventListener("click", () => {
    session = null;
    sessionStorage.removeItem(SESSION);
    go("#/plans");
  });
}

document.querySelectorAll("[data-locale]").forEach((b) =>
  b.addEventListener("click", () => {
    locale = b.dataset.locale;
    localStorage.setItem("tripmind-locale", locale);
    service.setLocale(locale);
    b.closest("details").open = false;
    route();
  }),
);
document.querySelectorAll("[data-theme-choice]").forEach((b) =>
  b.addEventListener("click", () => {
    document.documentElement.dataset.theme = b.dataset.themeChoice;
    localStorage.setItem("tripmind-theme", b.dataset.themeChoice);
    b.closest("details").open = false;
    renderHeader();
  }),
);
document.addEventListener("keydown", (e) => {
  if (e.key !== "Escape") return;
  const open =
    document.querySelector("header details[open]") ||
    main.querySelector("details.menu-details[open]");
  if (open) {
    open.open = false;
    open.querySelector("summary").focus();
  }
});

// ---------- Shared views ----------

const loading = () =>
  `<p class="feedback loading" role="status"><span class="spinner" aria-hidden="true"></span>${t("loading")}</p>`;

function statePage({ title, body, actions = "" }) {
  setTitle(title);
  main.innerHTML = `<section class="state panel"><h1>${esc(title)}</h1><p>${esc(body)}</p>
    <div class="actions">${actions}</div></section>`;
  focusHeading();
}
function retryPage(title, body, retry) {
  statePage({
    title,
    body,
    actions: `<button class="primary" id="retry">${t("tryAgain")}</button>`,
  });
  main.querySelector("#retry").onclick = retry;
}
function needMember() {
  if (!session) {
    statePage({
      title: t("signInNeededTitle"),
      body: t("signInNeededBody"),
      actions: `<a class="button primary" href="#/sign-in">${t("signIn")}</a>`,
    });
    return false;
  }
  if (!isMember()) {
    statePage({ title: t("ineligibleTitle"), body: t("ineligibleBody") });
    return false;
  }
  return true;
}
const scopeChip = (scope, group) =>
  `<span class="chip neutral">${esc(scope === "group" ? t("groupScope", { name: group.name }) : t("individual"))}</span>`;
const dateRange = (start, end) =>
  start === end ? fmtDay(start) : `${fmtDay(start)} – ${fmtDay(end)}`;
const budgetChip = (status) =>
  status
    ? `<span class="chip ${status.state === "overBudget" ? "rejected" : "approved"}">${t(status.state)}</span>`
    : "";
function takeNotice() {
  const n = sessionStorage.getItem(NOTICE);
  sessionStorage.removeItem(NOTICE);
  return n;
}

// ---------- My plans ----------

async function plansPage(tab, groupFilter) {
  if (!needMember()) return;
  setTitle(t("plansTitle"));
  const tabLink = (name, label) =>
    `<a href="#/plans?tab=${name}" ${tab === name ? 'aria-current="page"' : ""}>${label}</a>`;
  main.innerHTML = `<div class="page-head"><h1>${t("plansTitle")}</h1><p class="intro">${t("plansIntro")}</p>
      <a class="button primary" href="#/plans/new">${PLUS}${t("newPlan")}</a></div>
    <nav class="tabs" aria-label="${t("plansTitle")}">${tabLink("drafts", t("tabDrafts"))}${tabLink("saved", t("tabSaved"))}</nav>
    <div id="notice"></div><div id="tab-body">${loading()}</div>`;
  focusHeading();
  const notice = takeNotice();
  if (notice) {
    main.querySelector("#notice").innerHTML =
      `<p class="feedback success" role="status">${esc(notice)}</p>`;
  }
  if (tab === "saved") await savedTab(groupFilter);
  else await draftsTab();
}

async function draftsTab() {
  const body = main.querySelector("#tab-body");
  const res = await api("listSessions");
  if (handleCommon(res, draftsTab)) return;
  const items = res.body.items;
  if (!items.length) {
    body.innerHTML = `<section class="panel state"><h2>${t("draftsEmptyTitle")}</h2><p>${t("draftsEmptyBody")}</p>
      <a class="button primary" href="#/plans/new">${t("newPlan")}</a></section>`;
    return;
  }
  body.innerHTML = `<p class="muted">${t("draftLimit", { count: items.length })}</p>
    <ul class="plan-list">${items
      .map(
        (s) => `<li class="plan-card" data-session="${s.sessionId}">
        <h2>${esc(dateRange(s.startDate, s.endDate))}</h2>
        <p class="chips">${scopeChip(s.scope, s.group)}</p>
        <p class="muted">${t("updatedAt", { when: fmtWhen(s.updatedAt) })}</p>
        <div class="actions"><a class="button primary" href="#/plans/${s.sessionId}">${t("resume")}<span class="sr-only"> ${esc(dateRange(s.startDate, s.endDate))}</span></a>
        <button data-cancel="${s.sessionId}">${t("cancelDraft")}<span class="sr-only"> ${esc(dateRange(s.startDate, s.endDate))}</span></button></div></li>`,
      )
      .join("")}</ul>`;
  body.querySelectorAll("[data-cancel]").forEach((b) =>
    b.addEventListener("click", () =>
      openDialog({
        title: t("cancelDraftTitle"),
        body: t("cancelDraftBody"),
        actions: [
          { label: t("cancel") },
          {
            label: t("cancelDraft"),
            primary: true,
            onClick: async () => {
              const res = await api("cancel", b.dataset.cancel);
              if (handleCommon(res)) return;
              announce(
                res.status === 409 ? t("alreadyClosed") : t("draftCancelled"),
              );
              const next =
                b.closest("li").nextElementSibling ??
                b.closest("li").previousElementSibling;
              const nextId = next?.dataset.session;
              await draftsTab();
              (nextId
                ? main.querySelector(`[data-cancel="${nextId}"]`)
                : main.querySelector("#tab-body a, #tab-body button")
              )?.focus();
            },
          },
        ],
      }),
    ),
  );
}

async function savedTab(groupFilter) {
  const body = main.querySelector("#tab-body");
  const [res, groups] = await Promise.all([
    api("listSchedules", groupFilter),
    api("myGroups"),
  ]);
  if (handleCommon(res, () => savedTab(groupFilter))) return;
  if (res.status === 400) {
    body.innerHTML = `<p class="feedback error" role="alert">${t("invalidFilter")}
      <a href="#/plans?tab=saved">${t("allSchedules")}</a></p>`;
    return;
  }
  const filter =
    groups.status === 200 && groups.body.items.length
      ? `<div class="filter-row" role="group" aria-label="${t("filterGroup")}">
        <a class="button" href="#/plans?tab=saved" ${groupFilter ? "" : 'aria-current="page"'}>${t("allSchedules")}</a>
        ${groups.body.items
          .map(
            (g) =>
              `<a class="button" href="#/plans?tab=saved&group=${g.groupId}" ${groupFilter === g.groupId ? 'aria-current="page"' : ""}>${esc(g.name)}</a>`,
          )
          .join("")}</div>`
      : "";
  const items = res.body.items;
  body.innerHTML = `${filter}${
    items.length
      ? `<ul class="plan-list">${items
          .map(
            (s) => `<li class="plan-card">
        <h2><a href="#/schedules/${s.scheduleId}">${esc(dateRange(s.startDate, s.endDate))}</a></h2>
        <p class="chips">${scopeChip(s.scope, s.group)}${budgetChip(s.budgetStatus)}</p>
        <p class="muted">${t("savedAtBy", { when: fmtWhen(s.savedAt), name: s.creatorDisplayName })}</p></li>`,
          )
          .join("")}</ul>`
      : `<section class="panel state"><h2>${t("savedEmptyTitle")}</h2><p>${groupFilter ? t("savedEmptyGroup") : t("savedEmptyBody")}</p></section>`
  }`;
}

// Trip dates and daily hours, shared by the start form and Edit details.
function windowEditor(prefix, { start, count, days }) {
  const same =
    !days ||
    days.every(
      (d) =>
        d.opensAtMinute === days[0].opensAtMinute &&
        d.closesAtMinute === days[0].closesAtMinute,
    );
  const first = days?.[0] ?? { opensAtMinute: 480, closesAtMinute: 1260 };
  return `<div class="window-row">
      <div class="field"><label for="${prefix}-start">${t("startDate")}</label>
        <input id="${prefix}-start" type="date" value="${start}" aria-describedby="${prefix}-start-error" />
        <p class="field-error" id="${prefix}-start-error"></p></div>
      <div class="field"><label for="${prefix}-count">${t("dayCount")}</label>
        <input id="${prefix}-count" type="number" min="1" max="7" step="1" value="${count}" aria-describedby="${prefix}-count-hint ${prefix}-count-error" />
        <p class="hint" id="${prefix}-count-hint">${t("dayCountHint")}</p>
        <p class="field-error" id="${prefix}-count-error"></p></div>
    </div>
    <fieldset class="day-windows"><legend>${t("dailyHours")}</legend>
      <label class="choice"><input id="${prefix}-same" type="checkbox" ${same ? "checked" : ""} /> ${t("sameHours")}</label>
      <div class="window-row" id="${prefix}-same-row" ${same ? "" : "hidden"}>
        ${windowFields(`${prefix}-all`, first)}
      </div>
      <div class="day-windows" id="${prefix}-rows" ${same ? "hidden" : ""}></div>
      <p class="field-error" id="${prefix}-window-error"></p>
    </fieldset>`;
}
const windowFields = (id, w) => `
  <div class="field"><label for="${id}-opens">${t("opensAt")}</label><input id="${id}-opens" type="time" value="${hhmm(w.opensAtMinute)}" /></div>
  <div class="field"><label for="${id}-closes">${t("closesAt")}</label><input id="${id}-closes" type="time" value="${hhmm(w.closesAtMinute)}" aria-describedby="${id.split("-")[0]}-window-error" /></div>
  <label class="choice"><input id="${id}-next" type="checkbox" ${w.closesAtMinute > 1440 ? "checked" : ""} /> ${t("nextDay")}</label>`;
function wireWindowEditor(root, prefix, days) {
  const known = new Map((days ?? []).map((d) => [d.date, d]));
  const rows = root.querySelector(`#${prefix}-rows`);
  const draw = () => {
    const start = root.querySelector(`#${prefix}-start`).value;
    const count = Number(root.querySelector(`#${prefix}-count`).value);
    if (!start || !(count >= 1 && count <= 7)) return;
    // Keep what the user already typed for dates that stay.
    for (const row of rows.querySelectorAll("[data-date]")) {
      const id = row.dataset.id;
      known.set(row.dataset.date, readWindow(root, id, row.dataset.date));
    }
    rows.innerHTML = Array.from({ length: count }, (_, i) => {
      const date = addDays(start, i);
      const w = known.get(date) ??
        known.values().next().value ?? {
          opensAtMinute: 480,
          closesAtMinute: 1260,
        };
      return `<fieldset class="window-row" data-date="${date}" data-id="${prefix}-d${i}">
        <legend>${esc(t("dayLabel", { n: i + 1, date: fmtDay(date) }))}</legend>
        ${windowFields(`${prefix}-d${i}`, w)}</fieldset>`;
    }).join("");
  };
  root.querySelector(`#${prefix}-same`).addEventListener("change", (e) => {
    root.querySelector(`#${prefix}-same-row`).hidden = !e.target.checked;
    rows.hidden = e.target.checked;
    if (!e.target.checked) draw();
  });
  root
    .querySelector(`#${prefix}-start`)
    .addEventListener("change", () => !rows.hidden && draw());
  root
    .querySelector(`#${prefix}-count`)
    .addEventListener("change", () => !rows.hidden && draw());
  if (!rows.hidden) draw();
}
function readWindow(root, id, date) {
  const opens = toMinute(root.querySelector(`#${id}-opens`).value || "08:00");
  let closes = toMinute(root.querySelector(`#${id}-closes`).value || "21:00");
  if (root.querySelector(`#${id}-next`).checked) closes += 1440;
  return { date, opensAtMinute: opens, closesAtMinute: closes };
}
function readWindows(root, prefix) {
  const start = root.querySelector(`#${prefix}-start`).value;
  const count = Number(root.querySelector(`#${prefix}-count`).value);
  if (!start || !Number.isInteger(count) || count < 1 || count > 8) return [];
  const same = root.querySelector(`#${prefix}-same`).checked;
  return Array.from({ length: count }, (_, i) =>
    readWindow(
      root,
      same ? `${prefix}-all` : `${prefix}-d${i}`,
      addDays(start, i),
    ),
  );
}
// Field id for a days pointer, for error placement.
function windowFieldFor(root, prefix, pointer) {
  if (pointer === "/days/0/date") return `${prefix}-start`;
  if (pointer === "/days") return `${prefix}-count`;
  const i = pointer.match(/^\/days\/(\d+)\//)?.[1];
  if (i === undefined) return null;
  return root.querySelector(`#${prefix}-same`).checked
    ? `${prefix}-all-closes`
    : `${prefix}-d${i}-closes`;
}
const placeRadios = (name, current) =>
  service.placeIds
    .map((id) => {
      const p = service.place(id);
      return `<label class="choice"><input type="radio" name="${name}" value="${id}" ${id === current ? "checked" : ""} />
        <span>${esc(placeName(p))} <small>· ${esc(p.district)}</small></span></label>`;
    })
    .join("");

// ---------- Start form ----------

async function newPlanPage(params) {
  if (!needMember()) return;
  setTitle(t("newTitle"));
  main.innerHTML = loading();
  const groupsRes = await api("myGroups");
  if (handleCommon(groupsRes, () => newPlanPage(params))) return;
  const groups = groupsRes.body.items;
  const preset = params.get("group");
  const scope =
    preset && groups.some((g) => g.groupId === preset) ? "group" : "individual";
  const start = addDays(localDate(service.state.clock), 4);
  main.innerHTML = `<div class="form-page"><a class="back" href="#/plans">${BACK}${t("backToPlans")}</a>
    <div class="page-head"><h1>${t("newTitle")}</h1><p class="intro">${t("newIntro")}</p></div>
    <div id="form-feedback"></div>
    <form class="panel form-stack" id="new-plan" novalidate>
      <fieldset><legend>${t("scopeLegend")}</legend><div class="choices">
        <label class="choice"><input type="radio" name="scope" value="individual" ${scope === "individual" ? "checked" : ""} /> ${t("scopeIndividual")}</label>
        <label class="choice"><input type="radio" name="scope" value="group" ${scope === "group" ? "checked" : ""} ${groups.length ? "" : "disabled"} /> ${t("scopeGroup")}</label>
      </div></fieldset>
      <fieldset id="group-field" ${scope === "group" ? "" : "hidden"}><legend>${t("groupLegend")}</legend>
        <p class="hint">${t("groupHint")}</p>
        <div class="choices">${
          groups.length
            ? groups
                .map(
                  (
                    g,
                    i,
                  ) => `<label class="choice"><input type="radio" name="groupId" value="${g.groupId}"
                ${(preset ? preset === g.groupId : i === 0) ? "checked" : ""} />
                <span>${esc(g.name)} <small>· ${g.budgetVnd === null ? t("groupNoBudget") : t("groupBudget", { amount: vnd(g.budgetVnd) })}</small></span></label>`,
                )
                .join("")
            : `<p>${t("noGroups")}</p>`
        }</div></fieldset>
      ${windowEditor("new", { start, count: 2 })}
      <fieldset><legend>${t("startingPlace")}</legend><p class="hint">${t("startingPlaceHint")}</p>
        <div class="choices">${placeRadios("startingPlaceId", "p017")}</div></fieldset>
      <div class="field" id="budget-field" ${scope === "group" ? "hidden" : ""}><label for="budget">${t("budget")}</label>
        <input id="budget" inputmode="numeric" value="1000000" aria-describedby="budget-hint budget-error" />
        <p class="hint" id="budget-hint">${t("budgetHint")}</p>
        <p class="field-error" id="budget-error"></p></div>
      <div class="actions"><button class="primary" type="submit">${t("startPlan")}</button></div>
    </form></div>`;
  focusHeading();
  const form = main.querySelector("#new-plan");
  wireWindowEditor(form, "new");
  form.querySelectorAll('[name="scope"]').forEach((r) =>
    r.addEventListener("change", () => {
      const group = form.scope.value === "group";
      form.querySelector("#group-field").hidden = !group;
      form.querySelector("#budget-field").hidden = group;
    }),
  );
  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    form.querySelectorAll(".field-error").forEach((p) => (p.textContent = ""));
    form
      .querySelectorAll("[aria-invalid]")
      .forEach((i) => i.removeAttribute("aria-invalid"));
    const days = readWindows(form, "new");
    const body = {
      scope: form.scope.value,
      days,
      startingPlaceId: form.startingPlaceId.value,
    };
    if (body.scope === "group") body.groupId = form.groupId?.value;
    else
      body.individualBudgetVnd = Number(
        form.querySelector("#budget").value.replace(/[.,\s]/g, ""),
      );
    const button = form.querySelector('[type="submit"]');
    button.disabled = true;
    const res = await api("startSession", body);
    button.disabled = false;
    const feedback = main.querySelector("#form-feedback");
    if (handleCommon(res, null)) return;
    if (res.status === 201) return go(`#/plans/${res.body.sessionId}`);
    if (res.status === 422) {
      const errors = res.body.errors;
      for (const err of errors) {
        const id = err.pointer.startsWith("/days")
          ? windowFieldFor(form, "new", err.pointer)
          : err.pointer === "/individualBudgetVnd"
            ? "budget"
            : null;
        const input = id ? form.querySelector(`#${id}`) : null;
        input?.setAttribute("aria-invalid", "true");
        const slot = !id
          ? null
          : id.endsWith("-closes")
            ? form.querySelector("#new-window-error")
            : form.querySelector(`#${id}-error`);
        if (slot) slot.textContent = err.message;
      }
      feedback.innerHTML = `<div class="feedback error" role="alert"><p>${t("fixErrors", { count: errors.length })}</p>
        <ul>${errors.map((e) => `<li>${esc(e.message)}</li>`).join("")}</ul></div>`;
      form.querySelector('[aria-invalid="true"]')?.focus();
      return;
    }
    const message =
      res.status === 409 && res.body.type.endsWith("group-budget-required")
        ? t("groupBudgetRequired")
        : res.status === 409
          ? t("sessionLimit")
          : res.status === 503
            ? t("unavailableNotice")
            : res.body.detail;
    feedback.innerHTML = `<p class="feedback error" role="alert">${esc(message)}</p>`;
  });
}

// ---------- Planner ----------

const planner = {
  session: null,
  busy: false,
  stale: null,
  notice: null,
  savedAt: null,
};
const toWork = (draft) =>
  draft.itinerary.map((d) => ({
    date: d.date,
    stops: d.stops.map((s) => ({
      stopId: s.stopId,
      placeId: s.place.placeId,
      startMinute: s.startMinute,
      endMinute: s.endMinute,
      selections: s.selections.map((x) => ({
        participantId: x.participantId,
        optionIds: x.options.map((o) => o.optionId),
      })),
    })),
  }));

async function plannerPage(id) {
  if (!needMember()) return;
  setTitle(t("plannerTitle"));
  main.innerHTML = loading();
  const res = await api("getSession", id);
  if (handleCommon(res, () => plannerPage(id))) return;
  if (res.status === 404)
    return statePage({
      title: t("notFoundTitle"),
      body: t("notFoundSession"),
      actions: `<a class="button" href="#/plans">${t("backToPlans")}</a>`,
    });
  Object.assign(planner, {
    session: res.body,
    busy: false,
    stale: null,
    notice: null,
    savedAt: res.body.updatedAt,
  });
  renderPlanner();
  focusHeading();
}

// Stores the whole draft. Controls stay inert while a write is in flight, so
// at most one revision-checked write runs at a time.
// focusAt names a stop by date and position, for controls whose stop gets a
// new identity in the response, such as after changing its place.
async function storeDraft(work, { focusKey, focusAt, message } = {}) {
  // A second event from the same edit must not start a competing write.
  if (planner.busy) return;
  planner.busy = true;
  renderPlanner({ focusKey, keepFocus: true });
  const res = await api("putDraft", planner.session.sessionId, {
    draftRevision: planner.session.draft.draftRevision,
    itinerary: work,
  });
  planner.busy = false;
  if (handleCommon(res)) return;
  if (res.status === 200) {
    planner.session = res.body;
    planner.savedAt = res.body.updatedAt;
    planner.notice = null;
    const moved = focusAt
      ? res.body.draft.itinerary.find((d) => d.date === focusAt.date)?.stops[
          focusAt.index
        ]
      : null;
    renderPlanner({
      focusKey: moved ? `${focusAt.control}-${moved.stopId}` : focusKey,
    });
    if (message) announce(message);
    return;
  }
  if (res.status === 409 && res.body.type.endsWith("planning-revision-stale")) {
    planner.stale = res.body;
  } else if (res.status === 409) {
    planner.session.state = res.body.state;
    planner.session.scheduleId = res.body.scheduleId;
  } else if (res.status === 422) {
    planner.notice = {
      kind: "error",
      text: res.body.errors.map((e) => e.message).join(" "),
    };
  } else if (res.status === 503) {
    planner.notice = { kind: "error", text: t("unavailableNotice") };
  } else {
    planner.notice = {
      kind: "error",
      text: res.body.detail ?? t("serverErrorBody"),
      retry: () => storeDraft(work, { focusKey, message }),
    };
  }
  renderPlanner({ focusKey: planner.stale ? "load-latest" : "notice-retry" });
}

async function patchInputs(changes, focusKey) {
  if (planner.busy) return false;
  planner.busy = true;
  renderPlanner({ focusKey, keepFocus: true });
  const res = await api("patchSession", planner.session.sessionId, {
    inputRevision: planner.session.inputRevision,
    ...changes,
  });
  planner.busy = false;
  if (handleCommon(res)) return false;
  if (res.status === 200) {
    planner.session = res.body;
    planner.savedAt = res.body.updatedAt;
    planner.notice = null;
    renderPlanner({ focusKey });
    return true;
  }
  if (res.status === 409 && res.body.type.endsWith("planning-revision-stale"))
    planner.stale = res.body;
  else if (res.status === 422) return res.body.errors;
  else if (res.status === 503)
    planner.notice = { kind: "error", text: t("unavailableNotice") };
  else
    planner.notice = {
      kind: "error",
      text: res.body.detail ?? t("serverErrorBody"),
    };
  renderPlanner({ focusKey: planner.stale ? "load-latest" : focusKey });
  return false;
}

function renderPlanner({ focusKey, keepFocus } = {}) {
  const s = planner.session;
  const ev = s.evaluation;
  const open = s.state === "open";
  const inputs = s.inputs;
  const tripDates = inputs.days.map((d) => d.date);
  const work = toWork(s.draft);
  const dates = [...new Set([...tripDates, ...work.map((d) => d.date)])].sort();
  const issuesFor = (stopId) =>
    (ev?.violations ?? []).filter((v) => v.stopId === stopId);
  const warningsFor = (stopId) =>
    (ev?.warnings ?? []).filter((v) => v.stopId === stopId);
  const participants = inputs.participants;
  const inert = planner.busy || !open || planner.stale ? "disabled" : "";
  const statusLine = planner.busy
    ? t("draftStatusSaving")
    : planner.notice?.kind === "error"
      ? t("draftStatusError")
      : t("draftStatusSaved", {
          time:
            localDate(planner.savedAt) === localDate(service.state.clock)
              ? fmtClock(planner.savedAt)
              : fmtWhen(planner.savedAt),
        });

  const choices = s.participantChoices;
  const selected = new Set(participants.map((p) => p.participantId));
  const participantBlock = choices
    ? `<fieldset class="participants"><legend>${t("participants")}</legend><p class="hint">${t("participantsHint")}</p>
        <div class="choices">${[
          ...choices.eligibleMembers.map(
            (
              m,
            ) => `<label class="choice"><input type="checkbox" name="participant" value="${m.memberId}" ${selected.has(m.memberId) ? "checked" : ""} ${inert} />
            ${esc(m.displayName)}${m.isOrganizer ? ` <small>· ${t("organizer")}</small>` : ""}</label>`,
          ),
          ...choices.unavailableMembers.map(
            (
              m,
            ) => `<label class="choice"><input type="checkbox" name="participant" value="${m.memberId}" ${selected.has(m.memberId) ? "checked" : "disabled"} ${inert} />
            ${esc(m.displayName)} <small>· ${selected.has(m.memberId) ? t("removeToSave") : t("unavailableShort")}</small></label>`,
          ),
        ].join("")}</div>
        <p class="field-error" id="participants-error"></p>
        <button id="update-participants" data-key="update-participants" ${inert}>${t("updateParticipants")}</button></fieldset>`
    : "";
  const budgetText =
    inputs.scope === "group"
      ? t("budgetGroupLive", { amount: ev ? vnd(ev.budget.amountVnd) : "—" })
      : t("budgetIndividual", { amount: vnd(inputs.individualBudgetVnd) });

  const banner = planner.stale
    ? `<div class="feedback error" role="alert"><h2>${t("staleTitle")}</h2><p>${t("staleBody")}</p>
        <button class="primary" id="load-latest" data-key="load-latest">${t("loadLatest")}</button></div>`
    : !open
      ? `<div class="feedback" role="status"><h2>${t("closedTitle")}</h2><p>${s.state === "saved" ? t("closedSaved") : t("closedCancelled")}</p>
          ${s.scheduleId ? `<a class="button primary" href="#/schedules/${s.scheduleId}">${t("viewSchedule")}</a>` : ""}</div>`
      : planner.notice
        ? `<div class="feedback error" role="alert"><p>${esc(planner.notice.text)}</p>${planner.notice.retry ? `<button id="notice-retry" data-key="notice-retry">${t("tryAgain")}</button>` : ""}</div>`
        : "";

  const stopCard = (day, stop, i, count, number) => {
    const p = service.place(stop.placeId);
    const ref = s.draft.itinerary.find((d) => d.date === day.date).stops[i];
    const name = placeName(p);
    const issues = issuesFor(stop.stopId);
    const warns = warningsFor(stop.stopId);
    const facts = service.placeFacts[stop.placeId];
    const opts = service.optionsOf(stop.placeId);
    const selCount = stop.selections.reduce(
      (n, x) => n + x.optionIds.length,
      0,
    );
    const otherDates = tripDates.filter((d) => d !== day.date);
    const key = (k) => `${k}-${stop.stopId}`;
    const defaultCharge =
      facts.defaultVisitVnd === null
        ? t("noDefaultCharge")
        : facts.defaultVisitVnd === 0
          ? t("freeEntry")
          : t("defaultCharge", { amount: vnd(facts.defaultVisitVnd) });
    const retiredSelections = stop.selections.flatMap((x) =>
      x.optionIds.filter((oid) => !opts.some((o) => o.id === oid)),
    );
    const optionRows = [
      ...opts.map((o) => o.id),
      ...new Set(retiredSelections),
    ].map((oid) => {
      const o = opts.find((x) => x.id === oid);
      const facts2 = ref.selections
        .flatMap((x) => x.options)
        .find((x) => x.optionId === oid);
      const label = o ? o.name : (facts2?.name ?? oid);
      const relation = o ? o.visitChargeRelation : null;
      const usable = o && relation !== "unresolved";
      const who = participants.map((pp) => {
        const on = stop.selections
          .find((x) => x.participantId === pp.participantId)
          ?.optionIds.includes(oid);
        return `<label class="choice"><input type="checkbox" data-option="${oid}" data-stop="${stop.stopId}" data-person="${pp.participantId}"
          data-key="${key(`opt-${oid}-${pp.participantId}`)}" ${on ? "checked" : ""} ${usable || on ? "" : "disabled"} ${inert} /> ${esc(pp.displayName)}</label>`;
      });
      const all =
        participants.length > 1 && usable
          ? `<label class="choice"><input type="checkbox" data-option-all="${oid}" data-stop="${stop.stopId}" data-key="${key(`all-${oid}`)}"
            ${participants.every((pp) => stop.selections.find((x) => x.participantId === pp.participantId)?.optionIds.includes(oid)) ? "checked" : ""} ${inert} /> ${t("everyone")}</label>`
          : "";
      return `<div class="option"><span class="option-name">${esc(label)}</span>
        <span class="muted">${o ? `${vnd(o.priceVnd)} · ${t(relation)}` : t("notAvailable")}</span>
        <fieldset><legend class="sr-only">${t("applyTo")}: ${esc(label)}</legend><span class="small muted">${t("applyTo")}</span>
        <div class="choices">${all}${who.join("")}</div></fieldset></div>`;
    });
    return `<li class="stop-card ${issues.length ? "problem" : ""}" data-stop-id="${stop.stopId}" id="stop-${stop.stopId}" tabindex="-1">
      <span class="stop-number" aria-hidden="true">${number}</span>
      <div class="stop-body">
        <h3 class="stop-title"><span class="sr-only">${t("stopNumber", { n: number })}: </span>${esc(name)}</h3>
        <p class="chips"><span class="chip neutral">${t(facts.indoorOutdoor)}</span>${ref.place.available ? "" : `<span class="chip rejected">${t("notAvailable")}</span>`}
          <span class="muted small">${esc(typeLabel(p))} · ${esc(p.district)}</span></p>
        <div class="stop-fields">
          <div class="field"><label for="${key("start")}">${t("startTime")}</label>
            <input type="time" id="${key("start")}" data-key="${key("start")}" data-start="${stop.stopId}" value="${hhmm(stop.startMinute)}" ${inert} /></div>
          <div class="field"><label for="${key("dur")}">${t("duration")}</label>
            <input type="number" min="1" max="1440" step="5" id="${key("dur")}" data-key="${key("dur")}" data-duration="${stop.stopId}" value="${stop.endMinute - stop.startMinute}" ${inert} /></div>
          <span class="end-time">${t("endsAt", { time: clockText(stop.endMinute) })}</span>
        </div>
        ${issues.length ? `<ul class="stop-issues">${issues.map((v) => `<li>${esc(v.message)}</li>`).join("")}</ul>` : ""}
        ${warns.length ? `<ul class="stop-issues warnings">${warns.map((v) => `<li>${esc(v.message)}</li>`).join("")}</ul>` : ""}
        <details class="options"><summary>${t("options", { count: selCount })}</summary>
          <p class="hint">${esc(defaultCharge)}</p>${optionRows.join("")}</details>
        <div class="stop-actions">
          <button class="drag-handle icon-button" draggable="${inert ? "false" : "true"}" data-drag="${stop.stopId}" aria-label="${esc(t("dragHandle", { place: name }))}" ${inert}>${GRIP}</button>
          <button data-move="-1" data-stop="${stop.stopId}" data-key="${key("up")}" aria-label="${esc(t("moveUpName", { place: name }))}" ${i === 0 || inert ? "disabled" : ""}>${UP}${t("moveUp")}</button>
          <button data-move="1" data-stop="${stop.stopId}" data-key="${key("down")}" aria-label="${esc(t("moveDownName", { place: name }))}" ${i === count - 1 || inert ? "disabled" : ""}>${DOWN}${t("moveDown")}</button>
          ${
            otherDates.length
              ? `<details class="menu-details"><summary data-key="${key("day")}" ${inert ? 'aria-disabled="true"' : ""}>${t("moveToDay")}</summary>
            <div class="menu">${otherDates.map((d) => `<button data-to-day="${d}" data-stop="${stop.stopId}" ${inert}>${esc(fmtDay(d, { weekday: "long", day: "numeric", month: "numeric" }))}</button>`).join("")}</div></details>`
              : ""
          }
          <button data-replace="${stop.stopId}" data-key="${key("replace")}" ${inert}>${t("replace")}</button>
          <button data-remove="${stop.stopId}" data-key="${key("remove")}" ${inert}>${TRASH}${t("remove")}<span class="sr-only"> ${esc(name)}</span></button>
        </div>
      </div></li>`;
  };

  let counter = 0;
  const daysHtml = dates
    .map((date) => {
      const day = work.find((d) => d.date === date) ?? { date, stops: [] };
      const dayWindow = inputs.days.find((d) => d.date === date);
      const outside = !dayWindow;
      const heading = t("dayHeading", {
        weekday: fmtDay(date, { weekday: "long" }),
        date: fmtDay(date, { day: "numeric", month: "numeric" }),
      });
      return `<section class="panel day ${outside ? "outside" : ""}" aria-labelledby="day-${date}">
        <div class="day-head"><h2 id="day-${date}">${esc(heading)}</h2>
          ${dayWindow ? `<span class="muted">${t("window", { from: hhmm(dayWindow.opensAtMinute), to: clockText(dayWindow.closesAtMinute) })}</span>` : ""}</div>
        ${outside ? `<p class="feedback error">${t("outsideTrip")}</p>` : ""}
        ${day.stops.length ? `<ol class="stops" data-day="${date}">${day.stops.map((st, i) => stopCard(day, st, i, day.stops.length, ++counter)).join("")}</ol>` : `<p class="muted">${t("noStops")}</p>`}
        ${
          outside
            ? ""
            : `<button data-add="${date}" data-key="add-${date}" ${inert || day.stops.length >= 12 ? "disabled" : ""}>${PLUS}${t("addStop")}</button>
          ${day.stops.length >= 12 ? `<p class="hint">${t("tooManyStopsNotice")}</p>` : ""}`
        }
      </section>`;
    })
    .join("");

  const violations = ev?.violations ?? [];
  const warnings = ev?.warnings ?? [];
  const over = ev && ev.totalVnd > ev.budget.amountVnd;
  const review = `<aside class="panel review" id="review" aria-labelledby="review-title">
      <h2 id="review-title" tabindex="-1">${t("reviewTitle")}</h2>
      ${open ? `<button id="recheck" data-key="recheck" ${inert}>${t("recheck")}</button>` : ""}
      ${s.evaluationStatus === "unavailable" ? `<p class="feedback">${t("evaluationUnavailable")}</p>` : ""}
      ${
        ev
          ? `<div><h3 class="small">${t("perPerson")}</h3><ul class="people">${ev.participants
              .map(
                (
                  p,
                ) => `<li><span>${esc(p.displayName)}</span><span class="amount">${vnd(p.estimateVnd)}${p.complete ? "" : ` (${t("incomplete")})`}</span>
            ${p.exceedsApplicableCap ? `<span class="flag">${t("overCap")}</span>` : ""}</li>`,
              )
              .join("")}</ul></div>
      <div class="total-row"><span>${t("total")}</span><span>${t("ofBudget", { total: vnd(ev.totalVnd), budget: vnd(ev.budget.amountVnd) })}</span></div>
      <progress class="meter ${over ? "over" : ""}" max="${ev.budget.amountVnd}" value="${Math.min(ev.totalVnd, ev.budget.amountVnd)}" aria-label="${t("total")}">${vnd(ev.totalVnd)}</progress>
      ${
        violations.length
          ? `<div><h3 class="small">${t("violationsHeading", { count: violations.length })}</h3><ul class="issues">${violations
              .map(
                (v) =>
                  `<li>${esc(v.message)}${v.stopId ? `<br /><button data-goto="${v.stopId}">${t("goToStop")}</button>` : ""}</li>`,
              )
              .join("")}</ul></div>`
          : `<p class="feedback success">${t("noViolations")}</p>`
      }
      ${
        warnings.length
          ? `<div><h3 class="small">${t("warningsHeading", { count: warnings.length })}</h3><ul class="issues warnings">${warnings
              .map((w) => `<li>${esc(w.message)}</li>`)
              .join("")}</ul></div>`
          : ""
      }
      <p class="muted small">${t("release", { version: ev.release.version })}</p>`
          : ""
      }
      ${
        open
          ? `<button class="primary" id="save" data-key="save" ${!ev?.saveable || inert ? "disabled" : ""} aria-describedby="save-hint">${t("saveSchedule")}</button>
      <p class="hint" id="save-hint">${ev?.saveable ? "" : t("saveDisabled")}</p>`
          : ""
      }
    </aside>`;

  const summary = ev
    ? `<div class="summary-bar"><p>${t("summaryBar", {
        total: vnd(ev.totalVnd),
        budget: vnd(ev.budget.amountVnd),
        issues: violations.length
          ? t("issues", { count: violations.length })
          : t("noIssues"),
      })}</p><button id="show-review">${t("showReview")}</button></div>`
    : "";

  const active = keepFocus ? document.activeElement?.dataset?.key : null;
  main.innerHTML = `<a class="back" href="#/plans">${BACK}${t("backToPlans")}</a>
    <div class="page-head"><h1>${t("plannerTitle")}</h1>
      <p class="draft-status">${esc(statusLine)}</p></div>
    ${banner}
    <div class="planner-layout">
      <div class="days">
        <section class="panel trip-card" aria-labelledby="trip-title">
          <h2 id="trip-title">${t("tripDetails")}</h2>
          <ul class="trip-facts">
            <li class="chip neutral">${esc(dateRange(tripDates[0], tripDates.at(-1)))}</li>
            <li>${scopeChip(inputs.scope, inputs.group)}</li>
            <li class="chip neutral">${esc(t("from", { place: placeName(inputs.startingPlace) }))}</li>
            <li class="chip neutral">${esc(budgetText)}</li>
          </ul>
          ${participantBlock}
          <div class="actions"><button id="edit-trip" data-key="edit-trip" ${inert}>${t("editTrip")}</button></div>
        </section>
        ${daysHtml}
      </div>
      ${review}
    </div>
    ${summary}`;
  wirePlanner(work);
  const target = focusKey ?? active;
  if (target) main.querySelector(`[data-key="${target}"]`)?.focus();
}

function wirePlanner(work) {
  const s = planner.session;
  const find = (stopId) => {
    for (const d of work) {
      const i = d.stops.findIndex((x) => x.stopId === stopId);
      if (i >= 0) return { day: d, i, stop: d.stops[i] };
    }
    return null;
  };
  const nameOf = (stop) => placeName(service.place(stop.placeId));
  const windowOf = (date) => s.inputs.days.find((d) => d.date === date);

  main.querySelector("#load-latest")?.addEventListener("click", async () => {
    const res = await api("getSession", s.sessionId);
    if (handleCommon(res)) return;
    planner.session = res.body;
    planner.stale = null;
    planner.savedAt = res.body.updatedAt;
    renderPlanner();
    main.querySelector("h1").focus();
  });
  main
    .querySelector("#notice-retry")
    ?.addEventListener("click", () => planner.notice?.retry?.());
  main.querySelector("#show-review")?.addEventListener("click", () => {
    const h = main.querySelector("#review-title");
    h.scrollIntoView({ block: "start" });
    h.focus();
  });
  main.querySelectorAll("[data-goto]").forEach((b) =>
    b.addEventListener("click", () => {
      const card = main.querySelector(`#stop-${b.dataset.goto}`);
      card?.scrollIntoView({ block: "center" });
      card?.focus();
    }),
  );
  main.querySelectorAll("[data-start]").forEach((input) =>
    input.addEventListener("change", () => {
      if (!input.value) return;
      const { day, stop } = find(input.dataset.start);
      const w = windowOf(day.date);
      let minute = toMinute(input.value);
      if (
        w &&
        w.closesAtMinute > 1440 &&
        minute < w.opensAtMinute &&
        minute + 1440 <= w.closesAtMinute
      )
        minute += 1440;
      const duration = stop.endMinute - stop.startMinute;
      stop.startMinute = minute;
      stop.endMinute = minute + duration;
      storeDraft(work, { focusKey: input.dataset.key });
    }),
  );
  main.querySelectorAll("[data-duration]").forEach((input) =>
    input.addEventListener("change", () => {
      const { stop } = find(input.dataset.duration);
      const value = Math.round(Number(input.value));
      if (!(value >= 1)) {
        input.value = stop.endMinute - stop.startMinute;
        return;
      }
      stop.endMinute = stop.startMinute + value;
      storeDraft(work, { focusKey: input.dataset.key });
    }),
  );
  main.querySelectorAll("[data-move]").forEach((b) =>
    b.addEventListener("click", () => {
      const { day, i, stop } = find(b.dataset.stop);
      const j = i + Number(b.dataset.move);
      [day.stops[i], day.stops[j]] = [day.stops[j], day.stops[i]];
      const key =
        j === 0
          ? `down-${stop.stopId}`
          : j === day.stops.length - 1
            ? `up-${stop.stopId}`
            : b.dataset.key;
      storeDraft(work, {
        focusKey: key,
        message: t("stopMoved", { place: nameOf(stop) }),
      });
    }),
  );
  main.querySelectorAll("[data-to-day]").forEach((b) =>
    b.addEventListener("click", () => {
      const { day, i, stop } = find(b.dataset.stop);
      day.stops.splice(i, 1);
      let target = work.find((d) => d.date === b.dataset.toDay);
      if (!target) {
        target = { date: b.dataset.toDay, stops: [] };
        work.push(target);
      }
      target.stops.push(stop);
      storeDraft(work, {
        focusKey: `day-${stop.stopId}`,
        message: t("stopMoved", { place: nameOf(stop) }),
      });
    }),
  );
  main.querySelectorAll("[data-remove]").forEach((b) =>
    b.addEventListener("click", () => {
      const { day, i, stop } = find(b.dataset.remove);
      const next = day.stops[i + 1] ?? day.stops[i - 1];
      day.stops.splice(i, 1);
      storeDraft(work, {
        focusKey: next ? `remove-${next.stopId}` : `add-${day.date}`,
        message: t("stopRemoved", { place: nameOf(stop) }),
      });
    }),
  );
  main.querySelectorAll("[data-option]").forEach((box) =>
    box.addEventListener("change", () => {
      const { stop } = find(box.dataset.stop);
      let sel = stop.selections.find(
        (x) => x.participantId === box.dataset.person,
      );
      if (!sel) {
        sel = { participantId: box.dataset.person, optionIds: [] };
        stop.selections.push(sel);
      }
      sel.optionIds = box.checked
        ? [...new Set([...sel.optionIds, box.dataset.option])]
        : sel.optionIds.filter((o) => o !== box.dataset.option);
      stop.selections = stop.selections.filter((x) => x.optionIds.length);
      storeDraft(work, { focusKey: box.dataset.key });
    }),
  );
  main.querySelectorAll("[data-option-all]").forEach((box) =>
    box.addEventListener("change", () => {
      const { stop } = find(box.dataset.stop);
      for (const p of s.inputs.participants) {
        let sel = stop.selections.find(
          (x) => x.participantId === p.participantId,
        );
        if (!sel) {
          sel = { participantId: p.participantId, optionIds: [] };
          stop.selections.push(sel);
        }
        sel.optionIds = box.checked
          ? [...new Set([...sel.optionIds, box.dataset.optionAll])]
          : sel.optionIds.filter((o) => o !== box.dataset.optionAll);
      }
      stop.selections = stop.selections.filter((x) => x.optionIds.length);
      storeDraft(work, { focusKey: box.dataset.key });
    }),
  );
  // Details stay open across the re-render that follows an option change.
  const openOptions = new Set(
    [...main.querySelectorAll("details.options[open]")].map(
      (d) => d.closest("[data-stop-id]").dataset.stopId,
    ),
  );
  main.querySelectorAll("details.options").forEach((d) => {
    const id = d.closest("[data-stop-id]").dataset.stopId;
    if (openOptions.has(id) || planner.openOptions?.has(id)) d.open = true;
    d.addEventListener("toggle", () => {
      planner.openOptions ??= new Set();
      if (d.open) planner.openOptions.add(id);
      else planner.openOptions.delete(id);
    });
  });
  main
    .querySelectorAll("[data-add]")
    .forEach((b) =>
      b.addEventListener("click", () =>
        openPicker({ date: b.dataset.add, work }),
      ),
    );
  main
    .querySelectorAll("[data-replace]")
    .forEach((b) =>
      b.addEventListener("click", () =>
        openPicker({ replace: b.dataset.replace, work }),
      ),
    );
  // Drag and drop within a day is an enhancement; Up and Down are the
  // keyboard and touch alternative.
  let dragged = null;
  main.querySelectorAll("[data-drag]").forEach((h) => {
    const card = h.closest(".stop-card");
    h.addEventListener("dragstart", (e) => {
      dragged = h.dataset.drag;
      card.classList.add("dragging");
      e.dataTransfer.effectAllowed = "move";
      e.dataTransfer.setData("text/plain", dragged);
    });
    h.addEventListener("dragend", () => card.classList.remove("dragging"));
  });
  main.querySelectorAll(".stop-card").forEach((card) => {
    card.addEventListener("dragover", (e) => {
      if (dragged) e.preventDefault();
    });
    card.addEventListener("drop", (e) => {
      e.preventDefault();
      const from = find(dragged);
      const to = find(card.dataset.stopId);
      if (!from || !to || from.day !== to.day || from.i === to.i) return;
      const [moved] = from.day.stops.splice(from.i, 1);
      from.day.stops.splice(to.i, 0, moved);
      storeDraft(work, { message: t("stopMoved", { place: nameOf(moved) }) });
      dragged = null;
    });
  });
  main
    .querySelector("#update-participants")
    ?.addEventListener("click", async () => {
      const chosen = [
        ...main.querySelectorAll('[name="participant"]:checked'),
      ].map((b) => b.value);
      const errors = await patchInputs(
        { participantIds: chosen },
        "update-participants",
      );
      if (Array.isArray(errors)) {
        const slot = main.querySelector("#participants-error");
        slot.textContent = errors.map((e) => e.message).join(" ");
        main.querySelector("#update-participants").focus();
      }
    });
  main.querySelector("#recheck")?.addEventListener("click", async () => {
    if (planner.busy) return;
    planner.busy = true;
    renderPlanner({ focusKey: "recheck" });
    // The session read returns a current evaluation and current participant
    // choices, so eligibility changes show up too.
    const res = await api("getSession", s.sessionId);
    planner.busy = false;
    if (handleCommon(res)) return;
    if (res.status === 200) {
      planner.session = res.body;
      planner.notice = null;
    } else {
      planner.notice = { kind: "error", text: res.body.detail };
    }
    renderPlanner({ focusKey: "recheck" });
    announce(t("rechecked"));
  });
  main.querySelector("#edit-trip")?.addEventListener("click", openTripEditor);
  main.querySelector("#save")?.addEventListener("click", openSaveReview);
}

function openPicker({ date, replace, work }) {
  const replacing = replace
    ? work.flatMap((d) => d.stops).find((x) => x.stopId === replace)
    : null;
  const number = replace
    ? work.flatMap((d) => d.stops).findIndex((x) => x.stopId === replace) + 1
    : null;
  // Matching ignores case and Vietnamese diacritics, as discovery search does.
  const fold = (text) =>
    text
      .normalize("NFD")
      .replace(/\p{Diacritic}/gu, "")
      .replace(/đ/gi, "d")
      .toLowerCase();
  const list = (q) =>
    service.placeIds
      .map((id) => ({ id, p: service.place(id) }))
      .filter(({ p }) =>
        fold(`${p.nameVi} ${p.nameEn ?? ""} ${p.district}`).includes(fold(q)),
      );
  const items = (q) => {
    const found = list(q);
    return found.length
      ? found
          .map(
            ({
              id,
              p,
            }) => `<li><button data-pick="${id}"><strong>${esc(placeName(p))}</strong>
            <small>${esc(typeLabel(p))} · ${esc(p.district)} · ${t(service.placeFacts[id].indoorOutdoor)} · ${t("typicalDuration", { minutes: service.placeFacts[id].typicalMin })}</small></button></li>`,
          )
          .join("")
      : `<li class="muted">${t("noMatches")}</li>`;
  };
  openDialog({
    title: replace ? t("pickerReplaceTitle", { n: number }) : t("pickerTitle"),
    html: `<div class="field"><label for="picker-search">${t("search")}</label>
      <input id="picker-search" type="search" autocomplete="off" aria-describedby="picker-hint" />
      <p class="hint" id="picker-hint">${t("searchHint")}</p></div>
      <p class="sr-only" id="picker-count" role="status"></p>
      <ul class="picker-list" id="picker-list">${items("")}</ul>`,
    actions: [{ label: t("cancel") }],
    onOpen: () => {
      const search = dialog.querySelector("#picker-search");
      const ul = dialog.querySelector("#picker-list");
      const wire = () =>
        ul.querySelectorAll("[data-pick]").forEach((b) =>
          b.addEventListener("click", () => {
            const id = b.dataset.pick;
            const typical = service.placeFacts[id].typicalMin;
            let focusKey;
            let focusAt = null;
            if (replacing) {
              replacing.placeId = id;
              replacing.selections = [];
              const day = work.find((d) => d.stops.includes(replacing));
              focusAt = {
                date: day.date,
                index: day.stops.indexOf(replacing),
                control: "replace",
              };
            } else {
              let day = work.find((d) => d.date === date);
              if (!day) {
                day = { date, stops: [] };
                work.push(day);
              }
              const prev = day.stops.at(-1);
              const w = planner.session.inputs.days.find(
                (d) => d.date === date,
              );
              const start = prev ? prev.endMinute : w.opensAtMinute;
              day.stops.push({
                placeId: id,
                startMinute: start,
                endMinute: start + typical,
                selections: [],
              });
              focusKey = `add-${date}`;
            }
            dialog.close();
            storeDraft(work, {
              focusKey,
              focusAt,
              message: t("stopAdded", { place: placeName(service.place(id)) }),
            });
          }),
        );
      wire();
      search.addEventListener("input", () => {
        ul.innerHTML = items(search.value);
        dialog.querySelector("#picker-count").textContent = t("placesFound", {
          count: list(search.value).length,
        });
        wire();
      });
      search.focus();
    },
  });
}

function openTripEditor() {
  const s = planner.session;
  const days = s.inputs.days;
  openDialog({
    title: t("editTrip"),
    html: `<form id="trip-form" class="form-stack" novalidate>
      ${windowEditor("edit", { start: days[0].date, count: days.length, days })}
      <fieldset><legend>${t("startingPlace")}</legend>
        <div class="choices">${placeRadios("editStartingPlaceId", s.inputs.startingPlace.placeId)}</div></fieldset>
      ${s.inputs.scope === "individual" ? `<div class="field"><label for="edit-budget">${t("budget")}</label><input id="edit-budget" inputmode="numeric" value="${s.inputs.individualBudgetVnd}" aria-describedby="edit-budget-error" /><p class="field-error" id="edit-budget-error"></p></div>` : ""}
      <p class="field-error" id="trip-error" role="alert"></p></form>`,
    onOpen: () => {
      wireWindowEditor(dialog.querySelector("#trip-form"), "edit", days);
      dialog.querySelector("#edit-start").focus();
    },
    actions: [
      { label: t("cancel") },
      {
        label: t("saveDetails"),
        primary: true,
        keepOpen: true,
        onClick: async () => {
          const f = dialog.querySelector("#trip-form");
          f.querySelectorAll(".field-error").forEach(
            (p) => (p.textContent = ""),
          );
          f.querySelectorAll("[aria-invalid]").forEach((i) =>
            i.removeAttribute("aria-invalid"),
          );
          const changes = {};
          const newDays = readWindows(f, "edit");
          if (JSON.stringify(newDays) !== JSON.stringify(days))
            changes.days = newDays;
          const place = f.querySelector(
            '[name="editStartingPlaceId"]:checked',
          )?.value;
          if (place && place !== s.inputs.startingPlace.placeId)
            changes.startingPlaceId = place;
          const budgetInput = f.querySelector("#edit-budget");
          if (budgetInput) {
            const value = Number(budgetInput.value.replace(/[.,\s]/g, ""));
            if (value !== s.inputs.individualBudgetVnd)
              changes.individualBudgetVnd = value;
          }
          if (!Object.keys(changes).length) return dialog.close();
          const result = await patchInputs(changes, "edit-trip");
          if (Array.isArray(result)) {
            for (const err of result) {
              const id = err.pointer.startsWith("/days")
                ? windowFieldFor(f, "edit", err.pointer)
                : err.pointer === "/individualBudgetVnd"
                  ? "edit-budget"
                  : null;
              f.querySelector(id ? `#${id}` : "#none")?.setAttribute(
                "aria-invalid",
                "true",
              );
            }
            f.querySelector("#trip-error").textContent = result
              .map((e) => e.message)
              .join(" ");
            f.querySelector('[aria-invalid="true"]')?.focus();
            return;
          }
          dialog.close();
          if (planner.notice)
            main.querySelector("#notice-retry, .feedback[role=alert]")?.focus();
        },
      },
    ],
  });
}

function openSaveReview() {
  const s = planner.session;
  const ev = s.evaluation;
  const key = crypto.randomUUID();
  const summary = (evaluation) => `<ul class="people">${evaluation.participants
    .map(
      (p) =>
        `<li><span>${esc(p.displayName)}</span><span class="amount">${vnd(p.estimateVnd)}</span></li>`,
    )
    .join("")}</ul>
    <div class="total-row"><span>${t("total")}</span><span>${t("ofBudget", { total: vnd(evaluation.totalVnd), budget: vnd(evaluation.budget.amountVnd) })}</span></div>
    ${evaluation.warnings.length ? `<ul class="issues warnings">${evaluation.warnings.map((w) => `<li>${esc(w.message)}</li>`).join("")}</ul>` : ""}
    ${s.inputs.scope === "group" ? `<p><strong>${esc(t("reviewSaveGroup", { name: s.inputs.group.name }))}</strong></p>` : ""}
    <p class="field-error" id="save-error" role="alert"></p>`;
  const attempt = async (evaluation) => {
    const button = dialog.querySelector(".primary");
    button.disabled = true;
    button.textContent = t("saving");
    const res = await api("save", key, {
      sessionId: s.sessionId,
      inputRevision: s.inputRevision,
      draftRevision: s.draft.draftRevision,
      estimateDigest: evaluation.estimateDigest,
    });
    if (res.status === 201 || res.status === 200) {
      dialog.close();
      sessionStorage.setItem(
        NOTICE,
        s.inputs.scope === "group"
          ? t("savedGroupNotice", { name: s.inputs.group.name })
          : t("savedNotice"),
      );
      return go(`#/schedules/${res.body.scheduleId}`);
    }
    if (res.status === 401) {
      dialog.close();
      return expireSession();
    }
    if (res.status === 409 && res.body.type.endsWith("estimate-changed")) {
      planner.session.evaluation = res.body.evaluation;
      return show(
        t("estimateChangedTitle"),
        t("estimateChangedBody"),
        res.body.evaluation,
      );
    }
    if (res.status === 422 && res.body.type.endsWith("schedule-invalid")) {
      planner.session.evaluation = res.body.evaluation;
      renderPlanner({ focusKey: null });
      focusAfterClose = "#review-title";
      dialog.close();
      announce(t("saveInvalid", { count: res.body.violations.length }));
      return;
    }
    if (
      res.status === 409 &&
      res.body.type.endsWith("planning-revision-stale")
    ) {
      planner.stale = res.body;
      renderPlanner({ focusKey: "load-latest" });
      focusAfterClose = "#load-latest";
      return dialog.close();
    }
    if (
      res.status === 409 &&
      res.body.type.endsWith("planning-session-closed")
    ) {
      dialog.close();
      return plannerPage(s.sessionId);
    }
    button.disabled = false;
    button.textContent = t("confirmSave");
    dialog.querySelector("#save-error").textContent =
      res.status === 503 ? t("unavailableNotice") : res.body.detail;
  };
  const show = (title, body, evaluation) =>
    openDialog({
      title,
      body,
      html: summary(evaluation),
      actions: [
        { label: t("cancel") },
        {
          label: t("confirmSave"),
          primary: true,
          keepOpen: true,
          onClick: () => attempt(evaluation),
        },
      ],
    });
  show(t("reviewSaveTitle"), t("reviewSaveBody"), ev);
}

// ---------- Saved schedule ----------

async function schedulePage(id) {
  if (!needMember()) return;
  setTitle(t("scheduleTitle"));
  main.innerHTML = loading();
  const res = await api("getSchedule", id);
  if (handleCommon(res, () => schedulePage(id))) return;
  if (res.status === 404)
    return statePage({
      title: t("notFoundTitle"),
      body: t("notFoundSchedule"),
      actions: `<a class="button" href="#/plans?tab=saved">${t("backToPlans")}</a>`,
    });
  const sch = res.body;
  const notice = takeNotice();
  const status = sch.budgetStatus;
  const names = (pids) =>
    pids
      .map(
        (pid) =>
          sch.participants.find((p) => p.participantId === pid)?.displayName,
      )
      .join(", ");
  const statusBlock = status
    ? `<section class="panel" aria-labelledby="status-title"><h2 id="status-title">${budgetChip(status)}</h2>
        <p>${t("currentGroupBudget", { amount: vnd(status.currentGroupBudgetVnd) })}</p>
        ${status.exceededLimits.includes("groupBudget") ? `<p>${t("overBudgetGroup")}</p>` : ""}
        ${status.exceededLimits.includes("applicableCap") ? `<p>${esc(t("overBudgetCap", { names: names(status.participantsOverCap) }))}</p>` : ""}</section>`
    : "";
  const optionName = (o) => `${o.name} (${vnd(o.priceVnd)})`;
  const timeline = sch.itinerary
    .map(
      (
        d,
      ) => `<section class="panel"><h3>${esc(t("dayHeading", { weekday: fmtDay(d.date, { weekday: "long" }), date: fmtDay(d.date, { day: "numeric", month: "numeric" }) }))}</h3>
      <ol class="route timeline">${d.stops
        .map((st) => {
          const warns = sch.warnings.filter((w) => w.stopId === st.stopId);
          return `<li><span class="time">${clockText(st.startMinute)}–${clockText(st.endMinute)}</span>
          <p><strong>${esc(placeName(st.place))}</strong> <span class="chip neutral">${t(st.place.indoorOutdoor)}</span></p>
          ${st.selections.map((x) => `<p class="small muted">${esc(t("selectionsOf", { name: sch.participants.find((p) => p.participantId === x.participantId)?.displayName, items: x.options.map(optionName).join(", ") }))}</p>`).join("")}
          ${warns.length ? `<ul class="issues warnings">${warns.map((w) => `<li>${esc(w.message)}</li>`).join("")}</ul>` : ""}</li>`;
        })
        .join("")}</ol></section>`,
    )
    .join("");
  main.innerHTML = `<a class="back" href="#/plans?tab=saved">${BACK}${t("backToPlans")}</a>
    <div class="page-head"><h1>${esc(dateRange(sch.days[0].date, sch.days.at(-1).date))}</h1>
      <p class="chips">${scopeChip(sch.scope, sch.group)}</p>
      <p class="muted">${t("savedAtBy", { when: fmtWhen(sch.savedAt), name: sch.creatorDisplayName })} · ${t("readOnly")}</p></div>
    ${notice ? `<p class="feedback success" role="status">${esc(notice)}</p>` : ""}
    ${
      sch.warnings.length
        ? `<section class="panel" aria-labelledby="warn-title"><h2 id="warn-title">${t("savedWarnings")}</h2>
      <ul class="issues warnings">${sch.warnings.map((w) => `<li>${esc(w.message)}</li>`).join("")}</ul></section>`
        : ""
    }
    <div class="schedule-layout">
      <div class="days"><h2>${t("itineraryHeading")}</h2>
        <p class="muted">${t("origin")}: ${esc(placeName(sch.startingPlace))}</p>${timeline}</div>
      <div class="days">${statusBlock}
        <section class="panel" aria-labelledby="spend-title"><h2 id="spend-title">${t("spending")}</h2>
          <ul class="people">${sch.participants
            .map(
              (
                p,
              ) => `<li><span>${esc(p.displayName)}</span><span class="amount">${vnd(p.estimateVnd)}</span>
            ${status?.participantsOverCap.includes(p.participantId) ? `<span class="flag">${t("overCap")}</span>` : ""}</li>`,
            )
            .join("")}</ul>
          <div class="total-row"><span>${t("total")}</span><span>${vnd(sch.totalVnd)}</span></div>
          <p class="muted">${t("budgetAtSave", { amount: vnd(sch.budgetAtAcceptanceVnd) })} · ${t("release", { version: sch.release.version })}</p></section>
      </div>
    </div>`;
  setTitle(
    `${t("scheduleTitle")} ${dateRange(sch.days[0].date, sch.days.at(-1).date)}`,
  );
  focusHeading();
}

// ---------- Groups stand-in (FEAT-003) ----------

async function groupsStandIn() {
  if (!needMember()) return;
  setTitle(t("groupStandInTitle"));
  main.innerHTML = loading();
  const res = await api("myGroups");
  if (handleCommon(res, groupsStandIn)) return;
  main.innerHTML = `<div class="page-head"><h1>${t("groupStandInTitle")}</h1><p class="standin">${t("groupStandIn")}</p></div>
    ${
      res.body.items.length
        ? `<ul class="plan-list">${res.body.items
            .map(
              (g) => `<li class="plan-card"><h2>${esc(g.name)}</h2>
        <p class="muted">${t("members", { count: g.memberCount })} · ${g.budgetVnd === null ? t("groupNoBudget") : t("groupBudget", { amount: vnd(g.budgetVnd) })}</p>
        <div class="actions"><a class="button primary" href="#/plans/new?group=${g.groupId}">${t("planGroupTrip")}<span class="sr-only"> ${esc(g.name)}</span></a>
        <a class="button" href="#/plans?tab=saved&group=${g.groupId}">${t("groupSchedules")}<span class="sr-only"> ${esc(g.name)}</span></a></div></li>`,
            )
            .join("")}</ul>`
        : `<p>${t("noGroups")}</p>`
    }`;
  focusHeading();
}

// ---------- Sign-in and account stand-ins ----------

function signIn() {
  setTitle(t("signInStandInTitle"));
  const accounts = Object.entries(service.state.accounts);
  main.innerHTML = `<section class="state panel"><h1>${t("signInStandInTitle")}</h1>
    <p class="standin">${t("signInStandIn")}</p>
    <div class="actions">${accounts
      .map(
        ([id, a]) =>
          `<button data-account="${id}" class="${id === ids.LINH ? "primary" : ""}">${esc(a.name)} (${a.role})</button>`,
      )
      .join("")}</div></section>`;
  focusHeading();
  main.querySelectorAll("[data-account]").forEach((b) =>
    b.addEventListener("click", () => {
      session = b.dataset.account;
      sessionStorage.setItem(SESSION, session);
      go("#/plans");
    }),
  );
}
function accountPage() {
  if (!session) return go("#/sign-in");
  setTitle(t("account"));
  main.innerHTML = `<section class="state panel"><h1>${t("account")}</h1><p class="standin">${t("accountStandIn")}</p>
    <div class="actions"><a class="button" href="#/plans">${t("plans")}</a></div></section>`;
  focusHeading();
}

// ---------- Router ----------

function route() {
  renderHeader();
  if (dialog.open) dialog.close();
  const [path, query = ""] = location.hash.slice(1).split("?");
  const params = new URLSearchParams(query);
  if (path === "/plans/new") return newPlanPage(params);
  const sessionMatch = path.match(/^\/plans\/([^/]+)$/);
  if (sessionMatch) return plannerPage(decodeURIComponent(sessionMatch[1]));
  const scheduleMatch = path.match(/^\/schedules\/([^/]+)$/);
  if (scheduleMatch) return schedulePage(decodeURIComponent(scheduleMatch[1]));
  if (path === "/groups") return groupsStandIn();
  if (path === "/sign-in") return signIn();
  if (path === "/account") return accountPage();
  return plansPage(
    params.get("tab") === "saved" ? "saved" : "drafts",
    params.get("group"),
  );
}
window.addEventListener("hashchange", () => {
  route();
  renderPanel();
});

// ---------- Prototype panel (not product UI) ----------

const panel = document.querySelector("#demo-panel");
const toggle = document.querySelector("#demo-toggle");
toggle.addEventListener("click", () => {
  const open = panel.hidden;
  panel.hidden = !open;
  toggle.setAttribute("aria-expanded", open);
});

function renderPanel() {
  const s = service.state;
  const saigon = s.groups[SAIGON];
  const an = saigon.members.find((m) => m.id === ids.AN);
  const opt = (value, label, current) =>
    `<option value="${value}" ${value === current ? "selected" : ""}>${label}</option>`;
  panel.innerHTML = `
    <p class="demo-status">Clock ${fmtWhen(s.clock)} ICT · ${s.release} · forecast ${s.forecast} · ${session ? s.accounts[session].name : "signed out"}</p>
    <label>Account <select id="demo-account">${opt("", "Signed out", session ?? "")}${opt(ids.LINH, "Linh (organizer, has a draft)", session)}${opt(
      ids.MINH,
      "Minh (member)",
      session,
    )}${opt(ids.AN, "An (member)", session)}${opt(ids.BAO, "Bảo (not in the group)", session)}${opt("biz", "Cà phê Mẫu (business)", session)}</select></label>
    <label>Release <select id="demo-release">${opt("hcm-r1", "hcm-r1 active", s.release)}${opt(
      "hcm-r2",
      "hcm-r2 (p015-m2 retired, p001-d1 30,000)",
      s.release,
    )}${opt("none", "No active release (503)", s.release)}</select></label>
    <label>Forecast <select id="demo-forecast">${opt("dry", "Dry", s.forecast)}${opt("rain", "Rain 70% on 12 Dec 14:00–15:00", s.forecast)}${opt(
      "outage",
      "Provider outage",
      s.forecast,
    )}</select></label>
    <label>Server <select id="demo-mode">${opt("normal", "Normal", s.mode)}${opt("error", "Server error (500)", s.mode)}${opt("expired", "Session expired (401)", s.mode)}</select></label>
    <fieldset><legend>Saigon Weekend (organizer and members' own changes)</legend>
      <button data-budget="3000000">Budget 3,000,000</button><button data-budget="300000">Budget 300,000</button>
      <button id="demo-cap">An's cap: ${an.capVnd === null ? "none" : an.capVnd} → ${an.capVnd === null ? "100,000" : "none"}</button>
      <button id="demo-suspend">${s.accounts[ids.AN].status === "active" ? "Suspend An" : "Reactivate An"}</button></fieldset>
    <fieldset><legend>Clock (Ho Chi Minh City)</legend>
      <button data-clock="2026-12-08T03:00:00Z">8 Dec 2026 10:00</button>
      <button data-clock="2027-12-20T03:00:00Z">20 Dec 2027 10:00</button></fieldset>
    <fieldset><legend>Simulate</legend>
      <button id="demo-other-tab">Edit from another tab</button>
      <button id="demo-fill">Fill to 20 drafts</button></fieldset>
    <fieldset><legend>Open</legend>
      <a class="button" href="#/plans">Drafts</a><a class="button" href="#/plans?tab=saved">Saved</a>
      <a class="button" href="#/plans/new">New plan</a><a class="button" href="#/groups">Groups</a>
      <a class="button" href="#/plans/3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13">Linh's draft</a></fieldset>
    <button id="demo-reset">Reset prototype</button>`;
  const rerender = () => {
    service.persist();
    renderPanel();
  };
  panel.querySelector("#demo-account").onchange = (e) => {
    session = e.target.value || null;
    if (session) sessionStorage.setItem(SESSION, session);
    else sessionStorage.removeItem(SESSION);
    route();
    renderPanel();
  };
  // Changes apply to the next request, so a loaded page shows what happens
  // when the data changes under it.
  panel.querySelector("#demo-release").onchange = (e) => {
    s.release = e.target.value;
    rerender();
  };
  panel.querySelector("#demo-forecast").onchange = (e) => {
    s.forecast = e.target.value;
    rerender();
  };
  panel.querySelector("#demo-mode").onchange = (e) => {
    s.mode = e.target.value;
    rerender();
  };
  panel.querySelectorAll("[data-budget]").forEach(
    (b) =>
      (b.onclick = () => {
        saigon.budgetVnd = Number(b.dataset.budget);
        rerender();
      }),
  );
  panel.querySelector("#demo-cap").onclick = () => {
    an.capVnd = an.capVnd === null ? 100000 : null;
    rerender();
  };
  panel.querySelector("#demo-suspend").onclick = () => {
    const acc = s.accounts[ids.AN];
    acc.status = acc.status === "active" ? "suspended" : "active";
    rerender();
  };
  panel.querySelectorAll("[data-clock]").forEach(
    (b) =>
      (b.onclick = () => {
        s.clock = b.dataset.clock;
        route();
        rerender();
      }),
  );
  panel.querySelector("#demo-other-tab").onclick = () => {
    if (session) service.editFromOtherTab(session);
    rerender();
  };
  panel.querySelector("#demo-fill").onclick = () => {
    if (!session) return;
    const open = s.sessions.filter(
      (x) => x.creator === session && x.state === "open",
    ).length;
    for (let i = open; i < 20; i++)
      s.sessions.push({
        ...structuredClone(s.sessions[0] ?? {}),
        sessionId: crypto.randomUUID(),
        creator: session,
        groupId: null,
        participantIds: [session],
        individualBudgetVnd: 1000000,
        state: "open",
        itinerary: [],
        updatedAt: "2026-12-06T03:00:00Z",
        days: [
          { date: "2026-12-20", opensAtMinute: 480, closesAtMinute: 1260 },
        ],
        startingPlaceId: "p017",
        inputRevision: 1,
        draftRevision: 1,
        mode: "manual",
        createdAt: "2026-12-06T03:00:00Z",
        scheduleId: null,
      });
    route();
    rerender();
  };
  panel.querySelector("#demo-reset").onclick = () => {
    service.reset();
    session = null;
    sessionStorage.removeItem(SESSION);
    go("#/plans");
    renderPanel();
  };
}

if (!location.hash) location.hash = "#/plans";
route();
renderPanel();
