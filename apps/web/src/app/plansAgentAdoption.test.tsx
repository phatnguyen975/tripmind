import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  plannerSessionId,
  problem,
  serveSession,
} from "../../tests/support/plans";
import {
  adoptedSession,
  agentResult,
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

const workspacePath = `/plans/${plannerSessionId}`;
const people = travelers(2);

/** What the server holds; each test changes it as another actor would. */
let store: {
  inputRevision: number;
  draftRevision: number;
  sessionState: "open" | "cancelled";
  runState: string;
  progressRevision: number;
  resultRevision: number;
  validation: "valid" | "invalid" | "unchecked";
  adoptable: boolean;
  /** The creator may change the selection and confirm it again. */
  reselectable: boolean;
  applied: number | null;
  first: number;
};
/** The body of every adoption sent. */
let posts: unknown[] = [];

const stops = () =>
  agentResult(people, { state: "invalid", first: store.first });

function session() {
  const body =
    store.applied === null
      ? {
          ...proposalSession(people),
          draft: { draftRevision: store.draftRevision, itinerary: [] },
        }
      : adoptedSession(people, store.draftRevision, stops());
  const closed = store.sessionState !== "open";
  return {
    ...body,
    inputRevision: store.inputRevision,
    state: store.sessionState,
    ...(closed ? { evaluation: null, evaluationStatus: "closed" } : {}),
  };
}

const run = () =>
  proposalRun({
    progressRevision: store.progressRevision,
    state: store.runState,
    phase: "repair",
    resultAvailable: true,
    actions: {
      editSelection: store.reselectable,
      confirmSelection: store.reselectable,
      adoptResult: store.adoptable,
    },
  });

const result = () =>
  agentResult(people, {
    state: store.validation,
    resultRevision: store.resultRevision,
    appliedDraftRevision: store.applied,
    first: store.first,
  });

/** What an accepted adoption changes. */
function apply() {
  store.draftRevision += 1;
  store.applied = store.draftRevision;
  store.adoptable = false;
  store.progressRevision += 1;
}

const accept = () => {
  apply();
  return HttpResponse.json(session());
};

function serve(adopt: () => Response | Promise<Response> = accept) {
  server.use(
    http.get(`${api}/planning-sessions/:id`, () =>
      HttpResponse.json(session()),
    ),
    http.get(`${api}/planning-sessions/:id/agent-runs/:runId`, () =>
      HttpResponse.json(run()),
    ),
    http.get(`${api}/planning-sessions/:id/agent-runs/:runId/proposal`, () =>
      HttpResponse.json(proposal(people)),
    ),
    http.get(`${api}/planning-sessions/:id/agent-runs/:runId/result`, () =>
      HttpResponse.json(result()),
    ),
    http.post(
      `${api}/planning-sessions/:id/agent-runs/:runId/result/adoption`,
      async ({ request }) => {
        posts.push(await request.json());
        return adopt();
      },
    ),
  );
}

beforeEach(() => {
  store = {
    inputRevision: 1,
    draftRevision: 1,
    sessionState: "open",
    runState: "limited",
    progressRevision: 6,
    resultRevision: 6,
    validation: "invalid",
    adoptable: true,
    reselectable: false,
    applied: null,
    first: 540,
  };
  posts = [];
  serveSession("member");
});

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

const useName = "Dùng kết quả này";
const useButton = () => screen.queryByRole("button", { name: useName });
const findUse = () => screen.findByRole("button", { name: useName });
const dialog = () => screen.queryByRole("dialog");
const confirmName = "Thay bằng kết quả này";
const editLink = () => screen.queryByRole("link", { name: "Chỉnh lịch trình" });
const reviewLink = () => screen.queryByRole("link", { name: "Xem lại và lưu" });
const appliedText = "Kết quả đã thay các điểm dừng trong bản nháp.";
const appliedNotice = () =>
  screen.findByText(appliedText, { selector: "[role=status] *" });

type User = ReturnType<typeof userEvent.setup>;

async function adopt(user: User) {
  await user.click(await findUse());
  await user.click(screen.getByRole("button", { name: confirmName }));
}

/** Opens the route and sends one adoption. */
async function adoptFromRoute() {
  const user = userEvent.setup();
  renderRoute();
  await adopt(user);
  return user;
}

const sent = (draftRevision = 1, resultRevision = 6, inputRevision = 1) => ({
  inputRevision,
  draftRevision,
  resultRevision,
});

describe("Result adoption: the offer and its dialog", () => {
  it.each(["Escape", "the X"])(
    "explains the replacement and returns focus after %s",
    async (how) => {
      const user = userEvent.setup();
      serve();
      renderRoute();
      const trigger = await findUse();

      await user.click(trigger);

      const open = screen.getByRole("dialog", {
        name: "Thay bản nháp bằng kết quả này?",
      });
      expect(open).toHaveAccessibleDescription(
        "Các điểm dừng trong bản nháp đang chỉnh sẽ được thay bằng kết quả này. Khi lưu, lịch sẽ được kiểm tra lại.",
      );
      if (how === "Escape") await user.keyboard("{Escape}");
      else await user.click(within(open).getByRole("button", { name: "Đóng" }));

      await waitFor(() => expect(dialog()).not.toBeInTheDocument());
      expect(trigger).toHaveFocus();
      expect(posts).toEqual([]);
    },
  );

  it.each([
    ["a valid result", () => (store.validation = "valid")],
    ["a preview", () => (store.validation = "unchecked")],
    ["a run that does not allow it", () => (store.adoptable = false)],
    ["a run of earlier trip details", () => (store.inputRevision = 2)],
  ])("offers no adoption for %s", async (_name, change) => {
    change();
    serve();
    renderRoute();
    await screen.findByRole("region", { name: "Kết quả lập lịch" });
    await delay(50);

    expect(useButton()).not.toBeInTheDocument();
  });

  it("works by keyboard in English", async () => {
    const user = userEvent.setup();
    serve();
    renderRoute("en");
    const trigger = await screen.findByRole("button", {
      name: "Use this result",
    });

    trigger.focus();
    await user.keyboard("{Enter}");
    const open = screen.getByRole("dialog", {
      name: "Replace the draft with this result?",
    });
    within(open)
      .getByRole("button", { name: "Replace with this result" })
      .focus();
    await user.keyboard("{Enter}");

    expect(
      await screen.findByRole("link", { name: "Edit itinerary" }),
    ).toBeVisible();
    expect(posts).toEqual([sent()]);
  });
});

describe("Result adoption: a confirmed replacement", () => {
  it("sends the reviewed revisions once and waits for the answer", async () => {
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    serve(async () => {
      await held;
      return accept();
    });
    const user = await adoptFromRoute();

    const confirm = screen.getByRole("button", { name: "Đang áp dụng…" });
    expect(confirm).toHaveAttribute("aria-disabled", "true");
    await user.click(confirm);
    await user.keyboard("{Escape}");
    expect(dialog()).toBeInTheDocument();
    expect(posts).toEqual([sent()]);

    release();

    await waitFor(() => expect(dialog()).not.toBeInTheDocument());
    expect(await appliedNotice()).toBeVisible();
    await waitFor(() =>
      expect(screen.getByTestId("confirm-announcer")).toHaveTextContent(
        appliedText,
      ),
    );
    expect(useButton()).not.toBeInTheDocument();
    expect(editLink()).toHaveAttribute("href", workspacePath);
    expect(reviewLink()).not.toBeInTheDocument();
    expect(document.body).not.toHaveFocus();
    expect(posts).toHaveLength(1);
  });

  it("sends once for two presses before the screen updates", async () => {
    const user = userEvent.setup();
    serve();
    renderRoute();
    await user.click(await findUse());
    const confirm = screen.getByRole("button", { name: confirmName });

    act(() => {
      confirm.click();
      confirm.click();
    });

    await appliedNotice();
    expect(posts).toEqual([sent()]);
  });

  it("shows the returned draft in the workspace", async () => {
    serve();
    const user = await adoptFromRoute();
    await appliedNotice();
    // Only the stored answer can fill the workspace now.
    server.use(
      http.get(`${api}/planning-sessions/:id`, () => new Promise(() => {})),
    );

    await user.click(editLink()!);

    expect(
      await screen.findAllByText("Bảo tàng Chứng tích Chiến tranh"),
    ).not.toHaveLength(0);
  });

  it("keeps Edit itinerary for a result adopted earlier", async () => {
    store.adoptable = false;
    store.applied = 2;
    store.draftRevision = 2;
    serve();
    renderRoute();

    await waitFor(() => expect(editLink()).toBeVisible());
    expect(reviewLink()).not.toBeInTheDocument();
    expect(useButton()).not.toBeInTheDocument();
  });

  it("sends the draft that a finished generation applied", async () => {
    let controller!: ReadableStreamDefaultController<Uint8Array>;
    store.runState = "processing";
    store.adoptable = false;
    serve();
    server.use(
      http.get(`${api}/planning-sessions/:id/agent-runs/:runId/events`, () => {
        const body = new ReadableStream<Uint8Array>({
          start(value) {
            controller = value;
          },
        });
        return new HttpResponse(body, {
          headers: { "Content-Type": "text/event-stream" },
        });
      }),
    );
    const user = userEvent.setup();
    renderRoute();
    await screen.findByText("Đang xử lý");
    await waitFor(() => expect(controller).toBeDefined());

    // The generation applied a draft, then left a result with violations.
    store.draftRevision = 4;
    store.runState = "limited";
    store.adoptable = true;
    store.progressRevision = 7;
    store.resultRevision = 7;
    controller.enqueue(
      new TextEncoder().encode(
        `id: 7\nevent: progress\ndata: ${JSON.stringify(run())}\n\n`,
      ),
    );
    await delay(100);
    await adopt(user);

    await waitFor(() => expect(posts).toEqual([sent(4, 7)]));
  });
});

describe("Result adoption: a later generation", () => {
  it("leaves nothing of an earlier adoption behind", async () => {
    let controller!: ReadableStreamDefaultController<Uint8Array>;
    store.reselectable = true;
    serve();
    server.use(
      http.post(
        `${api}/planning-sessions/:id/agent-runs/:runId/confirmation`,
        () => {
          store.runState = "queued";
          store.progressRevision = 8;
          return HttpResponse.json(run(), { status: 202 });
        },
      ),
      http.get(`${api}/planning-sessions/:id/agent-runs/:runId/events`, () => {
        const body = new ReadableStream<Uint8Array>({
          start(value) {
            controller = value;
          },
        });
        return new HttpResponse(body, {
          headers: { "Content-Type": "text/event-stream" },
        });
      }),
    );
    const user = await adoptFromRoute();
    await appliedNotice();

    await user.click(
      await screen.findByRole("button", { name: "Xem lại địa điểm đã chọn" }),
    );
    await user.click(
      await screen.findByRole("button", { name: "Xác nhận và tạo lịch" }),
    );
    await waitFor(() => expect(controller).toBeDefined());
    // The new generation is valid and applied to the draft by itself.
    store.runState = "completed";
    store.progressRevision = 9;
    store.resultRevision = 9;
    store.validation = "valid";
    store.draftRevision += 1;
    store.applied = store.draftRevision;
    controller.enqueue(
      new TextEncoder().encode(
        `id: 9\nevent: progress\ndata: ${JSON.stringify(run())}\n\n`,
      ),
    );

    expect(await screen.findByText("Đã kiểm tra: hợp lệ")).toBeVisible();
    await waitFor(() => expect(reviewLink()).toBeVisible());
    expect(
      screen.getAllByRole("link", { name: "Chỉnh lịch trình" }),
    ).toHaveLength(1);
    await waitFor(() =>
      expect(screen.queryByText(appliedText)).not.toBeInTheDocument(),
    );
  });
});

const staleDraft = (currentInputRevision: number) => () => {
  store.inputRevision = currentInputRevision;
  return problem("planning-revision-stale", 409, {
    currentInputRevision,
    currentDraft: { draftRevision: store.draftRevision, itinerary: [] },
  });
};

const draftChanged =
  "Bản nháp đã thay đổi. Hãy xem lại trước khi dùng kết quả.";

describe("Result adoption: conflicts", () => {
  it("keeps the newer draft and retries with its revision", async () => {
    serve(() => (posts.length === 1 ? staleDraft(1)() : accept()));
    const user = userEvent.setup();
    renderRoute();
    await findUse();
    store.draftRevision = 3;

    await adopt(user);

    expect(await screen.findByText(draftChanged)).toBeVisible();
    expect(
      screen.getByRole("link", { name: "Xem lại trong trang kế hoạch" }),
    ).toHaveAttribute("href", workspacePath);
    expect(posts).toEqual([sent(1)]);

    await adopt(user);

    expect(await appliedNotice()).toBeVisible();
    expect(posts).toEqual([sent(1), sent(3)]);
    expect(screen.queryByText(draftChanged)).not.toBeInTheDocument();
  });

  it("retries with the returned draft when the reread fails", async () => {
    let offline = false;
    serve(() => {
      if (posts.length > 1) return accept();
      offline = true;
      return staleDraft(1)();
    });
    server.use(
      http.get(`${api}/planning-sessions/:id`, () =>
        offline ? HttpResponse.error() : HttpResponse.json(session()),
      ),
    );
    const user = userEvent.setup();
    renderRoute();
    await findUse();
    store.draftRevision = 3;

    await adopt(user);
    await screen.findByText(draftChanged);
    await adopt(user);

    await waitFor(() => expect(posts).toEqual([sent(1), sent(3)]));
  });

  it("offers no retry once the trip details changed", async () => {
    serve(staleDraft(2));
    await adoptFromRoute();

    expect(await screen.findByText(draftChanged)).toBeVisible();
    await waitFor(() => expect(useButton()).not.toBeInTheDocument());
    expect(posts).toHaveLength(1);
  });

  it("rereads a changed result and asks for a new review", async () => {
    serve(() => {
      if (posts.length > 1) return accept();
      store.resultRevision = 8;
      store.first = 480;
      return problem("agent-result-stale", 409);
    });
    const user = await adoptFromRoute();

    expect(
      await screen.findByText(
        "Kết quả đã thay đổi. Hãy xem lại kết quả mới nhất trước khi dùng.",
      ),
    ).toBeVisible();
    expect(await screen.findByText(/08:00–09:00/)).toBeVisible();

    await adopt(user);

    await waitFor(() => expect(posts).toEqual([sent(1, 6), sent(1, 8)]));
  });
});

describe("Result adoption: refusals and lost answers", () => {
  it.each([
    [
      "agent-result-not-editable",
      {},
      "Kết quả này không dùng làm bản nháp được.",
    ],
    [
      "planning-session-closed",
      { state: "cancelled", scheduleId: null },
      "Kế hoạch này đã đóng nên không dùng được kết quả.",
    ],
  ])("explains %s and rereads the run", async (type, extra, reason) => {
    serve(() => {
      store.adoptable = false;
      if (type === "planning-session-closed") store.sessionState = "cancelled";
      return problem(type, 409, extra);
    });
    await adoptFromRoute();

    expect(await screen.findByText(reason)).toBeVisible();
    await waitFor(() => expect(useButton()).not.toBeInTheDocument());
    expect(document.body).not.toHaveFocus();
    expect(posts).toHaveLength(1);
  });

  it("reports an adoption whose answer was lost as applied", async () => {
    serve(() => {
      apply();
      return HttpResponse.error();
    });
    await adoptFromRoute();

    expect(await appliedNotice()).toBeVisible();
    expect(editLink()).toHaveAttribute("href", workspacePath);
    expect(useButton()).not.toBeInTheDocument();
    expect(document.body).not.toHaveFocus();
    await delay(50);
    expect(posts).toHaveLength(1);
  });

  it("offers it again when a lost request changed nothing", async () => {
    serve(() => {
      if (posts.length > 1) return accept();
      store.draftRevision = 2;
      return HttpResponse.error();
    });
    const user = await adoptFromRoute();

    expect(
      await screen.findByText(
        "Chưa áp dụng được kết quả. Bản nháp được giữ nguyên.",
      ),
    ).toBeVisible();
    await delay(50);
    expect(posts).toHaveLength(1);

    await adopt(user);

    expect(await appliedNotice()).toBeVisible();
    expect(posts).toEqual([sent(1), sent(2)]);
  });

  it("sends nothing until a lost adoption can be checked", async () => {
    let offline = false;
    serve(() => {
      apply();
      offline = true;
      return HttpResponse.error();
    });
    server.use(
      http.get(`${api}/planning-sessions/:id`, () =>
        offline ? HttpResponse.error() : HttpResponse.json(session()),
      ),
    );
    const user = await adoptFromRoute();

    expect(
      await screen.findByText(
        "Chưa xác nhận được kết quả đã được áp dụng hay chưa.",
      ),
    ).toBeVisible();
    expect(useButton()).not.toBeInTheDocument();

    offline = false;
    await user.click(screen.getByRole("button", { name: "Kiểm tra lại" }));

    expect(await appliedNotice()).toBeVisible();
    expect(document.body).not.toHaveFocus();
    expect(posts).toHaveLength(1);
  });

  // The result of an earlier adoption keeps its `appliedDraftRevision`.
  const notApplied = "Chưa áp dụng được kết quả. Bản nháp được giữ nguyên.";

  it.each([
    ["edited since", 2],
    ["left as adopted", 3],
  ])(
    "does not report a lost re-adoption as applied with the draft %s",
    async (_name, earlier) => {
      store.applied = earlier;
      store.draftRevision = 3;
      serve(() => HttpResponse.error());
      await adoptFromRoute();

      expect(await screen.findByText(notApplied)).toBeVisible();
      await waitFor(() =>
        expect(screen.queryByText(appliedText)).not.toBeInTheDocument(),
      );
      expect(useButton()).toBeVisible();
      expect(posts).toEqual([sent(3)]);
    },
  );

  it("does not report it as applied on Check again either", async () => {
    store.applied = 2;
    store.draftRevision = 3;
    let offline = false;
    serve(() => {
      offline = true;
      return HttpResponse.error();
    });
    server.use(
      http.get(`${api}/planning-sessions/:id`, () =>
        offline ? HttpResponse.error() : HttpResponse.json(session()),
      ),
    );
    const user = await adoptFromRoute();
    const check = await screen.findByRole("button", { name: "Kiểm tra lại" });

    offline = false;
    await user.click(check);

    expect(await screen.findByText(notApplied)).toBeVisible();
    await waitFor(() =>
      expect(screen.queryByText(appliedText)).not.toBeInTheDocument(),
    );
    expect(useButton()).toBeVisible();
    expect(posts).toEqual([sent(3)]);
  });

  it.each([
    ["access-denied", 403, "Tài khoản này không lập được kế hoạch"],
    ["agent-run-not-found", 404, "Không tìm thấy kế hoạch"],
    ["invalid-access-token", 401, "Hãy đăng nhập để lập kế hoạch"],
  ])("follows the access outcome of %s", async (type, status, heading) => {
    serve(() => {
      if (status === 404) {
        server.use(
          http.get(`${api}/planning-sessions/:id/agent-runs/:runId`, () =>
            problem(type, status),
          ),
        );
      }
      if (status === 401) serveSession(null);
      return problem(type, status);
    });
    await adoptFromRoute();

    expect(await screen.findByRole("heading", { name: heading })).toBeVisible();
  });
});
