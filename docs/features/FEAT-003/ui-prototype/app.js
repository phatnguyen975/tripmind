// FEAT-003 UI prototype: travel groups, invitation links and spending limits.
// Design-time demonstration only. The simulated service lives in data/service.js.
import { messages } from "./data/messages.js";
import { createService } from "./data/service.js";
import { ACTORS, REVOKED_TOKEN, UNKNOWN_TOKEN } from "./data/fixtures.js";

const SAIGON = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
const PENDING = "tripmind-pending-invitation";
const service = createService();
const main = document.querySelector("#main");
const announcer = document.querySelector("#announcer");
const dialog = document.querySelector("#dialog");

let locale = localStorage.getItem("tripmind-locale") === "en" ? "en" : "vi";
let actorName = sessionStorage.getItem("feat003-actor") ?? "Linh";
let flash = null;
let firstRender = true;
let lastTrigger = null;

// ---------- Helpers ----------

const t = (key, values = {}) =>
  (messages[locale][key] ?? key).replace(
    /\{(\w+)\}/g,
    (_, k) => values[k] ?? "",
  );
const esc = (value) =>
  String(value).replace(
    /[&<>"']/g,
    (c) =>
      ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[
        c
      ],
  );
const localeTag = () => (locale === "vi" ? "vi-VN" : "en-US");
const money = (value) =>
  new Intl.NumberFormat(localeTag(), {
    style: "currency",
    currency: "VND",
    maximumFractionDigits: 0,
  }).format(value);
const dateTime = (iso) =>
  new Intl.DateTimeFormat(localeTag(), {
    dateStyle: "medium",
    timeStyle: "short",
    timeZone: "Asia/Ho_Chi_Minh",
  }).format(new Date(iso));
const icon = (paths) =>
  `<svg class="icon" aria-hidden="true" viewBox="0 0 24 24">${paths}</svg>`;
const CHECK = icon('<path d="M20 6 9 17l-5-5" />');
const PLUS = icon('<path d="M12 5v14M5 12h14" />');
const LINK = icon(
  '<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71" /><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71" />',
);
const BACK = icon('<path d="m15 18-6-6 6-6" />');

function announce(message) {
  announcer.textContent = "";
  requestAnimationFrame(() => (announcer.textContent = message));
}
const actorId = () => (actorName ? service.accountId(actorName) : null);
const api = (name, ...args) => service.call(name, actorId(), ...args);
const isMemberSession = () => {
  const account = actorId() && service.account(actorId());
  return Boolean(
    account && account.role === "member" && account.status === "active",
  );
};
function parseAmount(text) {
  const digits = String(text).replace(/[\s.,₫]/g, "");
  if (!/^\d+$/.test(digits)) return Number.NaN;
  return Number(digits);
}
const validAmount = (v) =>
  Number.isInteger(v) && v >= 1000 && v <= 1_000_000_000;

function setTitle(title) {
  document.title = `${title} · TripMind`;
}
function focusHeading() {
  if (firstRender) return;
  const h1 = main.querySelector("h1");
  if (h1) {
    h1.tabIndex = -1;
    h1.focus();
  }
}
function flashHTML() {
  if (!flash) return "";
  const html = `<p class="feedback success" role="status">${esc(flash)}</p>`;
  flash = null;
  return html;
}

// ---------- Shared views ----------

function messageView({ title, copy, actions = "", kind = "" }) {
  setTitle(title);
  main.innerHTML = `
    <div class="narrow">
      <h1>${esc(title)}</h1>
      <div class="panel ${kind}"><p>${esc(copy)}</p>${actions ? `<div class="actions">${actions}</div>` : ""}</div>
    </div>`;
  focusHeading();
}
const signInLink = () =>
  `<a class="button primary" href="#/signin">${esc(t("signIn"))}</a>`;
const groupsLink = () =>
  `<a class="button" href="#/groups">${esc(t("goGroups"))}</a>`;

function loadingView(label) {
  main.innerHTML = `<p class="feedback loading" role="status"><span class="spinner" aria-hidden="true"></span>${esc(label)}</p>`;
}

// Maps a problem response shared by every page to a full-page state.
function problemView(response, retry) {
  const type = response.body?.type ?? "";
  if (response.status === 401)
    return messageView({
      title: t("signedOutTitle"),
      copy: t("signedOutCopy"),
      actions: signInLink(),
    });
  if (type.endsWith("access-denied"))
    return messageView({
      title: t("ineligibleTitle"),
      copy: t("ineligibleCopy"),
    });
  if (type.endsWith("group-not-found"))
    return messageView({
      title: t("notFoundTitle"),
      copy: t("notFoundCopy"),
      actions: groupsLink(),
    });
  messageView({
    title: t("errorTitle"),
    copy: t("errorCopy"),
    kind: "is-error",
    actions: `<button class="primary" id="retry">${esc(t("tryAgain"))}</button>`,
  });
  main.querySelector("#retry").addEventListener("click", retry);
}

// ---------- Groups list ----------

let listState = { items: [], nextCursor: null };

async function groupsPage() {
  setTitle(t("groupsTitle"));
  if (!actorName) return problemView({ status: 401 });
  loadingView(t("loading"));
  const response = await api("listMyGroups", {});
  if (response.status !== 200) return problemView(response, groupsPage);
  listState = response.body;
  renderGroups();
  focusHeading();
}

function groupCard(group) {
  return `<li class="group-card">
    <a href="#/groups/${group.groupId}">${esc(group.name)}</a>
    <span class="meta">${esc(t("memberCount", { count: group.memberCount }))}</span>
    ${group.isOrganizer ? `<span class="chip">${esc(t("organizerChip"))}</span>` : ""}
  </li>`;
}

function renderGroups() {
  const { items, nextCursor } = listState;
  const create = `<button class="primary icon-label" id="create">${PLUS}${esc(t("createGroup"))}</button>`;
  const body = items.length
    ? `<ul class="group-list" id="group-list">${items.map(groupCard).join("")}</ul>
       <div id="more-area">${nextCursor ? `<button id="more">${esc(t("showMore"))}</button>` : `<p class="muted">${esc(t("allShown"))}</p>`}</div>`
    : `<div class="panel empty"><h2>${esc(t("emptyGroupsTitle"))}</h2><p>${esc(t("emptyGroupsCopy"))}</p></div>`;
  main.innerHTML = `
    ${flashHTML()}
    <div class="page-head">
      <div><h1>${esc(t("groupsTitle"))}</h1><p class="intro">${esc(t("groupsIntro"))}</p></div>
      ${create}
    </div>
    ${body}`;
  main
    .querySelector("#create")
    .addEventListener("click", (e) => openCreateDialog(e.currentTarget));
  main.querySelector("#more")?.addEventListener("click", loadMore);
}

async function loadMore(event) {
  const button = event.currentTarget;
  button.disabled = true;
  button.textContent = t("loading");
  const response = await api("listMyGroups", { cursor: listState.nextCursor });
  if (response.status !== 200) {
    button.disabled = false;
    button.textContent = t("showMore");
    main
      .querySelector("#more-area")
      .insertAdjacentHTML(
        "beforeend",
        `<p class="feedback error" role="alert">${esc(t("errorCopy"))}</p>`,
      );
    return;
  }
  const before = listState.items.length;
  listState = {
    items: [...listState.items, ...response.body.items],
    nextCursor: response.body.nextCursor,
  };
  renderGroups();
  main.querySelectorAll("#group-list a")[before]?.focus();
  announce(t("groupsLoaded", { count: response.body.items.length }));
}

// ---------- Dialogs ----------

function openDialog(html, trigger) {
  // Reusing an open dialog replaces its content without closing it.
  if (!dialog.open) lastTrigger = trigger ?? document.activeElement;
  dialog.innerHTML = html;
  if (!dialog.open) dialog.showModal();
  dialog
    .querySelector("[data-close]")
    ?.addEventListener("click", () => dialog.close());
  const first = dialog.querySelector(
    "input:not([type=radio]), input[type=radio]:checked, textarea, [data-autofocus]",
  );
  (first ?? dialog.querySelector("button"))?.focus();
}
dialog.addEventListener("close", () => {
  dialog.innerHTML = "";
  if (lastTrigger?.isConnected) lastTrigger.focus();
  else main.querySelector("h1")?.focus();
});

const dialogHead = (title) => `
  <div class="dialog-head">
    <h2 id="dialog-title">${esc(title)}</h2>
    <button type="button" class="icon-button close" data-close aria-label="${esc(t("close"))}">${icon('<path d="M18 6 6 18M6 6l12 12" />')}</button>
  </div>`;

function fieldHTML({ id, label, hint, value = "", inputmode, counter }) {
  return `<div class="field">
    <label for="${id}">${esc(label)} <span class="req">(${esc(t("required"))})</span></label>
    <p class="hint" id="${id}-hint">${esc(hint)}</p>
    <input id="${id}" name="${id}" value="${esc(value)}" autocomplete="off" required
      aria-describedby="${id}-hint ${id}-error${counter ? ` ${id}-count` : ""}" ${inputmode ? `inputmode="${inputmode}"` : ""} />
    ${counter ? `<p class="hint counter" id="${id}-count" aria-live="off"></p>` : ""}
    <p class="field-error" id="${id}-error"></p>
  </div>`;
}

function setFieldError(form, id, message) {
  const input = form.querySelector(`#${id}`);
  form.querySelector(`#${id}-error`).textContent = message ?? "";
  if (message) input.setAttribute("aria-invalid", "true");
  else input.removeAttribute("aria-invalid");
}

function wireNameCounter(form) {
  const input = form.querySelector("#name");
  const count = form.querySelector("#name-count");
  const update = () =>
    (count.textContent = t("nameCount", { count: input.value.trim().length }));
  input.addEventListener("input", update);
  update();
}

function wireAmountPreview(form) {
  const input = form.querySelector("#amount");
  const preview = form.querySelector("#amount-preview");
  const update = () => {
    const value = parseAmount(input.value);
    preview.textContent = validAmount(value)
      ? t("amountPreview", { amount: money(value) })
      : "";
  };
  input.addEventListener("input", update);
  update();
}

// Applies a 422 problem's field errors, using the JSON Pointer to find the field.
function applyProblem(form, response, fieldFor) {
  if (response.status === 422) {
    for (const error of response.body.errors ?? [])
      setFieldError(form, fieldFor[error.pointer] ?? "name", error.message);
    form.querySelector("[aria-invalid=true]")?.focus();
    return;
  }
  const type = response.body?.type ?? "";
  const text = type.endsWith("organizer-required")
    ? t("forbiddenOrganizer")
    : t("errorCopy");
  form.querySelector(".form-feedback").innerHTML =
    `<p class="feedback error" role="alert">${esc(text)}</p>`;
}

async function submitting(form, work) {
  const buttons = form.querySelectorAll("button");
  const submit = form.querySelector("[type=submit]");
  const label = submit.textContent;
  buttons.forEach((b) => (b.disabled = true));
  submit.textContent = t("saving");
  form.querySelector(".form-feedback").innerHTML = "";
  try {
    await work();
  } finally {
    if (form.isConnected) {
      buttons.forEach((b) => (b.disabled = false));
      submit.textContent = label;
    }
  }
}

function openNameDialog({ trigger, title, submitLabel, value, onSubmit }) {
  openDialog(
    `${dialogHead(title)}
    <form novalidate>
      ${fieldHTML({ id: "name", label: t("groupName"), hint: t("groupNameHint"), value, counter: true })}
      <div class="form-feedback"></div>
      <div class="dialog-actions">
        <button type="button" data-close>${esc(t("cancel"))}</button>
        <button type="submit" class="primary">${esc(submitLabel)}</button>
      </div>
    </form>`,
    trigger,
  );
  const form = dialog.querySelector("form");
  dialog
    .querySelectorAll("[data-close]")
    .forEach((b) => b.addEventListener("click", () => dialog.close()));
  wireNameCounter(form);
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const name = form.querySelector("#name").value;
    const trimmed = name.trim();
    if (trimmed.length < 1 || trimmed.length > 60) {
      setFieldError(form, "name", t("errName"));
      form.querySelector("#name").focus();
      return;
    }
    setFieldError(form, "name", "");
    submitting(form, () => onSubmit(form, name));
  });
}

function openCreateDialog(trigger) {
  openNameDialog({
    trigger,
    title: t("createTitle"),
    submitLabel: t("createSubmit"),
    value: "",
    async onSubmit(form, name) {
      const response = await api("createGroup", { name });
      if (response.status !== 201)
        return applyProblem(form, response, { "/name": "name" });
      flash = t("created", { name: response.body.name });
      lastTrigger = null;
      dialog.close();
      location.hash = `#/groups/${response.body.groupId}`;
      announce(flash);
    },
  });
}

function openAmountDialog({
  trigger,
  title,
  hint,
  value,
  onSave,
  removeLabel,
  onRemove,
}) {
  openDialog(
    `${dialogHead(title)}
    <form novalidate>
      ${fieldHTML({ id: "amount", label: t("amount"), hint, value: value ?? "", inputmode: "numeric" })}
      <p class="hint" id="amount-preview" aria-live="polite"></p>
      <div class="form-feedback"></div>
      <div class="dialog-actions">
        ${removeLabel ? `<button type="button" class="destructive" id="remove">${esc(removeLabel)}</button>` : ""}
        <button type="button" data-close>${esc(t("cancel"))}</button>
        <button type="submit" class="primary">${esc(t("save"))}</button>
      </div>
    </form>`,
    trigger,
  );
  const form = dialog.querySelector("form");
  dialog
    .querySelectorAll("[data-close]")
    .forEach((b) => b.addEventListener("click", () => dialog.close()));
  wireAmountPreview(form);
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const amount = parseAmount(form.querySelector("#amount").value);
    if (!validAmount(amount)) {
      setFieldError(form, "amount", t("errAmount"));
      form.querySelector("#amount").focus();
      return;
    }
    setFieldError(form, "amount", "");
    submitting(form, () => onSave(form, amount));
  });
  form
    .querySelector("#remove")
    ?.addEventListener("click", () => submitting(form, () => onRemove(form)));
}

// ---------- Group details ----------

async function groupPage(groupId) {
  if (!actorName) return problemView({ status: 401 });
  loadingView(t("loading"));
  const [group, trip] = await Promise.all([
    api("getGroup", groupId),
    api("getGroupTripParticipants", groupId),
  ]);
  if (group.status !== 200) return problemView(group, () => groupPage(groupId));
  if (trip.status !== 200) return problemView(trip, () => groupPage(groupId));
  let invitation = null;
  if (group.body.isOrganizer) {
    invitation = await api("getGroupInvitationStatus", groupId);
    if (invitation.status !== 200)
      return problemView(invitation, () => groupPage(groupId));
  }
  renderGroup(group.body, trip.body, invitation?.body ?? null);
  focusHeading();
}

function limitValue(value, emptyLabel) {
  return value === null
    ? `<span class="muted">${esc(emptyLabel)}</span>`
    : `<strong>${esc(money(value))}</strong>`;
}

function renderGroup(group, trip, invitation) {
  setTitle(group.name);
  const me = actorId();
  const { limits } = group;
  const organizer = group.isOrganizer;

  const members = group.members
    .map(
      (m) => `<li>
        <span class="name">${esc(m.displayName)}${m.memberId === me ? ` <span class="muted">(${esc(t("you"))})</span>` : ""}</span>
        ${m.isOrganizer ? `<span class="chip">${esc(t("organizerChip"))}</span>` : ""}
        ${m.availableForTrips ? "" : `<span class="chip pending">${esc(t("unavailableChip"))}</span>`}
      </li>`,
    )
    .join("");

  const eligible = trip.eligibleParticipants
    .map(
      (
        p,
      ) => `<li><span class="selected">${CHECK}<span class="sr-only">${esc(t("selectedByDefault"))}: </span></span>
        <span class="name">${esc(p.displayName)}</span>
        ${p.isOrganizer ? `<span class="chip">${esc(t("organizerChip"))}</span>` : ""}
        <span class="muted small" aria-hidden="true">${esc(t("selectedByDefault"))}</span></li>`,
    )
    .join("");
  const unavailable = trip.unavailableMembers.length
    ? `<ul class="plain">${trip.unavailableMembers.map((m) => `<li><span class="name">${esc(m.displayName)}</span> <span class="chip pending">${esc(t("unavailableChip"))}</span></li>`).join("")}</ul>`
    : `<p class="muted">${esc(t("noneUnavailable"))}</p>`;

  const invitationPanel = organizer
    ? `<section class="panel" aria-labelledby="invite-title">
        <h2 id="invite-title">${esc(t("inviteTitle"))}</h2>
        <p id="invite-status">${esc(invitation.live ? t("inviteLive", { date: dateTime(invitation.expiresAt) }) : t("inviteNone"))}</p>
        <p class="hint">${esc(t("inviteHint"))}</p>
        <div class="actions">
          <button class="${invitation.live ? "" : "primary "}icon-label" id="issue">${LINK}${esc(invitation.live ? t("replaceLink") : t("createLink"))}</button>
          ${invitation.live ? `<button class="destructive" id="revoke">${esc(t("revokeLink"))}</button>` : ""}
        </div>
      </section>`
    : "";

  main.innerHTML = `
    ${flashHTML()}
    <a class="back icon-label" href="#/groups">${BACK}${esc(t("groupsTitle"))}</a>
    <div class="page-head">
      <div>
        <h1>${esc(group.name)}</h1>
        <p class="meta">${esc(t("memberCount", { count: group.memberCount }))}
          ${organizer ? `<span class="chip">${esc(t("organizerChip"))}</span>` : ""}</p>
      </div>
      ${organizer ? `<button id="rename">${esc(t("rename"))}</button>` : ""}
    </div>
    <div class="group-layout">
      <div class="column">
        <section class="panel" aria-labelledby="trip-title">
          <h2 id="trip-title">${esc(t("tripTitle"))}</h2>
          <p class="hint">${esc(t("tripIntro"))}</p>
          <ul class="plain participants">${eligible}</ul>
          <h3>${esc(t("unavailableTitle"))}</h3>
          ${unavailable}
          <p class="trip-limits">${esc(
            t("tripLimits", {
              budget:
                trip.limits.groupBudgetVnd === null
                  ? t("tripNoBudget")
                  : money(trip.limits.groupBudgetVnd),
              cap:
                trip.limits.effectiveCapVnd === null
                  ? t("tripNoCap")
                  : money(trip.limits.effectiveCapVnd),
            }),
          )}</p>
        </section>
        <section class="panel" aria-labelledby="members-title">
          <h2 id="members-title">${esc(t("membersTitle"))}</h2>
          <ul class="plain members">${members}</ul>
        </section>
      </div>
      <div class="column">
        <section class="panel" aria-labelledby="limits-title">
          <h2 id="limits-title">${esc(t("limitsTitle"))}</h2>
          <dl class="limits">
            <div>
              <dt>${esc(t("groupBudget"))}</dt>
              <dd id="budget-value">${limitValue(limits.groupBudgetVnd, t("budgetNotSet"))}</dd>
              ${organizer ? `<dd><button id="budget">${esc(limits.groupBudgetVnd === null ? t("setBudget") : t("changeBudget"))}</button></dd>` : ""}
            </div>
            <div>
              <dt>${esc(t("myCap"))}</dt>
              <dd id="cap-value">${limitValue(limits.myCapVnd, t("capNotSet"))}</dd>
              <dd><button id="cap">${esc(limits.myCapVnd === null ? t("setCap") : t("changeCap"))}</button></dd>
            </div>
            <div>
              <dt>${esc(t("effectiveCap"))}</dt>
              <dd id="effective-value">${limitValue(limits.effectiveCapVnd, t("effectiveNone"))}</dd>
              <dd class="hint">${esc(t("effectiveNote"))}</dd>
            </div>
          </dl>
        </section>
        ${invitationPanel}
      </div>
    </div>`;

  const refresh = (message) => {
    flash = message;
    announce(message);
    groupPage(group.groupId);
  };

  main.querySelector("#rename")?.addEventListener("click", (e) =>
    openNameDialog({
      trigger: e.currentTarget,
      title: t("renameTitle"),
      submitLabel: t("save"),
      value: group.name,
      async onSubmit(form, name) {
        const response = await api("updateGroup", group.groupId, { name });
        if (response.status !== 200)
          return applyProblem(form, response, { "/name": "name" });
        lastTrigger = null;
        dialog.close();
        refresh(t("renamed", { name: response.body.name }));
      },
    }),
  );
  main.querySelector("#budget")?.addEventListener("click", (e) =>
    openAmountDialog({
      trigger: e.currentTarget,
      title:
        limits.groupBudgetVnd === null ? t("setBudget") : t("changeBudget"),
      hint: t("budgetHint"),
      value: limits.groupBudgetVnd,
      async onSave(form, amount) {
        const response = await api("updateGroup", group.groupId, {
          groupBudgetVnd: amount,
        });
        if (response.status !== 200)
          return applyProblem(form, response, { "/groupBudgetVnd": "amount" });
        lastTrigger = null;
        dialog.close();
        refresh(t("budgetSaved", { amount: money(amount) }));
      },
    }),
  );
  main.querySelector("#cap").addEventListener("click", (e) =>
    openAmountDialog({
      trigger: e.currentTarget,
      title: limits.myCapVnd === null ? t("setCap") : t("changeCap"),
      hint: t("capHint"),
      value: limits.myCapVnd,
      removeLabel: limits.myCapVnd === null ? null : t("removeCap"),
      async onSave(form, amount) {
        const response = await api("replaceMyGroupCap", group.groupId, {
          personalCapVnd: amount,
        });
        if (response.status !== 200)
          return applyProblem(form, response, { "/personalCapVnd": "amount" });
        lastTrigger = null;
        dialog.close();
        refresh(t("capSaved", { amount: money(amount) }));
      },
      async onRemove(form) {
        const response = await api("replaceMyGroupCap", group.groupId, {
          personalCapVnd: null,
        });
        if (response.status !== 200) return applyProblem(form, response, {});
        lastTrigger = null;
        dialog.close();
        refresh(t("capRemoved"));
      },
    }),
  );
  main
    .querySelector("#issue")
    ?.addEventListener("click", (e) =>
      openIssueDialog(e.currentTarget, group, invitation.live, refresh),
    );
  main
    .querySelector("#revoke")
    ?.addEventListener("click", (e) =>
      openRevokeDialog(e.currentTarget, group, refresh),
    );
}

function openIssueDialog(trigger, group, live, refresh) {
  const option = (days) =>
    `<label class="radio"><input type="radio" name="expiry" value="${days}" ${days === 7 ? "checked" : ""} /> ${esc(t(`days${days}`))}</label>`;
  openDialog(
    `${dialogHead(t("issueTitle"))}
    <form novalidate>
      ${live ? `<p class="feedback">${esc(t("replaceWarning"))}</p>` : ""}
      <fieldset>
        <legend>${esc(t("expiry"))}</legend>
        <div class="radios">${option(1)}${option(7)}${option(30)}</div>
      </fieldset>
      <div class="form-feedback"></div>
      <div class="dialog-actions">
        <button type="button" data-close>${esc(t("cancel"))}</button>
        <button type="submit" class="primary">${esc(t("issueSubmit"))}</button>
      </div>
    </form>`,
    trigger,
  );
  const form = dialog.querySelector("form");
  dialog
    .querySelectorAll("[data-close]")
    .forEach((b) => b.addEventListener("click", () => dialog.close()));
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    const days = Number(form.querySelector("input[name=expiry]:checked").value);
    submitting(form, async () => {
      const response = await api("issueGroupInvitation", group.groupId, {
        expiresInDays: days,
      });
      if (response.status !== 201) return applyProblem(form, response, {});
      showLink(trigger, response.body, refresh);
    });
  });
}

// Shows the token once. Production builds `<web origin>/join#<token>`; the
// prototype uses its hash route `#/join/<token>` instead.
function showLink(trigger, { token, expiresAt }, refresh) {
  const url = `${location.href.split("#")[0]}#/join/${token}`;
  openDialog(
    `${dialogHead(t("linkTitle"))}
    <p class="feedback">${esc(t("linkOnce"))}</p>
    <div class="field">
      <label for="link">${esc(t("linkLabel"))}</label>
      <input id="link" readonly value="${esc(url)}" data-autofocus />
      <p class="hint">${esc(t("linkExpires", { date: dateTime(expiresAt) }))}</p>
    </div>
    <p class="sr-only" id="copy-status" role="status"></p>
    <div class="dialog-actions">
      <button type="button" class="icon-label" id="copy">${LINK}${esc(t("copy"))}</button>
      <button type="button" class="primary" data-close>${esc(t("done"))}</button>
    </div>`,
    trigger,
  );
  const input = dialog.querySelector("#link");
  input.select();
  dialog
    .querySelectorAll("[data-close]")
    .forEach((b) => b.addEventListener("click", () => dialog.close()));
  dialog.querySelector("#copy").addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(url);
    } catch {
      input.select();
    }
    dialog.querySelector("#copy-status").textContent = t("copied");
  });
  dialog.addEventListener("close", () => refresh(t("linkIssued")), {
    once: true,
  });
}

function openRevokeDialog(trigger, group, refresh) {
  openDialog(
    `${dialogHead(t("revokeTitle"))}
    <form novalidate>
      <p>${esc(t("revokeCopy"))}</p>
      <div class="form-feedback"></div>
      <div class="dialog-actions">
        <button type="button" data-close data-autofocus>${esc(t("cancel"))}</button>
        <button type="submit" class="destructive">${esc(t("revokeConfirm"))}</button>
      </div>
    </form>`,
    trigger,
  );
  const form = dialog.querySelector("form");
  dialog
    .querySelectorAll("[data-close]")
    .forEach((b) => b.addEventListener("click", () => dialog.close()));
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    submitting(form, async () => {
      const response = await api("revokeGroupInvitation", group.groupId);
      if (response.status !== 204) return applyProblem(form, response, {});
      lastTrigger = null;
      dialog.close();
      refresh(t("revoked"));
    });
  });
}

// ---------- Join ----------

function clearInvitation() {
  sessionStorage.removeItem(PENDING);
}

function joinProblem(response, retry) {
  const type = response.body?.type ?? "";
  if (response.status === 401) return joinSignedOut();
  if (type.endsWith("invitation-unusable")) {
    clearInvitation();
    return messageView({
      title: t("unusableTitle"),
      copy: t("unusableCopy"),
      actions: groupsLink(),
    });
  }
  if (type.endsWith("group-full")) {
    clearInvitation();
    return messageView({
      title: t("fullTitle"),
      copy: t("fullCopy"),
      actions: groupsLink(),
    });
  }
  if (type.endsWith("access-denied")) {
    clearInvitation();
    return messageView({
      title: t("ineligibleTitle"),
      copy: t("ineligibleCopy"),
    });
  }
  if (response.status === 429) {
    messageView({
      title: t("rateLimitedTitle"),
      copy: t("rateLimitedCopy", {
        seconds: response.headers?.["Retry-After"] ?? "30",
      }),
      actions: `<button class="primary" id="retry">${esc(t("tryAgain"))}</button>`,
    });
    return main.querySelector("#retry").addEventListener("click", retry);
  }
  problemView(response, retry);
}

function joinSignedOut() {
  messageView({
    title: t("joinSignedOut"),
    copy: t("joinSignedOutCopy"),
    actions: `${signInLink()}<a class="button" href="#/signin">${esc(t("createAccount"))}</a>`,
  });
}

async function joinPage() {
  setTitle(t("joinTitle"));
  const token = sessionStorage.getItem(PENDING);
  if (!token)
    return messageView({
      title: t("noInvitation"),
      copy: t("noInvitationCopy"),
      actions: groupsLink(),
    });
  if (!actorName) return joinSignedOut();
  loadingView(t("joinLoading"));
  const response = await api("previewGroupInvitation", { token });
  if (response.status !== 200) return joinProblem(response, joinPage);
  const { groupName, memberCount } = response.body;
  main.innerHTML = `
    <div class="narrow">
      <h1>${esc(t("joinTitle"))}</h1>
      <section class="panel" aria-labelledby="join-prompt">
        <h2 id="join-prompt">${esc(t("joinPrompt", { name: groupName }))}</h2>
        <p>${esc(t("joinMembers", { count: memberCount }))}</p>
        <p class="hint">${esc(t("joinCopy"))}</p>
        <div class="join-feedback"></div>
        <div class="actions">
          <button class="primary" id="join">${esc(t("joinSubmit"))}</button>
          <button id="not-now">${esc(t("notNow"))}</button>
        </div>
      </section>
    </div>`;
  focusHeading();
  main.querySelector("#not-now").addEventListener("click", () => {
    clearInvitation();
    location.hash = "#/groups";
  });
  main.querySelector("#join").addEventListener("click", async (event) => {
    const button = event.currentTarget;
    button.disabled = true;
    button.textContent = t("saving");
    const result = await api("acceptGroupInvitation", { token });
    if (result.status === 201 || result.status === 200) {
      clearInvitation();
      flash = t(result.status === 201 ? "joined" : "alreadyMember", {
        name: result.body.name,
      });
      announce(flash);
      location.hash = `#/groups/${result.body.groupId}`;
      return;
    }
    if (result.status === 500) {
      button.disabled = false;
      button.textContent = t("joinSubmit");
      main.querySelector(".join-feedback").innerHTML =
        `<p class="feedback error" role="alert">${esc(t("errorCopy"))}</p>`;
      return;
    }
    joinProblem(result, joinPage);
  });
}

// ---------- Sign-in stand-in ----------

function signinPage() {
  setTitle(t("signinTitle"));
  main.innerHTML = `
    <div class="narrow">
      <h1>${esc(t("signinTitle"))}</h1>
      <div class="panel">
        <p>${esc(t("signinCopy"))}</p>
        <div class="actions">${ACTORS.map((name) => `<button data-as="${esc(name)}">${esc(t("continueAs", { name }))}</button>`).join("")}</div>
      </div>
    </div>`;
  focusHeading();
  main.querySelectorAll("[data-as]").forEach((b) =>
    b.addEventListener("click", () => {
      setActor(b.dataset.as);
      // FEAT-003 touchpoint: return to a pending invitation instead of Account.
      location.hash = sessionStorage.getItem(PENDING) ? "#/join" : "#/groups";
    }),
  );
}

// ---------- Router ----------

function route() {
  const hash = location.hash || "#/groups";
  const join = hash.match(/^#\/join\/([A-Za-z0-9_-]+)$/);
  if (join) {
    // Keep the token for this tab only and remove it from the address.
    sessionStorage.setItem(PENDING, join[1]);
    history.replaceState(null, "", "#/join");
  }
  const current = location.hash || "#/groups";
  updateHeader(current);
  const group = current.match(/^#\/groups\/([\w-]+)$/);
  if (current === "#/groups") groupsPage();
  else if (group) groupPage(group[1]);
  else if (current === "#/join") joinPage();
  else if (current === "#/signin") signinPage();
  else location.hash = "#/groups";
}

// ---------- Header, preferences and prototype panel ----------

function updateHeader(current = location.hash) {
  const groupsLinkEl = document.querySelector("#groups-link");
  groupsLinkEl.hidden = !isMemberSession();
  if (current.startsWith("#/groups"))
    groupsLinkEl.setAttribute("aria-current", "page");
  else groupsLinkEl.removeAttribute("aria-current");
  // Mirrors the FEAT-001 account menu: an avatar trigger with the member's
  // initial, opening the name, the Account destination and sign-out.
  const account = document.querySelector("#account");
  account.innerHTML = actorName
    ? `<details class="account-menu">
        <summary aria-label="${esc(`${t("accountMenu")} · ${actorName}`)}"><span class="avatar" aria-hidden="true">${esc(actorName.charAt(0).toUpperCase())}</span></summary>
        <div class="menu">
          <p class="menu-name">${esc(actorName)}</p>
          <a class="menu-item" href="../../FEAT-001/ui-prototype/">${esc(t("accountPage"))}</a>
          <button type="button" id="sign-out">${esc(t("signOut"))}</button>
        </div>
      </details>`
    : `<a class="button" href="#/signin">${esc(t("signIn"))}</a>`;
  account.querySelector("#sign-out")?.addEventListener("click", () => {
    actorName = "";
    sessionStorage.setItem("feat003-actor", "");
    renderPanel();
    location.hash = "#/signin";
    route();
  });
}

function applyLocale() {
  document.documentElement.lang = locale;
  document
    .querySelectorAll("[data-t]")
    .forEach((el) => (el.textContent = t(el.dataset.t)));
  document.querySelector("#site-nav").setAttribute("aria-label", t("mainNav"));
  document
    .querySelector("#preferences")
    .setAttribute("aria-label", t("preferences"));
  const localeName = locale === "vi" ? "Tiếng Việt" : "English";
  document.querySelector("#locale-value").textContent = localeName;
  document
    .querySelector("#locale-trigger")
    .setAttribute("aria-label", `${t("language")}: ${localeName}`);
  document
    .querySelectorAll("[data-locale]")
    .forEach((b) =>
      b.setAttribute("aria-pressed", String(b.dataset.locale === locale)),
    );
  applyTheme();
}

function applyTheme() {
  const theme = document.documentElement.dataset.theme;
  const name = t(`theme${theme[0].toUpperCase()}${theme.slice(1)}`);
  document.querySelector("#theme-value").textContent = name;
  document
    .querySelector("#theme-trigger")
    .setAttribute("aria-label", `${t("theme")}: ${name}`);
  document
    .querySelectorAll("[data-theme-choice]")
    .forEach((b) =>
      b.setAttribute("aria-pressed", String(b.dataset.themeChoice === theme)),
    );
}

document.querySelectorAll("[data-locale]").forEach((b) =>
  b.addEventListener("click", () => {
    locale = b.dataset.locale;
    localStorage.setItem("tripmind-locale", locale);
    b.closest("details").open = false;
    applyLocale();
    renderPanel();
    route();
  }),
);
document.querySelectorAll("[data-theme-choice]").forEach((b) =>
  b.addEventListener("click", () => {
    document.documentElement.dataset.theme = b.dataset.themeChoice;
    localStorage.setItem("tripmind-theme", b.dataset.themeChoice);
    b.closest("details").open = false;
    applyTheme();
  }),
);
document.addEventListener("keydown", (event) => {
  if (event.key !== "Escape") return;
  const open = document.querySelector("header details[open]");
  // Close menus with Escape and return focus to their trigger.
  if (open) {
    open.open = false;
    open.querySelector("summary").focus();
  }
});

function setActor(name) {
  actorName = name;
  sessionStorage.setItem("feat003-actor", name);
}

const panel = document.querySelector("#demo-panel");
const toggle = document.querySelector("#demo-toggle");
toggle.addEventListener("click", () => {
  const open = toggle.getAttribute("aria-expanded") !== "true";
  toggle.setAttribute("aria-expanded", String(open));
  panel.hidden = !open;
});

function renderPanel() {
  const modes = [
    ["normal", t("normal")],
    ["slow", t("slow")],
    ["error", t("serverError")],
    ["rateLimited", t("rateLimit")],
  ];
  const live = service.liveToken(SAIGON);
  panel.innerHTML = `
    <strong>${esc(t("demoTitle"))}</strong>
    <p class="demo-status" role="status">${esc(t("nextIs", { mode: modes.find(([m]) => m === service.mode)[1] }))} · ${esc(
      t("clockAt", { date: dateTime(new Date(service.now).toISOString()) }),
    )}</p>
    <fieldset><legend>${esc(t("demoActor"))}</legend>
      ${[...ACTORS, ""].map((name) => `<button data-actor="${esc(name)}" aria-pressed="${actorName === name}">${esc(name || t("signedOut"))}</button>`).join("")}
    </fieldset>
    <fieldset><legend>${esc(t("demoNext"))}</legend>
      ${modes.map(([m, label]) => `<button data-mode="${m}" aria-pressed="${service.mode === m}">${esc(label)}</button>`).join("")}
    </fieldset>
    <fieldset><legend>${esc(t("demoWorld"))}</legend>
      <button data-world="an">${esc(t("suspendAn"))}</button>
      <button data-world="linh">${esc(t("suspendLinh"))}</button>
      <button data-world="clock">${esc(t("advanceClock"))}</button>
      <button data-world="fill">${esc(t("fillGroup"))}</button>
      <button data-world="many">${esc(t("manyGroups"))}</button>
    </fieldset>
    <fieldset><legend>${esc(t("demoLinks"))}</legend>
      <button data-link="live" ${live ? "" : "disabled"}>${esc(t("openLive"))}</button>
      <button data-link="revoked">${esc(t("openRevoked"))}</button>
      <button data-link="unknown">${esc(t("openUnknown"))}</button>
    </fieldset>
    <button data-reset class="destructive">${esc(t("reset"))}</button>`;
  panel.querySelectorAll("[data-actor]").forEach((b) =>
    b.addEventListener("click", () => {
      if (b.dataset.actor) setActor(b.dataset.actor);
      else {
        actorName = "";
        sessionStorage.setItem("feat003-actor", "");
      }
      afterPanel();
    }),
  );
  panel.querySelectorAll("[data-mode]").forEach((b) =>
    b.addEventListener("click", () => {
      service.setMode(b.dataset.mode);
      renderPanel();
      panel.querySelector(`[data-mode="${b.dataset.mode}"]`).focus();
    }),
  );
  panel.querySelectorAll("[data-world]").forEach((b) =>
    b.addEventListener("click", () => {
      const action = b.dataset.world;
      if (action === "an") service.toggleSuspension("An");
      if (action === "linh") service.toggleSuspension("Linh");
      if (action === "clock") service.advanceClock(8);
      if (action === "fill") service.fillGroup(SAIGON);
      if (action === "many") service.manyGroups("Bảo");
      afterPanel(`[data-world="${action}"]`);
    }),
  );
  panel.querySelectorAll("[data-link]").forEach((b) =>
    b.addEventListener("click", () => {
      const token = {
        live: service.liveToken(SAIGON),
        revoked: REVOKED_TOKEN,
        unknown: UNKNOWN_TOKEN,
      }[b.dataset.link];
      location.hash = `#/join/${token}`;
    }),
  );
  panel.querySelector("[data-reset]").addEventListener("click", () => {
    service.reset();
    clearInvitation();
    setActor("Linh");
    location.hash = "#/groups";
    afterPanel("[data-reset]");
  });
}

function afterPanel(focusSelector) {
  renderPanel();
  if (focusSelector) panel.querySelector(focusSelector)?.focus();
  route();
}

window.addEventListener("hashchange", () => {
  firstRender = false;
  route();
});
applyLocale();
renderPanel();
route();
