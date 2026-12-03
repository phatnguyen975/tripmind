import { useMutation } from "@tanstack/react-query";
import type { HttpClient, SessionPayload } from "@/shared/api";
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
