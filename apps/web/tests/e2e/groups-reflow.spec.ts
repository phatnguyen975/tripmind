import { expect, test } from "@playwright/test";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.js";

const id = "0b9c3c1e-6f2a-4d5e-9a87-2f1c7d3e4b51";
const longName = "LongGroupName".repeat(4);
const widths = [
  320, 390, 480, 639, 640, 768, 899, 900, 1024, 1199, 1200, 1280, 1440,
];

test("the denied access state passes the accessibility check", async ({
  page,
}) => {
  await page.route("**/accounts/session/renewal", (route) =>
    route.fulfill({
      json: {
        outcome: "signedIn",
        accessToken: "test",
        expiresIn: 3600,
        account: {
          id: "member-1",
          role: "member",
          displayName: "Linh",
          avatarUrl: null,
        },
      },
    }),
  );
  await page.route("**/groups?*", (route) =>
    route.fulfill({
      status: 403,
      json: {
        type: "urn:tripmind:problem:access-denied",
        title: "Denied",
        status: 403,
        detail: "Denied",
      },
    }),
  );
  await page.goto("/groups");
  await expect(
    page.getByText("Tài khoản này không thể sử dụng nhóm."),
  ).toBeVisible();
  await expectNoSeriousViolations(page);
});

for (const locale of ["vi", "en"] as const) {
  for (const theme of ["light", "dark"] as const) {
    test(`groups reflow in ${locale} and ${theme}`, async ({ page }) => {
      test.setTimeout(60000);
      await setPreferences(page, locale, theme);
      await page.emulateMedia({ reducedMotion: "reduce" });
      await page.route("**/accounts/session/renewal", (route) =>
        route.fulfill({
          json: {
            outcome: "signedIn",
            accessToken: "test",
            expiresIn: 3600,
            account: {
              id: "member-1",
              role: "member",
              displayName: "Linh",
              avatarUrl: null,
            },
          },
        }),
      );
      await page.route("**/groups?*", (route) =>
        route.fulfill({
          json: {
            items: [
              {
                groupId: id,
                name: longName,
                isOrganizer: true,
                memberCount: 1,
              },
              {
                groupId: "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20",
                name: "Second",
                isOrganizer: false,
                memberCount: 1,
              },
              {
                groupId: "66e6b19b-36ac-44a5-bda4-63f8b9460f02",
                name: "Third",
                isOrganizer: false,
                memberCount: 1,
              },
            ],
            nextCursor: null,
          },
        }),
      );
      await page.route(`**/groups/${id}/trip-participants`, (route) =>
        route.fulfill({
          json: {
            eligibleParticipants: [],
            unavailableMembers: [],
            limits: {
              groupBudgetVnd: null,
              myCapVnd: null,
              effectiveCapVnd: null,
            },
          },
        }),
      );
      await page.route(`**/groups/${id}`, (route) => {
        if (route.request().resourceType() === "document")
          return route.fallback();
        return route.fulfill({
          json: {
            groupId: id,
            name: longName,
            isOrganizer: true,
            memberCount: 1,
            members: [
              {
                memberId: "4f6d2a1b-8c3e-4e7a-b1d2-9a0c5e6f7a81",
                displayName: "LongMemberName".repeat(10),
                isOrganizer: true,
                availableForTrips: false,
              },
            ],
            limits: {
              groupBudgetVnd: null,
              myCapVnd: null,
              effectiveCapVnd: null,
            },
          },
        });
      });
      await page.goto("/groups");
      const card = page.getByRole("link", { name: longName });
      await expect(card).toBeVisible();
      await expectNoSeriousViolations(page);
      const listScreenshot = test.info().outputPath("groups-list.png");
      await page.screenshot({ path: listScreenshot });
      await test.info().attach("groups-list", {
        path: listScreenshot,
        contentType: "image/png",
      });
      for (const width of widths) {
        await page.setViewportSize({ width, height: 800 });
        await expectNoOverflow(page);
        const columns = await page
          .locator("main ul")
          .first()
          .evaluate(
            (element) =>
              getComputedStyle(element).gridTemplateColumns.split(" ").length,
          );
        expect(columns).toBe(width < 640 ? 1 : width < 1200 ? 2 : 3);
      }
      const create = page.getByRole("button", {
        name: locale === "vi" ? "Tạo nhóm" : "Create group",
      });
      await page.setViewportSize({ width: 320, height: 350 });
      await create.click();
      await expectNoOverflow(page);
      await expectNoSeriousViolations(page);
      const dialogScreenshot = test
        .info()
        .outputPath("create-dialog-short.png");
      await page.screenshot({ path: dialogScreenshot });
      await test.info().attach("create-dialog-short", {
        path: dialogScreenshot,
        contentType: "image/png",
      });
      await page.keyboard.press("Escape");
      await card.click();
      await expect(page.getByRole("heading", { name: longName })).toBeVisible();
      await expectNoSeriousViolations(page);
      for (const width of widths) {
        await page.setViewportSize({ width, height: 800 });
        await expectNoOverflow(page);
      }
      await page.addStyleTag({ content: "html { font-size: 200%; }" });
      await page.setViewportSize({ width: 320, height: 600 });
      await expectNoOverflow(page);
      const detailScreenshot = test
        .info()
        .outputPath("group-details-enlarged.png");
      await page.screenshot({ path: detailScreenshot });
      await test.info().attach("group-details-enlarged", {
        path: detailScreenshot,
        contentType: "image/png",
      });
      await page
        .getByRole("button", { name: locale === "vi" ? "Đổi tên" : "Rename" })
        .click();
      await expectNoOverflow(page);
      await expectNoSeriousViolations(page);
    });
  }
}
