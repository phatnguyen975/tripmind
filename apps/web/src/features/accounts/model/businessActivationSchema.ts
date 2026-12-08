import { z } from "zod";
import { ApiError } from "@/shared/api";
import { createNewPasswordSchema } from "./passwordPolicy";

export const BUSINESS_AVATAR_MAX_BYTES = 2 * 1024 * 1024;

export const BUSINESS_AVATAR_MIME_TYPES = [
  "image/jpeg",
  "image/png",
  "image/webp",
] as const;

export const businessInvitationPreviewSchema = z.object({
  displayName: z.string().min(1).max(120),
  email: z.string().email().max(254),
  expiresAt: z.string(),
});

export type BusinessInvitationPreview = z.infer<
  typeof businessInvitationPreviewSchema
>;

export type BusinessAvatarValidationError = "invalid-type" | "too-large";

export type BusinessActivationProblemKind =
  | "expired"
  | "unusable"
  | "invalid-input"
  | "avatar-too-large"
  | "avatar-unavailable"
  | "rate-limited"
  | "untrusted-origin"
  | "unknown";

/**
 * Reads the opaque invitation token from the current query string.
 */
export function readBusinessInvitationToken(search: string): string | null {
  const params = new URLSearchParams(search);
  const raw = params.get("token");
  if (!raw) {
    return null;
  }
  const trimmed = raw.trim();
  return trimmed.length > 0 ? trimmed : null;
}

/**
 * Returns the relative URL with `token` removed from the query string.
 */
export function stripBusinessInvitationTokenFromUrl(
  pathname: string,
  search: string,
  hash: string,
): string {
  const params = new URLSearchParams(search);
  params.delete("token");
  const nextQuery = params.toString();
  return `${pathname}${nextQuery ? `?${nextQuery}` : ""}${hash}`;
}

/**
 * Validates an optional avatar file against MIME type and 2 MiB size limits.
 */
export function validateBusinessAvatarFile(
  file: File,
): BusinessAvatarValidationError | null {
  if (
    !BUSINESS_AVATAR_MIME_TYPES.includes(
      file.type as (typeof BUSINESS_AVATAR_MIME_TYPES)[number],
    )
  ) {
    return "invalid-type";
  }
  if (file.size > BUSINESS_AVATAR_MAX_BYTES) {
    return "too-large";
  }
  return null;
}

export function createBusinessActivationPasswordSchema(messages: {
  passwordRequired: string;
  passwordWeak: string;
}) {
  return z.object({
    password: createNewPasswordSchema(messages),
  });
}

export function classifyBusinessActivationProblem(
  error: unknown,
): BusinessActivationProblemKind {
  if (!(error instanceof ApiError)) {
    return "unknown";
  }

  const type = error.problem.type ?? "";
  if (type.endsWith(":business-invitation-expired")) {
    return "expired";
  }
  if (type.endsWith(":business-invitation-unusable")) {
    return "unusable";
  }
  if (type.endsWith(":invalid-input")) {
    return "invalid-input";
  }
  if (type.endsWith(":payload-too-large") || error.status === 413) {
    return "avatar-too-large";
  }
  if (type.endsWith(":avatar-upload-unavailable") || error.status === 503) {
    return "avatar-unavailable";
  }
  if (type.endsWith(":rate-limited") || error.status === 429) {
    return "rate-limited";
  }
  if (type.endsWith(":untrusted-origin")) {
    return "untrusted-origin";
  }
  return "unknown";
}
