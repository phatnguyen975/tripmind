import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  draft,
  problem,
  saigonWeekend,
  serveDrafts,
  serveSession,
} from "../../tests/support/plans";
import { server } from "../../tests/support/server";

function renderPlans(path = "/plans", locale?: "en") {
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

const older = draft(1, { updatedAt: "2026-12-06T03:00:00Z" });
const newer = draft(2, {
  scope: "group",
  group: { groupId: saigonWeekend, name: "Saigon Weekend" },
  startDate: "2026-12-19",
  endDate: "2026-12-19",
  updatedAt: "2026-12-07T03:00:00Z",
});

const cards = async () =>
  within(await screen.findByRole("list", { name: "Đang lập" })).getAllByRole(
    "listitem",
  );

const announcer = () => screen.getByTestId("plans-announcer");

describe("In progress drafts", () => {
  it("lists drafts most recently updated first with their scope, dates and update time", async () => {
    serveSession("member");
    serveDrafts([newer, older]);
    renderPlans();
    const [first, second] = await cards();
    expect(within(first!).getByRole("heading", { level: 2 })).toHaveTextContent(
      "Nhóm Saigon Weekend",
    );
    expect(first).toHaveTextContent("19 thg 12, 2026");
    expect(first).toHaveTextContent("Cập nhật 10:00 7 thg 12, 2026");
    expect(
      within(second!).getByRole("heading", { level: 2 }),
    ).toHaveTextContent("Cá nhân");
    expect(second).toHaveTextContent("12 thg 12, 2026 – 13 thg 12, 2026");
    expect(
      within(first!).getByRole("link", { name: /^Tiếp tục/ }),
    ).toHaveAttribute("href", `/plans/${newer.sessionId}`);
    expect(
      within(second!).getByRole("link", { name: /^Tiếp tục/ }),
    ).toHaveAttribute("href", `/plans/${older.sessionId}`);
  });

  it("appends the next page without duplicates and announces it", async () => {
    serveSession("member");
    const cursors: (string | null)[] = [];
    server.use(
      http.get(`${api}/planning-sessions`, ({ request }) => {
        const cursor = new URL(request.url).searchParams.get("cursor");
        cursors.push(cursor);
        return HttpResponse.json(
          cursor === null
            ? { items: [newer], nextCursor: "page-2" }
            : { items: [newer, older], nextCursor: null },
        );
      }),
    );
    renderPlans();
    expect(await cards()).toHaveLength(1);
    await userEvent.click(screen.getByRole("button", { name: "Xem thêm" }));
    await waitFor(async () => expect(await cards()).toHaveLength(2));
    expect(cursors).toEqual([null, "page-2"]);
    expect(screen.queryByRole("button", { name: "Xem thêm" })).toBeNull();
    await waitFor(() =>
      expect(announcer()).toHaveTextContent("Đã tải thêm 1 bản nháp."),
    );
  });

  it("cancels a draft after confirmation and moves focus to the next card", async () => {
    serveSession("member");
    serveDrafts([newer, older]);
    const cancelled: string[] = [];
    server.use(
      http.post(`${api}/planning-sessions/:id/cancellation`, ({ params }) => {
        cancelled.push(String(params.id));
        return HttpResponse.json({
          sessionId: params.id,
          state: "cancelled",
          evaluationStatus: "closed",
        });
      }),
    );
    renderPlans();
    const [first] = await cards();
    await userEvent.click(
      within(first!).getByRole("button", { name: /^Huỷ bản nháp/ }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: "Huỷ bản nháp này?",
    });
    expect(within(dialog).getByRole("button", { name: "Đóng" })).toBeVisible();
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Huỷ bản nháp" }),
    );
    await waitFor(async () => expect(await cards()).toHaveLength(1));
    expect(cancelled).toEqual([newer.sessionId]);
    expect(screen.queryByRole("dialog")).toBeNull();
    const [remaining] = await cards();
    await waitFor(() =>
      expect(
        within(remaining!).getByRole("button", { name: /^Huỷ bản nháp/ }),
      ).toHaveFocus(),
    );
    await waitFor(() =>
      expect(announcer()).toHaveTextContent("Đã huỷ bản nháp."),
    );
    expect(screen.getByText("1/20 bản nháp đang mở")).toBeVisible();
  });

  it("moves focus to Plan a new trip after cancelling the last draft", async () => {
    serveSession("member");
    serveDrafts([older]);
    server.use(
      http.post(`${api}/planning-sessions/:id/cancellation`, ({ params }) =>
        HttpResponse.json({ sessionId: params.id, state: "cancelled" }),
      ),
    );
    renderPlans();
    const [only] = await cards();
    await userEvent.click(
      within(only!).getByRole("button", { name: /^Huỷ bản nháp/ }),
    );
    await userEvent.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Huỷ bản nháp",
      }),
    );
    expect(
      await screen.findByRole("heading", { name: "Bạn chưa có bản nháp nào" }),
    ).toBeVisible();
    await waitFor(() =>
      expect(
        screen.getAllByRole("link", { name: "Lập kế hoạch mới" })[0],
      ).toHaveFocus(),
    );
  });

  it("sends nothing when the dialog is dismissed with Escape and returns focus", async () => {
    serveSession("member");
    serveDrafts([older]);
    let requested = false;
    server.use(
      http.post(`${api}/planning-sessions/:id/cancellation`, () => {
        requested = true;
        return HttpResponse.json({});
      }),
    );
    renderPlans();
    const [only] = await cards();
    const trigger = within(only!).getByRole("button", {
      name: /^Huỷ bản nháp/,
    });
    await userEvent.click(trigger);
    await screen.findByRole("dialog");
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(trigger).toHaveFocus();
    expect(requested).toBe(false);
    expect(await cards()).toHaveLength(1);
  });

  it("announces a draft that is already closed and removes it", async () => {
    serveSession("member");
    serveDrafts([newer, older]);
    server.use(
      http.post(`${api}/planning-sessions/:id/cancellation`, () =>
        problem("planning-session-closed", 409, {
          state: "cancelled",
          scheduleId: null,
        }),
      ),
    );
    renderPlans();
    const [first] = await cards();
    await userEvent.click(
      within(first!).getByRole("button", { name: /^Huỷ bản nháp/ }),
    );
    await userEvent.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: "Huỷ bản nháp",
      }),
    );
    await waitFor(async () => expect(await cards()).toHaveLength(1));
    await waitFor(() =>
      expect(announcer()).toHaveTextContent("Bản nháp này đã đóng."),
    );
  });

  it("keeps the dialog open with an error when the cancellation fails", async () => {
    serveSession("member");
    serveDrafts([older]);
    server.use(
      http.post(`${api}/planning-sessions/:id/cancellation`, () =>
        problem("internal-error", 500),
      ),
    );
    renderPlans();
    const [only] = await cards();
    await userEvent.click(
      within(only!).getByRole("button", { name: /^Huỷ bản nháp/ }),
    );
    const dialog = await screen.findByRole("dialog");
    await userEvent.click(
      within(dialog).getByRole("button", { name: "Huỷ bản nháp" }),
    );
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "Không huỷ được bản nháp. Hãy thử lại.",
    );
    expect(dialog).toBeVisible();
    await userEvent.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await cards()).toHaveLength(1);
  });

  it("shows the count with the limit notice at 20 drafts", async () => {
    serveSession("member");
    serveDrafts(Array.from({ length: 20 }, (_, index) => draft(index + 1)));
    renderPlans();
    expect(await cards()).toHaveLength(20);
    expect(screen.getByText("20/20 bản nháp đang mở")).toBeVisible();
    expect(
      screen.getByText(
        "Bạn đã mở đủ 20 bản nháp. Hãy lưu hoặc huỷ bớt một bản để lập kế hoạch mới.",
      ),
    ).toBeVisible();
  });

  it("shows the first-use panel for an empty list", async () => {
    serveSession("member");
    serveDrafts([]);
    renderPlans();
    const panel = (
      await screen.findByRole("heading", { name: "Bạn chưa có bản nháp nào" })
    ).parentElement!;
    expect(panel).toHaveTextContent(
      "Lập một kế hoạch cá nhân hoặc cho nhóm của bạn.",
    );
    expect(
      within(panel).getByRole("link", { name: "Lập kế hoạch mới" }),
    ).toHaveAttribute("href", "/plans/new");
    expect(screen.getByText("0/20 bản nháp đang mở")).toBeVisible();
  });

  it("marks the current tab and shows the Saved tab region", async () => {
    serveSession("member");
    serveDrafts([older]);
    server.use(
      http.get(`${api}/schedules`, () =>
        HttpResponse.json({ items: [], nextCursor: null }),
      ),
    );
    renderPlans("/plans?tab=saved", "en");
    const tabs = await screen.findByRole("navigation", { name: "Plans" });
    expect(within(tabs).getByRole("link", { name: "Saved" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(
      within(tabs).getByRole("link", { name: "In progress" }),
    ).not.toHaveAttribute("aria-current");
    expect(
      within(tabs).getByRole("link", { name: "In progress" }),
    ).toHaveAttribute("href", "/plans?tab=drafts");
    expect(await screen.findByRole("region", { name: "Saved" })).toBeVisible();
    expect(screen.queryByRole("list", { name: "In progress" })).toBeNull();
    await userEvent.click(
      within(tabs).getByRole("link", { name: "In progress" }),
    );
    expect(
      await screen.findByRole("list", { name: "In progress" }),
    ).toBeVisible();
    expect(
      within(tabs).getByRole("link", { name: "In progress" }),
    ).toHaveAttribute("aria-current", "page");
  });
});
