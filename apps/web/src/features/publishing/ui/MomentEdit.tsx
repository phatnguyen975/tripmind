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
import { RichText } from "./RichText";

const Editor = lazy(() => import("../editor/MomentEditor"));
const messages = {
  en: {
    cancel: "Cancel",
    save: "Save",
    saving: "Saving…",
    saved: "Changes saved.",
    staleTitle: "This moment was changed elsewhere",
    staleBody:
      "Here is the latest version. Your edit is kept; review it and save again.",
    latest: "Edit the latest version",
    keep: "Keep my edit",
  },
  vi: {
    cancel: "Hủy",
    save: "Lưu",
    saving: "Đang lưu…",
    saved: "Đã lưu thay đổi.",
    staleTitle: "Khoảnh khắc đã được sửa ở nơi khác",
    staleBody:
      "Dưới đây là phiên bản mới nhất. Bản bạn đang sửa vẫn được giữ; hãy xem lại rồi lưu lại.",
    latest: "Sửa từ bản mới nhất",
    keep: "Giữ bản của tôi",
  },
};

export function MomentEdit({
  post,
  actions,
  close,
  headingLevel,
}: {
  post: Post;
  actions: PostActions;
  close: () => void;
  headingLevel: 1 | 2;
}) {
  const { locale } = useLocale();
  const copy = messages[locale];
  const general = publishingMessages[locale];
  const cache = useQueryClient();
  const [content, setContent] = useState(post.content);
  const [base, setBase] = useState({
    revision: post.revision,
    content: post.content,
  });
  const [conflict, setConflict] = useState<Post | null>(null);
  const [error, setError] = useState<
    "required" | "tooLong" | "invalid" | "failed"
  >();
  const [pending, setPending] = useState(false);
  const request = useRef<AbortController | null>(null);
  const keep = useRef<HTMLButtonElement>(null);
  useEffect(() => () => request.current?.abort(), []);
  useEffect(() => {
    if (conflict) keep.current?.focus();
  }, [conflict]);

  async function save() {
    if (request.current || conflict) return;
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
        base.revision,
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
        if (
          problem.kind === "staleRevision" &&
          problem.current.postId === post.postId &&
          problem.current.revision > base.revision
        ) {
          const detailKey = publishingQueryKeys.post(
            actions.viewerKey,
            post.postId,
          );
          await cache.cancelQueries({ queryKey: detailKey, exact: true });
          if (controller.signal.aborted) return;
          applyMomentEdit(cache, actions.viewerKey, problem.current);
          setConflict(problem.current);
        } else {
          setError(problem.kind === "invalidContent" ? problem.code : "failed");
        }
      }
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setPending(false);
      }
    }
  }

  function resolveConflict(useLatest: boolean) {
    if (!conflict) return;
    const next = useLatest ? conflict.content : content;
    setBase({ revision: conflict.revision, content: next });
    setContent(next);
    setConflict(null);
  }

  return (
    <Suspense fallback={<Spinner label={general.loading} />}>
      {conflict && (
        <div
          role="alert"
          className="space-y-3 rounded-md border border-[var(--pending)] bg-[var(--pending-surface)] p-3"
        >
          <p className="font-bold">{copy.staleTitle}</p>
          <p>{copy.staleBody}</p>
          <RichText
            content={conflict.content}
            cardHeadingLevel={headingLevel}
          />
          <div className="flex flex-wrap gap-2">
            <Button type="button" onClick={() => resolveConflict(true)}>
              {copy.latest}
            </Button>
            <Button
              ref={keep}
              type="button"
              variant="primary"
              onClick={() => resolveConflict(false)}
            >
              {copy.keep}
            </Button>
          </div>
        </div>
      )}
      <Editor
        key={base.revision}
        locale={locale}
        initialContent={base.content}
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
          disabled={pending || Boolean(conflict)}
          onClick={() => void save()}
        >
          {pending ? copy.saving : copy.save}
        </Button>
      </div>
    </Suspense>
  );
}
