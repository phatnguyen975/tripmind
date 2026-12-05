import { expect, test } from "@playwright/test";
import {
  getJourneyEnv,
  seedMember,
  uniqueEmail,
  uniquePassword,
  waitForLatestEmail,
} from "../support/journeyHarness.js";

test.describe("Password recovery and session revocation journeys (FEAT-001-T12.6)", () => {
  test("T12.6-AC1..AC4: recovers password, revokes prior credentials, signs in with new password, and rejects link replay", async ({
    page,
    request,
  }) => {
    const { apiUrl } = getJourneyEnv();
    const email = uniqueEmail("recovery");
    const oldPassword = uniquePassword();
    const newPassword = uniquePassword();
    const thirdPassword = uniquePassword();

    await seedMember({
      email,
      displayName: "Recovery Member",
      password: oldPassword,
    });

    // Sign in and capture existing access + refresh credentials
    await page.goto("/signin");
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(oldPassword);
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
    await expect(page).toHaveURL(/\/account$/);

    const cookiesBefore = await page.context().cookies();
    const oldRefresh = cookiesBefore.find((c) => c.name === "tripmind_refresh");
    expect(oldRefresh).toBeTruthy();

    // Obtain a separate API session to capture an old access token for AC2
    const oldApiSignIn = await request.post(`${apiUrl}/accounts/session`, {
      headers: {
        Origin: "http://127.0.0.1:4173",
        "X-Journey-Client-IP": "127.0.3.1",
      },
      data: { email, password: oldPassword },
    });
    expect(oldApiSignIn.status()).toBe(200);
    const oldSessionBody = (await oldApiSignIn.json()) as {
      accessToken: string;
    };

    // T12.6-AC1: request recovery and open emailed link
    await page.goto("/forgot-password");
    await page.locator("#recovery-email").fill(email);
    await page
      .getByRole("button", {
        name: /Send reset link|Gửi liên kết|Continue|Tiếp tục/i,
      })
      .click();
    await expect(page).toHaveURL(/\/forgot-password\/sent$/);

    const captured = await waitForLatestEmail(email, "recoveryLink");
    expect(captured.recoveryLink).toContain("/reset-password?token=");
    const resetUrl = new URL(captured.recoveryLink!);
    const resetToken = resetUrl.searchParams.get("token");
    expect(resetToken).toBeTruthy();

    await page.goto(captured.recoveryLink!);
    await page.locator("#reset-new-password").fill(newPassword);
    await page.locator('button[type="submit"]').click();

    // Browser requires fresh sign-in
    await expect(page).toHaveURL(/\/signin$/);

    // T12.6-AC2: previous password, access token, and refresh cookie are all rejected
    const oldPassRes = await request.post(`${apiUrl}/accounts/session`, {
      headers: { Origin: "http://127.0.0.1:4173" },
      data: { email, password: oldPassword },
    });
    expect(oldPassRes.status()).toBe(401);

    const oldAccessRes = await request.get(`${apiUrl}/accounts/me/interests`, {
      headers: { Authorization: `Bearer ${oldSessionBody.accessToken}` },
    });
    expect(oldAccessRes.status()).toBe(401);

    const oldRefreshRes = await request.post(
      `${apiUrl}/accounts/session/renewal`,
      {
        headers: {
          Origin: "http://127.0.0.1:4173",
          Cookie: `tripmind_refresh=${oldRefresh!.value}`,
        },
      },
    );
    expect(oldRefreshRes.status()).toBe(401);

    // T12.6-AC3: replacement password signs in through the browser
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(newPassword);
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
    await expect(page).toHaveURL(/\/account$/);

    // T12.6-AC4: reusing consumed recovery link is rejected and replacement password still works
    const replayRes = await request.post(
      `${apiUrl}/accounts/password-recovery/completion`,
      {
        data: { resetToken, newPassword: thirdPassword },
      },
    );
    expect(replayRes.status()).toBe(422);

    const stillWorksRes = await request.post(`${apiUrl}/accounts/session`, {
      headers: { Origin: "http://127.0.0.1:4173" },
      data: { email, password: newPassword },
    });
    expect(stillWorksRes.status()).toBe(200);
  });
});
