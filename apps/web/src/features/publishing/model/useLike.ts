import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useRef, useState } from "react";
import { useLocale } from "@/shared/i18n";
import { likePost, unlikePost } from "../api/publishingApi";
import type { Post } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";
import { applyLikeState, removeFromFeed } from "./likeCache";
import type { PostActions } from "./postActions";
import { describePublishingProblem } from "./publishingProblem";

export type LikeNotice =
  { kind: "failed"; retry: () => void } | { kind: "ineligible" };

/**
 * The like toggle of one post. A signed-out traveler is offered sign-in
 * instead. The count and pressed state come from the response.
 */
export function useLike(post: Post, actions: PostActions) {
  const { locale } = useLocale();
  const copy = publishingMessages[locale];
  const queryClient = useQueryClient();
  const button = useRef<HTMLButtonElement>(null);
  const retryButton = useRef<HTMLButtonElement>(null);
  const pending = useRef(false);
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState<LikeNotice | null>(null);
  const pressed = post.viewer?.likedByMe ?? false;

  useEffect(() => {
    if (notice?.kind === "failed") retryButton.current?.focus();
  }, [notice]);

  const send = async (like: boolean, retried: boolean) => {
    if (pending.current) return;
    pending.current = true;
    setBusy(true);
    setNotice(null);
    try {
      const state = await (like ? likePost : unlikePost)(
        actions.client,
        post.postId,
      );
      applyLikeState(queryClient, actions.viewerKey, state);
      actions.announce(state.likedByMe ? copy.liked : copy.unliked);
      // The notice and its Try again are gone, so focus returns to the heart.
      if (retried) button.current?.focus();
    } catch (error) {
      const problem = describePublishingProblem(error);
      if (problem.kind === "postNotFound") {
        removeFromFeed(queryClient, actions.viewerKey, post.postId);
        actions.onGone(post.postId);
      } else if (problem.kind === "unauthenticated") {
        actions.signInAgain();
      } else if (problem.kind === "accessDenied") {
        setNotice({ kind: "ineligible" });
      } else {
        setNotice({ kind: "failed", retry: () => void send(like, true) });
      }
    } finally {
      pending.current = false;
      setBusy(false);
    }
  };

  const toggle = () => {
    if (!actions.signedIn) {
      if (button.current) actions.offerSignIn(button.current);
      return;
    }
    void send(!pressed, false);
  };

  return { button, retryButton, pressed, busy, notice, toggle };
}
