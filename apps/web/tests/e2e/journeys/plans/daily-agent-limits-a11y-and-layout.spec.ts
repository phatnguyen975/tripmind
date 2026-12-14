import { expect, test, type Page } from "@playwright/test";
import {
  expectNoDialogOverflow,
  expectNoOverflow,
  expectNoViolations,
  type Locale,
  type Theme,
} from "../../support/browserChecks.js";
import {
  draftTurn,
  FREE_PLACES,
  openAgentSession,
  proposalTurn,
  queueModelTurns,
  resetModel,
  toolRoundTurn,
  waitForRunState,
} from "../support/agentHarness.js";
import { individualStartBody, tripDate } from "../support/planning.js";
import { apiAccessToken, seedAccount } from "../support/travelGroups.js";

const COMBINATIONS = [
  ["vi", "light"],
  ["vi", "dark"],
  ["en", "light"],
  ["en", "dark"],
] as const satisfies ReadonlyArray<readonly [Locale, Theme]>;

const WIDTHS = [320, 390, 768, 1024, 1440] as const;
const DESKTOP = { width: 1280, height: 800 };
const date = tripDate(3);

async function signIn(page: Page, email: string, password: string) {
  await page.goto("/signin");
  await page.getByLabel(/Email/i).fill(email);
  await page
    .getByRole("textbox", { name: /Mật khẩu|Password/i })
    .fill(password);
  await page.getByRole("button", { name: /Đăng nhập|Sign in/i }).click();
  await expect(page).not.toHaveURL(/\/signin/);
}

async function applyPreferences(page: Page, locale: Locale, theme: Theme) {
  await page.evaluate(
    ([nextLocale, nextTheme]) => {
      window.localStorage.setItem("tripmind-locale", nextLocale);
      window.localStorage.setItem("tripmind-theme", nextTheme);
    },
    [locale, theme],
  );
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("lang", locale);
  await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
}

async function checkSurface(page: Page, reach: () => Promise<void>) {
  for (const [locale, theme] of COMBINATIONS) {
    await page.setViewportSize(DESKTOP);
    await applyPreferences(page, locale, theme);
    await reach();
    await expectNoViolations(page);
    if (theme !== "light") continue;
    for (const width of WIDTHS) {
      await page.setViewportSize({ width, height: 800 });
      await expectNoOverflow(page);
      await expectNoDialogOverflow(page);
    }
    await page.setViewportSize({ width: 320, height: 800 });
    await page.addStyleTag({ content: "html { font-size: 200% }" });
    await expectNoOverflow(page);
    await expectNoDialogOverflow(page);
  }
}

test.describe("FEAT-008 TS-08 accessibility, localization, theme, and layout", () => {
  test.afterEach(async () => {
    await resetModel();
  });

  test("admin limits form, pause confirmation, and history pass axe and layout checks", async ({
    page,
  }) => {
    const admin = await seedAccount("A11y Admin", "admin");
    await signIn(page, admin.email, admin.password);
    await page.goto("/admin/agent-limits");

    // Seed one change so history table/cards are rendered.
    const individualCard = page.getByRole("region", {
      name: /Cá nhân|Individual/i,
    });
    await individualCard.getByRole("textbox").fill("4");
    await individualCard.getByRole("button", { name: /Lưu|Save/i }).click();
    await expect(individualCard.getByRole("status")).toContainText(/5\s*→\s*4/);

    await checkSurface(page, async () => {
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    });
  });

  test("agent allowance display and exhausted rejection pass axe and layout checks", async ({
    page,
  }) => {
    const admin = await seedAccount("A11y Quota Admin", "admin");
    await signIn(page, admin.email, admin.password);
    await page.goto("/admin/agent-limits");
    const individualCard = page.getByRole("region", {
      name: /Cá nhân|Individual/i,
    });
    await individualCard.getByRole("textbox").fill("1");
    await individualCard.getByRole("button", { name: /Lưu|Save/i }).click();
    await expect(individualCard.getByRole("status")).toContainText(/→\s*1/);

    const member = await seedAccount("A11y Member", "member");
    const memberCtx = await page.context().browser()!.newContext();
    const memberPage = await memberCtx.newPage();
    await signIn(memberPage, member.email, member.password);

    const token = await apiAccessToken(member);
    const sessionId = await openAgentSession(token, individualStartBody(date));
    await memberPage.goto(`/plans/${sessionId}`);

    await queueModelTurns(
      toolRoundTurn(["traveler-1"]),
      proposalTurn({
        date,
        travelers: ["traveler-1"],
        places: FREE_PLACES.slice(0, 6),
      }),
      draftTurn(date, ["traveler-1"]),
    );
    await memberPage
      .getByRole("button", { name: /^Tìm địa điểm|^Find places/i })
      .click();
    await waitForRunState(sessionId, "failed/invalidModelOutput");

    await checkSurface(memberPage, async () => {
      await expect(
        memberPage.getByText(/Hết lượt hôm nay|Used up today/i),
      ).toBeVisible();
    });

    await memberCtx.close();
  });
});
