import { z } from "zod";

export function createSignInSchema(messages: {
  emailRequired: string;
  emailInvalid: string;
  passwordRequired: string;
}) {
  return z.object({
    email: z
      .string()
      .trim()
      .min(1, messages.emailRequired)
      .max(254, messages.emailInvalid)
      .email(messages.emailInvalid),
    password: z.string().min(1, messages.passwordRequired).max(8192),
  });
}

export type SignInFormValues = {
  email: string;
  password: string;
};
