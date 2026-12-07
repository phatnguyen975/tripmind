import { expect, test } from "@playwright/test";
import {
  activateRetiredFixture,
  getPlaceActivityState,
  restoreHcmR1,
  seedMember,
  uniqueEmail,
  uniquePassword,
} from "../support/journeyHarness.js";

test.describe("Place Activity — Journey Harness Readiness (FEAT-005-T07.1)", () => {
  test.afterEach(async () => {
    await restoreHcmR1();
  });

  test("T07.1-AC1: reads persisted activity state and activates retired-place fixture", async () => {
    const member = await seedMember({
      email: uniqueEmail("activity-harness"),
      displayName: "Activity Harness",
      password: uniquePassword(),
    });

    const state = await getPlaceActivityState(member.accountId, "p001");
    expect(state.saved).toBe(false);
    expect(state.visitCount).toBe(0);
    expect(state.checkedInToday).toBe(false);
    expect(state.rating).toBeNull();

    await activateRetiredFixture("p001");
  });
});
