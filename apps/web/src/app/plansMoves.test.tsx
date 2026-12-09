import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  plannerSessionId,
  problem,
  serveDraftWrites,
  serveSession,
  stopUuid,
  twoTripDays,
  type StopFixture,
} from "../../tests/support/plans";
import { server } from "../../tests/support/server";

const s1 = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";
const s2 = "8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46";
const s3 = "9e1f3b5d-7a9c-4b2d-8e0f-6a8c0e2f4b68";
const dec12 = "2026-12-12";
const dec13 = "2026-12-13";
const dec14 = "2026-12-14";
const threeTripDays = [
  ...twoTripDays,
  { date: dec14, opensAtMinute: 480, closesAtMinute: 1260 },
];

const museum = "Bảo tàng Chứng tích Chiến tranh";
const history = "Bảo tàng Lịch sử Thành phố Hồ Chí Minh";
const cathedral = "Nhà thờ Đức Bà Sài Gòn";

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

/** p001, then p002, then optionally p015 on 2026-12-12. */
function dec12Stops(withCathedral = false): Record<string, StopFixture[]> {
  return {
    [dec12]: [
      { stopId: s1, placeId: "p001", startMinute: 540, endMinute: 630 },
      { stopId: s2, placeId: "p002", startMinute: 660, endMinute: 750 },
      ...(withCathedral
        ? [{ stopId: s3, placeId: "p015", startMinute: 780, endMinute: 810 }]
        : []),
    ],
  };
}

/** `count` 30-minute stops at p017 from 08:00. */
function fillerStops(count: number): StopFixture[] {
  return Array.from({ length: count }, (_, index) => ({
    stopId: stopUuid(200 + index),
    placeId: "p017",
    startMinute: 480 + index * 30,
    endMinute: 510 + index * 30,
  }));
}

function rejectDrafts() {
  const bodies: unknown[] = [];
  server.use(
    http.put(`${api}/planning-sessions/:id/draft`, async ({ request }) => {
      bodies.push(await request.json());
      return problem("invalid-input", 422, {
        errors: [{ pointer: "/itinerary", code: "invalid", message: "No." }],
      });
    }),
  );
  return bodies;
}

const button = (name: string) => screen.getByRole("button", { name });
const up = (place: string) => button(`Chuyển ${place} lên`);
const down = (place: string) => button(`Chuyển ${place} xuống`);
const region = (date: RegExp) => screen.getByRole("region", { name: date });
const moveToDay = (date: RegExp, index = 0) =>
  within(region(date)).getAllByRole("button", { name: "Chuyển sang ngày" })[
    index
  ]!;
const announcer = () => screen.getByTestId("planner-announcer");

describe("reordering stops and moving them between days", () => {
  it("moves a stop up without changing times and keeps focus on it", async () => {
    serveSession("member");
    const bodies = serveDraftWrites({ itinerary: dec12Stops() });
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: new RegExp(history) });
    expect(up(museum)).toBeDisabled();
    expect(down(history)).toBeDisabled();

    await user.click(up(history));
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]).toEqual({
      draftRevision: 1,
      itinerary: [
        {
          date: dec12,
          stops: [
            {
              stopId: s2,
              placeId: "p002",
              startMinute: 660,
              endMinute: 750,
              selections: [],
            },
            {
              stopId: s1,
              placeId: "p001",
              startMinute: 540,
              endMinute: 630,
              selections: [],
            },
          ],
        },
      ],
    });
    // p002 is now first, so its Up is disabled and Down takes focus.
    await waitFor(() => expect(down(history)).toHaveFocus());
    expect(up(history)).toBeDisabled();
    await waitFor(() =>
      expect(announcer()).toHaveTextContent(`Đã chuyển ${history}.`),
    );
  });

  it("keeps focus on the control in the same direction away from the edge", async () => {
    serveSession("member");
    const bodies = serveDraftWrites({ itinerary: dec12Stops(true) });
    const user = userEvent.setup();
    renderPlanner();
    await user.click(
      await screen.findByRole("button", { name: `Chuyển ${cathedral} lên` }),
    );
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]!.itinerary[0]!.stops.map((stop) => stop.stopId)).toEqual([
      s1,
      s3,
      s2,
    ]);
    await waitFor(() => expect(up(cathedral)).toHaveFocus());

    await user.click(down(museum));
    await waitFor(() => expect(bodies).toHaveLength(2));
    expect(bodies[1]!.itinerary[0]!.stops.map((stop) => stop.stopId)).toEqual([
      s3,
      s1,
      s2,
    ]);
    await waitFor(() => expect(down(museum)).toHaveFocus());
  });

  it("keeps the order and focus when a move is rejected", async () => {
    serveSession("member");
    serveDraftWrites({ itinerary: dec12Stops() });
    const bodies = rejectDrafts();
    const user = userEvent.setup();
    renderPlanner();
    await user.click(
      await screen.findByRole("button", { name: `Chuyển ${history} lên` }),
    );
    expect(
      await screen.findByText("Thay đổi này không hợp lệ nên chưa được lưu."),
    ).toBeVisible();
    expect(bodies).toHaveLength(1);
    expect(
      within(region(/12\/12/))
        .getAllByRole("heading", { level: 3 })
        .map((heading) => heading.textContent),
    ).toEqual([`Điểm dừng 1: ${museum}`, `Điểm dừng 2: ${history}`]);
    await waitFor(() => expect(up(history)).toHaveFocus());
  });

  it("lists the other trip dates, closes on Escape and appends the stop to the chosen date", async () => {
    serveSession("member");
    const bodies = serveDraftWrites({
      days: threeTripDays,
      itinerary: {
        [dec12]: [
          { stopId: s1, placeId: "p001", startMinute: 540, endMinute: 630 },
        ],
        [dec13]: [
          { stopId: s2, placeId: "p002", startMinute: 600, endMinute: 690 },
        ],
        [dec14]: fillerStops(12),
      },
    });
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: new RegExp(museum) });
    const trigger = moveToDay(/12\/12/);

    await user.click(trigger);
    let menu = await screen.findByRole("menu");
    expect(
      within(menu)
        .getAllByRole("menuitem")
        .map((item) => [item.textContent, item.getAttribute("aria-disabled")]),
    ).toEqual([
      ["Chủ Nhật 13/12", null],
      ["Thứ Hai 14/12 · đã đủ 12 điểm dừng", "true"],
    ]);
    await user.keyboard("{Escape}");
    await waitFor(() =>
      expect(screen.queryByRole("menu")).not.toBeInTheDocument(),
    );
    expect(trigger).toHaveFocus();
    expect(bodies).toHaveLength(0);

    await user.click(trigger);
    menu = await screen.findByRole("menu");
    await user.click(
      within(menu).getByRole("menuitem", { name: "Chủ Nhật 13/12" }),
    );
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]!.itinerary.slice(0, 1)).toEqual([
      {
        date: dec13,
        stops: [
          {
            stopId: s2,
            placeId: "p002",
            startMinute: 600,
            endMinute: 690,
            selections: [],
          },
          {
            stopId: s1,
            placeId: "p001",
            startMinute: 540,
            endMinute: 630,
            selections: [],
          },
        ],
      },
    ]);
    // The moved stop is second on 2026-12-13, and its Move to day has focus.
    await waitFor(() => expect(moveToDay(/13\/12/, 1)).toHaveFocus());
    expect(
      within(region(/12\/12/)).getByText("Chưa có điểm dừng."),
    ).toBeVisible();
    await waitFor(() =>
      expect(announcer()).toHaveTextContent(`Đã chuyển ${museum}.`),
    );
  });

  it("moves a stop from the dashed card to any trip date", async () => {
    serveSession("member");
    const bodies = serveDraftWrites({
      itinerary: {
        [dec14]: [
          { stopId: s3, placeId: "p015", startMinute: 600, endMinute: 630 },
        ],
      },
    });
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: new RegExp(cathedral) });
    await user.click(moveToDay(/14\/12/));
    const menu = await screen.findByRole("menu");
    expect(
      within(menu)
        .getAllByRole("menuitem")
        .map((item) => item.textContent),
    ).toEqual(["Thứ Bảy 12/12", "Chủ Nhật 13/12"]);
    await user.click(
      within(menu).getByRole("menuitem", { name: "Thứ Bảy 12/12" }),
    );
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]).toEqual({
      draftRevision: 1,
      itinerary: [
        {
          date: dec12,
          stops: [
            {
              stopId: s3,
              placeId: "p015",
              startMinute: 600,
              endMinute: 630,
              selections: [],
            },
          ],
        },
      ],
    });
    await waitFor(() =>
      expect(
        screen.queryByRole("region", { name: /14\/12/ }),
      ).not.toBeInTheDocument(),
    );
    await waitFor(() => expect(moveToDay(/12\/12/)).toHaveFocus());
  });

  it("keeps the stop and returns focus to Move to day when the server rejects the move", async () => {
    serveSession("member");
    serveDraftWrites({ itinerary: dec12Stops() });
    const bodies = rejectDrafts();
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("heading", { name: new RegExp(history) });
    await user.click(moveToDay(/12\/12/, 1));
    await user.click(
      within(await screen.findByRole("menu")).getByRole("menuitem", {
        name: "Chủ Nhật 13/12",
      }),
    );
    expect(
      await screen.findByText("Thay đổi này không hợp lệ nên chưa được lưu."),
    ).toBeVisible();
    expect(bodies).toHaveLength(1);
    expect(within(region(/12\/12/)).getAllByRole("listitem")).toHaveLength(2);
    await waitFor(() => expect(moveToDay(/12\/12/, 1)).toHaveFocus());
  });
});
