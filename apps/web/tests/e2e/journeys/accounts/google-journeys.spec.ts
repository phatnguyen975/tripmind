import { expect, test } from "@playwright/test";
import {
  checkDbAccount,
  installGoogleScriptStub,
  seedMember,
  uniqueEmail,
  waitForLatestEmail,
} from "../support/journeyHarness.js";

test.describe("Google sign-in journeys with controlled provider (FEAT-001-T12.5)", () => {
  test("T12.5-AC1: provisions a new member with a valid Google picture", async ({
    page,
  }) => {
    const email = `${uniqueEmail("g-pic").split("@")[0]}@gmail.com`;
    const picture = "https://example.test/avatars/linh-google.png";
    await installGoogleScriptStub(page, () => ({
      profile: "verified",
      subject: `sub-${email}`,
      email,
      name: "Linh Picture",
      picture,
    }));

    await page.goto("/signin");
    await page
      .getByRole("button", {
        name: /Continue with Google|Tiếp tục bằng Google/i,
      })
      .click();

    await expect(page).toHaveURL(/\/account$/);
    const dbState = await checkDbAccount(email);
    expect(dbState.exists).toBe(true);
    expect(dbState.status).toBe("active");
    expect(dbState.role).toBe("member");
    expect(dbState.avatarUrl).toBe(picture);
    expect(dbState.googleLinked).toBe(true);
  });

  test("T12.5-AC2: provisions a new member with the default avatar when Google omits picture", async ({
    page,
  }) => {
    const email = `${uniqueEmail("g-nopic").split("@")[0]}@gmail.com`;
    await installGoogleScriptStub(page, () => ({
      profile: "no-picture",
      subject: `sub-${email}`,
      email,
      name: "Linh NoPic",
    }));

    await page.goto("/signin");
    await page
      .getByRole("button", {
        name: /Continue with Google|Tiếp tục bằng Google/i,
      })
      .click();

    await expect(page).toHaveURL(/\/account$/);
    const dbState = await checkDbAccount(email);
    expect(dbState.exists).toBe(true);
    expect(dbState.status).toBe("active");
    expect(dbState.avatarUrl).toBeNull();
    expect(dbState.googleLinked).toBe(true);
  });

  test("T12.5-AC3: completes email fallback verification when Google omits contact email", async ({
    page,
  }) => {
    const subject = `sub-noemail-${Date.now()}`;
    const fallbackEmail = uniqueEmail("g-fallback");
    await installGoogleScriptStub(page, () => ({
      profile: "no-email",
      subject,
      name: "Linh Fallback",
    }));

    await page.goto("/signin");
    await page
      .getByRole("button", {
        name: /Continue with Google|Tiếp tục bằng Google/i,
      })
      .click();

    await expect(page).toHaveURL(/\/google\/contact-email$/);
    await page.locator("#google-contact-email").fill(fallbackEmail);
    await page
      .getByRole("button", {
        name: /Send verification code|Gửi mã xác thực|Continue|Tiếp tục/i,
      })
      .click();

    await expect(page).toHaveURL(/\/register\/verify$/);

    const cookiesBefore = await page.context().cookies();
    expect(cookiesBefore.some((c) => c.name === "tripmind_refresh")).toBe(
      false,
    );

    const captured = await waitForLatestEmail(fallbackEmail, "code");
    expect(captured.code).toMatch(/^[0-9]{6}$/);

    await page.locator("#verify-code").fill(captured.code!);
    await page.getByRole("button", { name: /Verify|Xác thực/i }).click();

    await expect(page).toHaveURL(/\/account$/);
    const dbState = await checkDbAccount(fallbackEmail);
    expect(dbState.exists).toBe(true);
    expect(dbState.status).toBe("active");
    expect(dbState.googleLinked).toBe(true);
  });

  test("T12.5-AC4: returning Google sign-in resolves by stable identity and keeps original email and default avatar", async ({
    page,
  }) => {
    const origEmail = uniqueEmail("g-returning");
    const googleSub = `sub-returning-${Date.now()}`;
    await seedMember({
      email: origEmail,
      displayName: "Returning Google",
      avatarUrl: null,
      googleSub,
    });

    const newGoogleEmail = `${uniqueEmail("g-changed").split("@")[0]}@gmail.com`;
    await installGoogleScriptStub(page, () => ({
      profile: "verified",
      subject: googleSub,
      email: newGoogleEmail,
      name: "Changed Name",
      picture: "https://example.test/avatars/new-ignored.png",
    }));

    await page.goto("/signin");
    await page
      .getByRole("button", {
        name: /Continue with Google|Tiếp tục bằng Google/i,
      })
      .click();

    await expect(page).toHaveURL(/\/account$/);

    const origDb = await checkDbAccount(origEmail);
    expect(origDb.exists).toBe(true);
    expect(origDb.avatarUrl).toBeNull();

    const newEmailDb = await checkDbAccount(newGoogleEmail);
    expect(newEmailDb.exists).toBe(false);
  });
});
