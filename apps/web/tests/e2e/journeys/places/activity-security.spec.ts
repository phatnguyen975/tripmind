import { expect, test } from "@playwright/test";
import {
  activateRetiredFixture,
  getJourneyEnv,
  installOsmTileStub,
  readBackendLogs,
  restoreHcmR1,
  seedMember,
  uniqueEmail,
  uniquePassword,
} from "../support/journeyHarness.js";

test.describe("Place Activity — Retired Places, Denials and Confidentiality (FEAT-005-T07.4)", () => {
  test.afterEach(async () => {
    await restoreHcmR1();
  });

  test("T07.4-AC1–AC3: retired place handling, direct API denials, no-store, and log confidentiality", async ({
    page,
    request,
  }) => {
    await installOsmTileStub(page);
    const { apiUrl } = getJourneyEnv();

    const memberEmail = uniqueEmail("activity-sec-mem");
    const memberPassword = uniquePassword();
    await seedMember({
      email: memberEmail,
      displayName: "Sec Member",
      password: memberPassword,
      role: "member",
    });

    const bizEmail = uniqueEmail("activity-sec-biz");
    const bizPassword = uniquePassword();
    await seedMember({
      email: bizEmail,
      displayName: "Sec Business",
      password: bizPassword,
      role: "business",
    });

    const adminEmail = uniqueEmail("activity-sec-adm");
    const adminPassword = uniquePassword();
    await seedMember({
      email: adminEmail,
      displayName: "Sec Admin",
      password: adminPassword,
      role: "admin",
    });

    // Sign in via API to obtain tokens for direct API denial checks.
    const signIn = async (email: string, password: string) => {
      const res = await request.post(`${apiUrl}/accounts/session`, {
        headers: { Origin: "http://127.0.0.1:4173" },
        data: { email, password },
      });
      expect(res.status()).toBe(200);
      return ((await res.json()) as { accessToken: string }).accessToken;
    };

    const memberToken = await signIn(memberEmail, memberPassword);
    const bizToken = await signIn(bizEmail, bizPassword);
    const adminToken = await signIn(adminEmail, adminPassword);

    // 1. Direct API denials + Cache-Control: no-store
    const signedOutRes = await request.get(`${apiUrl}/saved-places`);
    expect(signedOutRes.status()).toBe(401);
    expect(signedOutRes.headers()["cache-control"]).toContain("no-store");

    const bizRes = await request.put(`${apiUrl}/saved-places/p001`, {
      headers: { Authorization: `Bearer ${bizToken}` },
    });
    expect(bizRes.status()).toBe(403);
    expect(bizRes.headers()["cache-control"]).toContain("no-store");

    const adminRes = await request.post(`${apiUrl}/places/p001/check-ins`, {
      headers: { Authorization: `Bearer ${adminToken}` },
    });
    expect(adminRes.status()).toBe(403);
    expect(adminRes.headers()["cache-control"]).toContain("no-store");

    const crossMemberRes = await request.get(
      `${apiUrl}/saved-places?accountId=00000000-0000-0000-0000-000000000001`,
      { headers: { Authorization: `Bearer ${memberToken}` } },
    );
    expect(crossMemberRes.status()).toBe(400);

    // 2. Save and check in at p001, then retire p001 via fixture release.
    const saveRes = await request.put(`${apiUrl}/saved-places/p001`, {
      headers: { Authorization: `Bearer ${memberToken}` },
    });
    expect(saveRes.status()).toBe(201);
    expect(saveRes.headers()["cache-control"]).toContain("no-store");

    const checkInRes = await request.post(`${apiUrl}/places/p001/check-ins`, {
      headers: { Authorization: `Bearer ${memberToken}` },
    });
    expect(checkInRes.status()).toBe(201);

    await activateRetiredFixture("p001");

    // Verify retired place via API (available: false, 404 on new write, 204 on remove)
    const retiredListRes = await request.get(`${apiUrl}/saved-places`, {
      headers: { Authorization: `Bearer ${memberToken}` },
    });
    expect(retiredListRes.status()).toBe(200);
    const retiredList = (await retiredListRes.json()) as {
      items: Array<{ available: boolean }>;
    };
    expect(retiredList.items.length).toBeGreaterThan(0);
    expect(retiredList.items[0].available).toBe(false);

    const retiredWriteRes = await request.put(
      `${apiUrl}/places/p001/my-rating`,
      {
        headers: { Authorization: `Bearer ${memberToken}` },
        data: { stars: 4 },
      },
    );
    expect(retiredWriteRes.status()).toBe(404);

    const retiredRemoveRes = await request.delete(
      `${apiUrl}/saved-places/p001`,
      {
        headers: { Authorization: `Bearer ${memberToken}` },
      },
    );
    expect(retiredRemoveRes.status()).toBe(204);

    // 3. Backend logs do not contain member email/name joined with activity.
    const logs = await readBackendLogs();
    expect(logs).not.toContain(memberEmail);
    expect(logs).not.toContain("Sec Member");
  });
});
