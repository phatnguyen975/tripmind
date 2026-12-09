import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  an,
  api,
  linh,
  minh,
  plannedPlace,
  plannerSessionId,
  problem,
  serveDraftWrites,
  serveSession,
  type PlannerSessionFixture,
} from "../../tests/support/plans";
import { server } from "../../tests/support/server";

const s2 = "8d0f2a4c-6e8a-4b0d-9f1e-5a7c9b1d3f46";
const adult = "Vé tham quan (người lớn)";
const reduced = "Vé giảm 50% (người từ 60 tuổi, đối tượng chính sách)";
const guided = "Thuyết minh theo đoàn (fixture)";
const retired = "Vé cũ (fixture)";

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

/** A trip with one p002 stop on 2026-12-12 and the given selections. */
function p002Trip(
  selections: Record<string, string[]>,
  overrides: PlannerSessionFixture = {},
): PlannerSessionFixture {
  return {
    scope: "group",
    itinerary: {
      "2026-12-12": [
        {
          stopId: s2,
          placeId: "p002",
          startMinute: 660,
          endMinute: 750,
          selections,
        },
      ],
    },
    ...overrides,
  };
}

function serveDetails(
  respond = () => HttpResponse.json(plannedPlace("p002", 90)),
) {
  const reads: string[] = [];
  server.use(
    http.get(`${api}/places/:id`, ({ params }) => {
      reads.push(String(params.id));
      return respond();
    }),
  );
  return reads;
}

const summary = (count: number) => screen.getByText(`Lựa chọn (${count})`);
const option = (name: string) =>
  screen.getByRole("group", { name: `Áp dụng cho: ${name}` });
const box = (optionName: string, person: string) =>
  within(option(optionName)).getByRole("checkbox", { name: person });

async function openOptions(
  user: ReturnType<typeof userEvent.setup>,
  count: number,
) {
  await user.click(
    await screen.findByText(`Lựa chọn (${count})`, { selector: "summary" }),
  );
  return screen.findByRole("group", { name: `Áp dụng cho: ${adult}` });
}

describe("priced options for each participant", () => {
  it("selects an option for one participant, keeps the panel open and restores focus", async () => {
    serveSession("member");
    const bodies = serveDraftWrites(p002Trip({ [linh]: ["p002-m1"] }));
    const reads = serveDetails();
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, 1);
    expect(reads).toEqual(["p002"]);
    expect(option(reduced)).toHaveAccessibleDescription(
      /^30\.000\s₫ · Thay phí vào cửa$/,
    );
    expect(box(adult, "Linh")).toBeChecked();

    await user.click(box(reduced, "Minh"));
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]!.itinerary[0]!.stops[0]!.selections).toEqual([
      { participantId: linh, optionIds: ["p002-m1"] },
      { participantId: minh, optionIds: ["p002-m2"] },
    ]);
    await waitFor(() => expect(summary(2)).toBeVisible());
    expect(summary(2).closest("details")).toHaveAttribute("open");
    await waitFor(() => expect(box(reduced, "Minh")).toHaveFocus());
    expect(box(reduced, "Minh")).toBeChecked();
    expect(box(reduced, "Linh")).not.toBeChecked();
    await waitFor(() =>
      expect(screen.getByTestId("planner-announcer")).toHaveTextContent(
        "Đã cập nhật lựa chọn tại Bảo tàng Lịch sử Thành phố Hồ Chí Minh.",
      ),
    );
  });

  it("selects and clears an option for everyone on a group trip", async () => {
    serveSession("member");
    const bodies = serveDraftWrites(p002Trip({ [linh]: ["p002-m1"] }));
    serveDetails();
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, 1);
    const everyone = () => box(adult, "Tất cả");
    expect(everyone()).not.toBeChecked();

    await user.click(everyone());
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]!.itinerary[0]!.stops[0]!.selections).toEqual([
      { participantId: linh, optionIds: ["p002-m1"] },
      { participantId: minh, optionIds: ["p002-m1"] },
      { participantId: an, optionIds: ["p002-m1"] },
    ]);
    await waitFor(() => expect(everyone()).toBeChecked());
    await waitFor(() => expect(everyone()).toHaveFocus());

    await user.click(everyone());
    await waitFor(() => expect(bodies).toHaveLength(2));
    expect(bodies[1]!.itinerary[0]!.stops[0]!.selections).toEqual([]);
    await waitFor(() => expect(summary(0)).toBeVisible());
    expect(box(adult, "Minh")).not.toBeChecked();
    await waitFor(() => expect(everyone()).toHaveFocus());
  });

  it("offers no Everyone on an individual trip", async () => {
    serveSession("member");
    serveDraftWrites(p002Trip({}, { scope: "individual" }));
    serveDetails();
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, 0);
    expect(
      within(option(adult))
        .getAllByRole("checkbox")
        .map((item) => item.closest("label")!.textContent),
    ).toEqual(["Linh"]);
  });

  it("disables an unresolved option unless selected and moves focus to the summary after clearing it", async () => {
    serveSession("member");
    const bodies = serveDraftWrites(p002Trip({ [an]: ["p002-m3"] }));
    serveDetails();
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, 1);
    expect(option(guided)).toHaveAccessibleDescription(
      /^200\.000\s₫ · Không dùng được để lập lịch$/,
    );
    expect(box(guided, "Minh")).toBeDisabled();
    expect(
      within(option(guided)).queryByRole("checkbox", { name: "Tất cả" }),
    ).not.toBeInTheDocument();
    expect(box(guided, "An")).toBeChecked();
    expect(box(guided, "An")).toBeEnabled();

    await user.click(box(guided, "An"));
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]!.itinerary[0]!.stops[0]!.selections).toEqual([]);
    // The cleared box is now disabled, so the summary takes focus.
    await waitFor(() => expect(summary(0)).toHaveFocus());
    expect(box(guided, "An")).toBeDisabled();
  });

  it("keeps a selected option that left the release checked until cleared", async () => {
    serveSession("member");
    const bodies = serveDraftWrites(
      p002Trip({ [linh]: ["p002-m1", "p002-r1"] }),
    );
    serveDetails();
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, 2);
    expect(option(retired)).toHaveAccessibleDescription("Không còn khả dụng");
    expect(box(retired, "Linh")).toBeChecked();
    expect(box(retired, "Minh")).toBeDisabled();

    await user.click(box(retired, "Linh"));
    await waitFor(() => expect(bodies).toHaveLength(1));
    expect(bodies[0]!.itinerary[0]!.stops[0]!.selections).toEqual([
      { participantId: linh, optionIds: ["p002-m1"] },
    ]);
    await waitFor(() =>
      expect(
        screen.queryByRole("group", { name: `Áp dụng cho: ${retired}` }),
      ).not.toBeInTheDocument(),
    );
    await waitFor(() => expect(summary(1)).toHaveFocus());
  });

  it("shows that the options are unavailable when the place left the release, and keeps the stop", async () => {
    serveSession("member");
    serveDraftWrites(p002Trip({ [minh]: ["p002-m2"] }));
    serveDetails(() => problem("place-not-found", 404));
    const user = userEvent.setup();
    renderPlanner();
    await user.click(
      await screen.findByText("Lựa chọn (1)", { selector: "summary" }),
    );
    expect(
      await screen.findByText(
        "Địa điểm này không còn trong dữ liệu hiện tại nên không có lựa chọn.",
      ),
    ).toBeVisible();
    expect(
      screen.getByRole("heading", { name: /Bảo tàng Lịch sử/ }),
    ).toBeVisible();
    // A selection made before can still be cleared.
    expect(box(reduced, "Minh")).toBeChecked();
    expect(box(reduced, "Minh")).toBeEnabled();
  });

  it("keeps focus on the changed checkbox when the server rejects the change", async () => {
    serveSession("member");
    serveDraftWrites(p002Trip({}));
    serveDetails();
    server.use(
      http.put(`${api}/planning-sessions/:id/draft`, () =>
        problem("invalid-input", 422, {
          errors: [{ pointer: "/itinerary", code: "invalid", message: "No." }],
        }),
      ),
    );
    const user = userEvent.setup();
    renderPlanner();
    await openOptions(user, 0);
    await user.click(box(reduced, "Minh"));
    expect(
      await screen.findByText("Thay đổi này không hợp lệ nên chưa được lưu."),
    ).toBeVisible();
    expect(box(reduced, "Minh")).not.toBeChecked();
    await waitFor(() => expect(box(reduced, "Minh")).toHaveFocus());
  });

  it("offers Try again when the options can't be loaded", async () => {
    serveSession("member");
    serveDraftWrites(p002Trip({}));
    let calls = 0;
    serveDetails(() =>
      ++calls === 1
        ? problem("internal-error", 500)
        : HttpResponse.json(plannedPlace("p002", 90)),
    );
    const user = userEvent.setup();
    renderPlanner();
    await user.click(
      await screen.findByText("Lựa chọn (0)", { selector: "summary" }),
    );
    expect(
      await screen.findByText("Không tải được các lựa chọn."),
    ).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Thử lại" }));
    expect(
      await screen.findByRole("group", { name: `Áp dụng cho: ${adult}` }),
    ).toBeVisible();
  });
});
