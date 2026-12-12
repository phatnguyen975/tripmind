import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { formatVnd, LocaleProvider, LOCALE_STORAGE_KEY } from "@/shared/i18n";
import {
  api,
  evaluationBody,
  evaluationDigest,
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
import {
  scheduleDetail,
  serveSchedule,
} from "../../../../tests/support/schedules";
import { server } from "../../../../tests/support/server";
import { PlannerPage } from "./PlannerPage";
import { SchedulePage } from "./SchedulePage";

/** The session body with the evaluation the test controls. */
function sessionBody(
  fixture: PlannerSessionFixture,
  evaluation: Record<string, unknown> | null = evaluationBody(),
) {
  const session = plannerSession(fixture);
  return evaluation === null ? session : { ...session, evaluation };
}

/** Serves the session reads in order; the last body serves every later read. */
function serveSessions(...bodies: unknown[]) {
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

function LocationProbe() {
  const location = useLocation();
  return (
    <>
      <span data-testid="path">{location.pathname}</span>
      <span data-testid="state">{JSON.stringify(location.state)}</span>
    </>
  );
}

interface RenderOptions {
  locale?: "vi" | "en";
  /** The Save key generator the planner uses. */
  createKey?: () => string;
  path?: string;
}

function renderPlanner({
  locale = "en",
  createKey,
  path = `/plans/${plannerSessionId}`,
}: RenderOptions = {}) {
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
  const access = {
    status: "authenticated" as const,
    account: {
      id: "member-1",
      role: "member" as const,
      displayName: "Linh",
      avatarUrl: null,
    },
    client,
    denied: false,
    denyPlans,
    signOutLocal,
    isCurrent: () => true,
  };
  render(
    <LocaleProvider>
      <QueryClientProvider client={new QueryClient()}>
        <MemoryRouter initialEntries={[path]}>
          <LocationProbe />
          <Routes>
            <Route
              path="/plans/:sessionId"
              element={
                <PlannerPage
                  {...access}
                  sessionId={plannerSessionId}
                  agentMode={false}
                  createIdempotencyKey={createKey}
                />
              }
            />
            <Route
              path="/schedules/:scheduleId"
              element={<SchedulePage {...access} />}
            />
            <Route path="/signin" element={<p>Sign in page</p>} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </LocaleProvider>,
  );
  return { signOutLocal, denyPlans, user: userEvent.setup() };
}

const stopId = stopUuid(1);
const savedId = "9d2f4b6a-1c3e-4a5b-8d7f-0e1a2b3c4d5e";
const revisedDigest = "e1.7c1e3a5b9d0f2a4c6e8b0d2f4a6c8e0b";
// Revisions of the shown evaluation, equal to the session's own.
const fixture = {
  inputRevision: 2,
  draftRevision: 5,
  itinerary: {
    "2026-12-12": [
      { stopId, placeId: "p002", startMinute: 660, endMinute: 720 },
    ],
  },
};
const reviewed = {
  sessionId: "3a5c7e9b-1d2f-4a6b-8c0e-2f4a6c8e0b13",
  inputRevision: 2,
  draftRevision: 5,
  estimateDigest: evaluationDigest,
};

/** Hands out keys K1, K2, … and counts how many were made. */
function keys() {
  const made: string[] = [];
  return {
    made,
    create: () => {
      const key = `save-key-${String(made.length + 1).padStart(4, "0")}-abcdef`;
      made.push(key);
      return key;
    },
  };
}

interface Post {
  body: unknown;
  key: string | null;
  language: string | null;
}

/** Answers each Save with the next response; the last answers the rest. */
function servePosts(...responses: (() => Response | Promise<Response>)[]) {
  const posts: Post[] = [];
  server.use(
    http.post(`${api}/schedules`, async ({ request }) => {
      posts.push({
        body: await request.json(),
        key: request.headers.get("Idempotency-Key"),
        language: request.headers.get("Accept-Language"),
      });
      return await responses[Math.min(posts.length, responses.length) - 1]!();
    }),
  );
  return posts;
}

const created = () =>
  HttpResponse.json(scheduleDetail({ scheduleId: savedId }), { status: 201 });
const replay = () =>
  HttpResponse.json(scheduleDetail({ scheduleId: savedId }), { status: 200 });

const panelOf = () =>
  screen.findByRole("region", { name: "Spending and checks" });

async function openReview(user: ReturnType<typeof renderPlanner>["user"]) {
  const region = await panelOf();
  await user.click(
    within(region).getByRole("button", { name: "Save schedule" }),
  );
  return screen.findByRole("dialog", { name: "Review and save the schedule" });
}

const confirm = (dialog: HTMLElement) =>
  within(dialog).getByRole("button", { name: "Save schedule" });

const saveButton = () =>
  within(screen.getByRole("region", { name: "Spending and checks" })).getByRole(
    "button",
    { name: "Save schedule" },
  );

describe("Save: the review dialog", () => {
  it("shows the reviewed amounts and returns focus on Escape and on Close", async () => {
    serveSessions(sessionBody(fixture));
    const { user } = renderPlanner({ createKey: keys().create });
    const dialog = await openReview(user);
    expect(dialog).toHaveTextContent(formatVnd(90000, "en"));
    expect(dialog).toHaveTextContent(
      `${formatVnd(90000, "en")} of ${formatVnd(1000000, "en")}`,
    );
    expect(dialog).toHaveTextContent("the draft can no longer be edited");
    expect(dialog).not.toHaveTextContent("shared with");
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(saveButton()).toHaveFocus();

    const again = await openReview(user);
    await user.click(within(again).getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(saveButton()).toHaveFocus();
  });

  it("states that a group schedule is shared with the group", async () => {
    serveSessions(
      sessionBody(
        { ...fixture, scope: "group", creator: minh },
        evaluationBody({
          budget: { kind: "group", amountVnd: 3000000 },
          participants: [
            personEstimate({ id: linh, estimateVnd: 90000 }),
            personEstimate({ id: minh, estimateVnd: 40000 }),
          ],
          totalVnd: 130000,
        }),
      ),
    );
    const { user } = renderPlanner({ createKey: keys().create });
    const dialog = await openReview(user);
    expect(dialog).toHaveTextContent(
      "The schedule is shared with every member of Saigon Weekend.",
    );
    expect(dialog).toHaveTextContent("Minh");
  });

  it("lists the warnings and the Save proceeds to the schedule", async () => {
    serveSessions(
      sessionBody(
        fixture,
        evaluationBody({
          warnings: [
            warningBody("forecastUnavailable", "No forecast for 18:00.", {
              stopId,
            }),
            warningBody(
              "holidayCalendarUnavailable",
              "The holiday calendar for 2028 is unavailable.",
              { date: "2028-01-03" },
            ),
          ],
        }),
      ),
    );
    const posts = servePosts(created);
    serveSchedule(scheduleDetail({ scheduleId: savedId }));
    const { user } = renderPlanner({ createKey: keys().create });
    const dialog = await openReview(user);
    expect(dialog).toHaveTextContent("No forecast for 18:00.");
    expect(dialog).toHaveTextContent(
      "The holiday calendar for 2028 is unavailable.",
    );
    await user.click(confirm(dialog));
    await waitFor(() =>
      expect(screen.getByTestId("path")).toHaveTextContent(
        `/schedules/${savedId}`,
      ),
    );
    expect(posts).toHaveLength(1);
  });
});

describe("Save: confirming", () => {
  it("sends one POST with key K and the shown revisions, then announces the saved schedule", async () => {
    serveSessions(sessionBody(fixture));
    const posts = servePosts(created);
    serveSchedule(scheduleDetail({ scheduleId: savedId }));
    const generated = keys();
    const { user } = renderPlanner({ createKey: generated.create });
    const dialog = await openReview(user);
    await user.click(confirm(dialog));
    await waitFor(() =>
      expect(screen.getByTestId("path")).toHaveTextContent(
        `/schedules/${savedId}`,
      ),
    );
    expect(posts).toEqual([
      { body: reviewed, key: generated.made[0], language: "en" },
    ]);
    expect(generated.made).toHaveLength(1);
    const status = await screen.findByRole("status");
    await waitFor(() => expect(status).toHaveTextContent("Schedule saved."));
    // The notice is one-time: the router state no longer carries it.
    await waitFor(() =>
      expect(screen.getByTestId("state")).toHaveTextContent("null"),
    );
    expect(status).toHaveTextContent("Schedule saved.");
  });

  it("names the group in the notice of a group schedule", async () => {
    serveSessions(
      sessionBody(
        { ...fixture, scope: "group" },
        evaluationBody({
          budget: { kind: "group", amountVnd: 3000000 },
        }),
      ),
    );
    servePosts(created);
    serveSchedule(scheduleDetail({ scheduleId: savedId }));
    const { user } = renderPlanner({ createKey: keys().create });
    await user.click(confirm(await openReview(user)));
    expect(
      await screen.findByText("Schedule saved and shared with Saigon Weekend."),
    ).toBeInTheDocument();
  });

  it("opens the schedule the same way for a 200 replay", async () => {
    serveSessions(sessionBody(fixture));
    servePosts(replay);
    serveSchedule(scheduleDetail({ scheduleId: savedId }));
    const { user } = renderPlanner({ createKey: keys().create });
    await user.click(confirm(await openReview(user)));
    await waitFor(() =>
      expect(screen.getByTestId("path")).toHaveTextContent(
        `/schedules/${savedId}`,
      ),
    );
    await waitFor(() =>
      expect(screen.getByRole("status")).toHaveTextContent("Schedule saved."),
    );
  });

  it("shows no notice on a direct visit to the schedule", async () => {
    serveSchedule(scheduleDetail({ scheduleId: savedId }));
    renderPlanner({ path: `/schedules/${savedId}` });
    await screen.findByRole("heading", { level: 1 });
    await screen.findByText(/Saved schedules are read-only/);
    // No status region is mounted, so nothing can be announced later either.
    expect(screen.queryByRole("status")).toBeNull();
    expect(screen.queryByText(/Schedule saved/)).toBeNull();
  });

  it("uses a new key when the dialog is reopened", async () => {
    serveSessions(sessionBody(fixture));
    const posts = servePosts(created);
    serveSchedule(scheduleDetail({ scheduleId: savedId }));
    const generated = keys();
    const { user } = renderPlanner({ createKey: generated.create });
    await openReview(user);
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    await user.click(confirm(await openReview(user)));
    await waitFor(() => expect(posts).toHaveLength(1));
    expect(generated.made).toHaveLength(2);
    expect(posts[0]?.key).toBe(generated.made[1]);
    expect(posts[0]?.key).not.toBe(generated.made[0]);
  });
});

describe("Save: a changed estimate", () => {
  const revised = () =>
    problem("estimate-changed", 409, {
      evaluation: evaluationBody({
        participants: [personEstimate({ id: linh, estimateVnd: 95000 })],
        totalVnd: 95000,
        estimateDigest: revisedDigest,
      }),
    });

  it("confirms the revised amounts, then saves with the revised digest and the same key", async () => {
    serveSessions(sessionBody(fixture));
    const posts = servePosts(revised, created);
    serveSchedule(scheduleDetail({ scheduleId: savedId }));
    const generated = keys();
    const { user } = renderPlanner({ createKey: generated.create });
    const first = await openReview(user);
    expect(first).toHaveTextContent(formatVnd(90000, "en"));
    await user.click(confirm(first));
    const changed = await screen.findByRole("dialog", {
      name: "The estimated spending changed",
    });
    expect(changed).toHaveTextContent(formatVnd(95000, "en"));
    await user.click(
      within(changed).getByRole("button", {
        name: "Save with the new estimate",
      }),
    );
    await waitFor(() =>
      expect(screen.getByTestId("path")).toHaveTextContent(
        `/schedules/${savedId}`,
      ),
    );
    expect(posts.map((post) => post.key)).toEqual([
      generated.made[0],
      generated.made[0],
    ]);
    expect(posts[1]?.body).toEqual({
      ...reviewed,
      estimateDigest: revisedDigest,
    });
    expect(generated.made).toHaveLength(1);
  });

  it("returns focus to Save and shows the revised amounts when cancelled", async () => {
    serveSessions(sessionBody(fixture));
    servePosts(revised);
    const { user } = renderPlanner({ createKey: keys().create });
    await user.click(confirm(await openReview(user)));
    const changed = await screen.findByRole("dialog", {
      name: "The estimated spending changed",
    });
    await user.click(within(changed).getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(saveButton()).toHaveFocus();
    const region = await panelOf();
    expect(region).toHaveTextContent(formatVnd(95000, "en"));
    expect(region).not.toHaveTextContent(formatVnd(90000, "en"));
  });
});

describe("Save: failures that keep the dialog", () => {
  it("resends the same body with key K after a 500", async () => {
    serveSessions(sessionBody(fixture));
    const posts = servePosts(() => problem("internal-error", 500), created);
    serveSchedule(scheduleDetail({ scheduleId: savedId }));
    const generated = keys();
    const { user } = renderPlanner({ createKey: generated.create });
    const dialog = await openReview(user);
    await user.click(confirm(dialog));
    const alert = await within(dialog).findByRole("alert");
    expect(alert).toHaveTextContent("The schedule couldn't be saved.");
    const retry = within(dialog).getByRole("button", { name: "Try again" });
    await waitFor(() => expect(retry).toHaveFocus());
    await user.click(retry);
    await waitFor(() => expect(posts).toHaveLength(2));
    expect(posts[1]).toEqual(posts[0]);
    expect(posts[0]?.key).toBe(generated.made[0]);
  });

  it("shows an unavailable notice for a 503, keeps the draft and retries with key K", async () => {
    serveSessions(sessionBody(fixture));
    const puts: unknown[] = [];
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, async ({ request }) => {
        puts.push(await request.json());
        return HttpResponse.json({});
      }),
    );
    const posts = servePosts(() => problem("places-unavailable", 503), created);
    serveSchedule(scheduleDetail({ scheduleId: savedId }));
    const { user } = renderPlanner({ createKey: keys().create });
    const dialog = await openReview(user);
    await user.click(confirm(dialog));
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "Place data is temporarily unavailable",
    );
    expect(puts).toEqual([]);
    await user.click(within(dialog).getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(posts).toHaveLength(2));
    expect(posts[1]?.key).toBe(posts[0]?.key);
  });

  it("treats a network failure like a 500", async () => {
    serveSessions(sessionBody(fixture));
    const posts = servePosts(() => HttpResponse.error(), created);
    serveSchedule(scheduleDetail({ scheduleId: savedId }));
    const { user } = renderPlanner({ createKey: keys().create });
    const dialog = await openReview(user);
    await user.click(confirm(dialog));
    await within(dialog).findByRole("alert");
    await user.click(within(dialog).getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(posts).toHaveLength(2));
    expect(posts[1]?.key).toBe(posts[0]?.key);
  });

  it("shows an error for a reused key, and the next attempt uses a new key", async () => {
    serveSessions(sessionBody(fixture));
    const posts = servePosts(
      () => problem("idempotency-key-reused", 409),
      created,
    );
    serveSchedule(scheduleDetail({ scheduleId: savedId }));
    const generated = keys();
    const { user } = renderPlanner({ createKey: generated.create });
    const dialog = await openReview(user);
    await user.click(confirm(dialog));
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "already used for a different plan",
    );
    await user.click(confirm(dialog));
    await waitFor(() => expect(posts).toHaveLength(2));
    expect(posts[0]?.key).toBe(generated.made[0]);
    expect(posts[1]?.key).not.toBe(posts[0]?.key);
  });

  it("disables the dialog's buttons while the Save runs", async () => {
    serveSessions(sessionBody(fixture));
    servePosts(async () => {
      await delay(200);
      return created();
    });
    serveSchedule(scheduleDetail({ scheduleId: savedId }));
    const { user } = renderPlanner({ createKey: keys().create });
    const dialog = await openReview(user);
    await user.click(confirm(dialog));
    expect(
      within(dialog).getByRole("button", { name: "Saving…" }),
    ).toBeDisabled();
    expect(
      within(dialog).getByRole("button", { name: "Close" }),
    ).toBeDisabled();
    await user.keyboard("{Escape}");
    expect(screen.getByRole("dialog")).toBeInTheDocument();
  });
});

describe("Save: rejections that end the dialog", () => {
  it("lists every violation of an invalid schedule, with focus and announcement", async () => {
    serveSessions(sessionBody(fixture));
    const violations = [
      violationBody("travelGap", "Leave at least 8 minutes to ride.", {
        stopId,
        date: "2026-12-12",
      }),
      violationBody("visitChargeUnresolved", "The charge is unknown.", {
        stopId,
        participantId: linh,
      }),
    ];
    servePosts(() =>
      problem("schedule-invalid", 422, {
        violations,
        evaluation: evaluationBody({ violations, saveable: false }),
      }),
    );
    const { user } = renderPlanner({ createKey: keys().create });
    await user.click(confirm(await openReview(user)));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const region = await panelOf();
    expect(region).toHaveTextContent("Leave at least 8 minutes to ride.");
    expect(region).toHaveTextContent("The charge is unknown.");
    expect(
      within(region).getByRole("heading", { name: "Spending and checks" }),
    ).toHaveFocus();
    expect(saveButton()).toBeDisabled();
    expect(
      await within(screen.getByTestId("save-announcer")).findByText(
        "Not saved: the schedule has 2 problems.",
      ),
    ).toBeInTheDocument();
    expect(screen.getByTestId("path")).toHaveTextContent(/^\/plans\//);
  });

  it.each([
    ["participantIneligible", "Minh is no longer an eligible member."],
    ["scheduleEmpty", "Add at least one stop."],
  ])("lists a %s violation", async (code, message) => {
    serveSessions(sessionBody(fixture));
    const violations = [violationBody(code, message)];
    servePosts(() =>
      problem("schedule-invalid", 422, {
        violations,
        evaluation: evaluationBody({ violations, saveable: false }),
      }),
    );
    const { user } = renderPlanner({ createKey: keys().create });
    await user.click(confirm(await openReview(user)));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await panelOf()).toHaveTextContent(message);
  });

  it("shows the stale alert with focus on Load the latest version", async () => {
    serveSessions(sessionBody(fixture));
    servePosts(() =>
      problem("planning-revision-stale", 409, {
        currentInputRevision: 3,
        currentDraft: { draftRevision: 6, itinerary: [] },
      }),
    );
    const { user } = renderPlanner({ createKey: keys().create });
    await user.click(confirm(await openReview(user)));
    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("This plan changed elsewhere");
    await waitFor(() =>
      expect(
        within(alert).getByRole("button", { name: "Load the latest version" }),
      ).toHaveFocus(),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(saveButton()).toBeDisabled();
    expect(screen.getByTestId("path")).toHaveTextContent(/^\/plans\//);
  });

  it("switches to the read-only view with View schedule when the session was saved", async () => {
    serveSessions(sessionBody(fixture));
    servePosts(() =>
      problem("planning-session-closed", 409, {
        state: "saved",
        scheduleId: savedId,
      }),
    );
    const { user } = renderPlanner({ createKey: keys().create });
    await user.click(confirm(await openReview(user)));
    expect(await screen.findByText("This draft is closed")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "View schedule" })).toHaveAttribute(
      "href",
      `/schedules/${savedId}`,
    );
    expect(
      screen.queryByRole("region", { name: "Spending and checks" }),
    ).toBeNull();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("shows the not-found page for a missing session", async () => {
    serveSessions(sessionBody(fixture));
    servePosts(() => problem("planning-session-not-found", 404));
    const { user } = renderPlanner({ createKey: keys().create });
    await user.click(confirm(await openReview(user)));
    expect(
      await screen.findByRole("heading", { name: "Plan not found" }),
    ).toBeInTheDocument();
    expect(screen.getByTestId("path")).toHaveTextContent(/^\/plans\//);
  });

  it("hides planning for an account that is denied", async () => {
    serveSessions(sessionBody(fixture));
    servePosts(() => problem("access-denied", 403));
    const { user, denyPlans } = renderPlanner({ createKey: keys().create });
    await user.click(confirm(await openReview(user)));
    await waitFor(() => expect(denyPlans).toHaveBeenCalledWith("member-1"));
  });

  it("returns to sign-in when the session has expired", async () => {
    serveSessions(sessionBody(fixture));
    servePosts(() => problem("invalid-access-token", 401));
    server.use(
      http.post(`${api}/accounts/session/renewal`, () =>
        problem("renewal-rejected", 401),
      ),
    );
    const { user, signOutLocal } = renderPlanner({ createKey: keys().create });
    await user.click(confirm(await openReview(user)));
    expect(await screen.findByText("Sign in page")).toBeInTheDocument();
    expect(signOutLocal).toHaveBeenCalledWith("sessionExpired");
  });
});

describe("Save: opening the dialog", () => {
  it("is not offered while problems remain", async () => {
    serveSessions(
      sessionBody(
        fixture,
        evaluationBody({
          violations: [violationBody("scheduleEmpty", "Add a stop.")],
          saveable: false,
        }),
      ),
    );
    renderPlanner({ createKey: keys().create });
    await panelOf();
    expect(saveButton()).toBeDisabled();
    expect(plannerSession(fixture).state).toBe("open");
  });
});
