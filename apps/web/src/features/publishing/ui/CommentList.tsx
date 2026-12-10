import { useInfiniteQuery, useQueryClient } from "@tanstack/react-query";
import { Dialog } from "radix-ui";
import { useEffect, useRef, useState } from "react";
import { useLocale } from "@/shared/i18n";
import { Button, Spinner } from "@/shared/ui";
import type { HttpClient } from "@/shared/api";
import { formatDateTime } from "@/shared/i18n";
import {
  listComments,
  publishingQueryKeys,
  viewerKey,
  addComment,
  deleteComment,
} from "../api/publishingApi";
import type { Comment } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";
import { describePublishingProblem } from "../model/publishingProblem";
import type { PostActions } from "../model/postActions";

interface Props {
  client: HttpClient;
  postId: string;
  accountId: string | null;
  enabled: boolean;
  actions: PostActions;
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

export function CommentList({
  client,
  postId,
  accountId,
  enabled,
  actions,
}: Props) {
  const { locale } = useLocale();
  const copy = publishingMessages[locale];
  const queryClient = useQueryClient();
  const queryKey = publishingQueryKeys.comments(viewerKey(accountId), postId);
  const input = useRef<HTMLTextAreaElement>(null);
  const submit = useRef<HTMLButtonElement>(null);
  const request = useRef(false);
  const retry = useRef<{ key: string; text: string } | null>(null);
  const [text, setText] = useState("");
  const [error, setError] = useState(false);
  const [sending, setSending] = useState(false);
  const [retrying, setRetrying] = useState(false);
  const [selected, setSelected] = useState<Comment | null>(null);
  const [deleteFailed, setDeleteFailed] = useState<"retry" | "denied" | null>(
    null,
  );
  const [deleting, setDeleting] = useState(false);
  const deleteTrigger = useRef<HTMLButtonElement>(null);
  const list = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (retrying && !sending) submit.current?.focus();
  }, [retrying, sending]);
  const query = useInfiniteQuery({
    queryKey: publishingQueryKeys.comments(viewerKey(accountId), postId),
    queryFn: ({ pageParam, signal }) =>
      listComments(client, postId, { cursor: pageParam, signal }),
    initialPageParam: null as string | null,
    getNextPageParam: (lastPage) => lastPage.nextCursor ?? undefined,
    enabled,
  });
  const comments = [
    ...new Map(
      query.data?.pages.flatMap((page) =>
        page.items.map((item) => [item.commentId, item] as const),
      ),
    ).values(),
  ];
  const refreshCounts = () => {
    void queryClient.invalidateQueries({
      queryKey: publishingQueryKeys.post(actions.viewerKey, postId),
      exact: true,
    });
    void queryClient.invalidateQueries({
      queryKey: publishingQueryKeys.feed(actions.viewerKey),
    });
  };

  const confirmDelete = async () => {
    if (!selected || request.current) return;
    request.current = true;
    setDeleting(true);
    setDeleteFailed(null);
    try {
      await deleteComment(client, postId, selected.commentId);
      if (!list.current) return;
      await queryClient.cancelQueries({ queryKey, exact: true });
      if (!list.current) return;
      queryClient.setQueryData(
        queryKey,
        (data: typeof query.data) =>
          data && {
            ...data,
            pages: data.pages.map((page) => ({
              ...page,
              items: page.items.filter(
                (item) => item.commentId !== selected.commentId,
              ),
            })),
          },
      );
      refreshCounts();
      actions.announce(copy.commentDeleted);
      setSelected(null);
    } catch (failure) {
      if (!list.current) return;
      const problem = describePublishingProblem(failure);
      if (problem.kind === "unauthenticated") actions.signInAgain();
      else if (problem.kind === "postNotFound") actions.onGone(postId);
      else if (problem.kind === "commentNotFound") {
        void queryClient.invalidateQueries({ queryKey, exact: true });
        refreshCounts();
        setSelected(null);
      } else {
        setDeleteFailed(
          problem.kind === "notAuthor" || problem.kind === "accessDenied"
            ? "denied"
            : "retry",
        );
      }
    } finally {
      request.current = false;
      setDeleting(false);
    }
  };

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
  const send = async () => {
    if (request.current) return;
    const value = text.trim();
    if (!value || [...value].length > 1000) {
      setError(true);
      return;
    }
    const pending =
      retry.current?.text === value
        ? retry.current
        : { key: crypto.randomUUID(), text: value };
    retry.current = pending;
    request.current = true;
    setSending(true);
    setError(false);
    try {
      const saved = await addComment(client, postId, value, pending.key);
      if (!input.current) return;
      await queryClient.cancelQueries({ queryKey, exact: true });
      if (!input.current) return;
      queryClient.setQueryData(queryKey, (data: typeof query.data) => {
        if (!data)
          return {
            pages: [{ items: [saved], nextCursor: null }],
            pageParams: [null],
          };
        const pages = data.pages.map((page) => ({
          ...page,
          items: page.items.filter(
            (item) => item.commentId !== saved.commentId,
          ),
        }));
        const index = pages.length - 1;
        pages[index] = {
          ...pages[index]!,
          items: [...pages[index]!.items, saved],
        };
        return { ...data, pages };
      });
      void queryClient.invalidateQueries({
        queryKey: publishingQueryKeys.post(actions.viewerKey, postId),
        exact: true,
      });
      void queryClient.invalidateQueries({
        queryKey: publishingQueryKeys.feed(actions.viewerKey),
      });
      retry.current = null;
      setRetrying(false);
      setText("");
      actions.announce(copy.commentSent);
      input.current?.focus();
    } catch (failure) {
      if (!input.current) return;
      const problem = describePublishingProblem(failure);
      if (problem.kind !== "error") retry.current = null;
      setRetrying(problem.kind === "error");
      setError(problem.kind === "invalidContent");
      if (problem.kind === "unauthenticated") actions.signInAgain();
      if (problem.kind === "postNotFound") actions.onGone(postId);
      if (problem.kind === "accessDenied") actions.announce(copy.ineligible);
    } finally {
      request.current = false;
      setSending(false);
    }
  };

  return (
    <div ref={list} tabIndex={-1} className="space-y-3">
      {!comments.length && <p>{copy.noComments}</p>}
      {comments.map((comment) => (
        <div key={comment.commentId}>
          <CommentRow comment={comment} locale={locale} />
          {actions.signedIn && comment.viewer?.canDelete && (
            <Button
              variant="ghost"
              aria-label={`${copy.deleteComment} ${copy.yourComment}`}
              onClick={(event) => {
                deleteTrigger.current = event.currentTarget;
                setDeleteFailed(null);
                setSelected(comment);
              }}
            >
              {copy.deleteComment}
              <span className="sr-only"> {copy.yourComment}</span>
            </Button>
          )}
        </div>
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
      <Dialog.Root
        open={selected !== null}
        onOpenChange={(open) => {
          if (!open && !deleting) setSelected(null);
        }}
      >
        <Dialog.Portal>
          <Dialog.Overlay className="fixed inset-0 z-40 bg-black/50" />
          <Dialog.Content
            className="fixed top-1/2 left-1/2 z-50 max-h-[calc(100dvh-2rem)] w-[min(92vw,28rem)] -translate-x-1/2 -translate-y-1/2 space-y-4 overflow-y-auto rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-6 shadow-[var(--overlay-shadow)]"
            onCloseAutoFocus={(event) => {
              event.preventDefault();
              const trigger = deleteTrigger.current;
              if (trigger?.isConnected) trigger.focus();
              else list.current?.focus();
            }}
          >
            <Dialog.Title className="text-lg font-bold">
              {copy.deleteCommentTitle}
            </Dialog.Title>
            <Dialog.Description>
              {copy.deleteCommentDescription}
            </Dialog.Description>
            <Dialog.Close asChild>
              <Button variant="ghost" disabled={deleting}>
                {copy.close}
              </Button>
            </Dialog.Close>
            {deleteFailed && (
              <p role="alert">
                {deleteFailed === "denied"
                  ? copy.ineligible
                  : copy.actionFailed}
              </p>
            )}
            <div className="flex flex-wrap justify-end gap-3">
              <Dialog.Close asChild>
                <Button disabled={deleting}>{copy.cancelCommentDelete}</Button>
              </Dialog.Close>
              <Button
                variant="primary"
                disabled={deleting || deleteFailed === "denied"}
                onClick={() => void confirmDelete()}
              >
                {deleteFailed === "retry" ? copy.tryAgain : copy.deleteComment}
              </Button>
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
      {!actions.signedIn && (
        <Button onClick={(event) => actions.offerSignIn(event.currentTarget)}>
          {copy.signInPromptTitle}
        </Button>
      )}
      {enabled && actions.signedIn && (
        <form
          className="space-y-2 border-t border-[var(--line)]/40 pt-3"
          onSubmit={(event) => {
            event.preventDefault();
            void send();
          }}
        >
          <label htmlFor="moment-comment" className="font-semibold">
            {copy.commentField}
          </label>
          <textarea
            ref={input}
            id="moment-comment"
            rows={3}
            value={text}
            maxLength={4000}
            readOnly={sending}
            onChange={(event) => {
              setText(event.target.value);
              retry.current = null;
              setRetrying(false);
              setError(false);
            }}
            aria-invalid={error}
            aria-describedby={error ? "comment-error" : undefined}
            className="w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] p-3"
          />
          {error && (
            <p id="comment-error" role="alert">
              {copy.commentInvalid}
            </p>
          )}
          {retrying && <p role="alert">{copy.actionFailed}</p>}
          <Button
            ref={submit}
            variant="primary"
            type="submit"
            disabled={sending}
          >
            {sending ? copy.sending : retrying ? copy.tryAgain : copy.send}
          </Button>
        </form>
      )}
    </div>
  );
}
