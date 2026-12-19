const MESSAGES = {
  vi: {
    skipToContent: "Chuyển đến nội dung",
    protoScenario: "Kịch bản",
    protoReset: "Đặt lại",
    navDiscover: "Khám phá",
    navPlans: "Lịch trình",
    labelLanguage: "Ngôn ngữ",
    labelTheme: "Giao diện",
    themeSystem: "Hệ thống",
    themeLight: "Sáng",
    themeDark: "Tối",
    surfaceEyebrow: "Bề mặt sản phẩm minh họa",
    pageTitle: "Lịch trình & Kiểm soát hiển thị",
    exposureHeading: "Chế độ lập lịch hiện khả dụng",
    manualModeTitle: "Chế độ Thủ công (Manual Mode)",
    modeAvailable: "Khả dụng",
    manualModeDesc:
      "Luôn hoạt động độc lập với cấu hình Agent Mode và hạn mức model.",
    agentModeTitle: "Chế độ Agent (Agent Mode)",
    agentModeOn: "Đã bật",
    agentModeOff: "Đang tắt (mặc định công khai)",
    agentModeDescOn: "Đã được ủy quyền riêng qua VITE_AGENT_MODE=true.",
    agentModeDescOff:
      "Ẩn khỏi giao diện công khai cho đến khi có ủy quyền riêng (FR-021, BR-003).",
    footerTagline: "Lên kế hoạch chuyến đi TP.HCM cùng dữ liệu đã kiểm chứng",
    footerCredits: "Nguồn dữ liệu",
    buildLabel: "Phiên bản",
    popoverTitle: "Thông tin phiên bản triển khai",
    parityLabel: "Trạng thái khớp",
    webShaLabel: "Web bundle",
    apiShaLabel: "Backend API (GET /version)",
    builtAtLabel: "Thời điểm build",
    copyBtn: "Sao chép",
    copiedBtn: "Đã sao chép",
    retryBtn: "Kiểm tra lại API",
    parityMatched: "Khớp",
    parityMismatch: "Lệch phiên bản",
    parityUnavailable: "API không khả dụng",
    badgeMismatch: "Lệch",
    apiUnavailableValue: "Không thể đọc",
    builtAtNull: "Chưa đóng gói (dev)",
    retryAnnounce: "Đã cập nhật trạng thái phiên bản từ API.",
    copiedAnnounce: "Đã sao chép mã phiên bản.",
  },
  en: {
    skipToContent: "Skip to content",
    protoScenario: "Scenario",
    protoReset: "Reset",
    navDiscover: "Discover",
    navPlans: "Plans",
    labelLanguage: "Language",
    labelTheme: "Theme",
    themeSystem: "System",
    themeLight: "Light",
    themeDark: "Dark",
    surfaceEyebrow: "Product surface demonstration",
    pageTitle: "Planning & Exposure Controls",
    exposureHeading: "Available planning modes",
    manualModeTitle: "Manual Mode",
    modeAvailable: "Available",
    manualModeDesc:
      "Always usable independently of Agent Mode configuration and model limits.",
    agentModeTitle: "Agent Mode",
    agentModeOn: "Enabled",
    agentModeOff: "Hidden (public default)",
    agentModeDescOn: "Separately authorized via VITE_AGENT_MODE=true.",
    agentModeDescOff:
      "Hidden from public builds until separate authorization (FR-021, BR-003).",
    footerTagline: "Plan Ho Chi Minh City trips with checked data",
    footerCredits: "Credits",
    buildLabel: "Build",
    popoverTitle: "Deployed revision details",
    parityLabel: "Release parity",
    webShaLabel: "Web bundle",
    apiShaLabel: "Backend API (GET /version)",
    builtAtLabel: "Built at",
    copyBtn: "Copy",
    copiedBtn: "Copied",
    retryBtn: "Recheck API",
    parityMatched: "Matched",
    parityMismatch: "Mismatch",
    parityUnavailable: "API unavailable",
    badgeMismatch: "Mismatch",
    apiUnavailableValue: "Unavailable",
    builtAtNull: "Unbuilt (dev)",
    retryAnnounce: "Rechecked backend version status.",
    copiedAnnounce: "Copied revision to clipboard.",
  },
};

const els = {
  scenarioSelect: document.getElementById("scenario-select"),
  protoReset: document.getElementById("proto-reset"),
  localeSelect: document.getElementById("locale-select"),
  themeSelect: document.getElementById("theme-select"),
  scenarioAc: document.getElementById("scenario-ac"),
  scenarioDesc: document.getElementById("scenario-desc"),
  agentCard: document.getElementById("agent-mode-card"),
  agentChip: document.getElementById("agent-mode-chip"),
  agentDesc: document.getElementById("agent-mode-desc"),
  revisionTrigger: document.getElementById("revision-trigger"),
  revisionShort: document.getElementById("revision-short"),
  revisionBadge: document.getElementById("revision-badge"),
  revisionPopover: document.getElementById("revision-popover"),
  revisionClose: document.getElementById("revision-close"),
  parityChip: document.getElementById("parity-chip"),
  webShaFull: document.getElementById("web-sha-full"),
  apiShaFull: document.getElementById("api-sha-full"),
  builtAtValue: document.getElementById("built-at-value"),
  copyWebBtn: document.getElementById("copy-web-sha"),
  copyApiBtn: document.getElementById("copy-api-sha"),
  retryBtn: document.getElementById("retry-version"),
  liveStatus: document.getElementById("live-status"),
};

let scenarios = [];
let state = {
  locale: "vi",
  theme: "system",
  scenarioId: "matched-public",
  popoverOpen: false,
  recheckCount: 0,
};

function t(key) {
  return MESSAGES[state.locale][key] ?? key;
}

function getScenario() {
  return scenarios.find((s) => s.id === state.scenarioId) ?? scenarios[0];
}

function setPopoverOpen(open, restoreFocus = false) {
  state.popoverOpen = open;
  els.revisionTrigger.setAttribute("aria-expanded", String(open));
  els.revisionPopover.hidden = !open;
  if (open) {
    els.revisionClose.focus();
  } else if (restoreFocus) {
    els.revisionTrigger.focus();
  }
}

function renderI18n() {
  document.documentElement.lang = state.locale;
  for (const node of document.querySelectorAll("[data-i18n]")) {
    const key = node.getAttribute("data-i18n");
    if (key) node.textContent = t(key);
  }
  els.revisionClose.setAttribute(
    "aria-label",
    state.locale === "vi" ? "Đóng" : "Close",
  );
  for (const opt of els.scenarioSelect.options) {
    const s = scenarios.find((item) => item.id === opt.value);
    if (s) opt.textContent = s.label[state.locale];
  }
}

function renderScenario() {
  const s = getScenario();
  if (!s) return;

  els.scenarioAc.textContent = s.acceptance.join(", ");
  els.scenarioDesc.textContent = s.description[state.locale];

  els.agentChip.textContent = s.agentModeEnabled
    ? t("agentModeOn")
    : t("agentModeOff");
  els.agentChip.className = `chip ${s.agentModeEnabled ? "chip--ok" : "chip--warn"}`;
  els.agentDesc.textContent = s.agentModeEnabled
    ? t("agentModeDescOn")
    : t("agentModeDescOff");
  els.agentCard.style.opacity = s.agentModeEnabled ? "1" : "0.78";

  const web = s.webBuild;
  const api = s.apiVersion;
  els.revisionShort.textContent = web.shortRevision;
  els.webShaFull.textContent = web.revision;

  if (api.status !== 200 || !api.payload) {
    els.revisionBadge.hidden = true;
    els.parityChip.textContent = t("parityUnavailable");
    els.parityChip.className = "chip chip--warn";
    els.apiShaFull.textContent = t("apiUnavailableValue");
    els.copyApiBtn.disabled = true;
    els.builtAtValue.textContent = web.builtAt ?? t("builtAtNull");
    return;
  }

  els.copyApiBtn.disabled = false;
  els.apiShaFull.textContent = api.payload.revision;
  els.builtAtValue.textContent = api.payload.builtAt ?? t("builtAtNull");

  const matched = web.revision === api.payload.revision;
  if (matched) {
    els.revisionBadge.hidden = true;
    els.parityChip.textContent = t("parityMatched");
    els.parityChip.className = "chip chip--ok";
  } else {
    els.revisionBadge.hidden = false;
    els.revisionBadge.textContent = t("badgeMismatch");
    els.revisionBadge.className = "chip chip--sm chip--err";
    els.parityChip.textContent = t("parityMismatch");
    els.parityChip.className = "chip chip--err";
  }
}

async function copyText(text, btn) {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text);
    }
  } catch {
    // Clipboard unavailable in restricted contexts; feedback still confirms action in prototype.
  }
  const orig = t("copyBtn");
  btn.textContent = t("copiedBtn");
  els.liveStatus.textContent = t("copiedAnnounce");
  window.setTimeout(() => {
    btn.textContent = orig;
  }, 1500);
}

function bindEvents() {
  els.scenarioSelect.addEventListener("change", () => {
    state.scenarioId = els.scenarioSelect.value;
    setPopoverOpen(false);
    renderScenario();
  });

  els.protoReset.addEventListener("click", () => {
    setPopoverOpen(false);
    renderScenario();
  });

  els.localeSelect.addEventListener("change", () => {
    state.locale = els.localeSelect.value;
    renderI18n();
    renderScenario();
  });

  els.themeSelect.addEventListener("change", () => {
    state.theme = els.themeSelect.value;
    document.documentElement.dataset.theme = state.theme;
  });

  els.revisionTrigger.addEventListener("click", () => {
    setPopoverOpen(!state.popoverOpen);
  });

  els.revisionClose.addEventListener("click", () => {
    setPopoverOpen(false, true);
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && state.popoverOpen) {
      setPopoverOpen(false, true);
    }
  });

  document.addEventListener("click", (event) => {
    if (!state.popoverOpen) return;
    if (
      !els.revisionPopover.contains(event.target) &&
      !els.revisionTrigger.contains(event.target)
    ) {
      setPopoverOpen(false);
    }
  });

  els.copyWebBtn.addEventListener("click", () => {
    copyText(getScenario().webBuild.revision, els.copyWebBtn);
  });

  els.copyApiBtn.addEventListener("click", () => {
    const payload = getScenario().apiVersion.payload;
    if (payload) copyText(payload.revision, els.copyApiBtn);
  });

  els.retryBtn.addEventListener("click", () => {
    state.recheckCount += 1;
    renderScenario();
    els.liveStatus.textContent = `${t("retryAnnounce")} (#${state.recheckCount})`;
  });
}

async function init() {
  const res = await fetch("./data/scenarios.json");
  const data = await res.json();
  scenarios = data.scenarios;

  for (const s of scenarios) {
    const opt = document.createElement("option");
    opt.value = s.id;
    opt.textContent = s.label[state.locale];
    els.scenarioSelect.appendChild(opt);
  }
  els.scenarioSelect.value = state.scenarioId;

  bindEvents();
  renderI18n();
  renderScenario();
}

init();
