import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { formatVnd } from "@/shared/i18n";
import {
  api,
  plannerSessionId,
  problem,
  serveSession,
} from "../../tests/support/plans";
import {
  agentResult,
  proposal,
  proposalRun,
  proposalSession,
  resultViolation,
  resultWarning,
  travelers,
} from "../../tests/support/proposalFixtures";
import { server } from "../../tests/support/server";

vi.mock("@/app/config/env", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/app/config/env")>();
  return {
    ...actual,
    getAppEnv: () => ({ ...actual.getAppEnv(), agentMode: true }),
  };
});

const workspacePath = `/plans/${plannerSessionId}`;
const people = travelers(2);
const spendingTitle = "Chi phí theo lượt kiểm tra của trợ lý";

/** A finished run whose result can be read. */
const completed = (overrides: Record<string, unknown> = {}) =>
  proposalRun({
    progressRevision: 6,
    state: "completed",
    phase: "generation",
    resultAvailable: true,
    actions: {
      editSelection: false,
      confirmSelection: false,
      adoptResult: false,
    },
    ...overrides,
  });

const limitOutcome = (code: string) => ({
  code,
  message: "Lịch giữ lại đã được kiểm tra.",
  severity: "error",
});

let resultReads = 0;

function serve({
  run = () => completed(),
  result = () => HttpResponse.json(checked()),
  inputRevision = 1,
}: {
  run?: () => Record<string, unknown>;
  result?: () => Response | Promise<Response>;
  inputRevision?: number;
} = {}) {
  server.use(
    http.get(`${api}/planning-sessions/:id`, () =>
      HttpResponse.json({ ...proposalSession(people), inputRevision }),
    ),
    http.get(`${api}/planning-sessions/:id/agent-runs/:runId`, () =>
      HttpResponse.json(run()),
    ),
    http.get(`${api}/planning-sessions/:id/agent-runs/:runId/proposal`, () =>
      HttpResponse.json(proposal(people)),
    ),
    http.get(`${api}/planning-sessions/:id/agent-runs/:runId/result`, () => {
      resultReads += 1;
      return result();
    }),
  );
}

// `agentRunsApi.test.ts` checks that the client accepts these fixtures.
const checked = (overrides: Parameters<typeof agentResult>[1] = {}) =>
  agentResult(people, overrides);

const answer = (overrides: Parameters<typeof agentResult>[1]) => () =>
  HttpResponse.json(checked(overrides));

function renderRoute(locale?: "en") {
  localStorage.clear();
  if (locale) localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[`${workspacePath}/agent`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const resultRegion = (name = "Kết quả lập lịch") =>
  screen.findByRole("region", { name });
const link = (name: string) => screen.queryByRole("link", { name });
const reviewLinks = () => [link("Xem lại và lưu"), link("Chỉnh lịch trình")];
const draftLink = () =>
  screen.queryAllByRole("link", {
    name: "Mở kế hoạch để chỉnh lịch hoặc yêu cầu đề xuất mới",
  });
const candidates = () =>
  screen.queryByRole("list", { name: "Địa điểm đề xuất" });
const reopen = () =>
  screen.queryByRole("button", { name: "Xem lại địa điểm đã chọn" });

beforeEach(() => {
  resultReads = 0;
  serveSession("member");
});

afterEach(() => {
  server.events.removeAllListeners();
});

describe("Agent result: days and checks", () => {
  it("shows each day by trip date with its stops and times", async () => {
    serve();
    renderRoute();

    const result = await resultRegion();
    const first = await within(result).findByRole("list", {
      name: "Ngày 1 · 12 thg 12, 2026",
    });
    const stops = within(first).getAllByRole("listitem", { name: /./ });
    expect(stops).toHaveLength(2);
    expect(stops[0]).toHaveTextContent("09:00–10:00");
    expect(stops[0]).toHaveTextContent("Bảo tàng Chứng tích Chiến tranh");
    expect(stops[1]).toHaveTextContent("11:00–12:00");
    expect(
      within(result).getByRole("list", { name: "Ngày 2 · 13 thg 12, 2026" }),
    ).toHaveTextContent("10:00–11:00");
    // The folded proposal is mounted too, so look for copies among hidden
    // content as well, and for the shown ones outside it.
    await screen.findByRole("list", {
      name: "Địa điểm đề xuất",
      hidden: true,
    });
    const steps = { name: "Các bước lập lịch" };
    expect(screen.getByRole("list", steps)).toBeVisible();
    expect(
      screen.getAllByRole("list", { ...steps, hidden: true }),
    ).toHaveLength(1);
    expect(
      screen.getByRole("list", { name: "Thông tin chuyến đi" }),
    ).toBeVisible();
  });

  it("uses the English dates and check wording", async () => {
    serve();
    renderRoute("en");

    const result = await resultRegion("Itinerary result");
    expect(
      await within(result).findByRole("list", {
        name: "Day 1 · Dec 12, 2026",
      }),
    ).toBeVisible();
    expect(within(result).getByText("Checked: valid")).toBeVisible();
  });

  it("shows a date outside the trip without a day number", async () => {
    const body = checked();
    body.itinerary[1]!.date = "2026-12-20";
    serve({ result: () => HttpResponse.json(body) });
    renderRoute();

    expect(
      await screen.findByRole("list", { name: "20 thg 12, 2026" }),
    ).toBeVisible();
  });

  it("says that a result has no stops", async () => {
    serve({
      result: () => HttpResponse.json({ ...checked(), itinerary: [] }),
    });
    renderRoute();

    expect(await screen.findByText("Chưa có điểm dừng.")).toBeVisible();
  });

  it.each([
    ["valid", "Đã kiểm tra: hợp lệ", false],
    ["invalid", "Đã kiểm tra: có vi phạm (1)", true],
    ["unchecked", "Chưa kiểm tra xong", false],
  ] as const)(
    "states a %s check as text and lists what it found",
    async (state, label, violating) => {
      serve({ result: answer({ state }) });
      renderRoute();

      const result = await resultRegion();
      expect(await within(result).findByText(label)).toBeVisible();
      expect(within(result).getByText(resultWarning)).toBeVisible();
      expect(within(result).queryAllByText(resultViolation)).toHaveLength(
        violating ? 1 : 0,
      );
      if (violating) {
        expect(
          within(result).getByText("Tại Bảo tàng Chứng tích Chiến tranh"),
        ).toBeVisible();
      }
    },
  );

  it("labels the spending as the run check, apart from Save", async () => {
    serve();
    renderRoute();

    const spending = await screen.findByRole("region", {
      name: spendingTitle,
    });
    // The text matcher reads non-breaking spaces as plain ones.
    const money = (amount: number) =>
      formatVnd(amount, "vi").replace(/\s/g, " ");
    expect(spending).toHaveTextContent(
      `Tổng theo lượt kiểm tra: ${money(240000)}`,
    );
    expect(spending).toHaveTextContent(money(120000));
    expect(spending).toHaveTextContent(
      "Đây không phải ước tính dùng để lưu. Trang kế hoạch sẽ kiểm tra lại trước khi lưu.",
    );
  });
});

describe("Agent result: limits", () => {
  it.each([
    ["toolLimit", "Đã đạt giới hạn lượt dùng công cụ", "limited"],
    ["processingLimit", "Đã đạt giới hạn thời gian xử lý", "limited"],
    ["repairLimit", "Đã đạt giới hạn số lần sửa lịch", "limited"],
    ["providerLimit", "Dịch vụ AI đã đạt hạn mức", "failed"],
    ["providerUnavailable", "Lượt chạy gặp lỗi", "failed"],
  ])("names the %s outcome in a notice", async (code, title, state) => {
    serve({
      run: () => completed({ state, outcome: limitOutcome(code) }),
      result: answer({ state: "invalid" }),
    });
    renderRoute();

    const notice = await screen.findByRole("alert");
    expect(notice).toHaveTextContent(title);
    expect(notice).toHaveTextContent("Lịch giữ lại đã được kiểm tra.");
    expect(
      await screen.findByText("Đã kiểm tra: có vi phạm (1)"),
    ).toBeVisible();
  });
});

describe("Agent result: what it offers", () => {
  it("opens the workspace draft from an applied valid result", async () => {
    serve();
    renderRoute();
    await screen.findByText("Đã kiểm tra: hợp lệ");

    for (const offered of reviewLinks()) {
      expect(offered).toHaveAttribute("href", workspacePath);
    }
  });

  it.each([
    ["was not applied", { appliedDraftRevision: null }, 1],
    ["has violations", { state: "invalid" }, 1],
    ["is a preview", { state: "unchecked" }, 1],
    ["belongs to earlier trip details", {}, 2],
  ] as const)(
    "offers no review or edit for a result that %s",
    async (_name, overrides, inputRevision) => {
      serve({ result: answer(overrides), inputRevision });
      renderRoute();
      await resultRegion();
      await screen.findByText(resultWarning);

      expect(reviewLinks()).toEqual([null, null]);
    },
  );

  it("keeps Edit but no review for an adopted result", async () => {
    serve({ result: answer({ state: "invalid", appliedDraftRevision: 2 }) });
    renderRoute();

    expect(
      await screen.findByRole("link", { name: "Chỉnh lịch trình" }),
    ).toHaveAttribute("href", workspacePath);
    expect(link("Xem lại và lưu")).not.toBeInTheDocument();
  });

  it("says that a preview is for reading only", async () => {
    serve({ result: answer({ state: "unchecked" }) });
    renderRoute();

    expect(
      await screen.findByText(
        "Đây là bản xem trước để tham khảo vì chưa kiểm tra xong.",
      ),
    ).toBeVisible();
    expect(
      screen.queryByRole("region", { name: spendingTitle }),
    ).not.toBeInTheDocument();
    expect(draftLink()).toEqual([]);
  });

  it.each([
    ["a failed run", "failed", false],
    ["a limited run", "limited", false],
    ["an unavailable result", "completed", true],
  ])(
    "keeps the alternatives for %s without a result",
    async (_name, state, available) => {
      serve({
        run: () =>
          completed({
            state,
            resultAvailable: available,
            outcome: limitOutcome("toolLimit"),
          }),
        result: () => problem("agent-result-unavailable", 409),
      });
      renderRoute();

      await waitFor(() => expect(draftLink()).toHaveLength(1));
      expect(draftLink()[0]).toHaveAttribute("href", workspacePath);
      expect(screen.getByRole("alert")).toHaveTextContent(
        "Lịch giữ lại đã được kiểm tra.",
      );
      expect(resultReads).toBe(available ? 1 : 0);
      expect(reviewLinks()).toEqual([null, null]);
    },
  );

  it("links once when a run without a result was also replaced", async () => {
    serve({
      run: () => completed({ state: "failed", resultAvailable: false }),
      inputRevision: 2,
    });
    renderRoute();

    await waitFor(() => expect(draftLink()).toHaveLength(1));
  });

  it("offers a retry when the result cannot be read", async () => {
    const user = userEvent.setup();
    let broken = true;
    serve({
      result: () =>
        broken ? problem("internal-error", 500) : HttpResponse.json(checked()),
    });
    renderRoute();
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Không đọc được kết quả.",
    );

    broken = false;
    await user.click(screen.getByRole("button", { name: "Thử lại" }));

    expect(await screen.findByText("Đã kiểm tra: hợp lệ")).toBeVisible();
  });

  it("keeps the proposal behind a control while reselection is open", async () => {
    const user = userEvent.setup();
    serve({
      run: () =>
        completed({
          actions: {
            editSelection: true,
            confirmSelection: true,
            adoptResult: false,
          },
        }),
    });
    renderRoute();
    await screen.findByText("Đã kiểm tra: hợp lệ");
    await waitFor(() => expect(reopen()).toBeVisible());
    expect(candidates()).not.toBeInTheDocument();

    await user.click(reopen()!);

    expect(candidates()).toBeVisible();
    expect(reopen()).toHaveAttribute("aria-expanded", "true");
  });

  it("leaves the proposal out when reselection is closed", async () => {
    serve();
    renderRoute();
    await screen.findByText("Đã kiểm tra: hợp lệ");

    expect(candidates()).not.toBeInTheDocument();
    expect(reopen()).not.toBeInTheDocument();
  });
});

describe("Agent result: after reconfirmation", () => {
  /** Serves the run's stream; the test writes the next snapshot into it. */
  function serveEvents() {
    const streams: ((snapshot: unknown) => void)[] = [];
    server.use(
      http.get(`${api}/planning-sessions/:id/agent-runs/:runId/events`, () => {
        let controller!: ReadableStreamDefaultController<Uint8Array>;
        const body = new ReadableStream<Uint8Array>({
          start(value) {
            controller = value;
          },
        });
        streams.push((snapshot) => {
          const { progressRevision } = snapshot as { progressRevision: number };
          controller.enqueue(
            new TextEncoder().encode(
              `id: ${progressRevision}\nevent: progress\ndata: ${JSON.stringify(snapshot)}\n\n`,
            ),
          );
        });
        return new HttpResponse(body, {
          headers: { "Content-Type": "text/event-stream" },
        });
      }),
    );
    return streams;
  }

  const reselectable = {
    editSelection: true,
    confirmSelection: true,
    adoptResult: false,
  };
  const earlierNote = "Đây là kết quả trước đó. Lịch mới đang được tạo.";

  /** Opens the kept proposal and confirms it again on the same run. */
  async function reconfirm(
    available: boolean,
    result: () => Response | Promise<Response>,
  ) {
    const user = userEvent.setup();
    const generating = () =>
      completed({
        progressRevision: 7,
        state: "queued",
        milestone: "queued",
        resultAvailable: available,
      });
    let current = completed({ actions: reselectable });
    serve({ run: () => current, result });
    server.use(
      http.post(
        `${api}/planning-sessions/:id/agent-runs/:runId/confirmation`,
        () => {
          current = generating();
          return HttpResponse.json(current, { status: 202 });
        },
      ),
    );
    const streams = serveEvents();
    renderRoute();
    await user.click(
      await screen.findByRole("button", { name: "Xem lại địa điểm đã chọn" }),
    );
    const confirm = await screen.findByRole("button", {
      name: "Xác nhận và tạo lịch",
    });
    await user.click(confirm);
    await waitFor(() => expect(streams).toHaveLength(1));
    const finish = () => {
      current = completed({
        progressRevision: 8,
        actions: reselectable,
      });
      streams[0]!(current);
    };
    return { finish };
  }

  it.each([true, false])(
    "keeps the earlier result while generating with resultAvailable %s",
    async (available) => {
      let body = checked();
      const { finish } = await reconfirm(available, () =>
        HttpResponse.json(body),
      );

      expect(await screen.findByText(earlierNote)).toBeVisible();
      expect(screen.getByText(/09:00–10:00/)).toBeVisible();
      expect(link("Về kế hoạch")).toHaveAttribute("href", workspacePath);
      expect(reviewLinks()).toEqual([null, null]);

      body = checked({ resultRevision: 8, first: 480 });
      finish();

      expect(await screen.findByText(/08:00–09:00/)).toBeVisible();
      expect(screen.queryByText(/09:00–10:00/)).not.toBeInTheDocument();
      expect(screen.queryByText(earlierNote)).not.toBeInTheDocument();
      // Confirm had the focus and is folded away with the proposal.
      expect(reopen()).toHaveFocus();
    },
  );

  it("is not overtaken by a slow read of the earlier result", async () => {
    let release!: (response: Response) => void;
    let reads = 0;
    const { finish } = await reconfirm(false, () => {
      reads += 1;
      return reads === 1
        ? new Promise<Response>((resolve) => {
            release = resolve;
          })
        : HttpResponse.json(checked({ resultRevision: 8, first: 480 }));
    });

    finish();
    expect(await screen.findByText(/08:00–09:00/)).toBeVisible();
    release(HttpResponse.json(checked()));

    await new Promise((resolve) => setTimeout(resolve, 100));
    expect(screen.getByText(/08:00–09:00/)).toBeVisible();
    expect(screen.queryByText(/09:00–10:00/)).not.toBeInTheDocument();
  });
});
