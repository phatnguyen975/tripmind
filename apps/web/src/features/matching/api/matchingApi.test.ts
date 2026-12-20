import { describe, expect, it, vi } from "vitest";
import type { HttpClient } from "@/shared/api";
import {
  blockMatchingMember,
  getMyMatchingConsent,
  listMatchingCandidates,
  listMyMatchingBlocks,
  listAdminMemberReports,
  optInToMatching,
  optOutOfMatching,
  submitMemberReport,
  unblockMatchingMember,
} from "./matchingApi";

const UUID_1 = "9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c";
const UUID_2 = "3a4b5c6d-7e8f-4a9b-8c0d-1e2f3a4b5c6d";

function createMockClient(response: unknown): {
  client: HttpClient;
  request: ReturnType<typeof vi.fn>;
} {
  const request = vi.fn().mockResolvedValue(response);
  return {
    client: { request } as unknown as HttpClient,
    request,
  };
}

describe("matchingApi", () => {
  it("reads, opts in, and opts out of matching consent", async () => {
    const consent = {
      optedIn: true,
      optedInAt: "2026-12-19T02:00:00Z",
      hasInterests: true,
    };
    const { client, request } = createMockClient(consent);

    expect(await getMyMatchingConsent(client, { locale: "vi" })).toEqual(
      consent,
    );
    expect(request).toHaveBeenCalledWith("/matching/consent", {
      auth: true,
      headers: { "Accept-Language": "vi" },
      signal: undefined,
    });

    await optInToMatching(client, { locale: "en" });
    expect(request).toHaveBeenCalledWith("/matching/consent", {
      method: "PUT",
      auth: true,
      headers: { "Accept-Language": "en" },
    });

    await optOutOfMatching(client, { locale: "vi" });
    expect(request).toHaveBeenCalledWith("/matching/consent", {
      method: "DELETE",
      auth: true,
      headers: { "Accept-Language": "vi" },
    });
  });

  it("lists candidates with limit and cursor", async () => {
    const page = {
      items: [
        {
          memberId: UUID_1,
          displayName: "Minh",
          avatarUrl: null,
          email: "minh@example.com",
          interestTags: ["coffee"],
          matchScore: 84,
        },
      ],
      nextCursor: "next-1",
    };
    const { client, request } = createMockClient(page);

    expect(
      await listMatchingCandidates(client, {
        limit: 10,
        cursor: "cur-0",
        locale: "vi",
      }),
    ).toEqual(page);
    expect(request).toHaveBeenCalledWith(
      "/matching/candidates?limit=10&cursor=cur-0",
      {
        auth: true,
        headers: { "Accept-Language": "vi" },
        signal: undefined,
      },
    );
  });

  it("omits empty query parameters on block list requests", async () => {
    const { client, request } = createMockClient({
      items: [],
      nextCursor: null,
    });

    await listMyMatchingBlocks(client, {
      limit: null,
      cursor: "",
      locale: "en",
    });
    expect(request).toHaveBeenCalledWith("/matching/blocks", {
      auth: true,
      headers: { "Accept-Language": "en" },
      signal: undefined,
    });
  });

  it("blocks and unblocks a member by UUID", async () => {
    const blocked = {
      memberId: UUID_1,
      displayName: "Minh",
      avatarUrl: null,
      blockedAt: "2026-12-19T02:15:00Z",
    };
    const { client, request } = createMockClient(blocked);

    expect(await blockMatchingMember(client, UUID_1, { locale: "vi" })).toEqual(
      blocked,
    );
    expect(request).toHaveBeenCalledWith(`/matching/blocks/${UUID_1}`, {
      method: "PUT",
      auth: true,
      headers: { "Accept-Language": "vi" },
    });

    request.mockResolvedValueOnce(undefined);
    await unblockMatchingMember(client, UUID_1, { locale: "vi" });
    expect(request).toHaveBeenCalledWith(`/matching/blocks/${UUID_1}`, {
      method: "DELETE",
      auth: true,
      headers: { "Accept-Language": "vi" },
    });
  });

  it("submits a member report with Idempotency-Key header", async () => {
    const report = {
      reportId: UUID_2,
      reportedMemberId: UUID_1,
      reason: "Fake profile",
      reportedAt: "2026-12-19T02:20:00Z",
    };
    const { client, request } = createMockClient(report);

    expect(
      await submitMemberReport(
        client,
        {
          reportedMemberId: UUID_1,
          reason: "Fake profile",
          idempotencyKey: "idem-key-123",
        },
        { locale: "en" },
      ),
    ).toEqual(report);
    expect(request).toHaveBeenCalledWith("/matching/reports", {
      method: "POST",
      auth: true,
      headers: {
        "Accept-Language": "en",
        "Idempotency-Key": "idem-key-123",
      },
      body: {
        reportedMemberId: UUID_1,
        reason: "Fake profile",
      },
    });
  });

  it("lists admin member reports with optional filters, limit, and cursor", async () => {
    const page = {
      items: [
        {
          reportId: UUID_2,
          reason: "Profile appears to impersonate another person",
          reportedAt: "2026-12-19T02:20:00Z",
          reporter: { accountId: UUID_1, displayName: "Linh" },
          reportedMember: {
            accountId: "9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c",
            displayName: "Minh",
          },
        },
      ],
      nextCursor: "next-admin-1",
    };
    const { client, request } = createMockClient(page);

    expect(
      await listAdminMemberReports(client, {
        reporterId: UUID_1,
        reportedMemberId: "9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c",
        limit: 20,
        cursor: "cur-0",
        locale: "vi",
      }),
    ).toEqual(page);
    expect(request).toHaveBeenCalledWith(
      `/admin/member-reports?reporterId=${UUID_1}&reportedMemberId=9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c&limit=20&cursor=cur-0`,
      {
        auth: true,
        headers: { "Accept-Language": "vi" },
        signal: undefined,
      },
    );
  });
});
