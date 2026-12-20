import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  problem,
  serveDrafts,
  serveSession,
  type Role,
} from "../../tests/support/plans";
import {
  scheduleDetail,
  serveSchedule,
  serveSchedules,
} from "../../tests/support/schedules";
import { server } from "../../tests/support/server";
import {
  groupAgentReport,
  individualManualReport,
} from "../../tests/support/stopFeedbackFixtures";

const individualId = "9d2f4b6a-1c3e-4a5b-8d7f-000000000001";
const groupId = "9d2f4b6a-1c3e-4a5b-8d7f-000000000002";
const runId = "5a7b9c1d-3e5f-4a7b-9c1d-3e5f7a9b1c3d";
const title = "Báo cáo điểm dừng của tôi";
const empty = "Chưa có báo cáo nào phù hợp.";

type Report = typeof individualManualReport | Record<string, unknown>;

const r3 = {
  ...individualManualReport,
  reportId: "8e1c4a90-2d3f-4b7a-9c5e-000000000003",
  scheduleId: individualId,
};
const r2 = {
  ...groupAgentReport,
  reportId: "8e1c4a90-2d3f-4b7a-9c5e-000000000002",
  scheduleId: groupId,
  revision: 1,
  isCurrentRevision: false,
  reason: "too_far",
  stop: {
    ...groupAgentReport.stop,
    place: {
      ...groupAgentReport.stop.place,
      nameVi: "Bến Nhà Rồng",
      nameEn: null,
    },
  },
  originatingRunId: runId,
};
const r1 = {
  ...individualManualReport,
  reportId: "8e1c4a90-2d3f-4b7a-9c5e-000000000001",
  scheduleId: individualId,
  reason: "poor_fit",
};

const json = (items: Report[], nextCursor: string | null = null) =>
  HttpResponse.json({ items, nextCursor });

/** The reports two at a time, filtered by the reason the query asks for. */
const inPagesOfTwo =
  (reports: { reason: string }[]) => (query: URLSearchParams) => {
    const matching = reports.filter(
      (report) => !query.has("reason") || report.reason === query.get("reason"),
    );
    return query.has("cursor")
      ? json(matching.slice(2) as Report[])
      : json(matching.slice(0, 2) as Report[], matching[2] ? "c2+=" : null);
  };

/** Serves `GET /stop-reports` and records the query of each read. */
function serveReports(
  answer: (query: URLSearchParams) => Response = inPagesOfTwo([r3, r2, r1]),
) {
  const world = { answer, reads: [] as string[] };
  server.use(
    http.get(`${api}/stop-reports`, ({ request }) => {
      const url = new URL(request.url);
      world.reads.push(url.search);
      return world.answer(url.searchParams);
    }),
  );
  return world;
}

function open({
  path = "/stop-reports",
  role = "member" as Role | null,
  locale = "vi",
} = {}) {
  serveSession(role);
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
  return userEvent.setup();
}

const main = () => within(screen.getByRole("main"));

/** The report cards, once `count` of them are shown. */
async function cards(count: number) {
  await waitFor(() =>
    expect(main().getAllByRole("listitem")).toHaveLength(count),
  );
  return main().getAllByRole("listitem");
}

const reasonFilter = () => main().findByRole("combobox", { name: /^Lý do/ });

async function chooseReason(
  user: ReturnType<typeof userEvent.setup>,
  option: string,
) {
  await user.click(await reasonFilter());
  await user.click(screen.getByRole("option", { name: option }));
}

const signIn = () =>
  screen.findByRole("heading", { name: "Đăng nhập", level: 1 });

const denial = () =>
  screen.findByRole("heading", { name: "Không có quyền truy cập (403)" });

describe("who may open My Stop Reports", () => {
  it("sends a signed-out visitor to sign in", async () => {
    const world = serveReports();
    open({ role: null });

    expect(await signIn()).toBeVisible();
    expect(world.reads).toEqual([]);
  });

  it.each(["business", "admin"] as const)(
    "denies a %s account without reading",
    async (role) => {
      const world = serveReports();
      open({ role });

      expect(await denial()).toBeVisible();
      expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
        title,
      );
      expect(main().queryByRole("combobox")).toBeNull();
      expect(world.reads).toEqual([]);
    },
  );

  it("shows the same denial on a 403", async () => {
    serveReports(() => problem("access-denied", 403));
    open();

    expect(await denial()).toBeVisible();
    expect(main().queryByRole("combobox")).toBeNull();
  });

  it("signs the session out on a 401", async () => {
    serveReports(() => problem("invalid-access-token", 401));
    open();

    expect(await signIn()).toBeVisible();
  });
});

describe("the member's reports", () => {
  it("shows the newest two, then adds the next page", async () => {
    const world = serveReports();
    const user = open();
    const [first, second] = await cards(2);
    expect(first).toHaveTextContent("Đã đóng cửa");
    expect(second).toHaveTextContent("Quá xa");

    await user.click(main().getByRole("button", { name: "Xem thêm" }));
    const third = (await cards(3))[2]!;

    expect(third).toHaveTextContent("Không phù hợp");
    expect(third).toHaveFocus();
    expect(world.reads).toEqual(["", "?cursor=c2%2B%3D"]);
    expect(main().queryByRole("button", { name: "Xem thêm" })).toBeNull();
  });

  it("describes each report and links to its schedule", async () => {
    serveReports();
    open();
    const [first, second] = await cards(2);

    for (const text of [
      "Đã đóng cửa",
      "Phiên bản hiện tại (v1)",
      "Nhà thờ Đức Bà Sài Gòn",
      "Cá nhân",
    ]) {
      expect(within(first!).getByText(text)).toBeVisible();
    }
    expect(first).toHaveTextContent("10:15 18 thg 12, 2026");
    for (const text of [
      "Quá xa",
      "Phiên bản cũ (v1)",
      "Bến Nhà Rồng",
      "Saigon Weekend",
    ]) {
      expect(within(second!).getByText(text)).toBeVisible();
    }
    for (const [card, id] of [
      [first!, individualId],
      [second!, groupId],
    ] as const) {
      expect(
        within(card).getByRole("link", { name: "Quay lại lịch trình" }),
      ).toHaveAttribute("href", `/schedules/${id}`);
    }
    expect(screen.getByRole("main")).not.toHaveTextContent(runId.slice(0, 8));
  });

  it("uses English labels and place names", async () => {
    serveReports();
    open({ locale: "en" });
    const [first] = await cards(2);

    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
      "My stop reports",
    );
    for (const text of [
      "Closed",
      "Current revision (v1)",
      "Saigon Notre-Dame Cathedral Basilica",
      "Individual",
    ]) {
      expect(within(first!).getByText(text)).toBeVisible();
    }
    expect(
      within(first!).getByRole("link", { name: "Back to schedule" }),
    ).toBeVisible();
  });

  it("asks for the chosen reason", async () => {
    const world = serveReports();
    const user = open();
    await cards(2);

    await chooseReason(user, "Quá xa");

    const [only] = await cards(1);
    expect(only).toHaveTextContent("Bến Nhà Rồng");
    expect(world.reads.at(-1)).toBe("?reason=too_far");
  });

  it("shows only what the server still returns on a revisit", async () => {
    const world = serveReports(() => json([r3, r2]));
    serveDrafts([]);
    serveSchedules([]);
    const user = open({ path: "/plans" });
    await user.click(await main().findByRole("link", { name: title }));
    await cards(2);

    await user.click(screen.getByRole("link", { name: "Kế hoạch" }));
    world.answer = () => json([r3]);
    await user.click(await main().findByRole("link", { name: title }));

    const [only] = await cards(1);
    expect(only).not.toHaveTextContent("Saigon Weekend");
    expect(world.reads).toEqual(["", ""]);
  });
});

describe("states of My Stop Reports", () => {
  it("says there is nothing to show", async () => {
    serveReports(() => json([]));
    open();

    expect(await main().findByText(empty)).toBeVisible();
    expect(main().queryByRole("button", { name: "Xóa bộ lọc" })).toBeNull();
  });

  it("clears a filter that matches nothing", async () => {
    const world = serveReports((query) =>
      query.has("reason") ? json([]) : json([r3]),
    );
    const user = open();
    await cards(1);
    await chooseReason(user, "Sai giá");

    await user.click(await main().findByRole("button", { name: "Xóa bộ lọc" }));

    await cards(1);
    expect(world.reads.at(-1)).toBe("");
    expect(await reasonFilter()).toHaveTextContent("Tất cả");
    expect(screen.getByRole("heading", { level: 1 })).toHaveFocus();
  });

  it("explains a rejected query in an alert without a retry", async () => {
    serveReports(() => problem("invalid-stop-report-query", 400));
    open();

    expect(await main().findByRole("alert")).toHaveTextContent(
      "Tham số lọc không hợp lệ (400 invalid-stop-report-query). Vui lòng kiểm tra lại bộ lọc.",
    );
    expect(main().queryByRole("button", { name: "Thử lại" })).toBeNull();
  });

  it.each([
    ["a server error", () => problem("internal-error", 500)],
    ["a network failure", () => HttpResponse.error()],
  ])("retries after %s", async (_, failure) => {
    const world = serveReports(() => failure());
    const user = open();
    expect(await main().findByRole("alert")).toHaveTextContent(
      "Không tải được báo cáo. Hãy thử lại.",
    );

    world.answer = () => json([r3]);
    await user.click(main().getByRole("button", { name: "Thử lại" }));

    await cards(1);
    expect(main().queryByRole("alert")).toBeNull();
  });
});

describe("the entry links", () => {
  const navigation = () =>
    within(screen.getByRole("navigation", { name: "Điều hướng chính" }))
      .getAllByRole("link")
      .map((link) => link.textContent);

  it("is on the plans page, and the member navigation is unchanged", async () => {
    serveReports();
    serveDrafts([]);
    const user = open({ path: "/plans" });

    const link = await main().findByRole("link", { name: title });
    expect(link).toHaveAttribute("href", "/stop-reports");
    expect(navigation()).toEqual([
      "Khám phá",
      "Khoảnh khắc",
      "Nhóm",
      "Bạn đồng hành",
      "Địa điểm của tôi",
      "Kế hoạch",
    ]);

    await user.click(link);
    expect(
      await screen.findByRole("heading", { name: title, level: 1 }),
    ).toHaveFocus();
  });

  it("is beside the reports of a saved schedule", async () => {
    serveSchedule(scheduleDetail());
    open({ path: `/schedules/${individualId}` });

    const heading = await screen.findByRole("heading", {
      name: "Báo cáo trên lịch trình này",
    });
    expect(
      within(heading.parentElement!).getByRole("link", { name: title }),
    ).toHaveAttribute("href", "/stop-reports");
  });
});
