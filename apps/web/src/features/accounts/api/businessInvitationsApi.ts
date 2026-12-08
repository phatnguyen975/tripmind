import { useMutation } from "@tanstack/react-query";
import {
  sessionPayloadSchema,
  type HttpClient,
  type SessionPayload,
} from "@/shared/api";
import {
  businessInvitationPreviewSchema,
  type BusinessInvitationPreview,
} from "../model/businessActivationSchema";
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

export async function previewBusinessInvitation(
  httpClient: HttpClient,
  token: string,
  signal?: AbortSignal,
): Promise<BusinessInvitationPreview> {
  const response = await httpClient.request<unknown>(
    "/business-invitations/preview",
    {
      method: "POST",
      body: { token },
      signal,
    },
  );
  return businessInvitationPreviewSchema.parse(response);
}

export interface ActivateBusinessAccountInput {
  token: string;
  password: string;
  avatar?: File | null;
}

export async function activateBusinessAccount(
  httpClient: HttpClient,
  input: ActivateBusinessAccountInput,
): Promise<SessionPayload> {
  const formData = new FormData();
  formData.append("token", input.token);
  formData.append("password", input.password);
  if (input.avatar) {
    formData.append("avatar", input.avatar);
  }

  const response = await httpClient.request<unknown>(
    "/business-invitations/activation",
    {
      method: "POST",
      body: formData,
      credentials: "include",
    },
  );
  return sessionPayloadSchema.parse(response);
}

export function useActivateBusinessAccountMutation(
  httpClient: HttpClient,
  onSuccess: (payload: SessionPayload) => void,
) {
  return useMutation({
    mutationFn: (input: ActivateBusinessAccountInput) =>
      activateBusinessAccount(httpClient, input),
    onSuccess,
  });
}
