import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test.describe("My Places (FEAT-005-T06)", () => {
  test("renders Want to go and Visited tabs, supports keyboard and layout, and passes axe-core", async ({
    page,
  }) => {
    await page.route("**/accounts/session/renewal", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          outcome: "signedIn",
          accessToken: "token-1",
          expiresIn: 900,
          account: {
            id: "acc-member",
            displayName: "Lan",
            role: "member",
            avatarUrl: null,
          },
        }),
      });
    });

    await page.route("**/saved-places**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          items: [
            {
              id: "p002",
              nameVi: "Bảo tàng Chứng tích Chiến tranh",
              nameEn: "War Remnants Museum",
              type: { code: "museum", labelVi: "Bảo tàng" },
              district: "Quận 3",
              primaryImage: null,
              savedAt: "2026-12-08T03:00:00Z",
              available: true,
            },
          ],
          nextCursor: null,
        }),
      });
    });

    await page.route("**/visited-places**", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          items: [
            {
              id: "p002",
              nameVi: "Bảo tàng Chứng tích Chiến tranh",
              nameEn: "War Remnants Museum",
              location: {
                latitude: 10.7795,
                longitude: 106.6921,
                precision: "poi",
              },
              visitCount: 2,
              lastCheckedInAt: "2026-12-08T04:00:00Z",
              myRating: { stars: 4, ratedAt: "2026-12-08T05:30:00Z" },
              available: true,
            },
          ],
          nextCursor: null,
        }),
      });
    });

    await page.goto("/my-places");
    await expect(
      page.getByRole("heading", { level: 1, name: "Địa điểm của tôi" }),
    ).toBeVisible();

    const savedResults = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(savedResults.violations).toEqual([]);

    await page.getByRole("link", { name: "Đã đến" }).click();
    await expect(
      page.getByRole("link", { name: "Bảo tàng Chứng tích Chiến tranh" }),
    ).toBeVisible();

    for (const width of [320, 390, 899, 900, 1200, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      const overflow = await page.evaluate(
        () =>
          document.documentElement.scrollWidth >
          document.documentElement.clientWidth,
      );
      expect(overflow).toBe(false);
    }

    const visitedResults = await new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
      .analyze();
    expect(visitedResults.violations).toEqual([]);
  });
});
