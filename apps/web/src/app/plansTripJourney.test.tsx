import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { api, plannerSessionId, serveSession } from "../../tests/support/plans";
import {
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
const runUrl = `${api}/planning-sessions/:id/agent-runs/:runId`;
const group = travelers(3);

/** The same session as a trip of one person with their own budget. */
function individualSession() {
  const session = proposalSession(travelers(1));
  return {
    ...session,
    inputs: {
      ...session.inputs,
      scope: "individual",
      group: null,
      individualBudgetVnd: 1000000,
    },
    evaluation: {
      ...session.evaluation!,
      budget: { kind: "individual", amountVnd: 1000000 },
    },
  };
}

function serve({
  people = group,
  session = proposalSession(people) as object,
  run = {},
}: {
  people?: typeof group;
  session?: object;
  run?: Record<string, unknown>;
} = {}) {
  let snapshot = run;
  server.use(
    http.get(`${api}/planning-sessions/:id`, () => HttpResponse.json(session)),
    http.get(runUrl, () => HttpResponse.json(proposalRun(snapshot))),
    http.get(`${runUrl}/proposal`, () => HttpResponse.json(proposal(people))),
    http.post(`${runUrl}/confirmation`, () => {
      snapshot = {
        progressRevision: 4,
        state: "queued",
        phase: "generation",
        milestone: "queued",
      };
      return HttpResponse.json(proposalRun(snapshot), { status: 202 });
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

const items = async (name: string) =>
  within(await screen.findByRole("list", { name })).getAllByRole("listitem");
const details = async () =>
  (await items("Thông tin chuyến đi")).map((item) => item.textContent);
const currentStep = async () =>
  (await items("Các bước lập lịch"))
    .filter((item) => item.getAttribute("aria-current") === "step")
    .map((item) => item.textContent);

const dates = "12 thg 12, 2026 – 13 thg 12, 2026";

beforeEach(() => {
  serveSession("member");
});

describe("Agent proposal: trip details", () => {
  it("shows the dates, the travelers by name and the group budget", async () => {
    serve();
    renderRoute();

    expect(await details()).toEqual([
      dates,
      "Linh, Minh, An",
      expect.stringMatching(/^Ngân sách nhóm 3\.000\.000.*\(theo nhóm\)$/),
    ]);
  });

  it("counts a larger group", async () => {
    serve({ people: travelers(20) });
    renderRoute();

    expect((await details())[1]).toBe("20 người tham gia");
  });

  it("shows an individual trip with its budget", async () => {
    serve({ people: travelers(1), session: individualSession() });
    renderRoute();

    expect(await details()).toEqual([
      dates,
      "Cá nhân",
      expect.stringMatching(/^Ngân sách 1\.000\.000/),
    ]);
  });

  it.each([
    ["keeps the individual budget from the inputs", individualSession(), 3],
    ["leaves out a group budget it cannot read", proposalSession(group), 2],
  ])("%s without an evaluation", async (_name, session, count) => {
    serve({
      session: {
        ...session,
        evaluationStatus: "unavailable",
        evaluation: null,
      },
    });
    renderRoute();

    expect(await details()).toHaveLength(count);
  });

  it("comes before the planning steps, the jump link and the cards", async () => {
    serve();
    renderRoute();

    const order = [
      await screen.findByRole("list", { name: "Thông tin chuyến đi" }),
      screen.getByRole("list", { name: "Các bước lập lịch" }),
      screen.getByRole("link", { name: "Đến phần xác nhận" }),
      screen.getByRole("list", { name: "Địa điểm đề xuất" }),
    ];
    order.slice(1).forEach((later, index) => {
      expect(
        order[index]!.compareDocumentPosition(later) &
          Node.DOCUMENT_POSITION_FOLLOWING,
      ).toBeTruthy();
    });
  });

  it("reads in English", async () => {
    serve();
    renderRoute("en");

    expect(
      (await items("Trip details")).map((item) => item.textContent),
    ).toEqual([
      "Dec 12, 2026 – Dec 13, 2026",
      "Linh, Minh, An",
      expect.stringMatching(/^Group budget .*3,000,000/),
    ]);
    expect(
      (await items("Planning steps")).map((item) => item.textContent),
    ).toEqual([
      "1. Place proposal",
      "2. Build itinerary",
      "3. Review and save",
    ]);
  });
});

describe("Agent proposal: planning steps", () => {
  it("moves to building once the selection is confirmed", async () => {
    const user = userEvent.setup();
    serve();
    renderRoute();

    expect(await currentStep()).toEqual(["1. Đề xuất địa điểm"]);
    await user.click(
      screen.getByRole("button", { name: "Xác nhận và tạo lịch" }),
    );

    await screen.findByText("Đang chờ xử lý");
    expect(await currentStep()).toEqual(["2. Tạo lịch trình"]);
  });

  it("marks review once the run has a result", async () => {
    serve({
      run: { state: "completed", phase: "generation", resultAvailable: true },
    });
    renderRoute();

    expect(await currentStep()).toEqual(["3. Xem và lưu lịch"]);
  });
});
