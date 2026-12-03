import { useMutation } from "@tanstack/react-query";
import type { HttpClient, SessionPayload } from "@/shared/api";
import {
  pendingVerificationSchema,
  type PendingVerificationPayload,
  type RegistrationFormValues,
} from "../model/registrationSchema";
import type { SignInFormValues } from "../model/signInSchema";

export function signInWithPassword(
  httpClient: HttpClient,
  credentials: SignInFormValues,
): Promise<SessionPayload> {
  return httpClient.request<SessionPayload>("/accounts/session", {
    method: "POST",
    credentials: "include",
    body: {
      email: credentials.email.trim(),
      password: credentials.password,
    },
  });
}

export function signOutSession(httpClient: HttpClient): Promise<void> {
  return httpClient.request<void>("/accounts/session", {
    method: "DELETE",
    credentials: "include",
  });
}

export function useSignInMutation(
  httpClient: HttpClient,
  onSuccess: (payload: SessionPayload) => void,
) {
  return useMutation({
    mutationFn: (values: SignInFormValues) =>
      signInWithPassword(httpClient, values),
    onSuccess: (data) => onSuccess(data),
  });
}

export function useSignOutMutation(
  httpClient: HttpClient,
  onSettled: () => void,
) {
  return useMutation({
    mutationFn: () => signOutSession(httpClient),
    onSettled,
  });
}

export async function startRegistration(
  httpClient: HttpClient,
  input: RegistrationFormValues,
): Promise<PendingVerificationPayload> {
  const response = await httpClient.request<unknown>(
    "/accounts/registrations",
    {
      method: "POST",
      body: {
        displayName: input.displayName.trim(),
        email: input.email.trim(),
        password: input.password,
      },
    },
  );
  return pendingVerificationSchema.parse(response);
}

export function useStartRegistrationMutation(
  httpClient: HttpClient,
  onSuccess: (
    payload: PendingVerificationPayload,
    variables: RegistrationFormValues,
  ) => void,
) {
  return useMutation({
    mutationFn: (values: RegistrationFormValues) =>
      startRegistration(httpClient, values),
    onSuccess,
  });
}

export type VerifyRegistrationInput =
  | {
      method: "password";
      registrationRef: string;
      code: string;
      password: string;
    }
  | {
      method: "google";
      registrationRef: string;
      code: string;
      continuationToken: string;
    };

export function verifyRegistration(
  httpClient: HttpClient,
  input: VerifyRegistrationInput,
): Promise<SessionPayload> {
  return httpClient.request<SessionPayload>(
    "/accounts/registrations/verification",
    {
      method: "POST",
      credentials: "include",
      body: input,
    },
  );
}

export async function resendRegistrationCode(
  httpClient: HttpClient,
  registrationRef: string,
): Promise<PendingVerificationPayload> {
  const response = await httpClient.request<unknown>(
    "/accounts/registrations/resend",
    {
      method: "POST",
      body: { registrationRef },
    },
  );
  return pendingVerificationSchema.parse(response);
}

export function useVerifyRegistrationMutation(
  httpClient: HttpClient,
  onSuccess: (payload: SessionPayload) => void,
) {
  return useMutation({
    mutationFn: (input: VerifyRegistrationInput) =>
      verifyRegistration(httpClient, input),
    onSuccess,
  });
}

export function useResendRegistrationMutation(
  httpClient: HttpClient,
  onSuccess: (payload: PendingVerificationPayload) => void,
) {
  return useMutation({
    mutationFn: (registrationRef: string) =>
      resendRegistrationCode(httpClient, registrationRef),
    onSuccess,
  });
}
