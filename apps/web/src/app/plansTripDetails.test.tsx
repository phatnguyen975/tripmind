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
import { afterEach, describe, expect, it, vi } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  plannerSession,
  plannerSessionId,
  problem,
  serveSession,
  twoTripDays,
  type PlannerSessionFixture,
} from "../../tests/support/plans";
import { server } from "../../tests/support/server";

const s1 = "6b8d0f2a-4c6e-4a8b-9d1f-3e5a7c9b1d24";
const dec12 = twoTripDays[0]!;

afterEach(() => {
  vi.useRealTimers();
});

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

/** A two-day trip with a p001 stop on its second date. */
function trip(overrides: PlannerSessionFixture = {}) {
  return plannerSession({
    itinerary: {
      "2026-12-13": [
        { stopId: s1, placeId: "p001", startMinute: 540, endMinute: 630 },
      ],
    },
    ...overrides,
  });
}

function serveRead(body: ReturnType<typeof plannerSession>) {
  server.use(
    http.get(`${api}/planning-sessions/:id`, () => HttpResponse.json(body)),
  );
}

/** Records each input change and answers with the given response. */
function servePatch(respond: () => Response) {
  const bodies: unknown[] = [];
  server.use(
    http.patch(`${api}/planning-sessions/:id`, async ({ request }) => {
      bodies.push(await request.json());
      return respond();
    }),
  );
  return bodies;
}

const editButton = () => screen.getByRole("button", { name: "Sửa thông tin" });

async function openDialog(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("button", { name: "Sửa thông tin" }),
  );
  return screen.getByRole("dialog", { name: "Sửa thông tin chuyến đi" });
}

describe("trip details dialog", () => {
  it("shortens the trip, keeps the later stop in the dashed card and returns focus", async () => {
    serveSession("member");
    serveRead(trip());
    const bodies = servePatch(() =>
      HttpResponse.json(trip({ inputRevision: 2, days: [dec12] })),
    );
    const user = userEvent.setup();
    renderPlanner();
    const dialog = await openDialog(user);
    expect(within(dialog).getByLabelText(/Ngày bắt đầu/)).toHaveFocus();
    expect(within(dialog).getByLabelText(/Ngày bắt đầu/)).toHaveValue(
      "2026-12-12",
    );
    expect(within(dialog).getByLabelText(/Ngân sách của bạn/)).toHaveValue(
      "1000000",
    );

    const days = within(dialog).getByLabelText(/Số ngày/);
    await user.clear(days);
    await user.type(days, "1");
    await user.click(
      within(dialog).getByRole("button", { name: "Lưu thay đổi" }),
    );

    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(bodies).toEqual([{ inputRevision: 1, days: [dec12] }]);
    const outside = screen.getByRole("region", { name: /13\/12/ });
    expect(outside).toHaveTextContent("Ngày này không còn trong chuyến đi");
    expect(
      within(outside).getByRole("heading", { name: /Bảo tàng Chứng tích/ }),
    ).toBeVisible();
    await waitFor(() => expect(editButton()).toHaveFocus());
    await waitFor(() =>
      expect(screen.getByTestId("planner-announcer")).toHaveTextContent(
        "Đã cập nhật thông tin chuyến đi.",
      ),
    );
  });

  it("changes a window of a trip whose first date has passed, but not to a past first date", async () => {
    // It is 2026-12-14 in Ho Chi Minh City; the trip began on 2026-12-12.
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-12-14T03:00:00Z"));
    serveSession("member");
    serveRead(trip());
    const bodies = servePatch(() =>
      HttpResponse.json(trip({ inputRevision: 2 })),
    );
    const user = userEvent.setup();
    renderPlanner();
    let dialog = await openDialog(user);
    await user.click(
      within(dialog).getByRole("checkbox", { name: "Cùng khung giờ mọi ngày" }),
    );
    const first = within(dialog).getByRole("group", { name: /^Ngày 1/ });
    fireEvent.change(within(first).getByLabelText("Bắt đầu lúc"), {
      target: { value: "09:00" },
    });
    fireEvent.change(within(first).getByLabelText(/Kết thúc lúc/), {
      target: { value: "20:00" },
    });
    await user.click(
      within(dialog).getByRole("button", { name: "Lưu thay đổi" }),
    );
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(bodies).toEqual([
      {
        inputRevision: 1,
        days: [
          { date: "2026-12-12", opensAtMinute: 540, closesAtMinute: 1200 },
          { date: "2026-12-13", opensAtMinute: 480, closesAtMinute: 1260 },
        ],
      },
    ]);

    dialog = await openDialog(user);
    fireEvent.change(within(dialog).getByLabelText(/Ngày bắt đầu/), {
      target: { value: "2026-12-13" },
    });
    await user.click(
      within(dialog).getByRole("button", { name: "Lưu thay đổi" }),
    );
    const startDate = within(dialog).getByLabelText(/Ngày bắt đầu/);
    await waitFor(() =>
      expect(startDate).toHaveAttribute("aria-invalid", "true"),
    );
    expect(startDate).toHaveAccessibleDescription(
      /Chọn ngày bắt đầu từ hôm nay đến 365 ngày tới/,
    );
    expect(bodies).toHaveLength(1);
  });

  it("never offers or sends a budget for a group trip and shows a rejected starting point on its field", async () => {
    serveSession("member");
    serveRead(trip({ scope: "group" }));
    const bodies = servePatch(() =>
      problem("invalid-input", 422, {
        errors: [
          {
            pointer: "/startingPlaceId",
            code: "invalid",
            message: "Not in the active release.",
          },
        ],
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    const dialog = await openDialog(user);
    expect(
      within(dialog).queryByLabelText(/Ngân sách của bạn/),
    ).not.toBeInTheDocument();
    const days = within(dialog).getByLabelText(/Số ngày/);
    await user.clear(days);
    await user.type(days, "1");
    await user.click(
      within(dialog).getByRole("button", { name: "Lưu thay đổi" }),
    );

    const place = await within(dialog).findByRole("combobox", {
      name: /Điểm xuất phát/,
    });
    await waitFor(() => expect(place).toHaveAttribute("aria-invalid", "true"));
    expect(place).toHaveAccessibleDescription(
      /Địa điểm này không còn trong dữ liệu hiện tại/,
    );
    expect(bodies).toEqual([{ inputRevision: 1, days: [dec12] }]);
    expect(screen.getByRole("dialog")).toBeVisible();
  });

  it("closes on Escape without a request and returns focus to Edit details", async () => {
    serveSession("member");
    serveRead(trip());
    const bodies = servePatch(() => HttpResponse.json(trip()));
    const user = userEvent.setup();
    renderPlanner();
    const dialog = await openDialog(user);
    const days = within(dialog).getByLabelText(/Số ngày/);
    await user.clear(days);
    await user.type(days, "1");
    await user.keyboard("{Escape}");
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(editButton()).toHaveFocus();
    expect(bodies).toHaveLength(0);
  });

  it("closes an unchanged form without a request", async () => {
    serveSession("member");
    serveRead(trip());
    const bodies = servePatch(() => HttpResponse.json(trip()));
    const user = userEvent.setup();
    renderPlanner();
    const dialog = await openDialog(user);
    await user.click(
      within(dialog).getByRole("button", { name: "Lưu thay đổi" }),
    );
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    expect(bodies).toHaveLength(0);
    expect(editButton()).toHaveFocus();
  });

  it("keeps an open starting point list's Escape inside the dialog", async () => {
    serveSession("member");
    serveRead(trip());
    server.use(
      http.get(`${api}/places`, () =>
        HttpResponse.json({
          release: { version: "hcm-r1" },
          items: [
            {
              id: "p015",
              nameVi: "Nhà thờ Đức Bà Sài Gòn",
              nameEn: "Saigon Notre-Dame Cathedral Basilica",
              type: { code: "landmark", labelVi: "Địa danh" },
              district: "Quận 1",
              priceLevel: 0,
              primaryImage: null,
            },
          ],
          nextCursor: null,
        }),
      ),
    );
    const user = userEvent.setup();
    renderPlanner();
    const dialog = await openDialog(user);
    const place = within(dialog).getByRole("combobox", {
      name: /Điểm xuất phát/,
    });
    await user.clear(place);
    await user.type(place, "nha tho");
    await within(dialog).findByRole("option", { name: /Nhà thờ Đức Bà/ });
    await user.keyboard("{Escape}");
    expect(place).toHaveAttribute("aria-expanded", "false");
    expect(screen.getByRole("dialog")).toBeVisible();
  });

  it("closes on a stale revision and focuses Load the latest version", async () => {
    serveSession("member");
    serveRead(trip());
    servePatch(() =>
      problem("planning-revision-stale", 409, {
        currentInputRevision: 2,
        currentDraft: { draftRevision: 3, itinerary: [] },
      }),
    );
    const user = userEvent.setup();
    renderPlanner();
    const dialog = await openDialog(user);
    const days = within(dialog).getByLabelText(/Số ngày/);
    await user.clear(days);
    await user.type(days, "1");
    await user.click(
      within(dialog).getByRole("button", { name: "Lưu thay đổi" }),
    );
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    const load = screen.getByRole("button", { name: "Tải bản mới nhất" });
    await waitFor(() => expect(load).toHaveFocus());
  });

  it("keeps the entries and explains a failed change inside the dialog", async () => {
    serveSession("member");
    serveRead(trip());
    const bodies = servePatch(() => problem("internal-error", 500));
    const user = userEvent.setup();
    renderPlanner();
    const dialog = await openDialog(user);
    const days = within(dialog).getByLabelText(/Số ngày/);
    await user.clear(days);
    await user.type(days, "1");
    await user.click(
      within(dialog).getByRole("button", { name: "Lưu thay đổi" }),
    );
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "Chưa lưu được thay đổi. Hãy thử lại.",
    );
    expect(days).toHaveValue(1);
    expect(bodies).toHaveLength(1);
    // The planner shows no Try again behind the dialog.
    expect(
      screen.queryByRole("button", { name: "Thử lại" }),
    ).not.toBeInTheDocument();
  });
});
