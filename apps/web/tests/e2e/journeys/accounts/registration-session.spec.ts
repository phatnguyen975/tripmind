import { expect, test } from "@playwright/test";
import {
  backdateLatestChallenge,
  checkDbAccount,
  getJourneyEnv,
  seedBackdatedFailures,
  seedMember,
  uniqueEmail,
  uniquePassword,
  waitForLatestEmail,
} from "../support/journeyHarness.js";

test.describe("Registration, activation, and session journeys (FEAT-001-T12.4)", () => {
  test("T12.4-AC1: registers by email without a session, activates with delivered code, and signs in as Member", async ({
    page,
    request,
  }) => {
    const { apiUrl } = getJourneyEnv();
    const email = uniqueEmail("reg-ac1");
    const password = uniquePassword();

    await page.goto("/register");
    await page.locator("#register-display-name").fill("Linh Journey");
    await page.locator("#register-email").fill(email);
    await page.locator("#register-password").fill(password);
    await page
      .getByRole("button", { name: /Create account|Tạo tài khoản/i })
      .click();

    await expect(page).toHaveURL(/\/register\/verify$/);

    // No session yet before activation
    const cookiesBefore = await page.context().cookies();
    expect(cookiesBefore.some((c) => c.name === "tripmind_refresh")).toBe(
      false,
    );
    const unauthRes = await request.get(`${apiUrl}/accounts/me/interests`);
    expect(unauthRes.status()).toBe(401);

    const captured = await waitForLatestEmail(email, "code");
    expect(captured.code).toMatch(/^[0-9]{6}$/);

    await page.locator("#verify-code").fill(captured.code!);
    await page.getByRole("button", { name: /Verify|Xác thực/i }).click();

    await expect(page).toHaveURL(/\/account$/);

    const dbState = await checkDbAccount(email);
    expect(dbState.exists).toBe(true);
    expect(dbState.status).toBe("active");
    expect(dbState.role).toBe("member");
  });

  test("T12.4-AC2: resend replaces the previous code and the previous code is rejected", async ({
    page,
    request,
  }) => {
    const { apiUrl } = getJourneyEnv();
    const email = uniqueEmail("reg-ac2");
    const password = uniquePassword();

    await page.goto("/register");
    await page.locator("#register-display-name").fill("Resend Member");
    await page.locator("#register-email").fill(email);
    await page.locator("#register-password").fill(password);
    await page
      .getByRole("button", { name: /Create account|Tạo tài khoản/i })
      .click();

    await expect(page).toHaveURL(/\/register\/verify$/);
    const firstEmail = await waitForLatestEmail(email, "code");
    const firstCode = firstEmail.code!;

    // Backdate challenge so resend cooldown is satisfied, and read registrationRef
    await backdateLatestChallenge(email, 90);
    const stored = await page.evaluate(() =>
      sessionStorage.getItem("tripmind-pending-registration"),
    );
    expect(stored).toBeTruthy();
    const parsed = JSON.parse(stored!) as { registrationRef: string };

    const resendRes = await request.post(
      `${apiUrl}/accounts/registrations/resend`,
      {
        data: { registrationRef: parsed.registrationRef },
      },
    );
    expect(resendRes.status()).toBe(202);
    const resendBody = (await resendRes.json()) as { registrationRef: string };

    const secondEmail = await waitForLatestEmail(email, "code");
    const secondCode = secondEmail.code!;
    expect(secondCode).toMatch(/^[0-9]{6}$/);

    // Previous code must be rejected without issuing a session
    const oldVerifyRes = await request.post(
      `${apiUrl}/accounts/registrations/verification`,
      {
        headers: { Origin: "http://127.0.0.1:4173" },
        data: {
          method: "password",
          registrationRef: resendBody.registrationRef,
          code: firstCode,
          password,
        },
      },
    );
    expect(oldVerifyRes.status()).toBe(422);

    // Replacement code activates and signs in
    await page.locator("#verify-code").fill(secondCode);
    await page.getByRole("button", { name: /Verify|Xác thực/i }).click();
    await expect(page).toHaveURL(/\/account$/);
  });

  test("T12.4-AC3: activates after five failed attempts older than 30 minutes (AC-040)", async ({
    page,
  }) => {
    const email = uniqueEmail("reg-ac3");
    const password = uniquePassword();

    await page.goto("/register");
    await page.locator("#register-display-name").fill("Window Cleared");
    await page.locator("#register-email").fill(email);
    await page.locator("#register-password").fill(password);
    await page
      .getByRole("button", { name: /Create account|Tạo tài khoản/i })
      .click();

    await expect(page).toHaveURL(/\/register\/verify$/);
    const captured = await waitForLatestEmail(email, "code");

    // Seed 5 failed attempts on a challenge created 40 minutes ago
    await seedBackdatedFailures(email, 40, 5);

    await page.locator("#verify-code").fill(captured.code!);
    await page.getByRole("button", { name: /Verify|Xác thực/i }).click();

    await expect(page).toHaveURL(/\/account$/);
    const dbState = await checkDbAccount(email);
    expect(dbState.status).toBe("active");
  });

  test("T12.4-AC4 & AC5: signs in, stays signed in across reload, signs out, and rejects revoked credentials", async ({
    page,
    request,
  }) => {
    const { apiUrl } = getJourneyEnv();
    const email = uniqueEmail("session-ac4");
    const password = uniquePassword();
    await seedMember({ email, displayName: "Session Member", password });

    await page.goto("/signin");
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(password);
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();

    await expect(page).toHaveURL(/\/account$/);

    // Capture the refresh cookie value before reload/sign-out for direct API denial check
    const cookiesAfterSignIn = await page.context().cookies();
    const refreshCookie = cookiesAfterSignIn.find(
      (c) => c.name === "tripmind_refresh",
    );
    expect(refreshCookie).toBeTruthy();

    // Reload stays signed in through renewal
    await page.reload();
    await expect(page).toHaveURL(/\/account$/);

    // Sign out
    await page.getByRole("button", { name: /Sign out|Đăng xuất/i }).click();
    await expect(page).toHaveURL(/\/signin$/);

    // Browser holds no refresh cookie afterwards
    const cookiesAfterSignOut = await page.context().cookies();
    expect(cookiesAfterSignOut.some((c) => c.name === "tripmind_refresh")).toBe(
      false,
    );

    // Direct renewal with the revoked grant is rejected with RFC 9457 + no-store
    const renewRes = await request.post(`${apiUrl}/accounts/session/renewal`, {
      headers: {
        Origin: "http://127.0.0.1:4173",
        Cookie: `tripmind_refresh=${refreshCookie!.value}`,
      },
    });
    expect(renewRes.status()).toBe(401);
    expect(renewRes.headers()["content-type"]).toContain(
      "application/problem+json",
    );
    expect(renewRes.headers()["cache-control"]).toBe("no-store");

    // Direct protected request without a valid session returns RFC 9457 + no-store
    const unauthRes = await request.get(`${apiUrl}/accounts/me/interests`);
    expect(unauthRes.status()).toBe(401);
    expect(unauthRes.headers()["content-type"]).toContain(
      "application/problem+json",
    );
    expect(unauthRes.headers()["cache-control"]).toBe("no-store");
  });
});
