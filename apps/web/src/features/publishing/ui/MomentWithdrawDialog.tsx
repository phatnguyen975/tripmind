import { useQueryClient } from "@tanstack/react-query";
import { X } from "lucide-react";
import { Dialog } from "radix-ui";
import { useEffect, useRef, useState } from "react";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { publishingQueryKeys, withdrawMoment } from "../api/publishingApi";
import { publishingMessages } from "../locales/messages";
import { removeFromFeed } from "../model/likeCache";
import type { PostActions } from "../model/postActions";
import { describePublishingProblem } from "../model/publishingProblem";

const withdrawMessages = {
  en: {
    title: "Withdraw this moment?",
    description:
      "The moment, its likes and its comments will no longer be shown to anyone. This cannot be undone.",
    done: "Moment withdrawn.",
    cancel: "Cancel",
    pending: "Withdrawing…",
  },
  vi: {
    title: "Gỡ khoảnh khắc này?",
    description:
      "Khoảnh khắc, lượt thích và bình luận sẽ không còn hiển thị với ai. Không thể khôi phục.",
    done: "Đã gỡ khoảnh khắc.",
    cancel: "Hủy",
    pending: "Đang gỡ…",
  },
};

export function MomentWithdrawDialog({
  postId,
  actions,
  close,
  restoreFocus,
}: {
  postId: string;
  actions: PostActions;
  close: () => void;
  restoreFocus: () => void;
}) {
  const { locale } = useLocale();
  const copy = withdrawMessages[locale];
  const general = publishingMessages[locale];
  const cache = useQueryClient();
  const request = useRef<AbortController | null>(null);
  const retry = useRef<HTMLButtonElement>(null);
  const cancel = useRef<HTMLButtonElement>(null);
  const gone = useRef(false);
  const [pending, setPending] = useState(false);
  const [error, setError] = useState<"forbidden" | "retry">();
  useEffect(() => () => request.current?.abort(), []);
  useEffect(() => {
    if (error === "retry") retry.current?.focus();
  }, [error]);

  async function confirm() {
    if (request.current) return;
    const controller = new AbortController();
    request.current = controller;
    setPending(true);
    setError(undefined);
    async function hide(accepted: boolean) {
      const detailKey = publishingQueryKeys.post(actions.viewerKey, postId);
      await cache.cancelQueries({ queryKey: detailKey, exact: true });
      if (controller.signal.aborted) return;
      gone.current = true;
      cache.removeQueries({ queryKey: detailKey, exact: true });
      if (accepted) actions.announce(copy.done);
      removeFromFeed(cache, actions.viewerKey, postId);
      actions.onGone(postId);
    }
    try {
      await withdrawMoment(actions.client, postId, controller.signal);
      if (!controller.signal.aborted) await hide(true);
    } catch (error) {
      if (controller.signal.aborted) return;
      const problem = describePublishingProblem(error);
      if (problem.kind === "postNotFound") await hide(false);
      else if (problem.kind === "unauthenticated") actions.signInAgain();
      else
        setError(
          problem.kind === "accessDenied" || problem.kind === "notAuthor"
            ? "forbidden"
            : "retry",
        );
    } finally {
      if (!controller.signal.aborted) {
        request.current = null;
        setPending(false);
      }
    }
  }

  return (
    <Dialog.Root
      open
      onOpenChange={(open) => {
        if (!open && !request.current) close();
      }}
    >
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-black/50" />
        <Dialog.Content
          className="fixed top-1/2 left-1/2 z-50 max-h-[calc(100dvh-2rem)] w-[min(92vw,28rem)] -translate-x-1/2 -translate-y-1/2 space-y-4 overflow-y-auto rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-6 shadow-[var(--overlay-shadow)]"
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            cancel.current?.focus();
          }}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            if (!gone.current) restoreFocus();
          }}
        >
          <div className="flex items-start justify-between gap-3">
            <Dialog.Title className="text-lg font-bold">
              {copy.title}
            </Dialog.Title>
            <Dialog.Close asChild>
              <Button
                variant="ghost"
                disabled={pending}
                aria-label={general.close}
              >
                <X size={20} aria-hidden="true" />
              </Button>
            </Dialog.Close>
          </div>
          <Dialog.Description>{copy.description}</Dialog.Description>
          {error && (
            <div role="alert" className="space-y-2 text-[var(--error)]">
              <p>{general.actionFailed}</p>
              {error === "retry" && (
                <Button ref={retry} onClick={() => void confirm()}>
                  {general.tryAgain}
                </Button>
              )}
            </div>
          )}
          <div className="flex flex-wrap justify-end gap-3">
            <Dialog.Close asChild>
              <Button ref={cancel} disabled={pending}>
                {copy.cancel}
              </Button>
            </Dialog.Close>
            <Button
              variant="primary"
              disabled={pending}
              onClick={() => void confirm()}
            >
              {pending ? copy.pending : general.withdraw}
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
