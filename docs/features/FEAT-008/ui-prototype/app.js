import { VIEWERS, GROUP_NAME, SCENARIOS } from "./data/fixtures.js";

const TZ = "Asia/Ho_Chi_Minh";
const PAGE_SIZE = 5;

const COPY = {
  vi: {
    skip: "Đến nội dung chính",
    navAccounts: "Quản lý tài khoản",
    navInvitations: "Lời mời doanh nghiệp",
    navPromotions: "Kiểm duyệt quảng bá",
    navLimits: "Giới hạn Agent Mode",
    navPlans: "Kế hoạch",
    language: "Ngôn ngữ",
    theme: "Giao diện",
    themes: { system: "Hệ thống", light: "Sáng", dark: "Tối" },
    adminTitle: "Giới hạn Agent Mode",
    adminIntro:
      "Đặt số lượt Agent Mode mới mỗi ngày. Lượt đặt lại lúc 00:00 giờ TP. Hồ Chí Minh. Thay đổi áp dụng ngay cho các lượt bắt đầu tiếp theo; lượt đã bắt đầu không bị ảnh hưởng.",
    scopeTitle: {
      individual: "Lượt cá nhân mỗi tài khoản",
      group: "Lượt dùng chung mỗi nhóm",
    },
    scopeName: { individual: "Cá nhân", group: "Nhóm" },
    current: "Hiện tại",
    perDay: "lượt mỗi ngày",
    defaultChip: "Mặc định",
    changedChip: "Đã thay đổi",
    revision: "Phiên bản {n}",
    lastChanged: "Đổi lần cuối {time}",
    neverChanged: "Chưa có thay đổi; đang dùng giá trị mặc định {n}.",
    zeroChip: "Đang tạm khoá",
    inputLabel: "Số lượt mỗi ngày",
    inputHint: "Số nguyên từ 0 đến 100. Đặt 0 để tạm khoá lượt mới.",
    save: { individual: "Lưu lượt cá nhân", group: "Lưu lượt nhóm" },
    saving: "Đang lưu…",
    errInvalid: "Nhập số nguyên từ 0 đến 100.",
    errRequired: "Nhập số lượt mỗi ngày.",
    saved:
      "Đã lưu {scope}: {from} → {to}. Áp dụng ngay cho các lượt bắt đầu tiếp theo.",
    unchanged: "{scope} vẫn là {n}. Không có thay đổi nào được ghi.",
    stale:
      "Hạn mức {scope} vừa được đổi ở nơi khác: hiện là {n} (phiên bản {rev}). Giá trị bạn nhập vẫn được giữ; kiểm tra lại rồi lưu nếu vẫn muốn đổi.",
    zeroTitle: {
      individual: "Tạm khoá lượt Agent Mode cá nhân?",
      group: "Tạm khoá lượt Agent Mode nhóm?",
    },
    zeroBody: {
      individual:
        "Từ bây giờ, mọi lượt Agent Mode cá nhân mới sẽ bị từ chối cho đến khi bạn đặt lại giá trị lớn hơn 0. Lượt đã bắt đầu vẫn tiếp tục và Manual Mode vẫn dùng được.",
      group:
        "Từ bây giờ, mọi lượt Agent Mode nhóm mới sẽ bị từ chối cho đến khi bạn đặt lại giá trị lớn hơn 0. Lượt đã bắt đầu vẫn tiếp tục và Manual Mode vẫn dùng được.",
    },
    zeroConfirm: {
      individual: "Tạm khoá lượt cá nhân",
      group: "Tạm khoá lượt nhóm",
    },
    cancel: "Huỷ",
    close: "Đóng",
    historyTitle: "Lịch sử thay đổi",
    filterLabel: "Phạm vi",
    filterAll: "Tất cả",
    colTime: "Thời điểm",
    colScope: "Phạm vi",
    colChange: "Thay đổi",
    colAdmin: "Quản trị viên",
    historyRegion: "Bảng lịch sử thay đổi giới hạn",
    historyEmpty:
      "Chưa có thay đổi nào. Hai hạn mức đang dùng giá trị mặc định.",
    historyEmptyFiltered: "Chưa có thay đổi nào cho phạm vi này.",
    showFilterAll: "Xem tất cả phạm vi",
    showMore: "Xem thêm",
    deniedTitle: "Cần quyền quản trị",
    deniedBody:
      "Chỉ quản trị viên đang hoạt động mới xem và đổi giới hạn Agent Mode.",
    deniedAction: "Về trang kế hoạch",
    signInTitle: "Đăng nhập để tiếp tục",
    signInBody: "Phiên đăng nhập đã hết hạn hoặc bạn chưa đăng nhập.",
    signInAction: "Đăng nhập",
    planTitle: {
      individual: "Chuyến Đà Lạt cuối tuần",
      group: "Dã ngoại Cần Giờ",
    },
    agentTitle: "Agent Mode",
    allowanceTitle: "Lượt Agent Mode hôm nay",
    remainingIndividual: "Còn {r} trong {l} lượt cá nhân hôm nay.",
    remainingGroup: "Còn {r} trong {l} lượt dùng chung của nhóm {g} hôm nay.",
    resetAt: "Đặt lại lúc {time}.",
    refresh: "Làm mới số lượt",
    refreshed: "Đã cập nhật số lượt.",
    chip: {
      available: "Còn lượt",
      exhausted: "Hết lượt hôm nay",
      disabled: "Đang tạm khoá",
    },
    exhaustedIndividual:
      "Bạn đã dùng hết lượt Agent Mode cá nhân hôm nay. Có thể bắt đầu lượt mới sau {time}.",
    exhaustedGroup:
      "Nhóm đã dùng hết lượt Agent Mode dùng chung hôm nay. Có thể bắt đầu lượt mới sau {time}.",
    disabledIndividual:
      "Quản trị viên đang tạm khoá lượt Agent Mode cá nhân mới. Thời điểm đặt lại không mở lại lượt.",
    disabledGroup:
      "Quản trị viên đang tạm khoá lượt Agent Mode nhóm mới. Thời điểm đặt lại không mở lại lượt.",
    manualHint:
      "Bạn vẫn có thể chỉnh bản nháp trong trình soạn thảo bên dưới hoặc",
    manualLink: "tạo kế hoạch thủ công",
    start: "Bắt đầu đề xuất",
    starting: "Đang bắt đầu…",
    started:
      "Đã bắt đầu lượt mới. Đề xuất đang chờ xử lý (FEAT-006, mô phỏng).",
    rejectedExhausted:
      "Không thể bắt đầu: {scope} đã hết lượt hôm nay. Bản nháp của bạn không thay đổi. Có thể bắt đầu lượt mới sau {time}.",
    rejectedDisabled:
      "Không thể bắt đầu: lượt Agent Mode {scope} mới đang bị tạm khoá. Bản nháp của bạn không thay đổi.",
    scopeLower: {
      individual: "lượt cá nhân",
      group: "lượt dùng chung của nhóm",
    },
    controls: "Điều khiển bản mô phỏng",
    controlsNote:
      "Chỉ dùng để chọn kịch bản trong bản mô phỏng. Không thuộc giao diện sản phẩm; footer của ứng dụng giữ nguyên.",
    placeholder:
      "Vùng giữ chỗ của bản mô phỏng: trình soạn thảo, chi phí và Lưu hiện có của FEAT-004 và FEAT-006 nằm ở đây và không thay đổi.",
    scenario: "Kịch bản",
    viewer: "Người xem",
    advance: "Chuyển đồng hồ qua nửa đêm",
    clock: "Đồng hồ mô phỏng: {time}",
    reset: "Đặt lại kịch bản",
    scenarioNames: {
      S1: "Admin: giá trị mặc định",
      S2: "Admin: đổi hạn mức và lịch sử",
      S3: "Admin: xung đột phiên bản",
      S4: "Admin: tạm khoá lượt nhóm",
      S5: "Thành viên mở trang admin",
      S6: "Cá nhân: còn lượt",
      S7: "Cá nhân: hết lượt",
      S8: "Nhóm: số lượt hiển thị đã cũ",
      S9: "Nhóm: đang tạm khoá",
      S10: "Cá nhân: qua nửa đêm",
    },
    simulated: "Mô phỏng",
  },
  en: {
    skip: "Skip to main content",
    navAccounts: "Account administration",
    navInvitations: "Business invitations",
    navPromotions: "Promotion moderation",
    navLimits: "Agent Mode limits",
    navPlans: "Plans",
    language: "Language",
    theme: "Theme",
    themes: { system: "System", light: "Light", dark: "Dark" },
    adminTitle: "Agent Mode limits",
    adminIntro:
      "Set how many new Agent Mode runs are allowed each day. Runs reset at 00:00 Ho Chi Minh City time. Changes apply to the next starts immediately; runs already started are not affected.",
    scopeTitle: {
      individual: "Individual runs per account",
      group: "Shared runs per group",
    },
    scopeName: { individual: "Individual", group: "Group" },
    current: "Current",
    perDay: "runs per day",
    defaultChip: "Default",
    changedChip: "Changed",
    revision: "Revision {n}",
    lastChanged: "Last changed {time}",
    neverChanged: "Not changed yet; using the default of {n}.",
    zeroChip: "Paused",
    inputLabel: "Runs per day",
    inputHint: "A whole number from 0 to 100. Set 0 to pause new runs.",
    save: { individual: "Save individual runs", group: "Save group runs" },
    saving: "Saving…",
    errInvalid: "Enter a whole number from 0 to 100.",
    errRequired: "Enter the runs per day.",
    saved:
      "Saved {scope}: {from} → {to}. It applies to the next starts immediately.",
    unchanged: "{scope} is still {n}. No change was recorded.",
    stale:
      "The {scope} limit was just changed elsewhere: it is now {n} (revision {rev}). Your entry is kept; review it and save again if you still want to change it.",
    zeroTitle: {
      individual: "Pause individual Agent Mode runs?",
      group: "Pause group Agent Mode runs?",
    },
    zeroBody: {
      individual:
        "From now on, every new individual Agent Mode run is refused until you set a value above 0. Runs already started continue and Manual Mode stays available.",
      group:
        "From now on, every new group Agent Mode run is refused until you set a value above 0. Runs already started continue and Manual Mode stays available.",
    },
    zeroConfirm: {
      individual: "Pause individual runs",
      group: "Pause group runs",
    },
    cancel: "Cancel",
    close: "Close",
    historyTitle: "Change history",
    filterLabel: "Scope",
    filterAll: "All",
    colTime: "Time",
    colScope: "Scope",
    colChange: "Change",
    colAdmin: "Administrator",
    historyRegion: "Limit change history table",
    historyEmpty: "No changes yet. Both limits use their defaults.",
    historyEmptyFiltered: "No changes for this scope yet.",
    showFilterAll: "Show all scopes",
    showMore: "Show more",
    deniedTitle: "Administrator access required",
    deniedBody:
      "Only active administrators can view and change Agent Mode limits.",
    deniedAction: "Go to plans",
    signInTitle: "Sign in to continue",
    signInBody: "Your session has ended or you are not signed in.",
    signInAction: "Sign in",
    planTitle: { individual: "Da Lat weekend trip", group: "Can Gio day out" },
    agentTitle: "Agent Mode",
    allowanceTitle: "Agent Mode runs today",
    remainingIndividual: "{r} of {l} individual runs left today.",
    remainingGroup: "{r} of {l} shared runs left today for {g}.",
    resetAt: "Resets at {time}.",
    refresh: "Refresh runs left",
    refreshed: "Runs left updated.",
    chip: {
      available: "Runs left",
      exhausted: "Used up today",
      disabled: "Paused",
    },
    exhaustedIndividual:
      "You have used all your individual Agent Mode runs today. You can start a new run after {time}.",
    exhaustedGroup:
      "Your group has used all its shared Agent Mode runs today. A new run can start after {time}.",
    disabledIndividual:
      "An administrator has paused new individual Agent Mode runs. The daily reset does not restore them.",
    disabledGroup:
      "An administrator has paused new group Agent Mode runs. The daily reset does not restore them.",
    manualHint: "You can still edit the draft in the editor below or",
    manualLink: "create a manual plan",
    start: "Start proposal",
    starting: "Starting…",
    started: "New run started. The proposal is queued (FEAT-006, simulated).",
    rejectedExhausted:
      "Couldn't start: {scope} are used up today. Your draft is unchanged. A new run can start after {time}.",
    rejectedDisabled:
      "Couldn't start: new {scope} are paused. Your draft is unchanged.",
    scopeLower: {
      individual: "individual runs",
      group: "the group's shared runs",
    },
    controls: "Prototype controls",
    controlsNote:
      "Only for choosing scenarios in the prototype. Not part of the product UI; the app footer is unchanged.",
    placeholder:
      "Prototype placeholder: the existing FEAT-004 and FEAT-006 editor, spending and Save sit here unchanged.",
    scenario: "Scenario",
    viewer: "Viewer",
    advance: "Move the clock past midnight",
    clock: "Simulated clock: {time}",
    reset: "Reset scenario",
    scenarioNames: {
      S1: "Admin: defaults",
      S2: "Admin: change and history",
      S3: "Admin: revision conflict",
      S4: "Admin: pause group runs",
      S5: "Member opens admin page",
      S6: "Individual: runs left",
      S7: "Individual: used up",
      S8: "Group: stale runs left",
      S9: "Group: paused",
      S10: "Individual: past midnight",
    },
    simulated: "Simulated",
  },
};

const ICONS = {
  refresh:
    '<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M3 12a9 9 0 0 1 15.5-6.2L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-15.5 6.2L3 16"/><path d="M3 21v-5h5"/></svg>',
  close:
    '<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><path d="M18 6 6 18M6 6l12 12"/></svg>',
  globe:
    '<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18"/></svg>',
  sun: '<svg class="icon" viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2 12h2M20 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4"/></svg>',
};

const MARK =
  '<svg viewBox="0 0 155 32" role="img" aria-label="TripMind"><rect width="32" height="32" rx="8" fill="var(--route)"/><path d="M7 9h18M16 9v17" fill="none" stroke="var(--on-route)" stroke-width="3" stroke-linecap="round"/><circle cx="7" cy="9" r="3" fill="var(--on-route)"/><circle cx="16" cy="26" r="3" fill="var(--on-route)"/><text x="40" y="24" fill="currentColor" font-family="system-ui,sans-serif" font-size="23" font-weight="750">TripMind</text></svg>';

const ui = {
  locale: localStorage.getItem("tripmind-locale") === "en" ? "en" : "vi",
  theme: localStorage.getItem("tripmind-theme") || "system",
  scenario: "S1",
  filter: "all",
  shown: PAGE_SIZE,
  feedback: {},
  drafts: {},
  pending: null,
  panelNotice: null,
};
let state;

const $ = (sel) => document.querySelector(sel);
const t = () => COPY[ui.locale];
const fill = (text, values) =>
  text.replace(/\{(\w+)\}/g, (_, key) => String(values[key] ?? ""));
const escapeHtml = (value) =>
  String(value).replace(
    /[&<>"]/g,
    (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c],
  );

function announce(message) {
  const region = $("#announce");
  region.textContent = "";
  requestAnimationFrame(() => (region.textContent = message));
}

/** "00:00 ngày 21/12/2026" or "00:00 on 21 Dec 2026" in Ho Chi Minh City time, kept on one line. */
function formatTime(iso) {
  const date = new Date(iso);
  const time = new Intl.DateTimeFormat("en-GB", {
    timeZone: TZ,
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
  }).format(date);
  if (ui.locale === "vi") {
    const day = new Intl.DateTimeFormat("vi-VN", {
      timeZone: TZ,
      day: "2-digit",
      month: "2-digit",
      year: "numeric",
    }).format(date);
    return `${time} ngày ${day}`.replaceAll(" ", "\u00a0");
  }
  const day = new Intl.DateTimeFormat("en-GB", {
    timeZone: TZ,
    day: "numeric",
    month: "short",
    year: "numeric",
  }).format(date);
  return `${time} on ${day}`.replaceAll(" ", "\u00a0");
}

function localDate(iso) {
  return new Intl.DateTimeFormat("en-CA", { timeZone: TZ }).format(
    new Date(iso),
  );
}

function nextResetIso(iso) {
  const date = localDate(iso);
  const next = new Date(`${date}T00:00:00+07:00`);
  next.setUTCDate(next.getUTCDate() + 1);
  return next.toISOString();
}

// ---- Simulated provider, following the FEAT-008 OpenAPI operations ----

function ownerKey(route) {
  return route === "plan-group" ? "group" : state.viewer;
}

function usedToday(route) {
  if (localDate(state.now) !== state.usedDate) return 0;
  return state.used[ownerKey(route)] ?? 0;
}

/** GET /planning-sessions/{sessionId}/agent-allowance */
function readAllowance(route) {
  const scope = route === "plan-group" ? "group" : "individual";
  const dailyLimit = state.settings[scope].dailyLimit;
  const used = usedToday(route);
  const remaining = Math.max(0, dailyLimit - used);
  const status =
    dailyLimit === 0 ? "disabled" : remaining === 0 ? "exhausted" : "available";
  return {
    scope,
    status,
    dailyLimit,
    used,
    remaining,
    accountingDate: localDate(state.now),
    resetAt: nextResetIso(state.now),
  };
}

/** POST /planning-sessions/{sessionId}/agent-runs (daily allowance outcomes only) */
function startRun(route) {
  const allowance = readAllowance(route);
  if (allowance.status !== "available") {
    return {
      status: 429,
      problem: {
        type: `urn:tripmind:problem:agent-daily-allowance-${allowance.status}`,
        scope: allowance.scope,
        dailyLimit: allowance.dailyLimit,
        accountingDate: allowance.accountingDate,
        resetAt: allowance.resetAt,
      },
    };
  }
  if (localDate(state.now) !== state.usedDate) {
    state.usedDate = localDate(state.now);
    for (const key of Object.keys(state.used)) state.used[key] = 0;
  }
  state.used[ownerKey(route)] += 1;
  return { status: 202 };
}

/** PUT /admin/agent-usage-limits/{scope} */
function putLimit(scope, dailyLimit, revision) {
  const current = state.settings[scope];
  if (state.staleConflict) {
    state.staleConflict = false;
    const changed = {
      ...current,
      dailyLimit: scope === "group" ? 12 : 7,
      isDefault: false,
      revision: current.revision + 1,
      lastChangedAt: state.now,
    };
    recordChange(scope, current.dailyLimit, changed, "Thảo");
    return { status: 409, currentLimit: changed };
  }
  if (revision !== current.revision)
    return { status: 409, currentLimit: current };
  if (dailyLimit === current.dailyLimit)
    return { status: 200, limit: current, unchanged: true };
  const next = {
    ...current,
    dailyLimit,
    isDefault: false,
    revision: current.revision + 1,
    lastChangedAt: state.now,
  };
  recordChange(
    scope,
    current.dailyLimit,
    next,
    VIEWERS.admin.name.split(" ")[0],
  );
  return { status: 200, limit: next, previous: current.dailyLimit };
}

function recordChange(scope, previousLimit, next, displayName) {
  state.settings[scope] = next;
  state.history.unshift({
    changeId: crypto.randomUUID(),
    scope,
    previousLimit,
    newLimit: next.dailyLimit,
    revision: next.revision,
    changedAt: next.lastChangedAt,
    changedBy: { accountId: VIEWERS.admin.accountId, displayName },
  });
}

// ---- Rendering ----

function renderHeader() {
  const c = t();
  const viewer = VIEWERS[state.viewer];
  const links =
    viewer.role === "admin"
      ? [
          ["#", c.navAccounts, false],
          ["#", c.navInvitations, false],
          ["#", c.navPromotions, false],
          ["#admin", c.navLimits, state.route === "admin"],
        ]
      : viewer.role === "member"
        ? [
            [
              "#" + (state.route === "admin" ? "plan-individual" : state.route),
              c.navPlans,
              state.route !== "admin",
            ],
          ]
        : [];
  $("#header").innerHTML = `
    <div class="shell bar">
      <a class="brand" href="#">${MARK}</a>
      <nav aria-label="${ui.locale === "vi" ? "Điều hướng chính" : "Main navigation"}" class="limits-nav">
        ${links
          .map(
            ([href, label, current]) =>
              `<a href="${href}"${current ? ' aria-current="page"' : ""}${href === "#" ? ` data-simulated="true" title="${c.simulated}"` : ""}>${label}</a>`,
          )
          .join("")}
      </nav>
      <div class="preferences">
        <div id="pref-language"></div>
        <div id="pref-theme"></div>
      </div>
    </div>`;
  window.createSelect(
    $("#pref-language"),
    "language",
    c.language,
    [
      { value: "vi", label: "Tiếng Việt", lang: "vi" },
      { value: "en", label: "English", lang: "en" },
    ],
    ui.locale,
    (value) => {
      ui.locale = value;
      localStorage.setItem("tripmind-locale", value);
      document.documentElement.lang = value;
      render();
    },
    ICONS.globe,
  );
  window.createSelect(
    $("#pref-theme"),
    "theme",
    c.theme,
    Object.entries(c.themes).map(([value, label]) => ({ value, label })),
    ui.theme,
    (value) => {
      ui.theme = value;
      localStorage.setItem("tripmind-theme", value);
      document.documentElement.dataset.theme = value;
    },
    ICONS.sun,
  );
}

function stateView(title, body, action, href) {
  return `<section class="panel state-view" aria-labelledby="page-heading">
      <h1 id="page-heading" tabindex="-1">${title}</h1>
      <p class="intro">${body}</p>
      <a class="button-link" href="${href}">${action}</a>
    </section>`;
}

function renderAdmin() {
  const c = t();
  const viewer = VIEWERS[state.viewer];
  document.title = `${c.adminTitle} · TripMind`;
  if (!viewer.role)
    return stateView(c.signInTitle, c.signInBody, c.signInAction, "#");
  if (viewer.role !== "admin")
    return stateView(
      c.deniedTitle,
      c.deniedBody,
      c.deniedAction,
      "#plan-individual",
    );
  return `
    <h1 id="page-heading" tabindex="-1">${c.adminTitle}</h1>
    <p class="intro">${c.adminIntro}</p>
    <div class="grid limit-grid">
      ${["individual", "group"].map(limitCard).join("")}
    </div>
    ${historySection()}`;
}

function limitCard(scope) {
  const c = t();
  const s = state.settings[scope];
  const draft = ui.drafts[scope] ?? String(s.dailyLimit);
  const feedback = ui.feedback[scope];
  const error = ui.feedback[scope + "-field"];
  const busy = ui.pending === scope;
  const chip =
    s.dailyLimit === 0
      ? `<span class="chip rejected">${c.zeroChip}</span>`
      : s.isDefault
        ? `<span class="chip approved">${c.defaultChip}</span>`
        : `<span class="chip pending">${c.changedChip}</span>`;
  return `
    <section class="panel limit-card" aria-labelledby="${scope}-title">
      <h2 id="${scope}-title">${c.scopeTitle[scope]}</h2>
      <p class="limit-value"><span class="cell-label">${c.current}</span>
        <strong>${s.dailyLimit}</strong> <span>${c.perDay}</span> ${chip}</p>
      <p class="muted">${s.isDefault ? fill(c.neverChanged, { n: s.defaultLimit }) : fill(c.lastChanged, { time: formatTime(s.lastChangedAt) })} · ${fill(c.revision, { n: s.revision })}</p>
      <form class="limit-form" data-scope="${scope}" novalidate>
        <label for="${scope}-input">${c.inputLabel}</label>
        <p class="hint" id="${scope}-hint">${c.inputHint}</p>
        <input id="${scope}-input" name="dailyLimit" type="text" inputmode="numeric" autocomplete="off"
          value="${escapeHtml(draft)}" aria-describedby="${scope}-hint ${scope}-error"${error ? ' aria-invalid="true"' : ""} />
        <p class="field-error" id="${scope}-error">${error ?? ""}</p>
        <button class="primary" type="submit"${busy ? ' aria-disabled="true"' : ""}>${busy ? c.saving : c.save[scope]}</button>
      </form>
      <div class="feedback${feedback ? " " + feedback.kind : ""}" id="${scope}-feedback" role="${feedback?.kind === "error" ? "alert" : "status"}" tabindex="-1">${feedback?.text ?? ""}</div>
    </section>`;
}

function historySection() {
  const c = t();
  const rows = state.history.filter(
    (h) => ui.filter === "all" || h.scope === ui.filter,
  );
  const page = rows.slice(0, ui.shown);
  let body;
  if (!state.history.length)
    body = `<p class="empty-message">${c.historyEmpty}</p>`;
  else if (!rows.length)
    body = `<p class="empty-message">${c.historyEmptyFiltered}</p><button type="button" data-action="filter-all">${c.showFilterAll}</button>`;
  else
    body = `
      <div class="table-wrap" role="region" aria-label="${c.historyRegion}" tabindex="0">
        <table>
          <thead><tr><th scope="col">${c.colTime}</th><th scope="col">${c.colScope}</th><th scope="col">${c.colChange}</th><th scope="col">${c.colAdmin}</th></tr></thead>
          <tbody>
            ${page
              .map(
                (h) => `<tr>
                  <th scope="row"><span class="cell-label">${c.colTime}</span>${formatTime(h.changedAt)}</th>
                  <td><span class="cell-label">${c.colScope}</span>${c.scopeName[h.scope]}</td>
                  <td><span class="cell-label">${c.colChange}</span>${h.previousLimit} → ${h.newLimit}</td>
                  <td><span class="cell-label">${c.colAdmin}</span>${escapeHtml(h.changedBy.displayName)}</td>
                </tr>`,
              )
              .join("")}
          </tbody>
        </table>
      </div>
      ${rows.length > ui.shown ? `<button type="button" data-action="more">${c.showMore}</button>` : ""}`;
  return `
    <section class="panel history" aria-labelledby="history-title">
      <div class="history-head">
        <h2 id="history-title">${c.historyTitle}</h2>
        ${state.history.length ? '<div id="history-filter"></div>' : ""}
      </div>
      ${body}
    </section>`;
}

function renderPlan() {
  const c = t();
  const viewer = VIEWERS[state.viewer];
  const scope = state.route === "plan-group" ? "group" : "individual";
  document.title = `${c.planTitle[scope]} · TripMind`;
  if (!viewer.role)
    return stateView(c.signInTitle, c.signInBody, c.signInAction, "#");
  const a = ui.allowance;
  const reset = formatTime(a.resetAt);
  const remainingText =
    scope === "group"
      ? fill(c.remainingGroup, {
          r: a.remaining,
          l: a.dailyLimit,
          g: GROUP_NAME,
        })
      : fill(c.remainingIndividual, { r: a.remaining, l: a.dailyLimit });
  const chipClass = {
    available: "approved",
    exhausted: "pending",
    disabled: "rejected",
  }[a.status];
  const reason =
    a.status === "exhausted"
      ? fill(scope === "group" ? c.exhaustedGroup : c.exhaustedIndividual, {
          time: reset,
        })
      : a.status === "disabled"
        ? scope === "group"
          ? c.disabledGroup
          : c.disabledIndividual
        : "";
  const notice = ui.panelNotice;
  const busy = ui.pending === "start";
  return `
    <h1 id="page-heading" tabindex="-1">${c.planTitle[scope]}</h1>
    <section class="panel agent-panel" aria-labelledby="agent-title">
      <h2 id="agent-title">${c.agentTitle}</h2>
      <div class="allowance" role="group" aria-labelledby="allowance-title">
        <div class="allowance-head">
          <h3 id="allowance-title">${c.allowanceTitle}</h3>
          <span class="chip ${chipClass}">${c.chip[a.status]}</span>
          <button type="button" class="icon-button" data-action="refresh" aria-label="${c.refresh}" data-tooltip="refresh-tip">${ICONS.refresh}</button>
          <span id="refresh-tip" class="tooltip" role="tooltip" popover="manual">${c.refresh}</span>
        </div>
        <p>${remainingText}${a.status === "disabled" ? "" : " " + fill(c.resetAt, { time: reset })}</p>
      </div>
      ${reason ? `<p class="start-reason" id="start-reason">${reason} ${c.manualHint} <a href="#" data-simulated="true">${c.manualLink}</a>.</p>` : ""}
      <div class="feedback${notice ? " " + notice.kind : ""}" id="start-feedback" role="${notice?.kind === "error" ? "alert" : "status"}" tabindex="-1">${notice?.text ?? ""}</div>
      <button class="primary start" type="button" data-action="start"${a.status !== "available" ? ' disabled aria-describedby="start-reason"' : ""}${busy ? ' aria-disabled="true"' : ""}>${busy ? c.starting : c.start}</button>
    </section>
    <section class="panel editor-placeholder" aria-label="${ui.locale === "vi" ? "Trình soạn thảo lịch trình (mô phỏng)" : "Itinerary editor (simulated)"}">
      <p class="muted">${c.placeholder}</p>
    </section>`;
}

function renderFooter() {
  const c = t();
  $("#footer").innerHTML = `
    <aside class="proto-controls" aria-labelledby="proto-title">
      <h2 id="proto-title">${c.controls}</h2>
      <p class="muted">${c.controlsNote}</p>
      <div class="proto-row">
        <div id="proto-scenario"></div>
        <button type="button" data-action="reset">${c.reset}</button>
        ${state.route === "plan-individual" && ui.scenario === "S10" ? `<button type="button" data-action="advance">${c.advance}</button>` : ""}
      </div>
      <p class="muted">${fill(c.clock, { time: formatTime(state.now) })} · ${c.viewer}: ${VIEWERS[state.viewer].name}</p>
    </aside>`;
  window.createSelect(
    $("#proto-scenario"),
    "scenario",
    c.scenario,
    SCENARIOS.map((s) => ({
      value: s.id,
      label: `${s.id} · ${c.scenarioNames[s.id]} (${s.acs})`,
    })),
    ui.scenario,
    (value) => loadScenario(value, true),
  );
}

function render({ focusHeading = false } = {}) {
  const c = t();
  $("#skip").textContent = c.skip;
  renderHeader();
  if (state.route !== "admin" && !ui.allowance)
    ui.allowance = snapshotAllowance();
  $("#main").innerHTML = state.route === "admin" ? renderAdmin() : renderPlan();
  const filter = $("#history-filter");
  if (filter)
    window.createSelect(
      filter,
      "history-scope",
      c.filterLabel,
      [
        { value: "all", label: c.filterAll },
        { value: "individual", label: c.scopeName.individual },
        { value: "group", label: c.scopeName.group },
      ],
      ui.filter,
      (value) => {
        ui.filter = value;
        ui.shown = PAGE_SIZE;
        render();
        $("#history-scope")?.focus();
      },
    );
  renderFooter();
  if (focusHeading) $("#page-heading")?.focus();
}

function snapshotAllowance() {
  const fresh = readAllowance(state.route);
  if (state.snapshotUsed == null) return fresh;
  const used = state.snapshotUsed;
  state.snapshotUsed = null;
  const remaining = Math.max(0, fresh.dailyLimit - used);
  return {
    ...fresh,
    used,
    remaining,
    status: remaining ? "available" : fresh.status,
  };
}

function loadScenario(id, focusHeading) {
  ui.scenario = id;
  state = SCENARIOS.find((s) => s.id === id).make();
  state.usedDate = localDate(state.now);
  Object.assign(ui, {
    filter: "all",
    shown: PAGE_SIZE,
    feedback: {},
    drafts: {},
    pending: null,
    panelNotice: null,
    allowance: null,
  });
  if (location.hash.slice(1) !== state.route)
    history.replaceState(null, "", "#" + state.route);
  render({ focusHeading });
}

// ---- Interactions ----

function submitLimit(scope, confirmedZero = false) {
  const c = t();
  const raw = $(`#${scope}-input`).value.trim();
  ui.drafts[scope] = raw;
  ui.feedback[scope] = null;
  ui.feedback[scope + "-field"] = null;
  if (raw === "") ui.feedback[scope + "-field"] = c.errRequired;
  else if (!/^\d+$/.test(raw) || Number(raw) > 100)
    ui.feedback[scope + "-field"] = c.errInvalid;
  if (ui.feedback[scope + "-field"]) {
    render();
    $(`#${scope}-input`).focus();
    return;
  }
  const value = Number(raw);
  if (value === 0 && !confirmedZero && state.settings[scope].dailyLimit !== 0)
    return openZeroDialog(scope);
  ui.pending = scope;
  render();
  setTimeout(() => {
    ui.pending = null;
    const result = putLimit(scope, value, state.settings[scope].revision);
    const name = c.scopeName[scope];
    if (result.status === 409) {
      ui.feedback[scope] = {
        kind: "error",
        text: fill(c.stale, {
          scope: name.toLocaleLowerCase(),
          n: result.currentLimit.dailyLimit,
          rev: result.currentLimit.revision,
        }),
      };
    } else if (result.unchanged) {
      ui.feedback[scope] = {
        kind: "",
        text: fill(c.unchanged, { scope: name, n: value }),
      };
      delete ui.drafts[scope];
    } else {
      ui.feedback[scope] = {
        kind: "success",
        text: fill(c.saved, {
          scope: name.toLocaleLowerCase(),
          from: result.previous,
          to: value,
        }),
      };
      delete ui.drafts[scope];
    }
    render();
    $(`#${scope}-feedback`).focus();
  }, 450);
}

function openZeroDialog(scope) {
  const c = t();
  const dialog = $("#dialog");
  const opener = $(`.limit-form[data-scope="${scope}"] button[type=submit]`);
  dialog.innerHTML = `
    <div class="dialog-head">
      <h2 id="dialog-title">${c.zeroTitle[scope]}</h2>
      <button type="button" class="icon-button" data-close aria-label="${c.close}">${ICONS.close}</button>
    </div>
    <p>${c.zeroBody[scope]}</p>
    <div class="dialog-actions">
      <button type="button" data-close>${c.cancel}</button>
      <button type="button" class="destructive" data-confirm>${c.zeroConfirm[scope]}</button>
    </div>`;
  dialog.onclose = () => {
    if (dialog.returnValue === "confirm") submitLimit(scope, true);
    else opener?.focus();
    dialog.returnValue = "";
  };
  dialog
    .querySelectorAll("[data-close]")
    .forEach((b) => (b.onclick = () => dialog.close("cancel")));
  dialog.querySelector("[data-confirm]").onclick = () =>
    dialog.close("confirm");
  dialog.showModal();
  dialog.querySelector("[data-close]:not(.icon-button)").focus();
}

function start() {
  const c = t();
  if (ui.pending) return;
  ui.pending = "start";
  ui.panelNotice = null;
  render();
  announce(c.starting);
  setTimeout(() => {
    ui.pending = null;
    const result = startRun(state.route);
    ui.allowance = readAllowance(state.route);
    if (result.status === 429) {
      const p = result.problem;
      ui.panelNotice = {
        kind: "error",
        text: p.type.endsWith("disabled")
          ? fill(c.rejectedDisabled, { scope: c.scopeLower[p.scope] })
          : fill(c.rejectedExhausted, {
              scope: c.scopeLower[p.scope],
              time: formatTime(p.resetAt),
            }),
      };
      render();
      $("#start-feedback").focus();
    } else {
      ui.panelNotice = { kind: "success", text: c.started };
      render();
      const button = $(".start");
      (button && !button.disabled ? button : $("#start-feedback")).focus();
    }
  }, 450);
}

document.addEventListener("submit", (event) => {
  const form = event.target.closest(".limit-form");
  if (!form) return;
  event.preventDefault();
  if (ui.pending) return;
  submitLimit(form.dataset.scope);
});

document.addEventListener("click", (event) => {
  const target = event.target.closest("[data-action], [data-simulated]");
  if (!target) return;
  if (target.dataset.simulated) {
    event.preventDefault();
    announce(t().simulated);
    return;
  }
  const action = target.dataset.action;
  if (action === "start") start();
  if (action === "refresh") {
    ui.allowance = readAllowance(state.route);
    ui.panelNotice = null;
    render();
    $("[data-action=refresh]").focus();
    announce(t().refreshed);
  }
  if (action === "more") {
    ui.shown += PAGE_SIZE;
    render();
    $(
      "tbody tr:nth-child(" + (ui.shown - PAGE_SIZE + 1) + ") th",
    )?.setAttribute("tabindex", "-1");
    $("tbody tr:nth-child(" + (ui.shown - PAGE_SIZE + 1) + ") th")?.focus();
  }
  if (action === "filter-all") {
    ui.filter = "all";
    render();
    $("#history-scope")?.focus();
  }
  if (action === "reset") loadScenario(ui.scenario, true);
  if (action === "advance") {
    state.now = "2026-12-20T17:00:05Z";
    render();
    $("[data-action=refresh]").focus();
  }
});

window.addEventListener("hashchange", () => {
  const route = location.hash.slice(1);
  if (
    !["admin", "plan-individual", "plan-group"].includes(route) ||
    route === state.route
  )
    return;
  state.route = route;
  ui.allowance = null;
  ui.panelNotice = null;
  render({ focusHeading: true });
});

// Module scripts run after the deferred shared controls and the parsed DOM.
loadScenario("S1", false);
