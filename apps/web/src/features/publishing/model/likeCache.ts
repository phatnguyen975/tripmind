import type { InfiniteData, QueryClient } from "@tanstack/react-query";
import { publishingQueryKeys } from "../api/publishingApi";
import type { LikeState, Post, PostPage } from "../api/publishingSchemas";

/** A change a response made to the displayed posts. */
type Patch =
  | { kind: "like"; state: LikeState }
  | { kind: "edit"; saved: Post }
  | { kind: "gone"; postId: string };

// A feed page that is loading writes back the pages it started with, so
// changes made meanwhile are logged here and applied again when it lands.
const patchesKey = (viewerKey: string) =>
  ["publishing", viewerKey, "patches"] as const;

function updateFeed(
  queryClient: QueryClient,
  viewerKey: string,
  update: (items: Post[]) => Post[],
) {
  queryClient.setQueryData<InfiniteData<PostPage>>(
    publishingQueryKeys.feed(viewerKey),
    (data) =>
      data && {
        ...data,
        pages: data.pages.map((page) => ({
          ...page,
          items: update(page.items),
        })),
      },
  );
}

function withLike(post: Post, state: LikeState): Post {
  return {
    ...post,
    likeCount: state.likeCount,
    // A like is accepted only for an active account, which always reads its
    // viewer state; the fallback keeps the author controls closed.
    viewer: {
      canEdit: false,
      canWithdraw: false,
      ...post.viewer,
      likedByMe: state.likedByMe,
    },
  };
}

function write(queryClient: QueryClient, viewerKey: string, patch: Patch) {
  if (patch.kind === "gone") {
    updateFeed(queryClient, viewerKey, (items) =>
      items.filter((post) => post.postId !== patch.postId),
    );
    return;
  }
  if (patch.kind === "edit") {
    const { saved } = patch;
    const apply = (post: Post): Post => {
      if (post.postId !== saved.postId || post.revision >= saved.revision)
        return post;
      return {
        ...post,
        revision: saved.revision,
        content: saved.content,
        editedAt: saved.editedAt,
      };
    };
    updateFeed(queryClient, viewerKey, (items) => items.map(apply));
    queryClient.setQueryData<Post>(
      publishingQueryKeys.post(viewerKey, saved.postId),
      (post) => post && apply(post),
    );
    return;
  }
  const { state } = patch;
  updateFeed(queryClient, viewerKey, (items) =>
    items.map((post) =>
      post.postId === state.postId ? withLike(post, state) : post,
    ),
  );
  queryClient.setQueryData<Post>(
    publishingQueryKeys.post(viewerKey, state.postId),
    (post) => post && withLike(post, state),
  );
}

function record(queryClient: QueryClient, viewerKey: string, patch: Patch) {
  const feed = queryClient.getQueryState(publishingQueryKeys.feed(viewerKey));
  // Only a load in progress can write over the change.
  if (feed?.fetchStatus === "fetching") {
    queryClient.setQueryData<Patch[]>(patchesKey(viewerKey), (patches = []) => [
      ...patches,
      patch,
    ]);
  }
  write(queryClient, viewerKey, patch);
}

/** Shows a like response in the feed and on the post page. */
export function applyLikeState(
  queryClient: QueryClient,
  viewerKey: string,
  state: LikeState,
) {
  record(queryClient, viewerKey, { kind: "like", state });
}

export function applyMomentEdit(
  queryClient: QueryClient,
  viewerKey: string,
  saved: Post,
) {
  record(queryClient, viewerKey, { kind: "edit", saved });
}

/** Removes a post that is no longer visible from the displayed feed. */
export function removeFromFeed(
  queryClient: QueryClient,
  viewerKey: string,
  postId: string,
) {
  record(queryClient, viewerKey, { kind: "gone", postId });
}

/** Marks the start of a feed page load, for `reapplyChangesSince`. */
export function changesMark(queryClient: QueryClient, viewerKey: string) {
  return queryClient.getQueryData<Patch[]>(patchesKey(viewerKey))?.length ?? 0;
}

/**
 * Applies again the changes made while a feed page loaded, which the loaded
 * page wrote over, and forgets the log.
 */
export function reapplyChangesSince(
  queryClient: QueryClient,
  viewerKey: string,
  mark: number,
) {
  const patches = queryClient.getQueryData<Patch[]>(patchesKey(viewerKey));
  for (const patch of patches?.slice(mark) ?? []) {
    write(queryClient, viewerKey, patch);
  }
  queryClient.setQueryData<Patch[]>(patchesKey(viewerKey), []);
}
