import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const API_URL = "http://127.0.0.1:8080";

const sampleAccount = {
  id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
  role: "member",
  displayName: "Linh",
  avatarUrl: null,
};

function problem(
  status: number,
  type: string,
  title: string,
  detail: string,
  errors?: Array<{ pointer: string; code: string; message: string }>,
) {
  return {
    status,
    contentType: "application/problem+json",
    body: JSON.stringify({ type, title, status, detail, errors }),
  };
}

async function mockUnauthenticatedBoot(page: Page) {
  await page.route(`${API_URL}/accounts/session/renewal`, (route) =>
    route.fulfill(
      problem(
        401,
        "urn:tripmind:problem:renewal-rejected",
        "Sign in again",
        "No active session",
      ),
    ),
  );
}

async function expectNoOverflow(page: Page) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth > window.innerWidth,
  );
  expect(overflow).toBe(false);
}

test("requests recovery, retries uniformly, and resets the password", async ({
  page,
}) => {
  await mockUnauthenticatedBoot(page);

  let requestCount = 0;
  await page.route(`${API_URL}/accounts/password-recovery`, (route) => {
    requestCount += 1;
    return route.fulfill({
      status: 202,
      contentType: "application/json",
      body: JSON.stringify({ outcome: "accepted" }),
    });
  });
  await page.route(
    `${API_URL}/accounts/password-recovery/completion`,
    (route) =>
      route.fulfill({
        status: 204,
      }),
  );
  await page.route(`${API_URL}/accounts/session`, async (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    expect(route.request().postDataJSON()).toEqual({
      email: "linh@example.test",
      password: "Replacement1!",
    });
    return route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "signedIn",
        accessToken: "recovered-token",
        expiresIn: 600,
        account: sampleAccount,
      }),
    });
  });

  await page.goto("/signin");
  await page.getByRole("link", { name: "Quên mật khẩu?" }).click();

  await expect(
    page.getByRole("heading", { level: 1, name: "Đặt lại mật khẩu" }),
  ).toBeVisible();
  await expect(page.getByRole("heading", { level: 1 })).toBeFocused();

  await page.getByRole("button", { name: "Gửi liên kết" }).click();
  await expect(page.getByLabel(/^Email/)).toBeFocused();

  await page.getByLabel(/^Email/).fill("linh@example.test");
  await page.getByRole("button", { name: "Gửi liên kết" }).click();

  await expect(
    page.getByRole("heading", { level: 1, name: "Kiểm tra hộp thư" }),
  ).toBeVisible();
  await expect(
    page.getByText(
      /Nếu email này thuộc tài khoản đủ điều kiện, bạn sẽ nhận được liên kết đặt lại mật khẩu/,
    ),
  ).toBeVisible();
  await expect(page).not.toHaveURL(/linh%40example\.test|linh@example\.test/);

  await page.getByRole("link", { name: "Gửi lại yêu cầu" }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: "Đặt lại mật khẩu" }),
  ).toBeVisible();
  await page.getByLabel(/^Email/).fill("linh@example.test");
  await page.getByRole("button", { name: "Gửi liên kết" }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: "Kiểm tra hộp thư" }),
  ).toBeVisible();
  expect(requestCount).toBe(2);

  await page.goto("/reset-password?token=e2e-reset-token");
  await expect(
    page.getByRole("heading", { level: 1, name: "Tạo mật khẩu mới" }),
  ).toBeVisible();
  await expect(page).not.toHaveURL(/token=/);
  const storedValues = await page.evaluate(() =>
    JSON.stringify({ ...localStorage, ...sessionStorage }),
  );
  expect(storedValues).not.toContain("e2e-reset-token");

  await page.getByLabel(/^Mật khẩu mới/).fill("NoDigits!");
  await page.getByRole("button", { name: "Cập nhật mật khẩu" }).click();
  await expect(page.getByLabel(/^Mật khẩu mới/)).toBeFocused();
  await expect(page.getByLabel(/^Mật khẩu mới/)).toHaveAttribute(
    "aria-invalid",
    "true",
  );

  await page.getByLabel(/^Mật khẩu mới/).fill("Replacement1!");
  await page.getByRole("button", { name: "Cập nhật mật khẩu" }).click();

  await expect(
    page.getByRole("heading", { level: 1, name: "Đăng nhập" }),
  ).toBeVisible();
  await expect(page.getByText(/Mật khẩu đã được cập nhật/)).toBeVisible();
  await expect(page).toHaveURL(/\/signin$/);

  await page.getByLabel(/^Email/).fill("linh@example.test");
  await page.getByLabel(/^Mật khẩu/).fill("Replacement1!");
  await page.getByRole("button", { name: "Đăng nhập" }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: "Tài khoản" }),
  ).toBeVisible();
});

test("localizes recovery request failures and keeps a safe retry", async ({
  page,
}) => {
  await mockUnauthenticatedBoot(page);

  let attempt = 0;
  await page.route(`${API_URL}/accounts/password-recovery`, (route) => {
    attempt += 1;
    if (attempt === 1) {
      return route.fulfill(
        problem(
          422,
          "urn:tripmind:problem:invalid-input",
          "Invalid request fields",
          "Correct the listed fields and try again.",
          [
            {
              pointer: "/email",
              code: "invalid",
              message: "Enter a valid email address.",
            },
          ],
        ),
      );
    }
    if (attempt === 2) {
      return route.fulfill({
        ...problem(
          429,
          "urn:tripmind:problem:rate-limited",
          "Too many requests",
          "Try again later.",
        ),
        headers: {
          "Retry-After": "12",
          "Access-Control-Expose-Headers": "Retry-After",
        },
      });
    }
    if (attempt === 3) {
      return route.fulfill(
        problem(
          500,
          "urn:tripmind:problem:internal-error",
          "Internal error",
          "Try again later.",
        ),
      );
    }
    return route.fulfill({
      status: 202,
      contentType: "application/json",
      body: JSON.stringify({ outcome: "accepted" }),
    });
  });

  await page.goto("/forgot-password");
  const email = page.getByLabel(/^Email/);
  await email.fill("linh@example.test");
  await page.getByRole("button", { name: "Gửi liên kết" }).click();

  await expect(page.getByText("Enter a valid email address.")).toBeVisible();
  await expect(email).toHaveValue("linh@example.test");
  await expect(email).toBeFocused();

  await page.getByRole("button", { name: "Gửi liên kết" }).click();
  await expect(
    page.getByText("Bạn đã yêu cầu quá nhiều lần. Thử lại sau 12 giây."),
  ).toBeVisible();

  await page.getByRole("button", { name: "Gửi liên kết" }).click();
  await expect(
    page.getByText("Không thể hoàn tất yêu cầu. Vui lòng thử lại sau."),
  ).toBeVisible();
  await expect(email).toHaveValue("linh@example.test");

  await page.getByRole("button", { name: "Gửi liên kết" }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: "Kiểm tra hộp thư" }),
  ).toBeVisible();
});

test("keeps the reset link usable through correction and rate limiting", async ({
  page,
}) => {
  await mockUnauthenticatedBoot(page);

  let attempt = 0;
  await page.route(
    `${API_URL}/accounts/password-recovery/completion`,
    (route) => {
      attempt += 1;
      if (attempt === 1) {
        return route.fulfill(
          problem(
            422,
            "urn:tripmind:problem:invalid-input",
            "Invalid request fields",
            "Correct the listed fields and try again.",
            [
              {
                pointer: "/newPassword",
                code: "weakPassword",
                message: "Use a stronger password.",
              },
            ],
          ),
        );
      }
      if (attempt === 2) {
        return route.fulfill({
          ...problem(
            429,
            "urn:tripmind:problem:rate-limited",
            "Too many requests",
            "Try again later.",
          ),
          headers: {
            "Retry-After": "25",
            "Access-Control-Expose-Headers": "Retry-After",
          },
        });
      }
      if (attempt === 3) {
        return route.fulfill(
          problem(
            500,
            "urn:tripmind:problem:internal-error",
            "Internal error",
            "Try again later.",
          ),
        );
      }
      return route.fulfill({ status: 204 });
    },
  );

  await page.goto("/reset-password?token=usable-token");
  const password = page.getByLabel(/^Mật khẩu mới/);
  await password.fill("Replacement1!");
  await page.getByRole("button", { name: "Cập nhật mật khẩu" }).click();

  await expect(page.getByText("Use a stronger password.")).toBeVisible();
  await expect(password).toHaveValue("Replacement1!");
  await expect(
    page.getByRole("heading", { level: 1, name: "Tạo mật khẩu mới" }),
  ).toBeVisible();

  await page.getByRole("button", { name: "Cập nhật mật khẩu" }).click();
  await expect(
    page.getByText("Bạn đã yêu cầu quá nhiều lần. Thử lại sau 25 giây."),
  ).toBeVisible();
  await expect(password).toHaveValue("Replacement1!");

  await page.getByRole("button", { name: "Cập nhật mật khẩu" }).click();
  await expect(
    page.getByText("Không thể hoàn tất yêu cầu. Vui lòng thử lại sau."),
  ).toBeVisible();
  await expect(password).toHaveValue("Replacement1!");

  await page.getByRole("button", { name: "Cập nhật mật khẩu" }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: "Đăng nhập" }),
  ).toBeVisible();
  await expect(page.getByText(/Mật khẩu đã được cập nhật/)).toBeVisible();
});

test("recovers from an unusable or consumed reset link", async ({ page }) => {
  await mockUnauthenticatedBoot(page);

  await page.route(
    `${API_URL}/accounts/password-recovery/completion`,
    (route) =>
      route.fulfill(
        problem(
          422,
          "urn:tripmind:problem:recovery-rejected",
          "Recovery link cannot be used",
          "Request a new password reset link and open the latest email.",
        ),
      ),
  );

  await page.goto("/reset-password?token=stale-token");
  await page.getByLabel(/^Mật khẩu mới/).fill("Replacement1!");
  await page.getByRole("button", { name: "Cập nhật mật khẩu" }).click();

  await expect(page.getByText(/Liên kết không còn hiệu lực/)).toBeVisible();
  await expect(
    page.getByRole("status", { name: /Liên kết không còn hiệu lực/i }),
  ).toBeFocused();
  await expect(page.getByLabel(/^Mật khẩu mới/)).toHaveCount(0);

  await page.getByRole("link", { name: "Yêu cầu liên kết mới" }).click();
  await expect(
    page.getByRole("heading", { level: 1, name: "Đặt lại mật khẩu" }),
  ).toBeVisible();

  await page.goto("/reset-password");
  await expect(page.getByText(/Liên kết không còn hiệu lực/)).toBeVisible();
});

test("lets an authenticated member complete recovery and signs out other tabs", async ({
  context,
}) => {
  let hasSession = true;

  await context.route(`${API_URL}/accounts/session/renewal`, (route) => {
    if (!hasSession) {
      return route.fulfill(
        problem(
          401,
          "urn:tripmind:problem:renewal-rejected",
          "Sign in again",
          "No active session",
        ),
      );
    }
    return route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "signedIn",
        accessToken: "session-token",
        expiresIn: 600,
        account: sampleAccount,
      }),
    });
  });

  await context.route(
    `${API_URL}/accounts/password-recovery/completion`,
    (route) => {
      hasSession = false;
      return route.fulfill({ status: 204 });
    },
  );

  const resetTab = await context.newPage();
  await resetTab.goto("/forgot-password");
  await expect(
    resetTab.getByRole("heading", { level: 1, name: "Đặt lại mật khẩu" }),
  ).toBeVisible();

  await resetTab.goto("/reset-password?token=session-token");
  await expect(
    resetTab.getByRole("heading", { level: 1, name: "Tạo mật khẩu mới" }),
  ).toBeVisible();

  const accountTab = await context.newPage();
  await accountTab.goto("/account");
  await expect(
    accountTab.getByRole("heading", { level: 1, name: "Tài khoản" }),
  ).toBeVisible();

  await resetTab.getByLabel(/^Mật khẩu mới/).fill("Replacement1!");
  await resetTab.getByRole("button", { name: "Cập nhật mật khẩu" }).click();

  await expect(
    resetTab.getByRole("heading", { level: 1, name: "Đăng nhập" }),
  ).toBeVisible();
  await expect(resetTab.getByText(/Mật khẩu đã được cập nhật/)).toBeVisible();

  await expect(
    accountTab.getByRole("heading", { level: 1, name: "Đăng nhập" }),
  ).toBeVisible();

  await resetTab.goto("/account");
  await expect(
    resetTab.getByRole("heading", { level: 1, name: "Đăng nhập" }),
  ).toBeVisible();
});

for (const width of [320, 1280]) {
  test(`passes Axe accessibility and layout checks for recovery states at ${width}px`, async ({
    page,
  }) => {
    test.setTimeout(180_000);
    await mockUnauthenticatedBoot(page);

    await page.route(`${API_URL}/accounts/password-recovery`, (route) =>
      route.fulfill({
        status: 202,
        contentType: "application/json",
        body: JSON.stringify({ outcome: "accepted" }),
      }),
    );
    await page.route(
      `${API_URL}/accounts/password-recovery/completion`,
      (route) =>
        route.fulfill(
          problem(
            422,
            "urn:tripmind:problem:recovery-rejected",
            "Recovery link cannot be used",
            "Request a new password reset link and open the latest email.",
          ),
        ),
    );

    await page.setViewportSize({ width, height: 720 });

    for (const locale of ["vi", "en"] as const) {
      for (const theme of ["light", "dark"] as const) {
        await page.addInitScript(
          ([nextLocale, nextTheme]) => {
            window.localStorage.setItem("tripmind-locale", nextLocale);
            window.localStorage.setItem("tripmind-theme", nextTheme);
          },
          [locale, theme],
        );

        await page.goto("/forgot-password");
        await expect(page.getByRole("heading", { level: 1 })).toBeFocused();
        await expectNoOverflow(page);
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual(
          [],
        );

        await page.goto("/forgot-password/sent");
        await expect(
          page.getByText(
            locale === "vi"
              ? /Nếu email này thuộc tài khoản đủ điều kiện/
              : /If this email belongs to an eligible account/,
          ),
        ).toBeVisible();
        await expectNoOverflow(page);
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual(
          [],
        );

        await page.goto("/reset-password?token=axe-token");
        await expect(page).not.toHaveURL(/token=/);
        await expect(page.getByRole("heading", { level: 1 })).toBeFocused();
        await expectNoOverflow(page);
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual(
          [],
        );

        await page
          .getByLabel(locale === "vi" ? /^Mật khẩu mới/ : /^New password/)
          .fill("NoDigits!");
        await page
          .getByRole("button", {
            name: locale === "vi" ? "Cập nhật mật khẩu" : "Update password",
          })
          .click();
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual(
          [],
        );

        await page
          .getByLabel(locale === "vi" ? /^Mật khẩu mới/ : /^New password/)
          .fill("Replacement1!");
        await page
          .getByRole("button", {
            name: locale === "vi" ? "Cập nhật mật khẩu" : "Update password",
          })
          .click();
        await expect(
          page.getByText(
            locale === "vi"
              ? /Liên kết không còn hiệu lực/
              : /This link is no longer valid/,
          ),
        ).toBeVisible();
        await expectNoOverflow(page);
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual(
          [],
        );
      }
    }
  });
}
