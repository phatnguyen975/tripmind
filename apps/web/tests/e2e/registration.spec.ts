import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const API_URL = "http://127.0.0.1:8080";

const sampleAccount = {
  id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
  role: "member",
  displayName: "Linh",
  avatarUrl: null,
};

async function mockUnauthenticatedBoot(page: Page) {
  await page.route("**/accounts/session/renewal", (route) =>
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

test("registers, validates BR-002 password, verifies OTP in same flow, and signs in", async ({
  page,
}) => {
  let hasSession = false;

  await page.route("**/accounts/session/renewal", (route) => {
    if (!hasSession) {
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
        accessToken: "reg-token",
        expiresIn: 600,
        account: sampleAccount,
      }),
    });
  });

  await page.route("**/accounts/registrations", (route) =>
    route.fulfill({
      status: 202,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "verificationRequired",
        registrationRef: "reg-e2e-1",
        delivery: "queued",
        expiresAt: new Date(Date.now() + 600_000).toISOString(),
        resendAvailableAt: new Date(Date.now() + 60_000).toISOString(),
      }),
    }),
  );

  await page.route("**/accounts/registrations/verification", (route) => {
    hasSession = true;
    return route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "signedIn",
        accessToken: "reg-token",
        expiresIn: 600,
        account: sampleAccount,
      }),
    });
  });

  await page.goto("/signin");
  await page.getByRole("link", { name: "Tạo tài khoản" }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: "Tạo tài khoản" }),
  ).toBeVisible();

  await page.getByRole("button", { name: "Tạo tài khoản" }).click();
  await expect(page.getByLabel(/Tên hiển thị/)).toBeFocused();

  await page.getByLabel(/Tên hiển thị/).fill("Linh");
  await page.getByLabel(/Email/).fill("linh@example.test");
  await page.getByLabel(/^Mật khẩu/).fill("Abcd1234");
  await page.getByRole("button", { name: "Tạo tài khoản" }).click();
  await expect(page.getByLabel(/^Mật khẩu/)).toBeFocused();

  await page.getByLabel(/^Mật khẩu/).fill("Example1!");
  await page.getByRole("button", { name: "Tạo tài khoản" }).click();

  await expect(
    page.getByRole("heading", { level: 1, name: "Xác thực email" }),
  ).toBeVisible();
  await expect(page.getByLabel(/^Mật khẩu/)).toHaveCount(0);

  await page.getByLabel(/Mã xác thực/).fill("012345");
  await page.getByRole("button", { name: /Xác thực và tiếp tục/ }).click();

  await expect(
    page.getByRole("heading", { level: 1, name: "Tài khoản" }),
  ).toBeVisible();
});

test("recovers registrationRef on reload, prompts for password, and handles resend & expired restart", async ({
  page,
}) => {
  await mockUnauthenticatedBoot(page);

  await page.route("**/accounts/registrations", (route) =>
    route.fulfill({
      status: 202,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "verificationRequired",
        registrationRef: "reg-e2e-2",
        delivery: "unavailable",
        expiresAt: new Date(Date.now() + 600_000).toISOString(),
        resendAvailableAt: new Date(Date.now() - 1000).toISOString(),
      }),
    }),
  );

  await page.route("**/accounts/registrations/resend", (route) =>
    route.fulfill({
      status: 202,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "verificationRequired",
        registrationRef: "reg-e2e-2-new",
        delivery: "queued",
        expiresAt: new Date(Date.now() + 600_000).toISOString(),
        resendAvailableAt: new Date(Date.now() + 60_000).toISOString(),
      }),
    }),
  );

  await page.route(`${API_URL}/accounts/registrations/verification`, (route) =>
    route.fulfill({
      status: 422,
      contentType: "application/problem+json",
      body: JSON.stringify({
        type: "urn:tripmind:problem:registration-unavailable",
        title: "Registration cannot be resumed",
        status: 422,
        detail: "Expired.",
      }),
    }),
  );

  await page.goto("/register");
  await page.getByLabel(/Tên hiển thị/).fill("Linh");
  await page.getByLabel(/Email/).fill("linh@example.test");
  await page.getByLabel(/^Mật khẩu/).fill("Example1!");
  await page.getByRole("button", { name: "Tạo tài khoản" }).click();

  await expect(
    page.getByRole("heading", { level: 1, name: "Xác thực email" }),
  ).toBeVisible();

  await page.reload();
  await expect(page.getByLabel(/^Mật khẩu/)).toBeVisible();

  const stored = await page.evaluate(() =>
    sessionStorage.getItem("tripmind-pending-registration"),
  );
  expect(stored).toContain("reg-e2e-2");
  expect(stored).not.toContain("Example1!");
  expect(stored).not.toContain("linh@example.test");

  const resendBtn = page.getByRole("button", { name: /Gửi lại mã/ });
  await resendBtn.click();
  await expect(
    page.getByRole("button", { name: /Gửi lại sau \d+s/ }),
  ).toBeDisabled();

  await page.getByLabel(/Mã xác thực/).fill("123456");
  await page.getByLabel(/^Mật khẩu/).fill("Example1!");
  await page.getByLabel(/^Mật khẩu/).press("Enter");

  await page.getByRole("button", { name: "Bắt đầu đăng ký mới" }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: "Tạo tài khoản" }),
  ).toBeVisible();
});

for (const width of [320, 1280]) {
  test(`passes Axe accessibility and layout overflow on /register and /register/verify at ${width}px`, async ({
    page,
  }) => {
    await mockUnauthenticatedBoot(page);
    await page.route("**/accounts/registrations", (route) =>
      route.fulfill({
        status: 202,
        contentType: "application/json",
        body: JSON.stringify({
          outcome: "verificationRequired",
          registrationRef: "reg-e2e-axe",
          delivery: "queued",
          expiresAt: new Date(Date.now() + 600_000).toISOString(),
          resendAvailableAt: new Date(Date.now() + 60_000).toISOString(),
        }),
      }),
    );

    await page.setViewportSize({ width, height: 720 });
    await page.goto("/register");

    await expect(
      page.getByRole("heading", { level: 1, name: "Tạo tài khoản" }),
    ).toBeVisible();

    const overflowRegister = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflowRegister).toBe(false);

    const registerAxe = await new AxeBuilder({ page }).analyze();
    expect(registerAxe.violations).toEqual([]);

    await page.getByRole("button", { name: "Tạo tài khoản" }).click();
    const registerErrorAxe = await new AxeBuilder({ page }).analyze();
    expect(registerErrorAxe.violations).toEqual([]);

    await page.getByLabel(/Tên hiển thị/).fill("Linh");
    await page.getByLabel(/Email/).fill("linh@example.test");
    await page.getByLabel(/^Mật khẩu/).fill("Example1!");
    await page.getByRole("button", { name: "Tạo tài khoản" }).click();

    await expect(
      page.getByRole("heading", { level: 1, name: "Xác thực email" }),
    ).toBeVisible();

    const overflowVerify = await page.evaluate(
      () => document.documentElement.scrollWidth > window.innerWidth,
    );
    expect(overflowVerify).toBe(false);

    const verifyAxe = await new AxeBuilder({ page }).analyze();
    expect(verifyAxe.violations).toEqual([]);
  });
}
