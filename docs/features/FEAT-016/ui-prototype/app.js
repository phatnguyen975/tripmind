import { SAMPLE_IMAGES } from "./data/fixtures.js";
import { MESSAGES, formatHcmTime } from "./data/messages.js";
import { createPublishingService } from "./data/service.js";

const service = createPublishingService();

const state = {
  locale: "vi",
  theme: "system",
  accountKey: "saigon-bites",
  businessFilter: "all",
  adminFilter: "pending_review",
  composerOpen: false,
  editingPostId: null,
  draftText: "",
  draftImages: [],
  draftRevision: 1,
  draftIdempotencyKey: crypto.randomUUID(),
  formError: null,
  staleConflict: null,
  adminSelectedRevision: null,
  lightboxImages: [],
  lightboxIndex: 0,
  lastFocusedEl: null,
};

const samplePool = [
  SAMPLE_IMAGES.banhMi,
  SAMPLE_IMAGES.icedCoffee,
  SAMPLE_IMAGES.patio,
  SAMPLE_IMAGES.phoBowl,
];

function t() {
  return MESSAGES[state.locale];
}

function announce(msg) {
  const el = document.getElementById("live-region");
  el.textContent = "";
  requestAnimationFrame(() => {
    el.textContent = msg;
  });
}

function parseRoute() {
  const hash = window.location.hash.replace(/^#/, "") || "/moments";
  const parts = hash.split("/").filter(Boolean);
  if (parts[0] === "moments" && parts[1]) {
    return { name: "post-detail", postId: parts[1] };
  }
  if (parts[0] === "moments") return { name: "feed" };
  if (parts[0] === "promotions" && parts[1]) {
    return { name: "business-detail", postId: parts[1] };
  }
  if (parts[0] === "promotions") return { name: "business-list" };
  if (parts[0] === "admin" && parts[1] === "promotions" && parts[2]) {
    return { name: "admin-detail", postId: parts[2] };
  }
  if (parts[0] === "admin" && parts[1] === "promotions") {
    return { name: "admin-queue" };
  }
  return { name: "feed" };
}

function navigate(hashPath) {
  window.location.hash = hashPath;
}

function renderNav(route) {
  const nav = document.getElementById("main-nav");
  const m = t();
  const acc = service.getAccounts()[state.accountKey];

  const links = [
    {
      href: "#/moments",
      label: m.navMoments,
      active: route.name === "feed" || route.name === "post-detail",
    },
  ];
  if (acc?.role === "business" && acc.status === "active") {
    links.push({
      href: "#/promotions",
      label: m.navPromotions,
      active:
        route.name === "business-list" || route.name === "business-detail",
    });
  }
  if (acc?.role === "admin" && acc.status === "active") {
    links.push({
      href: "#/admin/promotions",
      label: m.navModeration,
      active: route.name === "admin-queue" || route.name === "admin-detail",
    });
  }

  nav.innerHTML = links
    .map(
      (l) =>
        `<a class="nav-link" href="${l.href}" ${l.active ? 'aria-current="page"' : ""}>${l.label}</a>`,
    )
    .join("");
}

function renderAccountChip() {
  const m = t();
  const chip = document.getElementById("account-chip");
  const acc = service.getAccounts()[state.accountKey];
  if (!acc) {
    chip.textContent = m.signedOut;
    return;
  }
  const statusSuffix =
    acc.status === "suspended" ? ` · ${m.accountStatus.suspended}` : "";
  chip.textContent = `${acc.displayName} (${m.roleLabels[acc.role]}${statusSuffix})`;
}

function renderGallery(images, postId) {
  if (!images || images.length === 0) return "";
  const countClass = `count-${Math.min(images.length, 4)}`;
  return `<div class="gallery-grid ${countClass}">
    ${images
      .map(
        (img, idx) =>
          `<button type="button" class="gallery-item" data-lightbox-post="${postId}" data-lightbox-idx="${idx}" aria-label="${escapeHtml(img.alt || `Image ${idx + 1}`)}">
            <img src="${img.url}" alt="${escapeHtml(img.alt || `Image ${idx + 1}`)}" />
          </button>`,
      )
      .join("")}
  </div>`;
}

function stateChipHtml(st) {
  const m = t();
  const classMap = {
    pending_review: "chip-pending",
    published: "chip-published",
    rejected: "chip-rejected",
    withdrawn: "chip-withdrawn",
    removed: "chip-removed",
  };
  return `<span class="chip ${classMap[st] || "chip-withdrawn"}">${m.states[st] || st}</span>`;
}

function escapeHtml(str) {
  return String(str ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function renderFeed(root) {
  const m = t();
  const posts = service.listPublicFeed(state.accountKey);
  document.title = `${m.feedTitle} — ${m.brand}`;

  root.innerHTML = `
    <div class="page-header">
      <div>
        <h1>${m.feedTitle}</h1>
        <p class="muted-text">${m.feedSubtitle}</p>
      </div>
    </div>
    ${
      posts.length === 0
        ? `<div class="card"><p>${m.feedEmpty}</p></div>`
        : posts
            .map((p) => {
              const text = service.extractPlainText(p.content);
              const liked = Boolean(p.viewer?.likedByMe);
              const likeTitle = liked ? m.unlikeLabel : m.likeLabel;
              return `
              <article class="card" aria-labelledby="post-h-${p.postId}">
                <div class="card-header">
                  <div class="author-row">
                    <span class="avatar-circle" aria-hidden="true">${escapeHtml(p.author.displayName[0])}</span>
                    <div>
                      <h2 class="author-name" id="post-h-${p.postId}">${escapeHtml(p.author.displayName)}</h2>
                      <div class="meta-line">${formatHcmTime(p.publishedAt, state.locale)}</div>
                    </div>
                  </div>
                  <div class="chip-row">
                    <span class="chip ${p.kind === "promotion" ? "chip-promo" : "chip-withdrawn"}">
                      ${p.kind === "promotion" ? m.promoBadge : m.momentBadge}
                    </span>
                  </div>
                </div>
                <p>${escapeHtml(text)}</p>
                ${renderGallery(p.images, p.postId)}
                <div class="action-row">
                  <button type="button" class="icon-stat-btn" data-like-id="${p.postId}" aria-pressed="${liked}" aria-label="${likeTitle} ${p.likeCount}">
                    <span aria-hidden="true">${liked ? "♥" : "♡"}</span>
                    <span>${p.likeCount}</span>
                  </button>
                  <a class="nav-link icon-stat-btn" href="#/moments/${p.postId}" aria-label="${m.commentLabel} ${p.commentCount}">
                    <span aria-hidden="true">💬</span>
                    <span>${p.commentCount}</span>
                  </a>
                </div>
              </article>`;
            })
            .join("")
    }
  `;

  bindGalleryEvents(root, posts);
  root.querySelectorAll("[data-like-id]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const res = service.toggleLike(btn.dataset.likeId, state.accountKey);
      if (!res.ok) {
        openInfoDialog(m.signIn, m.accessDeniedBody);
        return;
      }
      announce(res.likedByMe ? m.announcements.liked : m.announcements.unliked);
      render();
    });
  });
}

function renderPostDetail(root, postId) {
  const m = t();
  const res = service.getPublicPost(postId, state.accountKey);
  if (!res.ok) {
    document.title = `${m.notFoundTitle} — ${m.brand}`;
    root.innerHTML = `<div class="card"><h1>${m.notFoundTitle}</h1><p>${m.notFoundBody}</p><a class="nav-link" href="#/moments">${m.backToFeed}</a></div>`;
    return;
  }
  const p = res.data;
  const liked = Boolean(p.viewer?.likedByMe);
  document.title = `${p.author.displayName} — ${m.brand}`;

  root.innerHTML = `
    <div><a class="nav-link" href="#/moments">← ${m.backToFeed}</a></div>
    <article class="card">
      <div class="card-header">
        <div class="author-row">
          <span class="avatar-circle" aria-hidden="true">${escapeHtml(p.author.displayName[0])}</span>
          <div>
            <h1>${escapeHtml(p.author.displayName)}</h1>
            <div class="meta-line">${formatHcmTime(p.publishedAt, state.locale)}</div>
          </div>
        </div>
        <span class="chip ${p.kind === "promotion" ? "chip-promo" : "chip-withdrawn"}">
          ${p.kind === "promotion" ? m.promoBadge : m.momentBadge}
        </span>
      </div>
      <p>${escapeHtml(service.extractPlainText(p.content))}</p>
      ${renderGallery(p.images, p.postId)}
      <div class="action-row">
        <button type="button" class="icon-stat-btn" id="detail-like-btn" aria-pressed="${liked}" aria-label="${liked ? m.unlikeLabel : m.likeLabel} ${p.likeCount}">
          <span aria-hidden="true">${liked ? "♥" : "♡"}</span>
          <span>${p.likeCount}</span>
        </button>
      </div>
    </article>

    <section class="card" aria-labelledby="comments-heading">
      <h2 id="comments-heading">${m.commentLabel} (${p.commentCount})</h2>
      ${
        p.comments.length === 0
          ? `<p class="muted-text">${m.commentEmpty}</p>`
          : `<ul class="history-list">
              ${p.comments
                .map(
                  (c) => `<li class="history-item">
                    <strong>${escapeHtml(c.authorName)}</strong>
                    <span>${escapeHtml(c.text)}</span>
                    <span class="meta-line">${formatHcmTime(c.createdAt, state.locale)}</span>
                  </li>`,
                )
                .join("")}
            </ul>`
      }
      <form id="comment-form" class="proto-field">
        <label for="comment-input">${m.commentLabel}</label>
        <input id="comment-input" type="text" placeholder="${m.commentPlaceholder}" />
        <div><button type="submit" class="btn-primary">${m.commentSend}</button></div>
      </form>
    </section>
  `;

  bindGalleryEvents(root, [p]);
  document.getElementById("detail-like-btn").addEventListener("click", () => {
    const likeRes = service.toggleLike(p.postId, state.accountKey);
    if (!likeRes.ok) {
      openInfoDialog(m.signIn, m.accessDeniedBody);
      return;
    }
    announce(
      likeRes.likedByMe ? m.announcements.liked : m.announcements.unliked,
    );
    render();
  });
  document.getElementById("comment-form").addEventListener("submit", (e) => {
    e.preventDefault();
    const input = document.getElementById("comment-input");
    const cRes = service.addComment(p.postId, state.accountKey, input.value);
    if (!cRes.ok) {
      openInfoDialog(m.commentLabel, m.accessDeniedBody);
      return;
    }
    announce(m.announcements.commented);
    render();
  });
}

function renderComposerCard(isEdit) {
  const m = t();
  const len = [...state.draftText.trim()].length;
  return `
    <section class="card" aria-labelledby="composer-heading">
      <h2 id="composer-heading">${isEdit ? m.composerTitleEdit : m.composerTitleNew}</h2>
      ${
        state.staleConflict
          ? `<div class="alert-banner" role="alert">
              <strong>${m.staleConflictTitle}</strong>
              <p>${escapeHtml(service.extractPlainText(state.staleConflict.content))} (Rev ${state.staleConflict.revision})</p>
              <div><button type="button" id="rebase-btn">${m.rebaseLatest}</button></div>
            </div>`
          : ""
      }
      ${
        state.formError
          ? `<div class="alert-banner" role="alert">
              <span>${escapeHtml(state.formError)}</span>
              ${
                state.formErrorRetry
                  ? `<div><button type="button" id="retry-submit-btn">${m.retryBtn}</button></div>`
                  : ""
              }
            </div>`
          : ""
      }
      <div class="proto-field">
        <label for="promo-editor-text">${m.contentLabel}</label>
        <p class="muted-text">${m.contentHint}</p>
        <div class="editor-box">
          <div class="editor-toolbar" role="toolbar" aria-label="Formatting">
            <button type="button" data-fmt="bold">${m.toolbarBold}</button>
            <button type="button" data-fmt="italic">${m.toolbarItalic}</button>
            <button type="button" data-fmt="heading">${m.toolbarHeading}</button>
          </div>
          <textarea id="promo-editor-text" aria-describedby="promo-char-count">${escapeHtml(state.draftText)}</textarea>
        </div>
        <span id="promo-char-count" class="meta-line">${len} / 5,000</span>
      </div>

      <div class="proto-field">
        <span>${m.imagesLabel}</span>
        <div class="image-preview-list">
          ${state.draftImages
            .map(
              (img, idx) => `<div class="image-preview-card">
                <img src="${img.url}" alt="${escapeHtml(img.alt || `Photo ${idx + 1}`)}" />
                <span class="meta-line">${img.retained ? m.retainedNote : m.newImageNote}</span>
                <button type="button" data-remove-img="${idx}">${m.removeImage}</button>
              </div>`,
            )
            .join("")}
        </div>
        ${
          state.draftImages.length < 4
            ? `<div><button type="button" id="add-sample-img-btn">+ ${m.addSampleImage} (${state.draftImages.length}/4)</button></div>`
            : ""
        }
      </div>

      <div class="modal-actions">
        <button type="button" id="cancel-composer-btn">${m.cancel}</button>
        <button type="button" id="submit-composer-btn" class="btn-primary">${isEdit ? m.saveChanges : m.submitForReview}</button>
      </div>
    </section>
  `;
}

function bindComposerEvents(isEdit, postId) {
  const m = t();
  const textarea = document.getElementById("promo-editor-text");
  textarea.addEventListener("input", () => {
    state.draftText = textarea.value;
    document.getElementById("promo-char-count").textContent =
      `${[...state.draftText.trim()].length} / 5,000`;
  });

  document.querySelectorAll("[data-remove-img]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.draftImages.splice(Number(btn.dataset.removeImg), 1);
      render();
    });
  });

  const addBtn = document.getElementById("add-sample-img-btn");
  if (addBtn) {
    addBtn.addEventListener("click", () => {
      const next = samplePool[state.draftImages.length % samplePool.length];
      state.draftImages.push({
        ...next,
        imageId: crypto.randomUUID(),
        retained: false,
      });
      render();
    });
  }

  document
    .getElementById("cancel-composer-btn")
    .addEventListener("click", () => {
      state.composerOpen = false;
      state.editingPostId = null;
      state.formError = null;
      state.staleConflict = null;
      render();
    });

  const rebaseBtn = document.getElementById("rebase-btn");
  if (rebaseBtn) {
    rebaseBtn.addEventListener("click", () => {
      state.draftRevision = state.staleConflict.revision;
      state.staleConflict = null;
      state.formError = null;
      render();
    });
  }

  const submitFn = () => {
    state.formError = null;
    state.formErrorRetry = false;
    if (isEdit) {
      const res = service.editPromotion(state.accountKey, postId, {
        revision: state.draftRevision,
        text: state.draftText,
        images: state.draftImages,
      });
      if (!res.ok) {
        if (res.type === "post-revision-stale") {
          state.staleConflict = res.currentPromotion;
        } else {
          state.formError = `${res.status}: ${res.type}`;
        }
        render();
        return;
      }
      state.editingPostId = null;
      state.composerOpen = false;
      announce(m.announcements.edited);
      render();
    } else {
      const res = service.createPromotion(state.accountKey, {
        text: state.draftText,
        images: state.draftImages,
        idempotencyKey: state.draftIdempotencyKey,
      });
      if (!res.ok) {
        state.formError =
          res.type === "network-lost"
            ? "Network error — retry safely with same Idempotency-Key."
            : `${res.status}: ${res.type}`;
        state.formErrorRetry =
          res.type === "network-lost" || res.status === 503;
        render();
        return;
      }
      state.composerOpen = false;
      state.draftText = "";
      state.draftImages = [];
      state.draftIdempotencyKey = crypto.randomUUID();
      announce(m.announcements.created);
      render();
    }
  };

  document
    .getElementById("submit-composer-btn")
    .addEventListener("click", submitFn);
  const retryBtn = document.getElementById("retry-submit-btn");
  if (retryBtn) retryBtn.addEventListener("click", submitFn);
}

function renderBusinessList(root) {
  const m = t();
  const res = service.listBusinessPromotions(
    state.accountKey,
    state.businessFilter,
  );
  if (!res.ok) {
    document.title = `${m.accessDeniedTitle} — ${m.brand}`;
    root.innerHTML = `<div class="card"><h1>${m.accessDeniedTitle}</h1><p>${m.accessDeniedBody}</p></div>`;
    return;
  }
  document.title = `${m.myPromotionsTitle} — ${m.brand}`;

  const filters = [
    "all",
    "pending_review",
    "published",
    "rejected",
    "withdrawn",
    "removed",
  ];

  root.innerHTML = `
    <div class="page-header">
      <div>
        <h1>${m.myPromotionsTitle}</h1>
        <p class="muted-text">${m.myPromotionsSubtitle}</p>
      </div>
      <button type="button" class="btn-primary" id="open-create-btn">${m.createPromotionBtn}</button>
    </div>

    ${state.composerOpen ? renderComposerCard(false) : ""}

    <div class="filter-bar" role="group" aria-label="${m.filterStateLabel}">
      ${filters
        .map(
          (f) =>
            `<button type="button" class="filter-chip" data-bfilter="${f}" aria-pressed="${state.businessFilter === f}">${m.states[f]}</button>`,
        )
        .join("")}
    </div>

    ${
      res.items.length === 0
        ? `<div class="card"><p>${m.noPromotionsMatch}</p>${
            state.businessFilter !== "all"
              ? `<div><button type="button" id="clear-bfilter">${m.clearFilter}</button></div>`
              : ""
          }</div>`
        : res.items
            .map((p) => {
              const latest = p.moderationHistory[0];
              return `<article class="card">
                <div class="card-header">
                  <div>
                    <strong>${m.revisionLabel} ${p.revision}</strong>
                    <div class="meta-line">${formatHcmTime(p.submittedAt, state.locale)}</div>
                  </div>
                  ${stateChipHtml(p.state)}
                </div>
                <p>${escapeHtml(service.extractPlainText(p.content))}</p>
                ${renderGallery(p.images, p.postId)}
                ${
                  latest?.reason
                    ? `<div class="history-item"><strong>${m.decisions[latest.decision]}:</strong> ${escapeHtml(latest.reason)}</div>`
                    : ""
                }
                <div class="action-row">
                  <a class="nav-link" href="#/promotions/${p.postId}">${m.openDetail}</a>
                </div>
              </article>`;
            })
            .join("")
    }
  `;

  document.getElementById("open-create-btn").addEventListener("click", () => {
    state.composerOpen = true;
    state.editingPostId = null;
    state.formError = null;
    state.staleConflict = null;
    state.draftText = "";
    state.draftImages = [];
    state.draftIdempotencyKey = crypto.randomUUID();
    render();
  });

  if (state.composerOpen) bindComposerEvents(false, null);
  bindGalleryEvents(root, res.items);

  root.querySelectorAll("[data-bfilter]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.businessFilter = btn.dataset.bfilter;
      render();
    });
  });
  const clearBtn = document.getElementById("clear-bfilter");
  if (clearBtn) {
    clearBtn.addEventListener("click", () => {
      state.businessFilter = "all";
      render();
    });
  }
}

function renderBusinessDetail(root, postId) {
  const m = t();
  const res = service.getBusinessPromotion(state.accountKey, postId);
  if (!res.ok) {
    document.title = `${m.notFoundTitle} — ${m.brand}`;
    root.innerHTML = `<div class="card"><h1>${m.notFoundTitle}</h1><p>${m.notFoundBody}</p><a class="nav-link" href="#/promotions">${m.backToPromotions}</a></div>`;
    return;
  }
  const p = res.data;
  const editable = ["pending_review", "published", "rejected"].includes(
    p.state,
  );
  document.title = `${m.myPromotionsTitle} — ${m.brand}`;

  root.innerHTML = `
    <div><a class="nav-link" href="#/promotions">← ${m.backToPromotions}</a></div>
    <article class="card">
      <div class="card-header">
        <div>
          <h1>${m.promoBadge} · ${m.revisionLabel} ${p.revision}</h1>
          <div class="meta-line">${formatHcmTime(p.submittedAt, state.locale)}</div>
        </div>
        ${stateChipHtml(p.state)}
      </div>
      <p>${escapeHtml(service.extractPlainText(p.content))}</p>
      ${renderGallery(p.images, p.postId)}
      ${
        editable
          ? `<div class="action-row">
              <button type="button" id="b-edit-btn">${m.editBtn}</button>
              <button type="button" id="b-withdraw-btn" class="btn-danger">${m.withdrawBtn}</button>
            </div>`
          : ""
      }
    </article>

    ${state.editingPostId === p.postId ? renderComposerCard(true) : ""}

    <section class="card" aria-labelledby="b-history-heading">
      <h2 id="b-history-heading">${m.moderationHistoryTitle}</h2>
      <p class="muted-text">${m.reviewerHiddenNote}</p>
      ${
        p.moderationHistory.length === 0
          ? `<p class="muted-text">${m.noModerationHistory}</p>`
          : `<ul class="history-list">
              ${p.moderationHistory
                .map(
                  (h) => `<li class="history-item">
                    <strong>${m.decisions[h.decision]} · ${m.revisionLabel} ${h.revision}</strong>
                    ${h.reason ? `<span>${escapeHtml(h.reason)}</span>` : ""}
                    <span class="meta-line">${formatHcmTime(h.recordedAt, state.locale)}</span>
                  </li>`,
                )
                .join("")}
            </ul>`
      }
    </section>
  `;

  bindGalleryEvents(root, [p]);

  if (editable) {
    document.getElementById("b-edit-btn").addEventListener("click", () => {
      state.editingPostId = p.postId;
      state.draftRevision = p.revision;
      state.draftText = service.extractPlainText(p.content);
      state.draftImages = p.images.map((i) => ({ ...i, retained: true }));
      state.formError = null;
      state.staleConflict = null;
      render();
    });
    document.getElementById("b-withdraw-btn").addEventListener("click", () => {
      openConfirmDialog(
        m.withdrawConfirmTitle,
        m.withdrawConfirmBody,
        m.confirmWithdraw,
        () => {
          service.withdrawPromotion(state.accountKey, p.postId);
          announce(m.announcements.withdrawn);
          render();
        },
      );
    });
  }
  if (state.editingPostId === p.postId) {
    bindComposerEvents(true, p.postId);
  }
}

function renderAdminQueue(root) {
  const m = t();
  const res = service.listAdminPromotions(state.accountKey, state.adminFilter);
  if (!res.ok) {
    document.title = `${m.accessDeniedTitle} — ${m.brand}`;
    root.innerHTML = `<div class="card"><h1>${m.accessDeniedTitle}</h1><p>${m.accessDeniedBody}</p></div>`;
    return;
  }
  document.title = `${m.adminQueueTitle} — ${m.brand}`;
  const filters = [
    "pending_review",
    "published",
    "rejected",
    "withdrawn",
    "removed",
    "all",
  ];

  root.innerHTML = `
    <div class="page-header">
      <div>
        <h1>${m.adminQueueTitle}</h1>
        <p class="muted-text">${m.adminQueueSubtitle}</p>
      </div>
    </div>

    <div class="filter-bar" role="group" aria-label="${m.filterStateLabel}">
      ${filters
        .map(
          (f) =>
            `<button type="button" class="filter-chip" data-afilter="${f}" aria-pressed="${state.adminFilter === f}">${m.states[f]}</button>`,
        )
        .join("")}
    </div>

    ${
      res.items.length === 0
        ? `<div class="card"><p>${m.noPromotionsMatch}</p></div>`
        : res.items
            .map((p) => {
              const latestRev = p.revisions[0];
              return `<article class="card">
                <div class="card-header">
                  <div>
                    <strong>${escapeHtml(p.author.displayName)}</strong>
                    <div class="meta-line">${m.accountStatus[p.author.status]} · ${m.revisionLabel} ${p.revision} · ${formatHcmTime(p.createdAt, state.locale)}</div>
                  </div>
                  ${stateChipHtml(p.state)}
                </div>
                <p>${escapeHtml(service.extractPlainText(latestRev.content))}</p>
                ${renderGallery(latestRev.images, p.postId)}
                <div class="action-row">
                  <a class="nav-link" href="#/admin/promotions/${p.postId}">${m.openDetail}</a>
                </div>
              </article>`;
            })
            .join("")
    }
  `;

  bindGalleryEvents(
    root,
    res.items.map((p) => ({ postId: p.postId, images: p.revisions[0].images })),
  );
  root.querySelectorAll("[data-afilter]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.adminFilter = btn.dataset.afilter;
      render();
    });
  });
}

function renderAdminDetail(root, postId) {
  const m = t();
  const res = service.getAdminPromotion(state.accountKey, postId);
  if (!res.ok) {
    document.title = `${m.notFoundTitle} — ${m.brand}`;
    root.innerHTML = `<div class="card"><h1>${m.notFoundTitle}</h1><p>${m.notFoundBody}</p><a class="nav-link" href="#/admin/promotions">${m.backToModeration}</a></div>`;
    return;
  }
  const p = res.data;
  const activeRevNo =
    state.adminSelectedRevision &&
    p.revisions.some((r) => r.revision === state.adminSelectedRevision)
      ? state.adminSelectedRevision
      : p.revision;
  const shownRev = p.revisions.find((r) => r.revision === activeRevNo);
  const ownerSuspended = p.author.status === "suspended";
  document.title = `${p.author.displayName} — ${m.brand}`;

  root.innerHTML = `
    <div><a class="nav-link" href="#/admin/promotions">← ${m.backToModeration}</a></div>
    <article class="card">
      <div class="card-header">
        <div>
          <h1>${escapeHtml(p.author.displayName)}</h1>
          <div class="meta-line">${m.accountStatus[p.author.status]} · ${m.revisionLabel} ${p.revision}</div>
        </div>
        ${stateChipHtml(p.state)}
      </div>

      ${
        ownerSuspended && p.state === "pending_review"
          ? `<div class="warning-banner">${m.suspendedApproveWarning}</div>`
          : ""
      }

      <div class="chip-row" role="group" aria-label="${m.revisionsTitle}">
        ${p.revisions
          .map(
            (r) =>
              `<button type="button" class="filter-chip" data-rev-tab="${r.revision}" aria-pressed="${r.revision === activeRevNo}">${m.revisionLabel} ${r.revision}</button>`,
          )
          .join("")}
      </div>

      <p>${escapeHtml(service.extractPlainText(shownRev.content))}</p>
      ${renderGallery(shownRev.images, `${p.postId}-r${shownRev.revision}`)}

      <div class="action-row">
        ${
          p.state === "pending_review"
            ? `<button type="button" class="btn-primary" id="admin-approve-btn" ${ownerSuspended ? "disabled" : ""}>${m.approveBtn}</button>
               <button type="button" class="btn-danger" id="admin-reject-btn">${m.rejectBtn}</button>`
            : ""
        }
        ${
          p.state === "published"
            ? `<button type="button" class="btn-danger" id="admin-remove-btn">${m.removeBtn}</button>`
            : ""
        }
      </div>
    </article>

    <section class="card" aria-labelledby="admin-history-heading">
      <h2 id="admin-history-heading">${m.moderationHistoryTitle}</h2>
      ${
        p.moderationHistory.length === 0
          ? `<p class="muted-text">${m.noModerationHistory}</p>`
          : `<ul class="history-list">
              ${p.moderationHistory
                .map(
                  (h) => `<li class="history-item">
                    <strong>${m.decisions[h.decision]} · ${m.revisionLabel} ${h.revision}</strong>
                    ${h.reason ? `<span>${escapeHtml(h.reason)}</span>` : ""}
                    <span class="meta-line">${escapeHtml(h.actedBy.displayName)} (${escapeHtml(h.actedBy.email)}) · ${formatHcmTime(h.recordedAt, state.locale)}</span>
                  </li>`,
                )
                .join("")}
            </ul>`
      }
    </section>
  `;

  bindGalleryEvents(root, [
    { postId: `${p.postId}-r${shownRev.revision}`, images: shownRev.images },
  ]);

  root.querySelectorAll("[data-rev-tab]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.adminSelectedRevision = Number(btn.dataset.revTab);
      render();
    });
  });

  const approveBtn = document.getElementById("admin-approve-btn");
  if (approveBtn) {
    approveBtn.addEventListener("click", () => {
      openModerationDialog("approve", p);
    });
  }
  const rejectBtn = document.getElementById("admin-reject-btn");
  if (rejectBtn) {
    rejectBtn.addEventListener("click", () => {
      openModerationDialog("reject", p);
    });
  }
  const removeBtn = document.getElementById("admin-remove-btn");
  if (removeBtn) {
    removeBtn.addEventListener("click", () => {
      openModerationDialog("remove", p);
    });
  }
}

function bindGalleryEvents(root, items) {
  root.querySelectorAll("[data-lightbox-post]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const target = items.find((i) => i.postId === btn.dataset.lightboxPost);
      if (!target) return;
      state.lightboxImages = target.images;
      state.lightboxIndex = Number(btn.dataset.lightboxIdx);
      state.lastFocusedEl = btn;
      openLightbox();
    });
  });
}

function openLightbox() {
  const dlg = document.getElementById("lightbox-dialog");
  updateLightbox();
  dlg.showModal();
}

function updateLightbox() {
  const m = t();
  const img = state.lightboxImages[state.lightboxIndex];
  document.getElementById("lightbox-title").textContent = m.lightboxTitle;
  const el = document.getElementById("lightbox-img");
  el.src = img.url;
  el.alt = img.alt || m.lightboxTitle;
  document.getElementById("lightbox-counter").textContent =
    `${state.lightboxIndex + 1} / ${state.lightboxImages.length}`;
  document.getElementById("lightbox-prev").textContent = m.lightboxPrev;
  document.getElementById("lightbox-next").textContent = m.lightboxNext;
  document
    .getElementById("lightbox-close")
    .setAttribute("aria-label", m.lightboxClose);
}

function openConfirmDialog(title, body, confirmLabel, onConfirm) {
  const m = t();
  const dlg = document.getElementById("action-dialog");
  state.lastFocusedEl = document.activeElement;
  document.getElementById("action-dialog-title").textContent = title;
  document.getElementById("action-dialog-body").innerHTML = `
    <p>${escapeHtml(body)}</p>
    <div class="modal-actions">
      <button type="button" id="dlg-cancel">${m.cancel}</button>
      <button type="button" id="dlg-confirm" class="btn-danger">${confirmLabel}</button>
    </div>
  `;
  document
    .getElementById("dlg-cancel")
    .addEventListener("click", () => dlg.close());
  document.getElementById("dlg-confirm").addEventListener("click", () => {
    dlg.close();
    onConfirm();
  });
  dlg.showModal();
}

function openInfoDialog(title, body) {
  const m = t();
  const dlg = document.getElementById("action-dialog");
  state.lastFocusedEl = document.activeElement;
  document.getElementById("action-dialog-title").textContent = title;
  document.getElementById("action-dialog-body").innerHTML = `
    <p>${escapeHtml(body)}</p>
    <div class="modal-actions">
      <button type="button" id="dlg-ok" class="btn-primary">${m.confirmAction}</button>
    </div>
  `;
  document
    .getElementById("dlg-ok")
    .addEventListener("click", () => dlg.close());
  dlg.showModal();
}

function openModerationDialog(action, promo) {
  const m = t();
  const dlg = document.getElementById("action-dialog");
  state.lastFocusedEl = document.activeElement;
  const required = action !== "approve";
  const titles = {
    approve: m.approveBtn,
    reject: m.rejectBtn,
    remove: m.removeBtn,
  };
  document.getElementById("action-dialog-title").textContent =
    `${titles[action]} · ${m.revisionLabel} ${promo.revision}`;
  document.getElementById("action-dialog-body").innerHTML = `
    <form id="mod-form" class="proto-field">
      <label for="mod-reason">${m.reasonLabel}</label>
      <span class="meta-line">${required ? m.reasonRequiredHint : m.reasonOptionalHint}</span>
      <textarea id="mod-reason" maxlength="500"></textarea>
      <div id="mod-error" class="alert-banner" role="alert" hidden></div>
      <div class="modal-actions">
        <button type="button" id="mod-cancel">${m.cancel}</button>
        <button type="submit" class="${action === "approve" ? "btn-primary" : "btn-danger"}">${titles[action]}</button>
      </div>
    </form>
  `;
  document
    .getElementById("mod-cancel")
    .addEventListener("click", () => dlg.close());
  document.getElementById("mod-form").addEventListener("submit", (e) => {
    e.preventDefault();
    const reason = document.getElementById("mod-reason").value;
    const modRes = service.moderatePromotion(state.accountKey, promo.postId, {
      action,
      revision: promo.revision,
      reason,
    });
    if (!modRes.ok) {
      const errEl = document.getElementById("mod-error");
      errEl.hidden = false;
      errEl.textContent = `${modRes.status}: ${modRes.type}`;
      return;
    }
    dlg.close();
    announce(
      action === "approve"
        ? m.announcements.approved
        : action === "reject"
          ? m.announcements.rejected
          : m.announcements.removed,
    );
    render();
  });
  dlg.showModal();
}

function applyLocaleAndTheme() {
  const m = t();
  document.documentElement.lang = state.locale;
  document.documentElement.dataset.theme = state.theme;
  document.getElementById("skip-link").textContent = m.skipToContent;
  document.getElementById("main-nav").setAttribute("aria-label", m.mainNav);
  document
    .getElementById("lang-select")
    .setAttribute("aria-label", m.languageLabel);
  document
    .getElementById("theme-select")
    .setAttribute("aria-label", m.themeLabel);
  document.getElementById("proto-summary").textContent = m.prototypeTitle;
  document.getElementById("proto-account-label").textContent =
    m.prototypeAccount;
  document.getElementById("proto-mode-label").textContent = m.prototypeMode;
  document.getElementById("proto-reset").textContent = m.resetPrototype;
  const saigonStatus = service.getAccounts()["saigon-bites"].status;
  document.getElementById("proto-toggle-suspend").textContent =
    saigonStatus === "active" ? m.suspendSaigonBites : m.reactivateSaigonBites;
}

function render() {
  applyLocaleAndTheme();
  const route = parseRoute();
  renderNav(route);
  renderAccountChip();
  const root = document.getElementById("app-root");

  if (route.name === "feed") renderFeed(root);
  else if (route.name === "post-detail") renderPostDetail(root, route.postId);
  else if (route.name === "business-list") renderBusinessList(root);
  else if (route.name === "business-detail")
    renderBusinessDetail(root, route.postId);
  else if (route.name === "admin-queue") renderAdminQueue(root);
  else if (route.name === "admin-detail") renderAdminDetail(root, route.postId);
}

// Global bindings
window.addEventListener("hashchange", render);

document.getElementById("lang-select").addEventListener("change", (e) => {
  state.locale = e.target.value;
  render();
});

document.getElementById("theme-select").addEventListener("change", (e) => {
  state.theme = e.target.value;
  render();
});

document.getElementById("proto-account").value = state.accountKey;
document.getElementById("proto-account").addEventListener("change", (e) => {
  state.accountKey = e.target.value;
  state.composerOpen = false;
  state.editingPostId = null;
  render();
});

document.getElementById("proto-mode").addEventListener("change", (e) => {
  service.setServerMode(e.target.value);
});

document
  .getElementById("proto-toggle-suspend")
  .addEventListener("click", () => {
    service.toggleBusinessSuspension("saigon-bites");
    render();
  });

document.getElementById("proto-reset").addEventListener("click", () => {
  service.reset();
  state.accountKey = "saigon-bites";
  state.businessFilter = "all";
  state.adminFilter = "pending_review";
  state.composerOpen = false;
  state.editingPostId = null;
  state.formError = null;
  state.staleConflict = null;
  document.getElementById("proto-account").value = state.accountKey;
  document.getElementById("proto-mode").value = "normal";
  announce(t().announcements.reset);
  navigate("#/moments");
  render();
});

// Lightbox & Dialog controls
document.getElementById("lightbox-close").addEventListener("click", () => {
  document.getElementById("lightbox-dialog").close();
});
document.getElementById("lightbox-prev").addEventListener("click", () => {
  state.lightboxIndex =
    (state.lightboxIndex - 1 + state.lightboxImages.length) %
    state.lightboxImages.length;
  updateLightbox();
});
document.getElementById("lightbox-next").addEventListener("click", () => {
  state.lightboxIndex = (state.lightboxIndex + 1) % state.lightboxImages.length;
  updateLightbox();
});
document.getElementById("lightbox-dialog").addEventListener("keydown", (e) => {
  if (e.key === "ArrowLeft") document.getElementById("lightbox-prev").click();
  if (e.key === "ArrowRight") document.getElementById("lightbox-next").click();
});
document.getElementById("lightbox-dialog").addEventListener("close", () => {
  state.lastFocusedEl?.focus();
});

document.getElementById("action-dialog-close").addEventListener("click", () => {
  document.getElementById("action-dialog").close();
});
document.getElementById("action-dialog").addEventListener("close", () => {
  state.lastFocusedEl?.focus();
});

render();
