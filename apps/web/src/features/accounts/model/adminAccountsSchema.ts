import { z } from "zod";
import { ApiError } from "@/shared/api";

export const managedAccountRoleSchema = z.enum(["member", "business"]);
export const managedAccountStatusSchema = z.enum([
  "pending_activation",
  "active",
  "suspended",
]);
export const accountStatusActionTypeSchema = z.enum(["suspend", "reactivate"]);
export const statusDeliveryStateSchema = z.enum(["pending", "sent", "failed"]);

export const managedAccountSummarySchema = z.object({
  accountId: z.string(),
  displayName: z.string(),
  email: z.string(),
  avatarUrl: z.string().nullable(),
  role: managedAccountRoleSchema,
  status: managedAccountStatusSchema,
  createdAt: z.string(),
  activatedAt: z.string().nullable(),
});

export const managedAccountListResponseSchema = z.object({
  items: z.array(managedAccountSummarySchema),
  nextCursor: z.string().nullable(),
});

export const accountStatusActorSchema = z.object({
  accountId: z.string(),
  displayName: z.string(),
  email: z.string(),
});

export const accountStatusHistoryEntrySchema = z.object({
  actionId: z.string(),
  action: accountStatusActionTypeSchema,
  reason: z.string().nullable(),
  actor: accountStatusActorSchema,
  actedAt: z.string(),
  deliveryState: statusDeliveryStateSchema,
  deliveryErrorCode: z.string().nullable(),
});

export const managedAccountSignInMethodsSchema = z.object({
  hasLocalPassword: z.boolean(),
  linkedProviders: z.array(z.string()),
});

export const managedAccountDetailSchema = managedAccountSummarySchema.extend({
  signInMethods: managedAccountSignInMethodsSchema,
  activeSessionCount: z.number().int().nonnegative(),
  statusHistory: z.array(accountStatusHistoryEntrySchema),
});

export const suspendReasonSchema = z
  .string()
  .transform((value) => value.trim())
  .pipe(z.string().min(1).max(500));

export const reactivateReasonSchema = z
  .string()
  .transform((value) => value.trim())
  .pipe(z.string().max(500));

export type ManagedAccountRole = z.infer<typeof managedAccountRoleSchema>;
export type ManagedAccountStatus = z.infer<typeof managedAccountStatusSchema>;
export type AccountStatusActionType = z.infer<
  typeof accountStatusActionTypeSchema
>;
export type StatusDeliveryState = z.infer<typeof statusDeliveryStateSchema>;
export type ManagedAccountSummary = z.infer<typeof managedAccountSummarySchema>;
export type ManagedAccountListResponse = z.infer<
  typeof managedAccountListResponseSchema
>;
export type AccountStatusHistoryEntry = z.infer<
  typeof accountStatusHistoryEntrySchema
>;
export type ManagedAccountDetail = z.infer<typeof managedAccountDetailSchema>;

export function toManagedAccountSummary(
  detail: ManagedAccountDetail,
): ManagedAccountSummary {
  return {
    accountId: detail.accountId,
    displayName: detail.displayName,
    email: detail.email,
    avatarUrl: detail.avatarUrl,
    role: detail.role,
    status: detail.status,
    createdAt: detail.createdAt,
    activatedAt: detail.activatedAt,
  };
}

export interface AdminAccountsFilter {
  q: string;
  role: ManagedAccountRole | "all";
  status: ManagedAccountStatus | "all";
}

export interface AdminAccountsQueryParams extends AdminAccountsFilter {
  limit?: number;
  cursor?: string | null;
}

export function buildAdminAccountsQuery(
  params: AdminAccountsQueryParams,
): string {
  const search = new URLSearchParams();
  const trimmedQ = params.q.trim();
  if (trimmedQ.length > 0) {
    search.set("q", trimmedQ);
  }
  if (params.role !== "all") {
    search.set("role", params.role);
  }
  if (params.status !== "all") {
    search.set("status", params.status);
  }
  if (params.limit !== undefined) {
    search.set("limit", String(params.limit));
  }
  if (params.cursor) {
    search.set("cursor", params.cursor);
  }
  const query = search.toString();
  return query ? `?${query}` : "";
}

export type AdminAccountProblemKind =
  | "invalid_query"
  | "unauthenticated"
  | "forbidden"
  | "not_found"
  | "already_suspended"
  | "not_suspended"
  | "invalid_input"
  | "unexpected";

export interface DescribedAdminAccountProblem {
  kind: AdminAccountProblemKind;
  detail?: string;
}

export function describeAdminAccountProblem(
  error: unknown,
): DescribedAdminAccountProblem {
  if (!(error instanceof ApiError)) {
    return { kind: "unexpected" };
  }
  const type = error.problem.type ?? "";
  if (
    error.status === 400 ||
    type === "urn:tripmind:problem:invalid-managed-account-query"
  ) {
    return { kind: "invalid_query", detail: error.problem.detail };
  }
  if (error.status === 401) {
    return { kind: "unauthenticated", detail: error.problem.detail };
  }
  if (error.status === 403) {
    return { kind: "forbidden", detail: error.problem.detail };
  }
  if (
    error.status === 404 ||
    type === "urn:tripmind:problem:managed-account-not-found"
  ) {
    return { kind: "not_found", detail: error.problem.detail };
  }
  if (type === "urn:tripmind:problem:account-already-suspended") {
    return { kind: "already_suspended", detail: error.problem.detail };
  }
  if (type === "urn:tripmind:problem:account-not-suspended") {
    return { kind: "not_suspended", detail: error.problem.detail };
  }
  if (error.status === 422 || type === "urn:tripmind:problem:invalid-input") {
    return { kind: "invalid_input", detail: error.problem.detail };
  }
  return { kind: "unexpected", detail: error.problem.detail };
}
