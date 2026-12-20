import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse, type JsonBodyType } from "msw";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  problem,
  serveSession,
  type Role,
} from "../../tests/support/publishing";
import { server } from "../../tests/support/server";
import {
  adminAgentReport,
  agentReportDetail,
  manualReportDetail,
} from "../../tests/support/stopFeedbackFixtures";

const queue = "/admin/stop-reports";
const path = `${queue}/${agentReportDetail.reportId}`;
const title = "Chi tiết báo cáo & Bằng chứng chạy Agent";
const evidenceTitle = "Bằng chứng chạy Agent (Đã lọc dữ liệu nhạy cảm)";
const violationsTitle = "Vi phạm bị chặn (Blocked Violations)";
const repairsTitle = "Các vòng sửa lỗi (Repair Rounds)";
const toolCallsTitle = "Lịch sử gọi công cụ (Tool Calls)";
const notice =
  "Lịch trình Manual Mode — không có bằng chứng chạy Agent (originatingRunId: null).";
const stopId = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";

const evidence = agentReportDetail.runEvidence;
/** The contract example plus a rejected call and a checkpoint violation. */
const detail = {
  ...agentReportDetail,
  runEvidence: {
    ...evidence,
    toolCalls: [
      ...evidence.toolCalls,
      {
        eventNo: 11,
        stageRevision: 3,
        tool: null,
        origin: null,
        argumentsValid: null,
        outcome: "rejected",
        recordedAt: "2026-12-17T09:13:00Z",
        durationMs: null,
      },
    ],
    blockedViolations: [
      ...evidence.blockedViolations,
      { eventNo: null, code: "travelGap", date: null, placeId: null, stopId },
    ],
  },
};

/** Serves one report's detail and records the path of each read. */
function serveDetail(
  answer: () => Response = () => HttpResponse.json(detail as JsonBodyType),
) {
  const world = { answer, reads: [] as string[] };
  server.use(
    http.get(`${api}/admin/stop-reports/:reportId`, ({ request }) => {
      world.reads.push(new URL(request.url).pathname);
      return world.answer();
    }),
  );
  return world;
}

function Address() {
  const { pathname, search } = useLocation();
  return <span data-testid="address">{pathname + search}</span>;
}

const address = () => screen.getByTestId("address").textContent;

function open({
  at = path,
  role = "admin" as Role | null,
  locale = "vi",
} = {}) {
  serveSession(role);
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  render(
    <MemoryRouter initialEntries={[at]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
      <Address />
    </MemoryRouter>,
  );
  return userEvent.setup();
}

const main = () => within(screen.getByRole("main"));
const heading = (name: string) =>
  screen.findByRole("heading", { level: 1, name });
const region = (name = evidenceTitle) => main().findByRole("region", { name });
const items = (name: string) =>
  within(main().getByRole("list", { name })).getAllByRole("listitem");
const backLink = () => main().getByRole("link", { name: /Quay lại danh sách/ });

/** The text of the definition that follows a term. */
const definition = (scope: HTMLElement, term: string) =>
  within(scope).getByText(term, { selector: "dt" }).nextElementSibling
    ?.textContent;

const definitions = (scope: HTMLElement, terms: string[]) =>
  terms.map((term) => definition(scope, term));

const columns = [
  "#",
  "Công cụ",
  "Nguồn gọi",
  "Tham số hợp lệ",
  "Kết quả",
  "Thời điểm",
  "Thời lượng",
];
const calls = [
  [
    "8",
    "validate_plan",
    "Hệ thống",
    "Hợp lệ",
    "Thành công",
    "16:12 17 thg 12, 2026",
    "18 ms",
  ],
  [
    "11",
    "Không ghi nhận",
    "Không ghi nhận",
    "Không ghi nhận",
    "Bị từ chối",
    "16:13 17 thg 12, 2026",
    "Không ghi nhận",
  ],
];

describe("who may inspect a report", () => {
  it("asks a signed-out visitor to sign in without reading", async () => {
    const world = serveDetail();
    open({ role: null });

    expect(await heading("Yêu cầu đăng nhập (401)")).toBeVisible();
    expect(world.reads).toEqual([]);
  });

  it.each(["member", "business"] as const)(
    "denies a %s account without reading",
    async (role) => {
      const world = serveDetail();
      open({ role });

      expect(await heading("Không có quyền truy cập (403)")).toBeVisible();
      expect(world.reads).toEqual([]);
    },
  );

  it("shows the denial and no report data on a 403", async () => {
    serveDetail(() => problem("access-denied", 403));
    open();

    expect(await heading("Không có quyền truy cập (403)")).toBeVisible();
    expect(screen.getByRole("main")).not.toHaveTextContent("Linh");
  });

  it("ends the session on a 401", async () => {
    serveDetail(() => problem("invalid-access-token", 401));
    open();

    // The page remounts as the session ends, so look the heading up again.
    await waitFor(() =>
      expect(
        screen.getByRole("heading", {
          level: 1,
          name: "Yêu cầu đăng nhập (401)",
        }),
      ).toHaveFocus(),
    );
  });
});

describe("an Agent Mode report", () => {
  it("shows the report summary", async () => {
    const world = serveDetail();
    open();

    const summary = await region("Nhà thờ Đức Bà Sài Gòn");

    for (const text of [
      "Quá xa",
      "Phiên bản hiện tại (v2)",
      "Lập lịch với AI",
      "Agent Run",
      "Saigon Weekend",
    ]) {
      expect(within(summary).getByText(text)).toBeVisible();
    }
    expect(summary).toHaveTextContent("Linh · 10:15 18 thg 12, 2026");
    expect(within(summary).queryByRole("link")).toBeNull();
    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(title);
    expect(document.title).toBe(`${title} · TripMind`);
    expect(main().getByText(detail.reportId)).toBeVisible();
    expect(world.reads).toEqual([`/admin/stop-reports/${detail.reportId}`]);
  });

  it("shows the run and its counters", async () => {
    serveDetail();
    open();

    const run = await region();

    expect(
      definitions(run, [
        "Run ID",
        "Trạng thái",
        "Lượt gọi công cụ",
        "Vòng sửa lỗi",
        "Thời gian xử lý",
      ]),
    ).toEqual([evidence.runId, "Đã hoàn tất", "7", "1", "18.420 ms"]);
  });

  it.each([
    ["vi", evidenceTitle, ["Lượt gọi công cụ", "Vòng sửa lỗi"], "1.200"],
    [
      "en",
      "Sanitized Agent Run Evidence",
      ["Tool attempts", "Repair rounds"],
      "1,200",
    ],
  ])(
    "writes large counters in %s digits",
    async (locale, title, terms, count) => {
      serveDetail(() =>
        HttpResponse.json({
          ...agentReportDetail,
          runEvidence: {
            ...evidence,
            toolAttemptCount: 1200,
            repairRoundsUsed: 1200,
          },
        }),
      );
      open({ locale });

      expect(definitions(await region(title), terms)).toEqual([count, count]);
    },
  );

  it("shows every violation and repair round", async () => {
    serveDetail();
    open();
    await region();

    const [rain, gap] = items(violationsTitle);
    expect(rain).toHaveTextContent("outdoorRain");
    expect(definitions(rain!, ["Ngày", "Địa điểm", "Điểm dừng"])).toEqual([
      "1 thg 1, 2027",
      "p015",
      "Không ghi nhận",
    ]);
    expect(gap).toHaveTextContent("travelGap");
    expect(definitions(gap!, ["Ngày", "Địa điểm", "Điểm dừng"])).toEqual([
      "Không ghi nhận",
      "Không ghi nhận",
      stopId,
    ]);
    const [round] = items(repairsTitle);
    expect(within(round!).getByText("#1 · Thành công")).toBeVisible();
    expect(definition(round!, "Thời lượng")).toBe("3.150 ms");
  });

  it("lists the tool calls as labeled cards on a narrow screen", async () => {
    serveDetail();
    open();
    await region();

    expect(main().queryByRole("table")).toBeNull();
    expect(
      items(toolCallsTitle).map((card) => definitions(card, columns)),
    ).toEqual(calls);
  });

  it("colors each chip by what it says", async () => {
    serveDetail();
    open();
    await region();

    for (const [text, token] of [
      ["Đã hoàn tất", "--success"],
      ["outdoorRain", "--error"],
      ["#1 · Thành công", "--success"],
    ] as const) {
      expect(main().getByText(text).closest("span")?.className).toContain(
        token,
      );
    }
  });

  it("says when nothing was recorded", async () => {
    serveDetail(() =>
      HttpResponse.json({
        ...agentReportDetail,
        runEvidence: {
          ...evidence,
          status: "a_later_status",
          toolCalls: [],
          repairs: [],
          blockedViolations: [],
        },
      }),
    );
    open();

    const run = await region();

    expect(definition(run, "Trạng thái")).toBe("a_later_status");
    for (const text of [
      "Không ghi nhận vi phạm bị chặn.",
      "Không có vòng sửa lỗi nào.",
      "Không ghi nhận lượt gọi công cụ.",
    ]) {
      expect(within(run).getByText(text)).toBeVisible();
    }
    expect(within(run).queryByRole("list")).toBeNull();
  });

  it("uses English labels and formats", async () => {
    serveDetail();
    open({ locale: "en" });

    const run = await region("Sanitized Agent Run Evidence");

    expect(
      definitions(run, ["Status", "Tool attempts", "Processing time"]),
    ).toEqual(["Completed", "7", "18,420 ms"]);
    const [call] = items("Tool Calls");
    expect(definitions(call!, ["Origin", "Args Valid", "Time"])).toEqual([
      "Backend",
      "Valid",
      "Dec 17, 2026, 4:12 PM",
    ]);
  });
});

describe("the tool calls from 640 CSS px", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("form a captioned table in a named, focusable scroll region", async () => {
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: query === "(min-width: 640px)",
      media: query,
      addEventListener: () => {},
      removeEventListener: () => {},
    }));
    serveDetail();
    open();
    await region();

    const scroll = main().getByRole("region", { name: toolCallsTitle });
    expect(scroll).toHaveAttribute("tabindex", "0");
    const table = within(scroll).getByRole("table", { name: toolCallsTitle });
    expect(
      within(table)
        .getAllByRole("columnheader")
        .map((cell) => cell.textContent),
    ).toEqual(columns);
    const [, ...rows] = within(table).getAllByRole("row");
    expect(
      rows.map((row) => [...row.children].map((cell) => cell.textContent)),
    ).toEqual(calls);
    expect(
      main().queryByRole("list", { name: toolCallsTitle }),
    ).not.toBeInTheDocument();
  });
});

describe("other outcomes", () => {
  it("says no agent run applies to a Manual Mode report", async () => {
    serveDetail(() => HttpResponse.json(manualReportDetail));
    open();

    expect(await main().findByText(notice)).toBeVisible();
    expect(await region("Nhà thờ Đức Bà Sài Gòn")).toHaveTextContent(
      "Tự lập lịch",
    );
    expect(main().queryByRole("heading", { name: evidenceTitle })).toBeNull();
    expect(main().queryByText("Run ID")).toBeNull();
  });

  it("shows a missing report with the way back", async () => {
    const world = serveDetail(() => problem("stop-report-not-found", 404));
    open({ at: `${queue}/not-a-uuid` });

    expect(await main().findByRole("alert")).toHaveTextContent(
      "Không tìm thấy lịch trình hoặc báo cáo (404)",
    );
    expect(backLink()).toHaveAttribute("href", queue);
    expect(main().queryByRole("button", { name: "Thử lại" })).toBeNull();
    expect(world.reads).toEqual(["/admin/stop-reports/not-a-uuid"]);
  });

  it.each([
    ["a server error", () => problem("internal-error", 500)],
    ["a network failure", () => HttpResponse.error()],
  ])("retries after %s", async (_, failure) => {
    const world = serveDetail(() => failure());
    const user = open();
    expect(await main().findByRole("alert")).toHaveTextContent(
      "Không tải được báo cáo. Hãy thử lại.",
    );

    world.answer = () => HttpResponse.json(manualReportDetail);
    await user.click(main().getByRole("button", { name: "Thử lại" }));

    expect(await main().findByText(notice)).toBeVisible();
    expect(main().queryByRole("alert")).toBeNull();
  });
});

describe("the way back", () => {
  it("returns to the queue with the filters the report was opened from", async () => {
    server.use(
      http.get(`${api}/admin/stop-reports`, () =>
        HttpResponse.json({ items: [adminAgentReport], nextCursor: null }),
      ),
    );
    serveDetail();
    const user = open({ at: `${queue}?reason=too_far&mode=agent` });

    await user.click(
      await main().findByRole("link", { name: "Nhà thờ Đức Bà Sài Gòn" }),
    );
    expect(await heading(title)).toHaveFocus();
    await user.click(backLink());

    await heading("Quản trị báo cáo điểm dừng");
    expect(address()).toBe(`${queue}?reason=too_far&mode=agent`);
  });

  it("returns to the unfiltered queue after a direct visit", async () => {
    serveDetail();
    open();
    await region();

    expect(backLink()).toHaveAttribute("href", queue);
  });
});
