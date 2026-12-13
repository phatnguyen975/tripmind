import {
  createInitialAccounts,
  createInitialPosts,
  docFromText,
} from "./fixtures.js";

function extractPlainText(doc) {
  if (!doc || !Array.isArray(doc.content)) return "";
  return doc.content
    .map((block) =>
      Array.isArray(block.content)
        ? block.content.map((node) => node.text || "").join("")
        : "",
    )
    .join("\n")
    .trim();
}

export function createPublishingService() {
  let accounts = createInitialAccounts();
  let posts = createInitialPosts();
  let idempotencyMap = new Map();
  let serverMode = "normal"; // normal | upload_fail | stale_revision | lost_response

  function reset() {
    accounts = createInitialAccounts();
    posts = createInitialPosts();
    idempotencyMap = new Map();
    serverMode = "normal";
  }

  function setServerMode(mode) {
    serverMode = mode;
  }

  function getServerMode() {
    return serverMode;
  }

  function getAccounts() {
    return accounts;
  }

  function toggleBusinessSuspension(accountKey) {
    const acc = accounts[accountKey];
    if (!acc) return null;
    acc.status = acc.status === "active" ? "suspended" : "active";
    return acc.status;
  }

  function isPostVisible(post) {
    const author = accounts[post.authorKey];
    return (
      post.state === "published" && Boolean(author && author.status === "active")
    );
  }

  function projectPublicPost(post, viewerKey) {
    const author = accounts[post.authorKey];
    const currentRev = post.revisions[post.revisions.length - 1];
    const activeLikes = post.likes.filter(
      (k) => accounts[k]?.status === "active",
    );
    const activeComments = post.comments.filter(
      (c) => accounts[c.authorKey]?.status === "active",
    );
    const viewer = viewerKey && accounts[viewerKey]?.status === "active"
      ? {
          likedByMe: activeLikes.includes(viewerKey),
          canEdit:
            viewerKey === post.authorKey &&
            (post.kind === "moment" ||
              ["pending_review", "published", "rejected"].includes(post.state)),
          canWithdraw:
            viewerKey === post.authorKey &&
            ["pending_review", "published", "rejected"].includes(post.state),
        }
      : null;

    return {
      postId: post.postId,
      kind: post.kind,
      revision: post.currentRevision,
      author: {
        displayName: author.displayName,
        avatarUrl: author.avatarUrl,
      },
      content: currentRev.content,
      images: currentRev.images || [],
      publishedAt: post.publishedAt,
      editedAt:
        post.kind === "moment" && post.currentRevision > 1
          ? currentRev.submittedAt
          : null,
      likeCount: activeLikes.length,
      commentCount: activeComments.length,
      viewer,
      comments: activeComments.map((c) => ({
        id: c.id,
        authorName: accounts[c.authorKey].displayName,
        text: c.text,
        createdAt: c.createdAt,
        canDelete: viewerKey === c.authorKey,
      })),
    };
  }

  function listPublicFeed(viewerKey) {
    return posts
      .filter(isPostVisible)
      .sort((a, b) => new Date(b.publishedAt) - new Date(a.publishedAt))
      .map((p) => projectPublicPost(p, viewerKey));
  }

  function getPublicPost(postId, viewerKey) {
    const post = posts.find((p) => p.postId === postId);
    if (!post || !isPostVisible(post)) {
      return { ok: false, status: 404, type: "post-not-found" };
    }
    return { ok: true, data: projectPublicPost(post, viewerKey) };
  }

  function toggleLike(postId, viewerKey) {
    if (!viewerKey || accounts[viewerKey]?.status !== "active") {
      return { ok: false, status: 401, type: "invalid-access-token" };
    }
    const post = posts.find((p) => p.postId === postId);
    if (!post || !isPostVisible(post)) {
      return { ok: false, status: 404, type: "post-not-found" };
    }
    const idx = post.likes.indexOf(viewerKey);
    if (idx === -1) {
      post.likes.push(viewerKey);
    } else {
      post.likes.splice(idx, 1);
    }
    return { ok: true, likedByMe: idx === -1 };
  }

  function addComment(postId, viewerKey, text) {
    if (!viewerKey || accounts[viewerKey]?.status !== "active") {
      return { ok: false, status: 401, type: "invalid-access-token" };
    }
    const post = posts.find((p) => p.postId === postId);
    if (!post || !isPostVisible(post)) {
      return { ok: false, status: 404, type: "post-not-found" };
    }
    const trimmed = (text || "").trim();
    if (!trimmed) {
      return { ok: false, status: 422, type: "invalid-input", field: "text" };
    }
    if ([...trimmed].length > 1000) {
      return { ok: false, status: 422, type: "invalid-input", field: "text" };
    }
    post.comments.push({
      id: `c-${Date.now()}`,
      authorKey: viewerKey,
      text: trimmed,
      createdAt: new Date().toISOString(),
    });
    return { ok: true };
  }

  function projectBusinessPromotion(post) {
    const currentRev = post.revisions[post.revisions.length - 1];
    return {
      postId: post.postId,
      revision: post.currentRevision,
      state: post.state,
      content: currentRev.content,
      images: currentRev.images || [],
      createdAt: post.createdAt,
      submittedAt: currentRev.submittedAt,
      publishedAt: post.publishedAt,
      moderationHistory: [...post.moderationHistory]
        .reverse()
        .map(({ id, revision, decision, recordedAt, reason }) => ({
          id,
          revision,
          decision,
          recordedAt,
          reason,
        })),
    };
  }

  function listBusinessPromotions(actorKey, stateFilter = "all") {
    const actor = accounts[actorKey];
    if (!actor) return { ok: false, status: 401, type: "invalid-access-token" };
    if (actor.role !== "business" || actor.status !== "active") {
      return { ok: false, status: 403, type: "access-denied" };
    }
    const items = posts
      .filter((p) => p.kind === "promotion" && p.authorKey === actorKey)
      .filter((p) => stateFilter === "all" || p.state === stateFilter)
      .sort((a, b) => new Date(b.createdAt) - new Date(a.createdAt))
      .map(projectBusinessPromotion);
    return { ok: true, items };
  }

  function getBusinessPromotion(actorKey, postId) {
    const actor = accounts[actorKey];
    if (!actor) return { ok: false, status: 401, type: "invalid-access-token" };
    if (actor.role !== "business" || actor.status !== "active") {
      return { ok: false, status: 403, type: "access-denied" };
    }
    const post = posts.find(
      (p) =>
        p.postId === postId &&
        p.kind === "promotion" &&
        p.authorKey === actorKey,
    );
    if (!post) return { ok: false, status: 404, type: "post-not-found" };
    return { ok: true, data: projectBusinessPromotion(post) };
  }

  function createPromotion(actorKey, { text, images, idempotencyKey }) {
    const actor = accounts[actorKey];
    if (!actor) return { ok: false, status: 401, type: "invalid-access-token" };
    if (actor.role !== "business" || actor.status !== "active") {
      return { ok: false, status: 403, type: "access-denied" };
    }
    const trimmed = (text || "").trim();
    const len = [...trimmed].length;
    if (len === 0) {
      return { ok: false, status: 422, type: "invalid-input", code: "required" };
    }
    if (len > 5000) {
      return { ok: false, status: 422, type: "invalid-input", code: "tooLong" };
    }
    if (images.length > 4) {
      return { ok: false, status: 422, type: "invalid-input", code: "tooMany" };
    }
    const digest = `${trimmed}::${images.map((i) => i.imageId).join(",")}`;
    const cacheKey = `${actorKey}::${idempotencyKey}`;
    if (idempotencyMap.has(cacheKey)) {
      const prev = idempotencyMap.get(cacheKey);
      if (prev.digest !== digest) {
        return { ok: false, status: 409, type: "idempotency-key-reused" };
      }
      const existing = posts.find((p) => p.postId === prev.postId);
      return {
        ok: true,
        status: 200,
        replay: true,
        data: projectBusinessPromotion(existing),
      };
    }

    if (serverMode === "upload_fail" && images.length > 0) {
      serverMode = "normal";
      return { ok: false, status: 503, type: "media-upload-unavailable" };
    }

    const now = new Date().toISOString();
    const newPost = {
      postId: crypto.randomUUID(),
      kind: "promotion",
      authorKey: actorKey,
      state: "pending_review",
      currentRevision: 1,
      createdAt: now,
      submittedAt: now,
      publishedAt: null,
      createKey: idempotencyKey,
      revisions: [
        {
          revision: 1,
          content: docFromText(trimmed),
          images: [...images],
          submittedAt: now,
        },
      ],
      moderationHistory: [],
      likes: [],
      comments: [],
    };
    posts.push(newPost);
    idempotencyMap.set(cacheKey, { postId: newPost.postId, digest });

    if (serverMode === "lost_response") {
      serverMode = "normal";
      return { ok: false, status: 0, type: "network-lost" };
    }

    return { ok: true, status: 201, data: projectBusinessPromotion(newPost) };
  }

  function editPromotion(actorKey, postId, { revision, text, images }) {
    const actor = accounts[actorKey];
    if (!actor) return { ok: false, status: 401, type: "invalid-access-token" };
    if (actor.role !== "business" || actor.status !== "active") {
      return { ok: false, status: 403, type: "access-denied" };
    }
    const post = posts.find(
      (p) =>
        p.postId === postId &&
        p.kind === "promotion" &&
        p.authorKey === actorKey,
    );
    if (!post) return { ok: false, status: 404, type: "post-not-found" };
    if (["withdrawn", "removed"].includes(post.state)) {
      return { ok: false, status: 409, type: "promotion-state-conflict" };
    }
    if (serverMode === "stale_revision") {
      serverMode = "normal";
      const latestRev = post.revisions[post.revisions.length - 1];
      post.currentRevision += 1;
      post.revisions.push({
        revision: post.currentRevision,
        content: docFromText(
          `${extractPlainText(latestRev.content)} (Cập nhật từ tab khác)`,
        ),
        images: [...latestRev.images],
        submittedAt: new Date().toISOString(),
      });
      post.state = "pending_review";
      post.publishedAt = null;
    }
    if (post.currentRevision !== revision) {
      return {
        ok: false,
        status: 409,
        type: "post-revision-stale",
        currentPromotion: projectBusinessPromotion(post),
      };
    }
    const trimmed = (text || "").trim();
    if (!trimmed) {
      return { ok: false, status: 422, type: "invalid-input", code: "required" };
    }
    if ([...trimmed].length > 5000) {
      return { ok: false, status: 422, type: "invalid-input", code: "tooLong" };
    }
    if (images.length > 4) {
      return { ok: false, status: 422, type: "invalid-input", code: "tooMany" };
    }
    if (serverMode === "upload_fail" && images.length > 0) {
      serverMode = "normal";
      return { ok: false, status: 503, type: "media-upload-unavailable" };
    }

    const now = new Date().toISOString();
    post.currentRevision += 1;
    post.state = "pending_review";
    post.publishedAt = null;
    post.submittedAt = now;
    post.revisions.push({
      revision: post.currentRevision,
      content: docFromText(trimmed),
      images: [...images],
      submittedAt: now,
    });
    return { ok: true, data: projectBusinessPromotion(post) };
  }

  function withdrawPromotion(actorKey, postId) {
    const actor = accounts[actorKey];
    if (!actor) return { ok: false, status: 401, type: "invalid-access-token" };
    if (actor.role !== "business" || actor.status !== "active") {
      return { ok: false, status: 403, type: "access-denied" };
    }
    const post = posts.find(
      (p) =>
        p.postId === postId &&
        p.kind === "promotion" &&
        p.authorKey === actorKey,
    );
    if (!post) return { ok: false, status: 404, type: "post-not-found" };
    if (post.state === "removed") {
      return { ok: false, status: 409, type: "promotion-state-conflict" };
    }
    post.state = "withdrawn";
    post.publishedAt = null;
    return { ok: true };
  }

  function projectAdminPromotion(post) {
    const author = accounts[post.authorKey];
    return {
      postId: post.postId,
      revision: post.currentRevision,
      state: post.state,
      author: {
        accountId: author.accountId,
        displayName: author.displayName,
        avatarUrl: author.avatarUrl,
        status: author.status,
      },
      createdAt: post.createdAt,
      submittedAt: post.submittedAt,
      publishedAt: post.publishedAt,
      revisions: [...post.revisions].reverse(),
      moderationHistory: [...post.moderationHistory].reverse().map((ev) => ({
        id: ev.id,
        revision: ev.revision,
        decision: ev.decision,
        recordedAt: ev.recordedAt,
        reason: ev.reason,
        actedBy: {
          accountId: accounts[ev.actedByKey].accountId,
          displayName: accounts[ev.actedByKey].displayName,
          email: accounts[ev.actedByKey].email,
        },
      })),
    };
  }

  function listAdminPromotions(actorKey, stateFilter = "pending_review") {
    const actor = accounts[actorKey];
    if (!actor) return { ok: false, status: 401, type: "invalid-access-token" };
    if (actor.role !== "admin" || actor.status !== "active") {
      return { ok: false, status: 403, type: "access-denied" };
    }
    const items = posts
      .filter((p) => p.kind === "promotion")
      .filter((p) => stateFilter === "all" || p.state === stateFilter)
      .sort((a, b) =>
        stateFilter === "pending_review"
          ? new Date(a.createdAt) - new Date(b.createdAt)
          : new Date(b.createdAt) - new Date(a.createdAt),
      )
      .map(projectAdminPromotion);
    return { ok: true, items };
  }

  function getAdminPromotion(actorKey, postId) {
    const actor = accounts[actorKey];
    if (!actor) return { ok: false, status: 401, type: "invalid-access-token" };
    if (actor.role !== "admin" || actor.status !== "active") {
      return { ok: false, status: 403, type: "access-denied" };
    }
    const post = posts.find(
      (p) => p.postId === postId && p.kind === "promotion",
    );
    if (!post) return { ok: false, status: 404, type: "post-not-found" };
    return { ok: true, data: projectAdminPromotion(post) };
  }

  function moderatePromotion(actorKey, postId, { action, revision, reason }) {
    const actor = accounts[actorKey];
    if (!actor) return { ok: false, status: 401, type: "invalid-access-token" };
    if (actor.role !== "admin" || actor.status !== "active") {
      return { ok: false, status: 403, type: "access-denied" };
    }
    const post = posts.find(
      (p) => p.postId === postId && p.kind === "promotion",
    );
    if (!post) return { ok: false, status: 404, type: "post-not-found" };

    const trimmedReason = (reason || "").trim();
    if (action !== "approve" && !trimmedReason) {
      return { ok: false, status: 422, type: "invalid-input", field: "reason" };
    }
    if ([...trimmedReason].length > 500) {
      return { ok: false, status: 422, type: "invalid-input", field: "reason" };
    }

    if (
      (action === "approve" || action === "reject") &&
      post.state !== "pending_review"
    ) {
      return { ok: false, status: 409, type: "promotion-state-conflict" };
    }
    if (action === "remove" && post.state !== "published") {
      return { ok: false, status: 409, type: "promotion-state-conflict" };
    }
    if (
      action === "approve" &&
      accounts[post.authorKey]?.status !== "active"
    ) {
      return { ok: false, status: 409, type: "promotion-owner-suspended" };
    }
    if (post.currentRevision !== revision) {
      return {
        ok: false,
        status: 409,
        type: "post-revision-stale",
        currentPromotion: projectAdminPromotion(post),
      };
    }

    const now = new Date().toISOString();
    if (action === "approve") {
      post.state = "published";
      post.publishedAt = now;
    } else if (action === "reject") {
      post.state = "rejected";
      post.publishedAt = null;
    } else if (action === "remove") {
      post.state = "removed";
      post.publishedAt = null;
    }

    post.moderationHistory.push({
      id: crypto.randomUUID(),
      revision: post.currentRevision,
      decision: action,
      recordedAt: now,
      reason: trimmedReason || null,
      actedByKey: actorKey,
    });
    return { ok: true, data: projectAdminPromotion(post) };
  }

  return {
    reset,
    setServerMode,
    getServerMode,
    getAccounts,
    toggleBusinessSuspension,
    listPublicFeed,
    getPublicPost,
    toggleLike,
    addComment,
    listBusinessPromotions,
    getBusinessPromotion,
    createPromotion,
    editPromotion,
    withdrawPromotion,
    listAdminPromotions,
    getAdminPromotion,
    moderatePromotion,
    extractPlainText,
  };
}
