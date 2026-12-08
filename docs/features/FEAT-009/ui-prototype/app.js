import { MESSAGES } from "./data/messages.js";
import {
  activateBusinessAccount,
  advanceClock,
  checkPasswordPolicy,
  createBusinessInvitation,
  getActiveSession,
  getState,
  listBusinessInvitations,
  previewBusinessInvitation,
  reissueBusinessInvitation,
  resetPrototype,
  revokeBusinessInvitation,
  setActor,
  setMailFail,
  setStorageFail,
} from "./data/service.js";

const ui = {
  locale: "vi",
  theme: "system",
  route: "/admin/business-invitations",
  openMenu: null,
  protoOpen: false,

  // Admin state
  filters: { accountStatus: "", invitationStatus: "", deliveryState: "" },
  items: [],
  nextCursor: null,
  listLoading: false,
  listError: null,
  adminBanner: null,
  busyAccountId: null,

  // Create modal
  createOpen: false,
  createForm: { displayName: "", email: "" },
  createErrors: {},
  createGeneralError: null,
  createSubmitting: false,

  // Revoke confirmation modal
  revokeTarget: null,
  revokeSubmitting: false,

  // Activation state
  activationToken: null,
  previewLoading: false,
  previewData: null,
  previewError: null, // "missing" | "expired" | "unusable"
  password: "",
  showPassword: false,
  avatarFile: null,
  avatarDataUrl: null,
  activateErrors: {},
  activateGeneralError: null,
  activateSubmitting: false,

  // Account page notice
  accountNotice: null,
  liveAnnouncement: "",
};

const root = document.getElementById("app-root");

function m() {
  return MESSAGES[ui.locale];
}

function esc(str) {
  return String(str ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function fmtTime(iso) {
  if (!iso) return "";
  return new Intl.DateTimeFormat(ui.locale === "vi" ? "vi-VN" : "en-US", {
    dateStyle: "short",
    timeStyle: "short",
    timeZone: "Asia/Ho_Chi_Minh",
  }).format(new Date(iso));
}

function fmtBytes(bytes) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KiB`;
  return `${(bytes / (1024 * 1024)).toFixed(2)} MiB`;
}

function applyDocumentPrefs() {
  document.documentElement.lang = ui.locale;
  document.documentElement.setAttribute("data-theme", ui.theme);
  let title = m().adminTitle;
  if (ui.route === "/business-invitations/activate") title = m().activateTitle;
  if (ui.route === "/account") title = m().accountPageTitle;
  document.title = `${title} · TripMind`;
}

function announce(text) {
  ui.liveAnnouncement = text;
  const el = document.getElementById("live-polite");
  if (el) el.textContent = text;
}

function focusHeading() {
  requestAnimationFrame(() => {
    const h = document.getElementById("page-heading");
    if (h) h.focus();
  });
}

function loadAdminList({ append = false } = {}) {
  ui.listLoading = true;
  ui.listError = null;
  const res = listBusinessInvitations({
    ...ui.filters,
    limit: 4,
    cursor: append ? ui.nextCursor : null,
  });
  ui.listLoading = false;
  if (!res.ok) {
    ui.listError = res.status;
    ui.items = [];
    ui.nextCursor = null;
    return;
  }
  ui.items = append ? [...ui.items, ...res.body.items] : res.body.items;
  ui.nextCursor = res.body.nextCursor;
}

function openActivationRoute(token, { stripUrl = true } = {}) {
  ui.route = "/business-invitations/activate";
  ui.activationToken = token || null;
  ui.previewData = null;
  ui.previewError = null;
  ui.password = "";
  ui.showPassword = false;
  ui.avatarFile = null;
  ui.avatarDataUrl = null;
  ui.activateErrors = {};
  ui.activateGeneralError = null;
  ui.accountNotice = null;

  if (stripUrl && window.location.search.includes("token=")) {
    const url = new URL(window.location.href);
    url.searchParams.delete("token");
    window.history.replaceState({}, "", url.toString());
  }

  if (!ui.activationToken) {
    ui.previewError = "missing";
  } else {
    const res = previewBusinessInvitation(ui.activationToken);
    if (res.ok) {
      ui.previewData = res.body;
    } else if (
      res.type === "urn:tripmind:problem:business-invitation-expired"
    ) {
      ui.previewError = "expired";
    } else {
      ui.previewError = "unusable";
    }
  }
  render();
  focusHeading();
}

function navigateTo(route) {
  ui.route = route;
  ui.openMenu = null;
  if (route === "/admin/business-invitations") {
    ui.accountNotice = null;
    loadAdminList();
  }
  render();
  focusHeading();
}

function statusChipClass(kind, value) {
  if (kind === "account") {
    if (value === "active") return "chip-success";
    if (value === "suspended") return "chip-error";
    return "chip-pending";
  }
  if (kind === "invitation") {
    if (value === "open") return "chip-pending";
    if (value === "consumed") return "chip-success";
    return "chip-error";
  }
  if (value === "sent") return "chip-success";
  if (value === "failed") return "chip-error";
  return "chip-neutral";
}

function renderBrandMark() {
  return `
    <svg viewBox="0 0 155 32" role="img" aria-hidden="true" width="155" height="32">
      <rect width="32" height="32" rx="8" fill="#075c53" />
      <path d="M7 9h18M16 9v17" fill="none" stroke="#fff" stroke-width="3" stroke-linecap="round" />
      <circle cx="7" cy="9" r="3" fill="#fff" />
      <circle cx="16" cy="26" r="3" fill="#fff" />
      <text x="40" y="24" fill="currentColor" font-family="system-ui, sans-serif" font-size="23" font-weight="750">TripMind</text>
    </svg>
  `;
}

function renderEyeIcon(visible) {
  if (visible) {
    return `<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49"/><path d="M14.084 14.158a3 3 0 0 1-4.242-4.242"/><path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143"/><path d="m2 2 20 20"/></svg>`;
  }
  return `<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0"/><circle cx="12" cy="12" r="3"/></svg>`;
}

function renderCustomSelect({
  id,
  menuKey,
  labelId,
  value,
  options,
  kind,
  attrName,
}) {
  const isOpen = ui.openMenu === menuKey;
  const current = options.find((o) => o.value === value) || options[0];
  return `
    <div class="select-field-wrap">
      <button
        type="button"
        id="${esc(id)}"
        class="styled-select-trigger"
        data-toggle-menu="${esc(menuKey)}"
        aria-expanded="${isOpen}"
        aria-haspopup="listbox"
        aria-labelledby="${esc(labelId)} ${esc(id)}"
      >
        <span>${esc(current.label)}</span>
        <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="m6 9 6 6 6-6"/></svg>
      </button>
      ${
        isOpen
          ? `<div class="styled-select-menu" role="listbox" aria-labelledby="${esc(labelId)}">
              ${options
                .map(
                  (opt) => `
                  <button
                    type="button"
                    class="styled-select-option"
                    role="option"
                    aria-selected="${opt.value === value}"
                    data-select-kind="${esc(kind)}"
                    data-select-key="${esc(attrName)}"
                    data-select-value="${esc(opt.value)}"
                  >
                    <span>${esc(opt.label)}</span>
                    ${opt.value === value ? '<span aria-hidden="true">✓</span>' : ""}
                  </button>`,
                )
                .join("")}
            </div>`
          : ""
      }
    </div>
  `;
}

function renderHeader() {
  const msg = m();
  const session = getActiveSession();
  const langLabel = ui.locale === "vi" ? msg.languageVi : msg.languageEn;
  const themeLabel =
    ui.theme === "system"
      ? msg.themeSystem
      : ui.theme === "light"
        ? msg.themeLight
        : msg.themeDark;

  const initial = session
    ? session.displayName.trim().charAt(0).toUpperCase()
    : "T";

  return `
    <a class="skip-link" href="#main">${esc(msg.skipToContent)}</a>
    <header class="app-shell-header">
      <div class="app-shell-bar">
        <div class="brand-nav-group">
          <a href="#main" class="brand-link" data-nav="${session ? "/account" : "/admin/business-invitations"}" aria-label="${esc(msg.brand)}">
            <span class="brand-mark-wrap">${renderBrandMark()}</span>
          </a>
          <nav class="main-nav" aria-label="${esc(msg.mainNav)}">
            <a href="#discover" class="nav-link" data-nav="/admin/business-invitations">${esc(msg.navDiscover)}</a>
            ${
              session && session.role === "admin"
                ? `<a href="#admin-business-invitations" class="nav-link" data-nav="/admin/business-invitations" ${ui.route === "/admin/business-invitations" ? 'aria-current="page"' : ""}>${esc(msg.navAdminInvitations)}</a>`
                : ""
            }
          </nav>
        </div>

        <nav class="pref-nav" aria-label="${esc(msg.preferencesNav)}">
          <div class="pref-select-wrap">
            <button type="button" class="pref-trigger" data-toggle-menu="lang" aria-expanded="${ui.openMenu === "lang"}" aria-haspopup="listbox" aria-label="${esc(msg.languageLabel)} · ${esc(langLabel)}">
              <span aria-hidden="true">🌐</span>
              <span class="pref-value-text">${esc(langLabel)}</span>
            </button>
            ${
              ui.openMenu === "lang"
                ? `<div class="popover-menu" role="listbox" aria-label="${esc(msg.languageLabel)}">
                    <button type="button" class="popover-item" role="option" aria-selected="${ui.locale === "vi"}" data-set-locale="vi">${esc(msg.languageVi)}</button>
                    <button type="button" class="popover-item" role="option" aria-selected="${ui.locale === "en"}" data-set-locale="en">${esc(msg.languageEn)}</button>
                  </div>`
                : ""
            }
          </div>

          <div class="pref-select-wrap">
            <button type="button" class="pref-trigger" data-toggle-menu="theme" aria-expanded="${ui.openMenu === "theme"}" aria-haspopup="listbox" aria-label="${esc(msg.themeLabel)} · ${esc(themeLabel)}">
              <span aria-hidden="true">◐</span>
              <span class="pref-value-text">${esc(themeLabel)}</span>
            </button>
            ${
              ui.openMenu === "theme"
                ? `<div class="popover-menu" role="listbox" aria-label="${esc(msg.themeLabel)}">
                    <button type="button" class="popover-item" role="option" aria-selected="${ui.theme === "system"}" data-set-theme="system">${esc(msg.themeSystem)}</button>
                    <button type="button" class="popover-item" role="option" aria-selected="${ui.theme === "light"}" data-set-theme="light">${esc(msg.themeLight)}</button>
                    <button type="button" class="popover-item" role="option" aria-selected="${ui.theme === "dark"}" data-set-theme="dark">${esc(msg.themeDark)}</button>
                  </div>`
                : ""
            }
          </div>

          ${
            session
              ? `<div class="pref-select-wrap">
                  <button type="button" class="avatar-trigger" data-toggle-menu="account" aria-expanded="${ui.openMenu === "account"}" aria-haspopup="menu" aria-label="${esc(msg.accountMenu)} · ${esc(session.displayName)}">
                    ${session.avatarUrl ? `<img src="${esc(session.avatarUrl)}" alt="" aria-hidden="true" />` : `<span aria-hidden="true">${esc(initial)}</span>`}
                  </button>
                  ${
                    ui.openMenu === "account"
                      ? `<div class="popover-menu" role="menu">
                          <div style="padding: 0.45rem 0.75rem;">
                            <div class="biz-name">${esc(session.displayName)}</div>
                            <div class="biz-email">${esc(session.email)}</div>
                          </div>
                          <div class="popover-divider"></div>
                          <button type="button" class="popover-item" role="menuitem" data-nav="/account">${esc(msg.accountLink)}</button>
                          <div class="popover-divider"></div>
                          <button type="button" class="popover-item danger" role="menuitem" id="btn-shell-signout">${esc(msg.signOut)}</button>
                        </div>`
                      : ""
                  }
                </div>`
              : ""
          }
        </nav>
      </div>
    </header>
  `;
}

function renderAdminPage() {
  const msg = m();
  const session = getActiveSession();
  const nowMs = getState().nowMs;

  if (!session) {
    return `
      <section class="auth-card-shell surface-panel">
        <h1 id="page-heading" tabindex="-1" class="page-title">${esc(msg.unauthTitle)}</h1>
        <p class="page-subtitle">${esc(msg.unauthBody)}</p>
        <div style="margin-top: 1.25rem;">
          <button type="button" class="btn-primary" id="btn-proto-admin-signin">${esc(msg.goToSignIn)}</button>
        </div>
      </section>
    `;
  }

  if (session.role !== "admin") {
    return `
      <section class="auth-card-shell surface-panel">
        <h1 id="page-heading" tabindex="-1" class="page-title">${esc(msg.forbiddenTitle)}</h1>
        <p class="page-subtitle">${esc(msg.forbiddenBody)}</p>
        <div style="margin-top: 1.25rem;">
          <button type="button" class="btn-secondary" data-nav="/account">${esc(msg.goToAccount)}</button>
        </div>
      </section>
    `;
  }

  const hasFilters =
    ui.filters.accountStatus ||
    ui.filters.invitationStatus ||
    ui.filters.deliveryState;

  return `
    <section aria-labelledby="page-heading">
      <div class="page-header-row">
        <div>
          <h1 id="page-heading" tabindex="-1" class="page-title">${esc(msg.adminTitle)}</h1>
          <p class="page-subtitle">${esc(msg.adminSubtitle)}</p>
        </div>
        <button type="button" class="btn-primary" id="btn-open-create">${esc(msg.inviteButton)}</button>
      </div>

      ${
        ui.adminBanner
          ? `<div role="alert" class="alert-banner ${ui.adminBanner.kind === "error" ? "alert-error" : "alert-success"}">${esc(ui.adminBanner.text)}</div>`
          : ""
      }

      <div class="filter-bar" role="search" aria-label="${esc(msg.adminTitle)}">
        <div class="field-group">
          <span class="field-label" id="lbl-filter-account">${esc(msg.filterAccountStatus)}</span>
          ${renderCustomSelect({
            id: "filter-account",
            menuKey: "filter-accountStatus",
            labelId: "lbl-filter-account",
            value: ui.filters.accountStatus,
            kind: "filter",
            attrName: "accountStatus",
            options: [
              { value: "", label: msg.filterAll },
              {
                value: "pending_activation",
                label: msg.accountStatus.pending_activation,
              },
              { value: "active", label: msg.accountStatus.active },
              { value: "suspended", label: msg.accountStatus.suspended },
            ],
          })}
        </div>

        <div class="field-group">
          <span class="field-label" id="lbl-filter-invitation">${esc(msg.filterInvitationStatus)}</span>
          ${renderCustomSelect({
            id: "filter-invitation",
            menuKey: "filter-invitationStatus",
            labelId: "lbl-filter-invitation",
            value: ui.filters.invitationStatus,
            kind: "filter",
            attrName: "invitationStatus",
            options: [
              { value: "", label: msg.filterAll },
              { value: "open", label: msg.invitationStatus.open },
              { value: "expired", label: msg.invitationStatus.expired },
              { value: "revoked", label: msg.invitationStatus.revoked },
              { value: "consumed", label: msg.invitationStatus.consumed },
            ],
          })}
        </div>

        <div class="field-group">
          <span class="field-label" id="lbl-filter-delivery">${esc(msg.filterDeliveryState)}</span>
          ${renderCustomSelect({
            id: "filter-delivery",
            menuKey: "filter-deliveryState",
            labelId: "lbl-filter-delivery",
            value: ui.filters.deliveryState,
            kind: "filter",
            attrName: "deliveryState",
            options: [
              { value: "", label: msg.filterAll },
              { value: "sent", label: msg.deliveryState.sent },
              { value: "failed", label: msg.deliveryState.failed },
              { value: "pending", label: msg.deliveryState.pending },
            ],
          })}
        </div>

        <button type="button" class="btn-secondary" id="btn-clear-filters" ${!hasFilters ? "disabled" : ""}>${esc(msg.clearFilters)}</button>
      </div>

      ${renderAdminListContent(nowMs)}
    </section>
  `;
}

function renderAdminListContent(nowMs) {
  const msg = m();
  if (ui.listLoading) {
    return `<div class="surface-panel"><p>${esc(msg.loadingList)}</p></div>`;
  }
  if (ui.listError) {
    return `
      <div class="surface-panel alert-error" role="alert">
        <h2>${esc(msg.loadErrorTitle)}</h2>
        <button type="button" class="btn-secondary" id="btn-retry-list">${esc(msg.tryAgain)}</button>
      </div>
    `;
  }
  const hasFilters =
    ui.filters.accountStatus ||
    ui.filters.invitationStatus ||
    ui.filters.deliveryState;
  if (ui.items.length === 0) {
    return `
      <div class="surface-panel">
        <h2 style="margin-top:0;">${esc(hasFilters ? msg.emptyFilteredTitle : msg.emptyFirstUseTitle)}</h2>
        <p class="page-subtitle">${esc(hasFilters ? msg.emptyFilteredBody : msg.emptyFirstUseBody)}</p>
        <div style="margin-top: 1rem;">
          ${
            hasFilters
              ? `<button type="button" class="btn-secondary" id="btn-empty-clear">${esc(msg.clearFilters)}</button>`
              : `<button type="button" class="btn-primary" id="btn-empty-create">${esc(msg.inviteButton)}</button>`
          }
        </div>
      </div>
    `;
  }

  const rowsHtml = ui.items
    .map((item) => {
      const inv = item.latestInvitation;
      const canReissue = item.accountStatus === "pending_activation";
      const inCooldown =
        item.reissueAvailableAt && Date.parse(item.reissueAvailableAt) > nowMs;
      const canRevoke = canReissue && inv.status === "open";
      const isBusy = ui.busyAccountId === item.accountId;

      return `
        <tr>
          <td>
            <div class="biz-name">${esc(item.displayName)}</div>
            <div class="biz-email">${esc(item.email)}</div>
          </td>
          <td>
            <span class="chip ${statusChipClass("account", item.accountStatus)}">${esc(msg.accountStatus[item.accountStatus])}</span>
          </td>
          <td>
            <span class="chip ${statusChipClass("invitation", inv.status)}">${esc(msg.invitationStatus[inv.status])}</span>
            <div class="meta-line">${esc(msg.issuedLabel)}: ${esc(fmtTime(inv.issuedAt))}</div>
            <div class="meta-line">${esc(msg.expiresLabel)}: ${esc(fmtTime(inv.expiresAt))}</div>
          </td>
          <td>
            <span class="chip ${statusChipClass("delivery", inv.deliveryState)}">${esc(msg.deliveryState[inv.deliveryState])}</span>
            ${
              inv.deliveryErrorCode
                ? `<div class="meta-line" style="color:var(--error);">${esc(msg.deliveryErrorPrefix)} ${esc(inv.deliveryErrorCode)}</div>`
                : ""
            }
          </td>
          <td>
            <div class="action-cluster">
              ${
                canReissue
                  ? `<button type="button" class="btn-secondary" data-reissue="${esc(item.accountId)}" ${isBusy ? "disabled" : ""}>${esc(isBusy ? msg.reissueBusy : msg.reissueAction)}</button>`
                  : ""
              }
              ${
                canRevoke
                  ? `<button type="button" class="btn-secondary btn-danger-outline" data-revoke-open="${esc(item.accountId)}" ${isBusy ? "disabled" : ""}>${esc(msg.revokeAction)}</button>`
                  : ""
              }
            </div>
            ${
              inCooldown
                ? `<div class="meta-line">${esc(msg.cooldownUntil)} ${esc(fmtTime(item.reissueAvailableAt))}</div>`
                : ""
            }
          </td>
        </tr>
      `;
    })
    .join("");

  const cardsHtml = ui.items
    .map((item) => {
      const inv = item.latestInvitation;
      const canReissue = item.accountStatus === "pending_activation";
      const inCooldown =
        item.reissueAvailableAt && Date.parse(item.reissueAvailableAt) > nowMs;
      const canRevoke = canReissue && inv.status === "open";
      const isBusy = ui.busyAccountId === item.accountId;

      return `
        <article class="surface-panel">
          <div class="biz-name">${esc(item.displayName)}</div>
          <div class="biz-email">${esc(item.email)}</div>
          <div class="action-cluster" style="margin: 0.65rem 0;">
            <span class="chip ${statusChipClass("account", item.accountStatus)}">${esc(msg.accountStatus[item.accountStatus])}</span>
            <span class="chip ${statusChipClass("invitation", inv.status)}">${esc(msg.invitationStatus[inv.status])}</span>
            <span class="chip ${statusChipClass("delivery", inv.deliveryState)}">${esc(msg.deliveryState[inv.deliveryState])}</span>
          </div>
          <div class="meta-line">${esc(msg.issuedLabel)}: ${esc(fmtTime(inv.issuedAt))}</div>
          <div class="meta-line">${esc(msg.expiresLabel)}: ${esc(fmtTime(inv.expiresAt))}</div>
          ${inv.deliveryErrorCode ? `<div class="meta-line" style="color:var(--error);">${esc(msg.deliveryErrorPrefix)} ${esc(inv.deliveryErrorCode)}</div>` : ""}
          ${inCooldown ? `<div class="meta-line">${esc(msg.cooldownUntil)} ${esc(fmtTime(item.reissueAvailableAt))}</div>` : ""}
          <div class="action-cluster" style="margin-top: 0.75rem;">
            ${canReissue ? `<button type="button" class="btn-secondary" data-reissue="${esc(item.accountId)}" ${isBusy ? "disabled" : ""}>${esc(isBusy ? msg.reissueBusy : msg.reissueAction)}</button>` : ""}
            ${canRevoke ? `<button type="button" class="btn-secondary btn-danger-outline" data-revoke-open="${esc(item.accountId)}" ${isBusy ? "disabled" : ""}>${esc(msg.revokeAction)}</button>` : ""}
          </div>
        </article>
      `;
    })
    .join("");

  return `
    <div class="table-scroll-region" tabindex="0" role="region" aria-label="${esc(msg.adminTitle)}">
      <table class="invitations-table">
        <thead>
          <tr>
            <th scope="col">${esc(msg.colBusiness)}</th>
            <th scope="col">${esc(msg.colAccountStatus)}</th>
            <th scope="col">${esc(msg.colInvitationStatus)}</th>
            <th scope="col">${esc(msg.colDeliveryState)}</th>
            <th scope="col">${esc(msg.colActions)}</th>
          </tr>
        </thead>
        <tbody>${rowsHtml}</tbody>
      </table>
    </div>
    <div class="invitations-cards">${cardsHtml}</div>
    <div class="pagination-footer">
      ${
        ui.nextCursor
          ? `<button type="button" class="btn-secondary" id="btn-show-more">${esc(msg.showMore)}</button>`
          : `<span class="meta-line">${esc(msg.endOfList)}</span>`
      }
    </div>
  `;
}

function renderActivatePage() {
  const msg = m();
  if (ui.previewError) {
    const title =
      ui.previewError === "expired"
        ? msg.linkErrorExpiredTitle
        : ui.previewError === "missing"
          ? msg.linkErrorMissingTitle
          : msg.linkErrorUnusableTitle;
    const body =
      ui.previewError === "expired"
        ? msg.linkErrorExpiredBody
        : ui.previewError === "missing"
          ? msg.linkErrorMissingBody
          : msg.linkErrorUnusableBody;
    const session = getActiveSession();
    return `
      <section class="auth-card-shell surface-panel">
        <h1 id="page-heading" tabindex="-1" class="page-title">${esc(title)}</h1>
        <p class="page-subtitle">${esc(body)}</p>
        <div style="margin-top: 1.25rem;">
          <button type="button" class="btn-primary" data-nav="${session ? "/account" : "/admin/business-invitations"}">
            ${esc(session ? msg.goToAccount : msg.goToSignIn)}
          </button>
        </div>
      </section>
    `;
  }

  const p = checkPasswordPolicy(ui.password);
  const info = ui.previewData;

  return `
    <section class="auth-card-shell surface-panel" aria-labelledby="page-heading">
      <h1 id="page-heading" tabindex="-1" class="page-title">${esc(msg.activateTitle)}</h1>
      <p class="page-subtitle">${esc(msg.activateSubtitle)}</p>

      <dl class="activate-summary">
        <div class="activate-summary-row"><dt>${esc(msg.activateBusinessLabel)}:</dt><dd>${esc(info.displayName)}</dd></div>
        <div class="activate-summary-row"><dt>${esc(msg.activateEmailLabel)}:</dt><dd>${esc(info.email)}</dd></div>
        <div class="activate-summary-row"><dt>${esc(msg.activateExpiresLabel)}:</dt><dd>${esc(fmtTime(info.expiresAt))}</dd></div>
      </dl>

      ${
        ui.activateGeneralError
          ? `<div role="alert" class="alert-banner alert-error">${esc(ui.activateGeneralError)}</div>`
          : ""
      }

      <form id="activate-form" novalidate style="display: grid; gap: 1rem;">
        <div class="field-group">
          <label class="field-label" for="activate-password">
            ${esc(msg.passwordLabel)}<span class="required-mark" aria-hidden="true">*</span>
          </label>
          <div class="password-row">
            <input
              id="activate-password"
              name="password"
              type="${ui.showPassword ? "text" : "password"}"
              autocomplete="new-password"
              required
              aria-invalid="${Boolean(ui.activateErrors.password)}"
              aria-describedby="password-guide ${ui.activateErrors.password ? "password-error" : ""}"
              class="${ui.activateErrors.password ? "input-error" : ""}"
              value="${esc(ui.password)}"
            />
            <button
              type="button"
              class="password-eye-btn"
              id="btn-toggle-pw"
              aria-label="${esc(ui.showPassword ? msg.hidePassword : msg.showPassword)}"
              aria-pressed="${ui.showPassword}"
            >
              ${renderEyeIcon(ui.showPassword)}
            </button>
          </div>
          ${ui.activateErrors.password ? `<p id="password-error" class="field-error">${esc(ui.activateErrors.password)}</p>` : ""}
          <div id="password-guide">
            <p class="field-hint" style="margin-top:0.35rem;">${esc(msg.passwordGuideTitle)}</p>
            <ul class="checklist">
              <li data-met="${p.length}">${p.length ? "✓" : "•"} ${esc(msg.ruleLength)}</li>
              <li data-met="${p.upper}">${p.upper ? "✓" : "•"} ${esc(msg.ruleUpper)}</li>
              <li data-met="${p.lower}">${p.lower ? "✓" : "•"} ${esc(msg.ruleLower)}</li>
              <li data-met="${p.digit}">${p.digit ? "✓" : "•"} ${esc(msg.ruleDigit)}</li>
              <li data-met="${p.special}">${p.special ? "✓" : "•"} ${esc(msg.ruleSpecial)}</li>
            </ul>
          </div>
        </div>

        <div class="field-group">
          <label class="field-label" for="activate-avatar">${esc(msg.avatarSectionLabel)}</label>
          <div class="avatar-upload-box">
            ${
              ui.avatarDataUrl
                ? `<img src="${esc(ui.avatarDataUrl)}" alt="" class="avatar-preview" />`
                : `<div class="avatar-preview" aria-hidden="true">${esc(info.displayName.charAt(0).toUpperCase())}</div>`
            }
            <div style="flex:1; min-width: 12rem;">
              <input id="activate-avatar" type="file" accept="image/jpeg,image/png,image/webp" class="sr-only" />
              <div class="action-cluster">
                <label for="activate-avatar" class="btn-secondary" tabindex="0" role="button">${esc(msg.avatarChoose)}</label>
                ${
                  ui.avatarFile
                    ? `<button type="button" class="btn-secondary btn-danger-outline" id="btn-remove-avatar">${esc(msg.avatarRemove)}</button>`
                    : ""
                }
              </div>
              <p class="field-hint" style="margin-top:0.4rem;">
                ${
                  ui.avatarFile
                    ? esc(
                        msg.avatarSelected
                          .replace("{file}", ui.avatarFile.name)
                          .replace("{size}", fmtBytes(ui.avatarFile.size)),
                      )
                    : esc(msg.avatarHint)
                }
              </p>
            </div>
          </div>
          ${ui.activateErrors.avatar ? `<p id="avatar-error" class="field-error">${esc(ui.activateErrors.avatar)}</p>` : ""}
        </div>

        <button type="submit" class="btn-primary" ${ui.activateSubmitting ? "disabled" : ""}>
          ${esc(ui.activateSubmitting ? msg.submittingActivate : msg.submitActivate)}
        </button>
      </form>
    </section>
  `;
}

function renderAccountPage() {
  const msg = m();
  const session = getActiveSession();
  if (!session) return renderAdminPage();

  const roleLabel =
    session.role === "admin"
      ? msg.roleAdmin
      : session.role === "business"
        ? msg.roleBusiness
        : msg.roleMember;

  return `
    <section class="auth-card-shell surface-panel" aria-labelledby="page-heading">
      <h1 id="page-heading" tabindex="-1" class="page-title">${esc(msg.accountPageTitle)}</h1>
      ${
        ui.accountNotice
          ? `<div role="alert" class="alert-banner alert-success" style="margin-top:1rem;">${esc(ui.accountNotice)}</div>`
          : ""
      }
      <div style="display:flex; align-items:center; gap:1rem; margin: 1.25rem 0;">
        ${
          session.avatarUrl
            ? `<img src="${esc(session.avatarUrl)}" alt="" class="avatar-preview" />`
            : `<div class="avatar-preview" aria-hidden="true">${esc(session.displayName.charAt(0).toUpperCase())}</div>`
        }
        <div>
          <div class="biz-name" style="font-size:1.15rem;">${esc(session.displayName)}</div>
          <div class="biz-email">${esc(session.email)}</div>
          <div style="margin-top:0.35rem;"><span class="chip chip-success">${esc(roleLabel)}</span></div>
        </div>
      </div>
      <p class="field-hint">
        ${esc(msg.accountAvatar)}: ${esc(session.avatarUrl ? msg.accountCustomAvatar : msg.accountDefaultAvatar)}
      </p>
      ${
        session.role === "business"
          ? `<p class="page-subtitle" style="margin-top:0.75rem;">${esc(msg.accountBusinessNote)}</p>`
          : ""
      }
      <div style="margin-top: 1.25rem; display:flex; gap:0.6rem; flex-wrap:wrap;">
        ${
          session.role === "admin"
            ? `<button type="button" class="btn-primary" data-nav="/admin/business-invitations">${esc(msg.navAdminInvitations)}</button>`
            : ""
        }
        <button type="button" class="btn-secondary btn-danger-outline" id="btn-account-signout">${esc(msg.signOut)}</button>
      </div>
    </section>
  `;
}

function renderModals() {
  const msg = m();
  if (ui.createOpen) {
    return `
      <div class="modal-backdrop" role="presentation">
        <div class="modal-dialog" role="dialog" aria-modal="true" aria-labelledby="create-dialog-title">
          <div class="modal-header">
            <h2 id="create-dialog-title">${esc(msg.createDialogTitle)}</h2>
            <button type="button" class="modal-close-btn" id="btn-close-create" aria-label="${esc(msg.closeDialog)}">
              <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>
            </button>
          </div>
          <p class="field-hint" style="margin-bottom:1rem;">${esc(msg.createDialogDesc)}</p>
          ${ui.createGeneralError ? `<div role="alert" class="alert-banner alert-error">${esc(ui.createGeneralError)}</div>` : ""}
          <form id="create-form" novalidate style="display:grid; gap:0.9rem;">
            <div class="field-group">
              <label class="field-label" for="create-display-name">
                ${esc(msg.displayNameLabel)}<span class="required-mark" aria-hidden="true">*</span>
              </label>
              <input id="create-display-name" name="displayName" type="text" maxlength="120" required
                class="${ui.createErrors.displayName ? "input-error" : ""}"
                aria-invalid="${Boolean(ui.createErrors.displayName)}"
                value="${esc(ui.createForm.displayName)}" />
              <p class="field-hint">${esc(msg.displayNameHint)}</p>
              ${ui.createErrors.displayName ? `<p class="field-error">${esc(ui.createErrors.displayName)}</p>` : ""}
            </div>
            <div class="field-group">
              <label class="field-label" for="create-email">
                ${esc(msg.emailLabel)}<span class="required-mark" aria-hidden="true">*</span>
              </label>
              <input id="create-email" name="email" type="email" maxlength="254" required
                class="${ui.createErrors.email ? "input-error" : ""}"
                aria-invalid="${Boolean(ui.createErrors.email)}"
                value="${esc(ui.createForm.email)}" />
              <p class="field-hint">${esc(msg.emailHint)}</p>
              ${ui.createErrors.email ? `<p class="field-error">${esc(ui.createErrors.email)}</p>` : ""}
            </div>
            <div class="modal-actions">
              <button type="button" class="btn-secondary" id="btn-cancel-create">${esc(msg.cancelAction)}</button>
              <button type="submit" class="btn-primary" ${ui.createSubmitting ? "disabled" : ""}>${esc(ui.createSubmitting ? msg.submittingCreate : msg.submitCreate)}</button>
            </div>
          </form>
        </div>
      </div>
    `;
  }

  if (ui.revokeTarget) {
    return `
      <div class="modal-backdrop" role="presentation">
        <div class="modal-dialog" role="dialog" aria-modal="true" aria-labelledby="revoke-dialog-title">
          <div class="modal-header">
            <h2 id="revoke-dialog-title">${esc(msg.revokeDialogTitle)}</h2>
            <button type="button" class="modal-close-btn" id="btn-close-revoke" aria-label="${esc(msg.closeDialog)}">
              <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>
            </button>
          </div>
          <p class="page-subtitle">${esc(msg.revokeDialogBody.replace("{name}", ui.revokeTarget.displayName))}</p>
          <div class="modal-actions">
            <button type="button" class="btn-secondary" id="btn-cancel-revoke">${esc(msg.cancelAction)}</button>
            <button type="button" class="btn-primary" id="btn-confirm-revoke" ${ui.revokeSubmitting ? "disabled" : ""}>${esc(ui.revokeSubmitting ? msg.revokeBusy : msg.confirmRevoke)}</button>
          </div>
        </div>
      </div>
    `;
  }
  return "";
}

function renderProtoDock() {
  const msg = m();
  const st = getState();
  const session = getActiveSession();
  const currentActor = st.customSession
    ? "business"
    : session
      ? session.role
      : "signedOut";

  return `
    <aside class="proto-dock" aria-label="${esc(msg.protoTitle)}">
      <button type="button" class="btn-secondary" id="btn-toggle-proto" aria-expanded="${ui.protoOpen}" style="border-color: var(--route); font-weight:700;">
        ⚙ ${esc(msg.protoTitle)}
      </button>
      ${
        ui.protoOpen
          ? `<div class="proto-panel">
              <div class="field-group">
                <span class="field-label" id="lbl-proto-actor">${esc(msg.protoActorLabel)}</span>
                ${renderCustomSelect({
                  id: "proto-actor",
                  menuKey: "proto-actor",
                  labelId: "lbl-proto-actor",
                  value: currentActor,
                  kind: "proto",
                  attrName: "actor",
                  options: [
                    { value: "admin", label: "Admin Minh (admin)" },
                    { value: "member", label: "Linh (member)" },
                    { value: "signedOut", label: "Signed out" },
                    ...(st.customSession
                      ? [
                          {
                            value: "business",
                            label: `${st.customSession.displayName} (business)`,
                          },
                        ]
                      : []),
                  ],
                })}
              </div>
              <div class="field-group">
                <span class="field-label" id="lbl-proto-mail">${esc(msg.protoMailLabel)}</span>
                ${renderCustomSelect({
                  id: "proto-mail",
                  menuKey: "proto-mail",
                  labelId: "lbl-proto-mail",
                  value: st.mailFail ? "fail" : "ok",
                  kind: "proto",
                  attrName: "mail",
                  options: [
                    { value: "ok", label: msg.protoMailOk },
                    { value: "fail", label: msg.protoMailFail },
                  ],
                })}
              </div>
              <div class="field-group">
                <span class="field-label" id="lbl-proto-storage">${esc(msg.protoStorageLabel)}</span>
                ${renderCustomSelect({
                  id: "proto-storage",
                  menuKey: "proto-storage",
                  labelId: "lbl-proto-storage",
                  value: st.storageFail ? "fail" : "ok",
                  kind: "proto",
                  attrName: "storage",
                  options: [
                    { value: "ok", label: msg.protoStorageOk },
                    { value: "fail", label: msg.protoStorageFail },
                  ],
                })}
              </div>
              <div>
                <div class="field-label">${esc(msg.protoClockLabel)}: ${esc(fmtTime(new Date(st.nowMs).toISOString()))}</div>
                <div class="proto-grid" style="margin-top:0.3rem;">
                  <button type="button" class="btn-secondary" id="btn-adv-1m">${esc(msg.protoAdvance1m)}</button>
                  <button type="button" class="btn-secondary" id="btn-adv-72h">${esc(msg.protoAdvance72h)}</button>
                </div>
              </div>
              <div>
                <div class="field-label">${esc(msg.protoRoutesLabel)}</div>
                <div class="proto-grid" style="margin-top:0.3rem;">
                  <button type="button" class="btn-secondary" data-nav="/admin/business-invitations">${esc(msg.protoOpenAdmin)}</button>
                  <button type="button" class="btn-secondary" data-demo-activate="demo-live-token-saigon-craft">${esc(msg.protoOpenActivateLive)}</button>
                  <button type="button" class="btn-secondary" data-demo-activate="demo-expired-token">${esc(msg.protoOpenActivateExpired)}</button>
                  <button type="button" class="btn-secondary" data-demo-activate="demo-revoked-token">${esc(msg.protoOpenActivateRevoked)}</button>
                  <button type="button" class="btn-secondary" data-demo-activate="">${esc(msg.protoOpenActivateMissing)}</button>
                </div>
              </div>
              <button type="button" class="btn-secondary btn-danger-outline" id="btn-proto-reset">${esc(msg.protoReset)}</button>
            </div>`
          : ""
      }
    </aside>
  `;
}

function render() {
  applyDocumentPrefs();
  const msg = m();
  let mainHtml = "";
  if (ui.route === "/admin/business-invitations") mainHtml = renderAdminPage();
  else if (ui.route === "/business-invitations/activate")
    mainHtml = renderActivatePage();
  else mainHtml = renderAccountPage();

  root.innerHTML = `
    ${renderHeader()}
    <main id="main" class="page-main" tabindex="-1">
      ${mainHtml}
    </main>
    <footer class="app-footer">
      <div class="app-footer-inner">
        <span>${esc(msg.footerNote)}</span>
        <span>© 2026 TripMind</span>
      </div>
    </footer>
    ${renderModals()}
    ${renderProtoDock()}
    <div id="live-polite" class="sr-only" aria-live="polite" aria-atomic="true">${esc(ui.liveAnnouncement)}</div>
  `;

  bindEvents();
}

function bindEvents() {
  const msg = m();

  root.querySelectorAll("[data-nav]").forEach((el) => {
    el.addEventListener("click", (e) => {
      e.preventDefault();
      navigateTo(el.getAttribute("data-nav"));
    });
  });

  root.querySelectorAll("[data-toggle-menu]").forEach((el) => {
    el.addEventListener("click", (e) => {
      e.stopPropagation();
      const k = el.getAttribute("data-toggle-menu");
      ui.openMenu = ui.openMenu === k ? null : k;
      render();
    });
  });

  root.querySelectorAll("[data-set-locale]").forEach((el) => {
    el.addEventListener("click", () => {
      ui.locale = el.getAttribute("data-set-locale");
      ui.openMenu = null;
      render();
    });
  });

  root.querySelectorAll("[data-set-theme]").forEach((el) => {
    el.addEventListener("click", () => {
      ui.theme = el.getAttribute("data-set-theme");
      ui.openMenu = null;
      render();
    });
  });

  const signOut = () => {
    setActor("signedOut");
    ui.openMenu = null;
    ui.adminBanner = null;
    loadAdminList();
    render();
    focusHeading();
  };
  document
    .getElementById("btn-shell-signout")
    ?.addEventListener("click", signOut);
  document
    .getElementById("btn-account-signout")
    ?.addEventListener("click", signOut);
  document
    .getElementById("btn-proto-admin-signin")
    ?.addEventListener("click", () => {
      setActor("admin");
      loadAdminList();
      render();
      focusHeading();
    });

  root.querySelectorAll("[data-select-kind]").forEach((opt) => {
    opt.addEventListener("click", (e) => {
      e.stopPropagation();
      const kind = opt.getAttribute("data-select-kind");
      const key = opt.getAttribute("data-select-key");
      const val = opt.getAttribute("data-select-value");
      ui.openMenu = null;
      if (kind === "filter") {
        ui.filters[key] = val;
        loadAdminList();
      } else if (kind === "proto") {
        if (key === "actor" && val !== "business") setActor(val);
        if (key === "mail") setMailFail(val === "fail");
        if (key === "storage") setStorageFail(val === "fail");
        if (ui.route === "/admin/business-invitations") loadAdminList();
      }
      render();
    });
  });

  root.querySelectorAll(".modal-backdrop").forEach((backdrop) => {
    backdrop.addEventListener("click", (e) => {
      if (e.target === backdrop) {
        if (ui.createOpen) {
          ui.createOpen = false;
          render();
          requestAnimationFrame(() =>
            document.getElementById("btn-open-create")?.focus(),
          );
        } else if (ui.revokeTarget) {
          ui.revokeTarget = null;
          render();
        }
      }
    });
  });

  const clearFilters = () => {
    ui.filters = { accountStatus: "", invitationStatus: "", deliveryState: "" };
    loadAdminList();
    render();
  };
  document
    .getElementById("btn-clear-filters")
    ?.addEventListener("click", clearFilters);
  document
    .getElementById("btn-empty-clear")
    ?.addEventListener("click", clearFilters);
  document.getElementById("btn-show-more")?.addEventListener("click", () => {
    loadAdminList({ append: true });
    render();
  });

  const openCreate = () => {
    ui.createOpen = true;
    ui.createForm = { displayName: "", email: "" };
    ui.createErrors = {};
    ui.createGeneralError = null;
    render();
    requestAnimationFrame(() =>
      document.getElementById("create-display-name")?.focus(),
    );
  };
  document
    .getElementById("btn-open-create")
    ?.addEventListener("click", openCreate);
  document
    .getElementById("btn-empty-create")
    ?.addEventListener("click", openCreate);

  const closeCreate = () => {
    ui.createOpen = false;
    render();
    requestAnimationFrame(() =>
      document.getElementById("btn-open-create")?.focus(),
    );
  };
  document
    .getElementById("btn-close-create")
    ?.addEventListener("click", closeCreate);
  document
    .getElementById("btn-cancel-create")
    ?.addEventListener("click", closeCreate);

  document
    .getElementById("create-display-name")
    ?.addEventListener("input", (e) => {
      ui.createForm.displayName = e.target.value;
    });
  document.getElementById("create-email")?.addEventListener("input", (e) => {
    ui.createForm.email = e.target.value;
  });

  document.getElementById("create-form")?.addEventListener("submit", (e) => {
    e.preventDefault();
    ui.createErrors = {};
    ui.createGeneralError = null;
    const res = createBusinessInvitation(ui.createForm);
    if (!res.ok) {
      if (res.type === "urn:tripmind:problem:invalid-input") {
        for (const err of res.errors) {
          if (err.pointer === "/displayName") {
            ui.createErrors.displayName =
              err.code === "tooLong" ? msg.errTooLongName : msg.errRequiredName;
          }
          if (err.pointer === "/email")
            ui.createErrors.email = msg.errInvalidEmail;
        }
      } else if (res.type === "urn:tripmind:problem:email-already-in-use") {
        ui.createGeneralError = msg.errEmailInUse;
      } else {
        ui.createGeneralError = msg.errGeneric;
      }
      render();
      requestAnimationFrame(() => {
        if (ui.createErrors.displayName)
          document.getElementById("create-display-name")?.focus();
        else if (ui.createErrors.email)
          document.getElementById("create-email")?.focus();
      });
      return;
    }
    ui.createOpen = false;
    const inv = res.body.latestInvitation;
    ui.adminBanner =
      inv.deliveryState === "failed"
        ? {
            kind: "error",
            text: msg.createSuccessFailed
              .replace("{name}", res.body.displayName)
              .replace("{code}", inv.deliveryErrorCode),
          }
        : {
            kind: "success",
            text: msg.createSuccessSent.replace("{name}", res.body.displayName),
          };
    announce(ui.adminBanner.text);
    loadAdminList();
    render();
  });

  root.querySelectorAll("[data-reissue]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const accountId = btn.getAttribute("data-reissue");
      const res = reissueBusinessInvitation(accountId);
      if (!res.ok) {
        ui.adminBanner = {
          kind: "error",
          text:
            res.type === "urn:tripmind:problem:reissue-rate-limited"
              ? msg.errRateLimited.replace(
                  "{time}",
                  fmtTime(res.retryAvailableAt),
                )
              : msg.errGeneric,
        };
      } else {
        const inv = res.body.latestInvitation;
        ui.adminBanner =
          inv.deliveryState === "failed"
            ? {
                kind: "error",
                text: msg.reissueSuccessFailed
                  .replace("{name}", res.body.displayName)
                  .replace("{code}", inv.deliveryErrorCode),
              }
            : {
                kind: "success",
                text: msg.reissueSuccessSent.replace(
                  "{name}",
                  res.body.displayName,
                ),
              };
      }
      announce(ui.adminBanner.text);
      loadAdminList();
      render();
    });
  });

  root.querySelectorAll("[data-revoke-open]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.getAttribute("data-revoke-open");
      ui.revokeTarget = ui.items.find((x) => x.accountId === id) || null;
      render();
      requestAnimationFrame(() =>
        document.getElementById("btn-cancel-revoke")?.focus(),
      );
    });
  });

  const closeRevoke = () => {
    ui.revokeTarget = null;
    render();
  };
  document
    .getElementById("btn-close-revoke")
    ?.addEventListener("click", closeRevoke);
  document
    .getElementById("btn-cancel-revoke")
    ?.addEventListener("click", closeRevoke);
  document
    .getElementById("btn-confirm-revoke")
    ?.addEventListener("click", () => {
      if (!ui.revokeTarget) return;
      const targetName = ui.revokeTarget.displayName;
      const res = revokeBusinessInvitation(ui.revokeTarget.accountId);
      ui.revokeTarget = null;
      ui.adminBanner = res.ok
        ? {
            kind: "success",
            text: msg.revokeSuccess.replace("{name}", targetName),
          }
        : { kind: "error", text: msg.errGeneric };
      announce(ui.adminBanner.text);
      loadAdminList();
      render();
    });

  root.querySelectorAll("[data-demo-activate]").forEach((btn) => {
    btn.addEventListener("click", () => {
      openActivationRoute(btn.getAttribute("data-demo-activate"), {
        stripUrl: false,
      });
    });
  });

  // Activation form events
  document
    .getElementById("activate-password")
    ?.addEventListener("input", (e) => {
      ui.password = e.target.value;
      const p = checkPasswordPolicy(ui.password);
      const items = document.querySelectorAll("#password-guide li");
      const flags = [p.length, p.upper, p.lower, p.digit, p.special];
      items.forEach((li, idx) => {
        li.setAttribute("data-met", String(flags[idx]));
        const text = li.textContent.replace(/^[✓•]\s*/, "");
        li.textContent = `${flags[idx] ? "✓" : "•"} ${text}`;
      });
    });

  document.getElementById("btn-toggle-pw")?.addEventListener("click", () => {
    ui.showPassword = !ui.showPassword;
    render();
    requestAnimationFrame(() =>
      document.getElementById("activate-password")?.focus(),
    );
  });

  document
    .getElementById("activate-avatar")
    ?.addEventListener("change", (e) => {
      const file = e.target.files?.[0];
      if (!file) return;
      ui.activateErrors.avatar = null;
      ui.avatarFile = file;
      const reader = new FileReader();
      reader.onload = () => {
        ui.avatarDataUrl = reader.result;
        render();
      };
      reader.readAsDataURL(file);
    });

  document
    .getElementById("btn-remove-avatar")
    ?.addEventListener("click", () => {
      ui.avatarFile = null;
      ui.avatarDataUrl = null;
      ui.activateErrors.avatar = null;
      render();
    });

  document.getElementById("activate-form")?.addEventListener("submit", (e) => {
    e.preventDefault();
    ui.activateErrors = {};
    ui.activateGeneralError = null;
    const res = activateBusinessAccount({
      token: ui.activationToken,
      password: ui.password,
      avatarFile: ui.avatarFile,
      avatarDataUrl: ui.avatarDataUrl,
    });
    if (!res.ok) {
      if (res.type === "urn:tripmind:problem:invalid-input") {
        for (const err of res.errors || []) {
          if (err.pointer === "/password")
            ui.activateErrors.password = msg.errWeakPassword;
          if (err.pointer === "/avatar")
            ui.activateErrors.avatar = msg.errAvatarType;
        }
      } else if (res.type === "urn:tripmind:problem:payload-too-large") {
        ui.activateErrors.avatar = msg.errAvatarSize;
      } else if (
        res.type === "urn:tripmind:problem:avatar-upload-unavailable"
      ) {
        ui.activateGeneralError = msg.errStorageUnavailable;
      } else if (
        res.type === "urn:tripmind:problem:business-invitation-expired"
      ) {
        ui.previewError = "expired";
      } else {
        ui.previewError = "unusable";
      }
      render();
      requestAnimationFrame(() => {
        if (ui.activateErrors.password)
          document.getElementById("activate-password")?.focus();
      });
      return;
    }
    ui.accountNotice = msg.accountWelcomeNotice;
    ui.route = "/account";
    render();
    focusHeading();
  });

  // Prototype dock
  document.getElementById("btn-toggle-proto")?.addEventListener("click", () => {
    ui.protoOpen = !ui.protoOpen;
    render();
  });
  document.getElementById("btn-adv-1m")?.addEventListener("click", () => {
    advanceClock(60 * 1000);
    if (ui.route === "/admin/business-invitations") loadAdminList();
    render();
  });
  document.getElementById("btn-adv-72h")?.addEventListener("click", () => {
    advanceClock(72 * 60 * 60 * 1000);
    if (ui.route === "/admin/business-invitations") loadAdminList();
    render();
  });
  document.getElementById("btn-proto-reset")?.addEventListener("click", () => {
    resetPrototype();
    ui.filters = { accountStatus: "", invitationStatus: "", deliveryState: "" };
    ui.adminBanner = null;
    ui.accountNotice = null;
    ui.createOpen = false;
    ui.revokeTarget = null;
    navigateTo("/admin/business-invitations");
  });
}

document.addEventListener("click", () => {
  if (ui.openMenu) {
    ui.openMenu = null;
    render();
  }
});

document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") {
    if (ui.createOpen) {
      ui.createOpen = false;
      render();
      requestAnimationFrame(() =>
        document.getElementById("btn-open-create")?.focus(),
      );
    } else if (ui.revokeTarget) {
      ui.revokeTarget = null;
      render();
    } else if (ui.openMenu) {
      ui.openMenu = null;
      render();
    }
  }
});

// Initial boot: support ?token=... URL parameter and strip it immediately
const params = new URLSearchParams(window.location.search);
if (params.has("token")) {
  openActivationRoute(params.get("token"), { stripUrl: true });
} else {
  loadAdminList();
  render();
}
