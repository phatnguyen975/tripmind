import { expect, test } from "@playwright/test";
import {
  checkDbAccount,
  getJourneyEnv,
  seedMember,
  uniqueEmail,
  uniquePassword,
} from "../support/journeyHarness.js";

test.describe("Private interests and direct API denial journeys (FEAT-001-T12.7)", () => {
  test("T12.7-AC1..AC3: saves and clears own interests, denies unauthorized actors, and preserves tags on invalid update", async ({
    page,
    request,
  }) => {
    const { apiUrl } = getJourneyEnv();
    const linhEmail = uniqueEmail("linh-interests");
    const linhPassword = uniquePassword();
    const linhSeed = await seedMember({
      email: linhEmail,
      displayName: "Linh Interests",
      password: linhPassword,
    });

    const otherEmail = uniqueEmail("other-interests");
    const otherPassword = uniquePassword();
    await seedMember({
      email: otherEmail,
      displayName: "Other Member",
      password: otherPassword,
    });

    const adminEmail = uniqueEmail("admin-interests");
    const adminPassword = uniquePassword();
    await seedMember({
      email: adminEmail,
      displayName: "Admin Actor",
      password: adminPassword,
      role: "admin",
    });

    // T12.7-AC1 (part 1): Linh signs in and saves "architecture"
    await page.goto("/signin");
    await page.locator("#signin-email").fill(linhEmail);
    await page.locator("#signin-password").fill(linhPassword);
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
    await expect(page).toHaveURL(/\/account$/);

    await page.locator("#tab-interests").click();
    await page.locator("#interest-tag").fill("architecture");
    await page.getByRole("button", { name: /^Add$|^Thêm$/i }).click();
    await page
      .getByRole("button", { name: /Save changes|Lưu thay đổi|Save|Lưu/i })
      .click();
    await expect(page.getByText(/Saved|Đã lưu/i)).toBeVisible();

    // Reload and verify "architecture" persists in browser and DB
    await page.reload();
    await page.locator("#tab-interests").click();
    await expect(page.getByText("architecture")).toBeVisible();
    let linhDb = await checkDbAccount(linhEmail);
    expect(linhDb.interestTags).toEqual(["architecture"]);

    // T12.7-AC2: Direct API denial checks while "architecture" is stored
    // 1. Unauthenticated caller
    const unauthRes = await request.get(`${apiUrl}/accounts/me/interests`);
    expect(unauthRes.status()).toBe(401);
    expect(unauthRes.headers()["content-type"]).toContain(
      "application/problem+json",
    );

    // 2. Another active member reads their own (empty) interests, never Linh's
    const otherSignIn = await request.post(`${apiUrl}/accounts/session`, {
      headers: {
        Origin: "http://127.0.0.1:4173",
        "X-Journey-Client-IP": "127.0.2.1",
      },
      data: { email: otherEmail, password: otherPassword },
    });
    expect(otherSignIn.status()).toBe(200);
    const { accessToken: otherToken } = (await otherSignIn.json()) as {
      accessToken: string;
    };
    const otherRead = await request.get(`${apiUrl}/accounts/me/interests`, {
      headers: { Authorization: `Bearer ${otherToken}` },
    });
    expect(otherRead.status()).toBe(200);
    expect(await otherRead.json()).toEqual({ interestTags: [] });

    // 3. Another member claiming Linh as the actor
    const spoofedUpdate = await request.put(`${apiUrl}/accounts/me/interests`, {
      headers: { Authorization: `Bearer ${otherToken}` },
      data: { accountId: linhSeed.accountId, interestTags: ["hijacked"] },
    });
    expect(spoofedUpdate.status()).toBe(422);
    expect(spoofedUpdate.headers()["content-type"]).toContain(
      "application/problem+json",
    );

    // 4. Active administrator
    const adminSignIn = await request.post(`${apiUrl}/accounts/session`, {
      headers: {
        Origin: "http://127.0.0.1:4173",
        "X-Journey-Client-IP": "127.0.2.2",
      },
      data: { email: adminEmail, password: adminPassword },
    });
    expect(adminSignIn.status()).toBe(200);
    const { accessToken: adminToken } = (await adminSignIn.json()) as {
      accessToken: string;
    };
    const adminRead = await request.get(`${apiUrl}/accounts/me/interests`, {
      headers: { Authorization: `Bearer ${adminToken}` },
    });
    expect(adminRead.status()).toBe(403);
    expect(adminRead.headers()["content-type"]).toContain(
      "application/problem+json",
    );

    // 5. Ineligible session token
    const badSessionRes = await request.get(`${apiUrl}/accounts/me/interests`, {
      headers: { Authorization: "Bearer invalid.access.token" },
    });
    expect(badSessionRes.status()).toBe(401);
    expect(badSessionRes.headers()["content-type"]).toContain(
      "application/problem+json",
    );

    // T12.7-AC3: Invalid interest value returns RFC 9457 and preserves "architecture"
    const linhCookies = await page.context().cookies();
    const linhRefresh = linhCookies.find((c) => c.name === "tripmind_refresh");
    expect(linhRefresh).toBeTruthy();
    const linhRenew = await request.post(`${apiUrl}/accounts/session/renewal`, {
      headers: {
        Origin: "http://127.0.0.1:4173",
        Cookie: `tripmind_refresh=${linhRefresh!.value}`,
      },
    });
    expect(linhRenew.status()).toBe(200);
    const { accessToken: linhToken } = (await linhRenew.json()) as {
      accessToken: string;
    };
    const invalidUpdate = await request.put(`${apiUrl}/accounts/me/interests`, {
      headers: { Authorization: `Bearer ${linhToken}` },
      data: { interestTags: [123] },
    });
    expect(invalidUpdate.status()).toBe(422);
    expect(invalidUpdate.headers()["content-type"]).toContain(
      "application/problem+json",
    );

    linhDb = await checkDbAccount(linhEmail);
    expect(linhDb.interestTags).toEqual(["architecture"]);

    // T12.7-AC1 (part 2): Clear interests in browser and verify empty list
    await page.getByRole("button", { name: /architecture/i }).click();
    await page
      .getByRole("button", { name: /Save changes|Lưu thay đổi|Save|Lưu/i })
      .click();
    await expect(page.getByText(/Saved|Đã lưu/i)).toBeVisible();

    await expect(page.getByText("architecture")).toHaveCount(0);
    const afterClearRes = await request.get(`${apiUrl}/accounts/me/interests`, {
      headers: { Authorization: `Bearer ${linhToken}` },
    });
    expect(afterClearRes.status()).toBe(200);
    expect(await afterClearRes.json()).toEqual({ interestTags: [] });
    linhDb = await checkDbAccount(linhEmail);
    expect(linhDb.interestTags).toEqual([]);
  });
});
