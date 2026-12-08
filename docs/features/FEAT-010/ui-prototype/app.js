import { INITIAL_ACCOUNTS, ADMIN_ACTOR } from "./data/fixtures.js";

const WORDMARK_SVG = `
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 155 32" aria-hidden="true">
  <rect width="32" height="32" rx="8" fill="#075c53"/>
  <path d="M7 9h18M16 9v17" fill="none" stroke="#fff" stroke-width="3" stroke-linecap="round"/>
  <circle cx="7" cy="9" r="3" fill="#fff"/>
  <circle cx="16" cy="26" r="3" fill="#fff"/>
  <text x="40" y="24" fill="currentColor" font-family="system-ui,sans-serif" font-size="23" font-weight="750">TripMind</text>
</svg>`;

const CHEVRON_DOWN_SVG = `<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg>`;

const COPY = {
  vi: {
    skip: "Bỏ qua đến nội dung chính",
    navInvitations: "Lời mời doanh nghiệp",
    navAccounts: "Quản lý tài khoản",
    langLabel: "Ngôn ngữ",
    themeLabel: "Giao diện",
    themes: { system: "Hệ thống", light: "Sáng", dark: "Tối" },
    titleList: "Quản lý tài khoản",
    subtitleList: "Tìm kiếm, lọc và quản lý trạng thái truy cập tài khoản thành viên và doanh nghiệp.",
    searchLabel: "Tìm theo tên hoặc email",
    searchPlaceholder: "Nhập tên hoặc email chính xác...",
    roleLabel: "Vai trò",
    statusLabel: "Trạng thái",
    all: "Tất cả",
    member: "Thành viên",
    business: "Doanh nghiệp",
    active: "Đang hoạt động",
    pending_activation: "Chờ kích hoạt",
    suspended: "Đã tạm ngưng",
    clearFilters: "Xóa bộ lọc",
    colAccount: "Tài khoản",
    colRole: "Vai trò",
    colStatus: "Trạng thái",
    colCreated: "Ngày tạo",
    colActions: "Thao tác",
    inspect: "Xem chi tiết",
    showMore: "Xem thêm",
    backToList: "← Quay lại danh sách",
    emptyTitle: "Không tìm thấy tài khoản phù hợp",
    emptyDesc: "Thử thay đổi từ khóa tìm kiếm hoặc xóa bộ lọc hiện tại.",
    detailTitle: "Chi tiết tài khoản",
    metadataTitle: "Thông tin hành chính",
    historyTitle: "Lịch sử tạm ngưng & khôi phục",
    noHistory: "Chưa có thao tác tạm ngưng hoặc khôi phục nào.",
    email: "Email",
    role: "Vai trò",
    status: "Trạng thái",
    createdAt: "Ngày tạo",
    activatedAt: "Ngày kích hoạt",
    notActivated: "Chưa kích hoạt",
    signInMethods: "Phương thức đăng nhập",
    localPassword: "Mật khẩu cục bộ",
    activeSessions: "Phiên đang hoạt động",
    suspendShort: "Tạm ngưng",
    reactivateShort: "Khôi phục",
    suspendBtn: "Tạm ngưng tài khoản",
    reactivateBtn: "Khôi phục tài khoản",
    manageInvitationLink: "Mở Lời mời doanh nghiệp",
    suspendModalTitle: "Xác nhận tạm ngưng tài khoản",
    suspendModalDesc: "Tạm ngưng sẽ chặn đăng nhập mới, thu hồi toàn bộ phiên hiện tại và gửi email thông báo kèm lý do.",
    reactivateModalTitle: "Xác nhận khôi phục tài khoản",
    reactivateModalDesc: "Khôi phục sẽ trả tài khoản về trạng thái trước đó và gửi email thông báo.",
    reasonRequired: "Lý do tạm ngưng",
    reasonOptional: "Lý do khôi phục (tùy chọn)",
    reasonHint: "Tối đa 500 ký tự.",
    reasonErrorRequired: "Vui lòng nhập lý do tạm ngưng (1–500 ký tự).",
    cancel: "Hủy",
    confirmSuspend: "Xác nhận tạm ngưng",
    confirmReactivate: "Xác nhận khôi phục",
    deliverySent: "Email đã gửi",
    deliveryFailed: "Gửi email thất bại",
    conflictError: "Xung đột trạng thái (409): Tài khoản đã được cập nhật bởi quản trị viên khác.",
    suspendSuccess: "Đã tạm ngưng tài khoản và thu hồi toàn bộ phiên.",
    reactivateSuccess: "Đã khôi phục trạng thái tài khoản.",
    emailFailWarning: "Trạng thái đã được lưu, nhưng gửi email thông báo thất bại",
    unauthTitle: "Cần đăng nhập quản trị viên",
    unauthDesc: "Vui lòng đăng nhập bằng tài khoản quản trị viên để truy cập Quản lý tài khoản.",
    forbiddenTitle: "Không có quyền truy cập (403)",
    forbiddenDesc: "Chỉ quản trị viên đang hoạt động mới có quyền xem và quản lý tài khoản.",
    notFoundTitle: "Không tìm thấy tài khoản (404)",
    notFoundDesc: "Không có tài khoản thành viên hoặc doanh nghiệp nào khớp với mã định danh này.",
    protoBtn: "Điều khiển Prototype",
    footer: "TripMind · Prototype FEAT-010 (Account Administration)",
  },
  en: {
    skip: "Skip to main content",
    navInvitations: "Business invitations",
    navAccounts: "Account administration",
    langLabel: "Language",
    themeLabel: "Theme",
    themes: { system: "System", light: "Light", dark: "Dark" },
    titleList: "Account Administration",
    subtitleList: "Search, filter, inspect, suspend, and reactivate member and business accounts.",
    searchLabel: "Search by name or email",
    searchPlaceholder: "Enter name or exact email...",
    roleLabel: "Role",
    statusLabel: "Status",
    all: "All",
    member: "Member",
    business: "Business",
    active: "Active",
    pending_activation: "Pending activation",
    suspended: "Suspended",
    clearFilters: "Clear filters",
    colAccount: "Account",
    colRole: "Role",
    colStatus: "Status",
    colCreated: "Created",
    colActions: "Actions",
    inspect: "Inspect",
    showMore: "Show more",
    backToList: "← Back to accounts",
    emptyTitle: "No matching accounts found",
    emptyDesc: "Try adjusting your search keyword or clearing active filters.",
    detailTitle: "Account Details",
    metadataTitle: "Administrative Metadata",
    historyTitle: "Suspension & Reactivation History",
    noHistory: "No suspension or reactivation actions recorded yet.",
    email: "Email",
    role: "Role",
    status: "Status",
    createdAt: "Created at",
    activatedAt: "Activated at",
    notActivated: "Not activated",
    signInMethods: "Sign-in methods",
    localPassword: "Local password",
    activeSessions: "Active sessions",
    suspendShort: "Suspend",
    reactivateShort: "Reactivate",
    suspendBtn: "Suspend account",
    reactivateBtn: "Reactivate account",
    manageInvitationLink: "Open Business invitations",
    suspendModalTitle: "Confirm account suspension",
    suspendModalDesc: "Suspending blocks new sign-ins, revokes all active sessions, and sends a notification email with the reason.",
    reactivateModalTitle: "Confirm account reactivation",
    reactivateModalDesc: "Reactivating restores prior access eligibility and sends a notification email.",
    reasonRequired: "Suspension reason",
    reasonOptional: "Reactivation reason (optional)",
    reasonHint: "Up to 500 characters.",
    reasonErrorRequired: "Please enter a suspension reason (1–500 characters).",
    cancel: "Cancel",
    confirmSuspend: "Confirm suspend",
    confirmReactivate: "Confirm reactivate",
    deliverySent: "Email sent",
    deliveryFailed: "Email delivery failed",
    conflictError: "Status conflict (409): This account was already updated by another administrator.",
    suspendSuccess: "Account suspended and all active sessions revoked.",
    reactivateSuccess: "Account status restored.",
    emailFailWarning: "Account status updated, but notification email delivery failed",
    unauthTitle: "Administrator sign-in required",
    unauthDesc: "Sign in with an active administrator account to access Account Administration.",
    forbiddenTitle: "Access denied (403)",
    forbiddenDesc: "Only active administrators can view and manage accounts.",
    notFoundTitle: "Managed account not found (404)",
    notFoundDesc: "No manageable member or business account matches this identifier.",
    protoBtn: "Prototype Controls",
    footer: "TripMind · FEAT-010 Prototype (Account Administration)",
  },
};

let state = {
  locale: "vi",
  theme: "system",
  viewer: "admin", // admin | member | signed_out
  emailFail: false,
  conflictMode: false,
  protoOpen: false,
  openMenu: null, // lang | theme | role | status | null
  route: "/admin/accounts",
  q: "",
  role: "",
  status: "",
  pageLimit: 5,
  banner: null,
  accounts: structuredClone(INITIAL_ACCOUNTS),
  modal: null, // { action, accountId, reason, error }
};

let lastTrigger = null;
const root = document.getElementById("app-root");

const t = (k) => COPY[state.locale][k] ?? k;

function statusChip(status) {
  const cls =
    status === "active"
      ? "chip-success"
      : status === "pending_activation"
        ? "chip-pending"
        : "chip-error";
  return `<span class="chip ${cls}">${t(status)}</span>`;
}

function formatDate(iso) {
  if (!iso) return t("notActivated");
  const d = new Date(iso);
  const pad = (n) => String(n).padStart(2, "0");
  const datePart =
    state.locale === "vi"
      ? `${pad(d.getDate())}/${pad(d.getMonth() + 1)}/${d.getFullYear()}`
      : `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
  return `${datePart} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

function renderCustomSelect(id, label, value, options) {
  const selected = options.find((o) => o.value === value) || options[0];
  const isOpen = state.openMenu === id;
  return `
    <div class="field-group">
      <span class="field-label" id="${id}-label">${label}</span>
      <div class="select-field-wrap">
        <button type="button" class="styled-select-trigger" id="${id}-trigger" aria-labelledby="${id}-label ${id}-trigger" aria-expanded="${isOpen}">
          <span>${selected.label}</span>
          ${CHEVRON_DOWN_SVG}
        </button>
        ${
          isOpen
            ? `<div class="styled-select-menu" role="listbox" aria-labelledby="${id}-label">
                ${options
                  .map(
                    (o) =>
                      `<button type="button" class="styled-select-option" role="option" data-select="${id}" data-value="${o.value}" aria-selected="${o.value === value}">${o.label}</button>`
                  )
                  .join("")}
              </div>`
            : ""
        }
      </div>
    </div>`;
}

function renderHeader() {
  const langLabel = state.locale === "vi" ? "Tiếng Việt" : "English";
  const themeLabel = t("themes")[state.theme];
  return `
    <a class="skip" href="#main-content">${t("skip")}</a>
    <header class="app-shell-header">
      <div class="app-shell-bar">
        <div class="brand-nav-group">
          <a href="#/admin/accounts" class="brand-link" aria-label="TripMind">
            <span class="brand-mark-wrap">${WORDMARK_SVG}</span>
          </a>
          <nav class="main-nav" aria-label="Primary">
            ${
              state.viewer === "admin"
                ? `<a class="nav-link" href="#/admin/business-invitations">${t("navInvitations")}</a>
                   <a class="nav-link" href="#/admin/accounts" ${state.route.startsWith("/admin/accounts") ? 'aria-current="page"' : ""}>${t("navAccounts")}</a>`
                : ""
            }
          </nav>
        </div>
        <nav class="pref-nav" aria-label="Preferences">
          <div class="pref-select-wrap">
            <button type="button" class="pref-trigger" id="btn-lang-menu" aria-expanded="${state.openMenu === "lang"}">
              <span>🌐</span><span class="pref-value-text">${langLabel}</span>
            </button>
            ${
              state.openMenu === "lang"
                ? `<div class="popover-menu" role="menu">
                    <button type="button" class="popover-item" data-lang="vi" aria-selected="${state.locale === "vi"}">Tiếng Việt</button>
                    <button type="button" class="popover-item" data-lang="en" aria-selected="${state.locale === "en"}">English</button>
                  </div>`
                : ""
            }
          </div>
          <div class="pref-select-wrap">
            <button type="button" class="pref-trigger" id="btn-theme-menu" aria-expanded="${state.openMenu === "theme"}">
              <span>◐</span><span class="pref-value-text">${themeLabel}</span>
            </button>
            ${
              state.openMenu === "theme"
                ? `<div class="popover-menu" role="menu">
                    ${["system", "light", "dark"]
                      .map(
                        (th) =>
                          `<button type="button" class="popover-item" data-theme-val="${th}" aria-selected="${state.theme === th}">${t("themes")[th]}</button>`
                      )
                      .join("")}
                  </div>`
                : ""
            }
          </div>
          ${
            state.viewer !== "signed_out"
              ? `<span class="avatar-trigger" title="${state.viewer === "admin" ? "Admin Minh" : "Linh Tran"}">${state.viewer === "admin" ? "AM" : "LT"}</span>`
              : ""
          }
        </nav>
      </div>
    </header>`;
}

function renderListPage() {
  const q = state.q.trim().toLowerCase();
  const filtered = state.accounts.filter((acc) => {
    if (state.role && acc.role !== state.role) return false;
    if (state.status && acc.status !== state.status) return false;
    if (q && !acc.displayName.toLowerCase().includes(q) && !acc.email.toLowerCase().includes(q)) {
      return false;
    }
    return true;
  });
  const visible = filtered.slice(0, state.pageLimit);
  const hasMore = filtered.length > visible.length;

  const roleSelect = renderCustomSelect("role", t("roleLabel"), state.role, [
    { value: "", label: t("all") },
    { value: "member", label: t("member") },
    { value: "business", label: t("business") },
  ]);
  const statusSelect = renderCustomSelect("status", t("statusLabel"), state.status, [
    { value: "", label: t("all") },
    { value: "active", label: t("active") },
    { value: "pending_activation", label: t("pending_activation") },
    { value: "suspended", label: t("suspended") },
  ]);

  const body =
    filtered.length === 0
      ? `<section class="surface-panel"><h2>${t("emptyTitle")}</h2><p class="page-subtitle">${t("emptyDesc")}</p><div style="margin-top:1rem;"><button type="button" class="btn-secondary" id="btn-clear-empty">${t("clearFilters")}</button></div></section>`
      : `
        <div class="table-scroll-region" role="region" aria-label="${t("titleList")}" tabindex="0">
          <table class="accounts-table">
            <thead>
              <tr>
                <th>${t("colAccount")}</th>
                <th>${t("colRole")}</th>
                <th>${t("colStatus")}</th>
                <th>${t("colCreated")}</th>
                <th>${t("colActions")}</th>
              </tr>
            </thead>
            <tbody>
              ${visible
                .map(
                  (acc) => `
                <tr>
                  <td>
                    <div class="acc-name">${acc.displayName}</div>
                    <div class="acc-email">${acc.email}</div>
                  </td>
                  <td><span class="chip chip-role">${t(acc.role)}</span></td>
                  <td>${statusChip(acc.status)}</td>
                  <td>${formatDate(acc.createdAt)}</td>
                  <td>
                    <div class="action-cluster">
                      <a class="btn-secondary" href="#/admin/accounts/${acc.accountId}">${t("inspect")}</a>
                      ${
                        acc.status === "suspended"
                          ? `<button type="button" class="btn-primary" data-row-reactivate="${acc.accountId}">${t("reactivateShort")}</button>`
                          : `<button type="button" class="btn-primary" data-row-suspend="${acc.accountId}">${t("suspendShort")}</button>`
                      }
                    </div>
                  </td>
                </tr>`
                )
                .join("")}
            </tbody>
          </table>
        </div>
        <div class="accounts-cards">
          ${visible
            .map(
              (acc) => `
            <article class="surface-panel">
              <div style="display:flex;justify-content:space-between;gap:0.5rem;align-items:start;">
                <div>
                  <div class="acc-name">${acc.displayName}</div>
                  <div class="acc-email">${acc.email}</div>
                </div>
                ${statusChip(acc.status)}
              </div>
              <div class="meta-line"><span class="chip chip-role">${t(acc.role)}</span> · ${formatDate(acc.createdAt)}</div>
              <div class="action-cluster" style="margin-top:0.85rem;">
                <a class="btn-secondary" href="#/admin/accounts/${acc.accountId}">${t("inspect")}</a>
                ${
                  acc.status === "suspended"
                    ? `<button type="button" class="btn-primary" data-row-reactivate="${acc.accountId}">${t("reactivateShort")}</button>`
                    : `<button type="button" class="btn-primary" data-row-suspend="${acc.accountId}">${t("suspendShort")}</button>`
                }
              </div>
            </article>`
            )
            .join("")}
        </div>
        ${
          hasMore
            ? `<div class="pagination-footer"><button type="button" class="btn-secondary" id="btn-show-more">${t("showMore")}</button></div>`
            : ""
        }`;

  return `
    <div class="page-header-row">
      <div>
        <h1 class="page-title" id="page-heading" tabindex="-1">${t("titleList")}</h1>
        <p class="page-subtitle">${t("subtitleList")}</p>
      </div>
    </div>
    ${state.banner ? `<div class="alert-banner ${state.banner.type === "error" ? "alert-error" : "alert-success"}" role="alert">${state.banner.text}</div>` : ""}
    <section class="filter-bar" aria-label="Filters">
      <div class="field-group">
        <label class="field-label" for="search-q">${t("searchLabel")}</label>
        <input id="search-q" type="search" value="${state.q}" placeholder="${t("searchPlaceholder")}" />
      </div>
      ${roleSelect}
      ${statusSelect}
      <button type="button" class="btn-primary" id="btn-clear">${t("clearFilters")}</button>
    </section>
    ${body}`;
}

function renderDetailPage(accountId) {
  const acc = state.accounts.find((a) => a.accountId === accountId);
  if (!acc) {
    return `<section class="surface-panel auth-card-shell"><h1 id="page-heading" tabindex="-1">${t("notFoundTitle")}</h1><p class="page-subtitle">${t("notFoundDesc")}</p><div style="margin-top:1rem;"><a class="btn-secondary" href="#/admin/accounts">${t("backToList")}</a></div></section>`;
  }
  const methods =
    [acc.signInMethods.hasLocalPassword ? t("localPassword") : null, ...acc.signInMethods.linkedProviders]
      .filter(Boolean)
      .join(", ") || "—";

  const actionBtn =
    acc.status === "suspended"
      ? `<button type="button" class="btn-primary" id="btn-open-reactivate">${t("reactivateBtn")}</button>`
      : `<button type="button" class="btn-danger" id="btn-open-suspend">${t("suspendBtn")}</button>`;

  return `
    <div class="page-header-row">
      <div>
        <a class="btn-back-link" href="#/admin/accounts">${t("backToList")}</a>
        <h1 class="page-title" id="page-heading" tabindex="-1" style="margin-top:0.75rem;">${acc.displayName}</h1>
      </div>
      <div>${actionBtn}</div>
    </div>
    ${state.banner ? `<div class="alert-banner ${state.banner.type === "error" ? "alert-error" : "alert-success"}" role="alert">${state.banner.text}</div>` : ""}
    <div class="detail-grid">
      <section class="surface-panel">
        <h2 style="margin:0;">${t("metadataTitle")}</h2>
        <dl class="kv-list">
          <div class="kv-row"><dt>${t("email")}</dt><dd>${acc.email}</dd></div>
          <div class="kv-row"><dt>${t("role")}</dt><dd>${t(acc.role)}</dd></div>
          <div class="kv-row"><dt>${t("status")}</dt><dd>${statusChip(acc.status)}</dd></div>
          <div class="kv-row"><dt>${t("createdAt")}</dt><dd>${formatDate(acc.createdAt)}</dd></div>
          <div class="kv-row"><dt>${t("activatedAt")}</dt><dd>${formatDate(acc.activatedAt)}</dd></div>
          <div class="kv-row"><dt>${t("signInMethods")}</dt><dd>${methods}</dd></div>
          <div class="kv-row"><dt>${t("activeSessions")}</dt><dd>${acc.activeSessionCount}</dd></div>
        </dl>
        ${
          acc.role === "business" && acc.status === "pending_activation"
            ? `<div style="margin-top:1rem;"><a class="btn-primary" style="width:100%;" href="#/admin/business-invitations">${t("manageInvitationLink")}</a></div>`
            : ""
        }
      </section>
      <section class="surface-panel">
        <h2 style="margin:0;">${t("historyTitle")}</h2>
        ${
          acc.statusHistory.length === 0
            ? `<p class="page-subtitle">${t("noHistory")}</p>`
            : `<div class="history-list">${acc.statusHistory
                .map(
                  (h) => `
              <article class="history-item">
                <div style="display:flex;justify-content:space-between;gap:0.5rem;flex-wrap:wrap;">
                  <strong>${h.action === "suspend" ? t("suspendBtn") : t("reactivateBtn")}</strong>
                  <span class="chip ${h.deliveryState === "failed" ? "chip-error" : "chip-success"}">
                    ${h.deliveryState === "failed" ? `${t("deliveryFailed")} (${h.deliveryErrorCode})` : t("deliverySent")}
                  </span>
                </div>
                <p style="margin:0.4rem 0;">${h.reason || "—"}</p>
                <div class="meta-line">${h.actedBy.displayName} · ${formatDate(h.actedAt)}</div>
              </article>`
                )
                .join("")}</div>`
        }
      </section>
    </div>`;
}

function renderModal() {
  if (!state.modal) return "";
  const isSuspend = state.modal.action === "suspend";
  return `
    <div class="modal-backdrop" id="modal-backdrop">
      <div class="modal-dialog" role="dialog" aria-modal="true" aria-labelledby="modal-title" aria-describedby="modal-desc">
        <div class="modal-header">
          <h2 id="modal-title">${isSuspend ? t("suspendModalTitle") : t("reactivateModalTitle")}</h2>
          <button type="button" class="modal-close-btn" id="btn-modal-close" aria-label="${t("cancel")}">✕</button>
        </div>
        <p id="modal-desc" class="page-subtitle" style="margin-bottom:1rem;">${isSuspend ? t("suspendModalDesc") : t("reactivateModalDesc")}</p>
        <form id="modal-form" novalidate>
          <div class="field-group">
            <label class="field-label" for="modal-reason">
              ${isSuspend ? t("reasonRequired") : t("reasonOptional")}
              ${isSuspend ? '<span class="required-mark" aria-hidden="true">*</span>' : ""}
            </label>
            <textarea id="modal-reason" class="field-textarea ${state.modal.error ? "input-error" : ""}" maxlength="500" aria-invalid="${Boolean(state.modal.error)}" aria-describedby="modal-reason-hint ${state.modal.error ? "modal-reason-err" : ""}">${state.modal.reason}</textarea>
            <p id="modal-reason-hint" class="field-hint">${t("reasonHint")}</p>
            ${state.modal.error ? `<p id="modal-reason-err" class="field-error">${state.modal.error}</p>` : ""}
          </div>
          <div class="modal-actions">
            <button type="button" class="btn-secondary" id="btn-modal-cancel">${t("cancel")}</button>
            <button type="submit" class="${isSuspend ? "btn-danger" : "btn-primary"}">${isSuspend ? t("confirmSuspend") : t("confirmReactivate")}</button>
          </div>
        </form>
      </div>
    </div>`;
}

function renderProtoDock() {
  return `
    <div class="proto-dock">
      <button type="button" class="btn-secondary" id="btn-proto-toggle">${t("protoBtn")} ${state.protoOpen ? "▾" : "▴"}</button>
      ${
        state.protoOpen
          ? `<div class="proto-panel">
              <strong>Viewer</strong>
              <div class="proto-grid">
                <button type="button" class="btn-secondary" data-viewer="admin">Admin Minh</button>
                <button type="button" class="btn-secondary" data-viewer="member">Linh (member)</button>
                <button type="button" class="btn-secondary" data-viewer="signed_out">Signed out</button>
              </div>
              <label><input type="checkbox" id="chk-email-fail" ${state.emailFail ? "checked" : ""} /> Simulate email delivery failure</label>
              <label><input type="checkbox" id="chk-conflict" ${state.conflictMode ? "checked" : ""} /> Simulate 409 stale conflict</label>
              <div class="proto-grid">
                <a class="btn-secondary" href="#/admin/accounts/00000000-0000-0000-0000-000000000000">404 Target</a>
                <button type="button" class="btn-secondary" id="btn-proto-reset">Reset prototype</button>
              </div>
            </div>`
          : ""
      }
    </div>`;
}

function render() {
  document.documentElement.lang = state.locale;
  document.documentElement.dataset.theme = state.theme;
  document.title = `${t("titleList")} · TripMind`;

  let mainContent = "";
  if (state.viewer === "signed_out") {
    mainContent = `<section class="surface-panel auth-card-shell"><h1 id="page-heading" tabindex="-1">${t("unauthTitle")}</h1><p class="page-subtitle">${t("unauthDesc")}</p></section>`;
  } else if (state.viewer !== "admin") {
    mainContent = `<section class="surface-panel auth-card-shell"><h1 id="page-heading" tabindex="-1">${t("forbiddenTitle")}</h1><p class="page-subtitle">${t("forbiddenDesc")}</p></section>`;
  } else if (state.route === "/admin/business-invitations") {
    mainContent = `<section class="surface-panel auth-card-shell"><h1 id="page-heading" tabindex="-1">${t("navInvitations")}</h1><p class="page-subtitle">FEAT-009 workspace (/admin/business-invitations).</p><div style="margin-top:1rem;"><a class="btn-secondary" href="#/admin/accounts">${t("backToList")}</a></div></section>`;
  } else {
    const match = state.route.match(/^\/admin\/accounts\/([^/]+)$/);
    mainContent = match ? renderDetailPage(match[1]) : renderListPage();
  }

  root.innerHTML = `
    ${renderHeader()}
    <main id="main-content" class="page-main" tabindex="-1">${mainContent}</main>
    <footer class="app-footer"><div class="app-footer-inner"><span>${t("footer")}</span></div></footer>
    ${renderModal()}
    ${renderProtoDock()}
  `;

  bindEvents();
  if (state.modal) {
    document.getElementById("modal-reason")?.focus();
  }
}

function bindEvents() {
  document.getElementById("btn-lang-menu")?.addEventListener("click", (e) => {
    e.stopPropagation();
    state.openMenu = state.openMenu === "lang" ? null : "lang";
    render();
  });
  document.getElementById("btn-theme-menu")?.addEventListener("click", (e) => {
    e.stopPropagation();
    state.openMenu = state.openMenu === "theme" ? null : "theme";
    render();
  });
  document.querySelectorAll("[data-lang]").forEach((el) =>
    el.addEventListener("click", () => {
      state.locale = el.dataset.lang;
      state.openMenu = null;
      render();
    })
  );
  document.querySelectorAll("[data-theme-val]").forEach((el) =>
    el.addEventListener("click", () => {
      state.theme = el.dataset.themeVal;
      state.openMenu = null;
      render();
    })
  );
  ["role", "status"].forEach((id) => {
    document.getElementById(`${id}-trigger`)?.addEventListener("click", (e) => {
      e.stopPropagation();
      state.openMenu = state.openMenu === id ? null : id;
      render();
    });
  });
  document.querySelectorAll("[data-select]").forEach((el) =>
    el.addEventListener("click", () => {
      state[el.dataset.select] = el.dataset.value;
      state.openMenu = null;
      render();
    })
  );
  const searchInput = document.getElementById("search-q");
  if (searchInput) {
    searchInput.addEventListener("input", (e) => {
      state.q = e.target.value;
      const pos = e.target.selectionStart;
      render();
      const next = document.getElementById("search-q");
      next?.focus();
      next?.setSelectionRange(pos, pos);
    });
  }
  const clearFn = () => {
    state.q = "";
    state.role = "";
    state.status = "";
    state.pageLimit = 3;
    render();
  };
  document.getElementById("btn-clear")?.addEventListener("click", clearFn);
  document.getElementById("btn-clear-empty")?.addEventListener("click", clearFn);
  document.getElementById("btn-show-more")?.addEventListener("click", () => {
    state.pageLimit += 3;
    render();
  });
  document.querySelectorAll("[data-row-suspend]").forEach((el) =>
    el.addEventListener("click", (e) => {
      lastTrigger = e.currentTarget;
      state.modal = { action: "suspend", accountId: el.dataset.rowSuspend, reason: "", error: "" };
      render();
    })
  );
  document.querySelectorAll("[data-row-reactivate]").forEach((el) =>
    el.addEventListener("click", (e) => {
      lastTrigger = e.currentTarget;
      state.modal = { action: "reactivate", accountId: el.dataset.rowReactivate, reason: "", error: "" };
      render();
    })
  );
  document.getElementById("btn-open-suspend")?.addEventListener("click", (e) => {
    lastTrigger = e.currentTarget;
    const id = state.route.split("/").pop();
    state.modal = { action: "suspend", accountId: id, reason: "", error: "" };
    render();
  });
  document.getElementById("btn-open-reactivate")?.addEventListener("click", (e) => {
    lastTrigger = e.currentTarget;
    const id = state.route.split("/").pop();
    state.modal = { action: "reactivate", accountId: id, reason: "", error: "" };
    render();
  });
  const closeModal = () => {
    state.modal = null;
    render();
    lastTrigger?.focus();
  };
  document.getElementById("btn-modal-close")?.addEventListener("click", closeModal);
  document.getElementById("btn-modal-cancel")?.addEventListener("click", closeModal);
  document.getElementById("modal-form")?.addEventListener("submit", (e) => {
    e.preventDefault();
    const reason = (document.getElementById("modal-reason")?.value || "").trim();
    if (state.modal.action === "suspend" && (!reason || reason.length > 500)) {
      state.modal.reason = document.getElementById("modal-reason")?.value || "";
      state.modal.error = t("reasonErrorRequired");
      render();
      return;
    }
    if (state.conflictMode) {
      state.banner = { type: "error", text: t("conflictError") };
      state.modal = null;
      render();
      return;
    }
    const acc = state.accounts.find((a) => a.accountId === state.modal.accountId);
    if (state.modal.action === "suspend") {
      acc.status = "suspended";
      acc.activeSessionCount = 0;
      state.banner = state.emailFail
        ? { type: "error", text: `${t("emailFailWarning")} (provider_unavailable).` }
        : { type: "success", text: t("suspendSuccess") };
    } else {
      acc.status = acc.activatedAt ? "active" : "pending_activation";
      state.banner = state.emailFail
        ? { type: "error", text: `${t("emailFailWarning")} (provider_unavailable).` }
        : { type: "success", text: t("reactivateSuccess") };
    }
    acc.statusHistory.unshift({
      id: crypto.randomUUID(),
      action: state.modal.action,
      reason: reason || null,
      actedBy: ADMIN_ACTOR,
      actedAt: new Date().toISOString(),
      deliveryState: state.emailFail ? "failed" : "sent",
      deliveryErrorCode: state.emailFail ? "provider_unavailable" : null,
    });
    state.modal = null;
    render();
    lastTrigger?.focus();
  });
  document.getElementById("btn-proto-toggle")?.addEventListener("click", () => {
    state.protoOpen = !state.protoOpen;
    render();
  });
  document.querySelectorAll("[data-viewer]").forEach((el) =>
    el.addEventListener("click", () => {
      state.viewer = el.dataset.viewer;
      render();
    })
  );
  document.getElementById("chk-email-fail")?.addEventListener("change", (e) => {
    state.emailFail = e.target.checked;
  });
  document.getElementById("chk-conflict")?.addEventListener("change", (e) => {
    state.conflictMode = e.target.checked;
  });
  document.getElementById("btn-proto-reset")?.addEventListener("click", () => {
    state.accounts = structuredClone(INITIAL_ACCOUNTS);
    state.viewer = "admin";
    state.emailFail = false;
    state.conflictMode = false;
    state.q = "";
    state.role = "";
    state.status = "";
    state.pageLimit = 3;
    state.banner = null;
    state.modal = null;
    window.location.hash = "#/admin/accounts";
    render();
  });
}

window.addEventListener("click", () => {
  if (state.openMenu) {
    state.openMenu = null;
    render();
  }
});
window.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    if (state.modal) {
      state.modal = null;
      render();
      lastTrigger?.focus();
    } else if (state.openMenu) {
      state.openMenu = null;
      render();
    }
  }
});
window.addEventListener("hashchange", () => {
  state.route = (window.location.hash || "#/admin/accounts").replace(/^#/, "");
  state.banner = null;
  state.openMenu = null;
  render();
  document.getElementById("page-heading")?.focus();
});

render();
