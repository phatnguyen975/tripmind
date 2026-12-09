import { useRef, useState } from "react";
import { useLocation, useNavigate } from "react-router";
import type { HttpClient, SessionAccount } from "@/shared/api";
import type { Announcement } from "@/shared/ui";
import { viewerKey } from "../api/publishingApi";
import { setPendingMomentsReturn } from "./pendingMomentsReturn";
import type { PostActions } from "./postActions";

interface Options {
  client: HttpClient;
  status: "restoring" | "authenticated" | "unauthenticated";
  account: SessionAccount | null;
  /** The post is no longer visible. */
  onGone: (postId: string) => void;
}

/**
 * The page side of post actions: the sign-in dialog for signed-out
 * travelers, the return to this page after signing in, and announcements.
 */
export function usePostActions({ client, status, account, onGone }: Options) {
  const navigate = useNavigate();
  const { pathname } = useLocation();
  const trigger = useRef<HTMLElement | null>(null);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [announcement, setAnnouncement] = useState<Announcement | null>(null);

  const goToSignIn = () => {
    setPendingMomentsReturn(pathname);
    void navigate("/signin");
  };

  const actions: PostActions = {
    client,
    viewerKey: viewerKey(account?.id),
    signedIn: status === "authenticated",
    offerSignIn: (control) => {
      trigger.current = control;
      setDialogOpen(true);
    },
    signInAgain: goToSignIn,
    onGone,
    announce: (message) =>
      setAnnouncement((previous) => ({
        id: (previous?.id ?? 0) + 1,
        message,
      })),
  };

  const signInDialog = {
    open: dialogOpen,
    onOpenChange: setDialogOpen,
    onSignIn: () => {
      setDialogOpen(false);
      goToSignIn();
    },
    trigger,
  };

  return { actions, signInDialog, announcement };
}
