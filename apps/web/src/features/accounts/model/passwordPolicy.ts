import { z } from "zod";

/**
 * Validates BR-002 password acceptance rules: 8-128 characters with at least
 * one uppercase letter, lowercase letter, digit, and non-whitespace special
 * character. Shared by registration and password recovery.
 */
export function isCompliantPassword(value: string): boolean {
  if (value.length < 8 || value.length > 128) return false;
  if (!/[A-Z]/.test(value)) return false;
  if (!/[a-z]/.test(value)) return false;
  if (!/[0-9]/.test(value)) return false;
  if (!/[^A-Za-z0-9\s]/.test(value)) return false;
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
