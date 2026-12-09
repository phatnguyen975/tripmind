// FEAT-012 prototype: moment feed, composer, inline editing, likes and
// comments. Design-time demonstration only; the service is simulated.
// Production uses Tiptap; this prototype uses a small contenteditable editor
// that produces the same supported JSON subset.
import { createService, momentLength } from "./data/service.js";
import { words } from "./data/messages.js";

const service = createService();
const SESSION = "tripmind-012-session";
const RETURN = "tripmind-012-return";
const MAX = 5000;
const main = document.querySelector("#main");
const announcer = document.querySelector("#announcer");
const dialog = document.querySelector("#dialog");

let locale = localStorage.getItem("tripmind-locale") === "en" ? "en" : "vi";
let session = sessionStorage.getItem(SESSION);
let lastTrigger = null;
let feed = { items: [], next: null };
// Drafts survive re-renders, errors and language changes (global form rules).
const drafts = {
  composer: null,
  composerKey: null,
  composerOpen: false,
  comment: {},
  commentKey: {},
  edit: {},
};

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
const fmtWhen = (iso) =>
  new Intl.DateTimeFormat(tag(), {
    ...zone,
    dateStyle: "medium",
    timeStyle: "short",
  }).format(new Date(iso));
const num = (n) => new Intl.NumberFormat(tag()).format(n);
const account = () => (session ? service.state.accounts[session] : null);
const activeAccount = () => (account()?.status === "active" ? account() : null);
const isMember = () => activeAccount()?.role === "member";
const api = (name, ...args) => service.call(name, session, ...args);
const newKey = () => crypto.randomUUID();
const icon = (paths) =>
  `<svg class="icon" aria-hidden="true" viewBox="0 0 24 24">${paths}</svg>`;
const HEART = icon(
  '<path d="M19 14c1.49-1.46 3-3.21 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.76 0-3 .5-4.5 2-1.5-1.5-2.74-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4.05 3 5.5l7 7Z" />',
);
const CHAT = icon('<path d="M7.9 20A9 9 0 1 0 4 16.1L2 22Z" />');
const DOTS = icon(
  '<circle cx="12" cy="12" r="1" /><circle cx="19" cy="12" r="1" /><circle cx="5" cy="12" r="1" />',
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
let initialRender = true;
function focusHeading() {
  const h1 = main.querySelector("h1");
  if (h1) h1.tabIndex = -1;
  if (initialRender) return void (initialRender = false);
  h1?.focus();
}
function go(hash) {
  if (location.hash === hash) route();
  else location.hash = hash;
}

// ---------- Rich text: render the supported subset safely ----------

function renderInline(nodes = []) {
  return nodes
    .map((n) => {
      if (n.type === "hardBreak") return "<br />";
      let html = esc(n.text);
      for (const m of n.marks ?? []) {
        if (m.type === "bold") html = `<strong>${html}</strong>`;
        if (m.type === "italic") html = `<em>${html}</em>`;
        if (m.type === "strike") html = `<s>${html}</s>`;
        if (m.type === "link")
          html = `<a href="${esc(m.attrs.href)}" rel="noopener noreferrer nofollow ugc" target="_blank">${html}</a>`;
      }
      return html;
    })
    .join("");
}
function renderBlocks(nodes = []) {
  return nodes
    .map((n) => {
      switch (n.type) {
        case "paragraph":
          return `<p>${renderInline(n.content)}</p>`;
        case "heading":
          return `<h${n.attrs.level}>${renderInline(n.content)}</h${n.attrs.level}>`;
        case "bulletList":
          return `<ul>${renderBlocks(n.content)}</ul>`;
        case "orderedList":
          return `<ol>${renderBlocks(n.content)}</ol>`;
        case "listItem":
          return `<li>${renderBlocks(n.content)}</li>`;
        case "blockquote":
          return `<blockquote>${renderBlocks(n.content)}</blockquote>`;
        default:
          return "";
      }
    })
    .join("");
}
// User headings render one level below the page structure: a moment's h2 sits
// inside an article whose title is an h2 on the feed, so shift levels by one.
const renderDoc = (doc) =>
  renderBlocks(doc.content).replace(
    /<(\/?)h([23])>/g,
    (_, s, l) => `<${s}h${Number(l) + 1}>`,
  );

// Editor DOM to the supported Tiptap JSON subset. Anything else is kept as an
// unsupported node so the service rejects it, as the backend would.
function inlineFrom(el, marks = []) {
  const out = [];
  for (const node of el.childNodes) {
    if (node.nodeType === Node.TEXT_NODE) {
      if (node.textContent)
        out.push({
          type: "text",
          text: node.textContent,
          ...(marks.length ? { marks } : {}),
        });
      continue;
    }
    if (node.nodeType !== Node.ELEMENT_NODE) continue;
    const tagName = node.tagName.toLowerCase();
    const map = {
      b: "bold",
      strong: "bold",
      i: "italic",
      em: "italic",
      s: "strike",
      strike: "strike",
    };
    if (tagName === "br") out.push({ type: "hardBreak" });
    else if (map[tagName])
      out.push(
        ...inlineFrom(
          node,
          marks.some((m) => m.type === map[tagName])
            ? marks
            : [...marks, { type: map[tagName] }],
        ),
      );
    else if (tagName === "a")
      out.push(
        ...inlineFrom(node, [
          ...marks,
          { type: "link", attrs: { href: node.getAttribute("href") ?? "" } },
        ]),
      );
    else if (tagName === "span" || tagName === "font")
      out.push(...inlineFrom(node, marks));
    else out.push({ type: tagName });
  }
  return out;
}
function blocksFrom(el) {
  const out = [];
  let loose = [];
  const flush = () => {
    if (loose.length) out.push({ type: "paragraph", content: loose });
    loose = [];
  };
  for (const node of el.childNodes) {
    const tagName =
      node.nodeType === Node.ELEMENT_NODE
        ? node.tagName.toLowerCase()
        : "#text";
    if (
      [
        "#text",
        "b",
        "strong",
        "i",
        "em",
        "s",
        "strike",
        "a",
        "span",
        "br",
      ].includes(tagName)
    ) {
      const wrap = document.createElement("span");
      wrap.append(node.cloneNode(true));
      loose.push(...inlineFrom(wrap));
      continue;
    }
    flush();
    if (tagName === "p" || tagName === "div") {
      const content = inlineFrom(node).filter(
        (n, i, a) => !(n.type === "hardBreak" && i === a.length - 1),
      );
      out.push(
        content.length ? { type: "paragraph", content } : { type: "paragraph" },
      );
    } else if (tagName === "h2" || tagName === "h3")
      out.push({
        type: "heading",
        attrs: { level: Number(tagName[1]) },
        content: inlineFrom(node),
      });
    else if (tagName === "ul" || tagName === "ol")
      out.push({
        type: tagName === "ul" ? "bulletList" : "orderedList",
        content: [...node.children].map((li) => {
          const kids = blocksFrom(li);
          return {
            type: "listItem",
            content: kids.length ? kids : [{ type: "paragraph" }],
          };
        }),
      });
    else if (tagName === "blockquote")
      out.push({ type: "blockquote", content: blocksFrom(node) });
    else out.push({ type: tagName });
  }
  flush();
  return out;
}
// An empty editor is one empty paragraph, as Tiptap produces.
const docFrom = (el) => {
  const content = blocksFrom(el);
  return {
    type: "doc",
    content: content.length ? content : [{ type: "paragraph" }],
  };
};

// ---------- Dialog ----------

function openDialog({ title, body, actions }) {
  lastTrigger = document.activeElement;
  dialog.innerHTML = `<div class="dialog-head"><h2 id="dialog-title">${esc(title)}</h2>
      <button class="close icon-button" data-close aria-label="${t("close")}">${CLOSE}</button></div>
    <p>${esc(body)}</p>
    <div class="dialog-actions">${actions
      .map(
        (a, i) =>
          `<button data-action="${i}" class="${a.className ?? ""}">${esc(a.label)}</button>`,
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
  dialog.querySelector(`[data-action="0"]`)?.focus();
}
dialog.addEventListener("close", () => {
  if (lastTrigger?.isConnected) lastTrigger.focus();
});
function promptSignIn() {
  openDialog({
    title: t("signInPromptTitle"),
    body: t("signInPromptBody"),
    actions: [
      { label: t("notNow") },
      {
        label: t("signIn"),
        className: "primary",
        onClick: () => {
          sessionStorage.setItem(RETURN, location.hash);
          go("#/sign-in");
        },
      },
    ],
  });
}

// ---------- Errors ----------

function handleError(err, { retry, notFound } = {}) {
  if (err.status === 401) {
    service.state.mode = "normal";
    session = null;
    sessionStorage.removeItem(SESSION);
    sessionStorage.setItem(RETURN, location.hash);
    announce(t("sessionExpired"));
    go("#/sign-in");
    return true;
  }
  if (err.status === 403)
    return (
      announce(t(err.type === "not-author" ? "notAuthor" : "ineligible")),
      true
    );
  if (err.status === 404 && notFound) return (notFound(), true);
  if (retry) {
    const box = retry.box;
    box.innerHTML = `<div class="feedback error notice" role="alert"><span>${esc(t(err.status === 0 ? "networkLost" : "actionFailed"))}</span>
      <div><button class="try-again">${t("tryAgain")}</button></div></div>`;
    box.querySelector(".try-again").onclick = () => {
      box.innerHTML = "";
      retry.run();
    };
    box.querySelector(".try-again").focus();
    return true;
  }
  return false;
}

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
  document.querySelectorAll("[data-nav]").forEach((a) => {
    if (a.dataset.nav === "moments" && location.hash.startsWith("#/moments"))
      a.setAttribute("aria-current", "page");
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
    go("#/moments");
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
  document.querySelectorAll("details[open]").forEach((d) => {
    d.open = false;
    d.querySelector("summary").focus();
  });
});
document.addEventListener("click", (e) => {
  document.querySelectorAll("details[open]").forEach((d) => {
    if (!d.contains(e.target)) d.open = false;
  });
});

// ---------- Editor ----------

const TOOLS = [
  ["fmtH2", "H2", () => document.execCommand("formatBlock", false, "h2")],
  ["fmtH3", "H3", () => document.execCommand("formatBlock", false, "h3")],
  ["fmtBold", "<b>B</b>", () => document.execCommand("bold")],
  ["fmtItalic", "<i>I</i>", () => document.execCommand("italic")],
  ["fmtStrike", "<s>S</s>", () => document.execCommand("strikeThrough")],
  ["fmtBullet", "•", () => document.execCommand("insertUnorderedList")],
  ["fmtOrdered", "1.", () => document.execCommand("insertOrderedList")],
  [
    "fmtQuote",
    "❝",
    () => document.execCommand("formatBlock", false, "blockquote"),
  ],
  [
    "fmtLink",
    "🔗",
    () => {
      const href = prompt(t("linkPrompt"), "https://");
      if (href) document.execCommand("createLink", false, href);
    },
  ],
];

// Builds an editor inside `host`. Returns helpers to read the document.
function mountEditor(host, { id, label, initial, onInput }) {
  host.innerHTML = `<div class="editor">
      <div class="toolbar" role="toolbar" aria-label="${t("toolbar")}" aria-controls="${id}">${TOOLS.map(
        ([key, glyph], i) =>
          `<button type="button" data-tool="${i}" title="${t(key)}" tabindex="${i ? -1 : 0}"><span aria-hidden="true">${glyph}</span><span class="sr-only">${t(key)}</span></button>`,
      ).join("")}</div>
      <div class="editable" id="${id}" contenteditable="true" role="textbox" aria-multiline="true"
        aria-label="${esc(label)}" aria-describedby="${id}-count ${id}-msg" data-placeholder="${esc(t("composerPrompt"))}"></div>
      <div class="editor-foot"><span class="counter" id="${id}-count"></span><span class="slot-actions"></span></div>
      <p class="field-message" id="${id}-msg"></p></div>`;
  const editable = host.querySelector(".editable");
  editable.innerHTML = initial ? renderBlocks(initial.content) : "";
  const tools = [...host.querySelectorAll("[data-tool]")];
  tools.forEach((b, i) => {
    b.onmousedown = (e) => e.preventDefault();
    b.onclick = () => {
      editable.focus();
      TOOLS[i][2]();
      update();
    };
    // Roving tabindex: arrow keys move between toolbar buttons.
    b.onkeydown = (e) => {
      const d = { ArrowRight: 1, ArrowLeft: -1 }[e.key];
      if (!d) return;
      const next = tools[(i + d + tools.length) % tools.length];
      tools.forEach((x) => (x.tabIndex = -1));
      next.tabIndex = 0;
      next.focus();
    };
  });
  const counter = host.querySelector(".counter");
  const update = () => {
    const n = momentLength(docFrom(editable));
    counter.textContent = t("count", { n: num(n), max: num(MAX) });
    counter.setAttribute(
      "aria-label",
      t("countLabel", { n: num(n), max: num(MAX) }),
    );
    counter.classList.toggle("over", n > MAX);
    onInput?.(editable.innerHTML);
  };
  editable.addEventListener("input", update);
  update();
  return {
    editable,
    actions: host.querySelector(".slot-actions"),
    doc: () => docFrom(editable),
    showError(code) {
      const msg = host.querySelector(".field-message");
      msg.textContent = code
        ? t(
            {
              required: "errRequired",
              tooLong: "errTooLong",
              invalid: "errInvalid",
            }[code],
            { max: num(MAX) },
          )
        : "";
      editable.setAttribute("aria-invalid", Boolean(code));
      if (code) editable.focus();
    },
  };
}

// ---------- Post card ----------

function postCard(post, { onPage = false } = {}) {
  const own = post.viewer?.canEdit;
  const name = post.author.displayName;
  const headingTag = onPage ? "h1" : "h2";
  const menu = own
    ? `<details class="post-menu"><summary aria-label="${t("postActions")}">${DOTS}</summary>
        <div class="menu"><button data-edit>${t("edit")}</button><button data-withdraw class="destructive">${t("withdraw")}</button></div></details>`
    : "";
  return `<article class="panel post" data-post="${esc(post.postId)}" aria-labelledby="h-${esc(post.postId)}">
    <div class="post-head"><span class="avatar" aria-hidden="true">${esc(name[0])}</span>
      <div class="who"><${headingTag} class="sr-heading" id="h-${esc(post.postId)}" style="font-size:1rem;margin:0"><strong>${esc(name)}</strong></${headingTag}>
        <span><time datetime="${post.publishedAt}">${esc(fmtWhen(post.publishedAt))}</time>${
          post.editedAt
            ? ` · <span class="edited">${esc(t("edited", { time: fmtWhen(post.editedAt) }))}</span>`
            : ""
        }</span></div>${menu}</div>
    <div class="rich" data-body>${renderDoc(post.content)}</div>
    <div data-feedback></div>
    <div class="post-actions">
      <button class="icon-count like" data-like aria-pressed="${Boolean(post.viewer?.likedByMe)}"
        aria-label="${esc(t("likeLabel", { name, n: num(post.likeCount) }))}" data-tooltip="tip-like-${esc(post.postId)}">${HEART}<span data-like-count>${num(post.likeCount)}</span></button>
      <span id="tip-like-${esc(post.postId)}" class="tooltip" role="tooltip" popover="manual">${t("like")}</span>
      ${
        onPage
          ? `<button class="icon-count" data-to-comments aria-label="${esc(t("toComments", { n: num(post.commentCount) }))}" data-tooltip="tip-comment-${esc(post.postId)}">${CHAT}<span data-comment-count>${num(post.commentCount)}</span></button>`
          : `<a class="button icon-count" href="#/moments/${encodeURIComponent(post.postId)}" aria-label="${esc(t("commentLabel2", { name, n: num(post.commentCount) }))}" data-tooltip="tip-comment-${esc(post.postId)}">${CHAT}<span data-comment-count>${num(post.commentCount)}</span></a>`
      }
      <span id="tip-comment-${esc(post.postId)}" class="tooltip" role="tooltip" popover="manual">${t("commentLink")}</span>
    </div></article>`;
}

function wirePost(el, post, { onWithdrawn }) {
  const feedback = el.querySelector("[data-feedback]");
  const likeBtn = el.querySelector("[data-like]");
  likeBtn.onclick = async () => {
    if (!activeAccount()) return promptSignIn();
    const liked = likeBtn.getAttribute("aria-pressed") === "true";
    likeBtn.disabled = true;
    try {
      const r = await api(liked ? "unlikePost" : "likePost", post.postId);
      post.likeCount = r.likeCount;
      post.viewer = { ...post.viewer, likedByMe: r.likedByMe };
      likeBtn.setAttribute("aria-pressed", r.likedByMe);
      likeBtn.setAttribute(
        "aria-label",
        t("likeLabel", { name: post.author.displayName, n: num(r.likeCount) }),
      );
      el.querySelector("[data-like-count]").textContent = num(r.likeCount);
      announce(t(r.likedByMe ? "liked" : "unliked"));
    } catch (err) {
      handleError(err, {
        notFound: onWithdrawn,
        retry: { box: feedback, run: () => likeBtn.click() },
      });
    } finally {
      likeBtn.disabled = false;
    }
  };
  el.querySelector("[data-to-comments]")?.addEventListener("click", () => {
    const target =
      document.querySelector("#comment-text") ??
      document.querySelector("#comments-h");
    target?.focus();
    target?.scrollIntoView({ block: "center" });
  });
  el.querySelector("[data-withdraw]")?.addEventListener("click", (e) => {
    e.target.closest("details").open = false;
    lastTrigger = el.querySelector(".post-menu summary");
    openDialog({
      title: t("withdrawTitle"),
      body: t("withdrawBody"),
      actions: [
        { label: t("cancel") },
        {
          label: t("withdraw"),
          className: "primary",
          onClick: async () => {
            try {
              await api("withdrawMoment", post.postId);
              announce(t("withdrawn"));
              onWithdrawn();
            } catch (err) {
              handleError(err, {
                notFound: onWithdrawn,
                retry: {
                  box: feedback,
                  run: () => el.querySelector("[data-withdraw]").click(),
                },
              });
            }
          },
        },
      ],
    });
  });
  el.querySelector("[data-edit]")?.addEventListener("click", (e) => {
    e.target.closest("details").open = false;
    startEdit(el, post);
  });
  if (drafts.edit[post.postId]) startEdit(el, post);
}

function startEdit(el, post) {
  const body = el.querySelector("[data-body]");
  const draft = drafts.edit[post.postId] ?? {
    html: null,
    revision: post.revision,
  };
  drafts.edit[post.postId] = draft;
  const editor = mountEditor(body, {
    id: `edit-${post.postId}`,
    label: t("composerLabel"),
    initial: post.content,
    onInput: (html) => (draft.html = html),
  });
  if (draft.html) editor.editable.innerHTML = draft.html;
  editor.editable.dispatchEvent(new Event("input"));
  editor.actions.innerHTML = `<button data-cancel>${t("cancel")}</button> <button class="primary" data-save>${t("save")}</button>`;
  const feedback = el.querySelector("[data-feedback]");
  const finish = (updated) => {
    delete drafts.edit[post.postId];
    Object.assign(post, updated ?? {});
    body.innerHTML = renderDoc(post.content);
    const head = el.querySelector(".post-head span:last-of-type");
    if (updated && post.editedAt)
      head.innerHTML = `<time datetime="${post.publishedAt}">${esc(fmtWhen(post.publishedAt))}</time> · <span class="edited">${esc(t("edited", { time: fmtWhen(post.editedAt) }))}</span>`;
    el.querySelector(".post-menu summary")?.focus();
  };
  editor.actions.querySelector("[data-cancel]").onclick = () => {
    feedback.innerHTML = "";
    finish();
  };
  const save = async () => {
    const button = editor.actions.querySelector("[data-save]");
    button.disabled = true;
    feedback.innerHTML = "";
    editor.showError(null);
    try {
      const updated = await api(
        "editMoment",
        post.postId,
        draft.revision,
        editor.doc(),
      );
      announce(t("saved"));
      finish(updated);
    } catch (err) {
      if (err.status === 422) editor.showError(err.errors[0].code);
      else if (err.status === 409) {
        const latest = err.currentPost;
        feedback.innerHTML = `<div class="feedback notice" role="alert"><strong>${t("staleTitle")}</strong><span>${t("staleBody")}</span>
          <div class="rich">${renderDoc(latest.content)}</div>
          <div class="actions"><button data-latest>${t("useLatest")}</button><button data-mine class="primary">${t("keepMine")}</button></div></div>`;
        feedback.querySelector("[data-latest]").onclick = () => {
          draft.revision = latest.revision;
          draft.html = null;
          Object.assign(post, latest);
          feedback.innerHTML = "";
          startEdit(el, post);
          el.querySelector(".editable").focus();
        };
        feedback.querySelector("[data-mine]").onclick = () => {
          draft.revision = latest.revision;
          feedback.innerHTML = "";
          el.querySelector(".editable").focus();
        };
        feedback.querySelector("[data-mine]").focus();
      } else
        handleError(err, {
          notFound: () => route(),
          retry: { box: feedback, run: save },
        });
    } finally {
      button.disabled = false;
    }
  };
  editor.actions.querySelector("[data-save]").onclick = save;
  editor.editable.focus();
}

// ---------- Feed page ----------

function composerHtml() {
  const acc = activeAccount();
  if (acc && acc.role !== "member") return "";
  if (!acc)
    return `<section class="panel" aria-labelledby="composer-h"><h2 id="composer-h" class="sr-only">${t("composerHeading")}</h2>
      <button class="composer-prompt" data-share-signin>${t("signInToShare")}</button></section>`;
  return `<section class="panel" aria-labelledby="composer-h"><h2 id="composer-h" class="sr-only">${t("composerHeading")}</h2>
    <div data-composer>${drafts.composerOpen ? "" : `<button class="composer-prompt" data-open-composer>${t("composerPrompt")}</button>`}</div>
    <div data-composer-feedback></div></section>`;
}

function wireComposer() {
  main
    .querySelector("[data-share-signin]")
    ?.addEventListener("click", promptSignIn);
  const host = main.querySelector("[data-composer]");
  if (!host) return;
  const open = () => {
    drafts.composerOpen = true;
    const editor = mountEditor(host, {
      id: "composer",
      label: t("composerLabel"),
      onInput: (html) => (drafts.composer = html),
    });
    if (drafts.composer) {
      editor.editable.innerHTML = drafts.composer;
      editor.editable.dispatchEvent(new Event("input"));
    }
    editor.actions.innerHTML = `<button data-close-composer>${t("cancel")}</button> <button class="primary" data-publish>${t("publish")}</button>`;
    const feedback = main.querySelector("[data-composer-feedback]");
    editor.actions.querySelector("[data-close-composer]").onclick = () => {
      drafts.composerOpen = false;
      host.innerHTML = `<button class="composer-prompt" data-open-composer>${t("composerPrompt")}</button>`;
      host.querySelector("[data-open-composer]").onclick = open;
      host.querySelector("[data-open-composer]").focus();
    };
    const publish = async () => {
      const button = editor.actions.querySelector("[data-publish]");
      // One key per Publish press, reused only for retries of the same content.
      const doc = editor.doc();
      const digest = JSON.stringify(doc);
      if (drafts.composerKey?.digest !== digest)
        drafts.composerKey = { key: newKey(), digest };
      button.disabled = true;
      button.textContent = t("publishing");
      feedback.innerHTML = "";
      editor.showError(null);
      try {
        const { post } = await api(
          "publishMoment",
          doc,
          drafts.composerKey.key,
        );
        drafts.composer = null;
        drafts.composerKey = null;
        drafts.composerOpen = false;
        feed.items = [
          post,
          ...feed.items.filter((p) => p.postId !== post.postId),
        ];
        announce(t("published"));
        renderFeed();
        main
          .querySelector(`[data-post="${post.postId}"] [data-like]`)
          ?.closest("article")
          .querySelector(".post-head")
          ?.scrollIntoView({ block: "nearest" });
        main.querySelector("[data-open-composer]")?.focus();
      } catch (err) {
        if (err.status === 422) editor.showError(err.errors[0].code);
        else handleError(err, { retry: { box: feedback, run: publish } });
      } finally {
        if (button.isConnected) {
          button.disabled = false;
          button.textContent = t("publish");
        }
      }
    };
    editor.actions.querySelector("[data-publish]").onclick = publish;
    editor.editable.focus();
  };
  host.querySelector("[data-open-composer]")?.addEventListener("click", open);
  if (drafts.composerOpen) open();
}

function renderFeed() {
  const list = main.querySelector("#feed-list");
  if (!feed.items.length) {
    list.innerHTML = `<section class="panel state"><h2>${t("emptyTitle")}</h2><p>${t("emptyBody")}</p></section>`;
  } else {
    list.innerHTML = `<ol class="feed" aria-label="${t("feedTitle")}">${feed.items.map((p) => `<li>${postCard(p)}</li>`).join("")}</ol>
      <div class="actions" data-more>${feed.next ? `<button id="more">${t("showMore")}</button>` : `<p class="muted">${t("allShown")}</p>`}</div>`;
    feed.items.forEach((p) => {
      const el = list.querySelector(`[data-post="${CSS.escape(p.postId)}"]`);
      wirePost(el, p, {
        onWithdrawn: () => {
          feed.items = feed.items.filter((x) => x.postId !== p.postId);
          renderFeed();
          main.querySelector("h1").focus();
        },
      });
    });
    list.querySelector("#more")?.addEventListener("click", async (e) => {
      const first = feed.items.length;
      e.target.disabled = true;
      try {
        const r = await api("listPosts", feed.next);
        feed.items.push(
          ...r.items.filter(
            (p) => !feed.items.some((x) => x.postId === p.postId),
          ),
        );
        feed.next = r.nextCursor;
        renderFeed();
        list
          .querySelectorAll(".feed > li")
          [first]?.querySelector("[data-like]")
          ?.focus();
      } catch (err) {
        handleError(err, {
          retry: {
            box: list.querySelector("[data-more]"),
            run: () => moments(),
          },
        });
      }
    });
  }
  const composer = main.querySelector("#composer-slot");
  composer.innerHTML = composerHtml();
  wireComposer();
}

async function moments() {
  setTitle(t("feedTitle"));
  main.innerHTML = `<div class="feed-column"><div class="page-head"><h1>${t("feedTitle")}</h1><p class="intro">${t("feedIntro")}</p></div>
    <div id="composer-slot"></div><div id="feed-list"><p class="feedback loading" role="status"><span class="spinner" aria-hidden="true"></span>${t("loading")}</p></div></div>`;
  focusHeading();
  try {
    const r = await api("listPosts");
    feed = { items: r.items, next: r.nextCursor };
    renderFeed();
  } catch (err) {
    main.querySelector("#feed-list").innerHTML =
      `<section class="panel state" role="alert"><h2>${t("errorTitle")}</h2><p>${t("errorBody")}</p>
      <button class="primary" id="retry">${t("tryAgain")}</button></section>`;
    main.querySelector("#retry").onclick = () => moments();
    main.querySelector("#composer-slot").innerHTML = composerHtml();
    wireComposer();
  }
}

// ---------- Post page ----------

function notFoundPage() {
  setTitle(t("notFoundTitle"));
  main.innerHTML = `<section class="panel state"><h1>${t("notFoundTitle")}</h1><p>${t("notFoundBody")}</p>
    <a class="button primary" href="#/moments">${t("back")}</a></section>`;
  focusHeading();
}

async function postPage(id) {
  main.innerHTML = `<div class="feed-column"><a class="back" href="#/moments">${BACK}${t("back")}</a>
    <div id="post-slot"><p class="feedback loading" role="status"><span class="spinner" aria-hidden="true"></span>${t("loading")}</p></div></div>`;
  let post;
  try {
    post = await api("getPost", id);
  } catch (err) {
    if (err.status === 404) return notFoundPage();
    main.querySelector("#post-slot").innerHTML =
      `<section class="panel state" role="alert"><h1>${t("errorTitle")}</h1><p>${t("errorBody")}</p>
      <button class="primary" id="retry">${t("tryAgain")}</button></section>`;
    main.querySelector("#retry").onclick = () => postPage(id);
    return focusHeading();
  }
  setTitle(`${post.author.displayName} · ${t("feedTitle")}`);
  const slot = main.querySelector("#post-slot");
  slot.innerHTML = `${postCard(post, { onPage: true })}
    <section class="panel" aria-labelledby="comments-h"><h2 id="comments-h">${t("commentsTitle")}</h2>
      <div id="comment-list"></div><div id="comment-form"></div></section>`;
  wirePost(slot.querySelector("article"), post, {
    onWithdrawn: () => go("#/moments"),
  });
  focusHeading();
  renderCommentForm(post);
  await loadComments(post);
}

async function loadComments(
  post,
  { append = false, cursor = null, items = [] } = {},
) {
  const box = main.querySelector("#comment-list");
  try {
    const r = await api("listComments", post.postId, cursor);
    const all = append ? [...items, ...r.items] : r.items;
    renderComments(post, all, r.nextCursor);
    if (append)
      box
        .querySelectorAll(".comment")
        [items.length]?.querySelector("p")
        ?.setAttribute("tabindex", "-1");
  } catch (err) {
    if (err.status === 404) return notFoundPage();
    box.innerHTML = `<div class="feedback error notice" role="alert">${t("actionFailed")} <div><button id="comments-retry">${t("tryAgain")}</button></div></div>`;
    box.querySelector("#comments-retry").onclick = () => loadComments(post);
  }
}

function renderComments(post, items, next) {
  const box = main.querySelector("#comment-list");
  box.innerHTML = items.length
    ? `<ol class="comments">${items
        .map(
          (
            c,
          ) => `<li class="comment" data-comment="${esc(c.commentId)}"><span class="avatar" aria-hidden="true">${esc(c.author.displayName[0])}</span>
        <div><strong>${esc(c.author.displayName)}</strong> <span class="meta"><time datetime="${c.createdAt}">${esc(fmtWhen(c.createdAt))}</time></span>
          <p>${esc(c.text)}</p></div>
        ${c.viewer?.canDelete ? `<button class="destructive" data-delete="${esc(c.commentId)}">${t("deleteComment")}<span class="sr-only"> ${t("deleteCommentName")}</span></button>` : "<span></span>"}</li>`,
        )
        .join(
          "",
        )}</ol>${next ? `<div class="actions"><button id="more-comments">${t("showMore")}</button></div>` : ""}`
    : `<p class="muted">${t("noComments")}</p>`;
  box
    .querySelector("#more-comments")
    ?.addEventListener("click", () =>
      loadComments(post, { append: true, cursor: next, items }),
    );
  box.querySelectorAll("[data-delete]").forEach((b) =>
    b.addEventListener("click", () =>
      openDialog({
        title: t("deleteTitle"),
        body: t("deleteBody"),
        actions: [
          { label: t("cancel") },
          {
            label: t("deleteComment"),
            className: "primary",
            onClick: async () => {
              try {
                await api("deleteComment", post.postId, b.dataset.delete);
                post.commentCount = Math.max(0, post.commentCount - 1);
                announce(t("commentDeleted"));
                await loadComments(post);
                refreshCount(post);
                main.querySelector("#comments-h").focus();
              } catch (err) {
                handleError(err, {
                  notFound: () => loadComments(post),
                  retry: {
                    box: main.querySelector("#comment-list"),
                    run: () => loadComments(post),
                  },
                });
              }
            },
          },
        ],
      }),
    ),
  );
}

function refreshCount(post) {
  const button = main.querySelector("[data-to-comments]");
  button.querySelector("[data-comment-count]").textContent = num(
    post.commentCount,
  );
  button.setAttribute(
    "aria-label",
    t("toComments", { n: num(post.commentCount) }),
  );
}

function renderCommentForm(post) {
  const box = main.querySelector("#comment-form");
  main.querySelector("#comments-h").tabIndex = -1;
  if (!activeAccount()) {
    box.innerHTML = `<div class="actions"><button data-comment-signin>${t("signInToComment")}</button></div>`;
    box.querySelector("[data-comment-signin]").onclick = promptSignIn;
    return;
  }
  box.innerHTML = `<form class="comment-form" novalidate><label for="comment-text">${t("commentLabel")}</label>
    <textarea id="comment-text" aria-describedby="comment-msg" maxlength="4000">${esc(drafts.comment[post.postId] ?? "")}</textarea>
    <p class="field-message" id="comment-msg"></p><div data-comment-feedback></div>
    <div class="actions"><button class="primary" type="submit">${t("send")}</button></div></form>`;
  const form = box.querySelector("form");
  const area = form.querySelector("textarea");
  const msg = form.querySelector("#comment-msg");
  area.oninput = () => (drafts.comment[post.postId] = area.value);
  const send = async () => {
    const text = area.value;
    const trimmed = text.trim();
    // Validate in the browser first; the server rules are the same (BR-007).
    const code = !trimmed
      ? "errCommentRequired"
      : [...trimmed].length > 1000
        ? "errCommentTooLong"
        : null;
    msg.textContent = code ? t(code) : "";
    area.setAttribute("aria-invalid", Boolean(code));
    if (code) return area.focus();
    const prior = drafts.commentKey[post.postId];
    if (prior?.text !== trimmed)
      drafts.commentKey[post.postId] = { key: newKey(), text: trimmed };
    const button = form.querySelector("button[type=submit]");
    button.disabled = true;
    try {
      await api(
        "addComment",
        post.postId,
        text,
        drafts.commentKey[post.postId].key,
      );
      delete drafts.comment[post.postId];
      delete drafts.commentKey[post.postId];
      area.value = "";
      post.commentCount += 1;
      announce(t("commentAdded"));
      await loadComments(post);
      refreshCount(post);
      area.focus();
    } catch (err) {
      if (err.status === 422) {
        msg.textContent = t(
          err.errors[0].code === "required"
            ? "errCommentRequired"
            : "errCommentTooLong",
        );
        area.focus();
      } else
        handleError(err, {
          notFound: notFoundPage,
          retry: {
            box: form.querySelector("[data-comment-feedback]"),
            run: send,
          },
        });
    } finally {
      button.disabled = false;
    }
  };
  form.onsubmit = (e) => {
    e.preventDefault();
    send();
  };
}

// ---------- Sign-in and account stand-ins ----------

function signIn() {
  setTitle(t("signInStandInTitle"));
  const list = Object.entries(service.state.accounts);
  main.innerHTML = `<section class="state panel"><h1>${t("signInStandInTitle")}</h1>
    <p class="standin">${t("signInStandIn")}</p>
    <div class="actions">${list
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
    <div class="actions"><a class="button" href="#/moments">${t("moments")}</a></div></section>`;
  focusHeading();
}

// ---------- Router ----------

function route() {
  renderHeader();
  if (dialog.open) dialog.close();
  const path = location.hash.slice(1).split("?")[0];
  const match = path.match(/^\/moments\/([^/]+)$/);
  if (match) return postPage(decodeURIComponent(match[1]));
  if (path === "/sign-in") return signIn();
  if (path === "/account") return accountPage();
  return moments();
}
window.addEventListener("hashchange", () => {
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
  const status = (id) => s.accounts[id].status;
  panel.innerHTML = `
    <p class="demo-status">${session ?? "signed out"} · mode ${s.mode} · Lan ${status("lan")} · Minh ${status("minh")}</p>
    <label>Account <select id="demo-account">${opt("", "Signed out", session ?? "")}${opt("lan", "Lan (member, author)", session)}${opt(
      "minh",
      "Minh (member)",
      session,
    )}${opt("biz", "Saigon Bites (business)", session)}${opt("an", "An (administrator)", session)}</select></label>
    <label>Server <select id="demo-mode">${opt("normal", "Normal", s.mode)}${opt("slow", "Slow (1.5 s)", s.mode)}${opt(
      "error",
      "Server error (500)",
      s.mode,
    )}${opt("expired", "Session expired on write (401)", s.mode)}${opt("lost", "Next write: response lost", s.mode)}</select></label>
    <fieldset><legend>FEAT-010 stand-in</legend>
      <button data-suspend="lan">${status("lan") === "active" ? "Suspend" : "Reactivate"} Lan</button>
      <button data-suspend="minh">${status("minh") === "active" ? "Suspend" : "Reactivate"} Minh</button></fieldset>
    <fieldset><legend>Data</legend>
      <button id="demo-empty">${s.empty ? "Restore feed" : "Empty feed"}</button>
      <button id="demo-elsewhere">Edit Lan's first moment in another tab</button></fieldset>
    <fieldset><legend>Open</legend>
      <a class="button" href="#/moments">Feed</a><a class="button" href="#/moments/m-lan-1">Lan's moment</a>
      <a class="button" href="#/moments/m-missing">Unknown moment</a></fieldset>
    <button id="demo-reset">Reset prototype</button>`;
  panel.querySelector("#demo-account").onchange = (e) => {
    session = e.target.value || null;
    if (session) sessionStorage.setItem(SESSION, session);
    else sessionStorage.removeItem(SESSION);
    route();
    renderPanel();
  };
  panel.querySelector("#demo-mode").onchange = (e) => {
    s.mode = e.target.value;
    renderPanel();
  };
  panel.querySelectorAll("[data-suspend]").forEach(
    (b) =>
      (b.onclick = () => {
        const a = s.accounts[b.dataset.suspend];
        a.status = a.status === "active" ? "suspended" : "active";
        route();
        renderPanel();
      }),
  );
  panel.querySelector("#demo-empty").onclick = () => {
    s.empty = !s.empty;
    route();
    renderPanel();
  };
  panel.querySelector("#demo-elsewhere").onclick = async () => {
    const p = s.posts.find((x) => x.id === "m-lan-1");
    const last = p.revisions.at(-1).content;
    p.revisions.push({
      content: {
        ...last,
        content: [
          ...last.content,
          {
            type: "paragraph",
            content: [{ type: "text", text: "(Sửa từ tab khác)" }],
          },
        ],
      },
      at: new Date((s.clock += 60_000)).toISOString(),
    });
    renderPanel();
  };
  panel.querySelector("#demo-reset").onclick = () => {
    service.reset();
    session = null;
    sessionStorage.removeItem(SESSION);
    sessionStorage.removeItem(RETURN);
    for (const k of Object.keys(drafts))
      drafts[k] =
        typeof drafts[k] === "object" && drafts[k] !== null ? {} : null;
    drafts.composerOpen = false;
    go("#/moments");
    renderPanel();
  };
}

if (!location.hash) location.hash = "#/moments";
route();
renderPanel();
