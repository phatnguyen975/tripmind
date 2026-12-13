import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  plannerSessionId,
  problem,
  serveSession,
} from "../../tests/support/plans";
import {
  agentResult,
  placeId,
  proposal,
  proposalRun,
  proposalSession,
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

const routePath = `/plans/${plannerSessionId}/agent`;
const group = travelers(3);
const runUrl = `${api}/planning-sessions/:id/agent-runs/:runId`;

const museum = "Bảo tàng Chứng tích Chiến tranh";
const street = "Phố đi bộ Nguyễn Huệ";

const actions = (editSelection: boolean, confirmSelection: boolean) => ({
  editSelection,
  confirmSelection,
  adoptResult: false,
});

/** The snapshot a confirmation answers with. */
const queued = (selectionRevision: number) => ({
  progressRevision: 4,
  state: "queued",
  phase: "generation",
  milestone: "queued",
  actions: actions(false, false),
  selectionRevision,
});

/** A run whose generation ended, with the selection it used. */
const generated = {
  state: "completed",
  phase: "generation",
  resultAvailable: true,
  actions: actions(true, false),
};

interface Selection {
  selectionRevision: number;
  pinnedPlaceIds: string[];
  removedPlaceIds: string[];
  confirmed: boolean;
}

/** The server's state, and the requests that could change it. */
let selection: Selection;
let run: Record<string, unknown>;
let writes: { method: string; path: string; body: unknown }[] = [];
const confirmations = () =>
  writes
    .filter(({ path }) => path.endsWith("/confirmation"))
    .map(({ body }) => body);

interface Serve {
  saved?: Partial<Selection>;
  snapshot?: Record<string, unknown>;
  /** The proposal body; the default is complete and confirmable. */
  body?: () => ReturnType<typeof proposal>;
  /** Answers a confirmation; the default queues the generation. */
  confirm?: () => Response | Promise<Response>;
}

function serve({
  saved,
  snapshot = {},
  body = () => proposal(group),
  confirm,
}: Serve = {}) {
  selection = {
    selectionRevision: 1,
    pinnedPlaceIds: [],
    removedPlaceIds: [],
    confirmed: false,
    ...saved,
  };
  run = snapshot;
  server.use(
    http.get(`${api}/planning-sessions/:id`, () =>
      HttpResponse.json(proposalSession(group)),
    ),
    http.get(runUrl, () => HttpResponse.json(proposalRun(run))),
    http.get(`${runUrl}/proposal`, () => {
      const read = body();
      if (read.selection) read.selection = selection;
      return HttpResponse.json(read);
    }),
    http.get(`${runUrl}/result`, () => HttpResponse.json(agentResult(group))),
    http.put(`${runUrl}/selection`, async ({ request }) => {
      const sent = (await request.json()) as Selection;
      selection = {
        ...sent,
        selectionRevision: sent.selectionRevision + 1,
        confirmed: false,
      };
      run = { actions: actions(true, true) };
      return HttpResponse.json(selection);
    }),
    http.post(`${runUrl}/confirmation`, async ({ request }) => {
      if (confirm) return confirm();
      const sent = (await request.clone().json()) as Selection;
      selection = { ...selection, confirmed: true };
      run = queued(sent.selectionRevision);
      return HttpResponse.json(proposalRun(run), { status: 202 });
    }),
  );
}

function renderRoute(locale?: "en") {
  localStorage.clear();
  if (locale) localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[routePath]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const confirmName = "Xác nhận và tạo lịch";
const confirmButton = () => screen.findByRole("button", { name: confirmName });
const queryConfirm = () => screen.queryByRole("button", { name: /xác nhận/i });
const button = (name: string) => screen.findByRole("button", { name });
/** A finished generation keeps the proposal behind this control. */
const reopenProposal = async (user: ReturnType<typeof userEvent.setup>) =>
  user.click(await button("Xem lại địa điểm đã chọn"));
const panel = () => screen.findByRole("region", { name: "Lựa chọn của bạn" });
const announced = (text: string) =>
  waitFor(() =>
    expect(screen.getByTestId("confirm-announcer")).toHaveTextContent(text),
  );
const cardsShown = () =>
  screen.findByRole("list", { name: "Địa điểm đề xuất" });

/** A promise the test settles, to hold a response. */
function gate() {
  let open!: () => void;
  const passed = new Promise<void>((resolve) => {
    open = resolve;
  });
  return { open, passed };
}

beforeEach(() => {
  writes = [];
  server.events.on("request:start", async ({ request }) => {
    const path = new URL(request.url).pathname;
    if (!path.startsWith("/planning-sessions") || request.method === "GET") {
      return;
    }
    const copy = request.clone();
    writes.push({
      method: request.method,
      path,
      body: await copy.json().catch(() => null),
    });
  });
  serveSession("member");
});

afterEach(() => {
  server.events.removeAllListeners();
});

describe("Agent confirmation: confirming", () => {
  it.each([202, 200])(
    "sends the saved revision once and shows the snapshot on %s",
    async (status) => {
      const user = userEvent.setup();
      const answer = gate();
      serve({
        confirm: async () => {
          await answer.passed;
          selection = { ...selection, confirmed: true };
          run = queued(1);
          return HttpResponse.json(proposalRun(run), { status });
        },
      });
      renderRoute();

      const confirm = await confirmButton();
      expect(within(await panel()).getByText("Chưa xác nhận")).toBeVisible();
      await user.click(confirm);
      expect(confirm).toHaveAttribute("aria-disabled", "true");
      await user.click(confirm);
      answer.open();

      expect(await screen.findByText("Đang chờ xử lý")).toBeVisible();
      expect(within(await panel()).getByText("Đã xác nhận")).toBeVisible();
      await announced("Đã gửi xác nhận. Đang chờ xử lý");
      expect(confirm).toHaveFocus();
      expect(confirm).toHaveAttribute("aria-disabled", "true");
      expect(confirmations()).toEqual([{ selectionRevision: 1 }]);
      expect(writes).toHaveLength(1);
    },
  );

  it.each([
    [
      "a run that does not allow confirmation",
      { snapshot: { actions: actions(true, false) } },
    ],
    [
      "a selection with no place left",
      {
        saved: {
          removedPlaceIds: Array.from({ length: 8 }, (_, i) => placeId(i)),
        },
      },
    ],
  ])("does not offer confirmation for %s", async (_name, options) => {
    serve(options);
    renderRoute();

    await cardsShown();
    expect(queryConfirm()).not.toBeInTheDocument();
  });

  it("waits for a pending choice and the run read, then sends the new revision", async () => {
    const user = userEvent.setup();
    const stored = gate();
    const reread = gate();
    serve();
    renderRoute();
    await confirmButton();
    server.use(
      http.put(`${runUrl}/selection`, async () => {
        await stored.passed;
        selection = {
          selectionRevision: 2,
          pinnedPlaceIds: [placeId(0)],
          removedPlaceIds: [],
          confirmed: false,
        };
        return HttpResponse.json(selection);
      }),
      http.get(runUrl, async () => {
        await reread.passed;
        return HttpResponse.json(proposalRun({ progressRevision: 4 }));
      }),
    );

    await user.click(await button(`Ghim ${museum}`));
    const confirm = await confirmButton();
    expect(confirm).toHaveAttribute("aria-disabled", "true");
    stored.open();
    await delay(30);
    expect(confirm).toHaveAttribute("aria-disabled", "true");
    await user.click(confirm);
    expect(confirmations()).toEqual([]);

    reread.open();
    await waitFor(() => expect(confirm).not.toHaveAttribute("aria-disabled"));
    await user.click(confirm);
    await waitFor(() =>
      expect(confirmations()).toEqual([{ selectionRevision: 2 }]),
    );
  });

  it("holds every choice while the confirmation is pending", async () => {
    const user = userEvent.setup();
    const answer = gate();
    serve({
      confirm: async () => {
        await answer.passed;
        return HttpResponse.json(proposalRun(queued(1)), { status: 202 });
      },
    });
    renderRoute();

    await user.click(await confirmButton());
    const pin = await button(`Ghim ${museum}`);
    expect(pin).toHaveAttribute("aria-disabled", "true");
    await user.click(pin);
    expect(writes.map(({ method }) => method)).toEqual(["POST"]);
    answer.open();
    await screen.findByText("Đang chờ xử lý");
  });
});

describe("Agent confirmation: rejections", () => {
  it("asks for another review when the selection is stale", async () => {
    const user = userEvent.setup();
    let first = true;
    serve({
      confirm: () => {
        if (!first) {
          return HttpResponse.json(proposalRun(queued(5)), { status: 202 });
        }
        first = false;
        selection = {
          selectionRevision: 5,
          pinnedPlaceIds: [],
          removedPlaceIds: [placeId(1)],
          confirmed: false,
        };
        return problem("agent-selection-stale", 409);
      },
    });
    renderRoute();

    await user.click(await confirmButton());

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Lựa chọn đã thay đổi. Hãy xem lại lựa chọn mới nhất trước khi xác nhận.",
    );
    expect(await button(`Khôi phục ${street}`)).toBeVisible();
    await user.click(await confirmButton());
    await waitFor(() =>
      expect(confirmations()).toEqual([
        { selectionRevision: 1 },
        { selectionRevision: 5 },
      ]),
    );
  });

  it.each([
    [
      "agent-selection-not-confirmable",
      {},
      "Đề xuất này chưa đủ điều kiện để xác nhận.",
    ],
    [
      "agent-input-revision-stale",
      {},
      "Thông tin chuyến đi đã thay đổi nên không xác nhận được.",
    ],
    ["agent-run-limit-reached", {}, "Lượt chạy này đã hết số lần tạo lịch."],
    [
      "planning-session-closed",
      { state: "cancelled", scheduleId: null },
      "Kế hoạch này đã đóng nên không xác nhận được.",
    ],
  ])("explains %s", async (type, extra, reason) => {
    const user = userEvent.setup();
    serve({ confirm: () => problem(type, 409, extra) });
    renderRoute();

    await user.click(await confirmButton());

    expect(await screen.findByRole("alert")).toHaveTextContent(reason);
    const link = screen.queryByRole("link", {
      name: "Mở kế hoạch để bắt đầu lượt mới",
    });
    if (type === "agent-input-revision-stale") {
      expect(link).toHaveAttribute("href", `/plans/${plannerSessionId}`);
    } else {
      expect(link).not.toBeInTheDocument();
    }
  });

  it.each([
    [
      "a full queue",
      "agent-queue-unavailable",
      503,
      "Dịch vụ lập lịch đang bận. Lựa chọn vẫn được lưu và chưa xác nhận.",
    ],
    [
      "another failure",
      "internal-error",
      500,
      "Chưa xác nhận được. Hãy thử lại.",
    ],
  ])(
    "keeps the selection after %s and retries the same revision",
    async (_name, type, status, reason) => {
      const user = userEvent.setup();
      let first = true;
      serve({
        confirm: () => {
          if (first) {
            first = false;
            return problem(type, status);
          }
          selection = { ...selection, confirmed: true };
          run = queued(1);
          return HttpResponse.json(proposalRun(run), { status: 202 });
        },
      });
      renderRoute();

      await user.click(await confirmButton());
      expect(await screen.findByRole("alert")).toHaveTextContent(reason);
      expect(within(await panel()).getByText("Chưa xác nhận")).toBeVisible();

      await user.click(screen.getByRole("button", { name: "Thử lại" }));
      expect(await confirmButton()).toHaveFocus();
      expect(await screen.findByText("Đang chờ xử lý")).toBeVisible();
      expect(confirmations()).toEqual([
        { selectionRevision: 1 },
        { selectionRevision: 1 },
      ]);
      expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    },
  );

  it.each([
    ["access-denied", 403, "Tài khoản này không lập được kế hoạch"],
    ["agent-run-not-found", 404, "Không tìm thấy kế hoạch"],
  ])("follows plan access handling on %s", async (type, status, heading) => {
    const user = userEvent.setup();
    serve({
      confirm: () => {
        if (status === 404) {
          server.use(http.get(runUrl, () => problem(type, status)));
        }
        return problem(type, status);
      },
    });
    renderRoute();

    await user.click(await confirmButton());

    expect(await screen.findByRole("heading", { name: heading })).toBeVisible();
  });
});

describe("Agent confirmation: after a generation", () => {
  it("reads without writing, then confirms a revision on the same run", async () => {
    const user = userEvent.setup();
    serve({ saved: { confirmed: true }, snapshot: generated });
    renderRoute();
    await reopenProposal(user);

    const region = within(await panel());
    expect(region.getByText("Đã xác nhận")).toBeVisible();
    expect(queryConfirm()).not.toBeInTheDocument();
    await delay(50);
    expect(writes).toEqual([]);

    await user.click(await button(`Ghim ${museum}`));
    expect(await region.findByText("Chưa xác nhận")).toBeVisible();
    await user.click(await confirmButton());
    expect(await screen.findByText("Đang chờ xử lý")).toBeVisible();

    const runPath = `/planning-sessions/${plannerSessionId}/agent-runs/125c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13`;
    // No Start, no draft write and no input change.
    expect(writes.map(({ method, path }) => `${method} ${path}`)).toEqual([
      `PUT ${runPath}/selection`,
      `POST ${runPath}/confirmation`,
    ]);
    expect(confirmations()).toEqual([{ selectionRevision: 2 }]);
  });
});

describe("Agent confirmation: a run that cannot be read again", () => {
  it("says so and offers the reread that brings Confirm back", async () => {
    const user = userEvent.setup();
    serve({ saved: { confirmed: true }, snapshot: generated });
    let reads = 0;
    // The first read lands, the one after the stored choice fails.
    server.use(
      http.get(runUrl, () =>
        ++reads === 2
          ? problem("internal-error", 500)
          : HttpResponse.json(proposalRun(run)),
      ),
    );
    renderRoute();

    await reopenProposal(user);
    await user.click(await button(`Ghim ${museum}`));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Không đọc được trạng thái lượt chạy.",
    );
    expect(queryConfirm()).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Thử lại" }));

    expect(await confirmButton()).toBeVisible();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });
});

describe("Agent confirmation: reaching it", () => {
  it("jumps from the start of the proposal to the confirmation region", async () => {
    const user = userEvent.setup();
    serve();
    renderRoute();

    await user.click(
      await screen.findByRole("link", { name: "Đến phần xác nhận" }),
    );

    expect(await panel()).toHaveFocus();
  });

  it("confirms and announces in English", async () => {
    const user = userEvent.setup();
    serve();
    renderRoute("en");

    expect(
      await screen.findByRole("link", { name: "Jump to confirmation" }),
    ).toBeVisible();
    await user.click(
      await screen.findByRole("button", {
        name: "Confirm and build itinerary",
      }),
    );

    await announced("Selection confirmed. Waiting to start");
  });
});
