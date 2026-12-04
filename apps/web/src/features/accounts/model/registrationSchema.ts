import { z } from "zod";
import { isCompliantPassword } from "./passwordPolicy";

export const pendingVerificationSchema = z.object({
  outcome: z.literal("verificationRequired"),
  registrationRef: z.string().min(1).max(512),
  delivery: z.enum(["queued", "unavailable"]),
  expiresAt: z.string().min(1),
  resendAvailableAt: z.string().min(1),
});

export type PendingVerificationPayload = z.infer<
  typeof pendingVerificationSchema
>;

export interface RegistrationValidationMessages {
  displayNameRequired: string;
  displayNameTooLong: string;
  emailRequired: string;
  emailInvalid: string;
  passwordRequired: string;
  passwordWeak: string;
}

export function createRegistrationSchema(
  messages: RegistrationValidationMessages,
) {
  return z.object({
    displayName: z
      .string()
      .trim()
      .min(1, messages.displayNameRequired)
      .max(120, messages.displayNameTooLong),
    email: z
      .string()
      .trim()
      .min(1, messages.emailRequired)
      .max(254, messages.emailInvalid)
      .email(messages.emailInvalid),
    password: z
      .string()
      .min(1, messages.passwordRequired)
      .refine(isCompliantPassword, messages.passwordWeak),
  });
}

export type RegistrationFormValues = z.infer<
  ReturnType<typeof createRegistrationSchema>
>;

export interface VerificationValidationMessages {
  codeRequired: string;
  codeTooLong: string;
  passwordRequired: string;
  passwordWeak: string;
}

export function createVerificationSchema(
  messages: VerificationValidationMessages,
  options: { requirePassword: boolean },
) {
  return z.object({
    code: z
      .string()
      .trim()
      .min(1, messages.codeRequired)
      .max(32, messages.codeTooLong),
    password: options.requirePassword
      ? z
          .string()
          .min(1, messages.passwordRequired)
          .refine(isCompliantPassword, messages.passwordWeak)
      : z.string().optional(),
  });
}

export type VerificationFormValues = z.infer<
  ReturnType<typeof createVerificationSchema>
>;
