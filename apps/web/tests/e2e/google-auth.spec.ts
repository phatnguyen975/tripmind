import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";

const sampleAccount = {
  id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
  role: "member",
  displayName: "Linh",
  avatarUrl: null,
};

async function installGoogleStub(
  page: Page,
  mode: "credential" | "dismissed" = "credential",
) {
  await page.addInitScript((stubMode) => {
    let savedCallback: ((res: { credential?: string }) => void) | null = null;
    (window as unknown as { google: unknown }).google = {
      accounts: {
        id: {
          initialize: (cfg: {
            callback: (res: { credential?: string }) => void;
          }) => {
            savedCallback = cfg.callback;
          },
          prompt: (
            listener?: (n: {
              isDismissedMoment?: () => boolean;
              isSkippedMoment?: () => boolean;
              isNotDisplayed?: () => boolean;
            }) => void,
          ) => {
            if (stubMode === "dismissed") {
              listener?.({
                isDismissedMoment: () => true,
                isSkippedMoment: () => false,
                isNotDisplayed: () => false,
              });
              return;
            }
            savedCallback?.({ credential: "e2e-google-id-token" });
          },
        },
      },
    };
  }, mode);
}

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

test("signs in immediately with Google and handles popup dismissal", async ({
  page,
}) => {
  await installGoogleStub(page, "dismissed");
  await mockUnauthenticatedBoot(page);

  await page.route("**/accounts/session/google/attempts", (route) =>
    route.fulfill({
      status: 201,
      contentType: "application/json",
      body: JSON.stringify({
        attemptRef: "e2e-att-1",
        nonce: "e2e-nonce-1",
        expiresAt: "2030-01-01T00:05:00Z",
      }),
    }),
  );

  await page.goto("/signin");
  await page.getByRole("button", { name: /tiếp tục với google/i }).click();
  await expect(page.getByText(/đã hủy đăng nhập google/i)).toBeVisible();
  await expect(page).toHaveURL(/\/signin$/);

  await installGoogleStub(page, "credential");
  await page.route("**/accounts/session/google", (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "signedIn",
        accessToken: "e2e-google-token",
        expiresIn: 600,
        account: sampleAccount,
      }),
    }),
  );

  await page.reload();
  await page.getByRole("button", { name: /tiếp tục với google/i }).click();
  await expect(page).toHaveURL(/\/account$/);
});

test("handles Google contactEmailRequired, reload proof renewal, and OTP activation", async ({
  page,
}) => {
  let hasSession = false;
  await installGoogleStub(page, "credential");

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
        accessToken: "e2e-google-verified",
        expiresIn: 600,
        account: sampleAccount,
      }),
    });
  });

  await page.route("**/accounts/session/google/attempts", (route) =>
    route.fulfill({
      status: 201,
      contentType: "application/json",
      body: JSON.stringify({
        attemptRef: "e2e-att-2",
        nonce: "e2e-nonce-2",
        expiresAt: "2030-01-01T00:05:00Z",
      }),
    }),
  );

  let sessionCalls = 0;
  await page.route("**/accounts/session/google", (route) => {
    sessionCalls += 1;
    if (sessionCalls === 1) {
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          outcome: "contactEmailRequired",
          continuationToken: "e2e-cont-email",
          expiresAt: "2030-01-01T00:05:00Z",
        }),
      });
    }
    return route.fulfill({
      status: 202,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "verificationRequired",
        registrationRef: "e2e-reg-google",
        delivery: "queued",
        expiresAt: "2030-01-01T00:10:00Z",
        resendAvailableAt: "2030-01-01T00:01:00Z",
        continuationToken: "e2e-cont-verify-renewed",
        continuationExpiresAt: "2030-01-01T00:10:00Z",
      }),
    });
  });

  await page.route("**/accounts/session/google/contact-email", (route) =>
    route.fulfill({
      status: 202,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "verificationRequired",
        registrationRef: "e2e-reg-google",
        delivery: "queued",
        expiresAt: "2030-01-01T00:10:00Z",
        resendAvailableAt: "2030-01-01T00:01:00Z",
        continuationToken: "example-e2e-verify-proof",
        continuationExpiresAt: "2030-01-01T00:10:00Z",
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
        accessToken: "e2e-google-verified",
        expiresIn: 600,
        account: sampleAccount,
      }),
    });
  });

  await page.goto("/register");
  await page.getByRole("button", { name: /tiếp tục với google/i }).click();
  await expect(page).toHaveURL(/\/google\/contact-email$/);

  await page.getByRole("textbox", { name: "Email" }).fill("linh@example.test");
  await page.getByRole("button", { name: /tiếp tục/i }).click();
  await expect(page).toHaveURL(/\/register\/verify$/);

  // Reload clears in-memory continuation -> requires Google proof renewal
  await page.reload();
  await expect(
    page.getByRole("button", { name: /xác thực lại với google/i }),
  ).toBeVisible();
  await page.getByRole("button", { name: /xác thực lại với google/i }).click();

  await page.getByLabel(/mã xác thực/i).fill("123456");
  await page.getByRole("button", { name: /xác thực và tiếp tục/i }).click();
  await expect(page).toHaveURL(/\/account$/);
});

test("handles Google existingSignInRequired linking flow and passes axe checks", async ({
  page,
}) => {
  await installGoogleStub(page, "credential");
  await mockUnauthenticatedBoot(page);

  await page.route("**/accounts/session/google/attempts", (route) =>
    route.fulfill({
      status: 201,
      contentType: "application/json",
      body: JSON.stringify({
        attemptRef: "e2e-att-3",
        nonce: "e2e-nonce-3",
        expiresAt: "2030-01-01T00:05:00Z",
      }),
    }),
  );

  await page.route("**/accounts/session/google", (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "existingSignInRequired",
        continuationToken: "e2e-cont-link",
        expiresAt: "2030-01-01T00:05:00Z",
      }),
    }),
  );

  await page.route("**/accounts/session", (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "signedIn",
        accessToken: "e2e-pw-token",
        expiresIn: 600,
        account: sampleAccount,
      }),
    }),
  );

  await page.route("**/accounts/me/google-identity", (route) =>
    route.fulfill({ status: 204 }),
  );

  await page.setViewportSize({ width: 320, height: 720 });
  await page.goto("/signin");
  const signInAxe = await new AxeBuilder({ page }).analyze();
  expect(signInAxe.violations).toEqual([]);

  await page.getByRole("button", { name: /tiếp tục với google/i }).click();
  await expect(page).toHaveURL(/\/google\/link$/);

  const linkAxe = await new AxeBuilder({ page }).analyze();
  expect(linkAxe.violations).toEqual([]);

  await page.getByRole("button", { name: /đăng nhập để liên kết/i }).click();
  await expect(page).toHaveURL(/\/signin$/);
  await expect(
    page.getByText(/đăng nhập bằng mật khẩu để hoàn tất liên kết/i),
  ).toBeVisible();

  await page.getByRole("textbox", { name: "Email" }).fill("linh@example.test");
  await page.locator('input[type="password"]').fill("Example1!");
  await page.getByRole("button", { name: "Đăng nhập" }).click();

  await expect(page).toHaveURL(/\/account$/);
  await expect(page.getByText(/google đã được liên kết/i)).toBeVisible();
});
