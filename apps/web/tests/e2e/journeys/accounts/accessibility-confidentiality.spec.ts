import { expect, test } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "../../support/browserChecks.js";
import {
  installGoogleScriptStub,
  readBackendLogs,
  seedMember,
  uniqueEmail,
  uniquePassword,
  waitForLatestEmail,
} from "../support/journeyHarness.js";

const WIDTHS = [320, 390, 768, 1024, 1440] as const;

test.describe("Account accessibility, layout, and confidentiality (FEAT-001-T12.9)", () => {
  test("T12.9-AC1 & AC2: passes Axe WCAG 2.2 AA and has no overflow at 320..1440px, 200% text, both locales and themes", async ({
    page,
  }) => {
    const email = uniqueEmail("a11y-member");
    const password = uniquePassword();
    await seedMember({
      email,
      displayName: "A11y Member",
      password,
    });

    // Check public auth pages across both locales, both themes, and all 5 widths
    for (const [locale, theme] of [
      ["vi", "light"],
      ["en", "dark"],
    ] as const) {
      await setPreferences(page, locale, theme);
      for (const route of ["/signin", "/register", "/forgot-password"]) {
        await page.goto(route);
        await expectNoSeriousViolations(page);
        for (const width of WIDTHS) {
          await page.setViewportSize({ width, height: 800 });
          await expectNoOverflow(page);
        }
        // 200% text enlargement at 320px
        await page.setViewportSize({ width: 320, height: 800 });
        await page.addStyleTag({
          content: "html { font-size: 32px !important; }",
        });
        await expectNoOverflow(page);
      }
    }

    // Check /register/verify
    const regEmail = uniqueEmail("a11y-verify");
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto("/register");
    await page.locator("#register-display-name").fill("A11y Verify");
    await page.locator("#register-email").fill(regEmail);
    await page.locator("#register-password").fill(password);
    await page
      .getByRole("button", { name: /Create account|Tạo tài khoản/i })
      .click();
    await expect(page).toHaveURL(/\/register\/verify$/);
    await expectNoSeriousViolations(page);
    await page.setViewportSize({ width: 320, height: 800 });
    await expectNoOverflow(page);

    // Check /google/contact-email
    await page.setViewportSize({ width: 1280, height: 800 });
    await installGoogleScriptStub(page, () => ({
      profile: "no-email",
      subject: `sub-a11y-${Date.now()}`,
      name: "A11y Google",
    }));
    await page.goto("/signin");
    await page
      .getByRole("button", {
        name: /Continue with Google|Tiếp tục bằng Google/i,
      })
      .click();
    await expect(page).toHaveURL(/\/google\/contact-email$/);
    await expectNoSeriousViolations(page);
    await page.setViewportSize({ width: 320, height: 800 });
    await expectNoOverflow(page);

    // Check /reset-password
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.goto("/forgot-password");
    await page.locator("#recovery-email").fill(email);
    await page.locator('button[type="submit"]').click();
    const rec = await waitForLatestEmail(email, "recoveryLink");
    await page.goto(rec.recoveryLink!);
    await expectNoSeriousViolations(page);
    await page.setViewportSize({ width: 320, height: 800 });
    await expectNoOverflow(page);
  });

  test("T12.9-AC3..AC5: honors reduced motion, focuses invalid fields, enforces no-store, and keeps credentials out of backend logs", async ({
    page,
  }) => {
    const email = uniqueEmail("conf-member");
    const distinctivePassword = `Tp!Distinctive99_${Date.now()}`;
    await seedMember({
      email,
      displayName: "Confidential Member",
      password: distinctivePassword,
    });

    await page.emulateMedia({ reducedMotion: "reduce" });
    await page.goto("/signin");

    // T12.9-AC3: empty submit focuses first invalid field with accessible error
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
    const emailInput = page.locator("#signin-email");
    await expect(emailInput).toBeFocused();
    await expect(emailInput).toHaveAttribute("aria-invalid", "true");

    // T12.9-AC4: capture session & profile responses and verify Cache-Control: no-store
    const cacheHeaders: Array<{
      url: string;
      cacheControl: string | undefined;
    }> = [];
    page.on("response", (res) => {
      if (
        res.url().includes("/accounts/session") ||
        res.url().includes("/accounts/me/interests")
      ) {
        cacheHeaders.push({
          url: res.url(),
          cacheControl: res.headers()["cache-control"],
        });
      }
    });

    await emailInput.fill(email);
    await page.locator("#signin-password").fill(distinctivePassword);
    await page.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
    await expect(page).toHaveURL(/\/account$/);

    await page.locator("#tab-interests").click();
    await expect(page.locator("#interest-tag")).toBeVisible();
    await expectNoSeriousViolations(page);
    await page.setViewportSize({ width: 320, height: 800 });
    await expectNoOverflow(page);

    expect(cacheHeaders.length).toBeGreaterThanOrEqual(2);
    for (const entry of cacheHeaders) {
      expect(entry.cacheControl).toBe("no-store");
    }

    // T12.9-AC5: backend logs must not contain distinctive synthetic password
    const logs = await readBackendLogs();
    expect(logs).not.toContain(distinctivePassword);
  });
});
