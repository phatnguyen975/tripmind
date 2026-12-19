import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { api, problem, serveSession } from "../../tests/support/plans";
import {
  cathedralStopId,
  itineraryRevisitingCathedral,
  scheduleDetail,
  serveSchedule,
} from "../../tests/support/schedules";
import { server } from "../../tests/support/server";
import { individualManualReport } from "../../tests/support/stopFeedbackFixtures";

const scheduleId = "9d2f4b6a-1c3e-4a5b-8d7f-000000000001";
const wharfStopId = "8d0f2b4c-6e8a-4c0d-9f3b-5a7c9e1f3b46";

const cathedral = individualManualReport.stop;
const wharf = {
  ...cathedral,
  stopId: wharfStopId,
  place: { ...cathedral.place, nameVi: "Bến Nhà Rồng", nameEn: null },
};

type Report = Record<string, unknown>;

/** A report of the member's own, on the current revision of the schedule. */
function report(index: number, overrides: Report = {}): Report {
  return {
    ...individualManualReport,
    reportId: `8e1c4a90-2d3f-4b7a-9c5e-${String(index).padStart(12, "0")}`,
    scheduleId,
    ...overrides,
  };
}

const minh = {
  memberId: "a2c4e6f8-1b3d-4f5a-8c7e-0d2b4f6a8c13",
  displayName: "Minh",
};

const page = (items: Report[], nextCursor: string | null = null) =>
  HttpResponse.json({ items, nextCursor });

/**
 * Serves the schedule's reports and records the two reads apart: the read of
 * the member's own reports names a revision, the listed one does not.
 */
function serveReports({
  list = () => page([]),
  own = () => page([]),
}: {
  list?: (query: URLSearchParams) => Response;
  own?: (query: URLSearchParams) => Response;
} = {}) {
  const reads = { list: [] as string[], own: [] as string[] };
  server.use(
    http.get(`${api}/schedules/:id/stop-reports`, ({ request }) => {
      const url = new URL(request.url);
      const isOwn = url.searchParams.has("revision");
      reads[isOwn ? "own" : "list"].push(url.search);
      return (isOwn ? own : list)(url.searchParams);
    }),
  );
  return reads;
}

function open(
  overrides: Record<string, unknown> = {},
  locale: "vi" | "en" = "vi",
) {
  serveSession("member");
  serveSchedule(scheduleDetail(overrides));
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  render(
    <MemoryRouter initialEntries={[`/schedules/${scheduleId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
  return userEvent.setup();
}

const section = async (name = "Báo cáo trên lịch trình này") =>
  within((await screen.findByRole("heading", { name })).closest("section")!);

/** The stop cards of the first date of the timeline. */
async function firstDayStops() {
  const [first] = await screen.findAllByRole("list", { name: /^Ngày \d/ });
  return Array.from(first!.children) as HTMLElement[];
}

async function choose(
  user: ReturnType<typeof userEvent.setup>,
  filter: RegExp,
  option: string,
) {
  await user.click(await screen.findByRole("combobox", { name: filter }));
  await user.click(screen.getByRole("option", { name: option }));
}

describe("the revision a saved schedule is reported at", () => {
  const shared = { revision: 3, state: "editable" };

  it.each([
    ["the schedule's revision", { revision: 4, sharedEdit: shared }, 4],
    ["the shared edit revision", { sharedEdit: shared }, 3],
    ["1 without either", {}, 1],
  ])("is %s", async (_, overrides, revision) => {
    const reads = serveReports();
    open(overrides);

    await waitFor(() =>
      expect(reads.own).toEqual([`?revision=${revision}&limit=50`]),
    );
  });
});

describe("Reported chips on the stops", () => {
  it("shows each reason the member reported on that stop at this revision", async () => {
    const reads = serveReports({
      own: (query) =>
        query.has("cursor")
          ? page([
              report(3, { revision: 2, stop: wharf, reason: "poor_fit" }),
              report(4, { revision: 1, reason: "too_far" }),
            ])
          : page(
              [
                report(1, { revision: 2 }),
                report(2, {
                  revision: 2,
                  reason: "wrong_price",
                  reporter: minh,
                  isOwnReport: false,
                }),
              ],
              "next",
            ),
    });
    open({ revision: 2 });
    const [first, second] = await firstDayStops();

    expect(
      await within(second!).findByText("Đã báo cáo: Không phù hợp"),
    ).toBeVisible();
    expect(within(first!).getByText("Đã báo cáo: Đã đóng cửa")).toBeVisible();
    // Neither another member's report nor an earlier revision marks a stop.
    expect(screen.getAllByText(/^Đã báo cáo:/)).toHaveLength(2);
    expect(reads.own).toEqual([
      "?revision=2&limit=50",
      "?revision=2&limit=50&cursor=next",
    ]);
  });
});

describe("Reports on this schedule", () => {
  const current = report(1, { revision: 2, reason: "wrong_price" });
  const prior = report(2, {
    revision: 1,
    isCurrentRevision: false,
    stop: wharf,
    reason: "too_far",
    reporter: minh,
    isOwnReport: false,
    originatingRunId: "5a7b9c1d-3e5f-4a7b-9c1d-3e5f7a9b1c3d",
  });

  it("lists the returned reports in order without run provenance", async () => {
    const reads = serveReports({ list: () => page([current, prior]) });
    open({ revision: 2 });
    const reports = await section();

    const [first, second] = await reports.findAllByRole("listitem");
    for (const text of [
      "Sai giá",
      "Phiên bản hiện tại (v2)",
      "Của bạn",
      "Nhà thờ Đức Bà Sài Gòn",
    ]) {
      expect(within(first!).getByText(text)).toBeVisible();
    }
    expect(first).toHaveTextContent("Linh");
    expect(first).toHaveTextContent("10:15 18 thg 12, 2026");
    for (const text of ["Quá xa", "Phiên bản cũ (v1)", "Bến Nhà Rồng"]) {
      expect(within(second!).getByText(text)).toBeVisible();
    }
    expect(second).toHaveTextContent("Minh");
    expect(within(second!).queryByText("Của bạn")).toBeNull();
    expect(screen.getByRole("main")).not.toHaveTextContent("5a7b9c1d");
    expect(reads.list).toEqual([""]);
  });

  it("uses English labels and place names, falling back to Vietnamese", async () => {
    serveReports({ list: () => page([current, prior]) });
    open({ revision: 2 }, "en");
    const reports = await section("Reports on this schedule");

    const [first, second] = await reports.findAllByRole("listitem");
    for (const text of [
      "Wrong price",
      "Current revision (v2)",
      "Yours",
      "Saigon Notre-Dame Cathedral Basilica",
    ]) {
      expect(within(first!).getByText(text)).toBeVisible();
    }
    expect(first).toHaveTextContent("Dec 18, 2026, 10:15 AM");
    expect(within(second!).getByText("Prior revision (v1)")).toBeVisible();
    expect(within(second!).getByText("Bến Nhà Rồng")).toBeVisible();
  });

  it.each([
    ["vi", "09:00 1 thg 1, 2027", "Tự lập lịch", "Lập lịch với AI"],
    ["en", "Jan 1, 2027, 9:00 AM", "Manual planning", "Plan with AI"],
  ] as const)(
    "names the visit and the planning mode in %s",
    async (locale, visit, manual, agent) => {
      serveReports({
        list: () => page([current, { ...prior, mode: "agent" }]),
      });
      open({ revision: 2 }, locale);
      const reports = await section(
        locale === "vi"
          ? "Báo cáo trên lịch trình này"
          : "Reports on this schedule",
      );

      const [first, second] = await reports.findAllByRole("listitem");
      expect(first).toHaveTextContent(visit);
      expect(first).toHaveTextContent(manual);
      expect(second).toHaveTextContent(agent);
    },
  );

  it("offers each visit to a repeated place as its own stop filter", async () => {
    serveReports();
    const user = open({ itinerary: itineraryRevisitingCathedral() });

    await user.click(
      await screen.findByRole("combobox", { name: /^Điểm dừng/ }),
    );

    expect(
      screen.getAllByRole("option").map((option) => option.textContent),
    ).toEqual([
      "Tất cả",
      "Nhà thờ Đức Bà Sài Gòn (09:00 12 thg 12, 2026)",
      "Bến Nhà Rồng",
      "Nhà thờ Đức Bà Sài Gòn (23:30 13 thg 12, 2026)",
    ]);
  });

  it("asks for the chosen reason and stop", async () => {
    const reads = serveReports();
    const user = open();

    await choose(user, /^Lý do/, "Quá xa");
    await choose(user, /^Điểm dừng/, "Bến Nhà Rồng");
    await choose(user, /^Lý do/, "Tất cả");

    await waitFor(() =>
      expect(reads.list).toEqual([
        "",
        "?reason=too_far",
        `?reason=too_far&stopId=${wharfStopId}`,
        `?stopId=${wharfStopId}`,
      ]),
    );
  });

  it("shows more with the same filters and moves focus to the new reports", async () => {
    const reads = serveReports({
      list: (query) =>
        query.has("cursor")
          ? page([report(1, { reason: "poor_fit" })])
          : page([report(3)], "c1+="),
    });
    const user = open();

    await choose(user, /^Điểm dừng/, "Nhà thờ Đức Bà Sài Gòn");
    const reports = await section();
    await user.click(await reports.findByRole("button", { name: "Xem thêm" }));

    await waitFor(() =>
      expect(reports.getAllByRole("listitem")).toHaveLength(2),
    );
    expect(reads.list.at(-1)).toBe(
      `?stopId=${cathedralStopId}&cursor=c1%2B%3D`,
    );
    expect(reports.queryByRole("button", { name: "Xem thêm" })).toBeNull();
    expect(reports.getAllByRole("listitem")[1]).toHaveFocus();
  });

  it("offers Clear filters on an empty result only when a filter is set", async () => {
    const reads = serveReports();
    const user = open();
    const reports = await section();

    expect(
      await reports.findByText("Chưa có báo cáo nào phù hợp."),
    ).toBeVisible();
    expect(reports.queryByRole("button", { name: "Xóa bộ lọc" })).toBeNull();

    await choose(user, /^Lý do/, "Sai giá");
    await choose(user, /^Điểm dừng/, "Bến Nhà Rồng");
    await user.click(
      await reports.findByRole("button", { name: "Xóa bộ lọc" }),
    );

    await waitFor(() => expect(reads.list.at(-1)).toBe(""));
    expect(reports.getByRole("combobox", { name: /^Lý do/ })).toHaveTextContent(
      "Tất cả",
    );
    expect(
      reports.getByRole("combobox", { name: /^Điểm dừng/ }),
    ).toHaveTextContent("Tất cả");
    expect(
      reports.getByRole("heading", { name: "Báo cáo trên lịch trình này" }),
    ).toHaveFocus();
  });

  it.each([
    [
      "a rejected query",
      "invalid-stop-report-query",
      400,
      "Tham số lọc không hợp lệ (400 invalid-stop-report-query). Vui lòng kiểm tra lại bộ lọc.",
    ],
    [
      "a schedule that is gone",
      "schedule-not-found",
      404,
      "Tài nguyên không tồn tại hoặc bạn không còn quyền truy cập.",
    ],
  ])("explains %s in an alert", async (_, type, status, message) => {
    serveReports({ list: () => problem(type, status) });
    open();
    const reports = await section();

    expect(await reports.findByRole("alert")).toHaveTextContent(message);
    expect(reports.queryByRole("button", { name: "Thử lại" })).toBeNull();
  });

  it.each([
    ["a server error", () => problem("internal-error", 500)],
    ["a network failure", () => HttpResponse.error()],
  ])("retries after %s", async (_, failure) => {
    let calls = 0;
    serveReports({
      list: () => (++calls === 1 ? failure() : page([report(1)])),
    });
    const user = open();
    const reports = await section();

    expect(await reports.findByRole("alert")).toHaveTextContent(
      "Không tải được báo cáo. Hãy thử lại.",
    );
    await user.click(reports.getByRole("button", { name: "Thử lại" }));

    expect(await reports.findAllByRole("listitem")).toHaveLength(1);
    expect(reports.queryByRole("alert")).toBeNull();
  });

  it("keeps the shown reports when more of them fail to load", async () => {
    let calls = 0;
    serveReports({
      list: (query) => {
        if (!query.has("cursor")) return page([report(3)], "next");
        return ++calls === 1
          ? problem("internal-error", 500)
          : page([report(1)]);
      },
    });
    const user = open();
    const reports = await section();

    await user.click(await reports.findByRole("button", { name: "Xem thêm" }));
    expect(await reports.findByRole("alert")).toHaveTextContent(
      "Không tải được báo cáo. Hãy thử lại.",
    );
    expect(reports.getAllByRole("listitem")).toHaveLength(1);
    await user.click(reports.getByRole("button", { name: "Thử lại" }));

    await waitFor(() =>
      expect(reports.getAllByRole("listitem")).toHaveLength(2),
    );
  });

  it("returns to sign-in on a 401", async () => {
    serveReports({ list: () => problem("invalid-access-token", 401) });
    open();

    expect(
      await screen.findByRole("heading", { name: "Đăng nhập", level: 1 }),
    ).toBeVisible();
  });

  it("shows the ineligible page when only the own reports are denied", async () => {
    serveReports({ own: () => problem("access-denied", 403) });
    open();

    expect(
      await screen.findByRole("heading", {
        name: "Tài khoản này không lập được kế hoạch",
      }),
    ).toBeVisible();
  });

  it("shows the ineligible page on a 403", async () => {
    serveReports({ list: () => problem("access-denied", 403) });
    open();

    expect(
      await screen.findByRole("heading", {
        name: "Tài khoản này không lập được kế hoạch",
      }),
    ).toBeVisible();
  });
});
