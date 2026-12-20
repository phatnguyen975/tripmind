import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { useEffect } from "react";
import { MemoryRouter, useLocation } from "react-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  api,
  evaluationBody,
  evaluationDigest,
  plannerSession,
  plannerSessionId,
  serveGroups,
  serveSession,
  stopUuid,
  type PlannerSessionFixture,
} from "../../tests/support/plans";
import { scheduleDetail, serveSchedule } from "../../tests/support/schedules";
import { server } from "../../tests/support/server";

const scheduleId = "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e";

const planned: PlannerSessionFixture = {
  inputRevision: 2,
  draftRevision: 5,
  itinerary: {
    "2026-12-12": [
      {
        stopId: stopUuid(1),
        placeId: "p002",
        startMinute: 660,
        endMinute: 720,
      },
    ],
  },
};

const visited: string[] = [];

function LocationProbe() {
  const location = useLocation();
  useEffect(() => {
    visited.push(location.pathname);
  }, [location.pathname]);
  return null;
}

/**
 * Loads the app afresh with the environment of a production build. The real
 * `getAppEnv` reads it, so nothing here decides what Agent Mode is.
 */
async function renderProduction(path: string, agentModeSetting?: "true") {
  vi.resetModules();
  vi.stubEnv("DEV", false);
  vi.stubEnv("MODE", "production");
  vi.stubEnv("VITE_AGENT_MODE", agentModeSetting);
  const { AppRoutes } = await import("@/app/App");
  const { AppProviders } = await import("@/app/providers/AppProviders");
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
        <LocationProbe />
      </AppProviders>
    </MemoryRouter>,
  );
}

function serveSessionBody(fixture: PlannerSessionFixture) {
  server.use(
    http.get(`${api}/planning-sessions/:id`, () =>
      HttpResponse.json({
        ...plannerSession(fixture),
        evaluation: evaluationBody(),
      }),
    ),
  );
}

/** Serves the start of a plan and its Save, and records both request bodies. */
function serveManualPlan() {
  const starts: unknown[] = [];
  const saves: unknown[] = [];
  serveSessionBody(planned);
  serveSchedule(scheduleDetail({ scheduleId }));
  server.use(
    http.get(`${api}/places`, () =>
      HttpResponse.json({
        release: { version: "hcm-r1" },
        items: [
          {
            id: "p017",
            nameVi: "Chợ Bến Thành",
            nameEn: "Ben Thanh Market",
            type: { code: "market", labelVi: "Chợ" },
            district: "Quận 1",
            priceLevel: 1,
            primaryImage: null,
          },
        ],
        nextCursor: null,
      }),
    ),
    http.post(`${api}/planning-sessions`, async ({ request }) => {
      starts.push(await request.json());
      return HttpResponse.json(
        {
          sessionId: plannerSessionId,
          state: "open",
          evaluationStatus: "available",
        },
        { status: 201 },
      );
    }),
    http.post(`${api}/schedules`, async ({ request }) => {
      saves.push(await request.json());
      return HttpResponse.json(scheduleDetail({ scheduleId }), {
        status: 201,
      });
    }),
  );
  return { starts, saves };
}

const modeChoice = () => screen.queryByRole("group", { name: "Cách lập lịch" });
const agentPanel = () =>
  screen.queryByRole("region", { name: "Trợ lý lập lịch" });

beforeEach(() => {
  localStorage.clear();
  visited.length = 0;
  // 2026-12-07 10:00 in Ho Chi Minh City. Only Date is faked.
  vi.useFakeTimers({ toFake: ["Date"] });
  vi.setSystemTime(new Date("2026-12-07T03:00:00Z"));
  serveSession("member");
  serveGroups();
});

afterEach(() => {
  server.events.removeAllListeners();
  vi.useRealTimers();
  vi.unstubAllEnvs();
});

describe("Agent Mode exposure in a production build (FEAT-013-T03.5)", () => {
  it("lets a member start and save a Manual Mode plan, offering no other mode", async () => {
    const user = userEvent.setup();
    const { starts, saves } = serveManualPlan();
    await renderProduction("/plans/new");

    await screen.findByRole("radio", { name: "Một mình tôi" });
    expect(modeChoice()).not.toBeInTheDocument();
    fireEvent.change(screen.getByLabelText(/Ngày bắt đầu/), {
      target: { value: "2026-12-12" },
    });
    await user.type(
      screen.getByRole("combobox", { name: /Điểm xuất phát/ }),
      "ben",
    );
    await user.click(
      await screen.findByRole("option", { name: "Chợ Bến Thành" }),
    );
    await user.type(screen.getByLabelText(/Ngân sách của bạn/), "1.000.000");
    await user.click(screen.getByRole("button", { name: "Bắt đầu lập lịch" }));

    const checks = await screen.findByRole("region", {
      name: "Chi phí và kiểm tra",
    });
    expect(agentPanel()).not.toBeInTheDocument();
    await user.click(
      within(checks).getByRole("button", { name: "Lưu lịch trình" }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: "Xem lại và lưu lịch trình",
    });
    await user.click(
      within(dialog).getByRole("button", { name: "Lưu lịch trình" }),
    );

    await waitFor(() => expect(visited).toContain(`/schedules/${scheduleId}`));
    expect(starts).toHaveLength(1);
    expect(starts[0]).toMatchObject({ scope: "individual" });
    expect(starts[0]).not.toHaveProperty("mode");
    expect(saves).toEqual([
      {
        sessionId: plannerSessionId,
        inputRevision: 2,
        draftRevision: 5,
        estimateDigest: evaluationDigest,
      },
    ]);
  });

  it("shows no Agent panel on a session that was started in Agent Mode", async () => {
    serveSessionBody({ ...planned, mode: "agent" });

    await renderProduction(`/plans/${plannerSessionId}`);

    await screen.findByRole("heading", { name: "Thông tin chuyến đi" });
    expect(agentPanel()).not.toBeInTheDocument();
  });

  it("has no Agent run page, and reads nothing for its address", async () => {
    serveSessionBody({ ...planned, mode: "agent" });
    const reads: string[] = [];
    server.events.on("request:start", ({ request }) => {
      const { pathname } = new URL(request.url);
      if (pathname.startsWith("/planning-sessions")) reads.push(pathname);
    });

    await renderProduction(`/plans/${plannerSessionId}/agent`);

    expect(
      await screen.findByRole("heading", { name: "Không tìm thấy kế hoạch" }),
    ).toBeInTheDocument();
    // Long enough for a request the page should not send to show up.
    await delay(50);
    expect(reads).toEqual([]);
  });

  it("offers Agent Mode when VITE_AGENT_MODE is true", async () => {
    serveSessionBody({ ...planned, mode: "agent" });

    const form = await renderProduction("/plans/new", "true");
    expect(
      await screen.findByRole("group", { name: "Cách lập lịch" }),
    ).toBeInTheDocument();
    form.unmount();

    await renderProduction(`/plans/${plannerSessionId}`, "true");
    expect(
      await screen.findByRole("region", { name: "Trợ lý lập lịch" }),
    ).toBeInTheDocument();
  });
});
