import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  noBudgetGroup,
  problem,
  saigonWeekend,
  serveGroups,
  serveSession,
} from "../../tests/support/plans";
import {
  blockPlaceRequests,
  groupSchedule,
  scheduleSummary,
  serveSchedules,
} from "../../tests/support/schedules";
import { server } from "../../tests/support/server";

function renderSaved(path = "/plans?tab=saved", locale?: "en") {
  localStorage.clear();
  if (locale) localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const individual = scheduleSummary(1, { savedAt: "2026-12-07T03:10:00Z" });
const overBudget = groupSchedule(2, "overBudget", {
  savedAt: "2026-12-06T03:10:00Z",
});
const withinLimits = groupSchedule(3, "withinLimits", {
  startDate: "2026-12-19",
  endDate: "2026-12-19",
  creatorDisplayName: "An",
  savedAt: "2026-12-05T03:10:00Z",
});

const cards = async (name = "Đã lưu") =>
  within(await screen.findByRole("list", { name })).getAllByRole("listitem");

function serveGroupNames() {
  serveGroups();
}

describe("Saved tab", () => {
  it("lists schedules in server order with scope, dates, saver and chip", async () => {
    serveSession("member");
    serveGroupNames();
    serveSchedules([individual, overBudget, withinLimits]);
    renderSaved();
    const [first, second, third] = await cards();
    expect(within(first!).getByRole("heading", { level: 3 })).toHaveTextContent(
      "Cá nhân",
    );
    expect(first).toHaveTextContent("12 thg 12, 2026");
    expect(first).toHaveTextContent("Lưu 10:10 7 thg 12, 2026 bởi Linh");
    expect(
      within(second!).getByRole("heading", { level: 3 }),
    ).toHaveTextContent("Nhóm Saigon Weekend");
    expect(second).toHaveTextContent("12 thg 12, 2026 – 13 thg 12, 2026");
    expect(second).toHaveTextContent("Lưu 10:10 6 thg 12, 2026 bởi Minh");
    expect(second).toHaveTextContent("Vượt ngân sách");
    expect(third).toHaveTextContent("19 thg 12, 2026");
    expect(third).toHaveTextContent("Trong giới hạn");
    // Only a group schedule has a status chip.
    expect(first).not.toHaveTextContent(/Trong giới hạn|Vượt ngân sách/);
    for (const [card, item] of [
      [first, individual],
      [second, overBudget],
      [third, withinLimits],
    ] as const) {
      expect(
        within(card!).getByRole("link", { name: /^Xem lịch trình/ }),
      ).toHaveAttribute("href", `/schedules/${item.scheduleId}`);
    }
  });

  it("shows dates and times in English with the language on the request", async () => {
    serveSession("member");
    serveGroupNames();
    const languages: (string | null)[] = [];
    server.use(
      http.get(`${api}/schedules`, ({ request }) => {
        languages.push(request.headers.get("Accept-Language"));
        return HttpResponse.json({ items: [overBudget], nextCursor: null });
      }),
    );
    renderSaved("/plans?tab=saved", "en");
    const [card] = await cards("Saved");
    expect(card).toHaveTextContent("Group Saigon Weekend");
    expect(card).toHaveTextContent("Dec 12, 2026 – Dec 13, 2026");
    expect(card).toHaveTextContent("Saved Dec 6, 2026, 10:10 AM by Minh");
    expect(card).toHaveTextContent("Over budget");
    expect(languages).toEqual(["en"]);
  });

  it("appends the next page with the same filter, without duplicates", async () => {
    serveSession("member");
    serveGroupNames();
    const seen: { cursor: string | null; groupId: string | null }[] = [];
    server.use(
      http.get(`${api}/schedules`, ({ request }) => {
        const params = new URL(request.url).searchParams;
        const cursor = params.get("cursor");
        seen.push({ cursor, groupId: params.get("groupId") });
        return HttpResponse.json(
          cursor === null
            ? { items: [overBudget], nextCursor: "page-2" }
            : { items: [overBudget, withinLimits], nextCursor: null },
        );
      }),
    );
    renderSaved(`/plans?tab=saved&group=${saigonWeekend}`);
    expect(await cards()).toHaveLength(1);
    await userEvent.click(screen.getByRole("button", { name: "Xem thêm" }));
    await waitFor(async () => expect(await cards()).toHaveLength(2));
    expect(seen).toEqual([
      { cursor: null, groupId: saigonWeekend },
      { cursor: "page-2", groupId: saigonWeekend },
    ]);
    expect(screen.queryByRole("button", { name: "Xem thêm" })).toBeNull();
    await waitFor(() =>
      expect(screen.getByTestId("plans-announcer")).toHaveTextContent(
        "Đã tải thêm 1 lịch trình.",
      ),
    );
  });

  it("offers no Show more on a single page", async () => {
    serveSession("member");
    serveGroupNames();
    serveSchedules([individual]);
    renderSaved();
    await cards();
    expect(screen.queryByRole("button", { name: "Xem thêm" })).toBeNull();
  });

  it("filters by group and marks only the chosen link as current", async () => {
    serveSession("member");
    serveGroupNames();
    const groupIds: (string | null)[] = [];
    server.use(
      http.get(`${api}/schedules`, ({ request }) => {
        groupIds.push(new URL(request.url).searchParams.get("groupId"));
        return HttpResponse.json({ items: [overBudget], nextCursor: null });
      }),
    );
    renderSaved(`/plans?tab=saved&group=${saigonWeekend}`);
    await cards();
    const filters = await screen.findByRole("navigation", {
      name: "Lọc theo nhóm",
    });
    expect(groupIds).toEqual([saigonWeekend]);
    expect(within(filters).getAllByRole("link")).toHaveLength(3);
    expect(
      within(filters).getByRole("link", { name: "Saigon Weekend" }),
    ).toHaveAttribute("aria-current", "page");
    expect(
      within(filters).getByRole("link", { name: "Saigon Weekend" }),
    ).toHaveAttribute("href", `/plans?tab=saved&group=${saigonWeekend}`);
    expect(
      within(filters).getByRole("link", { name: "Chưa có ngân sách" }),
    ).not.toHaveAttribute("aria-current");
    const all = within(filters).getByRole("link", { name: "Tất cả" });
    expect(all).not.toHaveAttribute("aria-current");
    expect(all).toHaveAttribute("href", "/plans?tab=saved");
  });

  it("links every group, including one without a schedule, and marks All", async () => {
    serveSession("member");
    serveGroupNames();
    serveSchedules([individual]);
    renderSaved();
    await cards();
    const filters = await screen.findByRole("navigation", {
      name: "Lọc theo nhóm",
    });
    expect(
      within(filters).getByRole("link", { name: "Tất cả" }),
    ).toHaveAttribute("aria-current", "page");
    expect(
      within(filters).getByRole("link", { name: "Chưa có ngân sách" }),
    ).toHaveAttribute("href", `/plans?tab=saved&group=${noBudgetGroup}`);
  });

  it("keeps the list without filter links when the groups cannot be read", async () => {
    serveSession("member");
    serveSchedules([individual]);
    server.use(http.get(`${api}/groups`, () => problem("internal-error", 500)));
    renderSaved();
    expect(await cards()).toHaveLength(1);
    expect(
      screen.queryByRole("navigation", { name: "Lọc theo nhóm" }),
    ).toBeNull();
  });

  it("explains an invalid filter and links back to All", async () => {
    serveSession("member");
    serveGroupNames();
    server.use(
      http.get(`${api}/schedules`, () =>
        problem("invalid-planning-query", 400, {
          invalidParameters: [
            { name: "groupId", code: "invalidFormat", message: "Invalid" },
          ],
        }),
      ),
    );
    renderSaved("/plans?tab=saved&group=not-a-uuid");
    const notice = await screen.findByRole("alert");
    expect(notice).toHaveTextContent(
      "Bộ lọc nhóm này không hợp lệ, nên chưa lọc được lịch trình.",
    );
    expect(
      within(notice).getByRole("link", { name: "Tất cả" }),
    ).toHaveAttribute("href", "/plans?tab=saved");
    expect(screen.queryByRole("list", { name: "Đã lưu" })).toBeNull();
  });

  it("says the group has no saved schedules for an unknown group, with no link current", async () => {
    serveSession("member");
    serveGroupNames();
    const unknown = "11111111-2222-4333-8444-555555555555";
    server.use(
      http.get(`${api}/schedules`, () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
    );
    renderSaved(`/plans?tab=saved&group=${unknown}`);
    expect(
      await screen.findByText("Nhóm này chưa có lịch trình đã lưu."),
    ).toBeVisible();
    const filters = await screen.findByRole("navigation", {
      name: "Lọc theo nhóm",
    });
    for (const link of within(filters).getAllByRole("link")) {
      expect(link).not.toHaveAttribute("aria-current");
    }
  });

  it("shows an empty panel when nothing is saved", async () => {
    serveSession("member");
    serveGroupNames();
    serveSchedules([]);
    renderSaved();
    expect(
      await screen.findByRole("heading", {
        name: "Chưa có lịch trình đã lưu",
      }),
    ).toBeVisible();
    expect(screen.queryByRole("list", { name: "Đã lưu" })).toBeNull();
  });

  it("retries a failed load from Try again", async () => {
    serveSession("member");
    serveGroupNames();
    let calls = 0;
    server.use(
      http.get(`${api}/schedules`, () => {
        calls += 1;
        return calls === 1
          ? problem("internal-error", 500)
          : HttpResponse.json({ items: [individual], nextCursor: null });
      }),
    );
    renderSaved();
    await userEvent.click(
      await screen.findByRole("button", { name: "Thử lại" }),
    );
    expect(await cards()).toHaveLength(1);
  });

  it("shows the ineligible page on a 403 and hides the plan tabs", async () => {
    serveSession("member");
    serveGroupNames();
    server.use(
      http.get(`${api}/schedules`, () => problem("access-denied", 403)),
    );
    renderSaved();
    // The denial replaces the page, so wait for the page that stays.
    await waitFor(() =>
      expect(
        screen.getByRole("heading", {
          name: "Tài khoản này không lập được kế hoạch",
        }),
      ).toBeVisible(),
    );
    expect(screen.queryByRole("navigation", { name: "Kế hoạch" })).toBeNull();
  });

  it("returns to sign-in on a 401", async () => {
    serveSession("member");
    serveGroupNames();
    server.use(
      http.get(`${api}/schedules`, () => problem("invalid-access-token", 401)),
    );
    renderSaved();
    expect(
      await screen.findByRole("heading", { name: "Đăng nhập", level: 1 }),
    ).toBeVisible();
  });

  it("lists schedules while place search is down and asks for no place", async () => {
    serveSession("member");
    serveGroupNames();
    serveSchedules([individual, overBudget]);
    const placeRequests = blockPlaceRequests();
    renderSaved();
    expect(await cards()).toHaveLength(2);
    expect(placeRequests).toEqual([]);
  });

  it("keeps the filter row mounted and the chosen link focused while a filter loads", async () => {
    serveSession("member");
    serveGroupNames();
    server.use(
      http.get(`${api}/schedules`, async ({ request }) => {
        const groupId = new URL(request.url).searchParams.get("groupId");
        if (groupId !== null) await delay(50);
        return HttpResponse.json({
          items: groupId === null ? [individual, overBudget] : [overBudget],
          nextCursor: null,
        });
      }),
    );
    renderSaved();
    await cards();
    const filters = await screen.findByRole("navigation", {
      name: "Lọc theo nhóm",
    });
    const link = within(filters).getByRole("link", { name: "Saigon Weekend" });
    await userEvent.click(link);
    // The row and the link survive the loading state.
    expect(screen.getByRole("navigation", { name: "Lọc theo nhóm" })).toBe(
      filters,
    );
    expect(link).toHaveFocus();
    await waitFor(async () => expect(await cards()).toHaveLength(1));
    expect(link).toHaveAttribute("aria-current", "page");
    expect(link).toHaveFocus();
  });

  it("moves focus to the heading when All is chosen from the invalid-filter notice", async () => {
    serveSession("member");
    serveGroupNames();
    server.use(
      http.get(`${api}/schedules`, ({ request }) =>
        new URL(request.url).searchParams.has("groupId")
          ? problem("invalid-planning-query", 400, {
              invalidParameters: [
                { name: "groupId", code: "invalidFormat", message: "Invalid" },
              ],
            })
          : HttpResponse.json({ items: [individual], nextCursor: null }),
      ),
    );
    renderSaved("/plans?tab=saved&group=not-a-uuid");
    const notice = await screen.findByRole("alert");
    await userEvent.click(within(notice).getByRole("link", { name: "Tất cả" }));
    expect(await cards()).toHaveLength(1);
    expect(
      screen.getByRole("heading", { name: "Đã lưu", level: 2 }),
    ).toHaveFocus();
  });

  it("moves focus to the first new card when Show more loads the last page", async () => {
    serveSession("member");
    serveGroupNames();
    server.use(
      http.get(`${api}/schedules`, ({ request }) =>
        HttpResponse.json(
          new URL(request.url).searchParams.has("cursor")
            ? { items: [overBudget, withinLimits], nextCursor: null }
            : { items: [overBudget], nextCursor: "page-2" },
        ),
      ),
    );
    renderSaved();
    await cards();
    const user = userEvent.setup();
    const button = screen.getByRole("button", { name: "Xem thêm" });
    button.focus();
    await user.keyboard("{Enter}");
    await waitFor(async () => expect(await cards()).toHaveLength(2));
    expect(screen.queryByRole("button", { name: "Xem thêm" })).toBeNull();
    const [, second] = await cards();
    await waitFor(() =>
      expect(
        within(second!).getByRole("link", { name: /^Xem lịch trình/ }),
      ).toHaveFocus(),
    );
  });
});
