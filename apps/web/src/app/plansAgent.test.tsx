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
  draft,
  linh,
  minh,
  plannerSession,
  plannerSessionId,
  problem,
  saigonWeekend,
  serveDrafts,
  serveSession,
  stopUuid,
  type PlannerSessionFixture,
} from "../../tests/support/plans";
import { server } from "../../tests/support/server";

// The Agent Mode switch is read once per build, so a test turns it off here.
const agentSwitch = vi.hoisted(() => ({ on: true }));
vi.mock("@/app/config/env", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/app/config/env")>();
  return {
    ...actual,
    getAppEnv: () => ({ ...actual.getAppEnv(), agentMode: agentSwitch.on }),
  };
});

const runId = "125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13";
const newRunId = "7b1e9c3a-5d2f-4a6b-8c0e-2f4a6c8e0b13";
const keyPattern = /^[A-Za-z0-9_-]{16,128}$/;

const withStop: PlannerSessionFixture = {
  mode: "agent",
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
};

/** A run snapshot, queued unless the overrides say otherwise. */
function run(overrides: Record<string, unknown> = {}) {
  return {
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
    ...overrides,
  };
}

const failedRun = (overrides: Record<string, unknown> = {}) =>
  run({
    state: "failed",
    milestone: "finished",
    outcome: {
      code: "providerUnavailable",
      message: "Dịch vụ AI tạm thời gián đoạn.",
      severity: "error",
    },
    ...overrides,
  });

/** Serves the session; `current` can be changed between reads. */
function serveWorkspace(fixture: PlannerSessionFixture) {
  const state = { current: fixture, reads: 0 };
  server.use(
    http.get(`${api}/planning-sessions/:id`, () => {
      state.reads += 1;
      return HttpResponse.json(plannerSession(state.current));
    }),
  );
  return state;
}

/** Records every run read and answers with the given response. */
function serveRun(respond: () => Response = () => HttpResponse.json(run())) {
  const reads: string[] = [];
  server.use(
    http.get(
      `${api}/planning-sessions/:id/agent-runs/:runId`,
      ({ request }) => {
        reads.push(request.url);
        return respond();
      },
    ),
  );
  return reads;
}

interface Start {
  body: unknown;
  key: string;
  locale: string | null;
}

/** Records each Start and answers with the next response. */
function serveStarts(...responses: (() => Response | Promise<Response>)[]) {
  const starts: Start[] = [];
  server.use(
    http.post(
      `${api}/planning-sessions/:id/agent-runs`,
      async ({ request }) => {
        starts.push({
          body: await request.json(),
          key: request.headers.get("Idempotency-Key") ?? "",
          locale: request.headers.get("Accept-Language"),
        });
        const respond = responses[starts.length - 1] ?? responses.at(-1);
        return respond ? respond() : HttpResponse.json(run(), { status: 202 });
      },
    ),
  );
  return starts;
}

const admitted =
  (overrides: Record<string, unknown> = {}) =>
  () =>
    HttpResponse.json(run(overrides), { status: 202 });

function renderAt(path: string): RenderResult {
  localStorage.clear();
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const renderWorkspace = () => renderAt(`/plans/${plannerSessionId}`);

const panel = () => screen.findByRole("region", { name: "Trợ lý lập lịch" });
const noPanel = () =>
  expect(
    screen.queryByRole("region", { name: "Trợ lý lập lịch" }),
  ).not.toBeInTheDocument();
const startButton = () => screen.getByRole("button", { name: "Tìm địa điểm" });
const newStartButton = () =>
  screen.getByRole("button", { name: "Tìm đề xuất mới" });
/** A held button keeps focus, so it is marked only with `aria-disabled`. */
const expectAvailable = (button: HTMLElement) =>
  expect(button).not.toHaveAttribute("aria-disabled", "true");
const stopShown = () =>
  expect(screen.getByText("Nhà thờ Đức Bà Sài Gòn")).toBeVisible();

beforeEach(() => {
  serveSession("member");
});

afterEach(() => {
  agentSwitch.on = true;
});

describe("My Plans: planning mode", () => {
  const drafts = [
    draft(1, { mode: "agent" }),
    draft(2, { mode: "manual", startDate: "2026-12-19" }),
  ];

  it("labels each draft with its mode and resumes the same workspace", async () => {
    serveDrafts(drafts);
    renderAt("/plans");
    const rows = within(
      await screen.findByRole("list", { name: "Đang lập" }),
    ).getAllByRole("listitem");
    expect(rows[0]).toHaveTextContent("Lập lịch với AI");
    expect(rows[1]).toHaveTextContent("Tự lập lịch");
    expect(
      within(rows[0]!).getByRole("link", { name: /^Tiếp tục/ }),
    ).toHaveAttribute("href", `/plans/${drafts[0]!.sessionId}`);
  });
});

describe("Agent panel: showing the current run", () => {
  it("offers Start without a run and starts nothing on open or reload", async () => {
    serveWorkspace(withStop);
    const reads = serveRun();
    const starts = serveStarts();
    // Start is held until the allowance is read (FEAT-008).
    const allowanceRead = async () =>
      within(await panel()).findByText("Còn lượt");
    const first = renderWorkspace();
    await allowanceRead();
    expectAvailable(startButton());
    first.unmount();

    renderWorkspace();
    await allowanceRead();
    expectAvailable(startButton());
    await delay(50);
    expect(starts).toEqual([]);
    expect(reads).toEqual([]);
  });

  it.each([
    ["queued", "queued", "Đang chờ xử lý", "Đang chờ đến lượt"],
    ["processing", "findingCandidates", "Đang xử lý", "Đang tìm địa điểm"],
    ["processing", "somethingNewer", "Đang xử lý", "Đang xử lý yêu cầu"],
    [
      "awaitingConfirmation",
      "finished",
      "Chờ bạn xác nhận",
      "Đã xong bước này",
    ],
  ])(
    "shows the %s state and the %s milestone of the current run",
    async (state, milestone, stateText, milestoneText) => {
      serveWorkspace({ ...withStop, currentRunId: runId });
      const reads = serveRun(() =>
        HttpResponse.json(run({ state, milestone })),
      );
      const starts = serveStarts();
      renderWorkspace();
      const region = await panel();
      expect(await within(region).findByText(stateText)).toBeVisible();
      expect(within(region).getByText(milestoneText)).toBeVisible();
      expect(reads).toHaveLength(1);
      expect(starts).toEqual([]);
    },
  );

  it("warns with the reason a run stopped and offers a new Start", async () => {
    serveWorkspace({ ...withStop, currentRunId: runId });
    serveRun(() => HttpResponse.json(failedRun()));
    renderWorkspace();
    const region = await panel();
    expect(await within(region).findByRole("alert")).toHaveTextContent(
      "Dịch vụ AI tạm thời gián đoạn.",
    );
    expectAvailable(newStartButton());
  });

  it("holds a new Start while the current run is working", async () => {
    serveWorkspace({ ...withStop, currentRunId: runId });
    serveRun();
    const starts = serveStarts();
    const user = userEvent.setup();
    renderWorkspace();
    await within(await panel()).findByText("Đang chờ xử lý");
    expect(newStartButton()).toHaveAttribute("aria-disabled", "true");
    await user.click(newStartButton());
    expect(starts).toEqual([]);
  });

  it("reads the run again after a failed read, and offers Start for a missing run", async () => {
    serveWorkspace({ ...withStop, currentRunId: runId });
    let answer = () => problem("internal-error", 500);
    const reads = serveRun(() => answer());
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    expect(await within(region).findByRole("alert")).toHaveTextContent(
      "Không đọc được trạng thái lượt chạy.",
    );
    answer = () => problem("agent-run-not-found", 404);
    await user.click(within(region).getByRole("button", { name: "Thử lại" }));
    expect(
      await within(region).findByText("Không tìm thấy lượt chạy gần nhất."),
    ).toBeVisible();
    expect(reads).toHaveLength(2);
    expectAvailable(newStartButton());
  });

  it("speaks the interface language", async () => {
    serveWorkspace({ ...withStop, currentRunId: runId });
    serveRun(() => HttpResponse.json(run({ milestone: "queued" })));
    const user = userEvent.setup();
    renderWorkspace();
    await within(await panel()).findByText("Đang chờ xử lý");
    await user.click(screen.getByRole("combobox", { name: /Ngôn ngữ/ }));
    await user.click(screen.getByRole("option", { name: "English" }));
    const region = await screen.findByRole("region", {
      name: "Itinerary assistant",
    });
    expect(await within(region).findByText("Waiting to start")).toBeVisible();
    expect(within(region).getByText("Waiting in the queue")).toBeVisible();
    expect(
      within(region).getByRole("button", { name: "Find a new proposal" }),
    ).toBeVisible();
  });
});

describe("Agent panel: starting a run", () => {
  it("sends the current revision, language and key while the draft stays shown", async () => {
    serveWorkspace({ ...withStop, inputRevision: 3 });
    serveRun();
    const starts = serveStarts(async () => {
      await delay(150);
      return HttpResponse.json(run({ inputRevision: 3 }), { status: 202 });
    });
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await user.click(startButton());

    const pending = within(region).getByRole("button", {
      name: "Đang bắt đầu…",
    });
    expect(pending).toHaveAttribute("aria-disabled", "true");
    expect(pending).toHaveFocus();
    stopShown();
    expect(
      screen.getByRole("heading", { name: "Thông tin chuyến đi" }),
    ).toBeVisible();
    await user.click(pending);

    expect(await within(region).findByText("Đang chờ xử lý")).toBeVisible();
    expect(starts).toEqual([
      {
        body: { inputRevision: 3, language: "vi" },
        key: expect.stringMatching(keyPattern),
        locale: "vi",
      },
    ]);
    // The focused control stays, held while the new run works.
    expect(newStartButton()).toHaveFocus();
    await waitFor(() =>
      expect(screen.getByTestId("agent-announcer")).toHaveTextContent(
        "Đã bắt đầu lượt mới. Đang chờ xử lý",
      ),
    );
  });

  it.each([
    ["a lost response", () => HttpResponse.error()],
    ["a busy queue", () => problem("agent-queue-unavailable", 503)],
  ])(
    "retries %s with the same key and language after a language switch",
    async (_name, failure) => {
      serveWorkspace(withStop);
      serveRun();
      const starts = serveStarts(failure, admitted());
      const user = userEvent.setup();
      renderWorkspace();
      const region = await panel();
      await user.click(startButton());
      await within(region).findByRole("alert");
      stopShown();

      await user.click(screen.getByRole("combobox", { name: /Ngôn ngữ/ }));
      await user.click(screen.getByRole("option", { name: "English" }));
      await user.click(
        await screen.findByRole("button", { name: "Try again" }),
      );

      await waitFor(() => expect(starts).toHaveLength(2));
      expect(starts[1]!.key).toBe(starts[0]!.key);
      expect(starts.map((start) => start.body)).toEqual([
        { inputRevision: 1, language: "vi" },
        { inputRevision: 1, language: "vi" },
      ]);
      expect(starts[1]!.locale).toBe("en");
    },
  );

  it("drops a kept Start once the session shows another run", async () => {
    const workspace = serveWorkspace(withStop);
    serveRun(() => HttpResponse.json(failedRun()));
    const starts = serveStarts(
      () => HttpResponse.error(),
      admitted({ runId: newRunId }),
    );
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await user.click(startButton());
    await within(region).findByRole("alert");

    // The lost Start was admitted, and a later read carries its run.
    workspace.current = { ...withStop, currentRunId: runId };
    await user.click(screen.getByRole("combobox", { name: /Ngôn ngữ/ }));
    await user.click(screen.getByRole("option", { name: "English" }));
    await screen.findByText("Dịch vụ AI tạm thời gián đoạn.");
    expect(
      screen.queryByRole("button", { name: "Try again" }),
    ).not.toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: "Find a new proposal" }),
    );
    await waitFor(() => expect(starts).toHaveLength(2));
    expect(starts[1]!.key).not.toBe(starts[0]!.key);
    expect(starts[1]!.body).toEqual({ inputRevision: 1, language: "en" });
  });

  it("uses a new key when the trip inputs change after a lost response", async () => {
    const group: PlannerSessionFixture = { ...withStop, scope: "group" };
    const workspace = serveWorkspace(group);
    server.use(
      http.patch(`${api}/planning-sessions/:id`, () => {
        workspace.current = {
          ...group,
          inputRevision: 2,
          participants: [linh, minh],
        };
        return HttpResponse.json(plannerSession(workspace.current));
      }),
    );
    serveRun();
    const starts = serveStarts(() => HttpResponse.error(), admitted());
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await user.click(startButton());
    await within(region).findByRole("alert");

    await user.click(screen.getByRole("checkbox", { name: /^An$/ }));
    await user.click(
      screen.getByRole("button", { name: "Cập nhật người tham gia" }),
    );
    await waitFor(() =>
      expect(
        screen.queryByRole("checkbox", { name: /^An$/ }),
      ).not.toBeChecked(),
    );
    await waitFor(() => expectAvailable(startButton()));
    await user.click(startButton());

    await waitFor(() => expect(starts).toHaveLength(2));
    expect(starts[1]!.key).not.toBe(starts[0]!.key);
    expect(starts[1]!.body).toEqual({ inputRevision: 2, language: "vi" });
  });

  it("uses a new key for a deliberate Start after an outcome", async () => {
    serveWorkspace(withStop);
    serveRun(() => HttpResponse.json(failedRun({ runId: newRunId })));
    const starts = serveStarts(
      () => problem("places-unavailable", 503),
      () => HttpResponse.json(failedRun({ runId: newRunId }), { status: 202 }),
      admitted(),
    );
    const user = userEvent.setup();
    renderWorkspace();
    await panel();
    await user.click(startButton());
    await screen.findByRole("alert");
    await user.click(startButton());
    await screen.findByText("Dịch vụ AI tạm thời gián đoạn.");
    await user.click(newStartButton());
    await waitFor(() => expect(starts).toHaveLength(3));
    expect(new Set(starts.map((start) => start.key)).size).toBe(3);
  });

  it.each([
    [
      "agent-trip-inputs-invalid",
      409,
      "Thông tin chuyến đi hoặc người tham gia chưa dùng được cho lượt mới. Hãy xem lại rồi thử lại.",
    ],
    [
      "places-unavailable",
      503,
      "Chưa kiểm tra được dữ liệu địa điểm. Bản nháp vẫn được giữ; hãy thử lại sau.",
    ],
    [
      "agent-queue-unavailable",
      503,
      "Hàng đợi đang đầy. Bản nháp vẫn được giữ.",
    ],
    [
      "planning-mode-conflict",
      409,
      "Chưa bắt đầu được lượt mới. Bản nháp vẫn được giữ.",
    ],
  ])("explains %s and keeps the draft", async (type, status, message) => {
    serveWorkspace(withStop);
    serveStarts(() => problem(type, status));
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await user.click(startButton());
    expect(await within(region).findByRole("alert")).toHaveTextContent(message);
    stopShown();
    expectAvailable(startButton());
  });

  it("links to the group when it needs a budget", async () => {
    serveWorkspace({ ...withStop, scope: "group" });
    serveStarts(() => problem("group-budget-required", 409));
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await user.click(startButton());
    expect(await within(region).findByRole("alert")).toHaveTextContent(
      "Nhóm cần có ngân sách trước khi bắt đầu.",
    );
    expect(
      within(region).getByRole("link", { name: "Mở nhóm" }),
    ).toHaveAttribute("href", `/groups/${saigonWeekend}`);
    stopShown();
  });

  it("refreshes a stale session and asks for a review before starting again", async () => {
    const workspace = serveWorkspace(withStop);
    serveRun();
    const starts = serveStarts(
      () => {
        workspace.current = { ...withStop, inputRevision: 2 };
        return problem("planning-revision-stale", 409, {
          currentInputRevision: 2,
          currentDraft: { draftRevision: 1, itinerary: [] },
        });
      },
      admitted({ inputRevision: 2 }),
    );
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await user.click(startButton());
    expect(await within(region).findByRole("alert")).toHaveTextContent(
      "Thông tin chuyến đi đã thay đổi. Hãy xem lại rồi bắt đầu lại.",
    );
    expect(workspace.reads).toBe(2);
    expect(startButton()).toHaveFocus();
    await user.click(startButton());
    await waitFor(() => expect(starts).toHaveLength(2));
    expect(starts[1]!.body).toEqual({ inputRevision: 2, language: "vi" });
    expect(starts[1]!.key).not.toBe(starts[0]!.key);
  });

  it("shows the closed state when Start finds the session closed", async () => {
    serveWorkspace(withStop);
    serveStarts(() =>
      problem("planning-session-closed", 409, {
        state: "cancelled",
        scheduleId: null,
      }),
    );
    const user = userEvent.setup();
    renderWorkspace();
    await panel();
    await user.click(startButton());
    expect(await screen.findByText("Bản nháp đã bị huỷ.")).toBeVisible();
    noPanel();
  });

  it("says a run used earlier inputs after the trip changes, and offers a new Start", async () => {
    const group: PlannerSessionFixture = {
      ...withStop,
      scope: "group",
      currentRunId: runId,
    };
    serveWorkspace(group);
    serveRun();
    server.use(
      http.patch(`${api}/planning-sessions/:id`, () =>
        HttpResponse.json(
          plannerSession({
            ...group,
            inputRevision: 2,
            participants: [linh, minh],
          }),
        ),
      ),
    );
    const user = userEvent.setup();
    renderWorkspace();
    const region = await panel();
    await within(region).findByText("Đang chờ xử lý");
    const earlier =
      "Lượt chạy này dùng thông tin chuyến đi cũ. Hãy bắt đầu lượt mới để dùng thông tin hiện tại.";
    expect(within(region).queryByText(earlier)).not.toBeInTheDocument();

    await user.click(screen.getByRole("checkbox", { name: /^An$/ }));
    await user.click(
      screen.getByRole("button", { name: "Cập nhật người tham gia" }),
    );

    expect(await within(region).findByText(earlier)).toBeVisible();
    await waitFor(() =>
      expect(newStartButton()).not.toHaveAttribute("aria-disabled", "true"),
    );
    stopShown();
    expect(screen.getByRole("button", { name: /^Đổi địa điểm/ })).toBeEnabled();
  });
});

describe("Agent panel: where it is not offered", () => {
  it("shows no panel and reads no run on a Manual workspace", async () => {
    serveWorkspace({ ...withStop, mode: "manual", currentRunId: runId });
    const reads = serveRun();
    const starts = serveStarts();
    renderWorkspace();
    await screen.findByRole("heading", { name: "Thông tin chuyến đi" });
    noPanel();
    await delay(50);
    expect(reads).toEqual([]);
    expect(starts).toEqual([]);
  });

  it("shows no panel and reads no run with Agent Mode off", async () => {
    agentSwitch.on = false;
    serveWorkspace({ ...withStop, currentRunId: runId });
    const reads = serveRun();
    renderWorkspace();
    await screen.findByRole("heading", { name: "Thông tin chuyến đi" });
    noPanel();
    await delay(50);
    expect(reads).toEqual([]);
  });

  it.each(["saved", "cancelled"] as const)(
    "offers no Start on a %s session",
    async (state) => {
      serveWorkspace({ ...withStop, state, currentRunId: runId });
      const reads = serveRun();
      renderWorkspace();
      expect(await screen.findByText("Bản nháp này đã đóng")).toBeVisible();
      noPanel();
      await delay(50);
      expect(reads).toEqual([]);
    },
  );

  it("labels no draft with a mode with Agent Mode off", async () => {
    agentSwitch.on = false;
    serveDrafts([draft(1, { mode: "agent" }), draft(2)]);
    renderAt("/plans");
    const list = await screen.findByRole("list", { name: "Đang lập" });
    expect(within(list).getAllByRole("listitem")).toHaveLength(2);
    expect(list).not.toHaveTextContent("Lập lịch với AI");
    expect(list).not.toHaveTextContent("Tự lập lịch");
  });
});
