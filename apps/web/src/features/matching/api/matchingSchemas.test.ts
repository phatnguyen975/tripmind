import { describe, expect, it } from "vitest";
import {
  blockedMemberPageSchema,
  blockedMemberSchema,
  matchingCandidatePageSchema,
  matchingCandidateSchema,
  matchingConsentSchema,
  memberReportSchema,
  adminMemberReportSchema,
  adminMemberReportPageSchema,
} from "./matchingSchemas";

const UUID_1 = "9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c";
const UUID_2 = "3a4b5c6d-7e8f-4a9b-8c0d-1e2f3a4b5c6d";

describe("matchingSchemas", () => {
  it("parses valid matching consent projections", () => {
    expect(
      matchingConsentSchema.parse({
        optedIn: true,
        optedInAt: "2026-12-19T02:00:00Z",
        hasInterests: true,
      }),
    ).toEqual({
      optedIn: true,
      optedInAt: "2026-12-19T02:00:00Z",
      hasInterests: true,
    });

    expect(
      matchingConsentSchema.parse({
        optedIn: false,
        optedInAt: null,
        hasInterests: false,
      }),
    ).toEqual({
      optedIn: false,
      optedInAt: null,
      hasInterests: false,
    });
  });

  it("rejects malformed matching consent payloads", () => {
    expect(() =>
      matchingConsentSchema.parse({ optedIn: "yes", optedInAt: null }),
    ).toThrow();
  });

  it("parses valid candidate and candidate page responses", () => {
    const candidate = {
      memberId: UUID_1,
      displayName: "Minh",
      avatarUrl: null,
      email: "minh@example.com",
      interestTags: ["museums", "coffee"],
      matchScore: 84,
    };
    expect(matchingCandidateSchema.parse(candidate)).toEqual(candidate);
    expect(
      matchingCandidatePageSchema.parse({
        items: [candidate],
        nextCursor: "cursor-page-2",
      }),
    ).toEqual({
      items: [candidate],
      nextCursor: "cursor-page-2",
    });
  });

  it("rejects out-of-range or fractional match scores", () => {
    const base = {
      memberId: UUID_1,
      displayName: "Minh",
      avatarUrl: null,
      email: "minh@example.com",
      interestTags: ["coffee"],
    };
    expect(() =>
      matchingCandidateSchema.parse({ ...base, matchScore: 101 }),
    ).toThrow();
    expect(() =>
      matchingCandidateSchema.parse({ ...base, matchScore: -1 }),
    ).toThrow();
    expect(() =>
      matchingCandidateSchema.parse({ ...base, matchScore: 72.5 }),
    ).toThrow();
  });

  it("parses valid blocked member and page responses", () => {
    const blocked = {
      memberId: UUID_1,
      displayName: "Minh",
      avatarUrl: null,
      blockedAt: "2026-12-19T02:15:00Z",
    };
    expect(blockedMemberSchema.parse(blocked)).toEqual(blocked);
    expect(
      blockedMemberPageSchema.parse({
        items: [blocked],
        nextCursor: null,
      }),
    ).toEqual({
      items: [blocked],
      nextCursor: null,
    });
  });

  it("parses valid member report confirmation", () => {
    const report = {
      reportId: UUID_2,
      reportedMemberId: UUID_1,
      reason: "Profile appears to impersonate another person",
      reportedAt: "2026-12-19T02:20:00Z",
    };
    expect(memberReportSchema.parse(report)).toEqual(report);
  });

  it("rejects blank or over-length report reason", () => {
    const base = {
      reportId: UUID_2,
      reportedMemberId: UUID_1,
      reportedAt: "2026-12-19T02:20:00Z",
    };
    expect(() => memberReportSchema.parse({ ...base, reason: "" })).toThrow();
    expect(() =>
      memberReportSchema.parse({ ...base, reason: "a".repeat(501) }),
    ).toThrow();
  });

  it("parses valid admin member report and page responses without email or interests", () => {
    const item = {
      reportId: UUID_2,
      reason: "Profile appears to impersonate another person",
      reportedAt: "2026-12-19T02:20:00Z",
      reporter: {
        accountId: UUID_1,
        displayName: "Linh",
      },
      reportedMember: {
        accountId: "9c1e5b7a-3d2f-4a8e-8b6c-1d2e3f4a5b6c",
        displayName: "Minh",
      },
    };
    expect(adminMemberReportSchema.parse(item)).toEqual(item);
    expect(
      adminMemberReportPageSchema.parse({
        items: [item],
        nextCursor: "cursor-2",
      }),
    ).toEqual({
      items: [item],
      nextCursor: "cursor-2",
    });
  });

  it("rejects admin member report missing reporter or reportedMember", () => {
    expect(() =>
      adminMemberReportSchema.parse({
        reportId: UUID_2,
        reason: "Spam",
        reportedAt: "2026-12-19T02:20:00Z",
        reporter: { accountId: UUID_1, displayName: "Linh" },
      }),
    ).toThrow();
  });
});
