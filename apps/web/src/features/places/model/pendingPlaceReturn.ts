const pendingPlaceReturnKey = "tripmind-pending-place-return";
const placePathPattern = /^\/places\/[A-Za-z0-9_-]+$/;

export function setPendingPlaceReturn(placeId: string): void {
  const path = `/places/${encodeURIComponent(placeId)}`;
  if (!placePathPattern.test(path)) return;
  try {
    sessionStorage.setItem(pendingPlaceReturnKey, path);
  } catch {
    // Ignore storage failures in restricted browsing modes.
  }
}

export function readPendingPlaceReturn(): string | null {
  try {
    const value = sessionStorage.getItem(pendingPlaceReturnKey);
    return value !== null && placePathPattern.test(value) ? value : null;
  } catch {
    return null;
  }
}

export function clearPendingPlaceReturn(): void {
  try {
    sessionStorage.removeItem(pendingPlaceReturnKey);
  } catch {
    // Ignore storage failures in restricted browsing modes.
  }
}

export function consumePendingPlaceReturn(): string | null {
  const path = readPendingPlaceReturn();
  if (path !== null) {
    clearPendingPlaceReturn();
  }
  return path;
}
