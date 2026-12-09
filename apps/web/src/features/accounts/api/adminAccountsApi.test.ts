import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { ApiError, createHttpClient, createSessionManager } from "@/shared/api";
import { server } from "../../../../tests/support/server";
import {
  getManagedAccountDetail,
  listManagedAccounts,
  reactivateManagedAccount,
  suspendManagedAccount,
} from "./adminAccountsApi";

const BASE_URL = "http://localhost:8080";

function createTestClient() {
  const sessionManager = createSessionManager({ baseUrl: BASE_URL });
  sessionManager.setSession({
    outcome: "signedIn",
    accessToken: "admin-token",
    expiresIn: 900,
    account: {
      id: "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f",
      displayName: "Admin Minh",
      email: "minh@tripmind.example",
      avatarUrl: null,
      role: "admin",
    },
  });
  return createHttpClient({
    baseUrl: BASE_URL,
    sessionManager,
  });
}

const SAMPLE_DETAIL = {
  accountId: "9d4e2f10-3a8b-4c6d-8e1f-2b5a7c9d0e11",
  displayName: "Linh Tran",
  email: "linh@example.com",
  avatarUrl: null,
  role: "member" as const,
  status: "suspended" as const,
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
      action: "suspend" as const,
      reason: "Repeated spam reports",
      actor: {
        accountId: "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f",
        displayName: "Admin Minh",
        email: "minh@tripmind.example",
      },
      actedAt: "2026-12-09T02:00:00Z",
      deliveryState: "sent" as const,
      deliveryErrorCode: null,
    },
  ],
};

describe("adminAccountsApi", () => {
  it("lists managed accounts with query parameters", async () => {
    let capturedUrl = "";
    server.use(
      http.get(`${BASE_URL}/admin/accounts`, ({ request }) => {
        capturedUrl = request.url;
        return HttpResponse.json({
          items: [
            {
              accountId: SAMPLE_DETAIL.accountId,
              displayName: SAMPLE_DETAIL.displayName,
              email: SAMPLE_DETAIL.email,
              avatarUrl: null,
              role: "member",
              status: "active",
              createdAt: SAMPLE_DETAIL.createdAt,
              activatedAt: SAMPLE_DETAIL.activatedAt,
            },
          ],
          nextCursor: "next-1",
        });
      }),
    );

    const client = createTestClient();
    const res = await listManagedAccounts(client, {
      q: "  Linh  ",
      role: "member",
      status: "active",
      limit: 20,
    });

    expect(capturedUrl).toContain("q=Linh");
    expect(capturedUrl).toContain("role=member");
    expect(capturedUrl).toContain("status=active");
    expect(res.items).toHaveLength(1);
    expect(res.nextCursor).toBe("next-1");
  });

  it("fetches managed account detail", async () => {
    server.use(
      http.get(`${BASE_URL}/admin/accounts/${SAMPLE_DETAIL.accountId}`, () =>
        HttpResponse.json(SAMPLE_DETAIL),
      ),
    );

    const client = createTestClient();
    const detail = await getManagedAccountDetail(
      client,
      SAMPLE_DETAIL.accountId,
    );
    expect(detail.accountId).toBe(SAMPLE_DETAIL.accountId);
    expect(detail.status).toBe("suspended");
  });

  it("suspends a managed account with trimmed reason", async () => {
    let capturedBody: unknown = null;
    server.use(
      http.post(
        `${BASE_URL}/admin/accounts/${SAMPLE_DETAIL.accountId}/suspension`,
        async ({ request }) => {
          capturedBody = await request.json();
          return HttpResponse.json(SAMPLE_DETAIL);
        },
      ),
    );

    const client = createTestClient();
    const detail = await suspendManagedAccount(
      client,
      SAMPLE_DETAIL.accountId,
      "  Repeated spam reports  ",
    );
    expect(capturedBody).toEqual({ reason: "Repeated spam reports" });
    expect(detail.status).toBe("suspended");
  });

  it("reactivates a managed account with {} when reason is blank", async () => {
    let capturedBody: unknown = null;
    server.use(
      http.post(
        `${BASE_URL}/admin/accounts/${SAMPLE_DETAIL.accountId}/reactivation`,
        async ({ request }) => {
          capturedBody = await request.json();
          return HttpResponse.json({
            ...SAMPLE_DETAIL,
            status: "active",
          });
        },
      ),
    );

    const client = createTestClient();
    const detail = await reactivateManagedAccount(
      client,
      SAMPLE_DETAIL.accountId,
      "   ",
    );
    expect(capturedBody).toEqual({});
    expect(detail.status).toBe("active");
  });

  it("propagates ApiError on 409 conflict", async () => {
    server.use(
      http.post(
        `${BASE_URL}/admin/accounts/${SAMPLE_DETAIL.accountId}/suspension`,
        () =>
          HttpResponse.json(
            {
              type: "urn:tripmind:problem:account-already-suspended",
              title: "Account already suspended",
              status: 409,
            },
            { status: 409 },
          ),
      ),
    );

    const client = createTestClient();
    await expect(
      suspendManagedAccount(client, SAMPLE_DETAIL.accountId, "Reason"),
    ).rejects.toBeInstanceOf(ApiError);
  });
});
