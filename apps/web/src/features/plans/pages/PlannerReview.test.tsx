import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { formatVnd, LocaleProvider, LOCALE_STORAGE_KEY } from "@/shared/i18n";
import {
  api,
  evaluationBody,
  linh,
  minh,
  personEstimate,
  plannerSession,
  plannerSessionId,
  problem,
  stopUuid,
  violationBody,
  warningBody,
  type PlannerSessionFixture,
} from "../../../../tests/support/plans";
import { server } from "../../../../tests/support/server";
import { formatLocalDate } from "../model/formatLocalDate";
import { PlannerPage } from "./PlannerPage";

const stopOpening = stopUuid(1);
const stopRain = stopUuid(2);
const stopCharge = stopUuid(3);
const stopForecast = stopUuid(4);
const stopCalendar = stopUuid(5);
const stopOutside = stopUuid(6);

const stop = (stopId: string, placeId: string, startMinute: number) => ({
  stopId,
  placeId,
  startMinute,
  endMinute: startMinute + 60,
});

// The session body with the evaluation the test controls.
function sessionBody(
  fixture: PlannerSessionFixture,
  evaluation: Record<string, unknown> | null = evaluationBody(),
) {
  const session = plannerSession(fixture);
  return evaluation === null ? session : { ...session, evaluation };
}

function serve(...bodies: unknown[]) {
  const reads: { language: string | null }[] = [];
  server.use(
    http.get(`${api}/planning-sessions/:id`, ({ request }) => {
      reads.push({ language: request.headers.get("Accept-Language") });
      const body = bodies[Math.min(reads.length, bodies.length) - 1];
      return body instanceof Response
        ? body.clone()
        : HttpResponse.json(body as object);
    }),
  );
  return reads;
}

function renderPlanner(locale: "vi" | "en" = "en") {
  localStorage.setItem(LOCALE_STORAGE_KEY, locale);
  const sessionManager = createSessionManager({ baseUrl: api });
  sessionManager.setSession({
    outcome: "signedIn",
    accessToken: "member-token",
    expiresIn: 3600,
    account: {
      id: "member-1",
      role: "member",
      displayName: "Linh",
      avatarUrl: null,
    },
  });
  const client = createHttpClient({ baseUrl: api, sessionManager });
  const signOutLocal = vi.fn();
  const denyPlans = vi.fn();
  render(
    <LocaleProvider>
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter initialEntries={[`/plans/${plannerSessionId}`]}>
          <Routes>
            <Route
              path="/plans/:sessionId"
              element={
                <PlannerPage
                  status="authenticated"
                  account={{
                    id: "member-1",
                    role: "member",
                    displayName: "Linh",
                    avatarUrl: null,
                  }}
                  client={client}
                  denied={false}
                  denyPlans={denyPlans}
                  signOutLocal={signOutLocal}
                  isCurrent={() => true}
                  sessionId={plannerSessionId}
                  agentMode={false}
                />
              }
            />
            <Route path="/signin" element={<p>Sign in page</p>} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </LocaleProvider>,
  );
  return { signOutLocal, denyPlans, user: userEvent.setup() };
}

const panel = async () =>
  screen.findByRole("region", { name: "Spending and checks" });
const stopCard = (stopId: string) =>
  document.querySelector<HTMLElement>(`[data-stop-id="${stopId}"]`)!;

// A trip with every stop the rule messages below name.
const itinerary = {
  "2026-12-12": [
    stop(stopOpening, "p002", 660),
    stop(stopRain, "p015", 870),
    stop(stopCharge, "p023", 960),
    stop(stopForecast, "p017", 1080),
    stop(stopCalendar, "p079", 1140),
  ],
  // A date no longer in the trip keeps its stop in a dashed card.
  "2026-12-14": [stop(stopOutside, "p001", 540)],
};

describe("Spending and checks: amounts", () => {
  it("shows Linh's AC-020 estimate against the budget with a named meter", async () => {
    serve(sessionBody({ itinerary }));
    renderPlanner();
    const region = await panel();
    const row = within(region).getByText("Linh").closest("li")!;
    expect(row).toHaveTextContent(formatVnd(90000, "en"));
    expect(
      within(region).getByText(
        `${formatVnd(90000, "en")} of ${formatVnd(1000000, "en")}`,
      ),
    ).toBeInTheDocument();
    const meter = within(region).getByRole("progressbar", {
      name: "Total spending against the budget",
    });
    expect(meter).toHaveAttribute("value", "90000");
    expect(meter).toHaveAttribute("max", "1000000");
    expect(region).toHaveTextContent("Data release hcm-r1");
    expect(within(region).getByRole("heading", { level: 2 })).toHaveAttribute(
      "tabindex",
      "-1",
    );
  });

  it("flags only the person over the applicable cap and shows no cap amount", async () => {
    serve(
      sessionBody(
        { scope: "group" },
        evaluationBody({
          budget: { kind: "group", amountVnd: 3000000 },
          participants: [
            personEstimate({
              id: linh,
              estimateVnd: 850000,
              exceedsApplicableCap: true,
            }),
            personEstimate({ id: minh, estimateVnd: 400000 }),
          ],
          totalVnd: 1250000,
          violations: [
            violationBody(
              "participantCapExceeded",
              "A participant is above the applicable personal cap.",
            ),
          ],
          saveable: false,
        }),
      ),
    );
    renderPlanner();
    const region = await panel();
    const linhRow = within(region).getByText("Linh").closest("li")!;
    const minhRow = within(region).getByText("Minh").closest("li")!;
    expect(linhRow).toHaveTextContent("over the applicable personal cap");
    expect(minhRow).not.toHaveTextContent("personal cap");
    // The only amounts are the two estimates, the total and the budget.
    const amounts =
      (region.textContent ?? "").match(/₫\d{1,3}(?:,\d{3})*/g) ?? [];
    expect([...new Set(amounts)].sort()).toEqual(
      [850000, 400000, 1250000, 3000000].map((n) => formatVnd(n, "en")).sort(),
    );
  });

  it("shows no cap text and no problems for the AC-026 session", async () => {
    serve(
      sessionBody(
        { scope: "group" },
        evaluationBody({
          budget: { kind: "group", amountVnd: 3000000 },
          participants: [
            personEstimate({ id: linh, estimateVnd: 850000 }),
            personEstimate({ id: minh, estimateVnd: 850000 }),
          ],
          totalVnd: 1700000,
        }),
      ),
    );
    renderPlanner();
    const region = await panel();
    expect(region).not.toHaveTextContent("personal cap");
    expect(region).toHaveTextContent("No problems found");
    expect(region).not.toHaveTextContent("above the budget");
  });

  it("says the total is above the budget when it is", async () => {
    serve(
      sessionBody(
        { scope: "group" },
        evaluationBody({
          budget: { kind: "group", amountVnd: 3000000 },
          totalVnd: 3000001,
          violations: [
            violationBody("groupBudgetExceeded", "Above the group budget."),
          ],
          saveable: false,
        }),
      ),
    );
    renderPlanner();
    const region = await panel();
    expect(region).toHaveTextContent("The total is above the budget.");
    expect(
      within(region).getByRole("progressbar", {
        name: "Total spending against the budget",
      }),
    ).toHaveAttribute("value", "3000000");
  });

  it("speaks Vietnamese when the language is Vietnamese", async () => {
    serve(sessionBody({ itinerary }));
    renderPlanner("vi");
    const region = await screen.findByRole("region", {
      name: "Chi phí và kiểm tra",
    });
    expect(within(region).getByText("Kiểm tra lại")).toBeInTheDocument();
  });
});

describe("Spending and checks: problems", () => {
  const messages = {
    opening: "Open only 09:00–11:00; this stop runs 11:00–12:00.",
    rain: "Rain is likely from 14:30.",
    holiday: "This place is closed on the holiday.",
    charge: "The entry charge at this place can't be established.",
  };
  const problemsSession = () =>
    sessionBody(
      { itinerary },
      evaluationBody({
        participants: [personEstimate({ id: linh, complete: false })],
        violations: [
          violationBody("openingPeriod", messages.opening, {
            stopId: stopOpening,
            date: "2026-12-12",
          }),
          violationBody("rain", messages.rain, {
            stopId: stopRain,
            date: "2026-12-12",
          }),
          violationBody("holidayClosure", messages.holiday, {
            stopId: stopOpening,
            date: "2026-12-12",
            civilDate: "2027-01-01",
          }),
          violationBody("visitChargeUnresolved", messages.charge, {
            stopId: stopCharge,
            date: "2026-12-12",
            participantId: linh,
          }),
          violationBody("outsideTripDates", "This date left the trip.", {
            stopId: stopOutside,
            date: "2026-12-14",
          }),
        ],
        saveable: false,
      }),
    );

  it("shows each message on its stop and in the panel, and blocks Save", async () => {
    serve(problemsSession());
    renderPlanner();
    const region = await panel();
    for (const [message, stopId] of [
      [messages.opening, stopOpening],
      [messages.holiday, stopOpening],
      [messages.rain, stopRain],
      [messages.charge, stopCharge],
    ] as const) {
      expect(within(stopCard(stopId)).getByText(message)).toBeInTheDocument();
      expect(within(region).getByText(message)).toBeInTheDocument();
    }
    expect(
      within(stopCard(stopOutside)).getByText("This date left the trip."),
    ).toBeInTheDocument();
    expect(within(region).getByText("5 problems to fix")).toBeInTheDocument();
    expect(within(region).getByText("Linh").closest("li")).toHaveTextContent(
      "estimate incomplete",
    );
    const save = within(region).getByRole("button", { name: "Save schedule" });
    expect(save).toBeDisabled();
    const hint = document.getElementById(
      save.getAttribute("aria-describedby") ?? "none",
    );
    expect(hint).toHaveTextContent("Fix the problems above");
    // Each violation sits on an error surface, on its stop and in the panel.
    expect(
      within(stopCard(stopRain)).getByText(messages.rain).closest("li"),
    ).toHaveAttribute("data-tone", "violation");
    expect(
      within(region).getByText(messages.rain).closest("li"),
    ).toHaveAttribute("data-tone", "violation");
  });

  it("moves focus to the stop card, including one in the dashed card", async () => {
    serve(problemsSession());
    const { user } = renderPlanner();
    const region = await panel();
    // Two problems name this stop, so two buttons lead to it.
    const toOpening = within(region).getAllByRole("button", {
      name: /Go to stop.*Museum of Vietnamese History/,
    });
    expect(toOpening).toHaveLength(2);
    await user.click(toOpening[0]!);
    expect(stopCard(stopOpening)).toHaveFocus();
    await user.click(
      within(region).getByRole("button", {
        name: /Go to stop.*War Remnants Museum/,
      }),
    );
    expect(stopCard(stopOutside)).toHaveFocus();
  });

  it("lists plan-level and unknown problems without Go to stop", async () => {
    serve(
      sessionBody(
        { scope: "group" },
        evaluationBody({
          budget: { kind: "group", amountVnd: 3000000 },
          violations: [
            violationBody("scheduleEmpty", "Add at least one stop."),
            violationBody("groupBudgetExceeded", "Above the group budget."),
            violationBody("somethingNew", "A rule added in a later release."),
          ],
          saveable: false,
        }),
      ),
    );
    renderPlanner();
    const region = await panel();
    for (const message of [
      "Add at least one stop.",
      "Above the group budget.",
      "A rule added in a later release.",
    ]) {
      expect(within(region).getByText(message)).toBeInTheDocument();
    }
    expect(
      within(region).queryByRole("button", { name: /Go to stop/ }),
    ).toBeNull();
  });
});

describe("Spending and checks: warnings", () => {
  it("shows warnings on their stops and in the panel without blocking Save", async () => {
    serve(
      sessionBody(
        { itinerary },
        evaluationBody({
          warnings: [
            warningBody("forecastUnavailable", "No forecast for 18:00.", {
              stopId: stopForecast,
            }),
            warningBody(
              "holidayCalendarUnavailable",
              "The holiday calendar for 2028 is unavailable.",
              { stopId: stopCalendar, date: "2028-01-03" },
            ),
            warningBody(
              "holidayHoursUnverified",
              "Holiday opening hours are not verified.",
              { stopId: stopOpening, civilDate: "2027-01-01" },
            ),
          ],
        }),
      ),
    );
    renderPlanner();
    const region = await panel();
    expect(within(region).getByText("3 warnings")).toBeInTheDocument();
    for (const [message, stopId] of [
      ["No forecast for 18:00.", stopForecast],
      ["The holiday calendar for 2028 is unavailable.", stopCalendar],
      ["Holiday opening hours are not verified.", stopOpening],
    ] as const) {
      expect(within(stopCard(stopId)).getByText(message)).toBeInTheDocument();
      expect(within(region).getByText(message)).toBeInTheDocument();
    }
    // Each warning sits on a warning surface, on its stop and in the panel.
    for (const root of [stopCard(stopForecast), region]) {
      expect(
        within(root).getByText("No forecast for 18:00.").closest("li"),
      ).toHaveAttribute("data-tone", "warning");
    }
    expect(region).toHaveTextContent(formatLocalDate("2027-01-01", "en"));
    expect(
      within(region).getByRole("button", { name: "Save schedule" }),
    ).toBeEnabled();
    expect(
      within(region).queryByRole("button", { name: /Go to stop/ }),
    ).toBeNull();
  });
});

describe("Spending and checks: Check again", () => {
  const withBudgetProblem = sessionBody(
    { scope: "group" },
    evaluationBody({
      budget: { kind: "group", amountVnd: 3000000 },
      totalVnd: 3200000,
      violations: [
        violationBody("groupBudgetExceeded", "Above the group budget."),
      ],
      saveable: false,
    }),
  );
  const clean = sessionBody({ scope: "group" });

  it("reads the session once in the selected language and announces the problems", async () => {
    const reads = serve(clean, withBudgetProblem);
    const { user } = renderPlanner();
    const region = await panel();
    expect(reads).toHaveLength(1);
    expect(region).toHaveTextContent("No problems found");
    const again = within(region).getByRole("button", { name: "Check again" });
    await user.click(again);
    expect(
      await within(region).findByText("Above the group budget."),
    ).toBeVisible();
    expect(reads).toEqual([{ language: "en" }, { language: "en" }]);
    expect(again).toHaveFocus();
    expect(
      await within(screen.getByTestId("review-announcer")).findByText(
        "Checked again: 1 problems to fix.",
      ),
    ).toBeInTheDocument();
  });

  it("disables Check again and Save while a draft write runs", async () => {
    serve(
      sessionBody({
        itinerary: { "2026-12-12": [stop(stopOpening, "p002", 660)] },
      }),
    );
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, async () => {
        await delay(300);
        return HttpResponse.json(plannerSession({ draftRevision: 2 }));
      }),
    );
    const { user } = renderPlanner();
    const region = await panel();
    await user.click(
      screen.getByRole("button", {
        name: /Remove Museum of Vietnamese History/,
      }),
    );
    const again = within(region).getByRole("button", { name: "Check again" });
    const save = within(region).getByRole("button", { name: "Save schedule" });
    expect(again).toBeDisabled();
    expect(save).toBeDisabled();
    expect(
      document.getElementById(save.getAttribute("aria-describedby") ?? "none"),
    ).toHaveTextContent("Wait for the draft to finish saving");
    await waitFor(() => expect(again).toBeEnabled());
    expect(save).toBeEnabled();
  });

  it("disables both while the stale alert is shown", async () => {
    serve(
      sessionBody({
        itinerary: { "2026-12-12": [stop(stopOpening, "p002", 660)] },
      }),
    );
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        problem("planning-revision-stale", 409, {
          currentInputRevision: 1,
          currentDraft: { draftRevision: 3, itinerary: [] },
        }),
      ),
    );
    const { user } = renderPlanner();
    const region = await panel();
    await user.click(
      screen.getByRole("button", {
        name: /Remove Museum of Vietnamese History/,
      }),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This plan changed elsewhere",
    );
    expect(
      within(region).getByRole("button", { name: "Check again" }),
    ).toBeDisabled();
    const save = within(region).getByRole("button", { name: "Save schedule" });
    expect(save).toBeDisabled();
    expect(
      document.getElementById(save.getAttribute("aria-describedby") ?? "none"),
    ).toHaveTextContent("Load the latest version");
  });

  it("shows the checks-unavailable state and disables Save with its hint", async () => {
    serve(clean, {
      ...plannerSession({ scope: "group" }),
      evaluationStatus: "unavailable",
      evaluation: null,
    });
    const { user } = renderPlanner();
    const region = await panel();
    await user.click(
      within(region).getByRole("button", { name: "Check again" }),
    );
    expect(
      await within(region).findByText(/Checks are temporarily unavailable/),
    ).toBeInTheDocument();
    const save = within(region).getByRole("button", { name: "Save schedule" });
    expect(save).toBeDisabled();
    expect(
      document.getElementById(save.getAttribute("aria-describedby") ?? "none"),
    ).toHaveTextContent("can't be saved until it can be checked");
  });

  it("shows an error notice with focus on Try again after a 500", async () => {
    serve(clean, problem("internal-error", 500), clean);
    const { user } = renderPlanner();
    const region = await panel();
    await user.click(
      within(region).getByRole("button", { name: "Check again" }),
    );
    const notice = await within(region).findByRole("alert");
    expect(notice).toHaveTextContent("The checks couldn't be run again.");
    const retry = within(notice).getByRole("button", { name: "Try again" });
    await waitFor(() => expect(retry).toHaveFocus());
    await user.click(retry);
    await waitFor(() => expect(within(region).queryByRole("alert")).toBeNull());
    expect(
      within(region).getByRole("button", { name: "Check again" }),
    ).toHaveFocus();
  });

  it("shows the plan-not-found page when the session is gone", async () => {
    serve(clean, problem("planning-session-not-found", 404));
    const { user } = renderPlanner();
    const region = await panel();
    await user.click(
      within(region).getByRole("button", { name: "Check again" }),
    );
    expect(
      await screen.findByRole("heading", { name: "Plan not found" }),
    ).toBeInTheDocument();
  });

  it("returns to sign-in when the session has expired", async () => {
    serve(clean, problem("invalid-access-token", 401));
    server.use(
      http.post(`${api}/accounts/session/renewal`, () =>
        problem("renewal-rejected", 401),
      ),
    );
    const { user, signOutLocal } = renderPlanner();
    const region = await panel();
    await user.click(
      within(region).getByRole("button", { name: "Check again" }),
    );
    expect(await screen.findByText("Sign in page")).toBeInTheDocument();
    expect(signOutLocal).toHaveBeenCalledWith("sessionExpired");
  });
});

describe("Spending and checks: closed session", () => {
  it("renders no panel and leaves the read-only notice to explain", async () => {
    serve(plannerSession({ state: "saved" }));
    renderPlanner();
    expect(await screen.findByText("This draft is closed")).toBeInTheDocument();
    expect(
      screen.queryByRole("region", { name: "Spending and checks" }),
    ).toBeNull();
  });
});

describe("Spending summary bar", () => {
  const bar = async () =>
    screen.findByRole("region", { name: "Spending summary" });

  it("reads the total against the budget with the problem count", async () => {
    serve(
      sessionBody(
        { itinerary },
        evaluationBody({
          violations: [
            violationBody("scheduleEmpty", "Add at least one stop."),
            violationBody("somethingNew", "A rule added later."),
          ],
          saveable: false,
        }),
      ),
    );
    renderPlanner();
    const region = await bar();
    expect(region).toHaveTextContent(
      `${formatVnd(90000, "en")} of ${formatVnd(1000000, "en")}`,
    );
    expect(region).toHaveTextContent("2 problems");
  });

  it("says there are no problems when there are none", async () => {
    serve(sessionBody({ itinerary }));
    renderPlanner();
    const region = await bar();
    expect(region).toHaveTextContent("No problems");
    expect(region).not.toHaveTextContent("problems found");
  });

  it("shows the unavailable text when the checks are unavailable", async () => {
    serve({
      ...plannerSession({ itinerary }),
      evaluationStatus: "unavailable",
      evaluation: null,
    });
    renderPlanner();
    const region = await bar();
    expect(region).toHaveTextContent("Checks unavailable");
    expect(region).not.toHaveTextContent(formatVnd(1000000, "en"));
  });

  it("moves focus to the panel heading with View spending", async () => {
    serve(sessionBody({ itinerary }));
    const { user } = renderPlanner();
    const region = await bar();
    await user.click(
      within(region).getByRole("button", { name: "View spending" }),
    );
    expect(
      screen.getByRole("heading", { name: "Spending and checks" }),
    ).toHaveFocus();
  });

  it("is not shown for a closed session", async () => {
    serve(plannerSession({ state: "saved" }));
    renderPlanner();
    await screen.findByText("This draft is closed");
    expect(
      screen.queryByRole("region", { name: "Spending summary" }),
    ).toBeNull();
  });
});
