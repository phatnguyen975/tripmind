import { z } from "zod";
import { sessionPayloadSchema } from "@/shared/api";

export const googleAttemptSchema = z.object({
  attemptRef: z.string().min(1).max(512),
  nonce: z.string().min(1).max(512),
  expiresAt: z.string().min(1),
});

export type GoogleAttemptPayload = z.infer<typeof googleAttemptSchema>;

export const googleContinuationResponseSchema = z.object({
  outcome: z.enum(["contactEmailRequired", "existingSignInRequired"]),
  continuationToken: z.string().min(1).max(8192),
  expiresAt: z.string().min(1),
});

export const googlePendingVerificationSchema = z.object({
  outcome: z.literal("verificationRequired"),
  registrationRef: z.string().min(1).max(512),
  delivery: z.enum(["queued", "unavailable"]),
  expiresAt: z.string().min(1),
  resendAvailableAt: z.string().min(1),
  continuationToken: z.string().min(1).max(8192),
  continuationExpiresAt: z.string().min(1),
});

export const googleSessionResponseSchema = z.union([
  sessionPayloadSchema,
  googleContinuationResponseSchema,
  googlePendingVerificationSchema,
]);

export type GoogleSessionResponse = z.infer<typeof googleSessionResponseSchema>;

export const googleContactEmailResponseSchema = z.union([
  z.object({
    outcome: z.literal("existingSignInRequired"),
    continuationToken: z.string().min(1).max(8192),
    expiresAt: z.string().min(1),
  }),
  googlePendingVerificationSchema,
]);

export type GoogleContactEmailResponse = z.infer<
  typeof googleContactEmailResponseSchema
>;

export interface GoogleContactEmailMessages {
  emailRequired: string;
  emailInvalid: string;
}

export function createGoogleContactEmailSchema(
  messages: GoogleContactEmailMessages,
) {
  return z.object({
    email: z
      .string()
      .trim()
      .min(1, messages.emailRequired)
      .max(254, messages.emailInvalid)
      .email(messages.emailInvalid),
  });
}

export type GoogleContactEmailFormValues = z.infer<
  ReturnType<typeof createGoogleContactEmailSchema>
>;
