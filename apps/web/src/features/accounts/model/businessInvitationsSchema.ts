import { z } from "zod";
import { ApiError } from "@/shared/api";

export const businessAccountStatusSchema = z.enum([
  "pending_activation",
  "active",
  "suspended",
]);

export const invitationLifecycleStatusSchema = z.enum([
  "open",
  "expired",
  "revoked",
  "consumed",
]);

export const invitationDeliveryStateSchema = z.enum([
  "pending",
  "sent",
  "failed",
]);

export const latestInvitationSchema = z.object({
  id: z.string(),
  status: invitationLifecycleStatusSchema,
  issuedAt: z.string(),
  expiresAt: z.string(),
  consumedAt: z.string().nullable(),
  revokedAt: z.string().nullable(),
  deliveryState: invitationDeliveryStateSchema,
  deliveryErrorCode: z.string().nullable(),
  issuedByAdminId: z.string(),
});

export const businessInvitationSummarySchema = z.object({
  accountId: z.string(),
  displayName: z.string(),
  email: z.string(),
  accountStatus: businessAccountStatusSchema,
  createdAt: z.string(),
  activatedAt: z.string().nullable(),
  reissueAvailableAt: z.string().nullable(),
  latestInvitation: latestInvitationSchema,
});

export const businessInvitationListResponseSchema = z.object({
  items: z.array(businessInvitationSummarySchema),
  nextCursor: z.string().nullable(),
});

export type BusinessAccountStatus = z.infer<typeof businessAccountStatusSchema>;
export type InvitationLifecycleStatus = z.infer<
  typeof invitationLifecycleStatusSchema
>;
export type InvitationDeliveryState = z.infer<
  typeof invitationDeliveryStateSchema
>;
export type BusinessInvitationSummary = z.infer<
  typeof businessInvitationSummarySchema
>;
export type BusinessInvitationListResponse = z.infer<
  typeof businessInvitationListResponseSchema
>;

export interface BusinessInvitationsFilter {
  accountStatus: BusinessAccountStatus | "all";
  invitationStatus: InvitationLifecycleStatus | "all";
  deliveryState: InvitationDeliveryState | "all";
}

export interface BusinessInvitationsQueryParams extends BusinessInvitationsFilter {
  limit?: number;
  cursor?: string | null;
}

export function buildBusinessInvitationsQuery(
  params: BusinessInvitationsQueryParams,
): string {
  const search = new URLSearchParams();
  if (params.accountStatus !== "all") {
    search.set("accountStatus", params.accountStatus);
  }
  if (params.invitationStatus !== "all") {
    search.set("invitationStatus", params.invitationStatus);
  }
  if (params.deliveryState !== "all") {
    search.set("deliveryState", params.deliveryState);
  }
  if (params.limit !== undefined) {
    search.set("limit", String(params.limit));
  }
  if (params.cursor) {
    search.set("cursor", params.cursor);
  }
  const qs = search.toString();
  return qs ? `?${qs}` : "";
}

export interface ProvisionBusinessValues {
  displayName: string;
  email: string;
}

export type ProvisionFieldErrorCode = "required" | "invalid" | "tooLong";

export interface ProvisionBusinessErrors {
  displayName?: ProvisionFieldErrorCode;
  email?: ProvisionFieldErrorCode;
}

const EMAIL_PATTERN = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export function validateProvisionBusinessInput(
  values: ProvisionBusinessValues,
): ProvisionBusinessErrors {
  const errors: ProvisionBusinessErrors = {};
  const trimmedName = values.displayName.trim();
  const trimmedEmail = values.email.trim();

  if (trimmedName.length === 0) {
    errors.displayName = "required";
  } else if (trimmedName.length > 120) {
    errors.displayName = "tooLong";
  }

  if (trimmedEmail.length === 0) {
    errors.email = "required";
  } else if (trimmedEmail.length > 254) {
    errors.email = "tooLong";
  } else if (!EMAIL_PATTERN.test(trimmedEmail)) {
    errors.email = "invalid";
  }

  return errors;
}

export type BusinessInvitationProblem =
  | { kind: "unauthenticated" }
  | { kind: "accessDenied" }
  | { kind: "invalidQuery" }
  | { kind: "emailInUse" }
  | { kind: "notFound" }
  | { kind: "accountNotPending" }
  | { kind: "invitationNotOpen" }
  | { kind: "rateLimited"; retryAvailableAt?: string }
  | { kind: "invalidInput"; fieldErrors: ProvisionBusinessErrors }
  | { kind: "unknown" };

function mapFieldCode(code: string): ProvisionFieldErrorCode {
  if (code === "required" || code === "tooLong") return code;
  return "invalid";
}

export function describeBusinessInvitationProblem(
  error: unknown,
): BusinessInvitationProblem {
  if (!(error instanceof ApiError)) {
    return { kind: "unknown" };
  }
  const { status, problem } = error;
  const type = problem.type;

  if (status === 401) return { kind: "unauthenticated" };
  if (status === 403) return { kind: "accessDenied" };
  if (status === 400 && type.endsWith(":invalid-business-invitation-query")) {
    return { kind: "invalidQuery" };
  }
  if (status === 404 && type.endsWith(":business-account-not-found")) {
    return { kind: "notFound" };
  }
  if (status === 409) {
    if (type.endsWith(":email-already-in-use")) return { kind: "emailInUse" };
    if (type.endsWith(":business-account-not-pending")) {
      return { kind: "accountNotPending" };
    }
    if (type.endsWith(":business-invitation-not-open")) {
      return { kind: "invitationNotOpen" };
    }
  }
  if (status === 422 && type.endsWith(":invalid-input")) {
    const fieldErrors: ProvisionBusinessErrors = {};
    for (const item of problem.errors ?? []) {
      if (item.pointer === "/displayName" && !fieldErrors.displayName) {
        fieldErrors.displayName = mapFieldCode(item.code);
      } else if (item.pointer === "/email" && !fieldErrors.email) {
        fieldErrors.email = mapFieldCode(item.code);
      }
    }
    return { kind: "invalidInput", fieldErrors };
  }
  if (status === 429 && type.endsWith(":reissue-rate-limited")) {
    const raw = (problem as Record<string, unknown>).retryAvailableAt;
    return {
      kind: "rateLimited",
      retryAvailableAt: typeof raw === "string" ? raw : undefined,
    };
  }
  return { kind: "unknown" };
}
