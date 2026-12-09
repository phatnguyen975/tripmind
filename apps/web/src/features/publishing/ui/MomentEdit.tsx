import { useQueryClient } from "@tanstack/react-query";
import { lazy, Suspense, useEffect, useRef, useState } from "react";
import { useLocale } from "@/shared/i18n";
import { Button, Spinner } from "@/shared/ui";
import { editMoment, publishingQueryKeys } from "../api/publishingApi";
import type { Post } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";
import { applyMomentEdit, removeFromFeed } from "../model/likeCache";
import { MOMENT_TEXT_LIMIT, momentTextLength } from "../model/momentTextLength";
import type { PostActions } from "../model/postActions";
import { describePublishingProblem } from "../model/publishingProblem";

const Editor = lazy(() => import("../editor/MomentEditor"));
const messages = {
  en: {
    cancel: "Cancel",
    save: "Save",
    saving: "Saving…",
    saved: "Moment updated.",
  },
  vi: {
    cancel: "Hủy",
    save: "Lưu",
    saving: "Đang lưu…",
    saved: "Đã cập nhật khoảnh khắc.",
  },
};

export function MomentEdit({
  post,
  actions,
  close,
}: {
  post: Post;
  actions: PostActions;
  close: () => void;
}) {
  const { locale } = useLocale();
  const copy = messages[locale];
  const general = publishingMessages[locale];
  const cache = useQueryClient();
  const [content, setContent] = useState(post.content);
  const [error, setError] = useState<
    "required" | "tooLong" | "invalid" | "failed"
  >();
  const [pending, setPending] = useState(false);
  const request = useRef<AbortController | null>(null);
  useEffect(() => () => request.current?.abort(), []);

  async function save() {
    if (request.current) return;
    const length = momentTextLength(content);
    if (!length || length > MOMENT_TEXT_LIMIT) {
      setError(length ? "tooLong" : "required");
      return;
    }
    const controller = new AbortController();
    request.current = controller;
    setPending(true);
    setError(undefined);
    try {
      const saved = await editMoment(
        actions.client,
        post.postId,
        post.revision,
        content,
        controller.signal,
      );
      if (controller.signal.aborted) return;
      const detailKey = publishingQueryKeys.post(
        actions.viewerKey,
        post.postId,
      );
      await cache.cancelQueries({ queryKey: detailKey, exact: true });
      if (controller.signal.aborted) return;
      applyMomentEdit(cache, actions.viewerKey, saved);
      actions.announce(copy.saved);
      close();
    } catch (error) {
      if (controller.signal.aborted) return;
      const problem = describePublishingProblem(error);
      if (problem.kind === "unauthenticated") actions.signInAgain();
      else if (problem.kind === "postNotFound") {
        removeFromFeed(cache, actions.viewerKey, post.postId);
        actions.onGone(post.postId);
      } else {
        setError(problem.kind === "invalidContent" ? problem.code : "failed");
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setPending(false);
      }
    }
  }

  return (
    <Suspense fallback={<Spinner label={general.loading} />}>
      <Editor
        locale={locale}
        initialContent={post.content}
        readOnly={pending}
        error={error === "failed" ? undefined : error}
        onChange={(draft) => {
          setContent(draft);
          setError(undefined);
        }}
      />
      {error === "failed" && (
        <p role="alert" className="text-[var(--error)]">
          {general.actionFailed}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button type="button" disabled={pending} onClick={close}>
          {copy.cancel}
        </Button>
        <Button
          type="button"
          variant="primary"
          disabled={pending}
          onClick={() => void save()}
        >
          {pending ? copy.saving : copy.save}
        </Button>
      </div>
    </Suspense>
  );
}
