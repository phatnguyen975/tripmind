import { describe, expect, it } from "vitest";
import { ApiError } from "@/shared/api";
import {
  BUSINESS_AVATAR_MAX_BYTES,
  businessInvitationPreviewSchema,
  classifyBusinessActivationProblem,
  readBusinessInvitationToken,
  stripBusinessInvitationTokenFromUrl,
  validateBusinessAvatarFile,
} from "./businessActivationSchema";

describe("businessActivationSchema", () => {
  it("parses a valid preview response", () => {
    const parsed = businessInvitationPreviewSchema.parse({
      displayName: "Saigon Craft Coffee",
      email: "hello@saigoncraft.example",
      expiresAt: "2026-12-11T09:00:00Z",
    });

    expect(parsed.displayName).toBe("Saigon Craft Coffee");
    expect(parsed.email).toBe("hello@saigoncraft.example");
    expect(parsed.expiresAt).toBe("2026-12-11T09:00:00Z");
  });

  it("extracts token from search and strips only token from URL", () => {
    expect(readBusinessInvitationToken("?token=abc-123&lang=en")).toBe(
      "abc-123",
    );
    expect(readBusinessInvitationToken("?token=%20%20")).toBeNull();
    expect(readBusinessInvitationToken("")).toBeNull();

    expect(
      stripBusinessInvitationTokenFromUrl(
        "/business-invitations/activate",
        "?token=abc-123&lang=en",
        "#section",
      ),
    ).toBe("/business-invitations/activate?lang=en#section");

    expect(
      stripBusinessInvitationTokenFromUrl(
        "/business-invitations/activate",
        "?token=abc-123",
        "",
      ),
    ).toBe("/business-invitations/activate");
  });

  it("validates optional avatar MIME type and 2 MiB size limit", () => {
    const validPng = new File(["png"], "avatar.png", { type: "image/png" });
    expect(validateBusinessAvatarFile(validPng)).toBeNull();

    const invalidType = new File(["gif"], "avatar.gif", { type: "image/gif" });
    expect(validateBusinessAvatarFile(invalidType)).toBe("invalid-type");

    const oversized = new File(
      [new Uint8Array(BUSINESS_AVATAR_MAX_BYTES + 1)],
      "big.jpg",
      { type: "image/jpeg" },
    );
    expect(validateBusinessAvatarFile(oversized)).toBe("too-large");
  });

  it("classifies recoverable and terminal activation problems", () => {
    expect(
      classifyBusinessActivationProblem(
        new ApiError({
          type: "urn:tripmind:problem:business-invitation-expired",
          title: "Expired",
          status: 422,
          detail: "Expired link",
        }),
      ),
    ).toBe("expired");

    expect(
      classifyBusinessActivationProblem(
        new ApiError({
          type: "urn:tripmind:problem:business-invitation-unusable",
          title: "Unusable",
          status: 422,
          detail: "Unusable link",
        }),
      ),
    ).toBe("unusable");

    expect(
      classifyBusinessActivationProblem(
        new ApiError({
          type: "urn:tripmind:problem:payload-too-large",
          title: "Too large",
          status: 413,
          detail: "Avatar too large",
        }),
      ),
    ).toBe("avatar-too-large");

    expect(
      classifyBusinessActivationProblem(
        new ApiError({
          type: "urn:tripmind:problem:avatar-upload-unavailable",
          title: "Upload unavailable",
          status: 503,
          detail: "Storage unavailable",
        }),
      ),
    ).toBe("avatar-unavailable");

    expect(
      classifyBusinessActivationProblem(
        new ApiError({
          type: "urn:tripmind:problem:invalid-input",
          title: "Invalid",
          status: 422,
          detail: "Invalid input",
        }),
      ),
    ).toBe("invalid-input");
  });
});
