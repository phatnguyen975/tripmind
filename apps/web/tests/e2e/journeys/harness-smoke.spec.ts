import { expect, test } from "@playwright/test";
import {
  checkDbAccount,
  installGoogleScriptStub,
  readBackendLogs,
  seedMember,
  uniqueEmail,
  uniquePassword,
} from "./support/journeyHarness.js";

test.describe("Full-stack journey harness readiness", () => {
  test("connects browser, real Go API, disposable PostgreSQL 18, and controlled Google JWKS", async ({
    page,
  }) => {
    const email = uniqueEmail("harness-smoke");
    const password = uniquePassword();
    await seedMember({ email, displayName: "Smoke Member", password });

    await page.goto("/signin");
    await page.locator("#signin-email").fill(email);
    await page.locator("#signin-password").fill(password);
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();

    await expect(page).toHaveURL(/\/account$/);
    const dbState = await checkDbAccount(email);
    expect(dbState.exists).toBe(true);
    expect(dbState.status).toBe("active");

    const logs = await readBackendLogs();
    expect(logs).not.toContain(password);
  });

  test("serves controlled Google identity tokens accepted by the backend JWKS verifier", async ({
    page,
  }) => {
    const googleEmail = `${uniqueEmail("gsmoke").split("@")[0]}@gmail.com`;
    await installGoogleScriptStub(page, () => ({
      profile: "verified",
      subject: `sub-${googleEmail}`,
      email: googleEmail,
      name: "Google Smoke",
    }));

    await page.goto("/signin");
    await page
      .getByRole("button", {
        name: /Continue with Google|Tiếp tục bằng Google/i,
      })
      .click();

    await expect(page).toHaveURL(/\/account$/);
    const dbState = await checkDbAccount(googleEmail);
    expect(dbState.exists).toBe(true);
    expect(dbState.googleLinked).toBe(true);
  });

  test("serves hcm-r1 place discovery from the real Go API and PostgreSQL 18", async ({
    page,
  }) => {
    await page.goto("/places");
    await expect(page.getByText("hcm-r1")).toBeVisible();
  });
});
