import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  api,
  groupId,
  problemBody,
  serveGroupService,
} from "../../tests/support/groups";
import { server } from "../../tests/support/server";

function renderPage(options: Parameters<typeof serveGroupService>[0] = {}) {
  const state = serveGroupService({ isOrganizer: false, ...options });
  render(
    <MemoryRouter initialEntries={[`/groups/${groupId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
  return state;
}

const vi = {
  limits: "Giới hạn chi tiêu",
  trip: "Chuyến đi nhóm",
  set: "Đặt giới hạn",
  change: "Đổi giới hạn",
  remove: "Xóa giới hạn của tôi",
  amount: /Số tiền/,
  save: "Lưu",
  error: "Nhập số tiền nguyên từ 1.000 đến 1.000.000.000 ₫.",
};
const nbsp = (text: string) => text.replace(/ ₫/g, " ₫");
const exactText =
  (value: string) => (_content: string, element: Element | null) =>
    element?.textContent === value && element.children.length === 0;

async function openDialog(
  user: ReturnType<typeof userEvent.setup>,
  name: string,
) {
  await user.click(await screen.findByRole("button", { name }));
  return screen.findByRole("dialog");
}

async function saveAmount(
  user: ReturnType<typeof userEvent.setup>,
  dialog: HTMLElement,
  text: string,
) {
  const field = within(dialog).getByRole("textbox", { name: vi.amount });
  await user.clear(field);
  await user.type(field, text);
  await user.click(within(dialog).getByRole("button", { name: vi.save }));
}

function valueOf(card: HTMLElement, label: string) {
  const term = within(card).getByText(label, { selector: "dt" });
  return term.nextElementSibling?.textContent;
}

describe("a member's own cap", () => {
  it("sets then changes the cap and shows the returned limits", async () => {
    const state = renderPage({ othersCapVnd: 800000 });
    const user = userEvent.setup();
    let dialog = await openDialog(user, vi.set);
    await saveAmount(user, dialog, "900,000");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const card = screen.getByRole("region", { name: vi.limits });
    expect(valueOf(card, "Giới hạn cá nhân của bạn")).toBe(nbsp("900.000 ₫"));
    expect(valueOf(card, "Giới hạn chung thấp nhất")).toBe(nbsp("800.000 ₫"));
    expect(screen.getByRole("button", { name: vi.change })).toHaveFocus();
    expect(
      screen.getByRole("heading", { name: "Cuối tuần Sài Gòn" }),
    ).toBeVisible();
    expect(screen.getByRole("heading", { name: "Thành viên" })).toBeVisible();
    await waitFor(() =>
      expect(screen.getByTestId("group-announcer").textContent).toBe(
        nbsp("Đã lưu giới hạn cá nhân 900.000 ₫."),
      ),
    );

    dialog = await openDialog(user, vi.change);
    expect(
      within(dialog).getByRole("textbox", { name: vi.amount }),
    ).toHaveValue("900000");
    await saveAmount(user, dialog, "700.000");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(state.puts).toEqual([
      { personalCapVnd: 900000 },
      { personalCapVnd: 700000 },
    ]);
    expect(valueOf(card, "Giới hạn cá nhân của bạn")).toBe(nbsp("700.000 ₫"));
    expect(valueOf(card, "Giới hạn chung thấp nhất")).toBe(nbsp("700.000 ₫"));
    expect(
      screen.getByText(exactText(nbsp("Đã lưu giới hạn cá nhân 700.000 ₫."))),
    ).toBeVisible();
    await waitFor(() =>
      expect(screen.getByTestId("group-announcer").textContent).toBe(
        nbsp("Đã lưu giới hạn cá nhân 700.000 ₫."),
      ),
    );
  });

  it("removes the cap with null and offers removal only when a cap exists", async () => {
    const state = renderPage({
      othersCapVnd: 600000,
      limits: {
        groupBudgetVnd: null,
        myCapVnd: 700000,
        effectiveCapVnd: 600000,
      },
    });
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.change);
    expect(dialog).toHaveTextContent("không kèm tên bạn");
    await user.click(within(dialog).getByRole("button", { name: vi.remove }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(state.puts).toEqual([{ personalCapVnd: null }]);
    const card = screen.getByRole("region", { name: vi.limits });
    expect(valueOf(card, "Giới hạn cá nhân của bạn")).toBe("Chưa đặt");
    expect(valueOf(card, "Giới hạn chung thấp nhất")).toBe(nbsp("600.000 ₫"));
    expect(screen.getByRole("button", { name: vi.set })).toHaveFocus();
    expect(
      screen.getByText("Đã xóa giới hạn cá nhân của bạn.", { selector: "p" }),
    ).toBeVisible();

    const again = await openDialog(user, vi.set);
    expect(within(again).queryByRole("button", { name: vi.remove })).toBeNull();
  });

  it("sends a cap above the group budget without a warning", async () => {
    const state = renderPage({
      limits: {
        groupBudgetVnd: 2000000,
        myCapVnd: null,
        effectiveCapVnd: null,
      },
    });
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.set);
    await saveAmount(user, dialog, "3,000,000");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(state.puts).toEqual([{ personalCapVnd: 3000000 }]);
    const card = screen.getByRole("region", { name: vi.limits });
    expect(valueOf(card, "Giới hạn cá nhân của bạn")).toBe(nbsp("3.000.000 ₫"));
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows the lowest cap from a fresh participants read, never the member's own", async () => {
    renderPage({ othersCapVnd: 800000 });
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.set);
    await saveAmount(user, dialog, "900000");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const trip = screen.getByRole("region", { name: vi.trip });
    await waitFor(() =>
      expect(trip.textContent).toContain(nbsp("giới hạn chung 800.000 ₫")),
    );
    expect(trip.textContent).not.toContain("900.000");
  });

  it("offers the organizer only their own cap", async () => {
    renderPage({ isOrganizer: true });
    await screen.findByRole("region", { name: vi.limits });
    expect(screen.getAllByRole("button", { name: vi.set })).toHaveLength(1);
    const members = screen.getByRole("heading", { name: "Thành viên" })
      .parentElement as HTMLElement;
    expect(within(members).queryByRole("button")).toBeNull();
  });

  it("shows a 422 under the field and keeps the entry and the cap", async () => {
    renderPage({
      limits: {
        groupBudgetVnd: null,
        myCapVnd: 700000,
        effectiveCapVnd: 700000,
      },
    });
    server.use(
      http.put(`${api}/groups/:id/my-cap`, () =>
        HttpResponse.json(
          problemBody("invalid-input", 422, "/personalCapVnd"),
          {
            status: 422,
          },
        ),
      ),
    );
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.change);
    await saveAmount(user, dialog, "5000000");
    const field = within(dialog).getByRole("textbox", { name: vi.amount });
    expect(await within(dialog).findByText(vi.error)).toBeVisible();
    expect(field).toHaveAttribute("aria-invalid", "true");
    expect(field).toHaveValue("5000000");
    const card = screen.getByRole("region", { name: vi.limits, hidden: true });
    expect(valueOf(card, "Giới hạn cá nhân của bạn")).toBe(nbsp("700.000 ₫"));
  });

  it("keeps the dialog and the entry on a server error", async () => {
    renderPage();
    server.use(
      http.put(`${api}/groups/:id/my-cap`, () =>
        HttpResponse.json(problemBody("internal-error", 500), { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.set);
    await saveAmount(user, dialog, "900000");
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "Hãy thử lại",
    );
    expect(
      within(dialog).getByRole("textbox", { name: vi.amount }),
    ).toHaveValue("900000");
  });

  it("keeps the dialog when removal fails", async () => {
    renderPage({
      limits: {
        groupBudgetVnd: null,
        myCapVnd: 700000,
        effectiveCapVnd: 700000,
      },
    });
    server.use(
      http.put(`${api}/groups/:id/my-cap`, () =>
        HttpResponse.json(problemBody("internal-error", 500), { status: 500 }),
      ),
    );
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.change);
    await user.click(within(dialog).getByRole("button", { name: vi.remove }));
    expect(await within(dialog).findByRole("alert")).toBeVisible();
    expect(screen.getByRole("dialog")).toBeVisible();
  });

  it.each([
    [403, "access-denied", "Tài khoản này không thể sử dụng nhóm."],
    [401, "unauthenticated", "Đăng nhập để xem nhóm của bạn."],
    [404, "group-not-found", "Không tìm thấy nhóm"],
  ])("follows the page handling for a %i", async (status, type, message) => {
    renderPage();
    server.use(
      http.put(`${api}/groups/:id/my-cap`, () =>
        HttpResponse.json(problemBody(type, status), { status }),
      ),
    );
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.set);
    await saveAmount(user, dialog, "900000");
    expect(await screen.findByText(message)).toBeVisible();
    expect(screen.queryByRole("dialog")).toBeNull();
  });
});
