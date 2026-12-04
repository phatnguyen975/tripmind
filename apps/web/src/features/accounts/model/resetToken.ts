export const RESET_TOKEN_PARAM = "token";
export const MAX_RESET_TOKEN_LENGTH = 8192;

/**
 * Reads the opaque recovery token from a reset-form query string. Values that
 * are blank, oversized, or absent resolve to null so the caller can show the
 * same unusable-link state without throwing.
 */
export function readResetToken(search: string): string | null {
  const value = new URLSearchParams(search).get(RESET_TOKEN_PARAM)?.trim();
  if (!value || value.length > MAX_RESET_TOKEN_LENGTH) return null;
  return value;
}

/**
 * Produces the same query string without the recovery token so it can be
 * removed from the visible URL before the member interacts with the form.
 */
export function removeResetToken(search: string): string {
  const params = new URLSearchParams(search);
  params.delete(RESET_TOKEN_PARAM);
  const remaining = params.toString();
  return remaining ? `?${remaining}` : "";
}
