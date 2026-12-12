import { render, screen, waitFor, within } from "@testing-library/react";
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
const proposalUrl = `${api}/planning-sessions/:id/agent-runs/:runId/proposal`;
const selectionUrl = `${api}/planning-sessions/:id/agent-runs/:runId/selection`;

const museum = "Bảo tàng Chứng tích Chiến tranh";
const street = "Phố đi bộ Nguyễn Huệ";

interface Sets {
  pinnedPlaceIds: string[];
  removedPlaceIds: string[];
}

interface Write extends Sets {
  selectionRevision: number;
}

/** The server's saved selection, and the writes it received. */
let saved: Write;
let writes: Write[];

const stored = () => HttpResponse.json({ ...saved, confirmed: false });

interface Serve {
  sets?: Partial<Sets>;
  run?: Record<string, unknown>;
  kind?: "complete" | "partial";
  /** Answers a write; the default stores it under the next revision. */
  write?: () => Response | Promise<Response>;
}

function serve({ sets, run = {}, kind = "complete", write }: Serve = {}) {
  saved = {
    selectionRevision: 1,
    pinnedPlaceIds: [],
    removedPlaceIds: [],
    ...sets,
  };
  server.use(
    http.get(`${api}/planning-sessions/:id`, () =>
      HttpResponse.json(proposalSession(group)),
    ),
    http.get(`${api}/planning-sessions/:id/agent-runs/:runId`, () =>
      HttpResponse.json(proposalRun(run)),
    ),
    http.get(proposalUrl, () => {
      const body = proposal(group, { kind });
      if (body.selection) {
        body.selection = { ...saved, confirmed: false };
      }
      return HttpResponse.json(body);
    }),
    http.put(selectionUrl, async ({ request }) => {
      const sent = (await request.json()) as Write;
      writes.push(sent);
      if (write) return write();
      saved = { ...sent, selectionRevision: sent.selectionRevision + 1 };
      return stored();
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

async function card(name: string) {
  const list = await screen.findByRole("list", { name: "Địa điểm đề xuất" });
  return within(
    within(list).getByRole("heading", { name }).closest("li") as HTMLElement,
  );
}

const button = (name: string) => screen.findByRole("button", { name });
const choiceButtons = () =>
  screen.queryAllByRole("button", { name: /^(Ghim|Loại|Khôi phục) / });
const aside = () =>
  screen.findByRole("complementary", { name: "Tổng quan đề xuất" });

beforeEach(() => {
  writes = [];
  serveSession("member");
});

describe("Agent selection: controls", () => {
  it("offers pin and remove on every card by place name", async () => {
    serve();
    renderRoute();

    const first = await card(museum);
    expect(
      first.getByRole("button", { name: `Ghim ${museum}` }),
    ).toHaveAttribute("aria-pressed", "false");
    expect(first.getByRole("button", { name: `Loại ${museum}` })).toBeVisible();
    expect(choiceButtons()).toHaveLength(16);
  });

  it("shows the saved pins and removals as text", async () => {
    serve({
      sets: { pinnedPlaceIds: [placeId(0)], removedPlaceIds: [placeId(1)] },
    });
    renderRoute();

    const pinned = await card(museum);
    expect(pinned.getByText("Đã ghim")).toBeVisible();
    expect(
      pinned.getByRole("button", { name: `Ghim ${museum}` }),
    ).toHaveAttribute("aria-pressed", "true");

    const removed = await card(street);
    expect(removed.getByText("Đã loại")).toBeVisible();
    expect(
      removed.getByRole("button", { name: `Khôi phục ${street}` }),
    ).toBeVisible();
    expect(
      removed.queryByRole("button", { name: `Ghim ${street}` }),
    ).not.toBeInTheDocument();
  });

  it.each([
    ["a partial proposal", { kind: "partial" as const }],
    [
      "a run that does not allow edits",
      {
        run: {
          actions: {
            editSelection: false,
            confirmSelection: false,
            adoptResult: false,
          },
        },
      },
    ],
  ])("offers no choice controls for %s", async (_name, options) => {
    serve(options);
    renderRoute();

    await card(museum);
    expect(choiceButtons()).toEqual([]);
  });
});

describe("Agent selection: saving", () => {
  it("sends the full sets with the revision each write returned", async () => {
    const user = userEvent.setup();
    serve();
    renderRoute();

    await user.click(await button(`Ghim ${museum}`));
    await waitFor(async () =>
      expect((await card(museum)).getByText("Đã ghim")).toBeVisible(),
    );
    await user.click(await button(`Loại ${street}`));
    await waitFor(async () =>
      expect((await card(street)).getByText("Đã loại")).toBeVisible(),
    );

    expect(writes).toEqual([
      {
        selectionRevision: 1,
        pinnedPlaceIds: [placeId(0)],
        removedPlaceIds: [],
      },
      {
        selectionRevision: 2,
        pinnedPlaceIds: [placeId(0)],
        removedPlaceIds: [placeId(1)],
      },
    ]);
  });

  it("unpins a place in the same write that removes it", async () => {
    const user = userEvent.setup();
    serve({ sets: { pinnedPlaceIds: [placeId(0)] } });
    renderRoute();

    await user.click(await button(`Loại ${museum}`));

    await waitFor(() =>
      expect(writes).toEqual([
        {
          selectionRevision: 1,
          pinnedPlaceIds: [],
          removedPlaceIds: [placeId(0)],
        },
      ]),
    );
  });

  it("holds every choice while a write is pending, then keeps focus", async () => {
    const user = userEvent.setup();
    let release!: () => void;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    serve({
      write: async () => {
        await held;
        saved = {
          selectionRevision: 2,
          pinnedPlaceIds: [],
          removedPlaceIds: [placeId(0)],
        };
        return stored();
      },
    });
    renderRoute();

    const remove = await button(`Loại ${museum}`);
    await user.click(remove);
    for (const control of choiceButtons()) {
      expect(control).toHaveAttribute("aria-disabled", "true");
    }
    await user.click(await button(`Ghim ${street}`));
    await user.click(remove);
    expect(writes).toHaveLength(1);

    remove.focus();
    release();

    const restore = await button(`Khôi phục ${museum}`);
    expect(restore).toHaveFocus();
    expect(restore).not.toHaveAttribute("aria-disabled");
  });

  it("keeps the last remaining place and says why", async () => {
    const user = userEvent.setup();
    serve({
      sets: {
        removedPlaceIds: Array.from({ length: 7 }, (_, i) => placeId(i + 1)),
      },
    });
    renderRoute();

    const remove = await button(`Loại ${museum}`);
    expect(remove).toHaveAttribute("aria-disabled", "true");
    expect(remove).toHaveAccessibleDescription("Cần giữ ít nhất một địa điểm.");
    await user.click(remove);
    await delay(50);
    expect(writes).toEqual([]);
  });
});

describe("Agent selection: summary", () => {
  it("lists the choices and marks removed places in the outline", async () => {
    const user = userEvent.setup();
    serve({ sets: { pinnedPlaceIds: [placeId(0)] } });
    renderRoute();

    const summary = within(await aside());
    expect(
      summary.getByRole("heading", { name: "Lựa chọn của bạn" }),
    ).toBeVisible();
    expect(
      summary.getByRole("list", { name: "Đã ghim (1)" }),
    ).toHaveTextContent(museum);
    expect(summary.getByText("Đã loại (0)")).toBeVisible();

    await user.click(await button(`Loại ${street}`));

    expect(
      await summary.findByRole("list", { name: "Đã loại (1)" }),
    ).toHaveTextContent(street);
    expect(summary.getByText(`${museum} · ${street} (đã loại)`)).toBeVisible();
  });
});

describe("Agent selection: problems", () => {
  it("loads the latest choices when the selection is stale", async () => {
    const user = userEvent.setup();
    let first = true;
    serve({
      write: () => {
        if (first) {
          first = false;
          // Another tab removed the street meanwhile.
          saved = {
            selectionRevision: 5,
            pinnedPlaceIds: [],
            removedPlaceIds: [placeId(1)],
          };
          return problem("agent-selection-stale", 409);
        }
        return stored();
      },
    });
    renderRoute();

    await user.click(await button(`Ghim ${museum}`));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Lựa chọn đã thay đổi. Hãy xem lại lựa chọn mới nhất trước khi chọn tiếp.",
    );
    expect((await card(street)).getByText("Đã loại")).toBeVisible();
    expect((await card(museum)).queryByText("Đã ghim")).toBeNull();

    await user.click(await button(`Ghim ${museum}`));
    await waitFor(() => expect(writes).toHaveLength(2));
    expect(writes[1]).toEqual({
      selectionRevision: 5,
      pinnedPlaceIds: [placeId(0)],
      removedPlaceIds: [placeId(1)],
    });
  });

  it.each([
    [
      "agent-selection-not-editable",
      {},
      "Lượt chạy này hiện không cho sửa lựa chọn.",
    ],
    [
      "agent-input-revision-stale",
      {},
      "Thông tin chuyến đi đã thay đổi. Hãy bắt đầu lượt mới từ trang kế hoạch.",
    ],
    ["agent-run-limit-reached", {}, "Lượt chạy này đã hết số lần tạo lịch."],
    [
      "planning-session-closed",
      { state: "cancelled", scheduleId: null },
      "Kế hoạch này đã đóng nên không sửa được lựa chọn.",
    ],
  ])("explains %s and keeps the proposal", async (type, extra, reason) => {
    const user = userEvent.setup();
    serve({ write: () => problem(type, 409, extra) });
    renderRoute();

    await user.click(await button(`Ghim ${museum}`));

    expect(await screen.findByRole("alert")).toHaveTextContent(reason);
    expect((await card(museum)).queryByText("Đã ghim")).toBeNull();
    expect(choiceButtons()).toHaveLength(16);
  });

  it("reads the run again after a refusal and drops what it no longer allows", async () => {
    const user = userEvent.setup();
    let allowed = true;
    serve({
      write: () => {
        allowed = false;
        return problem("agent-selection-not-editable", 409);
      },
    });
    server.use(
      http.get(`${api}/planning-sessions/:id/agent-runs/:runId`, () =>
        HttpResponse.json(
          proposalRun({
            actions: {
              editSelection: allowed,
              confirmSelection: allowed,
              adoptResult: false,
            },
          }),
        ),
      ),
    );
    renderRoute();

    await user.click(await button(`Ghim ${museum}`));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Lượt chạy này hiện không cho sửa lựa chọn.",
    );
    expect(choiceButtons()).toEqual([]);
    // The pressed control is gone, so focus stays on the card.
    await waitFor(() =>
      expect(
        screen.getByRole("button", { name: `Chi tiết ${museum}` }),
      ).toHaveFocus(),
    );
  });

  it("reports a write that failed for another reason", async () => {
    const user = userEvent.setup();
    serve({ write: () => problem("internal-error", 500) });
    renderRoute();

    await user.click(await button(`Ghim ${museum}`));

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Không lưu được lựa chọn. Hãy thử lại.",
    );
    expect(await button(`Ghim ${museum}`)).not.toHaveAttribute("aria-disabled");
  });

  it("hides planning when a write is denied", async () => {
    const user = userEvent.setup();
    serve({ write: () => problem("access-denied", 403) });
    renderRoute();

    await user.click(await button(`Ghim ${museum}`));

    expect(
      await screen.findByRole("heading", {
        name: "Tài khoản này không lập được kế hoạch",
      }),
    ).toBeVisible();
  });

  it("shows not found when the run is gone", async () => {
    const user = userEvent.setup();
    serve({
      write: () => {
        server.use(
          http.get(`${api}/planning-sessions/:id/agent-runs/:runId`, () =>
            problem("agent-run-not-found", 404),
          ),
        );
        return problem("agent-run-not-found", 404);
      },
    });
    renderRoute();

    await user.click(await button(`Ghim ${museum}`));

    expect(
      await screen.findByRole("heading", { name: "Không tìm thấy kế hoạch" }),
    ).toBeVisible();
  });
});

describe("Agent selection: English", () => {
  it("names the controls in English", async () => {
    serve({ sets: { removedPlaceIds: [placeId(1)] } });
    renderRoute("en");

    expect(await button("Pin War Remnants Museum")).toBeVisible();
    expect(await button("Remove War Remnants Museum")).toBeVisible();
    expect(await button("Restore Nguyen Hue Walking Street")).toBeVisible();
  });
});
