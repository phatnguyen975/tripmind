import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";
import { MemberSessions, seedAccount } from "../support/travelGroups.js";

const viewports = [320, 390, 768, 1024, 1440] as const;

test.describe("Companion Matching Accessibility and Reflow (FEAT-015-T05.5)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("axe-core and responsive reflow across 320-1440px on /companions and /admin/member-reports", async () => {
    const member = await seedAccount("A11y Member", "member");
    const admin = await seedAccount("A11y Admin", "admin");

    const { page: memberPage } = await sessions.open(member);
    await memberPage.goto("/companions");
    for (const width of viewports) {
      await memberPage.setViewportSize({ width, height: 800 });
      const overflow = await memberPage.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      );
      expect(overflow).toBe(false);
    }
    const memberAxe = await new AxeBuilder({ page: memberPage })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(memberAxe.violations).toEqual([]);

    const { page: adminPage } = await sessions.open(admin);
    await adminPage.goto("/admin/member-reports");
    for (const width of viewports) {
      await adminPage.setViewportSize({ width, height: 800 });
      const overflow = await adminPage.evaluate(
        () => document.documentElement.scrollWidth > window.innerWidth,
      );
      expect(overflow).toBe(false);
    }
    const adminAxe = await new AxeBuilder({ page: adminPage })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(adminAxe.violations).toEqual([]);
  });
});
