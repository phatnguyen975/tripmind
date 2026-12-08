import { useMutation } from "@tanstack/react-query";
import type { HttpClient } from "@/shared/api";
import {
  buildBusinessInvitationsQuery,
  businessInvitationListResponseSchema,
  businessInvitationSummarySchema,
  type BusinessInvitationListResponse,
  type BusinessInvitationSummary,
  type BusinessInvitationsQueryParams,
  type ProvisionBusinessValues,
} from "../model/businessInvitationsSchema";

export async function listBusinessInvitations(
  httpClient: HttpClient,
  params: BusinessInvitationsQueryParams,
  signal?: AbortSignal,
): Promise<BusinessInvitationListResponse> {
  const qs = buildBusinessInvitationsQuery(params);
  const response = await httpClient.request<unknown>(
    `/admin/business-invitations${qs}`,
    {
      auth: true,
      signal,
    },
  );
  return businessInvitationListResponseSchema.parse(response);
}

export async function createBusinessInvitation(
  httpClient: HttpClient,
  values: ProvisionBusinessValues,
): Promise<BusinessInvitationSummary> {
  const response = await httpClient.request<unknown>(
    "/admin/business-invitations",
    {
      method: "POST",
      auth: true,
      body: {
        displayName: values.displayName.trim(),
        email: values.email.trim(),
      },
    },
  );
  return businessInvitationSummarySchema.parse(response);
}

export async function reissueBusinessInvitation(
  httpClient: HttpClient,
  accountId: string,
): Promise<BusinessInvitationSummary> {
  const response = await httpClient.request<unknown>(
    `/admin/business-invitations/${encodeURIComponent(accountId)}/reissue`,
    {
      method: "POST",
      auth: true,
    },
  );
  return businessInvitationSummarySchema.parse(response);
}

export async function revokeBusinessInvitation(
  httpClient: HttpClient,
  accountId: string,
): Promise<BusinessInvitationSummary> {
  const response = await httpClient.request<unknown>(
    `/admin/business-invitations/${encodeURIComponent(accountId)}/revocation`,
    {
      method: "POST",
      auth: true,
    },
  );
  return businessInvitationSummarySchema.parse(response);
}

export function useCreateBusinessInvitationMutation(httpClient: HttpClient) {
  return useMutation({
    mutationFn: (values: ProvisionBusinessValues) =>
      createBusinessInvitation(httpClient, values),
  });
}

export function useReissueBusinessInvitationMutation(httpClient: HttpClient) {
  return useMutation({
    mutationFn: (accountId: string) =>
      reissueBusinessInvitation(httpClient, accountId),
  });
}

export function useRevokeBusinessInvitationMutation(httpClient: HttpClient) {
  return useMutation({
    mutationFn: (accountId: string) =>
      revokeBusinessInvitation(httpClient, accountId),
  });
}
