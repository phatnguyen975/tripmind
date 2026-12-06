import { expect, test, type Page } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.js";
import {
  groupApiUrls,
  joinToken,
  mockSignedInMember,
  mockSignedOut,
  recordRequestUrls,
} from "./support/groupMocks.js";

async function installGoogleStub(page: Page) {
  await page.addInitScript(() => {
    let savedCallback: ((res: { credential?: string }) => void) | null = null;
    (window as unknown as { google: unknown }).google = {
      accounts: {
        id: {
          initialize: (cfg: {
            callback: (res: { credential?: string }) => void;
          }) => {
            savedCallback = cfg.callback;
          },
          prompt: () => savedCallback?.({ credential: "e2e-google-id-token" }),
        },
      },
    };
  });
}

for (const [locale, theme, heading, signIn, create] of [
  ["vi", "light", "Đăng nhập để xem lời mời", "Đăng nhập", "Tạo tài khoản"],
  ["en", "dark", "Sign in to see this invitation", "Sign in", "Create account"],
] as const) {
  test(`a signed-out visitor keeps the invitation in the tab and sees the sign-in prompt in ${locale} ${theme}`, async ({
    page,
  }) => {
    await setPreferences(page, locale, theme);
    await mockSignedOut(page);
    const urls = recordRequestUrls(page);
    await page.goto("/places");
    await page.goto(`/join#${joinToken}`);
    const title = page.getByRole("heading", { level: 1, name: heading });
    await expect(title).toBeVisible();
    await expect(title).toBeFocused();
    await expect(page).toHaveTitle(`${heading} · TripMind`);
    expect(page.url()).not.toContain("#");
    expect(page.url()).toMatch(/\/join$/);
    expect(
      await page.evaluate(() =>
        sessionStorage.getItem("tripmind-pending-invitation"),
      ),
    ).toBe(joinToken);
    expect(
      await page.evaluate(() => JSON.stringify({ ...localStorage })),
    ).not.toContain(joinToken);
    const main = page.getByRole("main");
    await expect(main.getByRole("link", { name: signIn })).toBeVisible();
    await expect(main.getByRole("link", { name: create })).toBeVisible();
    await page.goBack();
    await expect(page).toHaveURL(/\/places$/);
    await page.goForward();
    await expect(page).toHaveURL(/\/join$/);
    expect(page.url()).not.toContain("#");
    expect(urls.filter((url) => url.includes(joinToken))).toEqual([]);
    expect(groupApiUrls(urls)).toEqual([]);
    await page.setViewportSize({ width: 320, height: 800 });
    await expectNoOverflow(page);
    await expectNoSeriousViolations(page);
  });
}

test("a pending invitation is resumed after a Google sign-in", async ({
  page,
}) => {
  await installGoogleStub(page);
  await mockSignedOut(page);
  await page.route("**/accounts/session/google/attempts", (route) =>
    route.fulfill({
      status: 201,
      json: {
        attemptRef: "e2e-att-1",
        nonce: "e2e-nonce-1",
        expiresAt: "2030-01-01T00:05:00Z",
      },
    }),
  );
  await page.route("**/accounts/session/google", (route) =>
    route.fulfill({
      json: {
        outcome: "signedIn",
        accessToken: "e2e-google-token",
        expiresIn: 600,
        account: {
          id: "member-1",
          role: "member",
          displayName: "Linh",
          avatarUrl: null,
        },
      },
    }),
  );
  await page.goto(`/join#${joinToken}`);
  await page.getByRole("main").getByRole("link", { name: "Đăng nhập" }).click();
  await page.getByRole("button", { name: /tiếp tục với google/i }).click();
  await expect(page).toHaveURL(/\/join$/);
});

test("a business account sees that only active members can use groups and no Groups link", async ({
  page,
}) => {
  await mockSignedInMember(page, "business");
  const urls = recordRequestUrls(page);
  await page.goto(`/join#${joinToken}`);
  await expect(
    page.getByRole("heading", {
      level: 1,
      name: "Tài khoản này không dùng được nhóm",
    }),
  ).toBeVisible();
  await expect(
    page.getByRole("link", { name: "Nhóm", exact: true }),
  ).toHaveCount(0);
  expect(
    await page.evaluate(() =>
      sessionStorage.getItem("tripmind-pending-invitation"),
    ),
  ).toBeNull();
  expect(groupApiUrls(urls)).toEqual([]);
});
