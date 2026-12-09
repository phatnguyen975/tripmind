// Simulated Publishing API for the FEAT-012 prototype. It answers with the
// status codes, problem types and shapes of the operations under
// docs/contracts/paths/publishing/. It is design-time evidence, not a backend.
import { accounts, seedPosts } from "./fixtures.js";

const PAGE = 10;
const clone = (v) => structuredClone(v);

export class ApiError extends Error {
  constructor(status, type, extra = {}) {
    super(type);
    this.status = status;
    this.type = type;
    Object.assign(this, extra);
  }
}

// Text length of a moment: code points over text plus one per hard break,
// trimmed at both ends of the document (spec BR-006, contract document.yaml).
export function textOf(node) {
  if (node.type === "text") return node.text;
  if (node.type === "hardBreak") return "\n";
  const sep = [
    "doc",
    "bulletList",
    "orderedList",
    "listItem",
    "blockquote",
  ].includes(node.type)
    ? "\n"
    : "";
  return (node.content ?? []).map(textOf).join(sep);
}
export const momentLength = (doc) => [...textOf(doc).trim()].length;

const BLOCKS = [
  "paragraph",
  "heading",
  "bulletList",
  "orderedList",
  "blockquote",
];
const MARKS = ["bold", "italic", "strike", "link"];
function supported(node, depth = 0) {
  switch (node.type) {
    case "doc":
      return (
        Array.isArray(node.content) &&
        node.content.length > 0 &&
        node.content.every((b) => BLOCKS.includes(b.type) && supported(b, 0))
      );
    case "paragraph":
      return (node.content ?? []).every(
        (n) => ["text", "hardBreak"].includes(n.type) && supported(n),
      );
    case "heading":
      return (
        [2, 3].includes(node.attrs?.level) &&
        (node.content ?? []).every((n) => supported(n))
      );
    case "bulletList":
    case "orderedList":
      return (
        depth < 3 &&
        node.content?.length > 0 &&
        node.content.every(
          (li) => li.type === "listItem" && supported(li, depth + 1),
        )
      );
    case "listItem":
      return (
        node.content?.[0]?.type === "paragraph" &&
        node.content.every(
          (c) =>
            ["paragraph", "bulletList", "orderedList"].includes(c.type) &&
            supported(c, depth),
        )
      );
    case "blockquote":
      return (
        node.content?.length > 0 &&
        node.content.every(
          (c) =>
            ["paragraph", "bulletList", "orderedList"].includes(c.type) &&
            supported(c, 0),
        )
      );
    case "hardBreak":
      return true;
    case "text":
      return (
        typeof node.text === "string" &&
        node.text.length > 0 &&
        (node.marks ?? []).every(
          (m) =>
            MARKS.includes(m.type) &&
            (m.type !== "link" ||
              /^https?:\/\/\S+$/i.test(m.attrs?.href ?? "")),
        ) &&
        new Set((node.marks ?? []).map((m) => m.type)).size ===
          (node.marks ?? []).length
      );
    default:
      return false;
  }
}

function contentError(doc) {
  if (!supported(doc)) return { pointer: "/content", code: "invalid" };
  const n = momentLength(doc);
  if (n === 0) return { pointer: "/content", code: "required" };
  if (n > 5000) return { pointer: "/content", code: "tooLong" };
  return null;
}

export function createService() {
  const service = {
    state: null,
    reset() {
      const seed = seedPosts();
      this.state = {
        accounts: clone(accounts),
        posts: seed.posts,
        comments: seed.comments,
        mode: "normal", // normal | error | expired | lost | slow
        empty: false,
        seq: 1,
        clock: Date.parse("2026-12-09T04:00:00Z"),
      };
    },
    async call(name, session, ...args) {
      const s = this.state;
      await new Promise((r) => setTimeout(r, s.mode === "slow" ? 1500 : 250));
      if (s.mode === "error") throw new ApiError(500, "internal-error");
      const write = !["listPosts", "getPost", "listComments"].includes(name);
      const actor = session ? s.accounts[session] : null;
      if (write && s.mode === "expired")
        throw new ApiError(401, "invalid-access-token");
      // Reads never reject a token; ineligible tokens read as signed out (spec BR-002).
      const viewer = actor && actor.status === "active" ? session : null;
      if (write) {
        if (!actor) throw new ApiError(401, "invalid-access-token");
        if (actor.status !== "active") throw new ApiError(403, "access-denied");
      }
      const result = ops[name](write ? session : viewer, ...args);
      // "Lost response": the write is applied, then the response never arrives.
      if (write && s.mode === "lost") {
        s.mode = "normal";
        throw new ApiError(0, "network");
      }
      return clone(result);
    },
  };

  const now = () => {
    service.state.clock += 60_000;
    return new Date(service.state.clock).toISOString();
  };
  const active = (id) => service.state.accounts[id]?.status === "active";
  const visible = (p) => p && p.state === "published" && active(p.author);
  const findVisible = (id) => {
    const p = service.state.posts.find((x) => x.id === id);
    if (!visible(p)) throw new ApiError(404, "post-not-found");
    return p;
  };
  const author = (id) => ({
    displayName: service.state.accounts[id].name,
    avatarUrl: null,
  });
  const visibleComments = (postId) =>
    service.state.comments
      .filter((c) => c.post === postId && !c.deleted && active(c.author))
      .sort((a, b) => a.at.localeCompare(b.at) || a.id.localeCompare(b.id));

  const viewPost = (p, viewer) => {
    const rev = p.revisions.at(-1);
    const own = viewer === p.author && p.kind !== "promotion";
    return {
      postId: p.id,
      kind: "moment",
      revision: p.revisions.length,
      author: author(p.author),
      content: rev.content,
      publishedAt: p.publishedAt,
      editedAt: p.revisions.length > 1 ? rev.at : null,
      likeCount: p.likes.filter(active).length,
      commentCount: visibleComments(p.id).length,
      viewer: viewer
        ? {
            likedByMe: p.likes.includes(viewer),
            canEdit: own,
            canWithdraw: own,
          }
        : null,
    };
  };
  const viewComment = (c, viewer) => ({
    commentId: c.id,
    text: c.body,
    author: author(c.author),
    createdAt: c.at,
    viewer: viewer ? { canDelete: viewer === c.author } : null,
  });
  const page = (items, cursor, limit = PAGE) => {
    const start = cursor ? Number(cursor) : 0;
    if (Number.isNaN(start)) throw new ApiError(400, "invalid-post-list-query");
    const next = start + limit < items.length ? String(start + limit) : null;
    return { slice: items.slice(start, start + limit), nextCursor: next };
  };
  const member = (session) => {
    if (service.state.accounts[session].role !== "member")
      throw new ApiError(403, "access-denied");
  };
  const ownMoment = (session, id) => {
    const p = findVisible(id);
    if (p.author !== session) throw new ApiError(403, "not-author");
    return p;
  };

  const ops = {
    listPosts(viewer, cursor) {
      const s = service.state;
      const items = s.empty
        ? []
        : s.posts
            .filter(visible)
            .sort(
              (a, b) =>
                b.publishedAt.localeCompare(a.publishedAt) ||
                a.id.localeCompare(b.id),
            );
      const { slice, nextCursor } = page(items, cursor);
      return { items: slice.map((p) => viewPost(p, viewer)), nextCursor };
    },
    getPost(viewer, id) {
      return viewPost(findVisible(id), viewer);
    },
    likePost(session, id) {
      const p = findVisible(id);
      if (!p.likes.includes(session)) p.likes.push(session);
      return {
        postId: id,
        likeCount: p.likes.filter(active).length,
        likedByMe: true,
      };
    },
    unlikePost(session, id) {
      const p = findVisible(id);
      p.likes = p.likes.filter((a) => a !== session);
      return {
        postId: id,
        likeCount: p.likes.filter(active).length,
        likedByMe: false,
      };
    },
    listComments(viewer, id, cursor) {
      findVisible(id);
      const { slice, nextCursor } = page(visibleComments(id), cursor);
      return { items: slice.map((c) => viewComment(c, viewer)), nextCursor };
    },
    addComment(session, id, text, key) {
      findVisible(id);
      const s = service.state;
      const body = String(text).trim();
      const prior = s.comments.find(
        (c) => c.author === session && c.key === key,
      );
      if (prior) {
        if (prior.post !== id || prior.digest !== body)
          throw new ApiError(409, "idempotency-key-reused");
        if (prior.deleted) throw new ApiError(404, "post-not-found");
        return { status: 200, comment: viewComment(prior, session) };
      }
      const n = [...body].length;
      if (n === 0 || n > 1000)
        throw new ApiError(422, "invalid-input", {
          errors: [{ pointer: "/text", code: n ? "tooLong" : "required" }],
        });
      const c = {
        id: `c${++s.seq}`,
        post: id,
        author: session,
        body,
        at: now(),
        key,
        digest: body,
      };
      s.comments.push(c);
      return { status: 201, comment: viewComment(c, session) };
    },
    deleteComment(session, postId, commentId) {
      findVisible(postId);
      const c = service.state.comments.find(
        (x) => x.id === commentId && x.post === postId,
      );
      if (!c || (c.deleted && c.author !== session) || !active(c.author))
        throw new ApiError(404, "comment-not-found");
      if (c.author !== session) throw new ApiError(403, "not-author");
      c.deleted = true;
      c.body = null;
      return null;
    },
    publishMoment(session, content, key) {
      member(session);
      const s = service.state;
      const digest = JSON.stringify(content);
      const prior = s.posts.find((x) => x.author === session && x.key === key);
      if (prior) {
        if (prior.digest !== digest)
          throw new ApiError(409, "idempotency-key-reused");
        if (!visible(prior)) throw new ApiError(404, "post-not-found");
        return { status: 200, post: viewPost(prior, session) };
      }
      const err = contentError(content);
      if (err) throw new ApiError(422, "invalid-input", { errors: [err] });
      const at = now();
      const p = {
        id: `m-new-${++s.seq}`,
        author: session,
        revisions: [{ content, at }],
        publishedAt: at,
        state: "published",
        likes: [],
        key,
        digest,
      };
      s.empty = false;
      s.posts.push(p);
      return { status: 201, post: viewPost(p, session) };
    },
    editMoment(session, id, revision, content) {
      member(session);
      const p = ownMoment(session, id);
      if (revision !== p.revisions.length)
        throw new ApiError(409, "post-revision-stale", {
          currentPost: viewPost(p, session),
        });
      const err = contentError(content);
      if (err) throw new ApiError(422, "invalid-input", { errors: [err] });
      p.revisions.push({ content, at: now() });
      return viewPost(p, session);
    },
    withdrawMoment(session, id) {
      member(session);
      const p = service.state.posts.find((x) => x.id === id);
      if (p && p.author === session && p.state === "withdrawn") return null;
      ownMoment(session, id);
      p.state = "withdrawn";
      return null;
    },
  };

  service.reset();
  return service;
}
