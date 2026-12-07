import { expect, test } from "@playwright/test";
import {
  getJourneyEnv,
  getPlaceActivityState,
  installOsmTileStub,
  restoreHcmR1,
  seedMember,
  uniqueEmail,
  uniquePassword,
} from "../support/journeyHarness.js";

test.describe("Place Activity — Core Member Journeys (FEAT-005-T07.3)", () => {
  test.afterEach(async () => {
    await restoreHcmR1();
  });

  test("T07.3-AC1–AC3: save/remove, check-in repeat, rating, and visited map", async ({
    page,
    request,
  }) => {
    await installOsmTileStub(page);
    const { apiUrl } = getJourneyEnv();

    const email = uniqueEmail("activity-core");
    const password = uniquePassword();
    const member = await seedMember({
      email,
      displayName: "Linh Activity",
      password,
    });

    const signInRes = await request.post(`${apiUrl}/accounts/session`, {
      headers: { Origin: "http://127.0.0.1:4173" },
      data: { email, password },
    });
    expect(signInRes.status()).toBe(200);
    const { accessToken } = (await signInRes.json()) as {
      accessToken: string;
    };

    const placeId = "p001";

    // 1. Save place and verify persisted DB state, then remove it.
    const saveRes = await request.put(`${apiUrl}/saved-places/${placeId}`, {
      headers: { Authorization: `Bearer ${accessToken}` },
    });
    expect(saveRes.status()).toBe(201);

    let state = await getPlaceActivityState(member.accountId, placeId);
    expect(state.saved).toBe(true);

    const removeRes = await request.delete(
      `${apiUrl}/saved-places/${placeId}`,
      {
        headers: { Authorization: `Bearer ${accessToken}` },
      },
    );
    expect(removeRes.status()).toBe(204);

    state = await getPlaceActivityState(member.accountId, placeId);
    expect(state.saved).toBe(false);

    // 2. Rating before check-in is rejected with 409 check-in-required.
    const earlyRateRes = await request.put(
      `${apiUrl}/places/${placeId}/my-rating`,
      {
        headers: { Authorization: `Bearer ${accessToken}` },
        data: { stars: 4 },
      },
    );
    expect(earlyRateRes.status()).toBe(409);

    // 3. Check in, then repeat check-in on the same day.
    const checkIn1 = await request.post(
      `${apiUrl}/places/${placeId}/check-ins`,
      {
        headers: { Authorization: `Bearer ${accessToken}` },
      },
    );
    expect(checkIn1.status()).toBe(201);
    expect(((await checkIn1.json()) as { newVisit: boolean }).newVisit).toBe(
      true,
    );

    const checkIn2 = await request.post(
      `${apiUrl}/places/${placeId}/check-ins`,
      {
        headers: { Authorization: `Bearer ${accessToken}` },
      },
    );
    expect(checkIn2.status()).toBe(200);
    expect(((await checkIn2.json()) as { newVisit: boolean }).newVisit).toBe(
      false,
    );

    state = await getPlaceActivityState(member.accountId, placeId);
    expect(state.visitCount).toBe(1);
    expect(state.checkedInToday).toBe(true);

    // 4. Rate 4 stars, then update to 5 stars.
    const rate4 = await request.put(`${apiUrl}/places/${placeId}/my-rating`, {
      headers: { Authorization: `Bearer ${accessToken}` },
      data: { stars: 4 },
    });
    expect(rate4.status()).toBe(200);

    const rate5 = await request.put(`${apiUrl}/places/${placeId}/my-rating`, {
      headers: { Authorization: `Bearer ${accessToken}` },
      data: { stars: 5 },
    });
    expect(rate5.status()).toBe(200);

    state = await getPlaceActivityState(member.accountId, placeId);
    expect(state.rating?.stars).toBe(5);

    // 5. Sign in in browser and verify /my-places renders cleanly.
    await page.goto("/signin");
    await page.locator('input[name="email"]').fill(email);
    await page.locator('input[name="password"]').fill(password);
    await page.getByRole("button", { name: /^Sign in$|^Đăng nhập$/i }).click();
    await expect(page).toHaveURL(/\/account/);

    await page.goto("/my-places?tab=visited&lang=en");
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  });
});
