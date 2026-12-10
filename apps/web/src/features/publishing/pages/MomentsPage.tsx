import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useRef } from "react";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  LiveAnnouncer,
  Panel,
  Spinner,
  usePageHeading,
} from "@/shared/ui";
import {
  listPosts,
  publishingQueryKeys,
  viewerKey,
} from "../api/publishingApi";
import type { Post } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";
import { cardActionAttribute } from "../model/cardAction";
import { changesMark, reapplyChangesSince } from "../model/likeCache";
import { describePublishingProblem } from "../model/publishingProblem";
import { usePostActions } from "../model/usePostActions";
import { PostCard } from "../ui/PostCard";
import { MomentComposer } from "../ui/MomentComposer";
import { SignInDialog } from "../ui/SignInDialog";

export interface MomentsPageProps {
  client: HttpClient;
  status: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
}

/** The public Moments feed, newest first, ten posts at a time. */
export function MomentsPage({ client, status, account }: MomentsPageProps) {
  const { locale } = useLocale();
  const copy = publishingMessages[locale];
  const heading = usePageHeading(copy.feedTitle);
  const queryClient = useQueryClient();
  const queryKey = publishingQueryKeys.feed(viewerKey(account?.id));
  const { actions, signInDialog, announcement } = usePostActions({
    client,
    status,
    account,
    // The post left the feed with the control that had focus.
    onGone: () => heading.current?.focus(),
  });

  // A read waits for the session to settle, so a member's first read
  // already carries their like state.
  const feed = useInfiniteQuery({
    queryKey,
    queryFn: ({ pageParam, signal }) =>
      listPosts(client, { cursor: pageParam, signal }),
    initialPageParam: null as string | null,
    getNextPageParam: (page) => page.nextCursor,
    enabled: status !== "restoring",
  });

  // Pages never repeat a post that stays visible, but a post is shown once
  // even if a page did.
  const posts = useMemo(() => {
    const seen = new Set<string>();
    const shown: Post[] = [];
    for (const page of feed.data?.pages ?? []) {
      for (const post of page.items) {
        if (seen.has(post.postId)) continue;
        seen.add(post.postId);
        shown.push(post);
      }
    }
    return shown;
  }, [feed.data]);

  const list = useRef<HTMLOListElement>(null);
  const retryMore = useRef<HTMLButtonElement>(null);
  // Show more focuses the first post of the page it added, once that page
  // is shown. A page that added nothing, or failed, leaves focus alone.
  const focusFrom = useRef<number | null>(null);
  useEffect(() => {
    if (focusFrom.current === null || feed.isFetchingNextPage) return;
    const first = focusFrom.current;
    focusFrom.current = null;
    if (posts.length <= first) return;
    list.current?.children[first]
      ?.querySelector<HTMLElement>(`[${cardActionAttribute}]`)
      ?.focus();
  }, [posts, feed.isFetchingNextPage]);

  useEffect(() => {
    if (feed.isFetchNextPageError) retryMore.current?.focus();
  }, [feed.isFetchNextPageError]);

  const showMore = async () => {
    if (feed.isFetchingNextPage) return;
    focusFrom.current = posts.length;
    const mark = changesMark(queryClient, actions.viewerKey);
    const result = await feed.fetchNextPage();
    // Likes and removals made while the page loaded are written again.
    reapplyChangesSince(queryClient, actions.viewerKey, mark);
    if (
      result.isFetchNextPageError &&
      describePublishingProblem(result.error).kind === "invalidListQuery"
    ) {
      // The cursor is no longer accepted, so the feed starts again. The list
      // is replaced while it reloads, so focus moves to the heading.
      heading.current?.focus();
      await queryClient.resetQueries({ queryKey, exact: true });
    }
  };

  let body;
  if (feed.isPending) {
    body = (
      <p role="status">
        <Spinner label={copy.loading} />
      </p>
    );
  } else if (feed.isError && !feed.isFetchNextPageError) {
    body = (
      <Panel role="alert" className="space-y-3">
        <h2 className="text-lg font-bold">{copy.errorTitle}</h2>
        <p>{copy.errorBody}</p>
        <Button
          variant="primary"
          onClick={() => {
            // The panel is replaced while the feed reloads.
            heading.current?.focus();
            void feed.refetch();
          }}
        >
          {copy.tryAgain}
        </Button>
      </Panel>
    );
  } else if (posts.length === 0) {
    body = (
      <Panel className="space-y-2">
        <h2 className="text-lg font-bold">{copy.emptyTitle}</h2>
        <p>{copy.emptyBody}</p>
      </Panel>
    );
  } else {
    body = (
      <>
        <ol ref={list} aria-label={copy.feedLabel} className="space-y-4">
          {posts.map((post) => (
            <li key={post.postId}>
              <PostCard post={post} headingLevel={2} actions={actions} />
            </li>
          ))}
        </ol>
        <div className="flex flex-col items-center gap-3">
          {feed.isFetchNextPageError && (
            <div
              role="alert"
              className="flex flex-wrap items-center justify-center gap-3 font-medium text-[var(--error)]"
            >
              <p>{copy.actionFailed}</p>
              <Button ref={retryMore} onClick={() => void showMore()}>
                {copy.tryAgain}
              </Button>
            </div>
          )}
          {feed.hasNextPage ? (
            !feed.isFetchNextPageError && (
              <Button onClick={() => void showMore()}>
                {feed.isFetchingNextPage ? (
                  <Spinner label={copy.showMore} />
                ) : (
                  copy.showMore
                )}
              </Button>
            )
          ) : (
            <p className="text-[var(--muted)]">{copy.allShown}</p>
          )}
        </div>
      </>
    );
  }

  return (
    <div className="mx-auto w-full max-w-[42rem] space-y-6">
      <div className="space-y-2">
        <h1
          ref={heading}
          tabIndex={-1}
          className="text-[length:var(--font-title)] leading-tight font-bold text-[var(--text)]"
        >
          {copy.feedTitle}
        </h1>
        <p className="text-[var(--muted)]">{copy.feedIntro}</p>
      </div>
      {(status === "unauthenticated" ||
        (status === "authenticated" && account?.role === "member")) && (
        <MomentComposer key={actions.viewerKey} actions={actions} />
      )}
      {body}
      <SignInDialog {...signInDialog} />
      <LiveAnnouncer announcement={announcement} testId="moments-announcer" />
    </div>
  );
}
