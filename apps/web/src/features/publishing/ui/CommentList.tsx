import { useInfiniteQuery } from "@tanstack/react-query";
import { useLocale } from "@/shared/i18n";
import { Button, Spinner } from "@/shared/ui";
import type { HttpClient } from "@/shared/api";
import { formatDateTime } from "@/shared/i18n";
import {
  listComments,
  publishingQueryKeys,
  viewerKey,
} from "../api/publishingApi";
import type { Comment } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";

interface Props {
  client: HttpClient;
  postId: string;
  accountId: string | null;
  enabled: boolean;
}

function CommentRow({
  comment,
  locale,
}: {
  comment: Comment;
  locale: "vi" | "en";
}) {
  return (
    <article className="flex min-w-0 gap-3 border-t border-[var(--line)]/40 py-3">
      <div
        aria-hidden="true"
        className="grid size-10 shrink-0 place-items-center rounded-full bg-[var(--surface-muted)]"
      >
        {comment.author.avatarUrl ? (
          <img
            className="size-10 rounded-full object-cover"
            src={comment.author.avatarUrl}
            alt=""
          />
        ) : (
          comment.author.displayName.slice(0, 1)
        )}
      </div>
      <div className="min-w-0 flex-1 space-y-1">
        <div className="flex flex-wrap items-baseline gap-x-2">
          <strong>{comment.author.displayName}</strong>
          <time className="text-sm text-[var(--muted)]">
            {formatDateTime(comment.createdAt, locale)}
          </time>
        </div>
        <p className="break-words whitespace-pre-wrap [overflow-wrap:anywhere]">
          {comment.text}
        </p>
      </div>
    </article>
  );
}

export function CommentList({ client, postId, accountId, enabled }: Props) {
  const { locale } = useLocale();
  const copy = publishingMessages[locale];
  const query = useInfiniteQuery({
    queryKey: publishingQueryKeys.comments(viewerKey(accountId), postId),
    queryFn: ({ pageParam, signal }) =>
      listComments(client, postId, { cursor: pageParam, signal }),
    initialPageParam: null as string | null,
    getNextPageParam: (lastPage) => lastPage.nextCursor ?? undefined,
    enabled,
  });
  const comments = query.data?.pages.flatMap((page) => page.items) ?? [];

  if (query.isPending)
    return (
      <p role="status">
        <Spinner label={copy.loading} />
      </p>
    );
  if (query.isError)
    return (
      <div>
        <p>{copy.commentsError}</p>
        <Button variant="primary" onClick={() => void query.refetch()}>
          {copy.tryAgain}
        </Button>
      </div>
    );
  if (!comments.length) return <p>{copy.noComments}</p>;

  return (
    <div>
      {comments.map((comment) => (
        <CommentRow key={comment.commentId} comment={comment} locale={locale} />
      ))}
      {query.hasNextPage && (
        <Button
          variant="secondary"
          disabled={query.isFetchingNextPage}
          onClick={() => void query.fetchNextPage()}
        >
          {query.isFetchingNextPage ? copy.loading : copy.showMore}
        </Button>
      )}
    </div>
  );
}
