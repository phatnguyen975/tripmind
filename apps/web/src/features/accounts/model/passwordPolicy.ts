import { z } from "zod";

/**
 * Validates BR-002 password acceptance rules: 8-128 characters with at least
 * one uppercase letter, lowercase letter, digit, and non-whitespace special
 * character. Counts code points and uses Unicode character classes so the
 * browser accepts the same passwords as the backend policy. Shared by
 * registration and password recovery.
 */
export function isCompliantPassword(value: string): boolean {
  const length = Array.from(value).length;
  if (length < 8 || length > 128) return false;
  if (!/\p{Lu}/u.test(value)) return false;
  if (!/\p{Ll}/u.test(value)) return false;
  if (!/\p{Nd}/u.test(value)) return false;
  if (!/[\p{P}\p{S}]/u.test(value)) return false;
  return true;
}

export interface NewPasswordMessages {
  passwordRequired: string;
  passwordWeak: string;
}

export function createNewPasswordSchema(messages: NewPasswordMessages) {
  return z
    .string()
    .min(1, messages.passwordRequired)
    .refine(isCompliantPassword, messages.passwordWeak);
}
