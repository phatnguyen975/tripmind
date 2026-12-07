// FEAT-005 prototype: want-to-go list, check-ins, visited map and private
// ratings. Design-time demonstration only; the service is simulated.
import { createService } from "./data/service.js";
import { words } from "./data/messages.js";
import { discoverIds } from "./data/fixtures.js";
import { typeLabelsEn } from "../../FEAT-002/ui-prototype/data/messages.js";

const service = createService();
const SESSION = "tripmind-005-session";
const RETURN = "tripmind-005-return";
const DEFAULT_IMAGE = "../../FEAT-002/ui-prototype/assets/default-place.svg";
const main = document.querySelector("#main");
const announcer = document.querySelector("#announcer");
const dialog = document.querySelector("#dialog");

let locale = localStorage.getItem("tripmind-locale") === "en" ? "en" : "vi";
let session = sessionStorage.getItem(SESSION);
let selectedPin = 0;
let lastTrigger = null;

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
const fmtDate = (iso) =>
  new Intl.DateTimeFormat(tag(), { ...zone, dateStyle: "medium" }).format(
    new Date(iso),
  );
const fmtTime = (iso) =>
  new Intl.DateTimeFormat(tag(), { ...zone, timeStyle: "short" }).format(
    new Date(iso),
  );
const placeName = (p) => (locale === "en" ? (p.nameEn ?? p.nameVi) : p.nameVi);
const typeLabel = (p) =>
  locale === "en" ? (typeLabelsEn[p.type] ?? p.type) : p.typeVi;
const account = () => (session ? service.state.accounts[session] : null);
const isMember = () => account()?.role === "member";
const api = (name, ...args) => service.call(name, session, ...args);
const icon = (paths) =>
  `<svg class="icon" aria-hidden="true" viewBox="0 0 24 24">${paths}</svg>`;
const BOOKMARK = icon(
  '<path d="m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2z" />',
);
const PIN = icon(
  '<path d="M20 10c0 4.99-5.54 10.19-7.4 11.8a1 1 0 0 1-1.2 0C9.54 20.19 4 14.99 4 10a8 8 0 0 1 16 0" /><circle cx="12" cy="10" r="3" />',
);
const STAR = icon(
  '<path d="M11.5 2.3a.5.5 0 0 1 1 0l2.3 4.7 5.2.8a.5.5 0 0 1 .3.9l-3.8 3.6.9 5.2a.5.5 0 0 1-.8.6L12 15.6l-4.6 2.5a.5.5 0 0 1-.8-.6l.9-5.2L3.7 8.7a.5.5 0 0 1 .3-.9l5.2-.8z" />',
);
const BACK = icon('<path d="m15 18-6-6 6-6" />');
const CLOSE = icon('<path d="M18 6 6 18M6 6l12 12" />');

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
  if (initialRender) {
    initialRender = false;
    if (h1) h1.tabIndex = -1;
    return;
  }
  if (h1) {
    h1.tabIndex = -1;
    h1.focus({ preventScroll: false });
  }
}
function go(hash) {
  if (location.hash === hash) route();
  else location.hash = hash;
}
function expireSession() {
  // The simulated expiry affects only the current session; signing in again works.
  service.state.mode = "normal";
  session = null;
  sessionStorage.removeItem(SESSION);
  if (location.hash.startsWith("#/places/"))
    sessionStorage.setItem(RETURN, location.hash);
  announce(t("sessionExpired"));
  renderHeader();
  go("#/sign-in");
}

// ---------- Dialog ----------

function openDialog({ title, body, actions }) {
  lastTrigger = document.activeElement;
  dialog.innerHTML = `<div class="dialog-head"><h2 id="dialog-title">${esc(title)}</h2>
      <button class="close icon-button" data-close aria-label="${t("close")}">${CLOSE}</button></div>
    <p>${esc(body)}</p>
    <div class="dialog-actions">${actions
      .map(
        (a, i) =>
          `<button data-action="${i}" class="${a.primary ? "primary" : ""}">${esc(a.label)}</button>`,
      )
      .join("")}</div>`;
  dialog.querySelector("[data-close]").onclick = () => dialog.close();
  actions.forEach((a, i) => {
    dialog.querySelector(`[data-action="${i}"]`).onclick = () => {
      dialog.close();
      a.onClick?.();
    };
  });
  dialog.showModal();
  dialog.querySelector(".primary")?.focus();
}
dialog.addEventListener("close", () => {
  if (lastTrigger?.isConnected) lastTrigger.focus();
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
      (a.dataset.nav === "places" && path.startsWith("#/places")) ||
      (a.dataset.nav === "my-places" && path.startsWith("#/my-places"));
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
    renderHeader();
    go("#/places");
  });
}

document.querySelectorAll("[data-locale]").forEach((b) =>
  b.addEventListener("click", () => {
    locale = b.dataset.locale;
    localStorage.setItem("tripmind-locale", locale);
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
  const open = document.querySelector("header details[open]");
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

// ---------- Discover stand-in ----------

function discover() {
  setTitle(t("discoverTitle"));
  const cards = discoverIds
    .map((id) => service.place(id))
    .map(
      (p) => `<li class="place-card"><img src="${DEFAULT_IMAGE}" alt="" />
        <div class="body"><a class="title" href="#/places/${p.id}">${esc(placeName(p))}</a>
        <span class="muted">${esc(typeLabel(p))} · ${esc(p.district)}</span></div></li>`,
    )
    .join("");
  main.innerHTML = `<div class="page-head"><h1>${t("discoverTitle")}</h1>
    <p class="standin">${t("discoverStandIn")}</p></div><ul class="card-list">${cards}</ul>`;
  focusHeading();
}

// ---------- Place details ----------

async function details(id) {
  main.innerHTML = loading();
  const res = await service.call("getPlace", id);
  if (res.status === 503)
    return retryPage(
      t("placesUnavailableTitle"),
      t("placesUnavailableBody"),
      () => details(id),
    );
  if (res.status === 404)
    return statePage({
      title: t("notFoundTitle"),
      body: t("notFoundBody"),
      actions: `<a class="button primary" href="#/places">${t("backToDiscover")}</a>`,
    });
  if (res.status !== 200)
    return retryPage(t("loadError"), t("errorNotice"), () => details(id));
  const p = res.body;
  setTitle(placeName(p));
  const hours = p.hours
    .map(
      (periods, i) =>
        `<tr><th scope="row">${words[locale].weekdays[i]}</th><td>${
          periods.length
            ? periods.map(([a, b]) => `${a}–${b}`).join(", ")
            : t("closed")
        }</td></tr>`,
    )
    .join("");
  main.innerHTML = `<a class="back" href="#/places">${BACK}${t("backToDiscover")}</a>
    <div class="page-head"><h1>${esc(placeName(p))}</h1>
      <div class="chips"><span class="chip neutral">${esc(typeLabel(p))}</span><span class="chip neutral">${esc(p.district)}</span></div>
      <p class="standin">${t("detailsStandIn")}</p></div>
    <div class="details-layout">
      <section class="panel activity" id="activity" aria-labelledby="activity-title"></section>
      <div class="column main-facts">
        <figure class="photo"><img class="hero" src="${DEFAULT_IMAGE}" alt="" />
          <figcaption class="chip neutral">${t("simulatedPhoto")}</figcaption></figure>
        <section class="panel"><p>${esc(p.description)}</p></section>
      </div>
      <div class="column side-facts">
        <section class="panel"><h2>${t("openingHours")}</h2><table class="hours">${hours}</table></section>
        <section class="panel"><h2>${t("location")}</h2><p><strong>${t("address")}:</strong> ${esc(p.address)}</p>
          <p class="muted">${p.lat.toFixed(5)}, ${p.lon.toFixed(5)}</p>
          ${p.precision === "street" ? `<p>${t("approximate")}</p>` : ""}</section>
      </div>
    </div>`;
  focusHeading();
  renderActivity(p);
}

async function renderActivity(p, notice = null) {
  const card = main.querySelector("#activity");
  if (!card) return;
  const name = placeName(p);
  const head = `<h2 id="activity-title">${t("yourActivity")}</h2>`;
  if (!session) {
    card.innerHTML = `${head}
      <div class="buttons"><button class="toggle" aria-pressed="false" data-ask>${BOOKMARK}${t("save")}</button>
      <button data-ask>${PIN}${t("checkIn")}</button></div>
      ${stars(0, false, true)}
      <p class="hint">${esc(t("signInToActBody", { place: name }))}</p>`;
    card.querySelectorAll("[data-ask], .star input").forEach((el) =>
      el.addEventListener(el.matches("input") ? "change" : "click", (e) => {
        if (el.matches("input")) el.checked = false;
        askSignIn(p);
      }),
    );
    return;
  }
  if (!isMember()) {
    card.hidden = true;
    return;
  }
  card.hidden = false;
  card.setAttribute("aria-busy", "true");
  const res = await api("getMyPlaceActivity", p.id);
  card.removeAttribute("aria-busy");
  if (res.status === 401) return expireSession();
  if (res.status !== 200) {
    card.innerHTML = `${head}<p class="feedback error" role="alert">${t("loadError")}</p>
      <button id="act-retry">${t("tryAgain")}</button>`;
    card.querySelector("#act-retry").onclick = () => renderActivity(p);
    return;
  }
  const a = res.body;
  const visitLine = a.visitCount
    ? `${t("visits", { count: a.visitCount })} · ${t("lastVisit", { date: fmtDate(a.lastCheckedInAt) })}`
    : t("noVisits");
  const today = a.checkedInToday
    ? `<span class="chip approved">${esc(t("checkedInToday", { time: fmtTime(a.lastCheckedInAt) }))}</span>`
    : `<button id="check-in" ${a.available ? "" : "disabled"}>${PIN}${t("checkIn")}</button>`;
  card.innerHTML = `${head}
    <p class="hint">${t("activityPrivate")}</p>
    ${notice ?? ""}
    <div class="buttons">
      <button class="toggle" id="save" aria-pressed="${Boolean(a.savedAt)}" aria-describedby="saved-on" ${
        a.available || a.savedAt ? "" : "disabled"
      }>${BOOKMARK}${a.savedAt ? t("saved") : t("save")}</button>
      ${today}
    </div>
    <p class="small" id="saved-on">${a.savedAt ? esc(t("savedOn", { date: fmtDate(a.savedAt) })) : ""}</p>
    <p>${esc(visitLine)}</p>
    ${stars(a.myRating?.stars ?? 0, a.canRate)}
    <p class="hint" id="rating-hint">${a.canRate ? t("ratingHint") : t("ratingNeedsCheckIn")}</p>
    <button class="primary" id="save-rating" hidden>${t("saveRating")}</button>`;
  wireActivity(card, p, a);
}

function stars(current, enabled, forceEnabled = false) {
  const on = (n) => (n <= current ? "on" : "");
  return `<fieldset ${enabled || forceEnabled ? "" : 'aria-describedby="rating-hint"'}>
    <legend>${t("yourRating")}${current ? `: ${t("starsOf", { n: current })}` : ` · ${t("notRated")}`}</legend>
    <div class="stars">${[1, 2, 3, 4, 5]
      .map(
        (
          n,
        ) => `<label class="star ${on(n)}" data-n="${n}"><input type="radio" name="stars" value="${n}"
          aria-label="${t("stars", { n })}" ${n === current ? "checked" : ""} ${enabled || forceEnabled ? "" : "disabled"} />${STAR}</label>`,
      )
      .join("")}</div></fieldset>`;
}

function paintStars(card, n) {
  card
    .querySelectorAll(".star")
    .forEach((s) => s.classList.toggle("on", Number(s.dataset.n) <= n));
}

function wireActivity(card, p, a) {
  const name = placeName(p);
  const fail = (res, retry) => {
    if (res.status === 401) return expireSession();
    if (res.status === 404) return details(p.id);
    // Keep the card as it is and add the notice; reloading could fail too.
    const text = res.status === 503 ? t("unavailableNotice") : t("errorNotice");
    card.querySelector(".action-notice")?.remove();
    card
      .querySelector("h2")
      .insertAdjacentHTML(
        "afterend",
        `<div class="feedback error action-notice" role="alert"><p>${esc(text)}</p><button id="notice-retry">${t("tryAgain")}</button></div>`,
      );
    const btn = card.querySelector("#notice-retry");
    btn.onclick = retry;
    btn.focus();
  };
  const busy = (on) =>
    card.querySelectorAll("button, input").forEach((el) => (el.inert = on));

  const save = card.querySelector("#save");
  save.onclick = async function saveAction() {
    busy(true);
    const wasSaved = save.getAttribute("aria-pressed") === "true";
    const res = await api(
      wasSaved ? "removeMySavedPlace" : "saveMyPlace",
      p.id,
    );
    busy(false);
    if (res.status >= 400) return fail(res, saveAction);
    announce(
      t(wasSaved ? "announceRemoved" : "announceSaved", { place: name }),
    );
    await renderActivity(p);
    card.querySelector("#save")?.focus();
  };

  const checkIn = card.querySelector("#check-in");
  if (checkIn)
    checkIn.onclick = () =>
      openDialog({
        title: t("confirmCheckInTitle", { place: name }),
        body: t("confirmCheckInBody"),
        actions: [
          { label: t("cancel") },
          {
            label: t("confirmCheckIn"),
            primary: true,
            onClick: async function doCheckIn() {
              busy(true);
              const res = await api("checkInAtPlace", p.id);
              busy(false);
              if (res.status >= 400) return fail(res, doCheckIn);
              announce(
                t(
                  res.body.newVisit ? "announceCheckedIn" : "announceAlreadyIn",
                  { place: name },
                ),
              );
              await renderActivity(p);
              lastTrigger = card.querySelector("#save");
              card.querySelector(".star input:not(:disabled)")?.focus();
            },
          },
        ],
      });

  const saveRating = card.querySelector("#save-rating");
  const current = a.myRating?.stars ?? 0;
  card.querySelectorAll(".star input").forEach((input) =>
    input.addEventListener("change", () => {
      paintStars(card, Number(input.value));
      saveRating.hidden = Number(input.value) === current;
    }),
  );
  saveRating.onclick = async function rate() {
    const chosen = Number(card.querySelector(".star input:checked")?.value);
    busy(true);
    const res = await api("rateMyPlace", p.id, chosen);
    busy(false);
    if (res.status === 409) {
      await renderActivity(
        p,
        `<p class="feedback error" role="alert">${t("ratingNeedsCheckIn")}</p>`,
      );
      return;
    }
    if (res.status >= 400) return fail(res, rate);
    announce(t("announceRated", { n: chosen, place: name }));
    await renderActivity(p);
    card.querySelector(`.star input[value="${chosen}"]`)?.focus();
  };
}

function askSignIn(p) {
  openDialog({
    title: t("signInToActTitle"),
    body: t("signInToActBody", { place: placeName(p) }),
    actions: [
      { label: t("notNow") },
      {
        label: t("signIn"),
        primary: true,
        onClick: () => {
          sessionStorage.setItem(RETURN, `#/places/${p.id}`);
          go("#/sign-in");
        },
      },
    ],
  });
}

// ---------- My places ----------

async function myPlaces(tab) {
  setTitle(t("myPlaces"));
  if (!session)
    return statePage({
      title: t("signedOutTitle"),
      body: t("signedOutBody"),
      actions: `<a class="button primary" href="#/sign-in">${t("signIn")}</a>`,
    });
  if (!isMember())
    return statePage({
      title: t("ineligibleTitle"),
      body: t("ineligibleBody"),
    });
  const tabLink = (id, key) =>
    `<a href="#/my-places?tab=${id}" ${tab === id ? 'aria-current="page"' : ""}>${t(key)}</a>`;
  main.innerHTML = `<div class="page-head"><h1>${t("myPlaces")}</h1><p class="intro">${t("myPlacesIntro")}</p></div>
    ${service.state.release === "none" ? `<p class="feedback" role="status">${t("unavailableNotice")}</p>` : ""}
    <nav class="tabs" aria-label="${t("myPlaces")}">${tabLink("saved", "wantToGo")}${tabLink("visited", "visited")}</nav>
    <div id="tab-body">${loading()}</div>`;
  focusHeading();
  if (tab === "visited") await visitedTab();
  else await savedTab();
}

async function loadAll(op, body, render, cursor = null, acc = []) {
  const res = await api(op, cursor);
  if (res.status === 401) return expireSession();
  if (res.status !== 200) {
    body.innerHTML = `<div class="feedback error" role="alert"><p>${t("loadError")}</p>
      <button id="list-retry">${t("tryAgain")}</button></div>`;
    body.querySelector("#list-retry").onclick = () =>
      loadAll(op, body, render, cursor, acc);
    return;
  }
  render([...acc, ...res.body.items], res.body.nextCursor, acc.length);
}

function emptyState(titleKey, bodyKey) {
  return `<section class="panel"><h2 class="empty-message">${t(titleKey)}</h2><p>${t(bodyKey)}</p>
    <div class="actions"><a class="button primary" href="#/places">${t("goDiscover")}</a></div></section>`;
}

function moreArea(next) {
  return next
    ? `<div class="actions"><button id="more">${t("showMore")}</button></div>`
    : "";
}

async function savedTab() {
  const body = main.querySelector("#tab-body");
  const render = (items, next, firstNew) => {
    if (!items.length) {
      body.innerHTML = emptyState("emptySavedTitle", "emptySavedBody");
      return;
    }
    body.innerHTML = `<ul class="card-list">${items
      .map((p) => {
        const name = placeName(p);
        const title = p.available
          ? `<a class="title" href="#/places/${p.id}">${esc(name)}</a>`
          : `<span class="title">${esc(name)}</span>`;
        return `<li class="place-card" data-id="${p.id}"><img src="${DEFAULT_IMAGE}" alt="" />
          <div class="body">${title}
            <span class="muted">${esc(typeLabel(p))} · ${esc(p.district)}</span>
            ${p.available ? "" : `<span><span class="chip pending">${t("unavailable")}</span></span><span class="hint">${t("unavailableHint")}</span>`}
            <div class="row"><span class="small muted">${esc(t("savedOn", { date: fmtDate(p.savedAt) }))}</span>
            <button data-remove="${p.id}">${t("remove")}<span class="sr-only">: ${esc(name)}</span></button></div>
          </div></li>`;
      })
      .join(
        "",
      )}</ul>${moreArea(next)}<p class="muted">${next ? "" : t("allShown")}</p>`;
    body.querySelector("#more")?.addEventListener("click", () =>
      loadAll(
        "listMySavedPlaces",
        body,
        (all, n, first) => {
          render(all, n, first);
          body.querySelectorAll(".place-card .title")[first]?.focus();
        },
        next,
        items,
      ),
    );
    body.querySelectorAll("[data-remove]").forEach((btn) =>
      btn.addEventListener("click", async () => {
        const id = btn.dataset.remove;
        const name = placeName(items.find((x) => x.id === id));
        const index = items.findIndex((x) => x.id === id);
        btn.inert = true;
        const res = await api("removeMySavedPlace", id);
        if (res.status === 401) return expireSession();
        if (res.status !== 204) {
          btn.inert = false;
          announce(t("errorNotice"));
          return;
        }
        announce(t("announceRemoved", { place: name }));
        const rest = items.filter((x) => x.id !== id);
        render(rest, next, 0);
        const cards = body.querySelectorAll("[data-remove]");
        (cards[index] ?? cards[index - 1] ?? main.querySelector("h1")).focus();
      }),
    );
  };
  await loadAll("listMySavedPlaces", body, render);
}

async function visitedTab() {
  const body = main.querySelector("#tab-body");
  const render = (items, next) => {
    if (!items.length) {
      body.innerHTML = emptyState("emptyVisitedTitle", "emptyVisitedBody");
      return;
    }
    selectedPin = Math.min(selectedPin, items.length - 1);
    const lats = items.map((p) => p.location.latitude);
    const lons = items.map((p) => p.location.longitude);
    const span = (v) => Math.max(...v) - Math.min(...v) || 1;
    const x = (lon) => 12 + ((lon - Math.min(...lons)) / span(lons)) * 76;
    const y = (lat) => 10 + ((Math.max(...lats) - lat) / span(lats)) * 58;
    const pins = items
      .map((p, i) => {
        const left = items.length === 1 ? 50 : x(p.location.longitude);
        const top = items.length === 1 ? 45 : y(p.location.latitude);
        const ring =
          p.location.precision === "street"
            ? `<span class="ring" style="left:${left}%;top:${top}%"></span>`
            : "";
        return `${ring}<button class="pin ${p.available ? "" : "muted-pin"}" data-pin="${i}" aria-pressed="${i === selectedPin}"
          aria-label="${i + 1}. ${esc(placeName(p))}" style="left:${left}%;top:${top}%">${i + 1}</button>`;
      })
      .join("");
    const list = items
      .map((p, i) => {
        const name = placeName(p);
        const title = p.available
          ? `<a class="title" href="#/places/${p.id}">${esc(name)}</a>`
          : `<span class="title">${esc(name)}</span>`;
        return `<li class="visit ${i === selectedPin ? "selected" : ""}" id="visit-${i}">
          <button class="number" data-select="${i}" aria-pressed="${i === selectedPin}"
            aria-label="${i + 1}. ${esc(t("showOnMap", { place: name }))}">${i + 1}</button>
          <div>${title}
            <p class="muted">${esc(p.district)}</p>
            <p>${esc(t("visits", { count: p.visitCount }))} · ${esc(t("lastVisit", { date: fmtDate(p.lastCheckedInAt) }))}</p>
            <p>${p.myRating ? `<span class="inline">${STAR}${esc(t("starsOf", { n: p.myRating.stars }))}</span>` : esc(t("notRated"))}</p>
            ${p.location.precision === "street" ? `<p class="small">${t("approximate")}</p>` : ""}
            ${p.available ? "" : `<p><span class="chip pending">${t("unavailable")}</span></p>`}
          </div></li>`;
      })
      .join("");
    body.innerHTML = `<div class="visited-layout">
      <figure class="map" aria-labelledby="map-caption">
        <svg viewBox="0 0 100 100" preserveAspectRatio="none" aria-hidden="true">
          <path class="river" d="M94 -10C76 8 68 20 82 43S99 76 62 107" fill="none" stroke-width="16"/>
          <path class="street" d="M0 27l100 52M0 64l82-59M13 100L62 0M0 87l100-26M38 100L99 4M0 9l99 37" fill="none" stroke-width="2"/>
        </svg>${pins}
        <figcaption id="map-caption">${t("visitedMap")}. ${t("mapCaption")} © OpenStreetMap</figcaption>
      </figure>
      <div><ol class="visit-list" aria-label="${t("visited")}">${list}</ol>${moreArea(next)}</div></div>`;
    const select = (i, from) => {
      selectedPin = i;
      render(items, next);
      const target =
        from === "pin"
          ? body.querySelector(`[data-pin="${i}"]`)
          : body.querySelector(`[data-select="${i}"]`);
      target?.focus();
      body.querySelector(`#visit-${i}`)?.scrollIntoView({ block: "nearest" });
    };
    body
      .querySelectorAll("[data-pin]")
      .forEach((b) => (b.onclick = () => select(Number(b.dataset.pin), "pin")));
    body
      .querySelectorAll("[data-select]")
      .forEach(
        (b) => (b.onclick = () => select(Number(b.dataset.select), "list")),
      );
    body.querySelector("#more")?.addEventListener("click", () =>
      loadAll(
        "listMyVisitedPlaces",
        body,
        (all, n, first) => {
          render(all, n);
          body.querySelectorAll(".visit .title")[first]?.focus();
        },
        next,
        items,
      ),
    );
  };
  await loadAll("listMyVisitedPlaces", body, render);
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
          `<button data-account="${id}" class="${id === "lan" ? "primary" : ""}">${esc(a.name)} (${a.role})</button>`,
      )
      .join("")}</div></section>`;
  focusHeading();
  main.querySelectorAll("[data-account]").forEach((b) =>
    b.addEventListener("click", () => {
      session = b.dataset.account;
      sessionStorage.setItem(SESSION, session);
      const target = sessionStorage.getItem(RETURN) ?? "#/account";
      sessionStorage.removeItem(RETURN);
      go(target);
    }),
  );
}

function accountPage() {
  if (!session) return go("#/sign-in");
  setTitle(t("account"));
  main.innerHTML = `<section class="state panel"><h1>${t("account")}</h1><p class="standin">${t("accountStandIn")}</p>
    <div class="actions"><a class="button" href="#/my-places">${t("myPlaces")}</a></div></section>`;
  focusHeading();
}

// ---------- Router ----------

function route() {
  renderHeader();
  if (dialog.open) dialog.close();
  const [path, query = ""] = location.hash.slice(1).split("?");
  const params = new URLSearchParams(query);
  const match = path.match(/^\/places\/([^/]+)$/);
  if (match) return details(decodeURIComponent(match[1]));
  if (path === "/my-places")
    return myPlaces(params.get("tab") === "visited" ? "visited" : "saved");
  if (path === "/sign-in") return signIn();
  if (path === "/account") return accountPage();
  return discover();
}
window.addEventListener("hashchange", () => {
  selectedPin = location.hash.includes("tab=visited") ? selectedPin : 0;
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
  const opt = (value, label, current) =>
    `<option value="${value}" ${value === current ? "selected" : ""}>${label}</option>`;
  panel.innerHTML = `
    <p class="demo-status">Clock ${fmtDate(s.clock)} ${fmtTime(s.clock)} ICT · release ${s.release} · ${session ?? "signed out"}</p>
    <label>Account <select id="demo-account">${opt("", "Signed out", session ?? "")}${opt("lan", "Lan (member, has activity)", session)}${opt(
      "minh",
      "Minh (member, no activity)",
      session,
    )}${opt("biz", "Cà phê Mẫu (business)", session)}</select></label>
    <label>Release <select id="demo-release">${opt("hcm-r1", "hcm-r1 active", s.release)}${opt(
      "hcm-r2",
      "hcm-r2 active (p019 retired)",
      s.release,
    )}${opt("none", "No active release (503)", s.release)}</select></label>
    <label>Server <select id="demo-mode">${opt("normal", "Normal", s.mode)}${opt("error", "Server error (500)", s.mode)}${opt(
      "expired",
      "Session expired (401)",
      s.mode,
    )}</select></label>
    <fieldset><legend>Clock (Ho Chi Minh City)</legend>
      <button data-clock="2026-12-08T03:00:00Z">8 Dec 10:00</button>
      <button data-clock="2026-12-08T16:50:00Z">8 Dec 23:50</button>
      <button data-clock="2026-12-08T17:05:00Z">9 Dec 00:05</button></fieldset>
    <fieldset><legend>Open</legend>
      <a class="button" href="#/places/p002">p002</a><a class="button" href="#/places/p079">p079</a>
      <a class="button" href="#/places/p019">p019</a><a class="button" href="#/places/p109">p109</a>
      <a class="button" href="#/places/p999">p999</a>
      <a class="button" href="#/my-places?tab=saved">Want to go</a><a class="button" href="#/my-places?tab=visited">Visited</a></fieldset>
    <button id="demo-reset">Reset prototype</button>`;
  panel.querySelector("#demo-account").onchange = (e) => {
    session = e.target.value || null;
    if (session) sessionStorage.setItem(SESSION, session);
    else sessionStorage.removeItem(SESSION);
    route();
    renderPanel();
  };
  // Like the server mode, a release change applies to the next request, so a
  // loaded page can show what happens when the release changes under it.
  panel.querySelector("#demo-release").onchange = (e) => {
    s.release = e.target.value;
    renderPanel();
  };
  panel.querySelector("#demo-mode").onchange = (e) => {
    s.mode = e.target.value;
    renderPanel();
  };
  panel.querySelectorAll("[data-clock]").forEach(
    (b) =>
      (b.onclick = () => {
        s.clock = b.dataset.clock;
        route();
        renderPanel();
      }),
  );
  panel.querySelector("#demo-reset").onclick = () => {
    service.reset();
    session = null;
    sessionStorage.removeItem(SESSION);
    sessionStorage.removeItem(RETURN);
    selectedPin = 0;
    go("#/places");
    renderPanel();
  };
}

if (!location.hash) location.hash = "#/places";
route();
renderPanel();
