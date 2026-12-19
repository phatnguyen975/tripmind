import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, useLocation } from "react-router";
import { describe, expect, it } from "vitest";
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
  adminManualReport,
} from "../../tests/support/stopFeedbackFixtures";

const path = "/admin/stop-reports";
const title = "Quản trị báo cáo điểm dừng";
const invalidQuery =
  "Tham số lọc không hợp lệ (400 invalid-stop-report-query). Vui lòng kiểm tra lại bộ lọc.";
const scheduleId = adminAgentReport.scheduleId;
const runId = adminAgentReport.originatingRunId;

const first = adminAgentReport;
const second = {
  ...adminManualReport,
  isCurrentRevision: false,
  reason: "closed",
  stop: {
    ...adminManualReport.stop,
    place: {
      ...adminManualReport.stop.place,
      nameVi: "Bến Nhà Rồng",
      nameEn: null,
    },
  },
};
const third = {
  ...adminAgentReport,
  reportId: "8e1c4a90-2d3f-4b7a-9c5e-000000000003",
  reason: "poor_fit",
};

type Report = typeof first | typeof second;

const json = (items: Report[], nextCursor: string | null = null) =>
  HttpResponse.json({ items, nextCursor });

/** Serves `GET /admin/stop-reports` and records the query of each read. */
function serveReports(
  answer: (query: URLSearchParams) => Response = () => json([first, second]),
) {
  const world = { answer, reads: [] as string[] };
  server.use(
    http.get(`${api}/admin/stop-reports`, ({ request }) => {
      const url = new URL(request.url);
      world.reads.push(url.search);
      return world.answer(url.searchParams);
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

/** The report cards, once `count` of them are shown. */
async function cards(count: number) {
  await waitFor(() =>
    expect(main().getAllByRole("listitem")).toHaveLength(count),
  );
  return main().getAllByRole("listitem");
}

const select = (name: RegExp) => main().findByRole("combobox", { name });
const scheduleInput = () =>
  main().getByRole("textbox", { name: "Mã lịch trình (scheduleId)" });
const runInput = () => main().getByRole("textbox", { name: "Mã chạy (runId)" });
const button = (name: string) => main().getByRole("button", { name });
const heading = (name: string) =>
  screen.findByRole("heading", { level: 1, name });
const denial = () => heading("Không có quyền truy cập (403)");
const signInRequired = () => heading("Yêu cầu đăng nhập (401)");

async function choose(
  user: ReturnType<typeof userEvent.setup>,
  filter: RegExp,
  option: string,
) {
  await user.click(await select(filter));
  await user.click(screen.getByRole("option", { name: option }));
}

describe("the Stop reports navigation and route", () => {
  it("opens the queue from the admin navigation with a focused heading", async () => {
    serveReports();
    const user = open({ at: "/credits" });

    const link = await screen.findByRole("link", {
      name: "Báo cáo điểm dừng",
    });
    expect(link).toHaveAttribute("href", path);
    await user.click(link);

    expect(await heading(title)).toHaveFocus();
    expect(document.title).toBe(`${title} · TripMind`);
    await cards(2);
  });

  it.each(["member", "business", null] as const)(
    "shows no link to a %s viewer",
    async (role) => {
      open({ at: "/credits", role });

      await (role
        ? screen.findByRole("button", { name: /Minh/ })
        : screen.findByRole("heading", { level: 1 }));
      expect(
        screen.queryByRole("link", { name: "Báo cáo điểm dừng" }),
      ).toBeNull();
    },
  );
});

describe("who may see the queue", () => {
  it("asks a signed-out visitor to sign in without reading", async () => {
    const world = serveReports();
    open({ role: null });

    expect(await signInRequired()).toBeVisible();
    expect(main().getByRole("link", { name: "Đăng nhập" })).toHaveAttribute(
      "href",
      "/signin",
    );
    expect(world.reads).toEqual([]);
  });

  it.each(["member", "business"] as const)(
    "denies a %s account without reading",
    async (role) => {
      const world = serveReports();
      open({ role });

      expect(await denial()).toBeVisible();
      expect(main().queryByRole("combobox")).toBeNull();
      expect(world.reads).toEqual([]);
    },
  );

  it("shows the same denial and no reports on a 403", async () => {
    serveReports(() => problem("access-denied", 403));
    open();

    expect(await denial()).toBeVisible();
    expect(main().queryByRole("combobox")).toBeNull();
    expect(main().queryByRole("listitem")).toBeNull();
  });

  it("takes the reports away when a later page is refused", async () => {
    serveReports((query) =>
      query.has("cursor")
        ? problem("access-denied", 403)
        : json([first], "next"),
    );
    const user = open();
    await cards(1);

    await user.click(button("Xem thêm"));

    expect(await denial()).toHaveFocus();
    expect(main().queryByRole("listitem")).toBeNull();
  });

  it("ends the session on a 401", async () => {
    serveReports(() => problem("invalid-access-token", 401));
    open();

    expect(await signInRequired()).toHaveFocus();
    expect(main().queryByRole("listitem")).toBeNull();
  });
});

describe("the queue", () => {
  it("describes each report and links to its detail", async () => {
    serveReports();
    open();
    const [agent, manual] = await cards(2);

    for (const text of [
      "Quá xa",
      "Phiên bản hiện tại (v2)",
      "Lập lịch với AI",
      "Saigon Weekend",
      "Agent Run",
    ]) {
      expect(within(agent!).getByText(text)).toBeVisible();
    }
    expect(agent).toHaveTextContent("Linh · 10:15 18 thg 12, 2026");
    for (const text of [
      "Đã đóng cửa",
      "Phiên bản cũ (v1)",
      "Tự lập lịch",
      "Cá nhân",
    ]) {
      expect(within(manual!).getByText(text)).toBeVisible();
    }
    expect(within(manual!).queryByText("Agent Run")).toBeNull();
    for (const [card, name, report] of [
      [agent!, "Nhà thờ Đức Bà Sài Gòn", first],
      [manual!, "Bến Nhà Rồng", second],
    ] as const) {
      expect(within(card).getByRole("link", { name })).toHaveAttribute(
        "href",
        `${path}/${report.reportId}`,
      );
    }
  });

  it("colors each chip by what it says", async () => {
    serveReports();
    open();
    const [agent, manual] = await cards(2);

    for (const [card, text, token] of [
      [agent!, "Quá xa", "--error"],
      [agent!, "Phiên bản hiện tại (v2)", "--success"],
      [agent!, "Agent Run", "--success"],
      [manual!, "Phiên bản cũ (v1)", "--pending"],
      [manual!, "Tự lập lịch", "--soft"],
    ] as const) {
      expect(within(card).getByText(text).className).toContain(token);
    }
  });

  it("uses English labels and place names", async () => {
    serveReports();
    open({ locale: "en" });
    const [agent] = await cards(2);

    expect(screen.getByRole("heading", { level: 1 })).toHaveTextContent(
      "Stop report administration",
    );
    for (const text of [
      "Too far away",
      "Current revision (v2)",
      "Plan with AI",
      "Saigon Notre-Dame Cathedral Basilica",
    ]) {
      expect(within(agent!).getByText(text)).toBeVisible();
    }
  });

  it("adds the next page with the same filters", async () => {
    const world = serveReports((query) =>
      query.has("cursor") ? json([third]) : json([first, second], "c2+="),
    );
    const user = open({ at: `${path}?mode=agent` });
    await cards(2);

    await user.click(button("Xem thêm"));
    const added = (await cards(3))[2]!;

    expect(added).toHaveTextContent("Không phù hợp");
    expect(added).toHaveFocus();
    expect(world.reads).toEqual(["?mode=agent", "?mode=agent&cursor=c2%2B%3D"]);
    expect(main().queryByRole("button", { name: "Xem thêm" })).toBeNull();
    expect(address()).toBe(`${path}?mode=agent`);
  });
});

describe("the queue filters", () => {
  it("applies a chosen reason and mode at once and keeps them in the URL", async () => {
    const world = serveReports();
    const user = open();
    await cards(2);

    await choose(user, /^Lý do/, "Quá xa");
    await waitFor(() => expect(world.reads.at(-1)).toBe("?reason=too_far"));
    expect(address()).toBe(`${path}?reason=too_far`);

    await choose(user, /^Chế độ/, "Lập lịch với AI");
    await waitFor(() =>
      expect(world.reads.at(-1)).toBe("?reason=too_far&mode=agent"),
    );
    expect(address()).toBe(`${path}?reason=too_far&mode=agent`);

    await choose(user, /^Lý do/, "Tất cả");
    await waitFor(() => expect(address()).toBe(`${path}?mode=agent`));
  });

  it("applies the typed identifiers, trimmed, with the button or Enter", async () => {
    const world = serveReports();
    const user = open();
    await cards(2);

    await user.type(scheduleInput(), `  ${scheduleId} `);
    expect(world.reads).toEqual([""]);
    await user.click(button("Áp dụng bộ lọc"));
    await waitFor(() =>
      expect(world.reads.at(-1)).toBe(`?scheduleId=${scheduleId}`),
    );
    expect(scheduleInput()).toHaveValue(scheduleId);

    await user.type(runInput(), `${runId}{Enter}`);
    await waitFor(() =>
      expect(world.reads.at(-1)).toBe(
        `?scheduleId=${scheduleId}&runId=${runId}`,
      ),
    );
    expect(address()).toBe(`${path}?scheduleId=${scheduleId}&runId=${runId}`);
    expect(runInput()).toHaveFocus();
  });

  it("keeps an identifier that is not applied yet when a reason is chosen", async () => {
    const world = serveReports();
    const user = open();
    await cards(2);

    await user.type(runInput(), "half");
    await choose(user, /^Lý do/, "Quá xa");

    await waitFor(() => expect(world.reads.at(-1)).toBe("?reason=too_far"));
    expect(runInput()).toHaveValue("half");
  });

  it("reads the filters from the URL, and nothing else", async () => {
    const world = serveReports();
    open({
      at: `${path}?reason=closed&mode=manual&scheduleId=${scheduleId}&runId=${runId}&limit=5&cursor=x`,
    });
    await cards(2);

    expect(world.reads).toEqual([
      `?reason=closed&mode=manual&scheduleId=${scheduleId}&runId=${runId}`,
    ]);
    expect(await select(/^Lý do/)).toHaveTextContent("Đã đóng cửa");
    expect(await select(/^Chế độ/)).toHaveTextContent("Tự lập lịch");
    expect(scheduleInput()).toHaveValue(scheduleId);
    expect(runInput()).toHaveValue(runId);
  });

  it("ignores a reason or mode in the URL that it does not offer", async () => {
    const world = serveReports();
    open({ at: `${path}?reason=crowded&mode=auto` });
    await cards(2);

    expect(world.reads).toEqual([""]);
    expect(await select(/^Lý do/)).toHaveTextContent("Tất cả");
    expect(await select(/^Chế độ/)).toHaveTextContent("Tất cả");
  });

  it("alerts on a malformed identifier and stays editable", async () => {
    const world = serveReports((query) =>
      query.get("runId") === "RUN-42"
        ? problem("invalid-stop-report-query", 400)
        : json([first]),
    );
    const user = open();
    await cards(1);

    await user.type(runInput(), "RUN-42{Enter}");

    expect(await main().findByRole("alert")).toHaveTextContent(invalidQuery);
    expect(world.reads.at(-1)).toBe("?runId=RUN-42");
    expect(main().queryByRole("button", { name: "Thử lại" })).toBeNull();

    await user.clear(runInput());
    await user.click(button("Áp dụng bộ lọc"));
    await cards(1);
    expect(main().queryByRole("alert")).toBeNull();
    expect(address()).toBe(path);
  });

  it("clears every filter from an empty result", async () => {
    const world = serveReports((query) =>
      query.size ? json([]) : json([first]),
    );
    const user = open({
      at: `${path}?reason=closed&mode=manual&scheduleId=${scheduleId}&runId=${runId}`,
    });
    expect(
      await main().findByText("Chưa có báo cáo nào phù hợp."),
    ).toBeVisible();

    await user.click(button("Xóa bộ lọc"));

    await cards(1);
    expect(world.reads.at(-1)).toBe("");
    expect(address()).toBe(path);
    expect(scheduleInput()).toHaveValue("");
    expect(runInput()).toHaveValue("");
    expect(await select(/^Lý do/)).toHaveTextContent("Tất cả");
    expect(screen.getByRole("heading", { level: 1 })).toHaveFocus();
  });

  it("offers no clearing when nothing is filtered", async () => {
    serveReports(() => json([]));
    open();

    expect(
      await main().findByText("Chưa có báo cáo nào phù hợp."),
    ).toBeVisible();
    expect(main().queryByRole("button", { name: "Xóa bộ lọc" })).toBeNull();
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

    world.answer = () => json([first]);
    await user.click(button("Thử lại"));

    await cards(1);
    expect(main().queryByRole("alert")).toBeNull();
  });
});
