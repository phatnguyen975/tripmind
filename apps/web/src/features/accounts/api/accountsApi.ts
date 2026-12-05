import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { HttpClient, SessionPayload } from "@/shared/api";
import {
  googleAttemptSchema,
  googleContactEmailResponseSchema,
  googleSessionResponseSchema,
  type GoogleAttemptPayload,
  type GoogleContactEmailResponse,
  type GoogleSessionResponse,
} from "../model/googleSchema";
import {
  myInterestsResponseSchema,
  type MyInterests,
} from "../model/interestSchema";
import {
  passwordRecoveryAcknowledgementSchema,
  type PasswordRecoveryAcknowledgement,
} from "../model/passwordRecoverySchema";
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

export function myInterestsQueryKey(accountId: string) {
  return ["accounts", accountId, "interests"] as const;
}

export async function getMyInterests(
  httpClient: HttpClient,
  signal?: AbortSignal,
): Promise<MyInterests> {
  const response = await httpClient.request<unknown>("/accounts/me/interests", {
    auth: true,
    signal,
  });
  return myInterestsResponseSchema.parse(response);
}

export async function replaceMyInterests(
  httpClient: HttpClient,
  interestTags: readonly string[],
): Promise<MyInterests> {
  const response = await httpClient.request<unknown>("/accounts/me/interests", {
    method: "PUT",
    auth: true,
    body: { interestTags },
  });
  return myInterestsResponseSchema.parse(response);
}

export function useMyInterestsQuery(httpClient: HttpClient, accountId: string) {
  return useQuery({
    queryKey: myInterestsQueryKey(accountId),
    queryFn: ({ signal }) => getMyInterests(httpClient, signal),
  });
}

export function useReplaceMyInterestsMutation(
  httpClient: HttpClient,
  accountId: string,
  onSuccess?: (payload: MyInterests) => void,
) {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: (interestTags: readonly string[]) =>
      replaceMyInterests(httpClient, interestTags),
    onSuccess: (payload) => {
      queryClient.setQueryData(myInterestsQueryKey(accountId), payload);
      onSuccess?.(payload);
    },
  });
}

export async function requestPasswordRecovery(
  httpClient: HttpClient,
  input: { email: string },
): Promise<PasswordRecoveryAcknowledgement> {
  const response = await httpClient.request<unknown>(
    "/accounts/password-recovery",
    {
      method: "POST",
      body: { email: input.email.trim() },
    },
  );
  return passwordRecoveryAcknowledgementSchema.parse(response);
}

export function completePasswordRecovery(
  httpClient: HttpClient,
  input: { resetToken: string; newPassword: string },
): Promise<void> {
  return httpClient.request<void>("/accounts/password-recovery/completion", {
    method: "POST",
    body: input,
  });
}

export function usePasswordRecoveryRequestMutation(
  httpClient: HttpClient,
  onSuccess: (payload: PasswordRecoveryAcknowledgement) => void,
) {
  return useMutation({
    mutationFn: (values: { email: string }) =>
      requestPasswordRecovery(httpClient, values),
    onSuccess,
  });
}

export function usePasswordRecoveryCompletionMutation(
  httpClient: HttpClient,
  onSuccess: () => void,
) {
  return useMutation({
    mutationFn: (values: { resetToken: string; newPassword: string }) =>
      completePasswordRecovery(httpClient, values),
    onSuccess,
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

export async function prepareGoogleSignIn(
  httpClient: HttpClient,
): Promise<GoogleAttemptPayload> {
  const response = await httpClient.request<unknown>(
    "/accounts/session/google/attempts",
    {
      method: "POST",
    },
  );
  return googleAttemptSchema.parse(response);
}

export async function signInWithGoogle(
  httpClient: HttpClient,
  input: { attemptRef: string; idToken: string },
): Promise<GoogleSessionResponse> {
  const response = await httpClient.request<unknown>(
    "/accounts/session/google",
    {
      method: "POST",
      credentials: "include",
      body: input,
    },
  );
  return googleSessionResponseSchema.parse(response);
}

export async function submitGoogleContactEmail(
  httpClient: HttpClient,
  input: { email: string; continuationToken: string },
): Promise<GoogleContactEmailResponse> {
  const response = await httpClient.request<unknown>(
    "/accounts/session/google/contact-email",
    {
      method: "POST",
      body: {
        email: input.email.trim(),
        continuationToken: input.continuationToken,
      },
    },
  );
  return googleContactEmailResponseSchema.parse(response);
}

export function linkMyGoogleIdentity(
  httpClient: HttpClient,
  continuationToken: string,
  accessToken?: string,
): Promise<void> {
  return httpClient.request<void>("/accounts/me/google-identity", {
    method: "PUT",
    auth: !accessToken,
    headers: accessToken
      ? { Authorization: `Bearer ${accessToken}` }
      : undefined,
    body: { continuationToken },
  });
}

export function useGoogleContactEmailMutation(
  httpClient: HttpClient,
  onSuccess: (payload: GoogleContactEmailResponse) => void,
) {
  return useMutation({
    mutationFn: (input: { email: string; continuationToken: string }) =>
      submitGoogleContactEmail(httpClient, input),
    onSuccess,
  });
}
