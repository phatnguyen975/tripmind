import type { HttpClient } from "@/shared/api";

/** What a post card's actions need from the page that shows it. */
export interface PostActions {
  client: HttpClient;
  /** The cache identity of the reader, from `viewerKey`. */
  viewerKey: string;
  signedIn: boolean;
  /** Offers sign-in to a signed-out traveler; focus returns to `trigger`. */
  offerSignIn: (trigger: HTMLElement) => void;
  /** The session ended; sign in again and come back. */
  signInAgain: () => void;
  /** The post is no longer visible. */
  onGone: (postId: string) => void;
  announce: (message: string) => void;
}
