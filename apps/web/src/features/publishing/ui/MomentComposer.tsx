import { lazy, Suspense, useEffect, useRef, useState } from "react";
import { useQueryClient, type InfiniteData } from "@tanstack/react-query";
import { ApiError } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, Panel, Spinner } from "@/shared/ui";
import { publishMoment, publishingQueryKeys } from "../api/publishingApi";
import type { PostPage, RichTextDocument } from "../api/publishingSchemas";
import { momentTextLength, MOMENT_TEXT_LIMIT } from "../model/momentTextLength";
import type { PostActions } from "../model/postActions";
import { describePublishingProblem } from "../model/publishingProblem";

const MomentEditor = lazy(() => import("../editor/MomentEditor"));
const empty: RichTextDocument = {
  type: "doc",
  content: [{ type: "paragraph" }],
};
const messages = {
  en: {
    share: "Share a moment…",
    signIn: "Sign in to share",
    publish: "Publish",
    cancel: "Cancel",
    pending: "Publishing…",
    published: "Moment published.",
    failed: "That did not work. Your text is kept.",
    retry: "Try again",
    uncertain:
      "Connection lost. Try again; the moment will not be published twice.",
    loading: "Loading…",
  },
  vi: {
    share: "Chia sẻ khoảnh khắc…",
    signIn: "Đăng nhập để chia sẻ",
    publish: "Đăng",
    cancel: "Hủy",
    pending: "Đang đăng…",
    published: "Đã đăng khoảnh khắc.",
    failed: "Đã có lỗi. Nội dung bạn đang viết vẫn được giữ.",
    retry: "Thử lại",
    uncertain:
      "Mất kết nối. Hãy thử lại, khoảnh khắc sẽ không bị đăng hai lần.",
    loading: "Đang tải…",
  },
};

export function MomentComposer({ actions }: { actions: PostActions }) {
  const { locale } = useLocale();
  const copy = messages[locale];
  const client = useQueryClient();
  const trigger = useRef<HTMLButtonElement>(null);
  const request = useRef<AbortController | null>(null);
  const attempt = useRef<{ content: RichTextDocument; key: string } | null>(
    null,
  );
  const retryButton = useRef<HTMLButtonElement>(null);
  const restoreFocus = useRef(false);
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(empty);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<
    "required" | "tooLong" | "invalid" | "failed" | "uncertain"
  >();

  useEffect(() => () => request.current?.abort(), []);
  useEffect(() => {
    if (error === "uncertain") retryButton.current?.focus();
  }, [error]);
  useEffect(() => {
    if (!open && restoreFocus.current) {
      restoreFocus.current = false;
      trigger.current?.focus();
    }
  }, [open]);

  if (!actions.signedIn) {
    return (
      <Panel>
        <Button onClick={(event) => actions.offerSignIn(event.currentTarget)}>
          {copy.signIn}
        </Button>
      </Panel>
    );
  }
  if (!open) {
    return (
      <Panel>
        <Button ref={trigger} variant="primary" onClick={() => setOpen(true)}>
          {copy.share}
        </Button>
      </Panel>
    );
  }

  function closeComposer() {
    setDraft(empty);
    setError(undefined);
    attempt.current = null;
    restoreFocus.current = true;
    setOpen(false);
  }

  async function submit() {
    if (request.current) return;
    const length = momentTextLength(draft);
    if (!length || length > MOMENT_TEXT_LIMIT) {
      setError(length ? "tooLong" : "required");
      return;
    }
    const controller = new AbortController();
    const key =
      attempt.current?.content === draft
        ? attempt.current.key
        : crypto.randomUUID();
    attempt.current = { content: draft, key };
    request.current = controller;
    setError(undefined);
    setPending(true);
    try {
      const post = await publishMoment(
        actions.client,
        draft,
        key,
        controller.signal,
      );
      if (controller.signal.aborted) return;
      const queryKey = publishingQueryKeys.feed(actions.viewerKey);
      await client.cancelQueries({ queryKey, exact: true });
      if (controller.signal.aborted) return;
      const hadFeed = Boolean(client.getQueryData(queryKey));
      client.setQueryData<InfiniteData<PostPage>>(queryKey, (feed) => {
        if (!feed?.pages.length)
          return {
            pages: [{ items: [post], nextCursor: null }],
            pageParams: [null],
          };
        const alreadyShown = feed.pages.some(({ items }) =>
          items.some((item) => item.postId === post.postId),
        );
        return {
          ...feed,
          pages: feed.pages.map((page, index) => {
            const items = page.items.map((item) =>
              item.postId === post.postId ? post : item,
            );
            return {
              ...page,
              items: index === 0 && !alreadyShown ? [post, ...items] : items,
            };
          }),
        };
      });
      void client.invalidateQueries({
        queryKey,
        exact: true,
        refetchType: hadFeed ? "none" : "active",
      });
      closeComposer();
      actions.announce(copy.published);
    } catch (error) {
      if (controller.signal.aborted) return;
      if (!(error instanceof ApiError) || error.status >= 500) {
        setError("uncertain");
        return;
      }
      attempt.current = null;
      const problem = describePublishingProblem(error);
      if (problem.kind === "unauthenticated") actions.signInAgain();
      else
        setError(problem.kind === "invalidContent" ? problem.code : "failed");
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setPending(false);
      }
    }
  }

  return (
    <Panel className="min-w-0 max-w-full space-y-3 overflow-x-clip">
      <Suspense fallback={<Spinner label={copy.loading} />}>
        <MomentEditor
          locale={locale}
          initialContent={empty}
          error={
            error === "failed" || error === "uncertain" ? undefined : error
          }
          readOnly={pending}
          onChange={(content) => {
            setDraft(content);
            attempt.current = null;
            setError(undefined);
          }}
        />
        {error === "failed" && (
          <p role="alert" className="text-[var(--error)]">
            {copy.failed}
          </p>
        )}
        {error === "uncertain" && (
          <div role="alert" className="space-y-2 text-[var(--error)]">
            <p>{copy.uncertain}</p>
            <Button
              ref={retryButton}
              type="button"
              onClick={() => void submit()}
            >
              {copy.retry}
            </Button>
          </div>
        )}
        <div className="flex flex-wrap justify-end gap-2">
          <Button type="button" disabled={pending} onClick={closeComposer}>
            {copy.cancel}
          </Button>
          <Button
            type="button"
            variant="primary"
            disabled={pending}
            onClick={() => void submit()}
          >
            {pending ? copy.pending : copy.publish}
          </Button>
        </div>
      </Suspense>
    </Panel>
  );
}
