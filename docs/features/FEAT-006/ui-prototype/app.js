import {
  guests,
  candidates,
  findPlace,
  places,
  prices,
  fixture,
  draftFor,
} from "./data/fixtures.js?v=5";

const plansStorageName = "tripmind-feat006-plans-v2";
const legacyStorageName = "tripmind-feat006-prototype-v1";
const main = document.querySelector("main");
const header = document.querySelector("#header");
const footer = document.querySelector("footer");
const dialog = document.querySelector("dialog");
const live = document.querySelector("#announce");
const thumbnail = "../../FEAT-002/ui-prototype/assets/default-place.svg";

const records = load();
const routedPlanId = () =>
  /^#\/(?:plans|schedules)\/([\w-]+)(?:\/agent)?$/.exec(location.hash)?.[1];
const plannerPath = (id) => "/plans/" + id;
const schedulePath = (id) => "/schedules/" + id;
let planId = records.has(routedPlanId()) ? routedPlanId() : "saigon";
let app = records.get(planId);
let sessionPath = plannerPath(planId);
let runPath = sessionPath + "/agent";
let savedPath = schedulePath(planId);
let locale = localStorage.getItem("tripmind-locale") === "en" ? "en" : "vi";
let theme = localStorage.getItem("tripmind-theme") || "system";
let selectedPerson = app.people[0];
let timer;
let dialogAction;
let dialogTrigger;
let draftError = "";
let inspectSelection = false;
let announcementFrame;
const v = (vi, en) => (locale === "vi" ? vi : en);
const e = (value) =>
  String(value ?? "").replace(
    /[&<>"']/g,
    (char) =>
      ({
        "&": "&amp;",
        "<": "&lt;",
        ">": "&gt;",
        '"': "&quot;",
        "'": "&#39;",
      })[char],
  );
const scoreOf = (place, person) => place.scores[person % 3];
const reasonFor = (place, person, lang) =>
  place[lang][person % 3]
    .replace(" của Linh", "")
    .replace("Linh’s interest", "an interest")
    .replace(" của An", "")
    .replace("An’s interest", "an interest");
const fmt = (amount) =>
  new Intl.NumberFormat(locale === "vi" ? "vi-VN" : "en-GB", {
    style: "currency",
    currency: "VND",
  }).format(amount);
const dateText = (date) =>
  new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-GB", {
    day: "numeric",
    month: "short",
    year: "numeric",
    timeZone: "UTC",
  }).format(new Date(date + "T00:00:00Z"));
const placeName = (id) => {
  const place = findPlace(id);
  return (
    place && (locale === "en" ? place.nameEn || place.nameVi : place.nameVi)
  );
};
const steps = () => [
  v("Đề xuất địa điểm", "Place proposal"),
  v("Tạo lịch trình", "Build itinerary"),
  v("Xem và lưu lịch", "Review and save"),
];
const active = () =>
  ["queued", "searching", "building", "checking", "repairing"].includes(
    app.run?.step,
  );
const runCurrent = () =>
  app.run &&
  app.run.inputRevision === app.inputRevision &&
  !app.closed &&
  !app.saved;
const route = () => location.hash.slice(1) || runPath;
const canEditSelection = () =>
  runCurrent() &&
  app.run.editable &&
  ["proposal", "completed", "limited"].includes(app.run.step);
const button = (
  label,
  action,
  { primary = false, disabled = false, attrs = "" } = {},
) =>
  `<button type="button"${primary ? ' class="primary"' : ""} data-action="${action}" ${attrs}${disabled ? " disabled" : ""}>${e(label)}</button>`;
const link = (label, path, cls = "text-link") =>
  `<a class="${cls}" href="${path.startsWith("/") ? "#" : ""}${e(path)}">${e(label)}</a>`;
const icon = (name) => {
  const paths = {
    arrow: '<path d="m12 19-7-7 7-7m-7 7h14"/>',
    calendar:
      '<rect x="3" y="5" width="18" height="16" rx="2"/><path d="M16 3v4M8 3v4M3 10h18"/>',
    close: '<path d="m6 6 12 12M18 6 6 18"/>',
    people:
      '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2m20 0v-2a4 4 0 0 0-3-3.9M16 3.1a4 4 0 0 1 0 7.8"/><circle cx="9" cy="7" r="4"/>',
    wallet:
      '<path d="M20 8V6a2 2 0 0 0-2-2H6a3 3 0 1 0 0 6h14a2 2 0 0 1 2 2v4a2 2 0 0 1-2 2H6a3 3 0 0 1-3-3V7m15 7h.01"/>',
    chevron: '<path d="m6 9 6 6 6-6"/>',
    globe:
      '<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a15 15 0 0 1 0 18 15 15 0 0 1 0-18"/>',
    sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M5 5l2 2m10 10 2 2M5 19l2-2M17 7l2-2"/>',
  };
  return `<svg class="icon" aria-hidden="true" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">${paths[name]}</svg>`;
};
const brand =
  '<svg viewBox="0 0 155 32" aria-hidden="true" preserveAspectRatio="xMinYMid slice"><rect width="32" height="32" rx="8" fill="#075c53"/><path d="M7 9h18M16 9v17" fill="none" stroke="#fff" stroke-width="3" stroke-linecap="round"/><circle cx="7" cy="9" r="3" fill="#fff"/><circle cx="16" cy="26" r="3" fill="#fff"/><text x="40" y="24" fill="currentColor" font-family="system-ui,sans-serif" font-size="23" font-weight="750">TripMind</text></svg>';
const scenes = () => [
  ["start", v("Bắt đầu chuyến mới", "Start a new trip")],
  ["review", v("Duyệt đề xuất", "Review proposal")],
  ["largeGroup", v("Đề xuất cho nhóm 20 người", "Review for 20 travelers")],
  ["partial", v("Chỉ có ba địa điểm", "Three eligible places")],
  ["emptyProposal", v("Không có địa điểm", "No eligible places")],
  ["reconnect", v("Mất luồng tiến độ", "Progress stream interrupted")],
  [
    "limited",
    v("Chạm giới hạn, có lịch cần sửa", "Limit reached, checked draft"),
  ],
  [
    "unchecked",
    v("Chạm giới hạn, chỉ xem trước", "Limit reached, preview only"),
  ],
  ["failed", v("Dịch vụ AI gián đoạn", "AI service unavailable")],
  [
    "selectionRace",
    v("Lựa chọn đã đổi ở tab khác", "Selection changed elsewhere"),
  ],
  ["adoptionRace", v("Bản nháp đã đổi ở tab khác", "Draft changed elsewhere")],
  ["queue", v("Hàng đợi đang đầy", "Queue temporarily full")],
  ["editor", v("Chỉnh lịch và số lượng", "Edit itinerary and quantities")],
  ["price", v("Giá đổi khi lưu", "Estimate changed at Save")],
  ["saved", v("Lịch nhóm đã lưu", "Saved group itinerary")],
  ["cap", v("Một người vượt giới hạn chi phí", "Traveler over spending cap")],
  ["release", v("Dữ liệu tạm thời không có", "Checked data unavailable")],
  ["cancelled", v("Phiên đã hủy", "Cancelled workspace")],
  ["signin", v("Chưa đăng nhập", "Signed out")],
  ["denied", v("Tài khoản không phù hợp", "Ineligible account")],
  ["missing", v("Không tìm thấy lịch riêng tư", "Private plan not found")],
];

function load() {
  try {
    const stored = JSON.parse(sessionStorage.getItem(plansStorageName));
    if (Array.isArray(stored) && stored.some(([id]) => id === "saigon"))
      return new Map(stored);
    const previous = JSON.parse(sessionStorage.getItem(legacyStorageName));
    if (previous?.people?.length) return new Map([["saigon", previous]]);
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
  }
  return new Map([["saigon", fixture("review")]]);
}

function write() {
  records.delete(planId);
  records.set(planId, app);
  sessionStorage.setItem(plansStorageName, JSON.stringify([...records]));
}

function selectPlan(id, record) {
  clearTimeout(timer);
  planId = id;
  app = record;
  sessionPath = plannerPath(id);
  runPath = sessionPath + "/agent";
  savedPath = schedulePath(id);
  selectedPerson = app.people[0];
  draftError = "";
}

function say(message) {
  live.textContent = "";
  cancelAnimationFrame(announcementFrame);
  announcementFrame = requestAnimationFrame(() => {
    live.textContent = message;
  });
}

function go(path) {
  if (route() === path) render(true);
  else location.hash = path;
}

function tripBrief(trip = app) {
  const dates =
    dateText(trip.start) +
    (trip.start === trip.end ? "" : " – " + dateText(trip.end));
  return `<div class="trip-brief" aria-label="${v("Thông tin chuyến đi", "Trip details")}">
    <span>${icon("calendar")}${e(dates)}</span>
    <span>${icon("people")}${trip.group ? e(trip.people.length > 3 ? v(trip.people.length + " người tham gia", trip.people.length + " travelers") : trip.people.map((id) => guests[id]).join(", ")) : v("Cá nhân", "Individual")}</span>
    <span>${icon("wallet")}${e(fmt(trip.budget))}</span>
  </div>`;
}

function heading(title, detail, { back, brief = false, stage } = {}) {
  document.title = title + " · TripMind";
  return `<div class="page-head">${back ? `<a class="text-link with-icon" href="#${back.path}">${icon("arrow")}${e(back.label)}</a>` : ""}
    <div><h1 id="page-title" tabindex="-1">${e(title)}</h1>${detail ? `<p>${e(detail)}</p>` : ""}</div>
    ${brief ? tripBrief() : ""}
    ${
      stage === undefined
        ? ""
        : `<ol class="stage-list" aria-label="${v("Các bước lập lịch", "Planning steps")}">${steps()
            .map(
              (label, i) =>
                `<li ${i <= stage ? "data-reached" : ""} ${i === stage ? 'aria-current="step"' : ""}>${i + 1}. ${e(label)}</li>`,
            )
            .join("")}</ol>`
    }
  </div>`;
}

function notice(title, copy, level = "pending", id = "") {
  return `<div class="notebox ${level}" ${id ? `id="${id}"` : ""}><strong>${e(title)}</strong><p>${e(copy)}</p></div>`;
}

function preferences() {
  const groups = [
    [
      v("Ngôn ngữ", "Language"),
      "globe",
      locale === "vi" ? "VI" : "EN",
      "locale",
      [
        ["vi", "Tiếng Việt"],
        ["en", "English"],
      ],
    ],
    [
      v("Giao diện", "Theme"),
      "sun",
      {
        system: v("Hệ thống", "System"),
        light: v("Sáng", "Light"),
        dark: v("Tối", "Dark"),
      }[theme],
      "theme",
      [
        ["system", v("Hệ thống", "System")],
        ["light", v("Sáng", "Light")],
        ["dark", v("Tối", "Dark")],
      ],
    ],
  ];
  return groups
    .map(
      ([
        label,
        glyph,
        value,
        key,
        options,
      ]) => `<details class="score-picker" data-popup>
    <summary aria-label="${e(label + ", " + value)}">${icon(glyph)}<span class="preference-value">${e(value)}</span></summary>
    <div class="choices">${options.map(([id, title]) => button(title, key, { attrs: `data-value="${id}" aria-pressed="${id === (key === "theme" ? theme : locale)}"` })).join("")}</div>
    </details>`,
    )
    .join("");
}

function shell() {
  document.documentElement.dataset.theme = theme;
  document.documentElement.lang = locale;
  document.querySelector("#skip").textContent = v(
    "Đến nội dung chính",
    "Skip to main content",
  );
  header.innerHTML = `<div class="shell agent-header"><a class="brand" href="#/plans" aria-label="TripMind">${brand}</a>
    <nav aria-label="${v("Điều hướng chính", "Main navigation")}">
      <a href="../../FEAT-002/ui-prototype/">${v("Khám phá", "Discover")}</a>
      ${
        app.access === "signin"
          ? ""
          : `<a href="#/groups">${v("Nhóm", "Groups")}</a>
      <a href="#/plans">${v("Kế hoạch", "Plans")}</a>`
      }
    </nav><div class="preferences">${preferences()}</div></div>`;
  footer.innerHTML = `<details class="scenarios" id="scenarios"><summary>${v("Mô phỏng", "Demo")}</summary><div class="scenario-panel">
    <p>${v("Dữ liệu và thao tác API trong demo được mô phỏng.", "This demo uses simulated data and API actions.")}</p>
    <div class="actions">${scenes()
      .map(([id, label]) =>
        button(label, "scenario", {
          attrs: `data-value="${id}" aria-pressed="${id === app.scene}"`,
        }),
      )
      .join("")}
      ${button(v("Đặt lại demo", "Reset demo"), "reset")}</div></div></details>`;
}

function plans() {
  const savedTab = route().includes("tab=saved");
  const groupOnly = new URLSearchParams(route().split("?")[1]).has("group");
  const items = [...records]
    .reverse()
    .filter(
      ([id, plan]) =>
        (id !== "demo" || planId === id) &&
        plan.access === "creator" &&
        (!groupOnly || plan.group) &&
        (savedTab ? plan.saved : !plan.closed && !plan.saved),
    );
  return (
    '<div class="plans-title">' +
    heading(
      v("Kế hoạch của tôi", "My plans"),
      v(
        "Tiếp tục bản nháp hoặc xem lịch đã lưu.",
        "Resume a draft or view a saved itinerary.",
      ),
    ) +
    `<div class="plans-create">${link(v("Lên kế hoạch", "Plan a trip"), "/plans/new", "button primary")}</div></div>
    <nav class="plans-tabs" aria-label="${v("Danh sách kế hoạch", "Plan lists")}"><a href="#/plans?tab=drafts" ${!savedTab ? 'aria-current="page"' : ""}>${v("Đang lập", "In progress")}</a>
      <a href="#/plans?tab=saved" ${savedTab ? 'aria-current="page"' : ""}>${v("Đã lưu", "Saved")}</a></nav>
    <div class="stack">${
      items.length
        ? items
            .map(
              ([
                id,
                plan,
              ]) => `<section class="panel stack"><h2>${v("Chuyến đi TP. Hồ Chí Minh", "Ho Chi Minh City trip")}</h2>${tripBrief(plan)}
    <p class="muted">${plan.mode === "agent" ? v("Lập lịch với AI", "Plan with AI") : v("Tự lập lịch", "Manual planning")}</p>
    <div>${savedTab ? link(v("Xem lịch đã lưu", "View saved itinerary"), schedulePath(id)) : link(v("Tiếp tục lập lịch", "Resume planning"), plannerPath(id))}</div></section>`,
            )
            .join("")
        : `<section class="panel"><h2>${savedTab ? v("Chưa có lịch đã lưu", "No saved itineraries") : v("Chưa có kế hoạch đang lập", "No plans in progress")}</h2></section>`
    }</div>`
  );
}

function startPage() {
  const fromGroup = route().includes("group=");
  return (
    heading(
      v("Lên kế hoạch chuyến đi", "Plan a trip"),
      v(
        "Chọn cách lập lịch và nhập thông tin chuyến đi.",
        "Choose how to plan and enter your trip details.",
      ),
      { back: { label: v("Kế hoạch của tôi", "My plans"), path: "/plans" } },
    ) +
    `<form id="start-form" class="panel stack" novalidate>
      ${choices(
        v("Cách lập lịch", "Planning mode"),
        "mode",
        [
          [
            "manual",
            v("Tự lập lịch", "Plan manually"),
            v(
              "Bạn tự thêm điểm dừng, sắp xếp giờ và xem chi phí.",
              "Add stops yourself, set their times and review spending.",
            ),
          ],
          [
            "agent",
            v("Lập lịch với AI", "Plan with AI"),
            v(
              "Duyệt địa điểm AI gợi ý, rồi xác nhận để tạo lịch có thể chỉnh sửa.",
              "Review AI suggestions, then confirm to build an editable itinerary.",
            ),
          ],
        ],
        route().includes("mode=agent") ? "agent" : "manual",
      )}
      ${choices(
        v("Ai sẽ đi?", "Who is going?"),
        "scope",
        [
          ["group", v("Nhóm", "Group")],
          ["individual", v("Một mình", "Individual")],
        ],
        fromGroup ? "group" : "individual",
      )}
      <div id="group-choice" class="stack">
        <p>${v("Cuối tuần Sài Gòn", "Saigon Weekend")} · ${v("Ngân sách nhóm", "Group budget")} ${e(fmt(fixture("start").budget))}</p>
        <fieldset><legend>${v("Người tham gia", "Travelers")}</legend><div class="choice-list">
          ${guests
            .slice(0, 3)
            .map(
              (name, id) =>
                `<label class="with-icon"><input type="checkbox" name="people" value="${id}" checked />${e(name)}</label>`,
            )
            .join("")}
        </div></fieldset>
      </div>
      ${tripFields()}
      <div id="form-error" class="input-error" role="alert"></div>
      <div><button class="primary" type="submit">${v("Mở kế hoạch", "Open planner")}</button></div>
    </form>`
  );
}

function choices(legend, key, options, current) {
  return `<fieldset><legend>${e(legend)}</legend><div class="choice-list ${key === "mode" ? "mode-choices" : ""}">${options
    .map(
      ([id, label, description]) =>
        `<label class="with-icon"><input type="radio" name="${key}" value="${id}"${id === current ? " checked" : ""} /><span>${e(label)}${description ? `<small>${e(description)}</small>` : ""}</span></label>`,
    )
    .join("")}</div></fieldset>`;
}

function field(key, label, type, value, extra = "") {
  return `<label class="field"><span>${e(label)}</span><input name="${key}" type="${type}" value="${e(value)}" ${extra} /><span class="input-error" id="issue-${key}" hidden></span></label>`;
}

function tripFields() {
  return `<div class="fields">
    ${field("start", v("Ngày bắt đầu", "Start date"), "date", app.start, "required")}
    ${field("end", v("Ngày kết thúc", "End date"), "date", app.end, "required")}
    ${field("opens", v("Bắt đầu lúc", "Day starts at"), "time", app.opens, "required")}
    ${field("closes", v("Kết thúc lúc", "Day ends at"), "time", app.closes, "required")}
    <div id="individual-budget">${field("budget", v("Ngân sách (VND)", "Budget (VND)"), "number", app.budget, 'required min="1" step="1"')}</div>
  </div><div class="stack">
    <h3>${v("Điểm xuất phát", "Starting point")}</h3>
    <input type="hidden" name="origin" value="${e(app.origin)}">
    <p data-origin-name>${e(placeName(app.origin))}</p>
    <details class="origin-picker"><summary>${v("Đổi điểm xuất phát", "Change starting point")}</summary>${placePicker("origin")}</details>
  </div>`;
}

function renderProposal() {
  const run = app.run;
  const partial = run.step === "partial";
  const visible = partial
    ? candidates.slice(0, app.scene === "emptyProposal" ? 0 : 3)
    : candidates;
  const remaining = visible.filter((place) => !run.removed.includes(place.id));
  const editable = canEditSelection() && !partial;
  const confirmable =
    editable &&
    run.step === "proposal" &&
    !run.confirmed &&
    remaining.length > 0;
  const scoreLang = run.language;
  const scoreLanguage = scoreLang === "vi" ? "Tiếng Việt" : "English";
  return (
    heading(
      v("Đề xuất địa điểm", "Place proposal"),
      v(
        "Ghim nơi muốn đến và loại những nơi không phù hợp trước khi tạo lịch.",
        "Pin must-visit places and remove any that do not fit before building your itinerary.",
      ),
      {
        back: { label: v("Về kế hoạch", "Back to planner"), path: sessionPath },
        brief: true,
        stage: 0,
      },
    ) +
    (partial
      ? notice(
          visible.length
            ? v("Chỉ tìm được 3 địa điểm", "Only 3 eligible places found")
            : v("Chưa có địa điểm phù hợp", "No eligible places found"),
          v(
            "Chưa đủ địa điểm có giờ mở cửa và chi phí kiểm chứng để tạo lịch. Bạn có thể đổi thông tin chuyến đi hoặc tiếp tục chỉnh lịch.",
            "There are too few places with checked hours and costs to build an itinerary. Change trip details or continue editing.",
          ),
        )
      : "") +
    `<div class="layout">
    <section class="stack" aria-labelledby="candidate-title">
      <div class="section-head"><div><h2 id="candidate-title" tabindex="-1">${v("Địa điểm đề xuất", "Suggested places")}</h2><p class="muted">${remaining.length} ${v("địa điểm còn lại", "places remaining")}${scoreLang !== locale ? " · " + e(v("Lý do bằng ", "Rationales in ") + scoreLanguage) : ""}</p></div>
      ${app.people.length > 1 && visible.length ? personPicker() : ""}</div>
      ${visible.length && !partial ? `<div class="mobile-review">${button(v("Đến phần xác nhận", "Jump to confirmation"), "jump-confirm")}</div>` : ""}
      <ul class="candidate-list">${visible.map((place) => candidateCard(place, editable, scoreLang)).join("")}</ul>
    </section>
    <aside class="stack side-stack" aria-label="${v("Khung lịch và xác nhận", "Day outline and confirmation")}">
      <section class="panel stack" id="selection-panel" tabindex="-1">
        <h2>${v("Lựa chọn của bạn", "Your selection")}</h2>
        <p>${run.pinned.length} ${v("đã ghim", "pinned")} · ${run.removed.length} ${v("đã loại", "removed")}</p>
        <p class="muted">${run.confirmed ? v("Thay đổi ghim hoặc địa điểm đã loại để tạo lại lịch.", "Change a pin or exclusion to regenerate the itinerary.") : v("AI sẽ giữ các điểm đã ghim và bỏ các điểm bạn loại.", "The itinerary keeps your pinned places and skips exclusions.")}</p>
        ${draftError ? notice(v("Cần xem lại lựa chọn", "Review your selection"), draftError, "error", "mutation-notice") : ""}
        ${!remaining.length && visible.length ? notice(v("Giữ ít nhất một địa điểm", "Keep at least one place"), v("Khôi phục một địa điểm để tiếp tục.", "Restore a place to continue.")) : ""}
        <div class="actions">${partial ? link(v("Về kế hoạch", "Back to planner"), sessionPath, "button") : button(v("Xác nhận và tạo lịch", "Confirm and build itinerary"), "confirm", { primary: true, disabled: !confirmable })}</div>
      </section>
      ${visible.length ? frame(visible, run.removed) : ""}
    </aside>
  </div>`
  );
}

function personPicker() {
  return `<details class="score-picker" data-popup><summary>${e(v("Điểm cho", "Scores for") + " " + guests[selectedPerson])}${icon("chevron")}</summary>
  <div class="choices">${app.people.map((id) => button(guests[id], "person", { attrs: `data-value="${id}" aria-pressed="${id === selectedPerson}"` })).join("")}</div></details>`;
}

function candidateCard(place, editable, scoreLang) {
  const pinned = app.run.pinned.includes(place.id);
  const removed = app.run.removed.includes(place.id);
  const label = placeName(place.id);
  const scoreMissing = app.run.step === "partial" && place.id === "p003";
  const pressed = (on, verb) =>
    `data-id="${place.id}" aria-pressed="${on}" aria-label="${e(verb + " " + label)}"`;
  return `<li class="candidate" data-choice="${pinned ? "pinned" : removed ? "removed" : "included"}">
    <div class="candidate-heading"><img class="place-thumb" src="${thumbnail}" width="52" height="52" alt="" loading="lazy" />
    <div><h3>${e(label)}</h3><p class="place-meta">${e(locale === "en" ? place.district.replace(/^Quận (\d+)$/, "District $1") : place.district)}${locale === "vi" ? " · " + e(place.typeVi) : ""}</p></div></div>
    <div class="fit"><span class="muted">${removed ? v("Đã loại", "Removed") + " · " : pinned ? v("Đã ghim", "Pinned") + " · " : ""}${e(guests[selectedPerson])}</span><strong>${scoreMissing ? v("Chưa có điểm", "Score unavailable") : scoreOf(place, selectedPerson) + "/10"}</strong>
    ${scoreMissing ? "" : `<p lang="${scoreLang}">${e(reasonFor(place, selectedPerson, scoreLang))}</p>`}</div>
    <div class="actions">
    ${editable && !removed ? button(v("Ghim", "Pin"), "pin", { attrs: pressed(pinned, v("Ghim", "Pin")) }) : ""}
    ${editable ? button(removed ? v("Khôi phục", "Restore") : v("Loại", "Remove"), "remove", { attrs: `data-id="${place.id}" aria-label="${e((removed ? v("Khôi phục ", "Restore ") : v("Loại ", "Remove ")) + label)}"` }) : ""}
    ${button(v("Chi tiết", "Details"), "details", { attrs: `data-id="${place.id}" aria-label="${e(v("Chi tiết ", "Details for ") + label)}"` })}
    </div>
  </li>`;
}

function frame(visible, removed) {
  const allowed = (ids) =>
    ids
      .filter(
        (id) =>
          visible.some((place) => place.id === id) && !removed.includes(id),
      )
      .map(placeName);
  const frames = [
    [v("Buổi sáng", "Morning"), ["p001", "p018", "p004", "p033"]],
    [v("Buổi chiều", "Afternoon"), ["p003", "p143"]],
    [v("Buổi tối", "Evening"), ["p017", "p080"]],
  ];
  const dates = tripDates();
  const byDay = dates.map((date, index) => {
    const periods = frames
      .map(([label, ids], period) => [
        label,
        allowed(
          ids.filter((_, place) => (period + place) % dates.length === index),
        ),
      ])
      .filter(([, places]) => places.length);
    return `<section class="stack"><h3>${e(dateText(date))}</h3>
      ${periods.length ? `<ul class="frame">${periods.map(([label, places]) => `<li><strong>${label}</strong><span>${e(places.join(" · "))}</span></li>`).join("")}</ul>` : `<p class="muted">${v("Chưa có điểm gợi ý", "No suggested places")}</p>`}</section>`;
  });
  return `<section class="panel stack"><h2>${v("Khung lịch dự kiến", "Suggested day outline")}</h2>
    <p class="muted">${v("Gợi ý theo buổi. Giờ cụ thể sẽ có sau khi xác nhận.", "Ideas by time of day. Exact times follow confirmation.")}</p>
    ${byDay.join("")}</section>`;
}

function backToPlanner() {
  return { label: v("Về kế hoạch", "Back to planner"), path: sessionPath };
}

function agentView() {
  const run = app.run;
  if (!run || !runCurrent()) {
    return (
      heading(
        v("Lập lịch với AI", "Plan with AI"),
        v(
          "Thông tin chuyến đi phải được cập nhật trước khi yêu cầu đề xuất.",
          "Review current trip details before requesting a proposal.",
        ),
        { back: backToPlanner(), brief: true },
      ) +
      `<section class="panel stack">${notice(v("Cần lượt đề xuất mới", "A new proposal is needed"), v("Bản nháp hiện tại vẫn ở trong kế hoạch.", "Your current draft is still in the planner."))}
      <div>${link(v("Mở kế hoạch", "Open planner"), sessionPath, "button")}</div></section>`
    );
  }
  if (active()) return progressPage();
  if (
    ["proposal", "partial"].includes(run.step) ||
    (inspectSelection && canEditSelection())
  )
    return renderProposal();
  return resultPage();
}

function progressPage() {
  const run = app.run;
  const copy = {
    queued: [
      v("Đang chờ xử lý", "Waiting to start"),
      v(
        "Bạn có thể quay lại kế hoạch. Lượt chạy sẽ tiếp tục.",
        "You can return to the planner while work continues.",
      ),
    ],
    searching: [
      v("Đang tìm địa điểm", "Finding places"),
      v(
        "Đang kiểm tra địa điểm phù hợp với chuyến đi.",
        "Checking places that could fit your trip.",
      ),
    ],
    building: [
      v("Đang tạo lịch trình", "Building your itinerary"),
      v(
        "Đang kết hợp địa điểm đã duyệt với giờ mở cửa và thời gian di chuyển.",
        "Combining approved places with opening hours and travel time.",
      ),
    ],
    checking: [
      v("Đang kiểm tra lịch", "Checking the itinerary"),
      v(
        "Đang kiểm tra thời gian, thời tiết và chi phí dự kiến.",
        "Checking timing, weather and estimated spending.",
      ),
    ],
    repairing: [
      v("Đang điều chỉnh lịch", "Adjusting the itinerary"),
      v(
        "Đang sửa các điểm chưa đáp ứng điều kiện của chuyến đi.",
        "Resolving issues found during the itinerary check.",
      ),
    ],
  }[run.step];
  return (
    heading(run.confirmed ? steps()[1] : steps()[0], "", {
      back: backToPlanner(),
      brief: true,
      stage: run.confirmed ? 1 : 0,
    }) +
    `<section class="panel stack">
      ${run.offline ? notice(v("Mất kết nối tiến độ", "Progress connection interrupted"), v("Lượt chạy vẫn được giữ. Kiểm tra trạng thái gần nhất để tiếp tục.", "Your run is still available. Check its most recent status to continue.")) : ""}
      <h2>${e(copy[0])}</h2><p class="muted">${e(copy[1])}</p>
      ${run.offline ? `<div>${button(v("Kiểm tra trạng thái", "Check status"), "reconnect", { primary: true })}</div>` : `<progress aria-label="${e(copy[0])}"></progress>`}
      ${app.draft.length ? `<div>${link(v("Mở bản nháp hiện tại", "Open current draft"), sessionPath)}</div>` : ""}
    </section>`
  );
}

function resultPage() {
  const run = app.run;
  const invalid = run.step === "limited";
  const unchecked = run.step === "unchecked";
  const completed = run.step === "completed";
  const editableResult = completed && app.draft.length > 0;
  const preview = invalid || unchecked || (completed && run.result.length);
  const title = completed
    ? v("Lịch trình đã được tạo", "Your itinerary is ready")
    : v("Kết quả lập lịch", "Itinerary result");
  return (
    heading(
      title,
      completed
        ? v(
            "Kiểm tra điểm dừng và chi phí. Bạn có thể lưu ngay hoặc chỉnh lịch trước khi lưu.",
            "Review stops and spending. Save from here or edit the itinerary first.",
          )
        : "",
      { brief: true, stage: 2 },
    ) +
    `<div class="layout"><div class="stack">
      ${
        completed
          ? notice(
              v("Đã kiểm tra lịch trình", "Itinerary checked"),
              v(
                "Lịch đã được kiểm tra và đang ở bản nháp. Chưa lưu vào Kế hoạch của tôi.",
                "The checked itinerary is in your draft. It has not been saved to My plans.",
              ),
              "success",
            )
          : invalid
            ? notice(
                v("Đã chạm giới hạn lập lịch", "Planning limit reached"),
                v(
                  "Kết quả đã được kiểm tra nhưng còn điểm cần sửa. Bản nháp hiện tại vẫn được giữ.",
                  "This result has been checked and still needs changes. Your current draft is intact.",
                ),
                "error",
              )
            : unchecked
              ? notice(
                  v("Đã chạm giới hạn lập lịch", "Planning limit reached"),
                  v(
                    "Kết quả chưa kiểm tra xong, chỉ dùng để xem trước.",
                    "Checks did not finish. This itinerary is available as a preview.",
                  ),
                  "error",
                )
              : notice(
                  v(
                    "Không thể tiếp tục lập lịch",
                    "Planning could not continue",
                  ),
                  v(
                    "Dịch vụ AI tạm thời gián đoạn. Bạn có thể thử một đề xuất mới hoặc chỉnh bản nháp hiện tại.",
                    "The AI service is temporarily unavailable. Ask for a new proposal or continue editing your draft.",
                  ),
                  "error",
                )
      }
      ${preview ? `<section class="panel stack"><h2>${v("Các điểm dừng", "Itinerary stops")}</h2>${stops(editableResult ? app.draft : run.result, false, unchecked)}</section>` : ""}
    </div><aside class="stack side-stack" aria-label="${v("Chi phí và thao tác", "Spending and actions")}">
      ${preview && !unchecked ? spending(editableResult ? app.draft : run.result, false) : ""}
      <section class="panel stack"><h2>${editableResult ? v("Lưu lịch trình", "Save itinerary") : v("Bước tiếp theo", "Next step")}</h2>
      ${editableResult && !canSaveDraft() ? `<p>${v("Mở trình chỉnh lịch để xử lý các vấn đề trước khi lưu.", "Open the itinerary editor to resolve the issues before saving.")}</p>` : ""}
      ${draftError ? notice(v("Bản nháp đã thay đổi", "Your draft changed"), draftError, "error", "mutation-notice") : ""}
      <div class="actions">${editableResult && canSaveDraft() ? button(v("Xem lại và lưu lịch", "Review and save"), "save-review", { primary: true }) : ""}
        ${invalid && !run.applied ? button(v("Dùng kết quả để chỉnh lịch", "Use result to edit itinerary"), "adopt", { primary: true }) : ""}
        ${run.step === "failed" ? button(v("Tìm đề xuất mới", "Find a new proposal"), "new-run", { primary: true }) : ""}
        ${link(editableResult ? v("Chỉnh lịch trình", "Edit itinerary") : v("Về kế hoạch", "Back to planner"), sessionPath)}</div>
        ${
          canEditSelection() || !completed
            ? `<details class="secondary-actions"><summary>${v("Tùy chọn khác", "More options")}</summary><div class="actions">
          ${canEditSelection() ? button(v("Xem lại địa điểm đã chọn", "Review place selection"), "reselect") : ""}
          ${!completed ? link(v("Tạo kế hoạch tự lập", "Start a manual plan"), "/plans/new?mode=manual") : ""}</div></details>`
            : ""
        }
      </section></aside></div>`
  );
}

function minute(value) {
  const [hours, minutes] = value.split(":").map(Number);
  return hours * 60 + minutes;
}
function clock(value) {
  return (
    [Math.floor((value % 1440) / 60), value % 60]
      .map((n) => String(n).padStart(2, "0"))
      .join(":") + (value >= 1440 ? v(" (+1 ngày)", " (+1 day)") : "")
  );
}
function tripDates() {
  const start = new Date(app.start + "T00:00:00Z").getTime();
  const end = new Date(app.end + "T00:00:00Z").getTime();
  return Array.from(
    { length: Math.round((end - start) / 86400000) + 1 },
    (_, i) => new Date(start + i * 86400000).toISOString().slice(0, 10),
  );
}
const stopDate = (stop) => stop.date || app.start;
function cost(stop, participant) {
  const chosen = stop.quantities[participant];
  const unit = stopPrice(stop.placeId);
  if (unit == null || (!chosen && app.mode === "agent")) return null;
  return (chosen || 1) * unit;
}

function stopPrice(id) {
  const price = prices[id] ?? findPlace(id)?.listedVisitPriceVnd;
  return price == null ? null : price + (id === "p143" ? app.addOn : 0);
}
function totals(itinerary) {
  const people = app.people.map((id) => {
    const values = itinerary.map((stop) => cost(stop, id));
    const total = values.reduce((a, b) => a + (b ?? 0), 0);
    return {
      id,
      total,
      partial: values.includes(null),
      overCap: app.scene === "cap" && total > 130000,
    };
  });
  return { people, total: people.reduce((a, b) => a + b.total, 0) };
}
function problems(itinerary) {
  const bad = [];
  let previous = null;
  for (const stop of itinerary) {
    const start = minute(stop.time);
    const end = start + stop.duration;
    let close = minute(app.closes);
    if (close <= minute(app.opens)) close += 1440;
    if (
      !tripDates().includes(stopDate(stop)) ||
      start <
        Math.max(minute(app.opens), stop.placeId === "p080" ? 1080 : 480) ||
      end > close
    ) {
      bad.push({
        id: stop.id,
        text: v(
          "Điểm dừng nằm ngoài giờ phù hợp.",
          "This stop falls outside the available hours.",
        ),
      });
    }
    if (
      previous &&
      stopDate(previous) === stopDate(stop) &&
      start < minute(previous.time) + previous.duration + 10
    ) {
      bad.push({
        id: stop.id,
        text: v(
          "Cần thêm thời gian di chuyển từ điểm trước.",
          "Allow more travel time from the previous stop.",
        ),
      });
    }
    if (app.people.some((id) => cost(stop, id) === null)) {
      bad.push({
        id: stop.id,
        text: v(
          "Thiếu lựa chọn chi phí cho người tham gia.",
          "A participant is missing a priced choice.",
        ),
      });
    }
    previous = stop;
  }
  const spending = totals(itinerary);
  if (spending.total > app.budget)
    bad.push({
      id: null,
      text: v(
        "Chi phí vượt ngân sách chuyến đi.",
        "Spending exceeds the trip budget.",
      ),
    });
  for (const person of spending.people.filter((entry) => entry.overCap)) {
    bad.push({
      id: null,
      text:
        guests[person.id] +
        v(
          " vượt giới hạn chi phí áp dụng.",
          " is over the applicable spending cap.",
        ),
    });
  }
  return bad;
}

function stops(itinerary, editable, unchecked = false) {
  if (!itinerary.length)
    return `<p class="muted">${v("Chưa có điểm dừng.", "No stops yet.")}</p>`;
  const dates = [...new Set(itinerary.map(stopDate))].sort();
  return dates
    .map(
      (date) =>
        `<section class="stack"><h3>${e(dateText(date))}</h3>${stopDay(
          itinerary.filter((stop) => stopDate(stop) === date),
          editable,
          unchecked,
        )}</section>`,
    )
    .join("");
}

function stopDay(itinerary, editable, unchecked) {
  return `<ol class="stop-list">${itinerary
    .map((stop, i) => {
      const title = placeName(stop.placeId);
      const meta = e(
        stop.time + "–" + clock(minute(stop.time) + stop.duration),
      );
      return `<li><details class="stop-row" data-stop="${stop.id}"><summary id="stop-${stop.id}"><span class="muted">${i + 1}. ${meta}</span> · ${e(title)}</summary>
      ${unchecked ? "" : `<ul class="expenses">${app.people.map((id) => `<li><span>${e(guests[id])} · ${stop.quantities[id] || 0} ${v("suất", "units")}</span><strong>${cost(stop, id) === null ? v("Chưa đủ chi phí", "Incomplete") : e(fmt(cost(stop, id)))}</strong></li>`).join("")}</ul>`}
      ${
        editable
          ? `<div class="actions">${button(v("Chỉnh giờ và lựa chọn", "Edit time and choices"), "edit-stop", { attrs: `data-id="${stop.id}"` })}
      ${button(v("Đổi địa điểm", "Change place"), "replace-stop", { attrs: `data-id="${stop.id}"` })}
      ${button(v("Lên", "Move up"), "move-stop", { disabled: i === 0, attrs: `data-id="${stop.id}" data-value="-1" aria-label="${e(v("Di chuyển lên ", "Move up ") + title)}"` })}
      ${button(v("Xuống", "Move down"), "move-stop", { disabled: i + 1 === itinerary.length, attrs: `data-id="${stop.id}" data-value="1" aria-label="${e(v("Di chuyển xuống ", "Move down ") + title)}"` })}
      ${button(v("Xóa điểm dừng", "Remove stop"), "delete-stop", { attrs: `data-id="${stop.id}"` })}</div>`
          : ""
      }
    </details></li>`;
    })
    .join("")}</ol>`;
}

function spending(itinerary, editable) {
  const sum = totals(itinerary);
  const issues = problems(itinerary);
  return `<section class="panel stack"><div class="section-head"><div><h2>${v("Chi phí và kiểm tra", "Spending and checks")}</h2>
    <p class="muted">${editable ? v("Chi phí dự kiến của bản nháp hiện tại.", "Current draft estimate.") : v("Ước tính của lịch hiển thị.", "Estimate for the itinerary shown.")}</p></div></div>
    ${
      !itinerary.length
        ? `<p class="muted">${v("Thêm điểm dừng để kiểm tra chi phí.", "Add a stop to check spending.")}</p>`
        : `<ul class="expenses">${sum.people.map((person) => `<li><span>${e(guests[person.id])}</span><strong>${e(fmt(person.total))}${person.partial ? e(v(" · chưa đầy đủ", " · incomplete")) : ""}</strong></li>`).join("")}</ul>
      <div class="section-head summary-rule"><strong>${v("Tổng dự kiến", "Estimated total")}</strong><strong>${e(fmt(sum.total))}</strong></div><p class="muted">${v("Ngân sách", "Budget")} ${e(fmt(app.budget))}</p>`
    }
    ${issues.length ? `<ul class="stack">${issues.map((x) => `<li>${e(x.text)}${editable && x.id ? button(v("Đến điểm dừng", "Go to stop"), "goto-stop", { attrs: `data-id="${x.id}"` }) : ""}</li>`).join("")}</ul>` : ""}
    ${
      editable
        ? `<div>${button(v("Xem lại và lưu lịch", "Review and save"), "save-review", { primary: true, disabled: !itinerary.length || issues.length > 0 || app.scene === "release", attrs: 'aria-describedby="save-hint"' })}</div>
      <p id="save-hint" class="muted">${app.scene === "release" ? v("Đợi dữ liệu hoạt động trở lại để kiểm tra và lưu.", "Wait until checked data is available to review and save.") : issues.length ? v("Sửa các điểm được đánh dấu để lưu.", "Resolve the listed issues to save.") : app.group ? v("Chỉ chia sẻ với nhóm sau khi lưu.", "Shared with the group after Save.") : v("Lịch này dành riêng cho bạn.", "This itinerary is private to you.")}</p>`
        : ""
    }
  </section>`;
}

function workspace() {
  const editable = !app.closed && !app.saved;
  const current = runCurrent();
  const back = { label: v("Kế hoạch của tôi", "My plans"), path: "/plans" };
  return (
    heading(
      v("Lịch trình TP. Hồ Chí Minh", "Ho Chi Minh City itinerary"),
      app.mode === "agent"
        ? v("Lập lịch với AI", "Plan with AI")
        : v("Tự lập lịch", "Manual planning"),
      {
        back,
        brief: true,
        stage:
          app.mode === "agent"
            ? current && active()
              ? Number(app.run.confirmed)
              : app.draft.length
                ? 2
                : 0
            : undefined,
      },
    ) +
    `${app.closed ? notice(v("Bản nháp đã hủy", "Draft cancelled"), v("Bạn có thể xem lại nội dung đã giữ.", "You can still review the retained content.")) : ""}
    ${app.saved ? notice(v("Lịch đã lưu", "Itinerary saved"), v("Mở lịch đã lưu để xem bản được chấp nhận.", "Open the saved itinerary to view the accepted version."), "success") : ""}
    ${app.scene === "release" ? notice(v("Chưa thể kiểm tra dữ liệu", "Checked data unavailable"), v("Bạn vẫn có thể xem bản nháp. Thử lại khi dữ liệu hoạt động trở lại.", "Your draft is still available. Try again when checked data returns."), "error") : ""}
    <div class="layout"><div class="stack">
      ${
        editable && app.mode === "agent"
          ? `<section class="panel stack"><div class="section-head"><div><h2>${v("Trợ lý lập lịch", "Itinerary assistant")}</h2><p class="muted">${current ? (active() ? v("Đang xử lý yêu cầu hiện tại.", "Your current request is running.") : v("Xem đề xuất hoặc kết quả của lượt chạy hiện tại.", "Review the current proposal or result.")) : v("Tìm địa điểm phù hợp trước khi tạo lịch.", "Find suitable places before building an itinerary.")}</p></div></div>
       <div class="actions">${current ? link(active() ? v("Xem tiến độ", "View progress") : app.run.step === "proposal" || app.run.step === "partial" ? v("Duyệt đề xuất địa điểm", "Review place proposal") : v("Xem kết quả lập lịch", "View itinerary result"), runPath) : button(v("Tìm địa điểm", "Find places"), "new-run", { primary: true, disabled: app.scene === "release" })}</div>
       ${current && !active() ? `<details class="secondary-actions"><summary>${v("Tùy chọn khác", "More options")}</summary>${button(v("Tìm đề xuất mới", "Find a new proposal"), "new-run")}</details>` : ""}
      </section>`
          : ""
      }
      <section class="panel stack"><div class="section-head"><h2>${v("Điểm dừng", "Stops")}</h2>${editable ? button(v("Thêm điểm dừng", "Add a stop"), "add-stop", { disabled: app.scene === "release" }) : ""}</div>
      ${editable && app.draft.length ? `<p class="muted">${v("Mở một điểm dừng để chỉnh giờ, địa điểm hoặc lựa chọn chi phí.", "Expand a stop to edit its time, place or priced choices.")}</p>` : ""}
      ${stops(app.draft, editable)}${app.saved ? link(v("Xem lịch đã lưu", "View saved itinerary"), savedPath, "button") : ""}</section>
    </div><aside class="stack side-stack" aria-label="${v("Kiểm tra và cài đặt chuyến đi", "Trip checks and settings")}">
      ${spending(app.draft, editable)}
      ${editable ? `<section class="panel stack"><h2>${v("Thông tin chuyến đi", "Trip details")}</h2><div class="actions">${button(v("Chỉnh thông tin", "Edit details"), "edit-trip")}${button(v("Hủy bản nháp", "Cancel draft"), "cancel")}</div></section>` : ""}
    </aside></div>`
  );
}

function saved() {
  if (!app.saved) return access("missing");
  return (
    heading(
      v("Lịch trình TP. Hồ Chí Minh", "Ho Chi Minh City itinerary"),
      app.group
        ? v(
            "Đã lưu · Thành viên nhóm có thể xem",
            "Saved · Group members can view",
          )
        : v("Đã lưu · Chỉ mình bạn", "Saved · Only you"),
      {
        back: {
          label: v("Kế hoạch đã lưu", "Saved plans"),
          path: "/plans?tab=saved",
        },
        brief: true,
      },
    ) +
    `<div class="layout"><section class="panel stack"><h2>${v("Lịch đã lưu", "Saved itinerary")}</h2>${stops(app.draft, false)}${app.scene === "saved" ? notice(v("Cảnh báo ngày lễ", "Holiday warning"), v("Giờ mở cửa trong ngày lễ chưa được xác minh.", "Opening hours on the holiday have not been verified.")) : ""}</section><aside class="stack" aria-label="${v("Chi phí đã lưu", "Saved spending")}">${spending(app.draft, false)}</aside></div>`
  );
}

function access(kind) {
  const message = {
    signin: [
      v("Đăng nhập để xem kế hoạch", "Sign in to view your plan"),
      v(
        "Đăng nhập bằng tài khoản thành viên để tiếp tục.",
        "Sign in with your member account to continue.",
      ),
    ],
    denied: [
      v("Chưa thể mở kế hoạch", "You can’t open this plan"),
      v(
        "Chỉ tài khoản thành viên đang hoạt động mới có thể lập lịch.",
        "Planning is available to active member accounts.",
      ),
    ],
    missing: [
      v("Không tìm thấy kế hoạch", "Plan not found"),
      v(
        "Kế hoạch không tồn tại hoặc bạn không có quyền mở.",
        "This plan is unavailable or you do not have access.",
      ),
    ],
  }[kind];
  return (
    heading(message[0], message[1]) +
    `<div class="actions">${kind === "signin" ? button(v("Đăng nhập thử", "Simulate sign-in"), "signin", { primary: true }) : link(v("Khám phá địa điểm", "Discover places"), "../../FEAT-002/ui-prototype/")}</div>`
  );
}

function groupScreen() {
  return (
    heading(
      v("Cuối tuần Sài Gòn", "Saigon Weekend"),
      v(
        "Điểm bắt đầu từ màn Nhóm của FEAT-003.",
        "Entry from the Travel Groups screen.",
      ),
    ) +
    `<div class="actions">${link(v("Lên kế hoạch cho nhóm", "Plan a group trip"), "/plans/new?group=saigon", "button")}${link(v("Lịch của nhóm", "Group itineraries"), "/plans?tab=saved&group=saigon", "button")}</div>`
  );
}

function render(focus = false, restore) {
  const path = route();
  const plansLink = header.querySelector('a[href="#/plans"]:not(.brand)');
  const groupsLink = header.querySelector('a[href="#/groups"]');
  for (const [item, current] of [
    [plansLink, path.startsWith("/plans") || path.startsWith("/schedules")],
    [groupsLink, path === "/groups"],
  ]) {
    if (current) item?.setAttribute("aria-current", "page");
    else item?.removeAttribute("aria-current");
  }
  const openStops = new Set(
    [...main.querySelectorAll("details[data-stop][open]")].map(
      (node) => node.dataset.stop,
    ),
  );
  if ((path === runPath || path === sessionPath) && app.access !== "creator")
    main.innerHTML = access(app.access);
  else if (path.startsWith("/plans/new")) main.innerHTML = startPage();
  else if (path === runPath && app.mode === "agent")
    main.innerHTML = agentView();
  else if (path === sessionPath || path === runPath)
    main.innerHTML = workspace();
  else if (path === savedPath)
    main.innerHTML = app.access === "creator" ? saved() : access(app.access);
  else if (path === "/groups") main.innerHTML = groupScreen();
  else if (path.startsWith("/plans?") || path === "/plans")
    main.innerHTML = plans();
  else main.innerHTML = access("missing");
  for (const node of main.querySelectorAll("details[data-stop]"))
    node.open = openStops.has(node.dataset.stop);
  if (focus) {
    window.scrollTo(0, 0);
    main.querySelector("h1")?.focus({ preventScroll: true });
  } else if (restore) {
    const replacement = main.querySelector(restore);
    (replacement && !replacement.disabled
      ? replacement
      : main.querySelector("#candidate-title, h1")
    )?.focus({ preventScroll: true });
  }
  const scope = main.querySelector('[name="scope"]:checked');
  if (scope) syncScope(scope.value === "group");
}

function syncScope(group) {
  document.querySelector("#group-choice").hidden = !group;
  const budget = main.querySelector("#individual-budget");
  budget.hidden = group;
  budget.querySelector("input").disabled = group;
  for (const input of main.querySelectorAll('[name="people"]'))
    input.disabled = !group;
}

function open(
  title,
  html,
  confirmLabel,
  callback,
  trigger = document.activeElement,
) {
  if (!dialog.open) dialogTrigger = trigger;
  dialogAction = callback;
  dialog.className = "wide-dialog";
  dialog.innerHTML = `<div class="dialog-head"><h2 id="dialog-title">${e(title)}</h2>
    <button type="button" class="dialog-close" data-action="close-dialog" aria-label="${v("Đóng", "Close")}">${icon("close")}</button></div>
    <div class="stack">${html}</div>${confirmLabel ? `<div class="dialog-actions">${button(v("Quay lại", "Go back"), "close-dialog")}${button(confirmLabel, "dialog-confirm", { primary: true })}</div>` : ""}`;
  if (!dialog.open) dialog.showModal();
  const first =
    dialog.querySelector("input:not([type=radio])") ||
    dialog.querySelector("[data-action=close-dialog]");
  first.focus();
}

dialog.addEventListener("close", () => {
  dialogAction = undefined;
  if (dialogTrigger?.isConnected) dialogTrigger.focus();
  else main.querySelector("h1")?.focus({ preventScroll: true });
});

function scenario(id) {
  if (dialog.open) dialog.close();
  const demo = fixture(
    id === "adoptionRace" ? "limited" : id === "release" ? "editor" : id,
  );
  selectPlan("demo", demo);
  app.scene = id;
  inspectSelection = false;
  if (app.run) app.run.language = locale;
  selectedPerson = app.people[0];
  draftError = "";
  write();
  shell();
  const target =
    id === "start"
      ? "/plans/new"
      : ["editor", "price", "release", "cancelled", "cap"].includes(id)
        ? sessionPath
        : id === "saved"
          ? savedPath
          : runPath;
  go(target);
}

function nextWork() {
  clearTimeout(timer);
  if (!active() || app.run.offline || !runCurrent()) return;
  const id = app.run.id;
  timer = setTimeout(() => {
    const run = app.run;
    if (run.id !== id || !runCurrent() || run.offline) return;
    if (run.step === "queued") run.step = "searching";
    else if (run.step === "searching") run.step = "proposal";
    else if (run.step === "building") run.step = "checking";
    else if (run.step === "checking" && app.scene === "reconnect")
      run.step = "repairing";
    else {
      const eligible = candidates
        .filter((place) => !run.removed.includes(place.id))
        .map((place) => place.id);
      const ids = [
        ...new Set([
          ...run.pinned,
          ...eligible.slice(0, Math.max(0, 3 - run.pinned.length)),
        ]),
      ];
      const dates = tripDates();
      run.result = draftFor(ids).map((stop, index) => ({
        ...stop,
        date: dates[Math.min(index, dates.length - 1)],
      }));
      run.result.sort((a, b) => stopDate(a).localeCompare(stopDate(b)));
      if (run.draftRevision !== app.draftRevision) {
        run.step = "failed";
        run.result = [];
        draftError = v(
          "Bản nháp đã đổi trong lúc tạo lịch. Hãy xem lại bản mới nhất.",
          "The draft changed during generation. Review the latest draft.",
        );
      } else if (problems(run.result).length) {
        run.step = "limited";
        run.editable = false;
      } else {
        run.step = "completed";
        app.draft = structuredClone(run.result);
        app.draftRevision++;
      }
    }
    write();
    if (route() === runPath || route() === sessionPath) {
      const terminal = !active();
      const focused = document.activeElement;
      const headingFocused = focused === main.querySelector("h1");
      const href = main.contains(focused) ? focused.getAttribute("href") : null;
      if (!dialog.open) {
        render(false, href ? `a[href="${CSS.escape(href)}"]` : undefined);
        if (headingFocused)
          main.querySelector("h1")?.focus({ preventScroll: true });
        say(
          main.querySelector(route() === runPath && terminal ? "h1" : "h2")
            ?.textContent,
        );
      }
    }
    nextWork();
  }, 750);
}

function startRun() {
  if (app.scene === "release" || app.closed || app.saved) return;
  inspectSelection = false;
  if (app.scene === "queue" && !app.faultUsed) {
    app.faultUsed = true;
    write();
    open(
      v("Hàng đợi tạm đầy", "The queue is temporarily full"),
      `<p>${v("Bản nháp vẫn được giữ. Thử lại sau một lát.", "Your draft is intact. Try again in a moment.")}</p>`,
      v("Thử lại", "Try again"),
      startRun,
    );
    return;
  }
  app.run = {
    id: (app.run?.id || 0) + 1,
    inputRevision: app.inputRevision,
    draftRevision: app.draftRevision,
    step: "queued",
    language: locale,
    pinned: [],
    removed: [],
    selectionRevision: 1,
    confirmed: false,
    editable: true,
    result: [],
  };
  draftError = "";
  write();
  go(runPath);
  nextWork();
}

function confirmRun() {
  if (
    !canEditSelection() ||
    app.run.confirmed ||
    app.run.removed.length === candidates.length
  )
    return;
  if (app.scene === "queue" && !app.faultUsed) {
    app.faultUsed = true;
    write();
    open(
      v("Hàng đợi tạo lịch tạm đầy", "The itinerary queue is full"),
      `<p>${v("Lựa chọn vẫn được lưu và có thể xác nhận lại.", "Your selection is saved and can be confirmed again.")}</p>`,
      v("Thử lại", "Try again"),
      confirmRun,
    );
    return;
  }
  app.run.confirmed = true;
  app.run.draftRevision = app.draftRevision;
  app.run.step = "building";
  write();
  render(true);
  say(v("Đã xác nhận lựa chọn.", "Selection confirmed."));
  nextWork();
}

function selection(action, id) {
  if (!canEditSelection()) return;
  if (app.scene === "selectionRace" && !app.faultUsed) {
    app.faultUsed = true;
    app.run.pinned = ["p018"];
    app.run.selectionRevision++;
    write();
    open(
      v("Lựa chọn đã thay đổi", "The selection changed"),
      `<p>${v("Tab khác đã lưu trước. Xem lại lựa chọn mới nhất trước khi tiếp tục.", "Another tab saved first. Review the latest selection before proceeding.")}</p>`,
      v("Xem lựa chọn mới nhất", "View latest selection"),
      () => render(true),
    );
    return;
  }
  const run = app.run;
  const set = action === "pin" ? "pinned" : "removed";
  const list = run[set];
  run[set] = list.includes(id) ? list.filter((x) => x !== id) : [...list, id];
  if (set === "removed" && run.removed.includes(id))
    run.pinned = run.pinned.filter((x) => x !== id);
  run.confirmed = false;
  run.step = "proposal";
  inspectSelection = false;
  run.selectionRevision++;
  run.result = [];
  write();
  render(false, `[data-action="${action}"][data-id="${id}"]`);
  say(v("Đã lưu lựa chọn.", "Selection saved."));
}

function stateChange(callback, selectors) {
  callback();
  app.draftRevision++;
  write();
  render(false, selectors);
  say(v("Đã lưu bản nháp.", "Draft saved."));
}

function showDetails(id) {
  const place = candidates.find((candidate) => candidate.id === id);
  const lang = app.run.language;
  const missing = app.run.step === "partial" && place.id === "p003";
  open(
    placeName(id),
    `<p class="muted">${e(place.district)}</p><h3>${v("Mức độ phù hợp theo người", "Fit by participant")}</h3>
    ${
      missing
        ? `<p>${v("Chưa có điểm đã kiểm tra cho địa điểm này.", "Checked scores are unavailable for this place.")}</p>`
        : `<ul class="score-list">${app.people.map((i) => `<li><div class="score-line"><strong>${e(guests[i])}</strong><span>${scoreOf(place, i)}/10</span></div><p lang="${lang}">${e(reasonFor(place, i, lang))}</p></li>`).join("")}</ul>`
    }`,
  );
}

function adopt() {
  const run = app.run;
  const revision = app.draftRevision;
  if (
    !runCurrent() ||
    run.step !== "limited" ||
    run.applied ||
    !run.result.length
  )
    return;
  open(
    v("Thay bản nháp hiện tại?", "Replace the current draft?"),
    `<p>${v("Lịch kết quả sẽ thay các điểm dừng trong bản nháp. Bạn cần sửa các vấn đề trước khi lưu.", "The result will replace the stops in your draft. Resolve the issues before saving.")}</p>`,
    v("Thay bằng kết quả", "Replace with this result"),
    () => {
      if (app.scene === "adoptionRace" && !app.faultUsed) {
        app.faultUsed = true;
        app.draftRevision++;
      }
      if (app.draftRevision !== revision) {
        draftError = v(
          "Phiên bản mới được giữ. Hãy mở bản nháp để kiểm tra trước khi thử lại.",
          "The latest draft was kept. Open it for review before trying again.",
        );
        write();
        render();
        say(draftError);
        return;
      }
      run.applied = true;
      app.draft = structuredClone(run.result);
      app.draftRevision++;
      write();
      go(sessionPath);
    },
  );
}

function readTrip(form) {
  const values = Object.fromEntries(new FormData(form));
  const errors = {};
  if (!values.start)
    errors.start = v("Chọn ngày bắt đầu.", "Choose a start date.");
  const days = new Date(values.end) - new Date(values.start);
  if (!values.end || days < 0 || days > 6 * 86400000)
    errors.end = v(
      "Chọn chuyến đi từ một đến bảy ngày liên tiếp.",
      "Choose one to seven consecutive days.",
    );
  if (!values.opens)
    errors.opens = v("Chọn giờ bắt đầu.", "Choose a start time.");
  if (!values.closes || values.opens === values.closes)
    errors.closes = v(
      "Giờ kết thúc phải khác giờ bắt đầu.",
      "Choose a closing time different from the start.",
    );
  const budget = form.elements.namedItem("budget");
  if (
    !budget.disabled &&
    (!Number.isSafeInteger(Number(values.budget)) || Number(values.budget) < 1)
  )
    errors.budget = v(
      "Nhập ngân sách lớn hơn 0.",
      "Enter a budget above zero.",
    );
  for (const key of ["start", "end", "opens", "closes", "budget"]) {
    const input = form.elements.namedItem(key);
    const issue = form.querySelector("#issue-" + key);
    input.toggleAttribute("aria-invalid", Boolean(errors[key]));
    if (errors[key]) input.setAttribute("aria-describedby", issue.id);
    else input.removeAttribute("aria-describedby");
    issue.hidden = !errors[key];
    issue.textContent = errors[key] || "";
  }
  if (Object.keys(errors).length) {
    form.querySelector("#form-error").textContent = v(
      "Kiểm tra các thông tin được đánh dấu.",
      "Check the highlighted fields.",
    );
    form.elements.namedItem(Object.keys(errors)[0]).focus();
    return null;
  }
  return {
    start: values.start,
    end: values.end,
    opens: values.opens,
    closes: values.closes,
    budget: budget.disabled ? app.budget : Number(values.budget),
    origin: values.origin,
  };
}

function editTrip() {
  const people = app.group
    ? `<fieldset><legend>${v("Người tham gia", "Travelers")}</legend><div class="choice-list">
    ${guests.map((name, id) => `<label class="with-icon"><input type="checkbox" name="people" value="${id}" ${app.people.includes(id) ? "checked" : ""} />${e(name)}</label>`).join("")}</div></fieldset>
    <p>${v("Ngân sách nhóm", "Group budget")} ${e(fmt(app.budget))}</p>`
    : "";
  open(
    v("Chỉnh thông tin chuyến đi", "Edit trip details"),
    `<form id="trip-fields" class="stack" novalidate>${tripFields()}${people}<div id="form-error" role="alert" class="input-error"></div></form>`,
    v("Lưu thông tin", "Save details"),
    () => {
      const form = dialog.querySelector("form");
      const data = readTrip(form);
      if (!data) return false;
      const people = app.group
        ? new FormData(form).getAll("people").map(Number)
        : [0];
      if (!people.length) {
        form.querySelector("#form-error").textContent = v(
          "Chọn ít nhất một người tham gia.",
          "Select at least one traveler.",
        );
        form.querySelector('[name="people"]').focus();
        return false;
      }
      if (
        !people.every((id) => app.people.includes(id)) ||
        people.length !== app.people.length
      ) {
        for (const stop of app.draft) {
          stop.quantities = guests.map((_, id) =>
            people.includes(id) && app.people.includes(id)
              ? stop.quantities[id]
              : 0,
          );
        }
        app.draftRevision++;
      }
      if (!people.includes(selectedPerson)) selectedPerson = people[0];
      Object.assign(app, data, { people });
      app.inputRevision++;
      if (active()) app.run.step = "cancelled";
      write();
      render();
      say(
        v(
          "Đã lưu thông tin. Nếu dùng AI, hãy tìm đề xuất mới.",
          "Trip details saved. Start a new proposal to use AI again.",
        ),
      );
    },
  );
  if (app.group) {
    dialog.querySelector("#individual-budget").hidden = true;
    dialog.querySelector('[name="budget"]').disabled = true;
  }
}

function stopForm(id) {
  const stop = app.draft.find((entry) => entry.id === id);
  open(
    v("Chỉnh điểm dừng", "Edit stop"),
    `<form id="stop-form" class="stack"><h3>${e(placeName(stop.placeId))}</h3><div class="fields">
    ${field("date", v("Ngày ghé", "Visit date"), "date", stopDate(stop), `required min="${app.start}" max="${app.end}"`)}
    ${field("time", v("Giờ bắt đầu", "Start time"), "time", stop.time, "required")}
    ${field("duration", v("Thời lượng (phút)", "Duration (minutes)"), "number", stop.duration, 'required min="1" max="720" step="1"')}</div>
    <fieldset class="stack"><legend>${v("Lựa chọn chi phí theo người", "Priced choices by traveler")}</legend>
    <p class="muted">${stop.placeId === "p143" ? v("Trà ô long sữa · ", "Oolong milk tea · ") : v("Phí tham quan · ", "Visit option · ")}${stopPrice(stop.placeId) == null ? v("Chưa có giá", "Price unavailable") : e(fmt(stopPrice(stop.placeId)))}</p>
    ${app.people.map((i) => field("units" + i, v("Số lượng cho ", "Quantity for ") + guests[i], "number", stop.quantities[i] || 0, `required min="0" max="${stop.placeId === "p143" ? 10 : 1}" step="1"`)).join("")}</fieldset></form>`,
    v("Lưu điểm dừng", "Save stop"),
    () => {
      const form = dialog.querySelector("form");
      if (!form.reportValidity()) return false;
      const data = new FormData(form);
      stateChange(() => {
        stop.date = data.get("date");
        stop.time = data.get("time");
        stop.duration = Number(data.get("duration"));
        for (const i of app.people)
          stop.quantities[i] = Number(data.get("units" + i));
        app.draft.sort((a, b) => stopDate(a).localeCompare(stopDate(b)));
      });
    },
  );
}

const normalizePlaceSearch = (value) =>
  value
    .toLowerCase()
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .replace(/đ/g, "d");

function placePicker(purpose, replaces = "") {
  const filters = [
    [
      "district",
      v("Khu vực", "Area"),
      new Map(places.map((place) => [place.district, place.district])),
    ],
    [
      "type",
      v("Loại địa điểm", "Place type"),
      new Map(
        places.map((place) => [
          place.type,
          locale === "vi" ? place.typeVi : place.type,
        ]),
      ),
    ],
  ];
  return `<div class="stack place-picker" data-purpose="${purpose}" data-replaces="${e(replaces)}">
    <div class="picker-filters">
      <label class="field">${v("Tìm địa điểm", "Find a place")}<input type="search" data-picker-query placeholder="${v("Tên hoặc địa chỉ", "Name or address")}"></label>
      ${filters.map(([key, label, entries]) => `<label class="field">${label}<select data-picker-filter="${key}"><option value="">${v("Tất cả", "All")}</option>${[...entries].map(([id, name]) => `<option value="${e(id)}">${e(name)}</option>`).join("")}</select></label>`).join("")}
    </div><div class="stack" data-picker-results aria-live="polite">${placeRows(places, purpose, 12)}</div>
  </div>`;
}

function placeRows(matches, purpose, limit) {
  return `<p class="muted">${matches.length} ${v("địa điểm", "places")}</p>
    ${
      matches.length
        ? `<ul class="picker-places">${matches
            .slice(0, limit)
            .map(
              (place) => `<li>
      <div><button class="place-detail-link" type="button" data-action="picker-detail" data-id="${e(place.id)}">${e(placeName(place.id))}</button>
      <p class="muted">${e(place.district)} · ${e(locale === "vi" ? place.typeVi : place.type)}</p></div>
      ${pickerChoice(place.id, purpose)}
    </li>`,
            )
            .join("")}</ul>`
        : `<p>${v("Không tìm thấy địa điểm. Thử đổi từ khóa hoặc bộ lọc.", "No places found. Try a different search or filter.")}</p>`
    }
    ${matches.length > limit ? `<div>${button(v("Xem thêm địa điểm", "Show more places"), "picker-more")}</div>` : ""}`;
}

function pickerChoice(id, purpose) {
  const label =
    purpose === "origin"
      ? v("Chọn", "Select")
      : v("Dùng địa điểm", "Use place");
  return button(label, "picker-choice", {
    attrs: `data-id="${e(id)}" aria-label="${e(label + ": " + placeName(id))}"`,
  });
}

function updatePicker(picker) {
  const query = normalizePlaceSearch(
    picker.querySelector("[data-picker-query]").value.trim(),
  );
  const district = picker.querySelector(
    '[data-picker-filter="district"]',
  ).value;
  const type = picker.querySelector('[data-picker-filter="type"]').value;
  const matches = places.filter(
    (place) =>
      (!district || place.district === district) &&
      (!type || place.type === type) &&
      normalizePlaceSearch(
        [place.nameVi, place.nameEn, place.address, place.district].join(" "),
      ).includes(query),
  );
  picker.querySelector("[data-picker-results]").innerHTML = placeRows(
    matches,
    picker.dataset.purpose,
    Number(picker.dataset.limit || 12),
  );
}

function addStop(replaces) {
  open(
    replaces
      ? v("Đổi địa điểm", "Change place")
      : v("Thêm điểm dừng", "Add a stop"),
    `${replaces ? `<p>${v("Chọn địa điểm mới; bạn sẽ cần chọn lại các mục chi phí.", "Choose a new place. You will need to select its priced choices.")}</p>` : ""}
      ${placePicker("stop", replaces)}`,
  );
}

function canSaveDraft() {
  return (
    !app.closed &&
    !app.saved &&
    app.scene !== "release" &&
    app.draft.length > 0 &&
    !problems(app.draft).length
  );
}

function saveReview(updated = false) {
  if (!canSaveDraft()) return;
  const sum = totals(app.draft);
  open(
    updated
      ? v("Chi phí đã thay đổi", "The estimate changed")
      : v("Xem lại trước khi lưu", "Review before saving"),
    `<p>${updated ? v("Một lựa chọn có giá mới. Xem lại số tiền trước khi lưu.", "An option price changed. Review the new amounts before saving.") : app.group ? v("Sau khi lưu, thành viên nhóm có thể xem lịch này.", "After Save, group members will be able to view this itinerary.") : v("Bạn có thể xem lại lịch trong Kế hoạch của tôi.", "You can find the saved itinerary in My plans.")}</p>
    <ul class="expenses">${sum.people.map((person) => `<li><span>${e(guests[person.id])}</span><strong>${e(fmt(person.total))}</strong></li>`).join("")}</ul>
    <div class="section-head summary-rule"><strong>${v("Tổng dự kiến", "Estimated total")}</strong><strong>${e(fmt(sum.total))}</strong></div>`,
    v("Lưu lịch", "Save itinerary"),
    () => {
      if (app.scene === "price" && !app.estimateChanged) {
        app.estimateChanged = true;
        app.addOn = 8000;
        write();
        saveReview(true);
        return false;
      }
      app.saved = true;
      if (active()) app.run.step = "cancelled";
      write();
      go(savedPath);
    },
  );
}

document.addEventListener("click", (event) => {
  const outside = (el) => !el.contains(event.target);
  if (!event.target.closest("[data-popup]")) {
    for (const pop of document.querySelectorAll("[data-popup][open]"))
      if (outside(pop)) pop.open = false;
  }
  const target = event.target.closest("[data-action]");
  if (!target || target.disabled) return;
  const { action, value, id } = target.dataset;
  if (action === "close-dialog") return dialog.close();
  if (action === "dialog-confirm") {
    const finish = dialogAction?.();
    if (finish !== false && dialog.open) dialog.close();
    return;
  }
  if (action === "scenario" || action === "reset")
    return scenario(action === "reset" ? "review" : value);
  if (action === "theme" || action === "locale") {
    if (action === "theme") theme = value;
    else locale = value;
    localStorage.setItem("tripmind-" + action, value);
    shell();
    render();
    header
      .querySelector(`[data-action="${action}"]`)
      ?.closest("details")
      ?.querySelector("summary")
      ?.focus();
    return;
  }
  if (action === "person") {
    selectedPerson = Number(value);
    render(false, ".score-picker > summary");
    return;
  }
  if (action === "signin") {
    app.access = "creator";
    write();
    render(true);
    return;
  }
  if (action === "jump-confirm") {
    document.querySelector("#selection-panel")?.focus();
    return;
  }
  if (action === "new-run") return startRun();
  if (action === "pin" || action === "remove") return selection(action, id);
  if (action === "details") return showDetails(id);
  if (action === "confirm") return confirmRun();
  if (action === "reconnect") {
    app.run.offline = false;
    write();
    render(true);
    nextWork();
    return;
  }
  if (action === "reselect") {
    inspectSelection = true;
    render(true);
    return;
  }
  if (action === "adopt") return adopt();
  if (action === "save-review") return saveReview();
  if (action === "edit-trip") return editTrip();
  if (action === "edit-stop") return stopForm(id);
  if (action === "add-stop") return addStop();
  if (action === "replace-stop") return addStop(id);
  if (action === "goto-stop") {
    const summary = document.getElementById("stop-" + id);
    summary.parentElement.open = true;
    summary.focus();
    return;
  }
  if (action.startsWith("picker-")) {
    const picker = target.closest(".place-picker");
    const results = picker.querySelector("[data-picker-results]");
    if (action === "picker-more") {
      const previous = Number(picker.dataset.limit || 12);
      picker.dataset.limit = previous + 12;
      updatePicker(picker);
      results.querySelectorAll(".place-detail-link")[previous]?.focus();
      return;
    }
    if (action === "picker-back") {
      updatePicker(picker);
      results
        .querySelector(
          `[data-action="picker-detail"][data-id="${CSS.escape(id)}"]`,
        )
        ?.focus();
      return;
    }
    if (action === "picker-detail") {
      const place = findPlace(id);
      results.innerHTML = `<section class="panel stack">
        <h3 tabindex="-1">${e(placeName(id))}</h3>
        <p>${e(place.address)}</p>
        ${locale === "vi" ? `<p>${e(place.description)}</p>` : ""}
        <p>${v("Giá tham khảo", "Reference price")} · ${place.listedVisitPriceVnd == null ? v("Chưa có giá", "Price unavailable") : e(fmt(place.listedVisitPriceVnd))}</p>
        <div class="actions">${pickerChoice(id, picker.dataset.purpose)}
          ${button(v("Về danh sách", "Back to results"), "picker-back", { attrs: `data-id="${e(id)}"` })}</div>
      </section>`;
      results.querySelector("h3").focus();
      return;
    }
    if (picker.dataset.purpose === "origin") {
      const form = picker.closest("form");
      form.elements.origin.value = id;
      form.querySelector("[data-origin-name]").textContent = placeName(id);
      const details = picker.closest("details");
      details.open = false;
      details.querySelector("summary").focus();
      return;
    }
    const replaces = picker.dataset.replaces;
    const newId = String(
      Math.max(0, ...app.draft.map((row) => Number(row.id))) + 1,
    );
    stateChange(() => {
      const index = app.draft.findIndex((stop) => stop.id === replaces);
      const old = app.draft[index];
      const previous = app.draft.at(-1);
      const start = previous
        ? minute(previous.time) + previous.duration + 10
        : minute(app.opens);
      const next = {
        id: newId,
        placeId: id,
        date: old ? stopDate(old) : previous ? stopDate(previous) : app.start,
        time: old?.time || (start < 1440 ? clock(start) : app.opens),
        duration: old?.duration || 45,
        quantities: guests.map(() => 0),
      };
      if (index === -1) app.draft.push(next);
      else app.draft.splice(index, 1, next);
      app.draft.sort((a, b) => stopDate(a).localeCompare(stopDate(b)));
    }, "#stop-" + newId);
    dialog.close();
    requestAnimationFrame(() => {
      const summary = document.getElementById("stop-" + newId);
      if (summary) {
        summary.parentElement.open = true;
        summary.focus();
      }
    });
    return;
  }
  if (action === "move-stop" || action === "delete-stop") {
    const index = app.draft.findIndex((stop) => stop.id === id);
    const run = () =>
      stateChange(
        () => {
          const [stop] = app.draft.splice(index, 1);
          if (action === "move-stop")
            app.draft.splice(index + Number(value), 0, stop);
        },
        action === "move-stop" ? "#stop-" + id : "[data-action=add-stop]",
      );
    if (action === "delete-stop")
      open(
        v("Xóa điểm dừng?", "Remove this stop?"),
        `<p>${e(placeName(app.draft[index].placeId))}</p>`,
        v("Xóa điểm dừng", "Remove stop"),
        run,
      );
    else run();
    return;
  }
  if (action === "cancel")
    open(
      v("Hủy bản nháp?", "Cancel this draft?"),
      `<p>${v("Bạn sẽ không thể chỉnh sửa hoặc lưu bản nháp đã hủy. Công việc AI đang chạy cũng sẽ dừng.", "A cancelled draft cannot be edited or saved. Active agent work stops too.")}</p>`,
      v("Hủy bản nháp", "Cancel draft"),
      () => {
        app.closed = true;
        if (app.run) app.run.step = "cancelled";
        write();
        render(true);
      },
    );
});

document.addEventListener("keydown", (event) => {
  if (event.key !== "Escape" || dialog.open) return;
  for (const popup of document.querySelectorAll(
    "[data-popup][open], #scenarios[open]",
  )) {
    popup.open = false;
    popup.querySelector("summary").focus();
  }
});

document.addEventListener("change", (event) => {
  if (event.target.name === "scope") syncScope(event.target.value === "group");
  if (event.target.matches("[data-picker-filter]")) refreshPicker(event.target);
});

document.addEventListener("input", (event) => {
  if (event.target.matches("[data-picker-query]")) refreshPicker(event.target);
});

function refreshPicker(input) {
  const picker = input.closest(".place-picker");
  delete picker.dataset.limit;
  updatePicker(picker);
}

document.addEventListener("submit", (event) => {
  event.preventDefault();
  if (event.target.closest("dialog")) {
    dialog.querySelector("[data-action=dialog-confirm]")?.click();
    return;
  }
  if (event.target.id !== "start-form") return;
  const trip = readTrip(event.target);
  if (!trip) return;
  const values = new FormData(event.target);
  const scope = values.get("scope");
  const mode = values.get("mode");
  const people = scope === "group" ? values.getAll("people").map(Number) : [0];
  if (!people.length) {
    event.target.querySelector("#form-error").textContent = v(
      "Chọn ít nhất một người tham gia.",
      "Select at least one traveler.",
    );
    event.target.querySelector('[name="people"]').focus();
    return;
  }
  selectPlan("trip-" + crypto.randomUUID(), {
    ...fixture("start"),
    ...trip,
    mode,
    group: scope === "group",
    budget: scope === "group" ? fixture("start").budget : trip.budget,
    people,
  });
  write();
  go(sessionPath);
});

document.querySelector("#skip").addEventListener("click", (event) => {
  event.preventDefault();
  main.focus();
});
window.addEventListener("hashchange", () => {
  inspectSelection = false;
  if (dialog.open) dialog.close();
  const id = routedPlanId();
  if (id !== planId && records.has(id)) {
    selectPlan(id, records.get(id));
    nextWork();
  }
  render(true);
});
shell();
render();
nextWork();
