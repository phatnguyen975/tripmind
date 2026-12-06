// The invitation token reaches the browser only in the link's fragment. It is
// kept for this tab in sessionStorage so a sign-in can resume the invitation,
// and it never goes to localStorage, a query string, a request URL or a log.
const pendingInvitationKey = "tripmind-pending-invitation";
export const invitationTokenPattern = /^[A-Za-z0-9_-]{16,128}$/;

export type InvitationCapture = "captured" | "invalid" | "none";

export function readPendingInvitation(): string | null {
  try {
    const token = sessionStorage.getItem(pendingInvitationKey);
    return token !== null && invitationTokenPattern.test(token) ? token : null;
  } catch {
    return null;
  }
}

export function hasPendingInvitation() {
  return readPendingInvitation() !== null;
}

export function clearPendingInvitation() {
  try {
    sessionStorage.removeItem(pendingInvitationKey);
  } catch {
    // Storage can be unavailable in private modes; nothing is pending then.
  }
}

/**
 * Reads the address fragment. A well-formed token replaces any pending one; a
 * malformed fragment is not stored and clears the pending token. Repeating it
 * with the same fragment changes nothing more, so React may run it twice.
 */
export function captureInvitationFragment(hash: string): InvitationCapture {
  const fragment = hash.startsWith("#") ? hash.slice(1) : hash;
  if (fragment === "") return "none";
  if (!invitationTokenPattern.test(fragment)) {
    clearPendingInvitation();
    return "invalid";
  }
  try {
    sessionStorage.setItem(pendingInvitationKey, fragment);
  } catch {
    return "invalid";
  }
  return "captured";
}
