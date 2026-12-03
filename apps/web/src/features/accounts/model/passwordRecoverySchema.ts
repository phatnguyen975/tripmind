import { z } from "zod";
import { createNewPasswordSchema } from "./passwordPolicy";

export const passwordRecoveryAcknowledgementSchema = z.object({
  outcome: z.literal("accepted"),
});

export type PasswordRecoveryAcknowledgement = z.infer<
  typeof passwordRecoveryAcknowledgementSchema
>;

export interface PasswordRecoveryRequestMessages {
  emailRequired: string;
  emailInvalid: string;
}

export function createPasswordRecoveryRequestSchema(
  messages: PasswordRecoveryRequestMessages,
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

export type PasswordRecoveryRequestFormValues = z.infer<
  ReturnType<typeof createPasswordRecoveryRequestSchema>
>;

export interface PasswordResetMessages {
  passwordRequired: string;
  passwordWeak: string;
}

export function createPasswordResetSchema(messages: PasswordResetMessages) {
  return z.object({
    newPassword: createNewPasswordSchema(messages),
  });
}

export type PasswordResetFormValues = z.infer<
  ReturnType<typeof createPasswordResetSchema>
>;
