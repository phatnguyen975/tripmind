import { expect, test, type Page } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.js";
import {
  groupApiUrls,
  groupDetails,
  groupId,
  joinToken,
  mockGroupDetails,
  mockTripParticipants,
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
          renderButton: (host: HTMLElement) => {
            const button = document.createElement("button");
            button.type = "button";
            button.textContent = "Tiếp tục bằng Google";
            button.onclick = () =>
              savedCallback?.({ credential: "e2e-google-id-token" });
            host.append(button);
          },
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
        expiresAt: new Date(Date.now() + 300_000).toISOString(),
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
  await page.getByRole("button", { name: /tiếp tục bằng google/i }).click();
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

const preview = { groupName: "Saigon Weekend", memberCount: 3 };

for (const [locale, theme, prompt, join, joined] of [
  [
    "vi",
    "light",
    "Tham gia Saigon Weekend?",
    "Tham gia nhóm",
    "Bạn đã tham gia Saigon Weekend.",
  ],
  [
    "en",
    "dark",
    "Join Saigon Weekend?",
    "Join group",
    "You joined Saigon Weekend.",
  ],
] as const) {
  test(`an invitee previews the group, joins with the keyboard and leaves no invitation behind in ${locale} ${theme}`, async ({
    page,
  }) => {
    await setPreferences(page, locale, theme);
    await mockSignedInMember(page);
    const urls = recordRequestUrls(page);
    const previews: unknown[] = [];
    const accepts: unknown[] = [];
    await page.route("**/group-invitations/preview", (route) => {
      previews.push(route.request().postDataJSON());
      return route.fulfill({ json: preview });
    });
    await page.route("**/group-invitations/acceptance", (route) => {
      accepts.push(route.request().postDataJSON());
      return route.fulfill({
        status: 201,
        headers: { Location: `/groups/${groupId}` },
        json: {
          ...groupDetails(
            { groupBudgetVnd: 4000000, myCapVnd: null, effectiveCapVnd: null },
            false,
          ),
          name: "Saigon Weekend",
        },
      });
    });
    await mockGroupDetails(page, () => ({
      ...groupDetails(
        { groupBudgetVnd: 4000000, myCapVnd: null, effectiveCapVnd: null },
        false,
      ),
      name: "Saigon Weekend",
    }));
    await mockTripParticipants(page);
    await page.goto(`/join#${joinToken}`);
    const title = page.getByRole("heading", { level: 1, name: prompt });
    await expect(title).toBeVisible();
    await expect(title).toBeFocused();
    expect(previews).toEqual([{ token: joinToken }]);
    expect(accepts).toEqual([]);
    for (const width of [320, 1280]) {
      await page.setViewportSize({ width, height: 800 });
      await expectNoOverflow(page);
    }
    await expectNoSeriousViolations(page);
    const button = page.getByRole("button", { name: join });
    await page.keyboard.press("Tab");
    await expect(button).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page).toHaveURL(new RegExp(`/groups/${groupId}$`));
    await expect(page.getByText(joined).first()).toBeVisible();
    await expect(
      page.getByRole("heading", { level: 1, name: "Saigon Weekend" }),
    ).toBeFocused();
    expect(accepts).toEqual([{ token: joinToken }]);
    expect(
      await page.evaluate(() =>
        sessionStorage.getItem("tripmind-pending-invitation"),
      ),
    ).toBeNull();
    expect(urls.filter((url) => url.includes(joinToken))).toEqual([]);
  });
}

test("a hash-only navigation to a second link previews the new group and joins with the new token", async ({
  page,
}) => {
  const secondToken = "second-invitation-token-111111111111111111";
  await setPreferences(page, "en", "light");
  await mockSignedInMember(page);
  const urls = recordRequestUrls(page);
  const previews: unknown[] = [];
  const accepts: unknown[] = [];
  await page.route("**/group-invitations/preview", (route) => {
    const body = route.request().postDataJSON() as { token: string };
    previews.push(body);
    return route.fulfill({
      json:
        body.token === secondToken
          ? { groupName: "Ăn đêm Quận 4", memberCount: 5 }
          : preview,
    });
  });
  await page.route("**/group-invitations/acceptance", (route) => {
    accepts.push(route.request().postDataJSON());
    return route.fulfill({
      status: 201,
      headers: { Location: `/groups/${groupId}` },
      json: {
        ...groupDetails(
          { groupBudgetVnd: 4000000, myCapVnd: null, effectiveCapVnd: null },
          false,
        ),
        name: "Ăn đêm Quận 4",
      },
    });
  });
  await mockGroupDetails(page, () => ({
    ...groupDetails(
      { groupBudgetVnd: 4000000, myCapVnd: null, effectiveCapVnd: null },
      false,
    ),
    name: "Ăn đêm Quận 4",
  }));
  await mockTripParticipants(page);
  await page.goto(`/join#${joinToken}`);
  await expect(
    page.getByRole("heading", { level: 1, name: "Join Saigon Weekend?" }),
  ).toBeVisible();

  await page.evaluate((token) => {
    window.location.hash = token;
  }, secondToken);
  await expect(
    page.getByRole("heading", { level: 1, name: "Join Ăn đêm Quận 4?" }),
  ).toBeVisible();
  await expect(page.getByText("Saigon Weekend")).toHaveCount(0);
  await expect(page).toHaveURL(/\/join$/);
  expect(page.url()).not.toContain("#");
  expect(previews).toEqual([{ token: joinToken }, { token: secondToken }]);

  await page.getByRole("button", { name: "Join group" }).click();
  await expect(page).toHaveURL(new RegExp(`/groups/${groupId}$`));
  expect(accepts).toEqual([{ token: secondToken }]);
  expect(
    urls.filter((url) => url.includes(joinToken) || url.includes(secondToken)),
  ).toEqual([]);
});

const problem = (type: string, status: number) => ({
  status,
  contentType: "application/problem+json",
  headers: (status === 429
    ? {
        "Retry-After": "30",
        // The API exposes it to the web origin, as origin.go does.
        "Access-Control-Expose-Headers": "Retry-After",
      }
    : {}) as Record<string, string>,
  json: {
    type: `urn:tripmind:problem:${type}`,
    title: "Problem",
    status,
    detail: "Problem",
  },
});

for (const [locale, theme, states] of [
  [
    "vi",
    "light",
    [
      ["unusable", "Không dùng được link mời này"],
      ["full", "Nhóm đã đủ người"],
      ["rateLimited", "Bạn đã thử quá nhiều lần"],
    ],
  ],
  [
    "en",
    "dark",
    [
      ["unusable", "This invitation link can't be used"],
      ["full", "This group is full"],
      ["rateLimited", "Too many attempts"],
    ],
  ],
] as const) {
  for (const [state, heading] of states) {
    test(`the ${state} state focuses its heading, sets the title and passes axe in ${locale} ${theme}`, async ({
      page,
    }) => {
      await setPreferences(page, locale, theme);
      await mockSignedInMember(page);
      const urls = recordRequestUrls(page);
      await page.route("**/group-invitations/preview", (route) =>
        route.fulfill(
          state === "unusable"
            ? problem("invitation-unusable", 404)
            : state === "rateLimited"
              ? problem("rate-limited", 429)
              : { json: { groupName: "Saigon Weekend", memberCount: 20 } },
        ),
      );
      await page.route("**/group-invitations/acceptance", (route) =>
        route.fulfill(problem("group-full", 409)),
      );
      await page.goto(`/join#${joinToken}`);
      if (state === "full") {
        await page
          .getByRole("button", {
            name: locale === "vi" ? "Tham gia nhóm" : "Join group",
          })
          .click();
      }
      const title = page.getByRole("heading", { level: 1, name: heading });
      await expect(title).toBeVisible();
      await expect(title).toBeFocused();
      await expect(page).toHaveTitle(`${heading} · TripMind`);
      if (state === "rateLimited")
        await expect(
          page.getByText(
            locale === "vi"
              ? "Hãy thử lại sau 30 giây."
              : "Try again in 30 seconds.",
          ),
        ).toBeVisible();
      expect(urls.filter((url) => url.includes(joinToken))).toEqual([]);
      const stored = await page.evaluate(() =>
        sessionStorage.getItem("tripmind-pending-invitation"),
      );
      expect(stored).toBe(state === "rateLimited" ? joinToken : null);
      await page.setViewportSize({ width: 320, height: 800 });
      await expectNoOverflow(page);
      await expectNoSeriousViolations(page);
    });
  }
}
