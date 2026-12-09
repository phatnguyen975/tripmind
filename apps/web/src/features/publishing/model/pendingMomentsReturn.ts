const pendingMomentsReturnKey = "tripmind-pending-moments-return";
const momentsPathPattern = /^\/moments(?:\/[A-Za-z0-9_-]+)?$/;

/** Remembers the Moments page to return to after signing in. */
export function setPendingMomentsReturn(path: string): void {
  if (!momentsPathPattern.test(path)) return;
  try {
    sessionStorage.setItem(pendingMomentsReturnKey, path);
  } catch {
    // Ignore storage failures in restricted browsing modes.
  }
}

/** Reads and forgets the Moments page to return to, if one is valid. */
export function consumePendingMomentsReturn(): string | null {
  try {
    const value = sessionStorage.getItem(pendingMomentsReturnKey);
    sessionStorage.removeItem(pendingMomentsReturnKey);
    return value !== null && momentsPathPattern.test(value) ? value : null;
  } catch {
    return null;
  }
}
