import { expect, test } from "@playwright/test";
import {
  getAdminAccountState,
  seedManagedAccount,
  uniqueEmail,
  uniquePassword,
} from "../support/journeyHarness.js";

test.describe("Account Administration harness readiness", () => {
  test("seeds managed accounts and reads persisted admin state", async () => {
    const memberEmail = uniqueEmail("harness-member");
    const businessEmail = uniqueEmail("harness-biz");
    const password = uniquePassword();

    await seedManagedAccount({
      email: memberEmail,
      displayName: "Harness Member",
      role: "member",
      status: "active",
      password,
      googleSub: `google-${Date.now()}`,
      interestTags: ["coffee", "museums"],
      personalCapVnd: 1_500_000,
    });

    await seedManagedAccount({
      email: businessEmail,
      displayName: "Harness Business",
      role: "business",
      status: "pending_activation",
      openBusinessInvitation: true,
    });

    const memberState = await getAdminAccountState(memberEmail);
    expect(memberState.exists).toBe(true);
    expect(memberState.role).toBe("member");
    expect(memberState.status).toBe("active");
    expect(memberState.googleLinked).toBe(true);
    expect(memberState.interestTags).toEqual(["coffee", "museums"]);
    expect(memberState.personalCapVnd).toBe(1_500_000);

    const bizState = await getAdminAccountState(businessEmail);
    expect(bizState.exists).toBe(true);
    expect(bizState.role).toBe("business");
    expect(bizState.status).toBe("pending_activation");
    expect(bizState.openInvitationCount).toBe(1);
  });
});
