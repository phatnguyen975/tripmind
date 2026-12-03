export type GoogleContinuationPurpose =
  "contactEmail" | "verification" | "linking";

export interface GoogleContinuationState {
  purpose: GoogleContinuationPurpose;
  continuationToken: string;
  expiresAt: string;
}

let currentContinuation: GoogleContinuationState | null = null;
let linkingModeActive = false;

/**
 * Stores a short-lived Google continuation token strictly in memory.
 */
export function setGoogleContinuation(state: GoogleContinuationState): void {
  currentContinuation = { ...state };
  if (state.purpose !== "linking") {
    linkingModeActive = false;
  }
}

/**
 * Returns the active, unexpired in-memory Google continuation for the given purpose.
 */
export function getGoogleContinuation(
  purpose: GoogleContinuationPurpose,
): GoogleContinuationState | null {
  if (!currentContinuation || currentContinuation.purpose !== purpose) {
    return null;
  }
  const expiresAtMs = Date.parse(currentContinuation.expiresAt);
  if (!Number.isNaN(expiresAtMs) && expiresAtMs <= Date.now()) {
    currentContinuation = null;
    if (purpose === "linking") {
      linkingModeActive = false;
    }
    return null;
  }
  return currentContinuation;
}

export function setGoogleLinkingActive(active: boolean): void {
  linkingModeActive = active;
}

export function isGoogleLinkingActive(): boolean {
  return linkingModeActive && getGoogleContinuation("linking") !== null;
}

export function clearGoogleContinuation(): void {
  currentContinuation = null;
  linkingModeActive = false;
}
