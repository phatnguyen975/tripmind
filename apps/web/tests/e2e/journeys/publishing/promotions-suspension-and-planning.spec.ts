import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import { momentsApi } from "../support/moments.js";
import { createPromotionOverHttp } from "../support/promotions.js";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
} from "../support/travelGroups.js";

test.describe("Promotional suspension lifecycle and CON-03 planning exclusion (FEAT-016-T06.2)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("suspending business hides published promotions, blocks approval, and restores on reactivation", async () => {
    const run = randomUUID().slice(0, 8);
    const business = await seedAccount(`Pho Corner ${run}`, "business");
    const admin = await seedAccount(`Binh Admin ${run}`, "admin");
    const businessToken = await apiAccessToken(business);
    const adminToken = await apiAccessToken(admin);

    const publishedPromo = await createPromotionOverHttp(
      businessToken,
      `Published promo ${run}`,
      { withImage: true },
    );
    const pendingPromo = await createPromotionOverHttp(
      businessToken,
      `Pending promo ${run}`,
    );

    const approveRes = await momentsApi(
      adminToken,
      "POST",
      `/admin/promotions/${publishedPromo.postId}/approval`,
      { body: { revision: 1 } },
    );
    expect(approveRes.status).toBe(200);

    // Suspend the business account via FEAT-010 admin endpoint
    const suspendRes = await momentsApi(
      adminToken,
      "POST",
      `/admin/accounts/${business.accountId}/suspension`,
      { body: { reason: "Policy review" } },
    );
    expect(suspendRes.status).toBe(200);

    // Published promotion is hidden from public reads
    const hiddenRead = await momentsApi(
      null,
      "GET",
      `/posts/${publishedPromo.postId}`,
    );
    expect(hiddenRead.status).toBe(404);

    // Admin cannot approve pending promotion of suspended owner (409)
    const blockedApprove = await momentsApi<{ type?: string }>(
      adminToken,
      "POST",
      `/admin/promotions/${pendingPromo.postId}/approval`,
      { body: { revision: 1 } },
    );
    expect(blockedApprove.status).toBe(409);
    expect(blockedApprove.body?.type).toContain("promotion-owner-suspended");

    // Admin can still reject pending promotion of suspended owner
    const rejectRes = await momentsApi(
      adminToken,
      "POST",
      `/admin/promotions/${pendingPromo.postId}/rejection`,
      { body: { revision: 1, reason: "Account suspended" } },
    );
    expect(rejectRes.status).toBe(200);

    // Reactivate business account -> published promotion reappears
    const reactivateRes = await momentsApi(
      adminToken,
      "POST",
      `/admin/accounts/${business.accountId}/reactivation`,
      { body: {} },
    );
    expect(reactivateRes.status).toBe(200);

    const restoredRead = await momentsApi(
      null,
      "GET",
      `/posts/${publishedPromo.postId}`,
    );
    expect(restoredRead.status).toBe(200);
  });

  test("approved promotions never appear in itinerary planning endpoints (CON-03)", async () => {
    const run = randomUUID().slice(0, 8);
    const business = await seedAccount(`Saigon Bites ${run}`, "business");
    const admin = await seedAccount(`An Admin ${run}`, "admin");
    const member = await seedAccount(`Minh Member ${run}`, "member");

    const businessToken = await apiAccessToken(business);
    const adminToken = await apiAccessToken(admin);
    const memberToken = await apiAccessToken(member);

    const uniqueMarker = `CON03_PROMO_MARKER_${run}`;
    const promo = await createPromotionOverHttp(businessToken, uniqueMarker);
    const approveRes = await momentsApi(
      adminToken,
      "POST",
      `/admin/promotions/${promo.postId}/approval`,
      { body: { revision: 1 } },
    );
    expect(approveRes.status).toBe(200);

    // Check planning-related endpoints for the member: promotions must never appear
    const plansRes = await momentsApi(memberToken, "GET", "/planning-sessions");
    expect(plansRes.status).toBe(200);
    expect(JSON.stringify(plansRes.body)).not.toContain(uniqueMarker);
    expect(JSON.stringify(plansRes.body)).not.toContain(promo.postId);
  });
});
