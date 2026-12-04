import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page, type Route } from "@playwright/test";

const API_URL = "http://127.0.0.1:8080";
const ACCOUNT_ID = "94de09ab-2aa6-470e-a95b-b085983c7ff2";

type Role = "member" | "business" | "admin";

const accounts: Record<
  Role,
  { id: string; role: Role; displayName: string; avatarUrl: null }
> = {
  member: {
    id: ACCOUNT_ID,
    role: "member",
    displayName: "Linh",
    avatarUrl: null,
  },
  business: {
    id: "3a46a94f-4be8-4f38-9f8e-e7f2d77f3d30",
    role: "business",
    displayName: "Minh",
    avatarUrl: null,
  },
  admin: {
    id: "d1d4d8f5-2f2e-4f67-9b35-8a4f1c7b1c11",
    role: "admin",
    displayName: "An",
    avatarUrl: null,
  },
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

async function bootSession(page: Page, role: Role = "member") {
  await page.route(`${API_URL}/accounts/session/renewal`, (route) =>
    route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        outcome: "signedIn",
        accessToken: "e2e-session-token",
        expiresIn: 600,
        account: accounts[role],
      }),
    }),
  );
}

async function expectNoOverflow(page: Page) {
  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth > window.innerWidth,
  );
  expect(overflow).toBe(false);
}

function memberInterests(
  page: Page,
  options: {
    initial?: string[];
    onGet?: () => ReturnType<typeof problem> | null;
    onPut?: (body: {
      interestTags: string[];
    }) => ReturnType<typeof problem> | null;
  } = {},
) {
  let saved = options.initial ?? [];
  const putBodies: Array<{ interestTags: string[] }> = [];
  const gets: string[] = [];

  const getHandler = async (route: Route) => {
    gets.push(route.request().url());
    const failure = options.onGet?.();
    if (failure) return route.fulfill(failure);
    return route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ interestTags: saved }),
    });
  };

  const putHandler = async (route: Route) => {
    const body = route.request().postDataJSON() as { interestTags: string[] };
    putBodies.push(body);
    const failure = options.onPut?.(body);
    if (failure) return route.fulfill(failure);
    saved = body.interestTags;
    return route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ interestTags: saved }),
    });
  };

  void page.route(`${API_URL}/accounts/me/interests`, (route) =>
    route.request().method() === "PUT" ? putHandler(route) : getHandler(route),
  );

  return { putBodies, gets, saved: () => saved };
}

test("lets a member load, save, discard and clear private interests", async ({
  page,
}) => {
  await bootSession(page);
  const interests = memberInterests(page, { initial: ["architecture"] });

  await page.goto("/account");
  await page.getByRole("tab", { name: "Sở thích" }).click();

  await expect(page.getByText("architecture")).toBeVisible();
  await page.getByLabel(/Thêm sở thích/).fill("street food");
  await page.getByRole("button", { name: "Thêm" }).click();
  await expect(
    page.getByRole("status").filter({ hasText: "thay đổi chưa lưu" }),
  ).toBeVisible();

  await page.getByRole("button", { name: "Lưu thay đổi" }).click();
  await expect(page.getByText("Đã lưu sở thích.")).toBeVisible();
  expect(interests.putBodies.at(-1)).toEqual({
    interestTags: ["architecture", "street food"],
  });

  await page.reload();
  await page.getByRole("tab", { name: "Sở thích" }).click();
  await expect(page.getByText("street food")).toBeVisible();

  await page.getByRole("button", { name: "Xóa architecture" }).click();
  await page.getByRole("button", { name: "Hủy thay đổi" }).click();
  await expect(page.getByText("architecture")).toBeVisible();

  await page.getByRole("button", { name: "Xóa architecture" }).click();
  await page.getByRole("button", { name: "Xóa street food" }).click();
  await page.getByRole("button", { name: "Lưu thay đổi" }).click();

  await expect(page.getByText("Bạn chưa thêm sở thích nào.")).toBeVisible();
  expect(interests.putBodies.at(-1)).toEqual({ interestTags: [] });
  expect(interests.saved()).toEqual([]);
});

test("supports keyboard tab navigation and keeps an unsaved draft", async ({
  page,
}) => {
  await bootSession(page);
  memberInterests(page);

  await page.goto("/account");
  const accountTab = page.getByRole("tab", { name: "Thông tin tài khoản" });
  await accountTab.focus();
  await page.keyboard.press("ArrowDown");

  const interestsTab = page.getByRole("tab", { name: "Sở thích" });
  await expect(interestsTab).toBeFocused();
  await expect(interestsTab).toHaveAttribute("aria-selected", "true");

  await page.keyboard.press("Home");
  await expect(accountTab).toBeFocused();
  await page.keyboard.press("End");
  await expect(interestsTab).toBeFocused();

  await page.getByLabel(/Thêm sở thích/).fill("coffee");
  await page.getByRole("button", { name: "Thêm" }).click();
  await accountTab.click();
  await interestsTab.click();

  await expect(page.getByText("coffee")).toBeVisible();
  await expect(
    page.getByRole("status").filter({ hasText: "thay đổi chưa lưu" }),
  ).toBeVisible();
});

for (const role of ["business", "admin"] as const) {
  test(`does not expose interests to a ${role} account`, async ({ page }) => {
    await bootSession(page, role);

    let interestRequests = 0;
    await page.route(`${API_URL}/accounts/me/interests`, (route) => {
      interestRequests += 1;
      return route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ interestTags: ["architecture"] }),
      });
    });

    await page.goto("/account");
    await expect(
      page.getByRole("heading", { level: 1, name: "Tài khoản" }),
    ).toBeVisible();
    await expect(page.getByRole("tab", { name: "Sở thích" })).toHaveCount(0);
    expect(interestRequests).toBe(0);
  });
}

test("keeps the draft and maps a rejected save to the editor", async ({
  page,
}) => {
  await bootSession(page);
  memberInterests(page, {
    initial: ["architecture"],
    onPut: () =>
      problem(
        422,
        "urn:tripmind:problem:invalid-input",
        "Invalid request fields",
        "Correct the listed fields and try again.",
        [
          {
            pointer: "/interestTags/0",
            code: "invalid",
            message: "Enter a nonblank tag of at most 64 characters.",
          },
        ],
      ),
  });

  await page.goto("/account");
  await page.getByRole("tab", { name: "Sở thích" }).click();
  await page.getByLabel(/Thêm sở thích/).fill("food");
  await page.getByRole("button", { name: "Thêm" }).click();
  await page.getByRole("button", { name: "Lưu thay đổi" }).click();

  await expect(
    page.getByText("Enter a nonblank tag of at most 64 characters."),
  ).toBeVisible();
  await expect(page.getByLabel(/Thêm sở thích/)).toBeFocused();
  await expect(page.getByText("architecture")).toBeVisible();
  await expect(page.getByText("food")).toBeVisible();
});

for (const status of [401, 403] as const) {
  test(`shows an access failure without disclosing interests on ${status}`, async ({
    page,
  }) => {
    await bootSession(page);
    memberInterests(page, {
      onGet: () =>
        problem(
          status,
          "urn:tripmind:problem:access-denied",
          "Account is not eligible for this operation",
          "Your account cannot perform this action.",
        ),
    });

    await page.goto("/account");
    await page.getByRole("tab", { name: "Sở thích" }).click();

    await expect(
      page.getByText(/không thể xem hoặc chỉnh sửa sở thích/),
    ).toBeVisible();
    await expect(page.getByLabel(/Thêm sở thích/)).toHaveCount(0);
    await expect(
      page.getByRole("button", { name: "Lưu thay đổi" }),
    ).toHaveCount(0);
  });
}

test("keeps the draft and offers retry after a service failure", async ({
  page,
}) => {
  await bootSession(page);
  let puts = 0;
  memberInterests(page, {
    onPut: () => {
      puts += 1;
      if (puts > 1) return null;
      return problem(
        500,
        "urn:tripmind:problem:internal-error",
        "Internal error",
        "Try again.",
      );
    },
  });

  await page.goto("/account");
  await page.getByRole("tab", { name: "Sở thích" }).click();
  await page.getByLabel(/Thêm sở thích/).fill("architecture");
  await page.getByRole("button", { name: "Thêm" }).click();
  await page.getByRole("button", { name: "Lưu thay đổi" }).click();

  await expect(
    page.getByText("Không thể tải hoặc lưu sở thích. Vui lòng thử lại."),
  ).toBeVisible();
  await expect(page.getByText("architecture")).toBeVisible();

  await page.getByRole("button", { name: "Thử lại" }).click();
  await expect(page.getByText("Đã lưu sở thích.")).toBeVisible();
  expect(puts).toBe(2);
});

for (const width of [320, 1280]) {
  test(`passes Axe accessibility and layout checks for interest states at ${width}px`, async ({
    page,
  }) => {
    test.setTimeout(240_000);
    await bootSession(page);
    await page.emulateMedia({ reducedMotion: "reduce" });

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

        const copy =
          locale === "vi"
            ? {
                tab: "Sở thích",
                heading: "Sở thích của bạn",
                addLabel: /Thêm sở thích/,
                empty: "Bạn chưa thêm sở thích nào.",
                add: "Thêm",
              }
            : {
                tab: "Interests",
                heading: "Your interests",
                addLabel: /Add an interest/,
                empty: "You haven’t added any interests yet.",
                add: "Add",
              };

        await page.unroute(`${API_URL}/accounts/me/interests`);
        const interests = memberInterests(page, { initial: [] });
        await page.goto("/account");
        await page.getByRole("tab", { name: copy.tab }).click();
        await expect(page.getByText(copy.empty)).toBeVisible();
        await expectNoOverflow(page);
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual(
          [],
        );

        await page.getByLabel(copy.addLabel).fill("architecture");
        await page.getByRole("button", { name: copy.add }).click();
        await expect(page.getByText("architecture")).toBeVisible();
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual(
          [],
        );

        await page.getByRole("button", { name: copy.add }).click();
        expect((await new AxeBuilder({ page }).analyze()).violations).toEqual(
          [],
        );
        expect(interests.gets.length).toBeGreaterThan(0);

        await page.unroute(`${API_URL}/accounts/me/interests`);
        memberInterests(page, {
          onGet: () =>
            problem(
              403,
              "urn:tripmind:problem:access-denied",
              "Account is not eligible for this operation",
              "Your account cannot perform this action.",
            ),
        });
        await page.reload();
        await page.getByRole("tab", { name: copy.tab }).click();
        await expect(
          page.getByText(
            locale === "vi"
              ? /không thể xem hoặc chỉnh sửa sở thích/
              : /cannot view or edit interests/,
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
