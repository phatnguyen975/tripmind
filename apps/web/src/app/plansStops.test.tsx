import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  linh,
  plannedPlace,
  plannerSession,
  plannerSessionId,
  placeSummary,
  problem,
  serveSession,
  stopUuid,
  type PlannerSessionFixture,
  type StopFixture,
} from "../../tests/support/plans";
import { server } from "../../tests/support/server";

const s1 = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";
const s2 = "8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46";
const dec12 = "2026-12-12";

function renderPlanner() {
  localStorage.clear();
  return render(
    <MemoryRouter initialEntries={[`/plans/${plannerSessionId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

interface DraftBody {
  draftRevision: number;
  itinerary: {
    date: string;
    stops: {
      stopId?: string;
      placeId: string;
      startMinute: number;
      endMinute: number;
      selections: { participantId: string; optionIds: string[] }[];
    }[];
  }[];
}

/**
 * Serves the session and stores each draft as the server would: a new stop,
 * or a stop whose place changed, gets a new identity and no selections.
 */
function serveDrafts(initial: PlannerSessionFixture) {
  let state = initial;
  let issued = 0;
  const bodies: DraftBody[] = [];
  server.use(
    http.get(`${api}/planning-sessions/:id`, () =>
      HttpResponse.json(plannerSession(state)),
    ),
    http.put(`${api}/planning-sessions/:id/draft`, async ({ request }) => {
      const body = (await request.json()) as DraftBody;
      bodies.push(body);
      const before = new Map(
        Object.values(state.itinerary ?? {})
          .flat()
          .map((stop) => [stop.stopId, stop.placeId]),
      );
      const itinerary: Record<string, StopFixture[]> = {};
      for (const day of body.itinerary) {
        itinerary[day.date] = day.stops.map((stop) => {
          const kept =
            stop.stopId !== undefined &&
            before.get(stop.stopId) === stop.placeId;
          return {
            stopId: kept ? stop.stopId! : stopUuid(++issued),
            placeId: stop.placeId,
            startMinute: stop.startMinute,
            endMinute: stop.endMinute,
            selections: kept
              ? Object.fromEntries(
                  stop.selections.map((item) => [
                    item.participantId,
                    item.optionIds,
                  ]),
                )
              : {},
          };
        });
      }
      state = { ...state, draftRevision: body.draftRevision + 1, itinerary };
      return HttpResponse.json(plannerSession(state));
    }),
  );
  return bodies;
}

/** Place search over a few hcm-r1 places, matching by token as FEAT-002. */
function servePlaceSearch() {
  const places = ["p001", "p002", "p015", "p023", "p079", "p080"];
  const fold = (text: string) =>
    text
      .normalize("NFD")
      .replace(/\p{Diacritic}/gu, "")
      .replace(/đ/gi, "d")
      .toLowerCase();
  server.use(
    http.get(`${api}/places`, ({ request }) => {
      const q = fold(new URL(request.url).searchParams.get("q") ?? "");
      const items = places
        .map(placeSummary)
        .filter((place) =>
          fold(`${place.nameVi} ${place.nameEn} ${place.district}`).includes(q),
        );
      return HttpResponse.json({
        release: { version: "hcm-r1" },
        items,
        nextCursor: null,
      });
    }),
  );
}

function servePlaceDetails(respond: (placeId: string) => Response) {
  const reads: string[] = [];
  server.use(
    http.get(`${api}/places/:id`, ({ params }) => {
      reads.push(String(params.id));
      return respond(String(params.id));
    }),
  );
  return reads;
}

const dayRegion = (name: RegExp) => screen.getByRole("region", { name });
const addButton = (day = /12\/12/) =>
  within(dayRegion(day)).getByRole("button", { name: "Thêm điểm dừng" });
const announcer = () => screen.getByTestId("planner-announcer");

async function pick(
  user: ReturnType<typeof userEvent.setup>,
  dialogName: string,
  place: RegExp,
) {
  const dialog = await screen.findByRole("dialog", { name: dialogName });
  await user.click(await within(dialog).findByRole("button", { name: place }));
}

/** `count` 30-minute stops at p001 from 08:00 on 2026-12-12. */
function fullDay(count: number): Record<string, StopFixture[]> {
  return {
    [dec12]: Array.from({ length: count }, (_, index) => ({
      stopId: stopUuid(100 + index),
      placeId: "p001",
      startMinute: 480 + index * 30,
      endMinute: 510 + index * 30,
    })),
  };
}

describe("adding, replacing and removing stops", () => {
  it("adds stops after the previous one with the place's typical duration", async () => {
    serveSession("member");
    const bodies = serveDrafts({});
    servePlaceSearch();
    const reads = servePlaceDetails((placeId) =>
      HttpResponse.json(
        placeId === "p001"
          ? plannedPlace("p001", 90)
          : plannedPlace("p002", null),
      ),
    );
    const user = userEvent.setup();
    renderPlanner();

    await user.click(
      await within(
        await screen.findByRole("region", { name: /12\/12/ }),
      ).findByRole("button", { name: "Thêm điểm dừng" }),
    );
    await pick(user, "Chọn địa điểm", /Bảo tàng Chứng tích/);
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]).toEqual({
      draftRevision: 1,
      itinerary: [
        {
          date: dec12,
          stops: [
            {
              placeId: "p001",
              startMinute: 480,
              endMinute: 570,
              selections: [],
            },
          ],
        },
      ],
    });
    await waitFor(() => expect(addButton()).toHaveFocus());
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    await waitFor(() =>
      expect(announcer()).toHaveTextContent(
        "Đã thêm Bảo tàng Chứng tích Chiến tranh.",
      ),
    );

    await user.click(addButton());
    await pick(user, "Chọn địa điểm", /Bảo tàng Lịch sử/);
    await waitFor(() => expect(bodies).toHaveLength(2));
    expect(bodies[1]).toEqual({
      draftRevision: 2,
      itinerary: [
        {
          date: dec12,
          stops: [
            {
              stopId: stopUuid(1),
              placeId: "p001",
              startMinute: 480,
              endMinute: 570,
              selections: [],
            },
            {
              placeId: "p002",
              startMinute: 570,
              endMinute: 630,
              selections: [],
            },
          ],
        },
      ],
    });
    expect(reads).toEqual(["p001", "p002"]);
    await waitFor(() => expect(addButton()).toHaveFocus());
    expect(within(dayRegion(/12\/12/)).getAllByRole("listitem")).toHaveLength(
      2,
    );
  });

  it("focuses the search, announces the matches and closes on Escape without a write", async () => {
    serveSession("member");
    const bodies = serveDrafts({});
    servePlaceSearch();
    const user = userEvent.setup();
    renderPlanner();
    await user.click(
      await within(
        await screen.findByRole("region", { name: /12\/12/ }),
      ).findByRole("button", { name: "Thêm điểm dừng" }),
    );
    const dialog = await screen.findByRole("dialog", { name: "Chọn địa điểm" });
    const search = within(dialog).getByRole("searchbox", {
      name: "Tìm địa điểm",
    });
    expect(search).toHaveFocus();
    expect(search).toHaveAccessibleDescription("Gõ tên địa điểm hoặc quận.");

    await user.type(search, "ben");
    await waitFor(() =>
      expect(within(dialog).getByRole("status")).toHaveTextContent(
        "3 địa điểm",
      ),
    );
    expect(
      within(dialog)
        .getAllByRole("button")
        .map((button) => button.textContent),
    ).toEqual([
      "×",
      "Khu di tích Địa đạo Củ Chi - Bến Đình, Củ Chi",
      "Chợ Bến Thành, Quận 1",
      "Chợ đêm Bến Thành, Quận 1",
    ]);
    expect(
      // jsdom drops the space of the visually hidden separator.
      within(dialog).getByRole("button", { name: /^Chợ Bến Thành,\s?Quận 1$/ }),
    ).toBeVisible();

    await user.type(search, "xyz");
    await waitFor(() =>
      expect(within(dialog).getByRole("status")).toHaveTextContent(
        "Không có địa điểm phù hợp.",
      ),
    );

    await user.keyboard("{Escape}");
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(addButton()).toHaveFocus();
    expect(bodies).toHaveLength(0);
  });

  it("replaces a place, removes a stop and moves focus by position", async () => {
    serveSession("member");
    const bodies = serveDrafts({
      itinerary: {
        [dec12]: [
          { stopId: s2, placeId: "p002", startMinute: 540, endMinute: 630 },
          {
            stopId: s1,
            placeId: "p001",
            startMinute: 660,
            endMinute: 750,
            selections: { [linh]: ["p001-d1"] },
          },
        ],
      },
    });
    servePlaceSearch();
    const user = userEvent.setup();
    renderPlanner();
    const day = await screen.findByRole("region", { name: /12\/12/ });
    const stops = () => within(day).getAllByRole("listitem");
    await waitFor(() => expect(stops()).toHaveLength(2));

    // Escape returns to the stop's Change place.
    await user.click(
      within(stops()[1]!).getByRole("button", { name: "Đổi địa điểm" }),
    );
    await screen.findByRole("dialog", { name: "Đổi địa điểm cho điểm dừng 2" });
    await user.keyboard("{Escape}");
    await waitFor(() =>
      expect(
        within(stops()[1]!).getByRole("button", { name: "Đổi địa điểm" }),
      ).toHaveFocus(),
    );

    await user.click(
      within(stops()[1]!).getByRole("button", { name: "Đổi địa điểm" }),
    );
    await pick(user, "Đổi địa điểm cho điểm dừng 2", /Nhà thờ Đức Bà/);
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]!.itinerary[0]!.stops[1]).toEqual({
      stopId: s1,
      placeId: "p015",
      startMinute: 660,
      endMinute: 750,
      selections: [],
    });
    // The replacing stop is a new card, found by its position.
    await waitFor(() =>
      expect(
        within(stops()[1]!).getByRole("heading", { name: /Nhà thờ Đức Bà/ }),
      ).toBeVisible(),
    );
    await waitFor(() =>
      expect(
        within(stops()[1]!).getByRole("button", { name: "Đổi địa điểm" }),
      ).toHaveFocus(),
    );
    await waitFor(() =>
      expect(announcer()).toHaveTextContent(
        "Đã đổi sang Nhà thờ Đức Bà Sài Gòn.",
      ),
    );

    await user.click(
      within(day).getByRole("button", {
        name: "Xoá Bảo tàng Lịch sử Thành phố Hồ Chí Minh",
      }),
    );
    await waitFor(() => expect(bodies).toHaveLength(2));
    expect(bodies[1]).toEqual({
      draftRevision: 2,
      itinerary: [
        {
          date: dec12,
          stops: [
            {
              stopId: stopUuid(1),
              placeId: "p015",
              startMinute: 660,
              endMinute: 750,
              selections: [],
            },
          ],
        },
      ],
    });
    // The next stop's Remove takes focus.
    await waitFor(() =>
      expect(
        within(day).getByRole("button", { name: "Xoá Nhà thờ Đức Bà Sài Gòn" }),
      ).toHaveFocus(),
    );
    expect(stops()).toHaveLength(1);
    await waitFor(() =>
      expect(announcer()).toHaveTextContent(
        "Đã xoá Bảo tàng Lịch sử Thành phố Hồ Chí Minh.",
      ),
    );

    // With no stop left, Add a stop takes focus.
    await user.click(
      within(day).getByRole("button", { name: "Xoá Nhà thờ Đức Bà Sài Gòn" }),
    );
    await waitFor(() => expect(bodies).toHaveLength(3));
    expect(bodies[2]).toEqual({ draftRevision: 3, itinerary: [] });
    await waitFor(() => expect(addButton()).toHaveFocus());
  });

  it("moves focus to the previous stop's Remove after removing the last stop", async () => {
    serveSession("member");
    serveDrafts({
      itinerary: {
        [dec12]: [
          { stopId: s2, placeId: "p002", startMinute: 540, endMinute: 630 },
          { stopId: s1, placeId: "p001", startMinute: 660, endMinute: 750 },
        ],
      },
    });
    const user = userEvent.setup();
    renderPlanner();
    await user.click(
      await screen.findByRole("button", {
        name: "Xoá Bảo tàng Chứng tích Chiến tranh",
      }),
    );
    await waitFor(() =>
      expect(
        screen.getByRole("button", {
          name: "Xoá Bảo tàng Lịch sử Thành phố Hồ Chí Minh",
        }),
      ).toHaveFocus(),
    );
  });

  it("adds a 12th stop, then shows the limit and focuses the new stop's Change place", async () => {
    serveSession("member");
    const bodies = serveDrafts({ itinerary: fullDay(11) });
    servePlaceSearch();
    servePlaceDetails(() => HttpResponse.json(plannedPlace("p015", 30)));
    const user = userEvent.setup();
    renderPlanner();
    const day = await screen.findByRole("region", { name: /12\/12/ });
    const stops = () => within(day).getAllByRole("listitem");
    await waitFor(() => expect(stops()).toHaveLength(11));
    await user.click(addButton());
    await pick(user, "Chọn địa điểm", /Nhà thờ Đức Bà/);
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]!.itinerary[0]!.stops).toHaveLength(12);
    expect(bodies[0]!.itinerary[0]!.stops[11]).toEqual({
      placeId: "p015",
      startMinute: 810,
      endMinute: 840,
      selections: [],
    });
    await waitFor(() => expect(stops()).toHaveLength(12));
    expect(addButton()).toBeDisabled();
    expect(
      within(day).getByText(
        "Ngày này đã có 12 điểm dừng, số tối đa cho một ngày.",
      ),
    ).toBeVisible();
    await waitFor(() =>
      expect(
        within(stops()[11]!).getByRole("button", { name: "Đổi địa điểm" }),
      ).toHaveFocus(),
    );
  });

  it("disables Add a stop at 12 stops and keeps 11 stops after a rejected 12th", async () => {
    serveSession("member");
    serveDrafts({ itinerary: fullDay(12) });
    const user = userEvent.setup();
    const { unmount } = renderPlanner();
    const day = await screen.findByRole("region", { name: /12\/12/ });
    await waitFor(() =>
      expect(within(day).getAllByRole("listitem")).toHaveLength(12),
    );
    expect(addButton()).toBeDisabled();
    expect(addButton()).toHaveAccessibleDescription(
      "Ngày này đã có 12 điểm dừng, số tối đa cho một ngày.",
    );
    expect(addButton(/13\/12/)).toBeEnabled();
    unmount();

    // The server holds a 12th stop the shown draft does not have yet.
    server.use(
      http.get(`${api}/planning-sessions/:id`, () =>
        HttpResponse.json(plannerSession({ itinerary: fullDay(11) })),
      ),
    );
    servePlaceSearch();
    servePlaceDetails(() => HttpResponse.json(plannedPlace("p015", 30)));
    const puts: unknown[] = [];
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, async ({ request }) => {
        puts.push(await request.json());
        return problem("invalid-input", 422, {
          errors: [
            {
              pointer: "/itinerary/0/stops",
              code: "invalid",
              message: "A date holds at most 12 stops.",
            },
          ],
        });
      }),
    );
    renderPlanner();
    const shown = await screen.findByRole("region", { name: /12\/12/ });
    await waitFor(() =>
      expect(within(shown).getAllByRole("listitem")).toHaveLength(11),
    );
    expect(
      within(shown).queryByText(/Ngày này đã có 12 điểm dừng/),
    ).not.toBeInTheDocument();
    await user.click(addButton());
    await pick(user, "Chọn địa điểm", /Nhà thờ Đức Bà/);
    expect(
      await screen.findByText("Thay đổi này không hợp lệ nên chưa được lưu."),
    ).toBeVisible();
    expect(puts).toHaveLength(1);
    expect(within(shown).getAllByRole("listitem")).toHaveLength(11);
    await waitFor(() => expect(addButton()).toHaveFocus());
  });

  it.each([
    [
      "404",
      () => problem("place-not-found", 404),
      "Địa điểm này không còn trong dữ liệu hiện tại. Hãy chọn địa điểm khác.",
    ],
    [
      "503",
      () => problem("places-unavailable", 503),
      "Dữ liệu địa điểm tạm thời không khả dụng nên chưa lưu được thay đổi. Bản nháp vẫn giữ nguyên; hãy thử lại sau.",
    ],
  ])(
    "writes nothing when reading the place details gives %s",
    async (_status, respond, message) => {
      serveSession("member");
      const bodies = serveDrafts({});
      servePlaceSearch();
      servePlaceDetails(respond);
      const user = userEvent.setup();
      renderPlanner();
      await user.click(
        await within(
          await screen.findByRole("region", { name: /12\/12/ }),
        ).findByRole("button", { name: "Thêm điểm dừng" }),
      );
      await pick(user, "Chọn địa điểm", /Chợ Bến Thành/);
      const dialog = screen.getByRole("dialog", { name: "Chọn địa điểm" });
      expect(await within(dialog).findByRole("alert")).toHaveTextContent(
        message,
      );
      expect(bodies).toHaveLength(0);
      // The chosen place keeps focus, so another can be chosen.
      const chosen = within(dialog).getByRole("button", {
        name: /^Chợ Bến Thành/,
      });
      expect(chosen).toHaveFocus();
      expect(chosen).not.toHaveAttribute("aria-disabled", "true");
    },
  );
});
