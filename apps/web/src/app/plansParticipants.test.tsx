import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  an,
  api,
  linh,
  minh,
  plannerSession,
  plannerSessionId,
  problem,
  serveSession,
  type PlannerSessionFixture,
} from "../../tests/support/plans";
import { server } from "../../tests/support/server";

const s2 = "8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46";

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

function group(overrides: PlannerSessionFixture = {}) {
  return plannerSession({ scope: "group", ...overrides });
}

function serveRead(body: ReturnType<typeof plannerSession>) {
  server.use(
    http.get(`${api}/planning-sessions/:id`, () => HttpResponse.json(body)),
  );
}

/** Records each input change and answers with the next response. */
function servePatch(...responses: (() => Response)[]) {
  const bodies: unknown[] = [];
  server.use(
    http.patch(`${api}/planning-sessions/:id`, async ({ request }) => {
      bodies.push(await request.json());
      await delay(20);
      return responses[bodies.length - 1]!();
    }),
  );
  return bodies;
}

const participants = () =>
  screen.getByRole("group", { name: "Người tham gia" });
const box = (name: RegExp) =>
  within(participants()).getByRole("checkbox", { name });
const updateButton = () =>
  screen.getByRole("button", { name: "Cập nhật người tham gia" });

describe("participants card", () => {
  it("lets the creator deselect himself and shows the stored participants", async () => {
    serveSession("member");
    serveRead(group({ creator: minh }));
    const bodies = servePatch(() =>
      HttpResponse.json({
        ...group({ creator: minh, inputRevision: 2, participants: [linh, an] }),
        updatedAt: "2026-12-07T03:05:00Z",
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("group", { name: "Người tham gia" });
    expect(box(/^Linh · Trưởng nhóm$/)).toBeChecked();
    expect(box(/^Minh$/)).toBeChecked();
    expect(box(/^An$/)).toBeChecked();

    await user.click(box(/^Minh$/));
    await user.click(updateButton());

    // The boxes now show the stored session.
    await screen.findByText("Đã lưu bản nháp lúc 10:05");
    expect(bodies).toEqual([{ inputRevision: 1, participantIds: [linh, an] }]);
    await waitFor(() => expect(updateButton()).toHaveFocus());
    expect(box(/^Linh/)).toBeChecked();
    expect(box(/^Minh$/)).not.toBeChecked();
    expect(box(/^An$/)).toBeChecked();
    await waitFor(() =>
      expect(screen.getByTestId("planner-announcer")).toHaveTextContent(
        "Đã cập nhật người tham gia.",
      ),
    );
  });

  it("disables an unavailable member, refuses an empty selection and shows a rejection", async () => {
    // An was suspended before the session started; Linh plans alone so far.
    serveSession("member");
    serveRead(group({ participants: [linh], unavailable: [an] }));
    const bodies = servePatch(() =>
      problem("invalid-input", 422, {
        errors: [
          {
            pointer: "/participantIds/1",
            code: "invalid",
            message: "This member cannot join the trip right now.",
          },
        ],
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("group", { name: "Người tham gia" });
    expect(box(/^An · không khả dụng$/)).toBeDisabled();
    expect(box(/^An/)).not.toBeChecked();

    await user.click(box(/^Linh/));
    await user.click(updateButton());
    expect(within(participants()).getByRole("alert")).toHaveTextContent(
      "Chọn ít nhất một người.",
    );
    expect(participants()).toHaveAccessibleDescription(
      "Mọi người tham gia đi cùng mọi điểm dừng. Chọn ít nhất một người. Chọn ít nhất một người.",
    );
    expect(bodies).toHaveLength(0);

    await user.click(box(/^Linh/));
    await user.click(box(/^Minh$/));
    await user.click(updateButton());
    await waitFor(() =>
      expect(within(participants()).getByRole("alert")).toHaveTextContent(
        "This member cannot join the trip right now.",
      ),
    );
    expect(participants()).toHaveAccessibleDescription(
      /This member cannot join the trip right now\.$/,
    );
    expect(bodies).toEqual([
      { inputRevision: 1, participantIds: [linh, minh] },
    ]);
    // The entered selection stays, and focus returns to the button.
    expect(box(/^Linh/)).toBeChecked();
    expect(box(/^Minh$/)).toBeChecked();
    await waitFor(() => expect(updateButton()).toHaveFocus());
    expect(
      screen.queryByText("Thay đổi này không hợp lệ nên chưa được lưu."),
    ).not.toBeInTheDocument();
  });

  it("discards a removed participant's selections and writes the draft with the latest revision", async () => {
    const stop = (selections: Record<string, string[]>) => ({
      "2026-12-12": [
        {
          stopId: s2,
          placeId: "p002",
          startMinute: 660,
          endMinute: 750,
          selections,
        },
      ],
    });
    serveSession("member");
    serveRead(
      group({
        itinerary: stop({ [linh]: ["p002-m1"], [minh]: ["p002-m2"] }),
      }),
    );
    const bodies = servePatch(
      () =>
        HttpResponse.json({
          ...group({
            inputRevision: 2,
            draftRevision: 2,
            participants: [linh, an],
            itinerary: stop({ [linh]: ["p002-m1"] }),
          }),
          updatedAt: "2026-12-07T03:05:00Z",
        }),
      () =>
        HttpResponse.json({
          ...group({
            inputRevision: 3,
            draftRevision: 3,
            itinerary: stop({ [linh]: ["p002-m1"] }),
          }),
          updatedAt: "2026-12-07T03:10:00Z",
        }),
    );
    const drafts: unknown[] = [];
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, async ({ request }) => {
        drafts.push(await request.json());
        return HttpResponse.json(
          group({
            inputRevision: 3,
            draftRevision: 4,
            itinerary: stop({ [linh]: ["p002-m1"] }),
          }),
        );
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("group", { name: "Người tham gia" });

    // Each response's save time shows once that session is shown.
    await user.click(box(/^Minh$/));
    await user.click(updateButton());
    await screen.findByText("Đã lưu bản nháp lúc 10:05");
    await waitFor(() => expect(updateButton()).toBeEnabled());
    await user.click(box(/^Minh$/));
    await user.click(updateButton());
    await screen.findByText("Đã lưu bản nháp lúc 10:10");
    expect(bodies).toEqual([
      { inputRevision: 1, participantIds: [linh, an] },
      { inputRevision: 2, participantIds: [linh, minh, an] },
    ]);
    await waitFor(() => expect(updateButton()).toHaveFocus());

    const start = screen.getByLabelText("Giờ bắt đầu");
    start.focus();
    fireEvent.change(start, { target: { value: "11:30" } });
    await user.tab();
    await waitFor(() => expect(drafts).toHaveLength(1));
    expect(drafts[0]).toEqual({
      draftRevision: 3,
      itinerary: [
        {
          date: "2026-12-12",
          stops: [
            {
              stopId: s2,
              placeId: "p002",
              startMinute: 690,
              endMinute: 780,
              selections: [{ participantId: linh, optionIds: ["p002-m1"] }],
            },
          ],
        },
      ],
    });
  });

  it("keeps a member suspended after selection deselectable and removes them", async () => {
    serveSession("member");
    serveRead(group({ unavailable: [an] }));
    const bodies = servePatch(() =>
      HttpResponse.json(
        group({
          inputRevision: 2,
          participants: [linh, minh],
          unavailable: [an],
        }),
      ),
    );
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("group", { name: "Người tham gia" });
    const anBox = box(/^An · Không còn khả dụng · bỏ chọn để lưu$/);
    expect(anBox).toBeChecked();
    expect(anBox).toBeEnabled();

    await user.click(anBox);
    // Unchecked but not yet saved, An can still be checked again.
    expect(anBox).toBeEnabled();
    await user.click(updateButton());
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]).toEqual({
      inputRevision: 1,
      participantIds: [linh, minh],
    });
    await waitFor(() => expect(box(/^An · không khả dụng$/)).toBeDisabled());
    expect(box(/^An/)).not.toBeChecked();
  });

  it("explains a failed change below the group without Try again", async () => {
    serveSession("member");
    serveRead(group());
    const bodies = servePatch(() => problem("internal-error", 500));
    const user = userEvent.setup();
    renderPlanner();
    await screen.findByRole("group", { name: "Người tham gia" });
    await user.click(box(/^An$/));
    await user.click(updateButton());
    await waitFor(() =>
      expect(within(participants()).getByRole("alert")).toHaveTextContent(
        "Chưa lưu được thay đổi. Hãy thử lại.",
      ),
    );
    expect(bodies).toHaveLength(1);
    expect(box(/^An$/)).not.toBeChecked();
    await waitFor(() => expect(updateButton()).toHaveFocus());
    expect(
      screen.queryByRole("button", { name: "Thử lại" }),
    ).not.toBeInTheDocument();
  });

  it("sends nothing for an unchanged selection and shows no card on an individual trip", async () => {
    serveSession("member");
    serveRead(group());
    const bodies = servePatch(() => HttpResponse.json(group()));
    const user = userEvent.setup();
    const { unmount } = renderPlanner();
    await screen.findByRole("group", { name: "Người tham gia" });
    await user.click(box(/^An$/));
    await user.click(box(/^An$/));
    await user.click(updateButton());
    expect(bodies).toHaveLength(0);
    unmount();

    serveRead(plannerSession());
    renderPlanner();
    await screen.findByRole("heading", { name: "Thông tin chuyến đi" });
    expect(
      screen.queryByRole("group", { name: "Người tham gia" }),
    ).not.toBeInTheDocument();
  });
});
