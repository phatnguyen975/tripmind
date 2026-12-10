import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronLeft } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  LiveAnnouncer,
  Panel,
  Spinner,
  usePageHeading,
} from "@/shared/ui";
import { getPost, publishingQueryKeys, viewerKey } from "../api/publishingApi";
import { publishingMessages } from "../locales/messages";
import { describePublishingProblem } from "../model/publishingProblem";
import { usePostActions } from "../model/usePostActions";
import { PostCard } from "../ui/PostCard";
import { CommentList } from "../ui/CommentList";
import { SignInDialog } from "../ui/SignInDialog";

export interface PostPageProps {
  client: HttpClient;
  status: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
  postId: string;
}

const titleClass =
  "text-[length:var(--font-title)] leading-tight font-bold text-[var(--text)]";
const linkClass =
  "inline-flex min-h-11 items-center gap-1 rounded-[var(--radius-control)] font-semibold text-[var(--route)] underline underline-offset-4";

/**
 * One visible moment: its card, whose author name is the page heading, and
 * the area for its comments. A moment that is not visible is not found.
 */
export function PostPage({ client, status, account, postId }: PostPageProps) {
  const { locale } = useLocale();
  const copy = publishingMessages[locale];
  const back = useRef<HTMLAnchorElement>(null);
  const commentsHeading = useRef<HTMLHeadingElement>(null);
  const queryClient = useQueryClient();
  const queryKey = publishingQueryKeys.post(viewerKey(account?.id), postId);
  // A like can find the moment withdrawn after it was shown.
  const [gone, setGone] = useState(false);
  const { actions, signInDialog, announcement } = usePostActions({
    client,
    status,
    account,
    onGone: () => {
      setGone(true);
      // Coming back to this page reads the moment again instead of
      // showing it from the cache.
      queryClient.removeQueries({ queryKey, exact: true });
    },
  });

  const post = useQuery({
    queryKey,
    queryFn: ({ signal }) => getPost(client, postId, signal),
    // A read waits for the session to settle, so a member's first read
    // already carries their like state.
    enabled: status !== "restoring",
  });
  const notFound =
    gone ||
    (post.isError &&
      describePublishingProblem(post.error).kind === "postNotFound");

  const title = notFound
    ? copy.notFoundTitle
    : post.isSuccess
      ? // A function keeps "$" patterns in the name as written.
        copy.postDocumentTitle.replace(
          "{name}",
          () => post.data.author.displayName,
        )
      : post.isError
        ? copy.errorTitle
        : copy.feedTitle;
  const heading = usePageHeading(title, !post.isPending || gone);

  // The card that had focus is replaced by the not-found state.
  useEffect(() => {
    if (gone) heading.current?.focus();
  }, [gone, heading]);

  const dialogs = (
    <>
      <SignInDialog {...signInDialog} />
      <LiveAnnouncer announcement={announcement} testId="moments-announcer" />
    </>
  );

  if (notFound) {
    return (
      <div className="mx-auto w-full max-w-[42rem]">
        <Panel className="space-y-3">
          <h1 ref={heading} tabIndex={-1} className={titleClass}>
            {copy.notFoundTitle}
          </h1>
          <p>{copy.notFoundBody}</p>
          <Link to="/moments" className={linkClass}>
            {copy.back}
          </Link>
        </Panel>
        {dialogs}
      </div>
    );
  }

  let body;
  if (post.isPending) {
    body = (
      <p role="status">
        <Spinner label={copy.loading} />
      </p>
    );
  } else if (post.isError) {
    body = (
      <Panel role="alert" className="space-y-3">
        <h1 ref={heading} tabIndex={-1} className={titleClass}>
          {copy.errorTitle}
        </h1>
        <p>{copy.errorBody}</p>
        <Button
          variant="primary"
          onClick={() => {
            // The panel is replaced while the moment reloads.
            back.current?.focus();
            void post.refetch();
          }}
        >
          {copy.tryAgain}
        </Button>
      </Panel>
    );
  } else {
    body = (
      <>
        <PostCard
          post={post.data}
          headingLevel={1}
          headingRef={heading}
          actions={actions}
          onComment={() => {
            commentsHeading.current?.focus();
            commentsHeading.current?.scrollIntoView({ block: "center" });
          }}
        />
        <section
          aria-labelledby="moment-comments"
          className="min-w-0 space-y-3 rounded-[var(--radius-surface)] border border-[var(--line)]/40 bg-[var(--surface)] p-5 sm:p-7"
        >
          <h2
            id="moment-comments"
            ref={commentsHeading}
            tabIndex={-1}
            className="text-lg font-bold"
          >
            {copy.commentsTitle}
          </h2>
          <CommentList
            client={client}
            postId={postId}
            accountId={account?.id ?? null}
            enabled={post.isSuccess && status !== "restoring"}
            actions={actions}
            commentCount={post.data.commentCount}
            onCountChange={(commentCount) => {
              queryClient.setQueryData(queryKey, {
                ...post.data,
                commentCount,
              });
              void queryClient.invalidateQueries({
                queryKey: publishingQueryKeys.feed(viewerKey(account?.id)),
              });
            }}
          />
        </section>
      </>
    );
  }

  return (
    <div className="mx-auto w-full max-w-[42rem] space-y-6">
      <Link ref={back} to="/moments" className={linkClass}>
        <ChevronLeft size={20} aria-hidden="true" />
        {copy.back}
      </Link>
      {body}
      {dialogs}
    </div>
  );
}
