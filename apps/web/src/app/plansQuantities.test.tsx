import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  an,
  api,
  linh,
  minh,
  placeSummary,
  plannedPlace,
  plannerSession,
  plannerSessionId,
  problem,
  serveSession,
  stopUuid,
  type PlannerSessionFixture,
  type StopFixture,
} from "../../tests/support/plans";
import { server } from "../../tests/support/server";

const dec12 = "2026-12-12";
const parkingStop = stopUuid(1);
const museumStop = stopUuid(2);
const parking = "Gửi xe máy";
const admission = "Vé tham quan (người lớn)";

/** Quantities by stop, participant and option; anything absent is one. */
type Quantities = Record<string, Record<string, Record<string, number>>>;

interface SentSelection {
  participantId: string;
  optionIds?: string[];
  options?: { optionId: string; quantity: number }[];
}
interface SentDraft {
  draftRevision: number;
  itinerary: {
    date: string;
    stops: (Omit<StopFixture, "stopId" | "selections"> & {
      stopId?: string;
      selections: SentSelection[];
    })[];
  }[];
}

/** A parking stop and a museum stop on a group trip. */
function trip(
  selections: Record<string, string[]> = { [linh]: ["p015-m2"] },
): PlannerSessionFixture {
  return {
    mode: "agent",
    scope: "group",
    itinerary: {
      [dec12]: [
        {
          stopId: parkingStop,
          placeId: "p015",
          startMinute: 540,
          endMinute: 600,
          selections,
        },
        {
          stopId: museumStop,
          placeId: "p002",
          startMinute: 660,
          endMinute: 750,
          selections: { [linh]: ["p002-m1"] },
        },
      ],
    },
  };
}

function body(fixture: PlannerSessionFixture, quantities: Quantities) {
  const session = plannerSession(fixture);
  for (const day of session.draft.itinerary) {
    for (const stop of day.stops) {
      for (const selection of stop.selections) {
        for (const option of selection.options) {
          Object.assign(option, {
            quantity:
              quantities[stop.stopId]?.[selection.participantId]?.[
                option.optionId
              ] ?? 1,
          });
        }
      }
    }
  }
  return session;
}

/** Serves an Agent session whose draft writes keep their quantities. */
function serveAgent(
  fixture: PlannerSessionFixture,
  quantities: Quantities = { [parkingStop]: { [linh]: { "p015-m2": 3 } } },
) {
  const agent = {
    fixture,
    quantities,
    bodies: [] as SentDraft[],
    /** Answers the next write instead of storing it. */
    next: undefined as (() => Response) | undefined,
  };
  let issued = 10;
  server.use(
    http.get(`${api}/planning-sessions/:id`, () =>
      HttpResponse.json(body(agent.fixture, agent.quantities)),
    ),
    http.put(`${api}/planning-sessions/:id/draft`, async ({ request }) => {
      const sent = (await request.json()) as SentDraft;
      agent.bodies.push(sent);
      const answer = agent.next;
      agent.next = undefined;
      if (answer) return answer();
      const before = new Map(
        Object.values(agent.fixture.itinerary ?? {})
          .flat()
          .map((stop) => [stop.stopId, stop.placeId]),
      );
      const itinerary: Record<string, StopFixture[]> = {};
      const stored: Quantities = {};
      for (const day of sent.itinerary) {
        itinerary[day.date] = day.stops.map((stop) => {
          const kept =
            stop.stopId !== undefined &&
            before.get(stop.stopId) === stop.placeId;
          const stopId = kept ? stop.stopId! : stopUuid(++issued);
          const selections = kept ? stop.selections : [];
          stored[stopId] = Object.fromEntries(
            selections.map((item) => [
              item.participantId,
              Object.fromEntries(
                (item.options ?? []).map((o) => [o.optionId, o.quantity]),
              ),
            ]),
          );
          return {
            stopId,
            placeId: stop.placeId,
            startMinute: stop.startMinute,
            endMinute: stop.endMinute,
            selections: Object.fromEntries(
              selections.map((item) => [
                item.participantId,
                item.options?.map((o) => o.optionId) ?? item.optionIds ?? [],
              ]),
            ),
          };
        });
      }
      agent.quantities = stored;
      agent.fixture = {
        ...agent.fixture,
        itinerary,
        draftRevision: sent.draftRevision + 1,
      };
      return HttpResponse.json(body(agent.fixture, agent.quantities));
    }),
  );
  return agent;
}

function renderPlanner(locale?: "en") {
  localStorage.clear();
  if (locale) localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[`/plans/${plannerSessionId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

function card(stopId: string) {
  const found = document.querySelector<HTMLElement>(
    `li[data-stop-id="${stopId}"]`,
  );
  if (!found) throw new Error(`No card for stop ${stopId}`);
  return found;
}

async function openOptions(
  user: ReturnType<typeof userEvent.setup>,
  stopId: string,
  option: string,
  summary = /^(Lựa chọn|Options) \(\d+\)$/,
) {
  await waitFor(() => card(stopId));
  await user.click(
    within(card(stopId)).getByText(summary, { selector: "summary" }),
  );
  await within(card(stopId)).findByRole("group", {
    name: new RegExp(`: ${option.replace(/[()]/g, "\\$&")}$`),
  });
}

const quantity = (person: string, option = parking) =>
  screen.getByRole("spinbutton", {
    name: `Số lượng cho ${person}: ${option}`,
  });
const noQuantity = () =>
  expect(
    screen.queryByRole("spinbutton", { name: /^Số lượng cho / }),
  ).not.toBeInTheDocument();
const sentSelections = (sent: SentDraft, stop: number) =>
  sent.itinerary[0]!.stops[stop]!.selections;
const units = (participantId: string, optionId: string, count: number) => ({
  participantId,
  options: [{ optionId, quantity: count }],
});

/** Enters a value and commits it with Enter. */
async function enter(
  user: ReturnType<typeof userEvent.setup>,
  input: HTMLElement,
  value: string,
) {
  await user.clear(input);
  await user.type(input, `${value}{Enter}`);
}

/** Every planning request that is not a read. */
let writes: string[] = [];

beforeEach(() => {
  writes = [];
  serveSession("member");
  server.use(
    http.get(`${api}/places/:id`, ({ params }) =>
      HttpResponse.json(plannedPlace(String(params.id), 90)),
    ),
    http.get(`${api}/places`, () =>
      HttpResponse.json({
        release: { version: "hcm-r1" },
        items: [placeSummary("p001")],
        nextCursor: null,
      }),
    ),
  );
  server.events.on("request:start", ({ request }) => {
    const path = new URL(request.url).pathname;
    if (path.startsWith("/planning-sessions") && request.method !== "GET") {
      writes.push(`${request.method} ${path}`);
    }
  });
});

afterEach(() => {
  server.events.removeAllListeners();
});

describe("Agent draft quantities: writes", () => {
  it("keeps the quantities of untouched stops and writes options", async () => {
    const agent = serveAgent(trip());
    const user = userEvent.setup();
    renderPlanner();
    await waitFor(() => card(museumStop));
    const start =
      card(museumStop).querySelector<HTMLInputElement>('input[type="time"]')!;
    fireEvent.change(start, { target: { value: "11:30" } });
    start.focus();
    await user.tab();
    await waitFor(() => expect(agent.bodies).toHaveLength(1));
    expect(sentSelections(agent.bodies[0]!, 0)).toEqual([
      units(linh, "p015-m2", 3),
    ]);
    expect(sentSelections(agent.bodies[0]!, 1)).toEqual([
      units(linh, "p002-m1", 1),
    ]);
  });

  it("saves a replaced place and each traveler's items as draft edits only", async () => {
    const agent = serveAgent(trip());
    const user = userEvent.setup();
    renderPlanner();
    await waitFor(() => card(museumStop));
    await user.click(
      within(card(museumStop)).getByRole("button", { name: "Đổi địa điểm" }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: "Đổi địa điểm cho điểm dừng 2",
    });
    await user.click(
      await within(dialog).findByRole("button", {
        name: /Bảo tàng Chứng tích/,
      }),
    );
    const replaced = stopUuid(11);
    await openOptions(user, replaced, "Nước suối (fixture)");
    await user.click(
      within(card(replaced)).getByRole("checkbox", { name: "Tất cả" }),
    );
    await waitFor(() => expect(agent.bodies).toHaveLength(2));
    expect(sentSelections(agent.bodies[1]!, 1)).toEqual([
      units(linh, "p001-d1", 1),
      units(minh, "p001-d1", 1),
      units(an, "p001-d1", 1),
    ]);
    expect(sentSelections(agent.bodies[1]!, 0)).toEqual([
      units(linh, "p015-m2", 3),
    ]);
    const draft = `PUT /planning-sessions/${plannerSessionId}/draft`;
    expect(writes).toEqual([draft, draft]);
  });
});

describe("Agent draft quantities: controls", () => {
  it("offers a control only for a selected add-on in an Agent draft", async () => {
    serveAgent(trip());
    const user = userEvent.setup();
    const first = renderPlanner();
    await openOptions(user, parkingStop, parking);
    await openOptions(user, museumStop, admission);
    expect(quantity("Linh")).toHaveValue(3);
    expect(quantity("Linh")).toHaveAttribute("min", "1");
    // Not Minh or An, who did not select it, and no visit-covering option.
    expect(
      screen.getAllByRole("spinbutton", { name: /^Số lượng cho / }),
    ).toEqual([quantity("Linh")]);
    first.unmount();

    serveAgent({ ...trip(), mode: "manual" });
    renderPlanner();
    await openOptions(user, parkingStop, parking);
    noQuantity();
  });

  it("stores a new quantity, adds a control for a new traveler and removes one", async () => {
    const agent = serveAgent(trip());
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, parkingStop, parking);

    await enter(user, quantity("Linh"), "2");
    await waitFor(() => expect(agent.bodies).toHaveLength(1));
    expect(sentSelections(agent.bodies[0]!, 0)).toEqual([
      units(linh, "p015-m2", 2),
    ]);
    await waitFor(() => expect(quantity("Linh")).toHaveFocus());
    expect(quantity("Linh")).toHaveValue(2);

    const box = (name: string) =>
      within(card(parkingStop)).getByRole("checkbox", { name });
    await user.click(box("Minh"));
    await waitFor(() => expect(quantity("Minh")).toHaveValue(1));
    await waitFor(() => expect(box("Linh")).toBeEnabled());
    await user.click(box("Linh"));
    await waitFor(() => expect(agent.bodies).toHaveLength(3));
    expect(sentSelections(agent.bodies[2]!, 0)).toEqual([
      units(minh, "p015-m2", 1),
    ]);
    await waitFor(() =>
      expect(
        screen.queryByRole("spinbutton", { name: /cho Linh/ }),
      ).not.toBeInTheDocument(),
    );
  });

  it("sends nothing for an unchanged or invalid quantity", async () => {
    const agent = serveAgent(trip());
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, parkingStop, parking);
    for (const value of ["3", "0", "1.5", "-2"]) {
      await enter(user, quantity("Linh"), value);
      expect(quantity("Linh")).toHaveValue(3);
    }
    await user.clear(quantity("Linh"));
    await user.tab();
    expect(quantity("Linh")).toHaveValue(3);
    expect(agent.bodies).toEqual([]);
  });

  it("commits once when the creator leaves the field", async () => {
    const agent = serveAgent(trip());
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, parkingStop, parking);
    await user.clear(quantity("Linh"));
    await user.type(quantity("Linh"), "5");
    await user.tab();
    await waitFor(() => expect(agent.bodies).toHaveLength(1));
    expect(sentSelections(agent.bodies[0]!, 0)).toEqual([
      units(linh, "p015-m2", 5),
    ]);
  });

  it("returns to the stored quantity after a rejected write", async () => {
    const agent = serveAgent(trip());
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, parkingStop, parking);
    agent.next = () => problem("invalid-input", 422, { errors: [] });
    await enter(user, quantity("Linh"), "7");
    await waitFor(() => expect(agent.bodies).toHaveLength(1));
    await waitFor(() => expect(quantity("Linh")).toHaveValue(3));
    expect(screen.queryByText(/^Chưa lưu\./)).not.toBeInTheDocument();
  });
});

describe("Agent draft quantities: changes elsewhere", () => {
  it("keeps a pending quantity through a revision conflict for review", async () => {
    const agent = serveAgent(trip());
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, parkingStop, parking);
    agent.next = () => {
      agent.fixture = { ...agent.fixture, draftRevision: 2 };
      agent.quantities = { [parkingStop]: { [linh]: { "p015-m2": 5 } } };
      return problem("planning-revision-stale", 409, {
        currentInputRevision: 1,
        currentDraft: { draftRevision: 2, itinerary: [] },
      });
    };
    await enter(user, quantity("Linh"), "4");
    const alert = await screen.findByRole("alert");
    await user.click(
      within(alert).getByRole("button", { name: "Tải bản mới nhất" }),
    );

    expect(
      await screen.findByText("Chưa lưu. Bản nháp đang ghi 5."),
    ).toBeVisible();
    expect(quantity("Linh")).toHaveValue(4);
    // Passing through the field does not send the change again.
    quantity("Linh").focus();
    await user.tab();
    expect(agent.bodies).toHaveLength(1);

    await user.click(
      screen.getByRole("button", {
        name: `Lưu số lượng cho Linh: ${parking}`,
      }),
    );
    await waitFor(() => expect(agent.bodies).toHaveLength(2));
    expect(agent.bodies[1]!.draftRevision).toBe(2);
    expect(sentSelections(agent.bodies[1]!, 0)).toEqual([
      units(linh, "p015-m2", 4),
    ]);
    await waitFor(() =>
      expect(screen.queryByText(/^Chưa lưu\./)).not.toBeInTheDocument(),
    );
    expect(quantity("Linh")).toHaveValue(4);
  });

  it("keeps a pending quantity when another stop's edit is rejected", async () => {
    const agent = serveAgent(trip());
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, parkingStop, parking);
    agent.next = () => problem("internal-error", 500);
    await enter(user, quantity("Linh"), "4");
    await screen.findByText("Chưa lưu. Bản nháp đang ghi 3.");

    agent.next = () => problem("invalid-input", 422, { errors: [] });
    const start =
      card(museumStop).querySelector<HTMLInputElement>('input[type="time"]')!;
    await waitFor(() => expect(start).toBeEnabled());
    fireEvent.change(start, { target: { value: "11:30" } });
    start.focus();
    await user.tab();
    await waitFor(() => expect(agent.bodies).toHaveLength(2));
    // The rejected time returns to the stored one.
    await waitFor(() => expect(start).toHaveValue("11:00"));

    expect(quantity("Linh")).toHaveValue(4);
    expect(
      screen.getByRole("button", {
        name: `Lưu số lượng cho Linh: ${parking}`,
      }),
    ).toBeVisible();
  });

  it("removes only the selections of a traveler who left", async () => {
    const agent = serveAgent(
      trip({ [linh]: ["p015-m2"], [minh]: ["p015-m2"] }),
      { [parkingStop]: { [linh]: { "p015-m2": 3 }, [minh]: { "p015-m2": 2 } } },
    );
    server.use(
      http.patch(`${api}/planning-sessions/:id`, () => {
        agent.fixture = {
          ...trip(),
          inputRevision: 2,
          participants: [linh, an],
        };
        return HttpResponse.json(body(agent.fixture, agent.quantities));
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, parkingStop, parking);
    expect(quantity("Minh")).toHaveValue(2);

    const people = screen.getByRole("group", { name: "Người tham gia" });
    await user.click(within(people).getByRole("checkbox", { name: "Minh" }));
    await user.click(
      screen.getByRole("button", { name: "Cập nhật người tham gia" }),
    );
    await waitFor(() =>
      expect(
        screen.queryByRole("spinbutton", { name: /cho Minh/ }),
      ).not.toBeInTheDocument(),
    );
    expect(quantity("Linh")).toHaveValue(3);

    await waitFor(() => expect(quantity("Linh")).toBeEnabled());
    await enter(user, quantity("Linh"), "6");
    await waitFor(() => expect(agent.bodies).toHaveLength(1));
    expect(sentSelections(agent.bodies[0]!, 0)).toEqual([
      units(linh, "p015-m2", 6),
    ]);
  });
});

describe("Agent draft quantities: languages", () => {
  it.each([
    [
      "vi",
      undefined,
      "Số lượng cho Linh",
      "Chưa lưu. Bản nháp đang ghi 1.000.",
    ],
    [
      "en",
      "en" as const,
      "Quantity for Linh",
      "Not saved. The draft has 1,000.",
    ],
  ])(
    "names the control and formats the stored number in %s",
    async (_, locale, label, note) => {
      const agent = serveAgent(trip(), {
        [parkingStop]: { [linh]: { "p015-m2": 1000 } },
      });
      const user = userEvent.setup();
      renderPlanner(locale);
      await openOptions(user, parkingStop, parking);
      const input = screen.getByRole("spinbutton", {
        name: `${label}: ${parking}`,
      });
      agent.next = () => problem("internal-error", 500);
      await enter(user, input, "2000");
      expect(await screen.findByText(note)).toBeVisible();
      expect(input).toHaveValue(2000);
    },
  );
});
