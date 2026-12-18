import { MESSAGES, formatHcmTime } from "./data/messages.js";
import { createMatchingService } from "./data/service.js";

const service = createMatchingService();

const state = {
  locale: "vi",
  theme: "system",
  accountKey: "linh",
  activeTab: "candidates", // "candidates" | "blocked"
  banner: null, // { tone, text }
  candidates: [],
  candidatesCursor: null,
  candidatesLoading: false,
  candidatesError: null, // "unavailable" | "interests" | null
  candidatesLoaded: false,
  recheckDropped: false,
  blocks: [],
  blocksCursor: null,
  blocksLoading: false,
  blocksLoaded: false,
  adminReporterFilter: "",
  adminReportedFilter: "",
  adminFilterError: null,
  adminReports: [],
  adminCursor: null,
  adminLoading: false,
  adminLoaded: false,
  lastFocusedEl: null,
};

function m() {
  return MESSAGES[state.locale];
}

function escapeHtml(str) {
  return String(str ?? "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

function announce(text) {
  const el = document.getElementById("live-region");
  el.textContent = "";
  requestAnimationFrame(() => {
    el.textContent = text;
  });
}

function parseRoute() {
  const hash = window.location.hash.replace(/^#/, "") || "/companions";
  if (hash.startsWith("/account")) return "account";
  if (hash.startsWith("/admin/member-reports")) return "admin-reports";
  return "companions";
}

function navigate(hashPath) {
  window.location.hash = hashPath;
}

function applyThemeAndLocale() {
  document.documentElement.lang = state.locale;
  document.documentElement.setAttribute("data-theme", state.theme);
  const msg = m();
  document.getElementById("skip-link").textContent = msg.skipToContent;
  document.getElementById("main-nav").setAttribute("aria-label", msg.mainNav);
  document.getElementById("lang-label").textContent = msg.languageLabel;
  document
    .getElementById("lang-select")
    .setAttribute("aria-label", msg.languageLabel);
  document.getElementById("theme-label").textContent = msg.themeLabel;
  document
    .getElementById("theme-select")
    .setAttribute("aria-label", msg.themeLabel);
  const themeSelect = document.getElementById("theme-select");
  themeSelect.options[0].textContent = msg.themeSystem;
  themeSelect.options[1].textContent = msg.themeLight;
  themeSelect.options[2].textContent = msg.themeDark;
  document.getElementById("proto-summary").textContent = msg.protoSummary;
  document.getElementById("proto-account-label").textContent =
    msg.protoAccountLabel;
  document.getElementById("proto-mode-label").textContent = msg.protoModeLabel;
  const modeSelect = document.getElementById("proto-mode");
  modeSelect.options[0].textContent = msg.protoModes.normal;
  modeSelect.options[1].textContent = msg.protoModes.unavailable;
  modeSelect.options[2].textContent = msg.protoModes.recheckDrop;
  modeSelect.options[3].textContent = msg.protoModes.reportNetworkError;
  document.getElementById("proto-reset").textContent = msg.protoResetBtn;
  document.getElementById("footer-text").textContent = msg.footerText;
}

function renderHeader(route) {
  const msg = m();
  const acc = service.getAccountByKey(state.accountKey);
  const nav = document.getElementById("main-nav");
  const links = [];

  if (acc && acc.role === "member" && acc.status === "active") {
    links.push({
      href: "#/companions",
      label: msg.navCompanions,
      active: route === "companions",
    });
    links.push({
      href: "#/account",
      label: msg.navAccount,
      active: route === "account",
    });
  } else if (acc && acc.role === "admin" && acc.status === "active") {
    links.push({
      href: "#/admin/member-reports",
      label: msg.navAdminReports,
      active: route === "admin-reports",
    });
  }

  nav.innerHTML = links
    .map(
      (l) =>
        `<a href="${l.href}" class="nav-link" ${
          l.active ? 'aria-current="page"' : ""
        }>${escapeHtml(l.label)}</a>`,
    )
    .join("");

  const chip = document.getElementById("account-chip");
  if (!acc) {
    chip.textContent = msg.signedOutLabel;
  } else {
    const roleLabel = msg.roleLabels[acc.role] ?? acc.role;
    const statusLabel =
      acc.status === "suspended" ? ` · ${msg.statusLabels.suspended}` : "";
    chip.textContent = `${acc.displayName} (${roleLabel}${statusLabel})`;
  }
}

function renderAvatar(displayName) {
  const initial = (displayName || "T").trim().charAt(0).toUpperCase();
  return `<span class="avatar-circle" aria-hidden="true">${escapeHtml(initial)}</span>`;
}

function loadCandidates({ append = false } = {}) {
  const acc = service.getAccountByKey(state.accountKey);
  if (!acc || acc.role !== "member" || acc.status !== "active") return;
  if (!acc.optedInAt) return;
  if (acc.interestTags.length === 0) {
    state.candidatesError = "interests";
    state.candidatesLoaded = true;
    render();
    return;
  }

  state.candidatesLoading = true;
  state.candidatesError = null;
  state.recheckDropped = false;
  render();

  setTimeout(() => {
    const res = service.listCandidates(state.accountKey, {
      limit: 10,
      cursor: append ? state.candidatesCursor : null,
    });
    state.candidatesLoading = false;
    state.candidatesLoaded = true;

    if (!res.ok) {
      if (res.status === 503) {
        state.candidatesError = "unavailable";
        if (!append) {
          state.candidates = [];
          state.candidatesCursor = null;
        }
      } else if (res.type === "matching-interests-required") {
        state.candidatesError = "interests";
        state.candidates = [];
        state.candidatesCursor = null;
      }
      render();
      return;
    }

    state.candidates = append
      ? [...state.candidates, ...res.data.items]
      : res.data.items;
    state.candidatesCursor = res.data.nextCursor;
    state.recheckDropped = Boolean(res.droppedDuringRecheck);
    render();
  }, 160);
}

function loadBlocks({ append = false } = {}) {
  const acc = service.getAccountByKey(state.accountKey);
  if (
    !acc ||
    acc.role !== "member" ||
    acc.status !== "active" ||
    !acc.optedInAt
  ) {
    return;
  }
  state.blocksLoading = true;
  render();

  setTimeout(() => {
    const res = service.listBlocks(state.accountKey, {
      limit: 20,
      cursor: append ? state.blocksCursor : null,
    });
    state.blocksLoading = false;
    state.blocksLoaded = true;
    if (res.ok) {
      state.blocks = append
        ? [...state.blocks, ...res.data.items]
        : res.data.items;
      state.blocksCursor = res.data.nextCursor;
    }
    render();
  }, 100);
}

function loadAdminReports({ append = false } = {}) {
  const acc = service.getAccountByKey(state.accountKey);
  if (!acc || acc.role !== "admin" || acc.status !== "active") return;
  state.adminLoading = true;
  state.adminFilterError = null;
  render();

  setTimeout(() => {
    const res = service.listAdminReports(state.accountKey, {
      reporterId: state.adminReporterFilter,
      reportedMemberId: state.adminReportedFilter,
      limit: 20,
      cursor: append ? state.adminCursor : null,
    });
    state.adminLoading = false;
    state.adminLoaded = true;
    if (!res.ok) {
      if (res.type === "invalid-member-report-query") {
        state.adminFilterError = m().invalidFilterError;
      }
      render();
      return;
    }
    state.adminReports = append
      ? [...state.adminReports, ...res.data.items]
      : res.data.items;
    state.adminCursor = res.data.nextCursor;
    render();
  }, 100);
}

function openDialog(title, bodyHtml, triggerEl, onMount) {
  state.lastFocusedEl = triggerEl ?? document.activeElement;
  const dialog = document.getElementById("action-dialog");
  document.getElementById("action-dialog-title").textContent = title;
  const body = document.getElementById("action-dialog-body");
  body.innerHTML = bodyHtml;
  dialog.showModal();
  if (onMount) onMount(dialog, body);
}

function closeDialog() {
  const dialog = document.getElementById("action-dialog");
  if (dialog.open) dialog.close();
  if (state.lastFocusedEl && typeof state.lastFocusedEl.focus === "function") {
    state.lastFocusedEl.focus();
  }
  state.lastFocusedEl = null;
}

function openProfileDialog(candidate, triggerEl) {
  const msg = m();
  const tagsHtml = candidate.interestTags
    .map((tag) => `<li class="tag-pill">${escapeHtml(tag)}</li>`)
    .join("");
  openDialog(
    msg.profileDialogTitle(candidate.displayName),
    `<div class="person-identity">
       ${renderAvatar(candidate.displayName)}
       <strong class="person-name">${escapeHtml(candidate.displayName)}</strong>
       <span class="status-chip status-chip--success">${escapeHtml(msg.matchScoreLabel(candidate.matchScore))}</span>
     </div>
     <div>
       <div class="report-field-label">${escapeHtml(msg.contactEmailLabel)}</div>
       <p style="margin:0.2rem 0 0;"><a href="mailto:${escapeHtml(candidate.email)}">${escapeHtml(candidate.email)}</a></p>
     </div>
     <div>
       <div class="report-field-label">${escapeHtml(msg.interestsLabel)}</div>
       <ul class="tag-list" style="margin-top:0.35rem;">${tagsHtml}</ul>
     </div>
     <div class="card-actions">
       <button type="button" class="btn btn-secondary" id="dlg-block">${escapeHtml(msg.blockBtn)}</button>
       <button type="button" class="btn btn-secondary" id="dlg-report">${escapeHtml(msg.reportBtn)}</button>
     </div>`,
    triggerEl,
    (_dialog, body) => {
      body.querySelector("#dlg-block").addEventListener("click", () => {
        closeDialog();
        openBlockDialog(candidate, triggerEl);
      });
      body.querySelector("#dlg-report").addEventListener("click", () => {
        closeDialog();
        openReportDialog(candidate, triggerEl);
      });
    },
  );
}

function openBlockDialog(candidate, triggerEl) {
  const msg = m();
  openDialog(
    msg.blockDialogTitle(candidate.displayName),
    `<p class="muted-text">${escapeHtml(msg.blockDialogBody)}</p>
     <div class="card-actions">
       <button type="button" class="btn btn-secondary" id="dlg-cancel">${escapeHtml(msg.cancelBtn)}</button>
       <button type="button" class="btn btn-destructive" id="dlg-confirm">${escapeHtml(msg.confirmBlockBtn)}</button>
     </div>`,
    triggerEl,
    (dialog, body) => {
      body.querySelector("#dlg-cancel").addEventListener("click", closeDialog);
      body.querySelector("#dlg-confirm").addEventListener("click", () => {
        const res = service.blockMember(state.accountKey, candidate.memberId);
        closeDialog();
        if (res.ok) {
          state.candidates = state.candidates.filter(
            (c) => c.memberId !== candidate.memberId,
          );
          state.blocksLoaded = false;
          state.banner = {
            tone: "success",
            text: msg.blockSuccess(candidate.displayName),
          };
          announce(msg.blockSuccess(candidate.displayName));
          render();
        }
      });
      body.querySelector("#dlg-cancel").focus();
    },
  );
}

function openReportDialog(candidate, triggerEl) {
  const msg = m();
  const idempotencyKey = crypto.randomUUID();
  let draftReason = "";
  let hadNetworkError = false;

  const renderForm = (errorText = "") => `
    <p class="muted-text">${escapeHtml(msg.reportDialogHint)}</p>
    <form id="report-form" class="form-stack" novalidate>
      <div class="field-group">
        <label for="report-reason" class="field-label">
          ${escapeHtml(msg.reportReasonLabel)}<span class="required-mark" aria-hidden="true">*</span>
        </label>
        <textarea
          id="report-reason"
          class="text-area"
          maxlength="550"
          placeholder="${escapeHtml(msg.reportReasonPlaceholder)}"
        >${escapeHtml(draftReason)}</textarea>
        <div class="field-footer">
          <span id="report-counter">${draftReason.trim().length} / 500</span>
        </div>
        ${errorText ? `<p class="field-error" role="alert">${escapeHtml(errorText)}</p>` : ""}
      </div>
      <div class="card-actions">
        <button type="button" class="btn btn-secondary" id="dlg-cancel">${escapeHtml(msg.cancelBtn)}</button>
        <button type="submit" class="btn btn-primary" id="dlg-submit">${escapeHtml(
          hadNetworkError ? msg.reportRetryBtn : msg.reportSubmitBtn,
        )}</button>
      </div>
    </form>
  `;

  openDialog(
    msg.reportDialogTitle(candidate.displayName),
    renderForm(),
    triggerEl,
    (_dialog, body) => {
      const bind = () => {
        const textarea = body.querySelector("#report-reason");
        const counter = body.querySelector("#report-counter");
        textarea.addEventListener("input", () => {
          draftReason = textarea.value;
          counter.textContent = `${draftReason.trim().length} / 500`;
        });
        body
          .querySelector("#dlg-cancel")
          .addEventListener("click", closeDialog);
        body.querySelector("#report-form").addEventListener("submit", (e) => {
          e.preventDefault();
          draftReason = textarea.value;
          const trimmed = draftReason.trim();
          if (trimmed.length === 0) {
            body.innerHTML = renderForm(msg.reportBlankError);
            bind();
            body.querySelector("#report-reason").focus();
            return;
          }
          if (trimmed.length > 500) {
            body.innerHTML = renderForm(msg.reportTooLongError);
            bind();
            body.querySelector("#report-reason").focus();
            return;
          }
          const res = service.submitReport(state.accountKey, {
            reportedMemberId: candidate.memberId,
            reason: trimmed,
            idempotencyKey,
          });
          if (!res.ok) {
            if (res.status === 0) {
              hadNetworkError = true;
              body.innerHTML = renderForm(msg.reportNetworkError);
              bind();
              body.querySelector("#dlg-submit").focus();
            } else {
              body.innerHTML = renderForm(msg.reportBlankError);
              bind();
            }
            return;
          }
          closeDialog();
          state.banner = {
            tone: "success",
            text: msg.reportSuccess(res.data.reportId),
          };
          announce(msg.reportSuccess(res.data.reportId));
          render();
        });
        textarea.focus();
      };
      bind();
    },
  );
}

function renderAccessGate(root, title, bodyText, showInterestsAction = false) {
  root.innerHTML = `
    <section class="surface-card" aria-labelledby="gate-title">
      <h1 id="gate-title" class="page-title">${escapeHtml(title)}</h1>
      <p class="page-subtitle">${escapeHtml(bodyText)}</p>
      ${
        showInterestsAction
          ? `<div class="banner-actions"><a class="btn btn-primary" href="#/account">${escapeHtml(
              m().goToInterests,
            )}</a></div>`
          : ""
      }
    </section>
  `;
}

function renderCompanionsScreen(root) {
  const msg = m();
  const acc = service.getAccountByKey(state.accountKey);
  document.title = `${msg.companionsTitle} · ${msg.brand}`;

  if (!acc) {
    renderAccessGate(root, msg.signInRequiredTitle, msg.signInRequiredBody);
    return;
  }
  if (acc.role !== "member" || acc.status !== "active") {
    renderAccessGate(root, msg.accessDeniedTitle, msg.memberOnlyBody);
    return;
  }

  const consent = service.getConsent(state.accountKey).data;
  if (
    consent.optedIn &&
    state.activeTab === "candidates" &&
    !state.candidatesLoaded &&
    !state.candidatesLoading
  ) {
    loadCandidates({ append: false });
  }
  if (
    consent.optedIn &&
    state.activeTab === "blocked" &&
    !state.blocksLoaded &&
    !state.blocksLoading
  ) {
    loadBlocks({ append: false });
  }

  const bannerHtml = state.banner
    ? `<div class="banner banner--${state.banner.tone}" role="status">${escapeHtml(state.banner.text)}</div>`
    : "";

  const missingInterestCallout = !consent.hasInterests
    ? `<div class="banner banner--warning" role="status">
         <strong>${escapeHtml(msg.missingInterestsTitle)}</strong>
         <span>${escapeHtml(msg.missingInterestsBody)}</span>
         <div class="banner-actions">
           <a href="#/account" class="btn btn-secondary">${escapeHtml(msg.goToInterests)}</a>
         </div>
       </div>`
    : "";

  const consentCardHtml = `
    <section class="surface-card" aria-labelledby="consent-heading">
      <div class="consent-row">
        <div class="consent-meta">
          <div class="consent-title-row">
            <h2 id="consent-heading" class="card-heading">${escapeHtml(msg.consentCardTitle)}</h2>
            <span class="status-chip ${consent.optedIn ? "status-chip--success" : ""}">
              ${escapeHtml(consent.optedIn ? msg.optedInChip : msg.optedOutChip)}
            </span>
          </div>
          ${
            consent.optedInAt
              ? `<p class="muted-text">${escapeHtml(msg.optedInSince)}: ${escapeHtml(
                  formatHcmTime(consent.optedInAt, state.locale),
                )}</p>`
              : ""
          }
        </div>
        <div>
          ${
            consent.optedIn
              ? `<button type="button" id="opt-out-btn" class="btn btn-secondary">${escapeHtml(msg.optOutBtn)}</button>`
              : `<button type="button" id="opt-in-btn" class="btn btn-primary" ${
                  !consent.hasInterests ? "disabled" : ""
                }>${escapeHtml(msg.optInBtn)}</button>`
          }
        </div>
      </div>
      ${missingInterestCallout}
    </section>
  `;

  let workspaceHtml = "";
  if (consent.optedIn) {
    const tabsHtml = `
      <div class="tablist" role="tablist" aria-label="${escapeHtml(msg.tabListLabel)}">
        <button
          type="button"
          role="tab"
          id="tab-candidates"
          class="tab-btn"
          aria-selected="${state.activeTab === "candidates"}"
          tabindex="${state.activeTab === "candidates" ? "0" : "-1"}"
        >${escapeHtml(msg.tabCandidates)}</button>
        <button
          type="button"
          role="tab"
          id="tab-blocked"
          class="tab-btn"
          aria-selected="${state.activeTab === "blocked"}"
          tabindex="${state.activeTab === "blocked" ? "0" : "-1"}"
        >${escapeHtml(msg.tabBlocked)}</button>
      </div>
    `;

    let panelHtml = "";
    if (state.activeTab === "candidates") {
      if (!consent.hasInterests || state.candidatesError === "interests") {
        panelHtml = "";
      } else {
        const toolbar = `
          <div class="section-bar">
            <h2 class="card-heading">${escapeHtml(msg.tabCandidates)}</h2>
            <button type="button" id="refresh-candidates-btn" class="btn btn-secondary" ${
              state.candidatesLoading ? "disabled" : ""
            }>${escapeHtml(msg.refreshBtn)}</button>
          </div>
        `;

        const recheckAlert = state.recheckDropped
          ? `<div class="banner banner--info" role="status">${escapeHtml(msg.recheckNotice)}</div>`
          : "";

        const errorBanner =
          state.candidatesError === "unavailable"
            ? `<div class="banner banner--error" role="alert">
                 <strong>${escapeHtml(msg.unavailableTitle)}</strong>
                 <span>${escapeHtml(msg.unavailableBody)}</span>
                 <div class="banner-actions">
                   <button type="button" id="retry-candidates-btn" class="btn btn-secondary">${escapeHtml(
                     msg.tryAgainBtn,
                   )}</button>
                 </div>
               </div>`
            : "";

        let listContent = "";
        if (state.candidatesLoading && state.candidates.length === 0) {
          listContent = `<div class="loading-box" role="status"><span class="spinner" aria-hidden="true"></span><span>${escapeHtml(
            msg.loadingCandidates,
          )}</span></div>`;
        } else if (
          state.candidates.length === 0 &&
          state.candidatesError !== "unavailable"
        ) {
          listContent = `<div class="surface-card">
            <strong>${escapeHtml(msg.emptyCandidatesTitle)}</strong>
            <p class="muted-text">${escapeHtml(msg.emptyCandidatesBody)}</p>
          </div>`;
        } else if (state.candidates.length > 0) {
          const cards = state.candidates
            .map(
              (c) => `
              <li class="candidate-card" data-member-id="${escapeHtml(c.memberId)}">
                <div class="candidate-main">
                  <div class="person-identity">
                    ${renderAvatar(c.displayName)}
                    <h3 class="person-name">${escapeHtml(c.displayName)}</h3>
                    <span class="status-chip status-chip--success" aria-label="${escapeHtml(
                      msg.matchScoreAria(c.displayName, c.matchScore),
                    )}">${escapeHtml(msg.matchScoreLabel(c.matchScore))}</span>
                  </div>
                  <div class="card-actions">
                    <button
                      type="button"
                      class="btn btn-secondary profile-action-btn"
                      data-member-id="${escapeHtml(c.memberId)}"
                    >${escapeHtml(msg.viewProfileBtn)}</button>
                    <button
                      type="button"
                      class="btn btn-secondary block-action-btn"
                      data-member-id="${escapeHtml(c.memberId)}"
                    >${escapeHtml(msg.blockBtn)}</button>
                    <button
                      type="button"
                      class="btn btn-secondary report-action-btn"
                      data-member-id="${escapeHtml(c.memberId)}"
                    >${escapeHtml(msg.reportBtn)}</button>
                  </div>
                </div>
              </li>
            `,
            )
            .join("");

          const loadMore = state.candidatesCursor
            ? `<button type="button" id="load-more-candidates-btn" class="btn btn-secondary btn-full" ${
                state.candidatesLoading ? "disabled" : ""
              }>${escapeHtml(
                state.candidatesLoading
                  ? msg.loadingCandidates
                  : msg.loadMoreBtn,
              )}</button>`
            : "";

          listContent = `<ul class="card-list">${cards}</ul>${loadMore}`;
        }

        panelHtml = `<div role="tabpanel" aria-labelledby="tab-candidates" class="form-stack">
          ${toolbar}
          ${recheckAlert}
          ${errorBanner}
          ${listContent}
        </div>`;
      }
    } else {
      let blocksContent = "";
      if (state.blocksLoading && state.blocks.length === 0) {
        blocksContent = `<div class="loading-box" role="status"><span class="spinner" aria-hidden="true"></span><span>${escapeHtml(
          msg.loadingBlocks,
        )}</span></div>`;
      } else if (state.blocks.length === 0) {
        blocksContent = `<div class="surface-card">
          <strong>${escapeHtml(msg.emptyBlocksTitle)}</strong>
          <p class="muted-text">${escapeHtml(msg.emptyBlocksBody)}</p>
        </div>`;
      } else {
        const cards = state.blocks
          .map(
            (b) => `
            <li class="block-card">
              <div class="person-row">
                <div class="person-identity">
                  ${renderAvatar(b.displayName)}
                  <div>
                    <h3 class="person-name">${escapeHtml(b.displayName)}</h3>
                    <p class="muted-text">${escapeHtml(msg.blockedAtLabel)}: ${escapeHtml(
                      formatHcmTime(b.blockedAt, state.locale),
                    )}</p>
                  </div>
                </div>
                <button
                  type="button"
                  class="btn btn-secondary unblock-action-btn"
                  data-member-id="${escapeHtml(b.memberId)}"
                  data-display-name="${escapeHtml(b.displayName)}"
                >${escapeHtml(msg.unblockBtn)}</button>
              </div>
            </li>
          `,
          )
          .join("");
        const loadMore = state.blocksCursor
          ? `<button type="button" id="load-more-blocks-btn" class="btn btn-secondary btn-full">${escapeHtml(
              msg.loadMoreBtn,
            )}</button>`
          : "";
        blocksContent = `<ul class="card-list">${cards}</ul>${loadMore}`;
      }

      panelHtml = `<div role="tabpanel" aria-labelledby="tab-blocked" class="form-stack">
        <div class="section-bar">
          <h2 class="card-heading">${escapeHtml(msg.tabBlocked)}</h2>
        </div>
        ${blocksContent}
      </div>`;
    }

    workspaceHtml = `${tabsHtml}${panelHtml}`;
  }

  root.innerHTML = `
    <div class="page-header">
      <h1 class="page-title">${escapeHtml(msg.companionsTitle)}</h1>
      <p class="page-subtitle">${escapeHtml(msg.companionsSubtitle)}</p>
    </div>
    ${bannerHtml}
    ${consentCardHtml}
    ${workspaceHtml}
  `;

  root.querySelector("#opt-in-btn")?.addEventListener("click", () => {
    const res = service.optIn(state.accountKey);
    if (res.ok) {
      state.banner = { tone: "success", text: msg.optInSuccess };
      state.candidatesLoaded = false;
      state.blocksLoaded = false;
      announce(msg.optInSuccess);
      render();
    }
  });

  root.querySelector("#opt-out-btn")?.addEventListener("click", () => {
    const res = service.optOut(state.accountKey);
    if (res.ok) {
      state.banner = { tone: "info", text: msg.optOutSuccess };
      state.candidates = [];
      state.candidatesCursor = null;
      state.candidatesLoaded = false;
      state.blocks = [];
      state.blocksLoaded = false;
      announce(msg.optOutSuccess);
      render();
    }
  });

  const tabBtns = Array.from(root.querySelectorAll('[role="tab"]'));
  tabBtns.forEach((btn, idx) => {
    btn.addEventListener("click", () => {
      state.activeTab = btn.id === "tab-blocked" ? "blocked" : "candidates";
      state.banner = null;
      render();
    });
    btn.addEventListener("keydown", (e) => {
      if (
        e.key !== "ArrowRight" &&
        e.key !== "ArrowLeft" &&
        e.key !== "Home" &&
        e.key !== "End"
      ) {
        return;
      }
      e.preventDefault();
      let next = idx;
      if (e.key === "ArrowRight") next = (idx + 1) % tabBtns.length;
      if (e.key === "ArrowLeft")
        next = (idx - 1 + tabBtns.length) % tabBtns.length;
      if (e.key === "Home") next = 0;
      if (e.key === "End") next = tabBtns.length - 1;
      state.activeTab =
        tabBtns[next].id === "tab-blocked" ? "blocked" : "candidates";
      render();
      root.querySelector(`#${tabBtns[next].id}`)?.focus();
    });
  });

  root
    .querySelector("#refresh-candidates-btn")
    ?.addEventListener("click", () => {
      state.banner = null;
      loadCandidates({ append: false });
    });

  root.querySelector("#retry-candidates-btn")?.addEventListener("click", () => {
    loadCandidates({ append: state.candidates.length > 0 });
  });

  root
    .querySelector("#load-more-candidates-btn")
    ?.addEventListener("click", () => {
      loadCandidates({ append: true });
    });

  root.querySelector("#load-more-blocks-btn")?.addEventListener("click", () => {
    loadBlocks({ append: true });
  });

  root.querySelectorAll(".profile-action-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const candidate = state.candidates.find(
        (c) => c.memberId === btn.dataset.memberId,
      );
      if (candidate) openProfileDialog(candidate, btn);
    });
  });

  root.querySelectorAll(".block-action-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const candidate = state.candidates.find(
        (c) => c.memberId === btn.dataset.memberId,
      );
      if (candidate) openBlockDialog(candidate, btn);
    });
  });

  root.querySelectorAll(".report-action-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const candidate = state.candidates.find(
        (c) => c.memberId === btn.dataset.memberId,
      );
      if (candidate) openReportDialog(candidate, btn);
    });
  });

  root.querySelectorAll(".unblock-action-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.dataset.memberId;
      const name = btn.dataset.displayName;
      const res = service.unblockMember(state.accountKey, id);
      if (res.ok) {
        state.blocks = state.blocks.filter((b) => b.memberId !== id);
        state.candidatesLoaded = false;
        state.banner = { tone: "success", text: msg.unblockSuccess(name) };
        announce(msg.unblockSuccess(name));
        render();
      }
    });
  });
}

function renderAccountScreen(root) {
  const msg = m();
  const acc = service.getAccountByKey(state.accountKey);
  document.title = `${msg.accountTitle} · ${msg.brand}`;

  if (!acc) {
    renderAccessGate(root, msg.signInRequiredTitle, msg.signInRequiredBody);
    return;
  }
  if (acc.role !== "member" || acc.status !== "active") {
    renderAccessGate(root, msg.accessDeniedTitle, msg.memberOnlyBody);
    return;
  }

  const touchpointText = acc.optedInAt
    ? msg.matchingTouchpointOptedIn
    : msg.matchingTouchpointOptedOut;

  const tagsHtml =
    acc.interestTags.length > 0
      ? `<ul class="tag-list">
           ${acc.interestTags
             .map(
               (tag) => `<li class="tag-pill">
                 <span>${escapeHtml(tag)}</span>
                 <button type="button" class="tag-remove" data-tag="${escapeHtml(
                   tag,
                 )}" aria-label="${escapeHtml(msg.removeTagAria(tag))}">✕</button>
               </li>`,
             )
             .join("")}
         </ul>`
      : `<p class="muted-text">${escapeHtml(msg.missingInterestsTitle)}</p>`;

  root.innerHTML = `
    <div class="page-header">
      <h1 class="page-title">${escapeHtml(msg.accountTitle)}</h1>
      <p class="page-subtitle">${escapeHtml(msg.accountSubtitle)}</p>
    </div>

    <div class="banner banner--info" role="status">
      <span>${escapeHtml(touchpointText)}</span>
      <div class="banner-actions">
        <a href="#/companions" class="btn btn-secondary">${escapeHtml(msg.goToCompanions)}</a>
      </div>
    </div>

    <section class="surface-card" aria-labelledby="interests-heading">
      <h2 id="interests-heading" class="card-heading">${escapeHtml(msg.interestsCardTitle)}</h2>
      ${tagsHtml}
      <form id="add-tag-form" class="form-row">
        <div class="field-group">
          <label for="new-tag-input" class="field-label">${escapeHtml(msg.addTagLabel)}</label>
          <input id="new-tag-input" type="text" class="text-input" maxlength="64" placeholder="${escapeHtml(
            msg.addTagPlaceholder,
          )}" />
        </div>
        <button type="submit" class="btn btn-primary">${escapeHtml(msg.addTagBtn)}</button>
        <button type="button" id="clear-tags-btn" class="btn btn-secondary">${escapeHtml(
          msg.clearTagsBtn,
        )}</button>
      </form>
    </section>
  `;

  root.querySelector("#add-tag-form").addEventListener("submit", (e) => {
    e.preventDefault();
    const input = root.querySelector("#new-tag-input");
    const val = input.value.trim();
    if (!val) return;
    if (!acc.interestTags.includes(val) && acc.interestTags.length < 20) {
      service.updateInterests(state.accountKey, [...acc.interestTags, val]);
      state.candidatesLoaded = false;
      state.candidatesError = null;
    }
    render();
  });

  root.querySelector("#clear-tags-btn").addEventListener("click", () => {
    service.updateInterests(state.accountKey, []);
    state.candidates = [];
    state.candidatesLoaded = false;
    render();
  });

  root.querySelectorAll(".tag-remove").forEach((btn) => {
    btn.addEventListener("click", () => {
      const tag = btn.dataset.tag;
      service.updateInterests(
        state.accountKey,
        acc.interestTags.filter((t) => t !== tag),
      );
      state.candidatesLoaded = false;
      render();
    });
  });
}

function renderAdminReportsScreen(root) {
  const msg = m();
  const acc = service.getAccountByKey(state.accountKey);
  document.title = `${msg.adminTitle} · ${msg.brand}`;

  if (!acc) {
    renderAccessGate(root, msg.signInRequiredTitle, msg.signInRequiredBody);
    return;
  }
  if (acc.role !== "admin" || acc.status !== "active") {
    renderAccessGate(root, msg.accessDeniedTitle, msg.adminOnlyBody);
    return;
  }

  if (!state.adminLoaded && !state.adminLoading) {
    loadAdminReports({ append: false });
  }

  const filterErrorHtml = state.adminFilterError
    ? `<p class="field-error" role="alert">${escapeHtml(state.adminFilterError)}</p>`
    : "";

  let listHtml = "";
  if (state.adminLoading && state.adminReports.length === 0) {
    listHtml = `<div class="loading-box" role="status"><span class="spinner" aria-hidden="true"></span><span>${escapeHtml(
      msg.loadingReports,
    )}</span></div>`;
  } else if (state.adminReports.length === 0) {
    listHtml = `<div class="surface-card">
      <strong>${escapeHtml(msg.emptyReportsTitle)}</strong>
      <p class="muted-text">${escapeHtml(msg.emptyReportsBody)}</p>
    </div>`;
  } else {
    const cards = state.adminReports
      .map(
        (r) => `
      <li class="report-card">
        <div class="section-bar">
          <span class="status-chip">${escapeHtml(msg.readOnlyNote)}</span>
          <span class="muted-text">${escapeHtml(msg.submittedAtLabel)}: ${escapeHtml(
            formatHcmTime(r.reportedAt, state.locale),
          )}</span>
        </div>
        <div class="report-grid">
          <div>
            <div class="report-field-label">${escapeHtml(msg.reporterLabel)}</div>
            <div><strong>${escapeHtml(r.reporter.displayName)}</strong></div>
            <div class="mono-id">${escapeHtml(r.reporter.accountId)}</div>
          </div>
          <div>
            <div class="report-field-label">${escapeHtml(msg.reportedLabel)}</div>
            <div><strong>${escapeHtml(r.reportedMember.displayName)}</strong></div>
            <div class="mono-id">${escapeHtml(r.reportedMember.accountId)}</div>
          </div>
        </div>
        <div>
          <div class="report-field-label">${escapeHtml(msg.reasonLabel)}</div>
          <p class="person-name" style="font-weight:500;font-size:0.96rem;">${escapeHtml(r.reason)}</p>
        </div>
        <div class="mono-id">${escapeHtml(msg.reportIdLabel)}: ${escapeHtml(r.reportId)}</div>
      </li>
    `,
      )
      .join("");
    const loadMore = state.adminCursor
      ? `<button type="button" id="load-more-reports-btn" class="btn btn-secondary btn-full">${escapeHtml(
          msg.loadMoreBtn,
        )}</button>`
      : "";
    listHtml = `<ul class="card-list">${cards}</ul>${loadMore}`;
  }

  root.innerHTML = `
    <div class="page-header">
      <h1 class="page-title">${escapeHtml(msg.adminTitle)}</h1>
      <p class="page-subtitle">${escapeHtml(msg.adminSubtitle)}</p>
    </div>

    <form id="admin-filter-form" class="surface-card" novalidate>
      <div class="form-row">
        <div class="field-group">
          <label for="filter-reporter" class="field-label">${escapeHtml(msg.filterReporterLabel)}</label>
          <input id="filter-reporter" type="text" class="text-input" value="${escapeHtml(
            state.adminReporterFilter,
          )}" placeholder="UUID..." />
        </div>
        <div class="field-group">
          <label for="filter-reported" class="field-label">${escapeHtml(msg.filterReportedLabel)}</label>
          <input id="filter-reported" type="text" class="text-input" value="${escapeHtml(
            state.adminReportedFilter,
          )}" placeholder="UUID..." />
        </div>
      </div>
      ${filterErrorHtml}
      <div class="banner-actions">
        <button type="submit" class="btn btn-primary">${escapeHtml(msg.applyFiltersBtn)}</button>
        <button type="button" id="clear-admin-filters" class="btn btn-secondary">${escapeHtml(
          msg.clearFiltersBtn,
        )}</button>
      </div>
    </form>

    ${listHtml}
  `;

  root.querySelector("#admin-filter-form").addEventListener("submit", (e) => {
    e.preventDefault();
    state.adminReporterFilter = root.querySelector("#filter-reporter").value;
    state.adminReportedFilter = root.querySelector("#filter-reported").value;
    state.adminLoaded = false;
    loadAdminReports({ append: false });
  });

  root.querySelector("#clear-admin-filters").addEventListener("click", () => {
    state.adminReporterFilter = "";
    state.adminReportedFilter = "";
    state.adminFilterError = null;
    state.adminLoaded = false;
    loadAdminReports({ append: false });
  });

  root
    .querySelector("#load-more-reports-btn")
    ?.addEventListener("click", () => {
      loadAdminReports({ append: true });
    });
}

function render() {
  applyThemeAndLocale();
  const route = parseRoute();
  renderHeader(route);
  const root = document.getElementById("app-root");
  if (route === "account") {
    renderAccountScreen(root);
  } else if (route === "admin-reports") {
    renderAdminReportsScreen(root);
  } else {
    renderCompanionsScreen(root);
  }
}

document.getElementById("lang-select").addEventListener("change", (e) => {
  state.locale = e.target.value;
  render();
});

document.getElementById("theme-select").addEventListener("change", (e) => {
  state.theme = e.target.value;
  render();
});

document.getElementById("proto-account").addEventListener("change", (e) => {
  state.accountKey = e.target.value || null;
  state.banner = null;
  state.candidates = [];
  state.candidatesCursor = null;
  state.candidatesLoaded = false;
  state.candidatesError = null;
  state.blocks = [];
  state.blocksCursor = null;
  state.blocksLoaded = false;
  state.adminLoaded = false;
  state.adminReports = [];
  const acc = service.getAccountByKey(state.accountKey);
  if (acc?.role === "admin") {
    navigate("#/admin/member-reports");
  } else {
    navigate("#/companions");
  }
  render();
});

document.getElementById("proto-mode").addEventListener("change", (e) => {
  service.setServerMode(e.target.value);
});

document.getElementById("proto-reset").addEventListener("click", () => {
  service.reset();
  document.getElementById("proto-mode").value = "normal";
  state.accountKey = "linh";
  document.getElementById("proto-account").value = "linh";
  state.activeTab = "candidates";
  state.banner = { tone: "info", text: m().protoResetSuccess };
  state.candidates = [];
  state.candidatesCursor = null;
  state.candidatesLoaded = false;
  state.candidatesError = null;
  state.blocks = [];
  state.blocksLoaded = false;
  state.adminReporterFilter = "";
  state.adminReportedFilter = "";
  state.adminFilterError = null;
  state.adminLoaded = false;
  navigate("#/companions");
  render();
});

document
  .getElementById("action-dialog-close")
  .addEventListener("click", closeDialog);

document.getElementById("action-dialog").addEventListener("cancel", (e) => {
  e.preventDefault();
  closeDialog();
});

window.addEventListener("hashchange", render);

document.getElementById("proto-account").value = state.accountKey;
render();
