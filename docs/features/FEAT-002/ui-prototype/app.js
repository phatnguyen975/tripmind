import { places as releasePlaces } from "./data/hcm-r1.js";
import { fixturePlaces } from "./data/fixtures.js";
import { typeLabelsEn, words } from "./data/messages.js";

const PAGE_SIZE = 20;
const DISTRICTS_COLLAPSED = 8;
const DAY_KEYS = ["mon", "tue", "wed", "thu", "fri", "sat", "sun"];
const DEFAULT_IMAGE = "assets/default-place.svg";
const desktop = matchMedia("(min-width: 900px)");
const main = document.querySelector("#main");
const announcer = document.querySelector("#announcer");

const emptyQuery = () => ({
  q: "",
  types: [],
  districts: [],
  levels: [],
  weekday: "",
  time: "",
});

let locale = localStorage.getItem("tripmind-locale") === "en" ? "en" : "vi";
let state = initialState();

function initialState() {
  return {
    scenario: "normal",
    activeRelease: "hcm-r1",
    imageFailure: false,
    applied: emptyQuery(),
    draft: emptyQuery(),
    results: null,
    status: "idle",
    returnTo: null,
    districtsExpanded: false,
    requestId: 0,
  };
}

/* ---------- Text helpers ---------- */

const t = (key, values = {}) =>
  String(words[locale][key] ?? key).replace(/\{(\w+)\}/g, (_, name) =>
    String(values[name] ?? ""),
  );
const escapeHTML = (value) =>
  String(value).replace(
    /[&<>"']/g,
    (char) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        char
      ],
  );
const localeTag = () => (locale === "vi" ? "vi-VN" : "en-US");
const collator = new Intl.Collator("vi");
const displayName = (place) =>
  locale === "en" ? place.nameEn || place.nameVi : place.nameVi;
const typeLabel = (code, labelVi) =>
  locale === "en" ? typeLabelsEn[code] || code : labelVi;
const formatMoney = (amount) =>
  new Intl.NumberFormat(localeTag(), {
    style: "currency",
    currency: "VND",
  }).format(amount);
const formatDate = (value) =>
  new Intl.DateTimeFormat(localeTag(), { dateStyle: "long" }).format(
    new Date(value + "T00:00:00"),
  );
const toMinutes = (value) => {
  const [hours, minutes] = value.split(":").map(Number);
  return hours * 60 + minutes;
};
function formatTime(minutes) {
  const date = new Date(Date.UTC(2000, 0, 1, 0, minutes % 1440));
  return new Intl.DateTimeFormat(localeTag(), {
    hour: locale === "vi" ? "2-digit" : "numeric",
    minute: "2-digit",
    timeZone: "UTC",
  }).format(date);
}
function announce(message) {
  announcer.textContent = "";
  setTimeout(() => (announcer.textContent = message), 50);
}

/* ---------- Simulated discovery service ---------- */
// Mirrors the approved behavior for review only. Production uses the
// /places, /place-filter-options and /places/{placeId} operations.

const fold = (value) =>
  String(value || "")
    .normalize("NFD")
    .replace(/[̀-ͯ]/g, "")
    .replace(/đ/g, "d")
    .replace(/Đ/g, "D")
    .toLowerCase();
const tokens = (value) => fold(value).match(/[a-z0-9]+/g) || [];
const index = new Map(
  releasePlaces.map((place) => [
    place.id,
    {
      names: new Set(tokens(`${place.nameVi} ${place.nameEn || ""}`)),
      other: new Set(
        tokens(
          [
            place.type,
            place.typeVi,
            place.district,
            place.address,
            place.description,
          ].join(" "),
        ),
      ),
    },
  ]),
);

function openAt(place, day, minute) {
  const previous = (day + 6) % 7;
  return (
    place.hours[day].some(
      ([opens, closes]) =>
        toMinutes(opens) <= minute && minute < toMinutes(closes),
    ) ||
    place.hours[previous].some(
      ([, closes]) => minute + 1440 < toMinutes(closes),
    )
  );
}
function openOnDay(place, day) {
  const previous = (day + 6) % 7;
  return (
    place.hours[day].length > 0 ||
    place.hours[previous].some(([, closes]) => toMinutes(closes) > 1440)
  );
}
function matches(place, query) {
  if (query.types.length && !query.types.includes(place.type)) return false;
  if (query.districts.length && !query.districts.includes(place.district))
    return false;
  if (query.levels.length && !query.levels.includes(place.priceLevel))
    return false;
  const day = query.weekday === "" ? null : DAY_KEYS.indexOf(query.weekday);
  const minute = query.time ? toMinutes(query.time) : null;
  if (day !== null && minute !== null) return openAt(place, day, minute);
  if (day !== null) return openOnDay(place, day);
  if (minute !== null)
    return DAY_KEYS.some((_, weekday) => openAt(place, weekday, minute));
  return true;
}
function rank(place, queryTokens) {
  const entry = index.get(place.id);
  let score = 0;
  for (const token of queryTokens) {
    if (entry.names.has(token)) score += 1;
    else if (entry.other.has(token)) score += 0.4;
    else return -1;
  }
  return score;
}
function searchAll(query) {
  const keyword = query.q.trim();
  const candidates = releasePlaces.filter((place) => matches(place, query));
  if (!keyword) {
    return candidates.sort(
      (a, b) =>
        collator.compare(displayName(a), displayName(b)) ||
        (a.id < b.id ? -1 : 1),
    );
  }
  const queryTokens = tokens(keyword);
  if (!queryTokens.length) return [];
  return candidates
    .map((place) => ({ place, score: rank(place, queryTokens) }))
    .filter(({ score }) => score >= 0)
    .sort((a, b) => b.score - a.score || (a.place.id < b.place.id ? -1 : 1))
    .map(({ place }) => place);
}
function fail(status) {
  const error = new Error(String(status));
  error.status = status;
  return error;
}
function respond(produce) {
  const delay = state.scenario === "slow" ? 1600 : 250;
  return new Promise((resolve, reject) =>
    setTimeout(() => {
      if (state.scenario === "unavailable") reject(fail(503));
      else if (state.scenario === "error") reject(fail(500));
      else {
        try {
          resolve(produce());
        } catch (error) {
          reject(error);
        }
      }
    }, delay),
  );
}
const api = {
  search: (query, cursor) =>
    respond(() => {
      if (cursor && cursor.release !== state.activeRelease) throw fail("stale");
      const all = searchAll(query);
      const offset = cursor ? cursor.offset : 0;
      const items = all.slice(offset, offset + PAGE_SIZE);
      const next = offset + PAGE_SIZE;
      return {
        release: state.activeRelease,
        items,
        nextCursor:
          next < all.length
            ? { release: state.activeRelease, offset: next }
            : null,
      };
    }),
  filterOptions: () =>
    respond(() => {
      const types = new Map();
      const districts = new Set();
      for (const place of releasePlaces) {
        types.set(place.type, place.typeVi);
        districts.add(place.district);
      }
      return {
        release: state.activeRelease,
        types: [...types].map(([code, labelVi]) => ({ code, labelVi })),
        districts: [...districts].sort(collator.compare),
        priceLevels: [1, 2, 3, 4],
      };
    }),
  place: (id) =>
    respond(() => {
      const place =
        releasePlaces.find((entry) => entry.id === id) ||
        fixturePlaces.find((entry) => entry.id === id);
      if (!place) throw fail(404);
      return { release: state.activeRelease, place };
    }),
};

/* ---------- Routing ---------- */

function parseRoute() {
  const [path, search = ""] = location.hash.slice(1).split("?");
  const parts = path.split("/").filter(Boolean);
  if (parts[0] === "credits") return { name: "credits" };
  if (parts[0] === "places" && parts[1])
    return { name: "place", id: decodeURIComponent(parts[1]) };
  return {
    name: "places",
    query: queryFromParams(new URLSearchParams(search)),
  };
}
function queryFromParams(params) {
  const query = emptyQuery();
  query.q = params.get("q") || "";
  query.types = params.getAll("type");
  query.districts = params.getAll("district");
  query.levels = params.getAll("priceLevel").map(Number);
  query.weekday = params.get("weekday") || "";
  query.time = params.get("time") || "";
  return query;
}
function queryToHash(query) {
  const params = new URLSearchParams();
  if (query.q.trim()) params.set("q", query.q.trim());
  query.types.forEach((value) => params.append("type", value));
  query.districts.forEach((value) => params.append("district", value));
  query.levels.forEach((value) => params.append("priceLevel", String(value)));
  if (query.weekday) params.set("weekday", query.weekday);
  if (query.time) params.set("time", query.time);
  const search = params.toString();
  return "#/places" + (search ? "?" + search : "");
}
const sameQuery = (a, b) => queryToHash(a) === queryToHash(b);
const cloneQuery = (query) => ({
  ...query,
  types: [...query.types],
  districts: [...query.districts],
  levels: [...query.levels],
});

function applyQuery(query) {
  const target = queryToHash(query);
  if (location.hash === target) {
    state.applied = cloneQuery(query);
    runSearch();
  } else location.hash = target;
}

async function route() {
  const current = parseRoute();
  updateNav(current);
  if (current.name === "credits") return renderCredits();
  if (current.name === "place") return renderPlace(current.id);
  const changed = !sameQuery(current.query, state.applied) || !state.results;
  state.applied = cloneQuery(current.query);
  state.draft = cloneQuery(current.query);
  if (changed || ["error", "unavailable"].includes(state.status)) {
    if (main.querySelector(".discover")) syncDiscover();
    else renderDiscover();
    await ensureOptions();
    runSearch();
  } else {
    renderDiscover();
    restoreFocus();
  }
}
function updateNav(current) {
  const link = document.querySelector('[data-nav="places"]');
  if (current.name === "credits") link.removeAttribute("aria-current");
  else link.setAttribute("aria-current", "page");
}
function focusHeading() {
  const heading = main.querySelector("h1");
  if (heading) {
    heading.setAttribute("tabindex", "-1");
    heading.focus({ preventScroll: false });
  }
}
function restoreFocus() {
  const id = state.returnTo;
  state.returnTo = null;
  const link = id && main.querySelector(`[data-place-link="${id}"]`);
  if (link) {
    link.focus();
    link.scrollIntoView({ block: "center" });
  } else focusHeading();
}

/* ---------- Discovery ---------- */

let options = null;
async function ensureOptions() {
  if (options) return;
  try {
    options = await api.filterOptions();
    renderFilters();
    renderActiveFilters();
  } catch {
    options = null;
  }
}

async function runSearch() {
  const requestId = ++state.requestId;
  state.status = "loading";
  renderResults();
  try {
    const page = await api.search(state.applied, null);
    if (requestId !== state.requestId) return;
    state.results = page;
    state.status = "ready";
    if (!options) await ensureOptions();
    renderResults();
    announce(
      page.items.length
        ? t("resultsUpdated", { n: page.items.length })
        : t("emptyTitle"),
    );
  } catch (error) {
    if (requestId !== state.requestId) return;
    state.results = null;
    state.status = error.status === 503 ? "unavailable" : "error";
    renderResults();
    announce(
      t(state.status === "unavailable" ? "unavailableTitle" : "errorTitle"),
    );
  }
}

async function loadMore() {
  const requestId = ++state.requestId;
  const before = state.results.items.length;
  state.status = "loadingMore";
  renderResults();
  try {
    const page = await api.search(state.applied, state.results.nextCursor);
    if (requestId !== state.requestId) return;
    state.results = {
      release: page.release,
      items: [...state.results.items, ...page.items],
      nextCursor: page.nextCursor,
    };
    state.status = "ready";
    renderResults();
    const first = main.querySelectorAll("[data-place-link]")[before];
    if (first) first.focus();
    announce(t("loadedMore", { n: page.items.length }));
  } catch (error) {
    if (requestId !== state.requestId) return;
    state.status =
      error.status === "stale"
        ? "stale"
        : error.status === 503
          ? "unavailable"
          : "moreError";
    renderResults();
    const notice = main.querySelector(".results-feedback .notice");
    if (notice) notice.focus();
  }
}

function activeFilterCount(query) {
  return (
    query.types.length +
    query.districts.length +
    query.levels.length +
    (query.weekday ? 1 : 0) +
    (query.time ? 1 : 0)
  );
}

function renderDiscover() {
  document.title = `${t("discoverTitle")} · TripMind`;
  main.innerHTML = `
    <div class="discover">
      <div class="page-head">
        <h1>${t("discoverTitle")}</h1>
        <p class="muted">${t("discoverIntro")}</p>
      </div>
      <form class="search-bar" role="search" id="search-form">
        <div class="field">
          <label for="keyword">${t("keyword")}</label>
          <div class="search-row">
            <input id="keyword" name="q" type="search" maxlength="100" autocomplete="off"
              enterkeyhint="search" aria-describedby="keyword-hint"
              value="${escapeHTML(state.applied.q)}" />
            <button class="primary" type="submit">
              <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/></svg>
              <span>${t("search")}</span>
            </button>
          </div>
          <span class="hint" id="keyword-hint">${t("keywordHint")}</span>
        </div>
      </form>
      <div class="discover-grid">
        <aside class="filter-panel" aria-labelledby="filters-heading" id="filter-aside"></aside>
        <section class="results" aria-labelledby="results-heading">
          <div class="results-toolbar">
            <h2 id="results-heading" tabindex="-1">${t("results")}</h2>
            <span class="status-chip" id="release-chip"></span>
            <button type="button" class="filter-toggle" id="filter-toggle"
              aria-haspopup="dialog" aria-controls="filter-dialog"></button>
          </div>
          <div class="active-filters" id="active-filters"></div>
          <div id="results-body"></div>
        </section>
      </div>
      <dialog id="filter-dialog" aria-labelledby="filters-dialog-heading"></dialog>
    </div>`;
  main.querySelector("#search-form").addEventListener("submit", (event) => {
    event.preventDefault();
    const query = cloneQuery(state.applied);
    query.q = main.querySelector("#keyword").value;
    applyQuery(query);
  });
  main
    .querySelector("#filter-toggle")
    .addEventListener("click", openFilterDialog);
  renderFilters();
  renderActiveFilters();
  renderResults();
}

// Keeps focus in place when the filter form itself applied the change.
function syncDiscover() {
  const focused = document.activeElement;
  if (focused && focused.closest("#filters-form")) updateFilterToggle();
  else renderFilters();
  const keyword = main.querySelector("#keyword");
  if (keyword && focused !== keyword) keyword.value = state.applied.q;
}

function checkbox(name, value, label, checked, extra = "") {
  return `<label class="check"><input type="checkbox" name="${name}" value="${escapeHTML(value)}" ${checked ? "checked" : ""} ${extra}/><span>${label}</span></label>`;
}

function filterFormHTML(inDialog) {
  const draft = state.draft;
  if (!options) return `<p class="muted">${t("loading")}</p>`;
  const types = [...options.types].sort((a, b) =>
    collator.compare(
      typeLabel(a.code, a.labelVi),
      typeLabel(b.code, b.labelVi),
    ),
  );
  const districts = options.districts;
  const expanded =
    state.districtsExpanded ||
    draft.districts.some((d) => districts.indexOf(d) >= DISTRICTS_COLLAPSED);
  const shownDistricts = expanded
    ? districts
    : districts.slice(0, DISTRICTS_COLLAPSED);
  const day = draft.weekday;
  const heading = inDialog
    ? `<div class="dialog-head"><h2 id="filters-dialog-heading">${t("filters")}</h2>
        <button type="button" class="icon-button" data-close-dialog aria-label="${t("close")}">
          <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12"/></svg>
        </button></div>`
    : `<h2 id="filters-heading">${t("filters")}</h2>`;
  return `
    ${heading}
    <form class="filters" id="filters-form" novalidate>
      <fieldset>
        <legend>${t("type")}</legend>
        <div class="check-list">
          ${types.map((type) => checkbox("type", type.code, escapeHTML(typeLabel(type.code, type.labelVi)), draft.types.includes(type.code))).join("")}
        </div>
      </fieldset>
      <fieldset>
        <legend>${t("district")}</legend>
        <div class="check-list" id="district-list">
          ${shownDistricts.map((district) => checkbox("district", district, escapeHTML(district), draft.districts.includes(district))).join("")}
        </div>
        <button type="button" class="link-button" id="toggle-districts" aria-expanded="${expanded}" aria-controls="district-list">
          ${expanded ? t("showFewerDistricts") : t("showMoreDistricts", { n: districts.length })}
        </button>
      </fieldset>
      <fieldset>
        <legend>${t("priceLevel")}</legend>
        <div class="level-list">
          ${options.priceLevels
            .map((level) =>
              checkbox(
                "priceLevel",
                level,
                `<span aria-hidden="true">${"₫".repeat(level)}</span><span class="sr-only">${t("priceLevelN", { n: level })}</span>`,
                draft.levels.includes(level),
              ),
            )
            .join("")}
        </div>
      </fieldset>
      <fieldset>
        <legend>${t("openAt")}</legend>
        <div class="open-fields">
          <div class="field">
            <span class="label" id="weekday-label">${t("weekday")}</span>
            <div class="select" data-select>
              <button type="button" class="select-trigger" id="weekday-trigger"
                aria-haspopup="listbox" aria-expanded="false" aria-controls="weekday-list"
                aria-labelledby="weekday-label weekday-trigger">
                <span>${day ? words[locale].days[DAY_KEYS.indexOf(day)] : t("anyDay")}</span>
                <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="m6 9 6 6 6-6"/></svg>
              </button>
              <ul class="select-list" id="weekday-list" role="listbox" aria-labelledby="weekday-label" tabindex="-1" hidden>
                ${["", ...DAY_KEYS]
                  .map(
                    (key, position) =>
                      `<li role="option" id="weekday-option-${key || "any"}" data-value="${key}" aria-selected="${key === day}">${position === 0 ? t("anyDay") : words[locale].days[position - 1]}</li>`,
                  )
                  .join("")}
              </ul>
            </div>
          </div>
          <div class="field">
            <label for="open-time">${t("time")}</label>
            <input id="open-time" type="time" step="60" value="${escapeHTML(draft.time)}" aria-describedby="open-time-hint" />
            <span class="hint" id="open-time-hint">${t("timeHint")}</span>
          </div>
        </div>
        <button type="button" class="secondary" id="open-now">${t("openNow")}</button>
      </fieldset>
      ${
        inDialog
          ? `<div class="dialog-actions"><button type="button" class="secondary" id="clear-draft">${t("clearFilters")}</button><button type="submit" class="primary">${t("apply")}</button></div>`
          : ""
      }
    </form>`;
}

function renderFilters() {
  const aside = main.querySelector("#filter-aside");
  const dialog = main.querySelector("#filter-dialog");
  if (!aside) return;
  updateFilterToggle();
  if (desktop.matches) {
    if (dialog.open) dialog.close();
    dialog.innerHTML = "";
    aside.innerHTML = filterFormHTML(false);
    bindFilterForm(aside, false);
  } else {
    aside.innerHTML = "";
    dialog.innerHTML = filterFormHTML(true);
    bindFilterForm(dialog, true);
  }
}

function updateFilterToggle() {
  const toggle = main.querySelector("#filter-toggle");
  if (!toggle) return;
  const count = activeFilterCount(state.applied);
  toggle.innerHTML = `<svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M4 6h16M7 12h10M10 18h4"/></svg><span>${count ? t("filtersCount", { n: count }) : t("filters")}</span>`;
}

function readDraft(container) {
  const form = container.querySelector("#filters-form");
  const values = (name) =>
    [...form.querySelectorAll(`input[name="${name}"]:checked`)].map(
      (input) => input.value,
    );
  // Hidden district values stay selected while the list is collapsed.
  const visible = new Set(
    [...form.querySelectorAll('input[name="district"]')].map((i) => i.value),
  );
  state.draft.types = values("type");
  state.draft.districts = [
    ...state.draft.districts.filter((d) => !visible.has(d)),
    ...values("district"),
  ];
  state.draft.levels = values("priceLevel").map(Number);
  state.draft.time = form.querySelector("#open-time").value;
}

function bindFilterForm(container, inDialog) {
  const form = container.querySelector("#filters-form");
  if (!form) return;
  const commit = () => {
    readDraft(container);
    // Blur also commits, so skip when nothing changed to avoid re-rendering.
    if (!inDialog && !sameQuery(state.draft, state.applied))
      applyQuery(state.draft);
  };
  form.addEventListener("change", (event) => {
    if (event.target.id === "open-time" && !inDialog) return;
    commit();
  });
  const time = form.querySelector("#open-time");
  time.addEventListener("blur", () => !inDialog && commit());
  time.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      commit();
    }
  });
  form.querySelector("#toggle-districts").addEventListener("click", () => {
    readDraft(container);
    state.districtsExpanded = !state.districtsExpanded;
    renderFilters();
    (desktop.matches ? main : main.querySelector("#filter-dialog"))
      .querySelector("#toggle-districts")
      .focus();
  });
  form.querySelector("#open-now").addEventListener("click", () => {
    readDraft(container);
    const parts = Object.fromEntries(
      new Intl.DateTimeFormat("en-GB", {
        timeZone: "Asia/Ho_Chi_Minh",
        weekday: "short",
        hour: "2-digit",
        minute: "2-digit",
        hourCycle: "h23",
      })
        .formatToParts(new Date())
        .map((part) => [part.type, part.value]),
    );
    state.draft.weekday = parts.weekday.slice(0, 3).toLowerCase();
    state.draft.time = `${parts.hour}:${parts.minute}`;
    form.querySelector("#open-time").value = state.draft.time;
    setWeekdayControl(container, state.draft.weekday);
    if (!inDialog) applyQuery(state.draft);
  });
  bindSelect(container, (value) => {
    readDraft(container);
    state.draft.weekday = value;
    setWeekdayControl(container, value);
    if (!inDialog) applyQuery(state.draft);
  });
  if (inDialog) {
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      readDraft(container);
      container.close();
      applyQuery(state.draft);
    });
    container.querySelector("#clear-draft").addEventListener("click", () => {
      state.draft = { ...emptyQuery(), q: state.draft.q };
      renderFilters();
      main.querySelector("#filter-dialog #clear-draft").focus();
    });
    container
      .querySelector("[data-close-dialog]")
      .addEventListener("click", () => container.close());
  }
}

function setWeekdayControl(container, value) {
  container.querySelector("#weekday-trigger span").textContent = value
    ? words[locale].days[DAY_KEYS.indexOf(value)]
    : t("anyDay");
  container
    .querySelectorAll("#weekday-list [role=option]")
    .forEach((item) =>
      item.setAttribute("aria-selected", String(item.dataset.value === value)),
    );
}

function bindSelect(container, onCommit) {
  const trigger = container.querySelector("#weekday-trigger");
  const list = container.querySelector("#weekday-list");
  const items = [...list.querySelectorAll("[role=option]")];
  let active = Math.max(
    0,
    items.findIndex((item) => item.getAttribute("aria-selected") === "true"),
  );
  const highlight = (position) => {
    active = (position + items.length) % items.length;
    items.forEach((item, i) => item.classList.toggle("active", i === active));
    list.setAttribute("aria-activedescendant", items[active].id);
    items[active].scrollIntoView({ block: "nearest" });
  };
  const open = () => {
    list.hidden = false;
    trigger.setAttribute("aria-expanded", "true");
    highlight(active);
    list.focus();
  };
  const close = (refocus = true) => {
    list.hidden = true;
    trigger.setAttribute("aria-expanded", "false");
    if (refocus) trigger.focus();
  };
  const commit = (position) => {
    items.forEach((item, i) =>
      item.setAttribute("aria-selected", String(i === position)),
    );
    close();
    onCommit(items[position].dataset.value);
  };
  trigger.addEventListener("click", () => (list.hidden ? open() : close()));
  trigger.addEventListener("keydown", (event) => {
    if (["ArrowDown", "ArrowUp", "Enter", " "].includes(event.key)) {
      event.preventDefault();
      open();
    }
  });
  list.addEventListener("keydown", (event) => {
    const keys = {
      ArrowDown: () => highlight(active + 1),
      ArrowUp: () => highlight(active - 1),
      Home: () => highlight(0),
      End: () => highlight(items.length - 1),
      Enter: () => commit(active),
      " ": () => commit(active),
      Escape: () => close(),
      Tab: () => close(false),
    };
    if (keys[event.key]) {
      if (event.key !== "Tab") event.preventDefault();
      event.stopPropagation();
      keys[event.key]();
    }
  });
  items.forEach((item, position) => {
    item.addEventListener("click", () => commit(position));
    item.addEventListener("pointermove", () => highlight(position));
  });
  list.addEventListener("focusout", (event) => {
    if (!list.hidden && event.relatedTarget !== trigger) close(false);
  });
}

function openFilterDialog() {
  state.draft = cloneQuery(state.applied);
  renderFilters();
  const dialog = main.querySelector("#filter-dialog");
  dialog.showModal();
  dialog.querySelector("input, button").focus();
  dialog.addEventListener(
    "close",
    () => main.querySelector("#filter-toggle")?.focus(),
    { once: true },
  );
}

function renderActiveFilters() {
  const holder = main.querySelector("#active-filters");
  if (!holder) return;
  const query = state.applied;
  const chips = [];
  const typeName = (code) => {
    const type = options?.types.find((entry) => entry.code === code);
    return typeLabel(code, type ? type.labelVi : code);
  };
  if (query.q.trim()) chips.push(["q", query.q.trim(), `“${query.q.trim()}”`]);
  query.types.forEach((code) => chips.push(["type", code, typeName(code)]));
  query.districts.forEach((d) => chips.push(["district", d, d]));
  query.levels.forEach((level) =>
    chips.push(["priceLevel", level, t("priceLevelN", { n: level })]),
  );
  if (query.weekday)
    chips.push([
      "weekday",
      query.weekday,
      words[locale].days[DAY_KEYS.indexOf(query.weekday)],
    ]);
  if (query.time)
    chips.push(["time", query.time, formatTime(toMinutes(query.time))]);
  if (!chips.length) {
    holder.innerHTML = "";
    return;
  }
  holder.innerHTML = `
    <ul class="chips" aria-label="${t("activeFilters")}">
      ${chips
        .map(
          ([name, value, label]) => `<li class="chip">${escapeHTML(label)}
          <button type="button" data-remove="${name}" data-value="${escapeHTML(value)}" aria-label="${escapeHTML(t("removeFilter", { name: label }))}">
            <svg aria-hidden="true" viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round"><path d="M18 6 6 18M6 6l12 12"/></svg>
          </button></li>`,
        )
        .join("")}
    </ul>
    <button type="button" class="link-button" id="clear-all">${t("clearFilters")}</button>`;
  holder.querySelectorAll("[data-remove]").forEach((button) =>
    button.addEventListener("click", () => {
      const query = cloneQuery(state.applied);
      const { remove, value } = button.dataset;
      if (remove === "q") query.q = "";
      if (remove === "type")
        query.types = query.types.filter((v) => v !== value);
      if (remove === "district")
        query.districts = query.districts.filter((v) => v !== value);
      if (remove === "priceLevel")
        query.levels = query.levels.filter((v) => v !== Number(value));
      if (remove === "weekday") query.weekday = "";
      if (remove === "time") query.time = "";
      state.returnTo = null;
      applyQuery(query);
      setTimeout(() => main.querySelector("#results-heading")?.focus(), 0);
    }),
  );
  holder.querySelector("#clear-all").addEventListener("click", () => {
    applyQuery(emptyQuery());
    setTimeout(() => main.querySelector("#keyword")?.focus(), 0);
  });
}

function primaryImage(place) {
  return place.images.length ? imageSource(place, 0) : DEFAULT_IMAGE;
}
function imageSource(place, position) {
  if (state.imageFailure && place.id === "p002" && position === 0)
    return "assets/missing-image.jpg";
  const hue =
    (parseInt(place.id.replace(/\D/g, ""), 10) * 47 + position * 70) % 360;
  const initial = escapeHTML(place.nameVi.trim().charAt(0));
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><defs><linearGradient id="g" x2="1" y2="1"><stop offset="0" stop-color="hsl(${hue} 45% 42%)"/><stop offset="1" stop-color="hsl(${(hue + 40) % 360} 55% 68%)"/></linearGradient></defs><rect width="400" height="300" fill="url(#g)"/><path d="M0 220 C100 190 160 250 260 210 S360 190 400 200 V300 H0Z" fill="#fff3"/><text x="200" y="170" fill="#fff" font-family="system-ui,sans-serif" font-size="96" font-weight="700" text-anchor="middle">${initial}</text><text x="16" y="286" fill="#fffc" font-family="system-ui,sans-serif" font-size="16">${position + 1}</text></svg>`;
  return "data:image/svg+xml;charset=utf-8," + encodeURIComponent(svg);
}
function useDefaultOnError(root) {
  root.querySelectorAll("img[data-place-image]").forEach((img) => {
    img.addEventListener(
      "error",
      () => {
        img.src = DEFAULT_IMAGE;
        img.alt = "";
        img.parentElement.querySelector(".sim-badge")?.remove();
        const caption = img.closest("figure")?.querySelector("figcaption");
        if (caption) caption.textContent = t("defaultImage");
      },
      { once: true },
    );
  });
}

function cardHTML(place) {
  const image = primaryImage(place);
  const isDefault = image === DEFAULT_IMAGE;
  return `<li>
    <a class="place-card" href="#/places/${place.id}" data-place-link="${place.id}">
      <span class="media">
        <img data-place-image src="${image}" alt="" width="400" height="300" loading="lazy" ${isDefault ? 'class="default-image"' : ""} />
        ${isDefault ? "" : `<span class="sim-badge" aria-hidden="true">${t("photoSimulated")}</span>`}
      </span>
      <span class="place-card-body">
        <h3>${escapeHTML(displayName(place))}</h3>
        <span class="muted">${escapeHTML(typeLabel(place.type, place.typeVi))} · ${escapeHTML(place.district)}</span>
        <span class="price-level"><span aria-hidden="true">${"₫".repeat(place.priceLevel)}<span class="faint">${"₫".repeat(4 - place.priceLevel)}</span></span><span class="sr-only">${t("priceLevelN", { n: place.priceLevel })}</span></span>
      </span>
    </a>
  </li>`;
}

function noticeHTML(kind, title, copy, action, actionLabel) {
  return `<div class="notice ${kind}" tabindex="-1" role="${kind === "error" ? "alert" : "status"}">
      <strong>${title}</strong>
      <p>${copy}</p>
      ${action ? `<button type="button" class="secondary" data-action-button="${action}">${actionLabel}</button>` : ""}
    </div>`;
}

function renderResults() {
  const body = main.querySelector("#results-body");
  if (!body) return;
  renderActiveFilters();
  const chip = main.querySelector("#release-chip");
  chip.textContent = state.results
    ? t("releaseLabel", { release: state.results.release })
    : "";
  chip.hidden = !state.results;
  const results = state.results;
  const loading = state.status === "loading";
  body.setAttribute(
    "aria-busy",
    String(loading || state.status === "loadingMore"),
  );
  if (loading && !results) {
    body.innerHTML = `<p class="loading-line"><span class="spinner" aria-hidden="true"></span>${t("loading")}</p>
      <ul class="place-grid skeleton" aria-hidden="true">${"<li><span></span></li>".repeat(6)}</ul>`;
    return;
  }
  if (state.status === "unavailable" && !results) {
    body.innerHTML = noticeHTML(
      "pending",
      t("unavailableTitle"),
      t("unavailableCopy"),
      "retry",
      t("retry"),
    );
    bindResultActions(body);
    return;
  }
  if (state.status === "error" && !results) {
    body.innerHTML = noticeHTML(
      "error",
      t("errorTitle"),
      t("errorCopy"),
      "retry",
      t("retry"),
    );
    bindResultActions(body);
    return;
  }
  if (!results) {
    body.innerHTML = "";
    return;
  }
  if (!results.items.length) {
    body.innerHTML = `<div class="empty">
        <h3>${t("emptyTitle")}</h3>
        <p class="muted">${t("emptyCopy")}</p>
        ${activeFilterCount(state.applied) || state.applied.q ? `<button type="button" class="secondary" data-action-button="clear">${t("clearFilters")}</button>` : ""}
      </div>`;
    bindResultActions(body);
    return;
  }
  let feedback = "";
  if (state.status === "stale")
    feedback = noticeHTML(
      "pending",
      t("staleTitle"),
      t("staleCopy"),
      "restart",
      t("reloadFirst"),
    );
  else if (state.status === "unavailable")
    feedback = noticeHTML(
      "pending",
      t("unavailableTitle"),
      t("unavailableCopy"),
      "more",
      t("retry"),
    );
  else if (state.status === "moreError")
    feedback = noticeHTML(
      "error",
      t("errorTitle"),
      t("errorCopy"),
      "more",
      t("retry"),
    );
  else if (results.nextCursor)
    feedback = `<button type="button" class="secondary load-more" data-action-button="more" ${state.status === "loadingMore" ? "disabled" : ""}>
        ${state.status === "loadingMore" ? `<span class="spinner" aria-hidden="true"></span>${t("loading")}` : t("loadMore")}
      </button>`;
  else feedback = `<p class="muted">${t("noMore")}</p>`;
  body.innerHTML = `
    ${loading ? `<p class="loading-line"><span class="spinner" aria-hidden="true"></span>${t("loading")}</p>` : ""}
    <ul class="place-grid ${loading ? "refreshing" : ""}">${results.items.map(cardHTML).join("")}</ul>
    <div class="results-feedback">
      <p class="muted count">${t("shown", { n: results.items.length })}</p>
      ${feedback}
    </div>`;
  useDefaultOnError(body);
  body
    .querySelectorAll("[data-place-link]")
    .forEach((link) =>
      link.addEventListener(
        "click",
        () => (state.returnTo = link.dataset.placeLink),
      ),
    );
  bindResultActions(body);
}

function bindResultActions(body) {
  body.querySelectorAll("[data-action-button]").forEach((button) =>
    button.addEventListener("click", () => {
      const action = button.dataset.actionButton;
      if (action === "more") loadMore();
      if (action === "retry") {
        ensureOptions();
        runSearch();
      }
      if (action === "clear") applyQuery(emptyQuery());
      if (action === "restart") {
        state.results = null;
        runSearch().then(() => main.querySelector("#results-heading")?.focus());
      }
    }),
  );
}

/* ---------- Place details ---------- */

function periodsText(place, day) {
  const periods = place.hours[day];
  if (!periods.length) return t("closed");
  return periods
    .map(([opens, closes]) => {
      const end = toMinutes(closes);
      return `${formatTime(toMinutes(opens))}–${formatTime(end)}${end > 1440 ? ` (${t("nextDay")})` : ""}`;
    })
    .join(", ");
}

function mapHTML(place) {
  const name = escapeHTML(displayName(place));
  const osm = `https://www.openstreetmap.org/?mlat=${place.lat}&mlon=${place.lon}#map=17/${place.lat}/${place.lon}`;
  return `
    <figure class="map" aria-label="${escapeHTML(t("mapLabel", { name: displayName(place) }))}">
      <svg viewBox="0 0 320 200" aria-hidden="true" preserveAspectRatio="xMidYMid slice">
        <rect width="320" height="200" class="map-land"/>
        <path d="M-10 150 C60 120 120 180 200 140 S300 110 330 125 V210 H-10Z" class="map-river"/>
        <path d="M0 60 H320 M0 100 H320 M90 0 V200 M200 0 V200 M30 0 L290 200" class="map-street"/>
        ${place.precision === "street" ? '<circle cx="160" cy="88" r="34" class="map-area"/>' : ""}
        <path d="M160 52c-14 0-24 10-24 23 0 17 24 39 24 39s24-22 24-39c0-13-10-23-24-23Z" class="map-pin"/>
        <circle cx="160" cy="75" r="8" fill="#fff"/>
      </svg>
      <span class="map-badge">${t("mapSimulated")}</span>
      <figcaption class="map-attribution"><a href="https://www.openstreetmap.org/copyright">${t("osmAttribution")}</a></figcaption>
    </figure>
    <dl class="facts">
      <div><dt>${t("address")}</dt><dd>${escapeHTML(place.address)}</dd></div>
      <div><dt>${t("coordinates")}</dt><dd>${place.lat.toFixed(5)}, ${place.lon.toFixed(5)}</dd></div>
    </dl>
    ${place.precision === "street" ? `<p class="status-chip pending-chip">${t("approximate")}</p>` : ""}
    <a href="${osm}">${t("openInOsm")} <span class="sr-only">– ${name}</span></a>`;
}

function optionHTML(option) {
  const relation = option.relation
    ? option.relation === "unresolved"
      ? `<span class="status-chip pending-chip">${t("unresolved")}</span>`
      : `<span class="muted">${t(option.relation)}</span>`
    : "";
  return `<li class="option">
      <span class="option-name">${escapeHTML(option.name)}</span>
      <span class="option-meta"><span class="kind">${t(option.kind)}</span><strong>${option.priceVnd === 0 ? t("free") : formatMoney(option.priceVnd)}</strong></span>
      ${relation}
    </li>`;
}

async function renderPlace(id) {
  const back = state.results ? queryToHash(state.applied) : "#/places";
  main.innerHTML = `<div class="details"><a class="back" href="${back}">← ${t("back")}</a>
    <p class="loading-line" role="status"><span class="spinner" aria-hidden="true"></span>${t("loadingDetails")}</p></div>`;
  document.title = `${t("loadingDetails")} · TripMind`;
  let response;
  try {
    response = await api.place(id);
  } catch (error) {
    if (parseRoute().id !== id) return;
    if (error.status === 404) {
      document.title = `${t("notFoundTitle")} · TripMind`;
      main.innerHTML = `<div class="details narrow">
          <h1>${t("notFoundTitle")}</h1>
          <p class="muted">${t("notFoundCopy")}</p>
          <a class="button-link primary" href="#/places">${t("backToDiscover")}</a>
        </div>`;
    } else {
      const unavailable = error.status === 503;
      document.title = `${t(unavailable ? "unavailableTitle" : "errorTitle")} · TripMind`;
      main.innerHTML = `<div class="details narrow"><a class="back" href="${back}">← ${t("back")}</a>
          <h1>${t(unavailable ? "unavailableTitle" : "errorTitle")}</h1>
          ${noticeHTML(unavailable ? "pending" : "error", t(unavailable ? "unavailableTitle" : "errorTitle"), t(unavailable ? "unavailableCopy" : "errorCopy"), "retry-place", t("retry"))}
        </div>`;
      main
        .querySelector('[data-action-button="retry-place"]')
        .addEventListener("click", () => renderPlace(id));
    }
    focusHeading();
    return;
  }
  if (parseRoute().id !== id) return;
  const place = response.place;
  const name = displayName(place);
  const otherName = locale === "en" ? place.nameVi : place.nameEn;
  document.title = `${name} · TripMind`;
  const images = place.images.length
    ? place.images
        .map(
          (image, position) => `<figure class="${position === 0 ? "lead" : ""}">
            <span class="media">
              <img data-place-image src="${imageSource(place, position)}" alt="${escapeHTML(name)}" width="400" height="300" ${position === 0 ? 'fetchpriority="high"' : 'loading="lazy"'} />
              <span class="sim-badge" aria-hidden="true">${t("photoSimulated")}</span>
            </span>
            <figcaption>${escapeHTML(t("photoBy", { author: image.author }))} ·
              ${image.licenseUrl ? `<a href="${escapeHTML(image.licenseUrl)}">${escapeHTML(image.license)}</a>` : escapeHTML(image.license)} ·
              <a href="${escapeHTML(image.sourcePageUrl)}">${t("sourcePage")}</a></figcaption>
          </figure>`,
        )
        .join("")
    : `<figure class="lead"><img src="${DEFAULT_IMAGE}" alt="" width="400" height="300" class="default-image" /><figcaption>${t("defaultImage")}</figcaption></figure>`;
  const today = (new Date().getDay() + 6) % 7;
  main.innerHTML = `
    <article class="details">
      <a class="back" href="${back}">← ${t("back")}</a>
      <div class="details-head">
        <h1>${escapeHTML(name)}</h1>
        ${otherName && otherName !== name ? `<p class="muted" lang="${locale === "en" ? "vi" : "en"}">${escapeHTML(otherName)}</p>` : ""}
        <ul class="tags">
          <li class="status-chip">${escapeHTML(typeLabel(place.type, place.typeVi))}</li>
          <li class="status-chip">${escapeHTML(place.district)}</li>
          <li class="status-chip"><span aria-hidden="true">${"₫".repeat(place.priceLevel)}</span><span class="sr-only">${t("priceLevelN", { n: place.priceLevel })}</span></li>
        </ul>
      </div>
      <div class="details-grid">
        <div class="details-main">
          <section aria-labelledby="photos-heading">
            <h2 id="photos-heading" class="sr-only">${t("photos")}</h2>
            <div class="gallery ${place.images.length > 1 ? "multi" : ""}">${images}</div>
          </section>
          <section aria-labelledby="about-heading">
            <h2 id="about-heading">${t("about")}</h2>
            <p class="prose" lang="vi">${escapeHTML(place.description)}</p>
          </section>
          <section aria-labelledby="prices-heading">
            <h2 id="prices-heading">${t("prices")}</h2>
            <dl class="facts"><div><dt>${t("listedPrice")}</dt><dd>${place.listedVisitPriceVnd === 0 ? t("free") : formatMoney(place.listedVisitPriceVnd)}</dd></div></dl>
            <h3>${t("options")}</h3>
            ${place.options.length ? `<ul class="option-list">${place.options.map(optionHTML).join("")}</ul>` : `<p class="muted">${t("noOptions")}</p>`}
          </section>
          <section aria-labelledby="sources-heading">
            <h2 id="sources-heading">${t("sources")}</h2>
            <ul class="sources">
              ${place.sources
                .map(
                  (
                    source,
                  ) => `<li><a href="${escapeHTML(source.url)}">${escapeHTML(new URL(source.url).hostname.replace(/^www\./, ""))}</a>
                  <span class="muted">${source.covers.map((topic) => words[locale].topics[topic] || topic).join(", ")}</span></li>`,
                )
                .join("")}
            </ul>
            <p class="muted">${t("checkedOn", { date: formatDate(place.checkedOn) })} · ${t("releaseLabel", { release: response.release })}</p>
          </section>
        </div>
        <aside class="details-side">
          <section class="panel" aria-labelledby="hours-heading">
            <h2 id="hours-heading">${t("hours")}</h2>
            <table class="hours">
              <tbody>
                ${DAY_KEYS.map((_, day) => `<tr${day === today ? ' class="today"' : ""}><th scope="row">${words[locale].days[day]}</th><td>${periodsText(place, day)}</td></tr>`).join("")}
              </tbody>
            </table>
            ${place.hours.some((periods) => periods.length > 1) ? `<p class="hint">${t("breakNote")}</p>` : ""}
            ${place.note ? `<p class="note" lang="vi">${escapeHTML(place.note)}</p>` : ""}
          </section>
          <section class="panel" aria-labelledby="location-heading">
            <h2 id="location-heading">${t("location")}</h2>
            ${mapHTML(place)}
          </section>
        </aside>
      </div>
    </article>`;
  useDefaultOnError(main);
  focusHeading();
}

/* ---------- Credits ---------- */

function renderCredits() {
  document.title = `${t("creditsTitle")} · TripMind`;
  main.innerHTML = `<div class="details narrow credits">
      <h1>${t("creditsTitle")}</h1>
      <p class="muted">${t("creditsIntro")}</p>
      <ul class="credit-list">
        <li><h2><a href="https://www.openstreetmap.org/copyright">OpenStreetMap</a></h2><p>${t("osmCredit")}</p></li>
        <li><h2><a href="https://commons.wikimedia.org/">Wikimedia Commons</a></h2><p>${t("wikimediaCredit")}</p></li>
        <li><h2><a href="https://open-meteo.com/">Open-Meteo</a></h2><p>${t("openMeteoCredit")}</p></li>
      </ul>
      <a href="#/places">${t("backToDiscover")}</a>
    </div>`;
  focusHeading();
}

/* ---------- Shell: language, theme, prototype panel ---------- */

function translateShell() {
  document.documentElement.lang = locale;
  document.querySelectorAll("[data-t]").forEach((node) => {
    node.textContent = t(node.dataset.t);
  });
  document.querySelector("#site-nav").setAttribute("aria-label", t("mainNav"));
  document
    .querySelector("#preferences")
    .setAttribute("aria-label", t("preferences"));
  const localeTrigger = document.querySelector("#locale-trigger");
  const localeName = locale === "vi" ? "Tiếng Việt" : "English";
  // The accessible name includes the visible value (WCAG 2.5.3).
  localeTrigger.setAttribute("aria-label", `${t("language")}: ${localeName}`);
  localeTrigger.querySelector("span").textContent = localeName;
  document.querySelectorAll("[data-locale]").forEach((button) => {
    button.querySelector("span").textContent =
      button.dataset.locale === locale ? "✓" : "";
    button.setAttribute(
      "aria-current",
      String(button.dataset.locale === locale),
    );
  });
  const theme = document.documentElement.dataset.theme;
  const themeTrigger = document.querySelector("#theme-trigger");
  themeTrigger.setAttribute("aria-label", `${t("theme")}: ${t(theme)}`);
  themeTrigger.querySelector("span").textContent = t(theme);
  document.querySelectorAll("[data-theme]").forEach((button) => {
    if (button === document.documentElement) return;
    button.childNodes[0].textContent = t(button.dataset.theme) + " ";
    button.querySelector("span").textContent =
      button.dataset.theme === theme ? "✓" : "";
    button.setAttribute("aria-current", String(button.dataset.theme === theme));
  });
}

document.querySelectorAll(".preferences details").forEach((details) => {
  details.addEventListener("toggle", () => {
    if (details.open)
      document
        .querySelectorAll(".preferences details")
        .forEach((other) => other !== details && (other.open = false));
  });
  details.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && details.open) {
      details.open = false;
      details.querySelector("summary").focus();
    }
  });
});
document.addEventListener("click", (event) => {
  document.querySelectorAll(".preferences details[open]").forEach((details) => {
    if (!details.contains(event.target)) details.open = false;
  });
});
document.querySelectorAll("[data-locale]").forEach((button) =>
  button.addEventListener("click", () => {
    locale = button.dataset.locale;
    localStorage.setItem("tripmind-locale", locale);
    button.closest("details").open = false;
    translateShell();
    rerenderCurrent();
    document.querySelector("#locale-trigger").focus();
  }),
);
document.querySelectorAll("button[data-theme]").forEach((button) =>
  button.addEventListener("click", () => {
    document.documentElement.dataset.theme = button.dataset.theme;
    localStorage.setItem("tripmind-theme", button.dataset.theme);
    button.closest("details").open = false;
    translateShell();
    document.querySelector("#theme-trigger").focus();
  }),
);

function rerenderCurrent() {
  const current = parseRoute();
  if (current.name === "places") {
    // Browse order follows the display language, so start a new search.
    const focusId = document.activeElement?.dataset?.placeLink;
    renderDiscover();
    runSearch().then(() => {
      if (focusId)
        main.querySelector(`[data-place-link="${focusId}"]`)?.focus();
    });
  } else route();
}

const demoToggle = document.querySelector("#demo-toggle");
const demoPanel = document.querySelector("#demo-panel");
const scenarioStatus = document.querySelector("#scenario-status");
demoToggle.addEventListener("click", () => {
  demoPanel.hidden = !demoPanel.hidden;
  demoToggle.setAttribute("aria-expanded", String(!demoPanel.hidden));
});
document.querySelectorAll("[data-scenario]").forEach((button) =>
  button.addEventListener("click", () => {
    state.scenario = button.dataset.scenario;
    scenarioStatus.textContent = t("scenarioSet", {
      name: t(button.dataset.t),
    });
  }),
);
document.querySelectorAll("[data-action]").forEach((button) =>
  button.addEventListener("click", () => {
    const action = button.dataset.action;
    if (action === "activate") {
      state.activeRelease = "hcm-r2";
      scenarioStatus.textContent = t("releaseActivated");
    }
    if (action === "image-failure") {
      state.imageFailure = true;
      scenarioStatus.textContent = t("scenarioSet", {
        name: t("imageFailure"),
      });
    }
    if (action === "fixture") location.hash = "#/places/p900";
    if (action === "unknown") location.hash = "#/places/p999";
  }),
);
document.querySelector("#reset").addEventListener("click", () => {
  state = initialState();
  options = null;
  scenarioStatus.textContent = t("scenarioSet", { name: t("normal") });
  if (location.hash === "#/places") route();
  else location.hash = "#/places";
});

desktop.addEventListener("change", () => {
  if (parseRoute().name === "places") renderFilters();
});
// The hash router owns location.hash, so the skip link moves focus directly.
document.querySelector(".skip").addEventListener("click", (event) => {
  event.preventDefault();
  main.focus();
});
document.querySelector("#footer-year").textContent = String(
  new Date().getFullYear(),
);
addEventListener("hashchange", route);
translateShell();
if (!location.hash) history.replaceState(null, "", "#/places");
route();
