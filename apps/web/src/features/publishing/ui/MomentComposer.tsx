import { lazy, Suspense, useEffect, useRef, useState } from "react";
import { useQueryClient, type InfiniteData } from "@tanstack/react-query";
import { useLocale } from "@/shared/i18n";
import { Button, Panel, Spinner } from "@/shared/ui";
import { publishMoment, publishingQueryKeys } from "../api/publishingApi";
import type { PostPage, RichTextDocument } from "../api/publishingSchemas";
import { momentTextLength, MOMENT_TEXT_LIMIT } from "../model/momentTextLength";
import type { PostActions } from "../model/postActions";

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
    pending: "Publishing…",
    published: "Moment published.",
    failed: "That did not work. Your text is kept.",
    loading: "Loading…",
  },
  vi: {
    share: "Chia sẻ khoảnh khắc…",
    signIn: "Đăng nhập để chia sẻ",
    publish: "Đăng",
    pending: "Đang đăng…",
    published: "Đã đăng khoảnh khắc.",
    failed: "Đã có lỗi. Nội dung bạn đang viết vẫn được giữ.",
    loading: "Đang tải…",
  },
};

export function MomentComposer({ actions }: { actions: PostActions }) {
  const { locale } = useLocale();
  const copy = messages[locale];
  const client = useQueryClient();
  const trigger = useRef<HTMLButtonElement>(null);
  const request = useRef<AbortController | null>(null);
  const restoreFocus = useRef(false);
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState(empty);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<"required" | "tooLong" | "failed">();

  useEffect(() => () => request.current?.abort(), []);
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

  async function submit() {
    if (request.current) return;
    const length = momentTextLength(draft);
    if (!length || length > MOMENT_TEXT_LIMIT) {
      setError(length ? "tooLong" : "required");
      return;
    }
    const controller = new AbortController();
    request.current = controller;
    setError(undefined);
    setPending(true);
    try {
      const post = await publishMoment(
        actions.client,
        draft,
        crypto.randomUUID(),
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
        return {
          ...feed,
          pages: feed.pages.map((page, index) => {
            const items = page.items.filter(
              (item) => item.postId !== post.postId,
            );
            return { ...page, items: index === 0 ? [post, ...items] : items };
          }),
        };
      });
      void client.invalidateQueries({
        queryKey,
        exact: true,
        refetchType: hadFeed ? "none" : "active",
      });
      setDraft(empty);
      restoreFocus.current = true;
      setOpen(false);
      actions.announce(copy.published);
    } catch {
      if (!controller.signal.aborted) setError("failed");
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setPending(false);
      }
    }
  }

  return (
    <Panel className="space-y-3">
      <Suspense fallback={<Spinner label={copy.loading} />}>
        <MomentEditor
          locale={locale}
          initialContent={empty}
          error={error === "failed" ? undefined : error}
          onChange={(content) => {
            setDraft(content);
            setError(undefined);
          }}
        />
        {error === "failed" && (
          <p role="alert" className="text-[var(--error)]">
            {copy.failed}
          </p>
        )}
        <Button
          type="button"
          variant="primary"
          disabled={pending}
          onClick={() => void submit()}
        >
          {pending ? copy.pending : copy.publish}
        </Button>
      </Suspense>
    </Panel>
  );
}
