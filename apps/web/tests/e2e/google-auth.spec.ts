import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { expectNoOverflow, setPreferences } from "./support/browserChecks.js";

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
          renderButton: (host: HTMLElement) => {
            const button = document.createElement("button");
            button.type = "button";
            button.textContent = "Tiếp tục bằng Google";
            const callback = savedCallback;
            button.onclick = () => {
              if (stubMode === "credential") {
                callback?.({ credential: "e2e-google-id-token" });
                return;
              }
              const chooser = document.createElement("dialog");
              chooser.setAttribute("aria-label", "Choose a Google Account");
              const close = document.createElement("button");
              close.textContent = "Close Google dialog";
              close.onclick = () => chooser.close();
              const select = document.createElement("button");
              select.textContent = "Choose test Google account";
              select.onclick = () => {
                chooser.close();
                callback?.({ credential: "e2e-google-id-token" });
              };
              chooser.append(close, select);
              chooser.addEventListener("close", () => chooser.remove());
              document.body.append(chooser);
              chooser.showModal();
            };
            host.append(button);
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

test("keeps the Google loading status accessible while the SDK is pending", async ({
  page,
}) => {
  await mockUnauthenticatedBoot(page);
  let finishSdkLoad!: () => void;
  const sdkLoad = new Promise<void>((resolve) => {
    finishSdkLoad = resolve;
  });
  await page.route(
    /^https:\/\/accounts\.google\.com\/gsi\/client\?/,
    async (route) => {
      await sdkLoad;
      await route.abort();
    },
  );
  try {
    await page.setViewportSize({ width: 320, height: 720 });
    await page.goto("/signin", { waitUntil: "domcontentloaded" });
    const status = page.getByRole("status").filter({ hasText: /Google/i });
    await expect(status).toBeVisible();
    await expectNoOverflow(page);
    const results = await new AxeBuilder({ page }).analyze();
    expect(results.violations).toEqual([]);
  } finally {
    finishSdkLoad();
  }
  await expect(
    page.getByRole("button", { name: "Tiếp tục bằng Google" }),
  ).toBeEnabled();
});

test("matches the Google button language, width and theme to the sign-in page", async ({
  page,
}) => {
  const pageErrors: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  await page.setViewportSize({ width: 320, height: 800 });
  await setPreferences(page, "vi", "light");
  await mockUnauthenticatedBoot(page);
  await page.route("**/accounts/session/google/attempts", (route) =>
    route.fulfill({
      status: 201,
      json: {
        attemptRef: "e2e-locale-attempt",
        nonce: "e2e-locale-nonce",
        expiresAt: new Date(Date.now() + 300_000).toISOString(),
      },
    }),
  );
  const scriptLocales: string[] = [];
  await page.route(
    /^https:\/\/accounts\.google\.com\/gsi\/client\?/,
    (route) => {
      const scriptLocale = new URL(route.request().url()).searchParams.get(
        "hl",
      );
      scriptLocales.push(scriptLocale ?? "");
      return route.fulfill({
        contentType: "application/javascript",
        body: `
        window.google = { accounts: { id: {
          initialize() {},
          renderButton(host, options) {
            const button = document.createElement("button");
            const locale = ${JSON.stringify(scriptLocale)};
            button.textContent = locale === "vi" ? "Tiếp tục bằng Google" : "Continue with Google";
            button.dataset.locale = options.locale;
            button.dataset.theme = options.theme;
            button.dataset.variant = options.type;
            const width = options.type === "icon" ? 40 : Math.max(200, Number(options.width));
            button.style.width = width + "px";
            host.append(button);
          }
        } } };
      `,
      });
    },
  );

  await page.goto("/signin");
  const vietnamese = page.getByRole("button", { name: "Tiếp tục bằng Google" });
  await expect(vietnamese).toHaveAttribute("data-locale", "vi");
  await expect(vietnamese).toHaveAttribute("data-theme", "outline");
  const narrowWidth = (await vietnamese.boundingBox())!.width;
  expect(narrowWidth).toBeGreaterThan(200);
  expect(narrowWidth).toBeLessThan(320);
  const form = page.locator("form").filter({ has: vietnamese });
  expect(narrowWidth).toBe((await form.boundingBox())!.width);
  await expectNoOverflow(page);

  const signInForm = page.locator("form").filter({
    has: page.locator('button[type="submit"]'),
  });
  await signInForm.evaluate((node) => {
    node.style.width = "160px";
  });
  await expect(vietnamese).toHaveAttribute("data-variant", "icon");
  await expect(vietnamese).toHaveCSS("width", "40px");
  await expectNoOverflow(page);
  await signInForm.evaluate((node) => {
    node.style.removeProperty("width");
  });
  await expect(vietnamese).toHaveAttribute("data-variant", "standard");

  await page.setViewportSize({ width: 1280, height: 800 });
  const submitButton = signInForm.locator('button[type="submit"]');
  await expect
    .poll(async () => {
      const [googleBox, submitBox] = await Promise.all([
        vietnamese.boundingBox(),
        submitButton.boundingBox(),
      ]);
      if (!googleBox || !submitBox) return -1;
      return Math.abs(
        Math.round(googleBox.width) - Math.round(submitBox.width),
      );
    })
    .toBeLessThanOrEqual(1);
  const desktopGoogleBox = (await vietnamese.boundingBox())!;
  expect(desktopGoogleBox.width).toBeGreaterThanOrEqual(360);
  expect(desktopGoogleBox.width).toBeLessThanOrEqual(400);

  const authIntro = page.locator("main section").first();
  const authPanel = page.locator('main [aria-labelledby="screen-title"]');
  const [introBox, panelBox] = await Promise.all([
    authIntro.boundingBox(),
    authPanel.boundingBox(),
  ]);
  expect(panelBox!.width).toBeLessThanOrEqual(464);
  expect(panelBox!.x - (introBox!.x + introBox!.width)).toBeGreaterThanOrEqual(
    96,
  );

  await page.setViewportSize({ width: 1024, height: 800 });
  const [lgIntroBox, lgPanelBox] = await Promise.all([
    authIntro.boundingBox(),
    authPanel.boundingBox(),
  ]);
  expect(
    lgPanelBox!.x - (lgIntroBox!.x + lgIntroBox!.width),
  ).toBeGreaterThanOrEqual(64);

  await page.setViewportSize({ width: 1280, height: 800 });
  await signInForm.evaluate((node) => {
    node.style.width = "500px";
  });
  await expect(vietnamese).toHaveCSS("width", "400px");
  await signInForm.evaluate((node) => {
    node.style.removeProperty("width");
  });
  await page.getByRole("combobox", { name: /Ngôn ngữ/ }).click();
  await page.getByRole("option", { name: "English" }).click();
  const english = page.getByRole("button", { name: "Continue with Google" });
  await expect(english).toHaveAttribute("data-locale", "en");

  await page.getByRole("combobox", { name: /Theme/ }).click();
  await page.getByRole("option", { name: "Dark" }).click();
  await expect(english).toHaveAttribute("data-theme", "outline_dark");
  await page.getByRole("combobox", { name: /Language/ }).click();
  await page.getByRole("option", { name: "Tiếng Việt" }).click();
  await expect(vietnamese).toHaveAttribute("data-locale", "vi");
  await expect(vietnamese).toHaveAttribute("data-theme", "outline_dark");
  await expect(vietnamese.locator("..")).toHaveCSS("overflow", "visible");
  await expect(vietnamese.locator("..")).toHaveCSS("color-scheme", "light");
  await vietnamese.hover();
  await expect(vietnamese.locator("..")).not.toHaveCSS("box-shadow", "none");
  expect(scriptLocales).toEqual(["vi", "en", "vi"]);
  expect(pageErrors).toEqual([]);
});

test("does not clip Google's wider button iframe on desktop or 320px", async ({
  page,
}) => {
  await mockUnauthenticatedBoot(page);
  await page.route("**/accounts/session/google/attempts", (route) =>
    route.fulfill({
      status: 201,
      json: {
        attemptRef: "e2e-iframe-attempt",
        nonce: "e2e-iframe-nonce",
        expiresAt: new Date(Date.now() + 300_000).toISOString(),
      },
    }),
  );
  await page.route(/^https:\/\/accounts\.google\.com\/gsi\/client\?/, (route) =>
    route.fulfill({
      contentType: "application/javascript",
      body: `
        window.google = { accounts: { id: {
          initialize() {},
          renderButton(host, options) {
            const wrapper = document.createElement("div");
            wrapper.style.position = "relative";
            const requestedWidth = Math.max(200, Number(options.width));
            const iframe = document.createElement("iframe");
            iframe.title = "Continue with Google";
            iframe.dataset.requestedWidth = String(requestedWidth);
            iframe.style.display = "block";
            iframe.style.position = "relative";
            iframe.style.height = "44px";
            iframe.style.width = (requestedWidth + 20) + "px";
            iframe.style.border = "0px";
            iframe.style.margin = "-2px -10px";
            wrapper.append(iframe);
            host.append(wrapper);
          }
        } } };
      `,
    }),
  );

  for (const width of [1280, 320]) {
    await page.setViewportSize({ width, height: 800 });
    await page.goto("/signin");

    const iframe = page.locator('iframe[title="Continue with Google"]');
    await expect(iframe).toBeVisible();
    const requestedWidth = Number(
      await iframe.getAttribute("data-requested-width"),
    );
    const iframeBox = (await iframe.boundingBox())!;
    expect(Math.round(iframeBox.width)).toBe(requestedWidth + 20);
    await expectNoOverflow(page);
  }
});

test("keeps Google's FedCM button inside the form on narrow mobile viewports", async ({
  page,
}) => {
  await mockUnauthenticatedBoot(page);
  await page.route("**/accounts/session/google/attempts", (route) =>
    route.fulfill({
      status: 201,
      json: {
        attemptRef: "e2e-fedcm-narrow",
        nonce: "e2e-fedcm-nonce",
        expiresAt: new Date(Date.now() + 300_000).toISOString(),
      },
    }),
  );
  await page.route(/^https:\/\/accounts\.google\.com\/gsi\/client\?/, (route) =>
    route.fulfill({
      contentType: "application/javascript",
      body: `
        window.google = { accounts: { id: {
          initialize() {},
          renderButton(host, options) {
            const button = document.createElement("div");
            button.setAttribute("role", "button");
            button.style.height = "40px";
            button.style.whiteSpace = "nowrap";
            if (options.type === "icon") {
              button.style.width = "40px";
              button.textContent = "G";
            } else {
              const label = options.text === "signin_with"
                ? "Đăng nhập bằng Google"
                : "Tiếp tục sử dụng dịch vụ bằng Google";
              button.textContent = label;
              button.style.width = Number(options.width) + "px";
              button.style.minWidth = "min-content";
              button.style.padding = "0 16px";
            }
            host.append(button);
          }
        } } };
      `,
    }),
  );

  for (const width of [320, 360]) {
    await page.setViewportSize({ width, height: 800 });
    await page.goto("/signin");

    const googleButton = page.locator('form [role="button"]');
    const form = page.locator("form");
    await expect(googleButton).toBeVisible();
    const [buttonBox, formBox] = await Promise.all([
      googleButton.boundingBox(),
      form.boundingBox(),
    ]);
    expect(buttonBox!.x + buttonBox!.width).toBeLessThanOrEqual(
      formBox!.x + formBox!.width + 1,
    );
    await expectNoOverflow(page);
  }
});

test("reopens the Google account chooser after dismissal without reloading", async ({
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
        expiresAt: new Date(Date.now() + 300_000).toISOString(),
      }),
    }),
  );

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

  await page.goto("/signin");
  const googleButton = page.getByRole("button", {
    name: /tiếp tục bằng google/i,
  });
  const chooser = page.getByRole("dialog", { name: "Choose a Google Account" });
  await googleButton.click();
  await expect(chooser).toBeVisible();
  await chooser.getByRole("button", { name: "Close Google dialog" }).click();
  await expect(chooser).toBeHidden();
  await expect(page).toHaveURL(/\/signin$/);

  await googleButton.click();
  await expect(chooser).toBeVisible();
  const exchanged = page.waitForRequest(
    (request) =>
      request.method() === "POST" &&
      request.url().endsWith("/accounts/session/google"),
  );
  await chooser
    .getByRole("button", { name: "Choose test Google account" })
    .click();
  expect((await exchanged).postDataJSON()).toEqual({
    attemptRef: "e2e-att-1",
    idToken: "e2e-google-id-token",
  });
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
        expiresAt: new Date(Date.now() + 300_000).toISOString(),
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

  await page.getByRole("button", { name: /tiếp tục bằng google/i }).click();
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
