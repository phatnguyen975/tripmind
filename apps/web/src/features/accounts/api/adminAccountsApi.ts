import { useMutation } from "@tanstack/react-query";
import type { HttpClient } from "@/shared/api";
import {
  buildAdminAccountsQuery,
  managedAccountDetailSchema,
  managedAccountListResponseSchema,
  type AdminAccountsQueryParams,
  type ManagedAccountDetail,
  type ManagedAccountListResponse,
} from "../model/adminAccountsSchema";

export async function listManagedAccounts(
  httpClient: HttpClient,
  params: AdminAccountsQueryParams,
  signal?: AbortSignal,
): Promise<ManagedAccountListResponse> {
  const qs = buildAdminAccountsQuery(params);
  const response = await httpClient.request<unknown>(`/admin/accounts${qs}`, {
    auth: true,
    signal,
  });
  return managedAccountListResponseSchema.parse(response);
}

export async function getManagedAccountDetail(
  httpClient: HttpClient,
  accountId: string,
  signal?: AbortSignal,
): Promise<ManagedAccountDetail> {
  const response = await httpClient.request<unknown>(
    `/admin/accounts/${encodeURIComponent(accountId)}`,
    {
      auth: true,
      signal,
    },
  );
  return managedAccountDetailSchema.parse(response);
}

export async function suspendManagedAccount(
  httpClient: HttpClient,
  accountId: string,
  reason: string,
): Promise<ManagedAccountDetail> {
  const response = await httpClient.request<unknown>(
    `/admin/accounts/${encodeURIComponent(accountId)}/suspension`,
    {
      method: "POST",
      auth: true,
      body: { reason: reason.trim() },
    },
  );
  return managedAccountDetailSchema.parse(response);
}

export async function reactivateManagedAccount(
  httpClient: HttpClient,
  accountId: string,
  reason?: string,
): Promise<ManagedAccountDetail> {
  const trimmed = reason?.trim() ?? "";
  const response = await httpClient.request<unknown>(
    `/admin/accounts/${encodeURIComponent(accountId)}/reactivation`,
    {
      method: "POST",
      auth: true,
      body: trimmed.length > 0 ? { reason: trimmed } : {},
    },
  );
  return managedAccountDetailSchema.parse(response);
}

export function useSuspendManagedAccountMutation(httpClient: HttpClient) {
  return useMutation({
    mutationFn: ({
      accountId,
      reason,
    }: {
      accountId: string;
      reason: string;
    }) => suspendManagedAccount(httpClient, accountId, reason),
  });
}

export function useReactivateManagedAccountMutation(httpClient: HttpClient) {
  return useMutation({
    mutationFn: ({
      accountId,
      reason,
    }: {
      accountId: string;
      reason?: string;
    }) => reactivateManagedAccount(httpClient, accountId, reason),
  });
}
