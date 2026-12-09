import { describe, expect, it } from "vitest";
import { ApiError } from "@/shared/api";
import {
  buildBusinessInvitationsQuery,
  businessInvitationListResponseSchema,
  businessInvitationSummarySchema,
  describeBusinessInvitationProblem,
  validateProvisionBusinessInput,
} from "./businessInvitationsSchema";
import { businessInvitationMessages } from "../locales/businessInvitationsMessages";

describe("businessInvitationsSchema", () => {
  it("parses a valid list response with sent and failed items", () => {
    const payload = {
      items: [
        {
          accountId: "7f3c8e91-4b2a-4d1c-9e52-8a6b3d4c5e10",
          displayName: "Saigon Craft Coffee",
          email: "hello@saigoncraft.example",
          accountStatus: "pending_activation",
          createdAt: "2026-12-08T09:00:00Z",
          activatedAt: null,
          reissueAvailableAt: "2026-12-08T09:01:00Z",
          latestInvitation: {
            id: "2a9b4c6d-1e3f-4a5b-8c7d-9e0f1a2b3c4d",
            status: "open",
            issuedAt: "2026-12-08T09:00:00Z",
            expiresAt: "2026-12-11T09:00:00Z",
            consumedAt: null,
            revokedAt: null,
            deliveryState: "sent",
            deliveryErrorCode: null,
            issuedByAdminId: "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f",
          },
        },
        {
          accountId: "9a1b2c3d-4e5f-4a6b-8c9d-0e1f2a3b4c5d",
          displayName: "District 1 Tea",
          email: "tea@d1.example",
          accountStatus: "pending_activation",
          createdAt: "2026-12-08T08:30:00Z",
          activatedAt: null,
          reissueAvailableAt: "2026-12-08T08:31:00Z",
          latestInvitation: {
            id: "3b0c5d7e-2f4a-4b6c-9d8e-0f1a2b3c4d5e",
            status: "open",
            issuedAt: "2026-12-08T08:30:00Z",
            expiresAt: "2026-12-11T08:30:00Z",
            consumedAt: null,
            revokedAt: null,
            deliveryState: "failed",
            deliveryErrorCode: "provider_unavailable",
            issuedByAdminId: "1c2d3e4f-5a6b-4c7d-8e9f-0a1b2c3d4e5f",
          },
        },
      ],
      nextCursor: "cursor-123",
    };

    const parsed = businessInvitationListResponseSchema.parse(payload);
    expect(parsed.items).toHaveLength(2);
    expect(parsed.nextCursor).toBe("cursor-123");
    expect(
      businessInvitationSummarySchema.parse(parsed.items[1]).latestInvitation
        .deliveryErrorCode,
    ).toBe("provider_unavailable");
  });

  it("builds query string omitting empty filters", () => {
    expect(
      buildBusinessInvitationsQuery({
        accountStatus: "all",
        invitationStatus: "open",
        deliveryState: "all",
        limit: 20,
        cursor: "abc",
      }),
    ).toBe("?invitationStatus=open&limit=20&cursor=abc");

    expect(
      buildBusinessInvitationsQuery({
        accountStatus: "all",
        invitationStatus: "all",
        deliveryState: "all",
      }),
    ).toBe("");
  });

  it("validates provisioning displayName and email", () => {
    expect(
      validateProvisionBusinessInput({
        displayName: "   ",
        email: "not-an-email",
      }),
    ).toEqual({
      displayName: "required",
      email: "invalid",
    });

    expect(
      validateProvisionBusinessInput({
        displayName: "a".repeat(121),
        email: `${"a".repeat(245)}@example.com`,
      }),
    ).toEqual({
      displayName: "tooLong",
      email: "tooLong",
    });

    expect(
      validateProvisionBusinessInput({
        displayName: "  Saigon Craft Coffee  ",
        email: "hello@saigoncraft.example",
      }),
    ).toEqual({});
  });

  it("maps RFC 9457 problems to typed UI problem states", () => {
    expect(
      describeBusinessInvitationProblem(
        new ApiError({
          type: "urn:tripmind:problem:invalid-business-invitation-query",
          title: "Invalid query",
          status: 400,
          detail: "Bad cursor",
        }),
      ),
    ).toEqual({ kind: "invalidQuery" });

    expect(
      describeBusinessInvitationProblem(
        new ApiError({
          type: "urn:tripmind:problem:email-already-in-use",
          title: "Conflict",
          status: 409,
          detail: "Email in use",
        }),
      ),
    ).toEqual({ kind: "emailInUse" });

    expect(
      describeBusinessInvitationProblem(
        new ApiError({
          type: "urn:tripmind:problem:reissue-rate-limited",
          title: "Rate limited",
          status: 429,
          detail: "Wait",
          retryAvailableAt: "2026-12-08T09:01:00Z",
        }),
      ),
    ).toEqual({
      kind: "rateLimited",
      retryAvailableAt: "2026-12-08T09:01:00Z",
    });

    expect(
      describeBusinessInvitationProblem(
        new ApiError({
          type: "urn:tripmind:problem:invalid-input",
          title: "Invalid",
          status: 422,
          detail: "Check fields",
          errors: [
            {
              pointer: "/email",
              code: "invalid",
              message: "Invalid email",
            },
          ],
        }),
      ),
    ).toEqual({
      kind: "invalidInput",
      fieldErrors: { email: "invalid" },
    });
  });

  it("provides both vi and en localized messages", () => {
    expect(businessInvitationMessages.vi.navLabel).toBeTruthy();
    expect(businessInvitationMessages.en.navLabel).toBeTruthy();
    expect(
      businessInvitationMessages.vi.deliveryErrors.provider_unavailable,
    ).toBeTruthy();
    expect(
      businessInvitationMessages.en.deliveryErrors.provider_unavailable,
    ).toBeTruthy();
  });
});
