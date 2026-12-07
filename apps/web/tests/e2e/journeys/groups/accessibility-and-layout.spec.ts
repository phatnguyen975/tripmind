import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import {
  expectNoOverflow,
  setPreferences,
} from "../../support/browserChecks.js";
import {
  groupsApi,
  MemberSessions,
  prepareGroup,
  seedAccount,
  type SyntheticAccount,
} from "../support/travelGroups.js";

const WIDTHS = [320, 390, 768, 1024, 1440] as const;

const COPY = {
  vi: {
    create: "Tạo nhóm",
    changeBudget: "Đổi ngân sách",
    setCap: "Đặt giới hạn",
    replaceLink: "Tạo link mới",
    issueSubmit: "Tạo link",
    revokeLink: "Thu hồi link",
    cancel: "Hủy",
    joinSubmit: "Tham gia nhóm",
  },
  en: {
    create: "Create group",
    changeBudget: "Change budget",
    setCap: "Set cap",
    replaceLink: "Create a new link",
    issueSubmit: "Create link",
    revokeLink: "Revoke link",
    cancel: "Cancel",
    joinSubmit: "Join group",
  },
} as const;

/** Fails on any WCAG 2.0–2.2 A or AA violation, whatever its impact. */
async function expectNoViolations(page: Page, state: string) {
  const results = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  expect(
    results.violations.map((v) => ({
      id: v.id,
      impact: v.impact,
      nodes: v.nodes.map((n) => n.target),
    })),
    state,
  ).toEqual([]);
}

/** A group with Linh organizing, Minh and An as members, limits and a live link. */
async function prepareLimitedGroup(
  linh: SyntheticAccount,
  minh: SyntheticAccount,
  an: SyntheticAccount,
) {
  const { groupId, tokens } = await prepareGroup("Saigon Weekend", linh, [
    minh,
    an,
  ]);
  const linhToken = tokens.get(linh.accountId) ?? "";
  await groupsApi(linhToken, "PATCH", `/groups/${groupId}`, {
    groupBudgetVnd: 3000000,
  });
  await groupsApi(
    tokens.get(minh.accountId) ?? "",
    "PUT",
    `/groups/${groupId}/my-cap`,
    {
      personalCapVnd: 800000,
    },
  );
  const issued = await groupsApi<{ token: string }>(
    linhToken,
    "POST",
    `/groups/${groupId}/invitation`,
  );
  return { groupId, invitationToken: issued.body.token };
}

test.describe("Travel Groups accessibility, localization and layout on the live stack (FEAT-003-T09.6)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    test(`T09.6-AC-01: axe reports no violation on every group page and dialog in ${locale} ${theme}`, async () => {
      test.setTimeout(90_000);
      const text = COPY[locale];
      const [linh, minh, an, bao] = await Promise.all([
        seedAccount("Linh"),
        seedAccount("Minh"),
        seedAccount("An"),
        seedAccount("Bao"),
      ]);
      const { groupId, invitationToken } = await prepareLimitedGroup(
        linh,
        minh,
        an,
      );
      const { page } = await sessions.open(linh);
      await setPreferences(page, locale, theme);

      await page.goto("/groups");
      await expect(
        page.getByRole("link", { name: "Saigon Weekend" }),
      ).toBeVisible();
      await expectNoViolations(page, "groups list");
      await page.getByRole("button", { name: text.create }).click();
      await expect(page.getByRole("dialog")).toBeVisible();
      await expectNoViolations(page, "create dialog");
      await page.keyboard.press("Escape");

      await page.goto(`/groups/${groupId}`);
      await expect(page.getByText(/3[.,]000[.,]000/).first()).toBeVisible();
      await expectNoViolations(page, "organizer group page with trip card");
      for (const [trigger, state] of [
        [text.changeBudget, "budget dialog"],
        [text.setCap, "cap dialog"],
        [text.replaceLink, "issue dialog"],
        [text.revokeLink, "revoke dialog"],
      ] as const) {
        await page.getByRole("button", { name: trigger }).click();
        await expect(page.getByRole("dialog")).toBeVisible();
        await expectNoViolations(page, state);
        await page.keyboard.press("Escape");
        await expect(page.getByRole("dialog")).toBeHidden();
      }

      const invitee = await sessions.open(bao);
      await setPreferences(invitee.page, locale, theme);
      await invitee.page.goto(`/join#${invitationToken}`);
      await expect(
        invitee.page.getByRole("button", { name: text.joinSubmit }),
      ).toBeVisible();
      await expectNoViolations(invitee.page, "join preview");
    });
  }

  test("T09.6-AC-02: the list, group and /join pages reflow, the issue dialog scrolls and reduced motion zeroes the motion token", async () => {
    test.setTimeout(90_000);
    const [linh, minh, an, bao] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
      seedAccount("An"),
      seedAccount("Bao"),
    ]);
    const { groupId, invitationToken } = await prepareLimitedGroup(
      linh,
      minh,
      an,
    );
    const { page } = await sessions.open(linh, { reducedMotion: "reduce" });
    const invitee = await sessions.open(bao);
    await invitee.page.goto(`/join#${invitationToken}`);
    await expect(
      invitee.page.getByRole("button", { name: "Tham gia nhóm" }),
    ).toBeVisible();

    for (const [target, path] of [
      [page, "/groups"],
      [page, `/groups/${groupId}`],
      [invitee.page, null],
    ] as const) {
      if (path) await target.goto(path);
      for (const width of WIDTHS) {
        await target.setViewportSize({ width, height: 800 });
        await expectNoOverflow(target);
      }
    }

    await page.setViewportSize({ width: 320, height: 480 });
    await page.addStyleTag({ content: "html { font-size: 32px !important; }" });
    await expectNoOverflow(page);
    await page.getByRole("button", { name: "Tạo link mới" }).click();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toBeVisible();
    await expectNoOverflow(page);
    const scrolls = await dialog.evaluate((element) => {
      const scroller = [element, ...element.querySelectorAll("*")].find(
        (node) =>
          node.scrollHeight > node.clientHeight + 1 &&
          ["auto", "scroll"].includes(getComputedStyle(node).overflowY),
      );
      return Boolean(scroller);
    });
    expect(scrolls).toBe(true);
    const submit = dialog.getByRole("button", { name: "Tạo link" });
    await submit.scrollIntoViewIfNeeded();
    await expect(submit).toBeInViewport();

    // The groups pages render no spinner, so check the shared motion token,
    // with the default preference as a positive control.
    const motionToken = () =>
      page.evaluate(() =>
        getComputedStyle(document.documentElement)
          .getPropertyValue("--motion")
          .trim(),
      );
    expect(await motionToken()).toBe("0ms");
    await page.emulateMedia({ reducedMotion: "no-preference" });
    expect(await motionToken()).toBe("160ms");
  });

  test("T09.6-AC-03: focus moves predictably and live regions announce saved caps and copied links", async () => {
    test.setTimeout(90_000);
    const [linh, minh, an] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
      seedAccount("An"),
    ]);
    const { groupId, tokens } = await prepareGroup("Saigon Weekend", linh, [
      minh,
      an,
    ]);
    const linhToken = tokens.get(linh.accountId) ?? "";
    for (let i = 1; i <= 20; i++) {
      await groupsApi(linhToken, "POST", "/groups", { name: `Trip ${i}` });
    }
    const { page } = await sessions.open(linh, {
      permissions: ["clipboard-read", "clipboard-write"],
    });

    // Show more moves focus to the first appended card.
    await page.goto("/groups");
    const cards = page.getByRole("main").getByRole("link", {
      name: /^(Saigon Weekend|Trip \d+)$/,
    });
    await expect(cards).toHaveCount(20);
    await page.getByRole("button", { name: "Xem thêm" }).press("Enter");
    await expect(cards).toHaveCount(21);
    await expect(cards.nth(20)).toBeFocused();
    await expect(
      page
        .locator('[aria-live="polite"]')
        .filter({ hasText: "Đã tải thêm 1 nhóm." }),
    ).toHaveCount(1);

    // A dialog focuses its first field and Escape returns to the trigger.
    const create = page.getByRole("button", { name: "Tạo nhóm" });
    await create.press("Enter");
    await expect(
      page.getByRole("dialog").getByRole("textbox", { name: "Tên nhóm" }),
    ).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(create).toBeFocused();

    // Issue, copy and announce; revoke opens on Cancel.
    await page.goto(`/groups/${groupId}`);
    const issue = page.getByRole("button", { name: "Tạo link mới" });
    await issue.press("Enter");
    const dialog = page.getByRole("dialog");
    await dialog.getByRole("button", { name: "Tạo link" }).click();
    await dialog.getByRole("button", { name: "Sao chép link" }).click();
    await expect(
      page
        .locator('[aria-live="polite"]')
        .filter({ hasText: "Đã sao chép link." }),
    ).toHaveCount(1);
    await dialog.getByRole("button", { name: "Xong" }).click();

    const revoke = page.getByRole("button", { name: "Thu hồi link" });
    await revoke.press("Enter");
    await expect(
      page.getByRole("dialog").getByRole("button", { name: "Hủy" }),
    ).toBeFocused();
    await page.keyboard.press("Escape");
    await expect(revoke).toBeFocused();

    // Saving a cap returns focus to its control and announces the amount.
    const setCap = page.getByRole("button", { name: "Đặt giới hạn" });
    await setCap.press("Enter");
    const field = page
      .getByRole("dialog")
      .getByRole("textbox", { name: "Số tiền (₫)" });
    await expect(field).toBeFocused();
    await page.keyboard.type("900000");
    await page.keyboard.press("Enter");
    await expect(
      page.getByRole("button", { name: "Đổi giới hạn" }),
    ).toBeFocused();
    await expect(
      page
        .locator('[aria-live="polite"]')
        .filter({ hasText: /^Đã lưu giới hạn cá nhân 900\.000\s₫\.$/ }),
    ).toHaveCount(1);
  });
});
