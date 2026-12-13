import { expect, test, type Page } from "@playwright/test";
import {
  agentResult,
  proposal,
  proposalRun,
  proposalSession,
  travelers,
} from "../support/proposalFixtures.ts";
import {
  expectNoOverflow,
  expectNoSeriousViolations,
  setPreferences,
} from "./support/browserChecks.js";
import {
  mockPlanner,
  mockSession,
  plannerSessionId,
} from "./support/planMocks.js";

const widths = [320, 390, 767, 768, 1023, 1024, 1440];
const longName =
  "Bảo tàng Lịch sử Thành phố Hồ Chí Minh và Khu Di tích Địa đạo Củ Chi";

type Kind = "valid" | "invalid" | "unchecked";

/** A finished run of one kind: applied, limited with violations or preview. */
async function openResult(page: Page, kind: Kind) {
  const people = travelers(20);
  await mockPlanner(page);
  await mockSession(page, proposalSession(people));
  const run = proposalRun({
    progressRevision: 6,
    state: kind === "valid" ? "completed" : "limited",
    phase: "repair",
    resultAvailable: true,
    actions: {
      editSelection: kind === "valid",
      confirmSelection: false,
      adoptResult: kind === "invalid",
    },
    outcome:
      kind === "valid"
        ? null
        : {
            code: kind === "invalid" ? "repairLimit" : "toolLimit",
            message: "Lượt chạy đã chạm giới hạn lập lịch.",
            severity: "error",
          },
  });
  await page.route(/\/agent-runs\/[0-9a-f-]{36}$/, (route) =>
    route.fulfill({ json: run }),
  );
  await page.route(/\/agent-runs\/[0-9a-f-]{36}\/proposal$/, (route) =>
    route.fulfill({ json: proposal(people) }),
  );
  await page.route(/\/agent-runs\/[0-9a-f-]{36}\/result$/, (route) => {
    const body = agentResult(people, { state: kind });
    body.itinerary[0]!.stops[0]!.place.nameVi = longName;
    body.itinerary[0]!.stops[0]!.place.nameEn = longName;
    return route.fulfill({ json: body });
  });
  await page.goto(`/plans/${plannerSessionId}/agent`);
}

const copy = {
  vi: {
    region: "Kết quả lập lịch",
    valid: "Đã kiểm tra: hợp lệ",
    invalid: "Đã kiểm tra: có vi phạm (1)",
    unchecked: "Chưa kiểm tra xong",
    spending: "Chi phí theo lượt kiểm tra của trợ lý",
    review: "Xem lại và lưu",
    reopen: "Xem lại địa điểm đã chọn",
    candidates: "Địa điểm đề xuất",
    limit: {
      invalid: "Đã đạt giới hạn số lần sửa lịch",
      unchecked: "Đã đạt giới hạn lượt dùng công cụ",
    },
  },
  en: {
    region: "Itinerary result",
    valid: "Checked: valid",
    invalid: "Checked: has violations (1)",
    unchecked: "Checks incomplete",
    spending: "Spending from the assistant's run check",
    review: "Review and save",
    reopen: "Review place selection",
    candidates: "Suggested places",
    limit: {
      invalid: "Repair limit reached",
      unchecked: "Tool limit reached",
    },
  },
} as const;

test.describe("Agent result", () => {
  for (const [locale, theme] of [
    ["vi", "light"],
    ["en", "dark"],
  ] as const) {
    for (const kind of ["valid", "invalid", "unchecked"] as const) {
      test(`fits every width without axe violations with a ${kind} result in ${locale} ${theme}`, async ({
        page,
      }) => {
        const names = copy[locale];
        await setPreferences(page, locale, theme);
        await openResult(page, kind);

        const region = page.getByRole("region", { name: names.region });
        await expect(
          region.getByText(names[kind], { exact: true }),
        ).toBeVisible();
        await expect(region.getByText(longName).first()).toBeVisible();
        await expect(
          page.getByRole("region", { name: names.spending }),
        ).toHaveCount(kind === "unchecked" ? 0 : 1);
        await expect(
          page.getByRole("link", { name: names.review }),
        ).toHaveCount(kind === "valid" ? 1 : 0);
        if (kind !== "valid") {
          await expect(page.getByRole("alert")).toContainText(
            names.limit[kind],
          );
        }
        await expectNoSeriousViolations(page);
        for (const width of widths) {
          await page.setViewportSize({ width, height: 900 });
          await expect(region).toBeVisible();
          await expectNoOverflow(page);
        }
      });
    }

    test(`opens the kept proposal by keyboard in ${locale} ${theme}`, async ({
      page,
    }) => {
      const names = copy[locale];
      await setPreferences(page, locale, theme);
      await page.setViewportSize({ width: 320, height: 800 });
      await openResult(page, "valid");

      const candidates = page.getByRole("list", { name: names.candidates });
      const reopen = page.getByRole("button", { name: names.reopen });
      await expect(reopen).toBeVisible();
      await expect(candidates).toBeHidden();
      await reopen.focus();
      await page.keyboard.press("Enter");
      await expect(candidates).toBeVisible();
      await expect(reopen).toHaveAttribute("aria-expanded", "true");
      await expectNoSeriousViolations(page);
      await expectNoOverflow(page);
    });
  }
});
