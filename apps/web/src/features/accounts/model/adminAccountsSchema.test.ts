import { describe, expect, it } from "vitest";
import { ApiError } from "@/shared/api";
import {
  buildAdminAccountsQuery,
  describeAdminAccountProblem,
  managedAccountDetailSchema,
  managedAccountListResponseSchema,
  managedAccountSummarySchema,
  reactivateReasonSchema,
  suspendReasonSchema,
} from "./adminAccountsSchema";

describe("adminAccountsSchema", () => {
  it("parses managed account summary and list response", () => {
    const summary = managedAccountSummarySchema.parse({
      accountId: "9d4e2f10-3a8b-4c6d-8e1f-2b5a7c9d0e11",
      displayName: "Linh Tran",
      email: "linh@example.com",
      avatarUrl: null,
      role: "member",
      status: "active",
      createdAt: "2026-12-01T08:00:00Z",
      activatedAt: "2026-12-01T08:05:00Z",
    });

    expect(summary.role).toBe("member");
    expect(summary.status).toBe("active");

    const list = managedAccountListResponseSchema.parse({
      items: [summary],
      nextCursor: null,
    });
    expect(list.items).toHaveLength(1);
    expect(list.nextCursor).toBeNull();
  });

  it("rejects admin role in managed account summary", () => {
    expect(() =>
      managedAccountSummarySchema.parse({
        accountId: "9d4e2f10-3a8b-4c6d-8e1f-2b5a7c9d0e11",
        displayName: "Admin Lan",
        email: "lan@tripmind.example",
        avatarUrl: null,
        role: "admin",
        status: "active",
        createdAt: "2026-12-01T08:00:00Z",
        activatedAt: "2026-12-01T08:05:00Z",
      }),
    ).toThrow();
  });

  it("parses managed account detail with statusHistory", () => {
    const detail = managedAccountDetailSchema.parse({
      accountId: "9d4e2f10-3a8b-4c6d-8e1f-2b5a7c9d0e11",
      displayName: "Linh Tran",
      email: "linh@example.com",
      avatarUrl: null,
      role: "member",
      status: "suspended",
      createdAt: "2026-12-01T08:00:00Z",
      activatedAt: "2026-12-01T08:05:00Z",
      signInMethods: {
        hasLocalPassword: true,
        linkedProviders: ["google"],
      },
      activeSessionCount: 0,
      statusHistory: [
        {
          actionId: "4c8d1e2f-6a7b-4c8d-9e0f-1a2b3c4d5e6f",
          action: "suspend",
          reason: "Repeated spam reports",
          actor: {
            accountId: "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f",
            displayName: "Admin Minh",
            email: "minh@tripmind.example",
          },
          actedAt: "2026-12-09T02:00:00Z",
          deliveryState: "failed",
          deliveryErrorCode: "provider_unavailable",
        },
      ],
    });

    expect(detail.statusHistory[0]?.deliveryState).toBe("failed");
    expect(detail.statusHistory[0]?.deliveryErrorCode).toBe(
      "provider_unavailable",
    );
  });

  it("builds query string omitting empty q and 'all' filters", () => {
    expect(
      buildAdminAccountsQuery({
        q: "   ",
        role: "all",
        status: "all",
      }),
    ).toBe("");

    expect(
      buildAdminAccountsQuery({
        q: "  Saigon  ",
        role: "business",
        status: "pending_activation",
        limit: 20,
        cursor: "abc123",
      }),
    ).toBe(
      "?q=Saigon&role=business&status=pending_activation&limit=20&cursor=abc123",
    );
  });

  it("validates suspend and reactivate reasons", () => {
    expect(suspendReasonSchema.safeParse("   ").success).toBe(false);
    expect(suspendReasonSchema.safeParse("x".repeat(501)).success).toBe(false);
    expect(suspendReasonSchema.safeParse("  Valid reason  ").success).toBe(
      true,
    );

    expect(reactivateReasonSchema.safeParse("").success).toBe(true);
    expect(reactivateReasonSchema.safeParse("   ").success).toBe(true);
    expect(reactivateReasonSchema.safeParse("x".repeat(501)).success).toBe(
      false,
    );
    expect(reactivateReasonSchema.safeParse("Appeal approved").success).toBe(
      true,
    );
  });

  it("maps RFC 9457 problem types to deterministic problem kinds", () => {
    const makeError = (status: number, type: string, detail = "Problem") =>
      new ApiError({
        type,
        title: "Problem",
        status,
        detail,
      });

    expect(
      describeAdminAccountProblem(
        makeError(400, "urn:tripmind:problem:invalid-managed-account-query"),
      ).kind,
    ).toBe("invalid_query");
    expect(
      describeAdminAccountProblem(
        makeError(401, "urn:tripmind:problem:invalid-access-token"),
      ).kind,
    ).toBe("unauthenticated");
    expect(
      describeAdminAccountProblem(
        makeError(403, "urn:tripmind:problem:access-denied"),
      ).kind,
    ).toBe("forbidden");
    expect(
      describeAdminAccountProblem(
        makeError(404, "urn:tripmind:problem:managed-account-not-found"),
      ).kind,
    ).toBe("not_found");
    expect(
      describeAdminAccountProblem(
        makeError(409, "urn:tripmind:problem:account-already-suspended"),
      ).kind,
    ).toBe("already_suspended");
    expect(
      describeAdminAccountProblem(
        makeError(409, "urn:tripmind:problem:account-not-suspended"),
      ).kind,
    ).toBe("not_suspended");
    expect(
      describeAdminAccountProblem(
        makeError(422, "urn:tripmind:problem:invalid-input", "Reason required"),
      ).kind,
    ).toBe("invalid_input");
  });
});
