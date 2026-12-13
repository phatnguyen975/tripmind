import { render, screen, waitFor, within } from "@testing-library/react";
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
  type PlannerSessionFixture,
} from "../../tests/support/plans";
import {
  proposal,
  proposalRun,
  proposalSession,
  travelers,
} from "../../tests/support/proposalFixtures";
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
const workspacePath = `/plans/${plannerSessionId}`;
const routePath = `${workspacePath}/agent`;

const agentSession: PlannerSessionFixture = {
  mode: "agent",
  currentRunId: runId,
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

/** Every planning request, in the order it was sent. */
let requests: { method: string; path: string }[] = [];
const sent = (method: string) =>
  requests.filter((request) => request.method === method);
const runReads = () =>
  requests.filter((request) => request.path.includes("/agent-runs/"));

function serveWorkspace(fixture: PlannerSessionFixture = agentSession) {
  server.use(
    http.get(`${api}/planning-sessions/:id`, () =>
      HttpResponse.json(plannerSession(fixture)),
    ),
  );
}

function serveRun(respond: () => Response = () => HttpResponse.json(run())) {
  server.use(
    http.get(`${api}/planning-sessions/:id/agent-runs/:runId`, () => respond()),
  );
}

function renderAt(path: string, locale?: "en") {
  localStorage.clear();
  if (locale) localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const pageHeading = () =>
  screen.findByRole("heading", { level: 1, name: "Lượt lập lịch với AI" });
const stateHeading = (name: string) => screen.findByRole("heading", { name });
const workspaceLink = () => screen.findByRole("link", { name: "Về kế hoạch" });
const notFound = () => stateHeading("Không tìm thấy kế hoạch");

beforeEach(() => {
  requests = [];
  server.events.on("request:start", ({ request }) => {
    const path = new URL(request.url).pathname;
    if (path.startsWith("/planning-sessions")) {
      requests.push({ method: request.method, path });
    }
  });
  serveSession("member");
});

afterEach(() => {
  server.events.removeAllListeners();
  agentSwitch.on = true;
});

describe("Agent route: the current run", () => {
  it("reads the session then its run, and starts nothing on open or reload", async () => {
    serveWorkspace();
    serveRun(() =>
      HttpResponse.json(
        run({ state: "processing", milestone: "findingCandidates" }),
      ),
    );
    const reads = [
      { method: "GET", path: `/planning-sessions/${plannerSessionId}` },
      {
        method: "GET",
        path: `/planning-sessions/${plannerSessionId}/agent-runs/${runId}`,
      },
      {
        method: "GET",
        path: `/planning-sessions/${plannerSessionId}/agent-runs/${runId}/events`,
      },
    ];

    const first = renderAt(routePath);
    expect(await screen.findByText("Đang xử lý")).toBeVisible();
    expect(screen.getByText("Đang tìm địa điểm")).toBeVisible();
    await waitFor(() => expect(requests).toEqual(reads));
    first.unmount();

    renderAt(routePath);
    expect(await screen.findByText("Đang xử lý")).toBeVisible();
    await delay(50);
    expect(requests).toEqual([...reads, ...reads]);
  });

  it("shows the reason a run stopped", async () => {
    serveWorkspace();
    serveRun(() =>
      HttpResponse.json(
        run({
          state: "failed",
          milestone: "finished",
          outcome: {
            code: "providerUnavailable",
            message: "Dịch vụ AI tạm thời gián đoạn.",
            severity: "error",
          },
        }),
      ),
    );
    renderAt(routePath);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Dịch vụ AI tạm thời gián đoạn.",
    );
  });

  it("explains that no run exists and links to the workspace", async () => {
    serveWorkspace({ mode: "agent" });
    renderAt(routePath);
    expect(
      await screen.findByText(
        "Kế hoạch này chưa có lượt chạy nào. Bạn có thể bắt đầu từ trang kế hoạch.",
      ),
    ).toBeVisible();
    expect(await workspaceLink()).toHaveAttribute("href", workspacePath);
    await delay(50);
    expect(runReads()).toEqual([]);
    expect(sent("POST")).toEqual([]);
  });

  it("offers a retry when the run cannot be read", async () => {
    const user = userEvent.setup();
    serveWorkspace();
    serveRun(() => problem("internal-error", 500));
    renderAt(routePath);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Không đọc được trạng thái lượt chạy.",
    );
    serveRun();
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(await screen.findByText("Đang chờ xử lý")).toBeVisible();
    expect(sent("POST")).toEqual([]);
  });
});

describe("Agent route: navigation", () => {
  it("is linked from the workspace panel only when a run exists", async () => {
    serveWorkspace();
    serveRun();
    const first = renderAt(workspacePath);
    const panel = await screen.findByRole("region", {
      name: "Trợ lý lập lịch",
    });
    expect(
      within(panel).getByRole("link", { name: "Xem lượt chạy" }),
    ).toHaveAttribute("href", routePath);
    first.unmount();

    serveWorkspace({ mode: "agent" });
    renderAt(workspacePath);
    await screen.findByRole("region", { name: "Trợ lý lập lịch" });
    expect(
      screen.queryByRole("link", { name: "Xem lượt chạy" }),
    ).not.toBeInTheDocument();
  });

  it("sets the title and focuses the heading after a navigation", async () => {
    const user = userEvent.setup();
    serveWorkspace();
    serveRun();
    renderAt(workspacePath);
    await user.click(
      await screen.findByRole("link", { name: "Xem lượt chạy" }),
    );
    const heading = await pageHeading();
    await waitFor(() => expect(heading).toHaveFocus());
    expect(document.title).toBe("Lượt lập lịch với AI · TripMind");
  });

  it("keeps the skip link first on an initial load", async () => {
    const user = userEvent.setup();
    serveWorkspace();
    serveRun();
    renderAt(routePath);
    await pageHeading();
    await screen.findByText("Đang chờ xử lý");
    expect(document.body).toHaveFocus();
    await user.tab();
    expect(document.activeElement).toHaveAttribute("href", "#main");
  });

  it("returns to the workspace without closing the session", async () => {
    const user = userEvent.setup();
    serveWorkspace();
    serveRun();
    renderAt(routePath);
    const link = await workspaceLink();
    expect(link).toHaveAttribute("href", workspacePath);
    await user.click(link);
    expect(
      await screen.findByRole("region", { name: "Trợ lý lập lịch" }),
    ).toBeVisible();
    expect(requests.filter(({ method }) => method !== "GET")).toEqual([]);
  });
});

describe("Agent route: access", () => {
  it("sends a signed-out visitor to sign in", async () => {
    serveSession(null);
    renderAt(routePath);
    await stateHeading("Hãy đăng nhập để lập kế hoạch");
    expect(requests).toEqual([]);
  });

  it("shows access denied to an account that cannot plan", async () => {
    serveSession("business");
    renderAt(routePath);
    await stateHeading("Tài khoản này không lập được kế hoạch");
    expect(requests).toEqual([]);
  });

  it.each(["session", "run"])(
    "shows access denied when the %s read is denied",
    async (denied) => {
      serveWorkspace();
      serveRun(() => problem("access-denied", 403));
      if (denied === "session") {
        server.use(
          http.get(`${api}/planning-sessions/:id`, () =>
            problem("access-denied", 403),
          ),
        );
      }
      renderAt(routePath);
      await stateHeading("Tài khoản này không lập được kế hoạch");
    },
  );

  it("shows not found for a missing session or another member's", async () => {
    server.use(
      http.get(`${api}/planning-sessions/:id`, () =>
        problem("planning-session-not-found", 404),
      ),
    );
    renderAt(routePath);
    await notFound();
    expect(runReads()).toEqual([]);
  });

  it("shows not found for an address that names no session", async () => {
    renderAt("/plans/not-a-session/agent");
    await notFound();
    expect(requests).toEqual([]);
  });

  it("shows not found for a missing run", async () => {
    serveWorkspace();
    serveRun(() => problem("agent-run-not-found", 404));
    renderAt(routePath);
    await notFound();
    expect(
      screen.queryByRole("link", { name: "Về kế hoạch" }),
    ).not.toBeInTheDocument();
  });

  it("links a Manual Mode session back to its workspace", async () => {
    serveWorkspace({ mode: "manual" });
    renderAt(routePath);
    expect(
      await screen.findByText(
        "Kế hoạch này ở chế độ tự lập lịch nên không có lượt chạy với AI.",
      ),
    ).toBeVisible();
    expect(await workspaceLink()).toHaveAttribute("href", workspacePath);
    expect(runReads()).toEqual([]);
  });

  it("shows not found and reads nothing with the switch off", async () => {
    agentSwitch.on = false;
    serveWorkspace();
    serveRun();
    renderAt(routePath);
    await notFound();
    await delay(50);
    expect(requests).toEqual([]);
  });
});

describe("Agent route: languages", () => {
  it("shows the layout in English", async () => {
    serveWorkspace({ mode: "agent" });
    renderAt(routePath, "en");
    expect(
      await screen.findByRole("heading", { level: 1, name: "Assistant run" }),
    ).toBeVisible();
    expect(
      await screen.findByText(
        "This plan has no assistant run yet. You can start one from the planner.",
      ),
    ).toBeVisible();
    expect(
      screen.getByRole("link", { name: "Back to planner" }),
    ).toHaveAttribute("href", workspacePath);
    expect(document.title).toBe("Assistant run · TripMind");
  });
});

describe("Agent route: following the run", () => {
  const processing = () =>
    run({ state: "processing", milestone: "findingCandidates" });
  const eventsPath = `/planning-sessions/${plannerSessionId}/agent-runs/${runId}/events`;

  /** Serves the run's stream; the test writes into it or closes it. */
  function serveEvents() {
    const streams: {
      signal: AbortSignal;
      send: (snapshot: unknown) => void;
      write: (text: string) => void;
      close: () => void;
    }[] = [];
    server.use(
      http.get(
        `${api}/planning-sessions/:id/agent-runs/:runId/events`,
        ({ request }) => {
          let controller!: ReadableStreamDefaultController<Uint8Array>;
          const body = new ReadableStream<Uint8Array>({
            start(value) {
              controller = value;
            },
          });
          streams.push({
            signal: request.signal,
            send: (snapshot) => {
              const { progressRevision } = snapshot as {
                progressRevision: number;
              };
              controller.enqueue(
                new TextEncoder().encode(
                  `id: ${progressRevision}\nevent: progress\ndata: ${JSON.stringify(snapshot)}\n\n`,
                ),
              );
            },
            write: (text) => controller.enqueue(new TextEncoder().encode(text)),
            close: () => controller.close(),
          });
          return new HttpResponse(body, {
            headers: { "Content-Type": "text/event-stream" },
          });
        },
      ),
    );
    return streams;
  }

  async function follow() {
    serveWorkspace();
    serveRun(() => HttpResponse.json(processing()));
    const streams = serveEvents();
    const view = renderAt(routePath);
    await waitFor(() => expect(streams).toHaveLength(1));
    return { streams, view };
  }

  it("shows a streamed state without reading again", async () => {
    const { streams } = await follow();
    streams[0]!.send(
      run({
        progressRevision: 2,
        state: "failed",
        milestone: "finished",
        outcome: {
          code: "providerUnavailable",
          message: "Dịch vụ AI tạm thời gián đoạn.",
          severity: "error",
        },
      }),
    );

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Dịch vụ AI tạm thời gián đoạn.",
    );
    expect(runReads().map((request) => request.path)).toEqual([
      expect.stringMatching(new RegExp(`${runId}$`)),
      eventsPath,
    ]);
    expect(sent("POST")).toEqual([]);
  });

  it("closes the stream when the creator leaves the route", async () => {
    const user = userEvent.setup();
    const { streams } = await follow();

    await user.click(await workspaceLink());

    await waitFor(() => expect(streams[0]!.signal.aborted).toBe(true));
  });

  it("closes the stream when the creator signs out elsewhere", async () => {
    const { streams } = await follow();
    const otherTab = new BroadcastChannel("tripmind-session-sync");

    otherTab.postMessage({ type: "signedOut" });

    await waitFor(() => expect(streams[0]!.signal.aborted).toBe(true));
    otherTab.close();
  });

  it.each([
    ["denied", 403, "access-denied", "Tài khoản này không lập được kế hoạch"],
    ["missing", 404, "agent-run-not-found", "Không tìm thấy kế hoạch"],
    [
      "signed out",
      401,
      "invalid-access-token",
      "Hãy đăng nhập để lập kế hoạch",
    ],
  ])(
    "shows the %s surface when the read after a closed stream fails",
    async (_name, status, type, heading) => {
      const { streams } = await follow();
      serveSession(null);
      serveRun(() => problem(type, status));

      streams[0]!.close();

      await stateHeading(heading);
      expect(streams).toHaveLength(1);
    },
  );

  describe("showing saved progress", () => {
    const failedOutcome = {
      code: "providerUnavailable",
      message: "Dịch vụ AI tạm thời gián đoạn.",
      severity: "error",
    };
    const next = (overrides: Record<string, unknown>) =>
      run({
        progressRevision: 2,
        state: "processing",
        milestone: "findingCandidates",
        ...overrides,
      });
    const announcer = () => screen.getByTestId("progress-announcer");
    const progressBar = () =>
      screen.queryByRole("progressbar", { name: "Tiến độ lượt chạy" });
    const pausedText =
      "Cập nhật trực tiếp đang tạm dừng. Đang hiển thị trạng thái đã lưu gần nhất.";
    const checkAgain = () =>
      screen.queryByRole("button", { name: "Kiểm tra lại" });

    /** A proposal run whose session, proposal and stream are served. */
    async function followProposal(
      snapshot: () => Record<string, unknown>,
      inputRevision = 1,
    ) {
      const people = travelers(3);
      server.use(
        http.get(`${api}/planning-sessions/:id`, () =>
          HttpResponse.json({ ...proposalSession(people), inputRevision }),
        ),
        http.get(
          `${api}/planning-sessions/:id/agent-runs/:runId/proposal`,
          () => HttpResponse.json(proposal(people)),
        ),
      );
      serveRun(() => HttpResponse.json(snapshot()));
      const streams = serveEvents();
      renderAt(routePath);
      return streams;
    }

    it.each(["queued", "processing"])(
      "shows an indeterminate indicator while the run is %s",
      async (state) => {
        serveWorkspace();
        serveRun(() => HttpResponse.json(run({ state })));
        const streams = serveEvents();
        renderAt(routePath);

        await waitFor(() => expect(progressBar()).toBeVisible());
        expect(progressBar()).not.toHaveAttribute("aria-valuenow");
        const link = await workspaceLink();
        await waitFor(() => expect(streams).toHaveLength(1));

        streams[0]!.send(next({ state: "completed", milestone: "finished" }));

        expect(await screen.findByText("Đã hoàn tất")).toBeVisible();
        expect(progressBar()).not.toBeInTheDocument();
        // The way back stays where it was.
        expect(await workspaceLink()).toBe(link);
      },
    );

    it("announces a new milestone once, without moving focus", async () => {
      const user = userEvent.setup();
      const { streams } = await follow();
      expect(announcer()).toHaveTextContent("");
      const link = await workspaceLink();
      link.focus();

      streams[0]!.send(next({ milestone: "buildingSchedule" }));
      await waitFor(() =>
        expect(announcer()).toHaveTextContent(
          "Đang xử lý. Đang tạo lịch trình",
        ),
      );
      expect(link).toHaveFocus();

      const spoken = announcer().firstChild;
      streams[0]!.send(next({ milestone: "buildingSchedule" }));
      streams[0]!.write(": heartbeat\n\n");
      streams[0]!.send(
        next({ progressRevision: 3, milestone: "buildingSchedule" }),
      );
      await delay(200);
      expect(announcer().firstChild).toBe(spoken);

      serveRun(() =>
        HttpResponse.json(
          next({ progressRevision: 3, milestone: "buildingSchedule" }),
        ),
      );
      await user.click(screen.getByRole("combobox", { name: /Ngôn ngữ/ }));
      await user.click(screen.getByRole("option", { name: "English" }));
      expect(await screen.findByText("Building your itinerary")).toBeVisible();
      await delay(200);
      expect(announcer().firstChild).toBe(spoken);
    });

    it("announces the outcome when the run ends", async () => {
      const { streams } = await follow();

      streams[0]!.send(
        next({
          state: "failed",
          milestone: "finished",
          outcome: failedOutcome,
        }),
      );

      await waitFor(() =>
        expect(announcer()).toHaveTextContent(
          `Không hoàn tất. Đã xong bước này. ${failedOutcome.message}`,
        ),
      );
    });

    it("announces the pause and loads the proposal without a reload", async () => {
      const streams = await followProposal(() =>
        proposalRun({
          progressRevision: 1,
          state: "processing",
          milestone: "findingCandidates",
          proposalAvailable: false,
        }),
      );
      await waitFor(() => expect(streams).toHaveLength(1));

      streams[0]!.send(proposalRun({ progressRevision: 2 }));

      expect(
        await screen.findByRole("list", { name: "Địa điểm đề xuất" }),
      ).toBeVisible();
      await waitFor(() =>
        expect(announcer()).toHaveTextContent(
          "Chờ bạn xác nhận. Đã xong bước này",
        ),
      );
    });

    it("leaves a confirmation to its own announcement", async () => {
      const user = userEvent.setup();
      const confirmed = () =>
        proposalRun({
          progressRevision: 4,
          state: "queued",
          phase: "generation",
          milestone: "queued",
          actions: {
            editSelection: false,
            confirmSelection: false,
            adoptResult: false,
          },
        });
      server.use(
        http.post(
          `${api}/planning-sessions/:id/agent-runs/:runId/confirmation`,
          () => HttpResponse.json(confirmed(), { status: 202 }),
        ),
      );
      const streams = await followProposal(() => proposalRun());

      await user.click(
        await screen.findByRole("button", { name: "Xác nhận và tạo lịch" }),
      );
      await waitFor(() =>
        expect(screen.getByTestId("confirm-announcer")).toHaveTextContent(
          "Đã gửi xác nhận. Đang chờ xử lý",
        ),
      );
      await delay(200);
      expect(announcer()).toHaveTextContent("");

      await waitFor(() => expect(streams).toHaveLength(1));
      streams[0]!.send({
        ...confirmed(),
        progressRevision: 5,
        state: "processing",
        milestone: "buildingSchedule",
      });
      await waitFor(() =>
        expect(announcer()).toHaveTextContent(
          "Đang xử lý. Đang tạo lịch trình",
        ),
      );
    });

    it.each([
      ["agent-result-unavailable", 409, "Đã hoàn tất"],
      ["access-denied", 403, "Tài khoản này không lập được kế hoạch"],
    ])(
      "reads the result once it is available, answered by %s",
      async (type, status, shown) => {
        let reads = 0;
        server.use(
          http.get(
            `${api}/planning-sessions/:id/agent-runs/:runId/result`,
            () => {
              reads += 1;
              return problem(type, status);
            },
          ),
        );
        const { streams } = await follow();
        expect(reads).toBe(0);

        streams[0]!.send(
          next({
            state: "completed",
            milestone: "finished",
            resultAvailable: true,
          }),
        );

        await waitFor(() => expect(reads).toBe(1));
        expect(await screen.findByText(shown)).toBeVisible();
      },
    );

    it("says that updates are paused until a stream answers again", async () => {
      const { streams } = await follow();
      expect(screen.queryByText(pausedText)).not.toBeInTheDocument();

      streams[0]!.close();

      expect(await screen.findByText(pausedText)).toBeVisible();
      expect(checkAgain()).toBeVisible();
      expect(screen.getByText("Đang tìm địa điểm")).toBeVisible();

      await waitFor(() => expect(streams).toHaveLength(2));
      // The reconnect repeats the saved snapshot.
      streams[1]!.send(processing());

      await waitFor(() =>
        expect(screen.queryByText(pausedText)).not.toBeInTheDocument(),
      );
      expect(checkAgain()).not.toBeInTheDocument();
    });

    it("reads the same run on Check again and keeps focus in the page", async () => {
      const user = userEvent.setup();
      const { streams, view } = await follow();
      streams[0]!.close();
      await screen.findByText(pausedText);
      const ended = () => next({ state: "completed", milestone: "finished" });
      serveRun(() => HttpResponse.json(ended()));
      const before = runReads().length;

      await user.click(checkAgain()!);

      expect(await screen.findByText("Đã hoàn tất")).toBeVisible();
      expect(runReads().slice(before)[0]!.path).toMatch(
        new RegExp(`${runId}$`),
      );
      expect(screen.queryByText(pausedText)).not.toBeInTheDocument();
      expect(
        screen.getByRole("heading", { level: 1, name: "Lượt lập lịch với AI" }),
      ).toHaveFocus();
      expect(sent("POST")).toEqual([]);

      view.unmount();
      renderAt(routePath);
      expect(await screen.findByText("Đã hoàn tất")).toBeVisible();
    });

    it("shows the latest saved state after leaving and reopening", async () => {
      const user = userEvent.setup();
      await follow();

      await user.click(await workspaceLink());
      const reopen = await screen.findByRole("link", { name: "Xem lượt chạy" });
      // The run ends while the creator is away.
      serveRun(() =>
        HttpResponse.json(next({ state: "completed", milestone: "finished" })),
      );
      await user.click(reopen);

      await pageHeading();
      expect(await screen.findByText("Đã hoàn tất")).toBeVisible();
      expect(sent("POST")).toEqual([]);
    });

    it("offers one check when the read also fails during recovery", async () => {
      const { streams } = await follow();
      serveRun(() => problem("internal-error", 500));

      streams[0]!.close();

      expect(await screen.findByText(pausedText)).toBeVisible();
      expect(
        screen.getByText("Không đọc được trạng thái lượt chạy."),
      ).toBeVisible();
      expect(checkAgain()).toBeVisible();
      expect(
        screen.queryByRole("button", { name: "Thử lại" }),
      ).not.toBeInTheDocument();
      expect(screen.getByText("Đang tìm địa điểm")).toBeVisible();
    });

    it.each([
      ["earlier trip details", 2, null],
      ["changed inputs", 1, "inputsChanged"],
      ["a newer run", 1, "superseded"],
    ])(
      "offers no run actions for a run with %s",
      async (_name, inputRevision, code) => {
        await followProposal(
          () =>
            proposalRun({
              outcome: code && {
                code,
                message: "Lượt chạy đã cũ.",
                severity: "info",
              },
            }),
          inputRevision,
        );

        await screen.findByRole("list", { name: "Địa điểm đề xuất" });
        expect(
          screen.getByText(
            "Lượt chạy này không còn hiệu lực vì thông tin chuyến đi đã thay đổi hoặc đã có lượt mới. Bản nháp có thể chỉnh sửa vẫn được giữ.",
          ),
        ).toBeVisible();
        expect(
          screen.getByRole("link", {
            name: "Mở kế hoạch để chỉnh lịch hoặc yêu cầu đề xuất mới",
          }),
        ).toHaveAttribute("href", workspacePath);
        expect(
          screen.queryByRole("button", { name: /^(Ghim|Loại|Khôi phục)/ }),
        ).not.toBeInTheDocument();
        expect(
          screen.queryByRole("button", { name: "Xác nhận và tạo lịch" }),
        ).not.toBeInTheDocument();
      },
    );

    it("drops a pressed Confirm once its run is replaced", async () => {
      const user = userEvent.setup();
      let replaced = false;
      server.use(
        http.post(
          `${api}/planning-sessions/:id/agent-runs/:runId/confirmation`,
          () => {
            replaced = true;
            return problem("agent-input-revision-stale", 409);
          },
        ),
      );
      await followProposal(() =>
        replaced
          ? proposalRun({
              progressRevision: 4,
              outcome: {
                code: "inputsChanged",
                message: "Lượt chạy đã cũ.",
                severity: "info",
              },
            })
          : proposalRun(),
      );

      await user.click(
        await screen.findByRole("button", { name: "Xác nhận và tạo lịch" }),
      );

      expect(await screen.findByRole("alert")).toHaveTextContent(
        "Thông tin chuyến đi đã thay đổi nên không xác nhận được.",
      );
      expect(
        screen.queryByRole("button", { name: "Xác nhận và tạo lịch" }),
      ).not.toBeInTheDocument();
      // Focus does not fall to the page with the control.
      expect(screen.getByText("Chưa xác nhận")).toHaveFocus();
    });
  });
});
