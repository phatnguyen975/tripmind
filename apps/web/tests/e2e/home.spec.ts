import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const API_URL = "http://127.0.0.1:8080";

const sampleAccount = {
  id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
  role: "member",
  displayName: "Linh",
  email: "linh@example.test",
  avatarUrl: null,
};

async function mockUnauthenticatedBoot(page: Page) {
  await page.route(`${API_URL}/accounts/session/renewal`, (route) =>
    route.fulfill({
      status: 401,
      contentType: "application/problem+json",
      body: JSON.stringify({
        type: "urn:tripmind:problem:renewal-rejected",
        title: "Sign in again",
        status: 401,
        detail: "No active session",
      }),
    }),
  );
}

test("signs in, restores session on reload, and signs out cleanly", async ({
  page,
}) => {
  let hasCookie = false;

  await page.route(`${API_URL}/accounts/session/renewal`, (route) => {
    if (!hasCookie) {
      return route.fulfill({
        status: 401,
        contentType: "application/problem+json",
        body: JSON.stringify({
          type: "urn:tripmind:problem:renewal-rejected",
          title: "Sign in again",
          status: 401,
          detail: "No active session",
        }),
      });
    }
    return route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "signedIn",
        accessToken: "renewed-token",
        expiresIn: 600,
        account: sampleAccount,
      }),
    });
  });

  await page.route(`${API_URL}/accounts/session`, (route) => {
    if (route.request().method() === "POST") {
      hasCookie = true;
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          outcome: "signedIn",
          accessToken: "initial-token",
          expiresIn: 600,
          account: sampleAccount,
        }),
      });
    }
    if (route.request().method() === "DELETE") {
      hasCookie = false;
      return route.fulfill({ status: 204 });
    }
    return route.fallback();
  });

  await page.goto("/");
  await expect(
    page.getByRole("heading", { level: 1, name: "Đăng nhập" }),
  ).toBeVisible();

  await page.getByLabel(/Email/).fill("linh@example.test");
  await page.getByLabel(/Mật khẩu/).fill("Example1!");
  await page.getByRole("button", { name: "Đăng nhập" }).click();

  await expect(
    page.getByRole("heading", { level: 1, name: "Tài khoản" }),
  ).toBeVisible();

  await page.reload();
  await expect(
    page.getByRole("heading", { level: 1, name: "Tài khoản" }),
  ).toBeVisible();

  await page.getByRole("button", { name: /Menu tài khoản/ }).click();
  await page.getByRole("menuitem", { name: "Đăng xuất" }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: "Đăng nhập" }),
  ).toBeVisible();
  await expect(page.getByText(/Bạn đã đăng xuất/i)).toBeVisible();
});

test("handles denied sign-in and propagates cross-tab sign-out", async ({
  context,
}) => {
  let hasCookie = false;

  await context.route(`${API_URL}/accounts/session/renewal`, (route) => {
    if (!hasCookie) {
      return route.fulfill({
        status: 401,
        contentType: "application/problem+json",
        body: JSON.stringify({
          type: "urn:tripmind:problem:renewal-rejected",
          title: "Sign in again",
          status: 401,
          detail: "No active session",
        }),
      });
    }
    return route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "signedIn",
        accessToken: "tab-token",
        expiresIn: 600,
        account: sampleAccount,
      }),
    });
  });

  await context.route(`${API_URL}/accounts/session`, (route) => {
    if (route.request().method() === "POST") {
      hasCookie = true;
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          outcome: "signedIn",
          accessToken: "tab-token",
          expiresIn: 600,
          account: sampleAccount,
        }),
      });
    }
    if (route.request().method() === "DELETE") {
      hasCookie = false;
      return route.fulfill({ status: 204 });
    }
    return route.fallback();
  });

  const tab1 = await context.newPage();
  await tab1.goto("/signin");
  await tab1.getByLabel(/Email/).fill("linh@example.test");
  await tab1.getByLabel(/Mật khẩu/).fill("Example1!");
  await tab1.getByRole("button", { name: "Đăng nhập" }).click();
  await expect(
    tab1.getByRole("heading", { level: 1, name: "Tài khoản" }),
  ).toBeVisible();

  const tab2 = await context.newPage();
  await tab2.goto("/account");
  await expect(
    tab2.getByRole("heading", { level: 1, name: "Tài khoản" }),
  ).toBeVisible();

  await tab1.getByRole("button", { name: /Menu tài khoản/ }).click();
  await tab1.getByRole("menuitem", { name: "Đăng xuất" }).click();
  await expect(
    tab1.getByRole("heading", { level: 1, name: "Đăng nhập" }),
  ).toBeVisible();
  await expect(
    tab2.getByRole("heading", { level: 1, name: "Đăng nhập" }),
  ).toBeVisible();
});

for (const width of [320, 1280]) {
  test(`passes Axe accessibility and layout overflow at ${width}px`, async ({
    page,
  }) => {
    await mockUnauthenticatedBoot(page);
    await page.setViewportSize({ width, height: 720 });
    await page.goto("/signin");

    await expect(
      page.getByRole("heading", { level: 1, name: "Đăng nhập" }),
    ).toBeVisible();

    const overflow = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflow).toBe(false);

    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations).toEqual([]);

    await page.getByRole("button", { name: "Đăng nhập" }).click();
    const errorResults = await new AxeBuilder({ page }).analyze();
    expect(errorResults.violations).toEqual([]);
  });
}

test("renders /signin immediately while session renewal is delayed", async ({
  page,
}) => {
  let releaseRenewal: () => void = () => {};
  const renewalGate = new Promise<void>((resolve) => {
    releaseRenewal = resolve;
  });

  await page.route(`${API_URL}/accounts/session/renewal`, async (route) => {
    await renewalGate;
    return route.fulfill({
      status: 401,
      contentType: "application/problem+json",
      body: JSON.stringify({
        type: "urn:tripmind:problem:renewal-rejected",
        title: "Sign in again",
        status: 401,
        detail: "No active session",
      }),
    });
  });

  await page.goto("/");

  await expect(
    page.getByRole("heading", { level: 1, name: "Đăng nhập" }),
  ).toBeVisible();
  await expect(
    page.getByText("Đang khôi phục phiên đăng nhập…"),
  ).not.toBeVisible();

  const emailInput = page.getByLabel(/Email/);
  await emailInput.fill("linh@example.test");

  const renewalResponse = page.waitForResponse(
    `${API_URL}/accounts/session/renewal`,
  );
  releaseRenewal();
  await renewalResponse;

  await expect(emailInput).toHaveValue("linh@example.test");
  await expect(
    page.getByRole("heading", { level: 1, name: "Đăng nhập" }),
  ).toBeVisible();
});

test("keeps desktop /signin intro and form layout stable when switching VI and EN", async ({
  page,
}) => {
  await mockUnauthenticatedBoot(page);
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto("/signin");

  await expect(
    page.getByRole("heading", { level: 1, name: "Đăng nhập" }),
  ).toBeVisible();

  const intro = page.locator("main section").first();
  const panel = page.locator('main [aria-labelledby="screen-title"]');
  const [viIntro, viPanel] = await Promise.all([
    intro.boundingBox(),
    panel.boundingBox(),
  ]);

  await page.getByRole("combobox", { name: /Ngôn ngữ/ }).click();
  await page.getByRole("option", { name: "English" }).click();

  await expect(
    page.getByRole("heading", { level: 1, name: "Sign in" }),
  ).toBeVisible();

  const [enIntro, enPanel] = await Promise.all([
    intro.boundingBox(),
    panel.boundingBox(),
  ]);

  expect(Math.abs(enIntro!.y - viIntro!.y)).toBeLessThanOrEqual(1);
  expect(Math.abs(enIntro!.height - viIntro!.height)).toBeLessThanOrEqual(1);
  expect(Math.abs(enPanel!.y - viPanel!.y)).toBeLessThanOrEqual(1);
  expect(Math.abs(enPanel!.height - viPanel!.height)).toBeLessThanOrEqual(1);
});
