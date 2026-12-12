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
    ];

    const first = renderAt(routePath);
    expect(await screen.findByText("Đang xử lý")).toBeVisible();
    expect(screen.getByText("Đang tìm địa điểm")).toBeVisible();
    expect(requests).toEqual(reads);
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
