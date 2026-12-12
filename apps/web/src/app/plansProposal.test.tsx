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
  candidate,
  proposal,
  proposalRun,
  proposalSession,
  shortfallOutcome,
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

let proposalReads = 0;

interface Serve {
  people?: typeof group;
  creator?: number | null;
  run?: Record<string, unknown>;
  body?: () => Response;
}

function serve({
  people = group,
  creator = 0,
  run = {},
  body = () => HttpResponse.json(proposal(people)),
}: Serve = {}) {
  server.use(
    http.get(`${api}/planning-sessions/:id`, () =>
      HttpResponse.json(proposalSession(people, creator)),
    ),
    http.get(`${api}/planning-sessions/:id/agent-runs/:runId`, () =>
      HttpResponse.json(proposalRun(run)),
    ),
    http.get(`${api}/planning-sessions/:id/agent-runs/:runId/proposal`, () =>
      body(),
    ),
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

const list = (name = "Địa điểm đề xuất") => screen.findByRole("list", { name });
const cards = async (name?: string) =>
  within(await list(name)).getAllByRole("listitem");
const selector = () => screen.getByRole("combobox", { name: /^Điểm cho/ });
const shortfallLink = () =>
  screen.queryByRole("link", {
    name: "Mở kế hoạch để đổi thông tin hoặc chỉnh lịch",
  });
const noConfirmAction = () =>
  expect(
    screen.queryByRole("button", { name: /xác nhận/i }),
  ).not.toBeInTheDocument();

beforeEach(() => {
  proposalReads = 0;
  server.events.on("request:start", ({ request }) => {
    if (new URL(request.url).pathname.endsWith("/proposal")) proposalReads++;
  });
  serveSession("member");
});

afterEach(() => {
  server.events.removeAllListeners();
});

describe("Agent proposal: reading", () => {
  it("shows one card per candidate with its name and place fact", async () => {
    serve();
    renderRoute();

    const shown = await cards();
    expect(shown).toHaveLength(8);
    expect(
      within(shown[0]!).getByRole("heading", {
        name: "Bảo tàng Chứng tích Chiến tranh",
      }),
    ).toBeVisible();
    expect(within(shown[0]!).getByText("Trong nhà")).toBeVisible();
    expect(within(shown[1]!).getByText("Ngoài trời")).toBeVisible();
    expect(shortfallLink()).not.toBeInTheDocument();
    expect(proposalReads).toBe(1);
  });

  it("keeps the run status and reads nothing without a proposal", async () => {
    serve({
      run: {
        state: "processing",
        milestone: "findingCandidates",
        proposalAvailable: false,
      },
    });
    renderRoute();

    expect(await screen.findByText("Đang tìm địa điểm")).toBeVisible();
    await delay(50);
    expect(proposalReads).toBe(0);
  });

  it("keeps the run status when the proposal is unavailable", async () => {
    serve({ body: () => problem("agent-proposal-unavailable", 409) });
    renderRoute();

    await waitFor(() => expect(proposalReads).toBe(1));
    await delay(50);
    expect(screen.getByText("Đã xong bước này")).toBeVisible();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("offers a retry when the proposal cannot be read", async () => {
    const user = userEvent.setup();
    serve({ body: () => problem("internal-error", 500) });
    renderRoute();

    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Không đọc được đề xuất.",
    );
    serve();
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(await cards()).toHaveLength(8);
  });

  it.each([
    ["access-denied", 403, "Tài khoản này không lập được kế hoạch"],
    ["agent-run-not-found", 404, "Không tìm thấy kế hoạch"],
  ])("follows plan access handling on %s", async (type, status, heading) => {
    serve({ body: () => problem(type, status) });
    renderRoute();

    expect(await screen.findByRole("heading", { name: heading })).toBeVisible();
  });
});

describe("Agent proposal: a place that is gone", () => {
  it.each([
    [undefined, "Không còn khả dụng", "Địa điểm đề xuất"],
    ["en" as const, "No longer available", "Suggested places"],
  ])(
    "marks only that card, as the planner does (%s)",
    async (locale, label, listName) => {
      const body = proposal(group);
      body.candidates[1]!.place.available = false;
      serve({ body: () => HttpResponse.json(body) });
      renderRoute(locale);

      const shown = await cards(listName);
      expect(within(shown[1]!).getByText(label)).toBeVisible();
      expect(within(shown[0]!).queryByText(label)).not.toBeInTheDocument();
      expect(screen.getAllByText(label)).toHaveLength(1);
    },
  );
});

describe("Agent proposal: traveler fit", () => {
  it("starts on the creator and shows the selected traveler's score", async () => {
    const user = userEvent.setup();
    const many = travelers(20);
    serve({ people: many, creator: 1 });
    renderRoute();

    const shown = await cards();
    expect(selector()).toHaveTextContent("Minh");
    expect(within(shown[0]!).getByText("1/10")).toBeVisible();
    expect(within(shown[0]!).getByText(/^Hợp với Minh vì/)).toHaveAttribute(
      "lang",
      "vi",
    );

    await user.click(selector());
    expect(screen.getAllByRole("option")).toHaveLength(20);
    await user.click(screen.getByRole("option", { name: "Khách 20" }));

    // Candidate 0 scores 19 % 11 for the twentieth traveler.
    expect(within((await cards())[0]!).getByText("8/10")).toBeVisible();
  });

  it("starts on the first participant when the creator does not travel", async () => {
    serve({ creator: null });
    renderRoute();

    await cards();
    expect(selector()).toHaveTextContent("Linh");
  });
});

describe("Agent proposal: details", () => {
  const html = "<b>đậm</b> & rõ";

  function serveMarkup() {
    const body = proposal(group);
    body.candidates[0]!.scores[2]!.rationale = html;
    serve({ body: () => HttpResponse.json(body) });
  }

  const trigger = () =>
    screen.findByRole("button", {
      name: "Details for War Remnants Museum",
    });

  it("lists every score with its rationale as plain text in the run language", async () => {
    const user = userEvent.setup();
    serveMarkup();
    renderRoute("en");

    await user.click(await trigger());
    const dialog = screen.getByRole("dialog", { name: "War Remnants Museum" });
    const rows = within(dialog).getAllByRole("listitem");
    expect(rows.map((row) => row.textContent)).toEqual([
      expect.stringMatching(/^Linh.*0\/10/),
      expect.stringMatching(/^Minh.*1\/10/),
      expect.stringMatching(/^An.*2\/10/),
    ]);
    const rationale = within(rows[2]!).getByText(html);
    expect(rationale).toHaveAttribute("lang", "vi");
    expect(rationale.querySelector("b")).toBeNull();
  });

  it.each(["Escape", "the close button"])(
    "closes with %s and returns focus to its trigger",
    async (way) => {
      const user = userEvent.setup();
      serveMarkup();
      renderRoute("en");

      const button = await trigger();
      await user.click(button);
      const dialog = screen.getByRole("dialog");
      if (way === "Escape") await user.keyboard("{Escape}");
      else
        await user.click(within(dialog).getByRole("button", { name: "Close" }));

      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      await waitFor(() => expect(button).toHaveFocus());
    },
  );
});

describe("Agent proposal: day outline", () => {
  it("groups names by trip date and time of day in the proposal's order", async () => {
    serve();
    renderRoute();

    const aside = await screen.findByRole("complementary", {
      name: "Tổng quan đề xuất",
    });
    const dates = within(aside).getAllByRole("heading", { level: 3 });
    expect(dates.map((heading) => heading.textContent)).toEqual([
      "Thứ Bảy 12/12",
      "Chủ Nhật 13/12",
    ]);
    const periods = within(aside)
      .getAllByRole("listitem")
      .map((item) => item.textContent);
    expect(periods).toEqual([
      "Buổi sángBảo tàng Chứng tích Chiến tranh · Phố đi bộ Nguyễn Huệ",
      "Buổi chiềuĐịa điểm 3",
      "Ban đêmĐịa điểm 4",
      "Buổi tốiĐịa điểm 5",
    ]);
  });
});

describe("Agent proposal: shortfall", () => {
  it("shows a partial proposal with its explanation and a way back", async () => {
    const body = proposal(group, { kind: "partial", count: 3 });
    body.candidates[2]!.scores = [];
    serve({
      run: {
        state: "limited",
        selectionRevision: null,
        outcome: shortfallOutcome,
      },
      body: () => HttpResponse.json(body),
    });
    renderRoute();

    const shown = await cards();
    expect(shown).toHaveLength(3);
    expect(within(shown[2]!).getByText("Chưa có điểm")).toBeVisible();
    expect(
      screen.getByRole("heading", { name: "Chưa đủ địa điểm để tạo lịch" }),
    ).toBeVisible();
    expect(screen.getAllByText(shortfallOutcome.message)).toHaveLength(1);
    expect(shortfallLink()).toHaveAttribute(
      "href",
      `/plans/${plannerSessionId}`,
    );
    noConfirmAction();
  });

  it("explains an empty proposal without a traveler selector", async () => {
    serve({
      run: { state: "limited", selectionRevision: null },
      body: () =>
        HttpResponse.json(proposal(group, { kind: "partial", count: 0 })),
    });
    renderRoute();

    expect(
      await screen.findByRole("heading", {
        name: "Chưa có địa điểm phù hợp",
      }),
    ).toBeVisible();
    expect(shortfallLink()).toBeVisible();
    expect(screen.queryByRole("combobox", { name: /^Điểm cho/ })).toBeNull();
    noConfirmAction();
  });

  it("explains a complete proposal that cannot be confirmed", async () => {
    const body = proposal(group);
    body.candidates[0] = candidate(0, group.slice(0, 2));
    serve({ body: () => HttpResponse.json(body) });
    renderRoute();

    expect(await cards()).toHaveLength(8);
    expect(
      screen.getByRole("heading", { name: "Đề xuất này chưa xác nhận được" }),
    ).toBeVisible();
    expect(
      screen.getByText("Một số người đi chưa có điểm đã kiểm chứng."),
    ).toBeVisible();
    expect(shortfallLink()).toBeVisible();
    noConfirmAction();
  });
});
