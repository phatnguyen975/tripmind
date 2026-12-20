import {
  render,
  screen,
  waitFor,
  within,
  type RenderResult,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  plannerSession,
  plannerSessionId,
  problem,
  serveSession,
  stopUuid,
  type PlannerSessionFixture,
} from "../../tests/support/plans";
import { server } from "../../tests/support/server";

const runId = "125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";

/** An allowance read: runs are left unless the overrides say otherwise. */
function allowance(overrides: Record<string, unknown> = {}) {
  return {
    scope: "individual",
    status: "available",
    dailyLimit: 5,
    used: 3,
    remaining: 2,
    accountingDate: "2026-12-20",
    resetAt: "2026-12-21T00:00:00+07:00",
    ...overrides,
  };
}

const answer =
  (overrides: Record<string, unknown> = {}) =>
  () =>
    HttpResponse.json(allowance(overrides));
const exhausted = answer({ status: "exhausted", used: 5, remaining: 0 });
const paused = answer({
  status: "disabled",
  dailyLimit: 0,
  used: 0,
  remaining: 0,
});
const newDay = answer({
  used: 0,
  remaining: 5,
  accountingDate: "2026-12-21",
  resetAt: "2026-12-22T00:00:00+07:00",
});

/** Answers each allowance read with the next response, then repeats the last. */
function serveAllowance(...responses: (() => Response | Promise<Response>)[]) {
  const reads: string[] = [];
  server.use(
    http.get(
      `${api}/planning-sessions/:id/agent-allowance`,
      async ({ request }) => {
        reads.push(request.url);
        const respond = responses[reads.length - 1] ?? responses.at(-1);
        return respond!();
      },
    ),
  );
  return reads;
}

function serveWorkspace(fixture: PlannerSessionFixture = {}) {
  server.use(
    http.get(`${api}/planning-sessions/:id`, () =>
      HttpResponse.json(plannerSession({ mode: "agent", ...fixture })),
    ),
  );
}

const queuedRun = {
  runId,
  inputRevision: 1,
  progressRevision: 1,
  state: "queued",
  phase: "proposal",
  milestone: "queued",
  proposalAvailable: false,
  resultAvailable: false,
  actions: {
    editSelection: false,
    confirmSelection: false,
    adoptResult: false,
  },
  selectionRevision: null,
  outcome: null,
};

/** Records each Start's key and answers with the next response. */
function serveStarts(...responses: (() => Response)[]) {
  const keys: string[] = [];
  server.use(
    http.post(`${api}/planning-sessions/:id/agent-runs`, ({ request }) => {
      keys.push(request.headers.get("Idempotency-Key") ?? "");
      const respond = responses[keys.length - 1] ?? responses.at(-1);
      return respond
        ? respond()
        : HttpResponse.json(queuedRun, { status: 202 });
    }),
  );
  server.use(
    http.get(`${api}/planning-sessions/:id/agent-runs/:runId`, () =>
      HttpResponse.json(queuedRun),
    ),
  );
  return keys;
}

function renderWorkspace(): RenderResult {
  localStorage.clear();
  return render(
    <MemoryRouter initialEntries={[`/plans/${plannerSessionId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const anySpaces = (text: string) =>
  new RegExp(`^${text.replace(/[.]/g, "\\.").replaceAll(" ", "\\s")}$`);
const panel = () => screen.findByRole("region", { name: "Trợ lý lập lịch" });
const group = () =>
  screen.findByRole("group", { name: "Lượt Agent Mode hôm nay" });
const startButton = () => screen.getByRole("button", { name: "Tìm địa điểm" });
const refreshButton = () =>
  screen.getByRole("button", { name: "Làm mới số lượt" });
const expectHeld = () =>
  expect(startButton()).toHaveAttribute("aria-disabled", "true");
const expectAvailable = () =>
  expect(startButton()).not.toHaveAttribute("aria-disabled", "true");

beforeEach(() => {
  serveSession("member");
});

afterEach(() => {
  vi.useRealTimers();
});

describe("Agent allowance: runs left", () => {
  it("shows the chip, the runs left and the reset time, with Start enabled", async () => {
    serveWorkspace();
    serveAllowance(answer());
    renderWorkspace();
    const shown = await group();
    expect(await within(shown).findByText("Còn lượt")).toBeVisible();
    expect(shown).toHaveTextContent(
      "Còn 2 trong 5 lượt cá nhân hôm nay. Đặt lại lúc 00:00 ngày 21/12/2026.",
    );
    expectAvailable();
    expect(startButton()).not.toHaveAccessibleDescription();
  });

  it("names the group and says the runs are shared", async () => {
    serveWorkspace({ scope: "group" });
    serveAllowance(
      answer({ scope: "group", dailyLimit: 10, used: 9, remaining: 1 }),
    );
    renderWorkspace();
    const shown = await group();
    await within(shown).findByText("Còn lượt");
    expect(shown).toHaveTextContent(
      "Còn 1 trong 10 lượt dùng chung của nhóm Saigon Weekend hôm nay.",
    );
  });

  it("holds Start while the first read is pending", async () => {
    serveWorkspace();
    serveAllowance(async () => {
      await delay(100);
      return HttpResponse.json(allowance());
    });
    const starts = serveStarts();
    const user = userEvent.setup();
    renderWorkspace();
    await panel();
    expectHeld();
    await user.click(startButton());
    await waitFor(expectAvailable);
    expect(starts).toEqual([]);
  });
});

describe("Agent allowance: no runs left", () => {
  it.each([
    [
      "used up",
      exhausted,
      "Hết lượt hôm nay",
      "Bạn đã dùng hết lượt Agent Mode cá nhân hôm nay. Có thể bắt đầu lượt mới sau 00:00 ngày 21/12/2026.",
    ],
    [
      "paused",
      paused,
      "Đang tạm khoá",
      "Quản trị viên đang tạm khoá lượt Agent Mode cá nhân mới. Thời điểm đặt lại không mở lại lượt.",
    ],
  ])(
    "disables Start with a described reason and a Manual Mode path when %s",
    async (_state, respond, chip, reason) => {
      serveWorkspace();
      serveAllowance(respond);
      const starts = serveStarts();
      const user = userEvent.setup();
      renderWorkspace();
      const region = await panel();
      expect(await within(region).findByText(chip)).toBeVisible();
      expectHeld();
      // The reset time does not wrap, so it holds non-breaking spaces.
      expect(startButton()).toHaveAccessibleDescription(
        anySpaces(
          `${reason} Bạn vẫn có thể chỉnh bản nháp trong trình soạn thảo bên dưới hoặc tạo kế hoạch thủ công.`,
        ),
      );
      expect(
        within(region).getByRole("link", { name: "tạo kế hoạch thủ công" }),
      ).toHaveAttribute("href", "/plans/new");
      await user.click(startButton());
      startButton().focus();
      await user.keyboard("{Enter}");
      await delay(50);
      expect(starts).toEqual([]);
    },
  );

  it("leaves the reset time out of the sentence while paused", async () => {
    serveWorkspace();
    serveAllowance(paused);
    renderWorkspace();
    const shown = await group();
    await within(shown).findByText("Đang tạm khoá");
    expect(shown).toHaveTextContent("Còn 0 trong 0 lượt cá nhân hôm nay.");
    expect(shown).not.toHaveTextContent("Đặt lại lúc");
  });

  it("still resends an unconfirmed Start, which may already be counted", async () => {
    serveWorkspace();
    serveAllowance(answer({ used: 4, remaining: 1 }), exhausted);
    const starts = serveStarts(() => HttpResponse.error());
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await within(region).findByText("Còn lượt");
    await user.click(startButton());
    await within(region).findByRole("alert");
    await user.click(refreshButton());
    await within(region).findByText("Hết lượt hôm nay");
    expectHeld();

    await user.click(within(region).getByRole("button", { name: "Thử lại" }));
    await waitFor(() => expect(starts).toHaveLength(2));
    expect(starts[1]).toBe(starts[0]);
  });
  it("does not resend a Start the queue refused once no runs are left", async () => {
    serveWorkspace();
    serveAllowance(answer({ used: 4, remaining: 1 }), exhausted);
    const starts = serveStarts(() => problem("agent-queue-unavailable", 503));
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await within(region).findByText("Còn lượt");
    await user.click(startButton());
    await within(region).findByRole("alert");
    await user.click(refreshButton());
    await within(region).findByText("Hết lượt hôm nay");

    await user.click(within(region).getByRole("button", { name: "Thử lại" }));
    await delay(50);
    expect(starts).toHaveLength(1);
    expect(startButton()).toHaveFocus();
  });
});

describe("Agent allowance: refresh", () => {
  it("names the refresh button and shows its tooltip on focus", async () => {
    serveWorkspace();
    serveAllowance(answer());
    const user = userEvent.setup();
    renderWorkspace();
    await within(await group()).findByText("Còn lượt");
    refreshButton().blur();
    await user.tab({ shift: true });
    refreshButton().focus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      "Làm mới số lượt",
    );
  });

  it("enables Start after a new day is read, keeping focus and announcing it", async () => {
    serveWorkspace();
    const reads = serveAllowance(exhausted, async () => {
      await delay(100);
      return newDay();
    });
    const starts = serveStarts();
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await within(region).findByText("Hết lượt hôm nay");

    await user.click(refreshButton());
    // The last values stay while the new read is on its way.
    expect(within(region).getByText("Hết lượt hôm nay")).toBeVisible();
    expectHeld();
    expect(await within(region).findByText("Còn lượt")).toBeVisible();
    expect(await group()).toHaveTextContent(
      "Còn 5 trong 5 lượt cá nhân hôm nay.",
    );
    expect(refreshButton()).toHaveFocus();
    await waitFor(() =>
      expect(screen.getByTestId("agent-announcer")).toHaveTextContent(
        "Đã cập nhật số lượt.",
      ),
    );
    expect(reads).toHaveLength(2);
    expectAvailable();
    expect(startButton()).not.toHaveAccessibleDescription();

    await user.click(startButton());
    expect(await within(region).findByText("Đang chờ xử lý")).toBeVisible();
    expect(starts).toHaveLength(1);
  });

  it("reads nothing again by itself when the day ends", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    vi.setSystemTime(new Date("2026-12-20T23:59:30+07:00"));
    serveWorkspace();
    const reads = serveAllowance(exhausted);
    renderWorkspace();
    await within(await panel()).findByText("Hết lượt hôm nay");
    await vi.advanceTimersByTimeAsync(120_000);
    expect(reads).toHaveLength(1);
    expectHeld();
  });

  it("changes language without reading again", async () => {
    serveWorkspace();
    const reads = serveAllowance(answer());
    const user = userEvent.setup();
    renderWorkspace();
    await within(await group()).findByText("Còn lượt");
    await user.click(screen.getByRole("combobox", { name: /Ngôn ngữ/ }));
    await user.click(screen.getByRole("option", { name: "English" }));
    const shown = await screen.findByRole("group", {
      name: "Agent Mode runs today",
    });
    expect(shown).toHaveTextContent(
      "2 of 5 individual runs left today. Resets at 00:00 on 21 Dec 2026.",
    );
    expect(
      within(shown).getByRole("button", { name: "Refresh runs left" }),
    ).toBeVisible();
    expect(reads).toHaveLength(1);
  });
});

describe("Agent allowance: failed reads", () => {
  it.each([
    ["a server error", () => problem("internal-error", 500)],
    ["a network failure", () => HttpResponse.error()],
    ["an untyped 404", () => new HttpResponse(null, { status: 404 })],
  ])(
    "offers a retry after %s without holding Start",
    async (_name, failure) => {
      serveWorkspace();
      const reads = serveAllowance(failure, async () => {
        await delay(100);
        return HttpResponse.json(allowance());
      });
      const user = userEvent.setup();
      renderWorkspace();
      const region = await panel();
      expect(await within(region).findByRole("alert")).toHaveTextContent(
        "Không đọc được số lượt còn lại.",
      );
      expectAvailable();

      await user.click(within(region).getByRole("button", { name: "Thử lại" }));
      // A retry is not the first read, so it holds nothing either.
      expectAvailable();
      expect(await within(region).findByText("Còn lượt")).toBeVisible();
      expect(within(region).queryByRole("alert")).not.toBeInTheDocument();
      expect(refreshButton()).toHaveFocus();
      expect(reads).toHaveLength(2);
    },
  );

  it("stops holding Start when a refresh of a used-up read fails", async () => {
    serveWorkspace();
    serveAllowance(exhausted, () => problem("internal-error", 500));
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await within(region).findByText("Hết lượt hôm nay");

    await user.click(refreshButton());
    expect(await within(region).findByRole("alert")).toHaveTextContent(
      "Không đọc được số lượt còn lại.",
    );
    expect(within(region).getByText("Hết lượt hôm nay")).toBeVisible();
    expectAvailable();
    expect(startButton()).not.toHaveAccessibleDescription();
    expect(
      within(region).queryByRole("link", { name: "tạo kế hoạch thủ công" }),
    ).not.toBeInTheDocument();
    expect(screen.getByTestId("agent-announcer")).not.toHaveTextContent(
      "Đã cập nhật số lượt.",
    );
  });

  it.each([
    ["access-denied", 403, "Tài khoản này không lập được kế hoạch"],
    ["planning-session-not-found", 404, "Không tìm thấy kế hoạch"],
    // A final 401 returns to sign-in. The planner's signed-out state shows
    // for only a moment on the way there, so the sign-in page is what counts.
    ["authentication-required", 401, "Đăng nhập"],
  ])(
    "handles %s from the read as a session problem",
    async (type, status, heading) => {
      serveWorkspace();
      serveAllowance(() => problem(type, status));
      renderWorkspace();
      expect(
        await screen.findByRole("heading", { name: heading }),
      ).toBeVisible();
    },
  );
});

const resetAt = "2026-12-21T00:00:00+07:00";

/** A Start refused by the daily allowance, with the fields of its problem. */
const refused =
  (status: "exhausted" | "disabled", scope = "individual") =>
  () =>
    problem(`agent-daily-allowance-${status}`, 429, {
      scope,
      dailyLimit: status === "disabled" ? 0 : 10,
      accountingDate: "2026-12-20",
      resetAt,
    });

/** Presses Start and returns the alert that the refusal raises. */
async function startRefused(user: ReturnType<typeof userEvent.setup>) {
  const region = await panel();
  await within(region).findByText("Còn lượt");
  await user.click(startButton());
  return within(region).findByRole("alert");
}

describe("Agent allowance: refused starts", () => {
  it.each([
    [
      "exhausted",
      "individual",
      "Không thể bắt đầu: bạn đã dùng hết lượt cá nhân hôm nay. Bản nháp của bạn không thay đổi. Có thể bắt đầu lượt mới sau 00:00 ngày 21/12/2026.",
    ],
    [
      "exhausted",
      "group",
      "Không thể bắt đầu: nhóm đã dùng hết lượt dùng chung hôm nay. Bản nháp của bạn không thay đổi. Có thể bắt đầu lượt mới sau 00:00 ngày 21/12/2026.",
    ],
    [
      "disabled",
      "individual",
      "Không thể bắt đầu: lượt Agent Mode cá nhân mới đang bị tạm khoá. Bản nháp của bạn không thay đổi.",
    ],
    [
      "disabled",
      "group",
      "Không thể bắt đầu: lượt Agent Mode nhóm mới đang bị tạm khoá. Bản nháp của bạn không thay đổi.",
    ],
  ] as const)(
    "reports a %s %s allowance, reads it again and disables Start",
    async (status, scope, message) => {
      serveWorkspace({ scope });
      const reads = serveAllowance(
        answer({ scope }),
        status === "exhausted"
          ? answer({ scope, status, used: 5, remaining: 0 })
          : answer({ scope, status, dailyLimit: 0, used: 0, remaining: 0 }),
      );
      const starts = serveStarts(refused(status, scope));
      const user = userEvent.setup();
      renderWorkspace();

      const alert = await startRefused(user);
      expect(alert).toHaveTextContent(message);
      // The alert takes focus, because Start is now disabled.
      expect(alert).toHaveFocus();
      expect(
        await screen.findByText(
          status === "exhausted" ? "Hết lượt hôm nay" : "Đang tạm khoá",
        ),
      ).toBeVisible();
      await waitFor(expectHeld);
      expect(reads).toHaveLength(2);
      expect(starts).toHaveLength(1);
    },
  );

  it("says why at once, holding Start until the new read answers", async () => {
    serveWorkspace();
    serveAllowance(answer(), async () => {
      await delay("infinite");
      return exhausted();
    });
    const starts = serveStarts(refused("exhausted"));
    const user = userEvent.setup();
    renderWorkspace();

    const alert = await startRefused(user);
    expect(alert).toHaveTextContent("Không thể bắt đầu");
    expect(alert).toHaveFocus();
    const start = screen.getByRole("button", {
      name: /^(Đang bắt đầu…|Tìm địa điểm)$/,
    });
    expect(start).toHaveAttribute("aria-disabled", "true");
    await user.click(start);
    await delay(50);
    expect(starts).toHaveLength(1);
  });

  it("changes nothing of the draft or the current run", async () => {
    const runUrl = `${api}/planning-sessions/:id/agent-runs/:runId`;
    let sessionReads = 0;
    const writes: string[] = [];
    // Registered first, so that the stopped run below answers the run read.
    serveStarts(refused("exhausted"));
    server.use(
      http.get(`${api}/planning-sessions/:id`, () => {
        sessionReads += 1;
        return HttpResponse.json(
          plannerSession({
            mode: "agent",
            currentRunId: runId,
            itinerary: {
              "2026-12-12": [
                {
                  stopId: stopUuid(1),
                  placeId: "p015",
                  startMinute: 540,
                  endMinute: 600,
                },
              ],
            },
          }),
        );
      }),
      http.all(`${api}/planning-sessions/*`, ({ request }) => {
        if (["PUT", "PATCH", "DELETE"].includes(request.method)) {
          writes.push(request.method);
        }
      }),
      http.get(runUrl, () =>
        HttpResponse.json({
          runId,
          inputRevision: 1,
          progressRevision: 2,
          state: "failed",
          phase: "proposal",
          milestone: "finished",
          proposalAvailable: false,
          resultAvailable: false,
          actions: {
            editSelection: false,
            confirmSelection: false,
            adoptResult: false,
          },
          selectionRevision: null,
          outcome: {
            code: "providerUnavailable",
            message: "Dịch vụ AI tạm thời gián đoạn.",
            severity: "error",
          },
        }),
      ),
    );
    serveAllowance(answer(), exhausted);
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await within(region).findByText("Dịch vụ AI tạm thời gián đoạn.");
    await within(region).findByText("Còn lượt");
    const before = sessionReads;

    await user.click(screen.getByRole("button", { name: "Tìm đề xuất mới" }));
    await within(region).findByText(/Không thể bắt đầu/);
    expect(
      within(region).getByText("Dịch vụ AI tạm thời gián đoạn."),
    ).toBeVisible();
    expect(screen.getByText("Nhà thờ Đức Bà Sài Gòn")).toBeVisible();
    expect(writes).toEqual([]);
    expect(sessionReads).toBe(before);
  });

  it("drops the alert after a refresh and sends the next Start with a new key", async () => {
    serveWorkspace();
    serveAllowance(answer(), exhausted, newDay);
    const starts = serveStarts(refused("exhausted"), () =>
      HttpResponse.json(queuedRun, { status: 202 }),
    );
    const user = userEvent.setup();
    renderWorkspace();
    await startRefused(user);
    await screen.findByText("Hết lượt hôm nay");

    await user.click(refreshButton());
    await waitFor(() =>
      expect(screen.queryByRole("alert")).not.toBeInTheDocument(),
    );
    expectAvailable();

    await user.click(startButton());
    expect(await screen.findByText("Đang chờ xử lý")).toBeVisible();
    expect(starts).toHaveLength(2);
    expect(starts[1]).not.toBe(starts[0]);
  });

  it("keeps the alert, without holding Start, when the new read fails", async () => {
    serveWorkspace();
    serveAllowance(answer(), () => problem("internal-error", 500));
    serveStarts(refused("exhausted"));
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await within(region).findByText("Còn lượt");
    await user.click(startButton());

    const refusal = await within(region).findByText(/Không thể bắt đầu/);
    expect(refusal.closest('[role="alert"]')).toHaveFocus();
    expect(
      await within(region).findByText("Không đọc được số lượt còn lại."),
    ).toBeVisible();
    await waitFor(expectAvailable);
  });

  it("speaks the interface language", async () => {
    serveWorkspace({ scope: "group" });
    serveAllowance(
      answer({ scope: "group" }),
      answer({ scope: "group", status: "exhausted", remaining: 0 }),
    );
    serveStarts(refused("exhausted", "group"));
    const user = userEvent.setup();
    renderWorkspace();
    await startRefused(user);

    await user.click(screen.getByRole("combobox", { name: /Ngôn ngữ/ }));
    await user.click(screen.getByRole("option", { name: "English" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Couldn't start: the group's shared runs are used up today. Your draft is unchanged. A new run can start after 00:00 on 21 Dec 2026.",
    );
  });
});

describe("Agent allowance: admitted starts", () => {
  it("keeps the queued feedback and reads the count again", async () => {
    serveWorkspace();
    const reads = serveAllowance(answer(), answer({ used: 4, remaining: 1 }));
    serveStarts();
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await within(region).findByText("Còn lượt");
    await user.click(startButton());

    expect(await within(region).findByText("Đang chờ xử lý")).toBeVisible();
    await waitFor(async () =>
      expect(await group()).toHaveTextContent(
        "Còn 1 trong 5 lượt cá nhân hôm nay.",
      ),
    );
    expect(reads).toHaveLength(2);
    await waitFor(() =>
      expect(screen.getByTestId("agent-announcer")).toHaveTextContent(
        "Đã bắt đầu lượt mới. Đang chờ xử lý",
      ),
    );
  });
});
