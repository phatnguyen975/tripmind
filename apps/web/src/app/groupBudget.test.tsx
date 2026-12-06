import { act, render, screen, waitFor, within } from "@testing-library/react";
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
  const state = serveGroupService(options);
  render(
    <MemoryRouter initialEntries={[`/groups/${groupId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
  return state;
}

const exactText =
  (value: string) => (_content: string, element: Element | null) =>
    element?.textContent === value && element.children.length === 0;

const vi = {
  limits: "Giới hạn chi tiêu",
  trip: "Chuyến đi nhóm",
  set: "Đặt ngân sách",
  change: "Đổi ngân sách",
  amount: "Số tiền (₫)",
  save: "Lưu",
  error: "Nhập số tiền nguyên từ 1.000 đến 1.000.000.000 ₫.",
};
const en = {
  limits: "Spending limits",
  trip: "Group trip",
  set: "Set budget",
  change: "Change budget",
  amount: "Amount (₫)",
  save: "Save",
  error: "Enter a whole amount from ₫1,000 to ₫1,000,000,000.",
};

async function openDialog(
  user: ReturnType<typeof userEvent.setup>,
  name: string,
) {
  await user.click(await screen.findByRole("button", { name }));
  return screen.findByRole("dialog");
}

async function enter(
  user: ReturnType<typeof userEvent.setup>,
  dialog: HTMLElement,
  label: string,
  text: string,
) {
  const field = within(dialog).getByRole("textbox", {
    name: new RegExp(label.replace(/[()₫]/g, "\\$&")),
  });
  await user.clear(field);
  if (text) await user.type(field, text);
  return field;
}

describe("setting the group budget", () => {
  it("sets then changes the budget and shows it in both cards", async () => {
    const state = renderPage();
    const user = userEvent.setup();
    let dialog = await openDialog(user, vi.set);
    await enter(user, dialog, vi.amount, "4.000.000");
    expect(within(dialog).getByText(/^= 4\.000\.000\s₫$/)).toBeVisible();
    await user.click(within(dialog).getByRole("button", { name: vi.save }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(state.patches).toEqual([{ groupBudgetVnd: 4000000 }]);
    const limits = screen.getByRole("region", { name: vi.limits });
    expect(
      within(limits).getByText(exactText("4.000.000\u00a0₫")),
    ).toBeVisible();
    const trip = screen.getByRole("region", { name: vi.trip });
    await waitFor(() =>
      expect(trip.textContent).toContain("ngân sách 4.000.000 ₫"),
    );
    expect(screen.getByRole("button", { name: vi.change })).toHaveFocus();
    expect(
      screen.getByText(exactText("Đã lưu ngân sách nhóm 4.000.000\u00a0₫.")),
    ).toBeVisible();
    await waitFor(() =>
      expect(screen.getByTestId("group-announcer")).toHaveTextContent(
        "Đã lưu ngân sách nhóm 4.000.000",
      ),
    );

    dialog = await openDialog(user, vi.change);
    await enter(user, dialog, vi.amount, "3,500,000");
    await user.click(within(dialog).getByRole("button", { name: vi.save }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(state.patches).toEqual([
      { groupBudgetVnd: 4000000 },
      { groupBudgetVnd: 3500000 },
    ]);
  });

  it("confirms in English and moves nothing but the announcement", async () => {
    const state = renderPage({ locale: "en" });
    const user = userEvent.setup();
    const dialog = await openDialog(user, en.set);
    await enter(user, dialog, en.amount, "3,500,000");
    expect(within(dialog).getByText("= ₫3,500,000")).toBeVisible();
    await user.click(within(dialog).getByRole("button", { name: en.save }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(state.patches).toEqual([{ groupBudgetVnd: 3500000 }]);
    expect(
      screen.getByText("Saved the group budget of ₫3,500,000.", {
        selector: "p",
      }),
    ).toBeVisible();
    expect(screen.getByRole("button", { name: en.change })).toHaveFocus();
    const trip = screen.getByRole("region", { name: en.trip });
    await waitFor(() =>
      expect(trip.textContent).toContain("budget ₫3,500,000"),
    );
  });

  it("describes the dialog for assistive technology", async () => {
    renderPage();
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.set);
    expect(within(dialog).getByRole("heading", { name: vi.set })).toBeVisible();
    expect(within(dialog).getByRole("button", { name: "Đóng" })).toBeVisible();
    const field = within(dialog).getByRole("textbox", { name: /Số tiền/ });
    expect(field).toHaveFocus();
    expect(field).toHaveAttribute("inputmode", "numeric");
    expect(field).toBeRequired();
    expect(dialog).toHaveTextContent("không thể xóa");
    expect(within(dialog).queryByRole("button", { name: /xóa/i })).toBeNull();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(screen.getByRole("button", { name: vi.set })).toHaveFocus();
  });

  it.each([
    ["vi", vi],
    ["en", en],
  ] as const)(
    "rejects invalid entries in %s without a request",
    async (locale, copy) => {
      const state = renderPage({ locale });
      const user = userEvent.setup();
      const dialog = await openDialog(user, copy.set);
      for (const entry of [
        "999",
        "0",
        "-5,000",
        "1,500.5",
        "1.5",
        "12,34",
        "1,000.000",
        "1,000,000,001",
      ]) {
        const field = await enter(user, dialog, copy.amount, entry);
        await user.click(
          within(dialog).getByRole("button", { name: copy.save }),
        );
        expect(await within(dialog).findByText(copy.error)).toBeVisible();
        expect(field).toHaveAttribute("aria-invalid", "true");
        expect(field.getAttribute("aria-describedby")).toContain(
          within(dialog).getByText(copy.error).id,
        );
        expect(field).toHaveValue(entry);
      }
      expect(state.patches).toEqual([]);
    },
  );

  it.each([
    ["1000", 1000],
    ["1,000", 1000],
    ["1.000", 1000],
    ["1 000 000 000", 1000000000],
    ["1,000,000,000", 1000000000],
    ["4.000.000 ₫", 4000000],
  ])("accepts %j and sends %i", async (entry, amount) => {
    const state = renderPage({ locale: "en" });
    const user = userEvent.setup();
    const dialog = await openDialog(user, en.set);
    await enter(user, dialog, en.amount, entry);
    expect(within(dialog).getByText(/^= ₫/)).toBeVisible();
    await user.click(within(dialog).getByRole("button", { name: en.save }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(state.patches).toEqual([{ groupBudgetVnd: amount }]);
  });

  it("shows a 422 under the field and keeps the entry and the budget", async () => {
    renderPage({
      limits: {
        groupBudgetVnd: 2000000,
        myCapVnd: null,
        effectiveCapVnd: null,
      },
    });
    server.use(
      http.patch(`${api}/groups/:id`, () =>
        HttpResponse.json(
          problemBody("invalid-input", 422, "/groupBudgetVnd"),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.change);
    const field = await enter(user, dialog, vi.amount, "5000000");
    await user.click(within(dialog).getByRole("button", { name: vi.save }));
    expect(await within(dialog).findByText(vi.error)).toBeVisible();
    expect(field).toHaveAttribute("aria-invalid", "true");
    expect(field).toHaveValue("5000000");
    expect(
      within(
        screen.getByRole("region", { name: vi.limits, hidden: true }),
      ).getByText(exactText("2.000.000\u00a0₫")),
    ).toBeVisible();
  });

  it("keeps the dialog and the entry on a server error and saves on a second try", async () => {
    const state = renderPage();
    let fail = true;
    server.use(
      http.patch(`${api}/groups/:id`, async ({ request }) => {
        const body = (await request.json()) as { groupBudgetVnd: number };
        if (fail)
          return HttpResponse.json(problemBody("internal-error", 500), {
            status: 500,
          });
        state.patches.push(body);
        return HttpResponse.json({});
      }),
    );
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.set);
    const field = await enter(user, dialog, vi.amount, "4000000");
    await user.click(within(dialog).getByRole("button", { name: vi.save }));
    expect(await within(dialog).findByRole("alert")).toHaveTextContent(
      "Hãy thử lại",
    );
    expect(field).toHaveValue("4000000");
    expect(screen.getByRole("dialog")).toBeVisible();
    fail = false;
    state.patches.length = 0;
    server.use(
      http.patch(`${api}/groups/:id`, async ({ request }) => {
        state.patches.push(await request.json());
        return HttpResponse.json({
          ...(await groupJson()),
          limits: {
            groupBudgetVnd: 4000000,
            myCapVnd: null,
            effectiveCapVnd: null,
          },
        });
      }),
    );
    await user.click(within(dialog).getByRole("button", { name: vi.save }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(state.patches).toEqual([{ groupBudgetVnd: 4000000 }]);
  });

  it("prefills the current budget, offers no removal and never sends null", async () => {
    const state = renderPage({
      limits: {
        groupBudgetVnd: 4000000,
        myCapVnd: null,
        effectiveCapVnd: null,
      },
    });
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.change);
    const field = within(dialog).getByRole("textbox", { name: /Số tiền/ });
    expect(field).toHaveValue("4000000");
    expect(
      within(dialog).queryByRole("button", { name: /xóa|remove/i }),
    ).toBeNull();
    await user.clear(field);
    await user.click(within(dialog).getByRole("button", { name: vi.save }));
    expect(await within(dialog).findByText(vi.error)).toBeVisible();
    expect(state.patches).toEqual([]);
  });

  it("saves the unchanged prefilled amount", async () => {
    const state = renderPage({
      limits: {
        groupBudgetVnd: 4000000,
        myCapVnd: null,
        effectiveCapVnd: null,
      },
    });
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.change);
    await user.click(within(dialog).getByRole("button", { name: vi.save }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(state.patches).toEqual([{ groupBudgetVnd: 4000000 }]);
  });

  it("gives other members the value but no budget control", async () => {
    renderPage({
      isOrganizer: false,
      limits: {
        groupBudgetVnd: 4000000,
        myCapVnd: null,
        effectiveCapVnd: null,
      },
    });
    const limits = await screen.findByRole("region", { name: vi.limits });
    expect(
      within(limits).getByText(exactText("4.000.000\u00a0₫")),
    ).toBeVisible();
    expect(screen.queryByRole("button", { name: vi.set })).toBeNull();
    expect(screen.queryByRole("button", { name: vi.change })).toBeNull();
  });

  it("explains organizer-required, closes the dialog and reads the group again", async () => {
    const state = renderPage({
      limits: {
        groupBudgetVnd: 2000000,
        myCapVnd: null,
        effectiveCapVnd: null,
      },
    });
    server.use(
      http.patch(`${api}/groups/:id`, () =>
        HttpResponse.json(problemBody("organizer-required", 403), {
          status: 403,
        }),
      ),
    );
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.change);
    await enter(user, dialog, vi.amount, "5000000");
    const reads = state.reads;
    await user.click(within(dialog).getByRole("button", { name: vi.save }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(
      await screen.findByText(
        "Chỉ người tổ chức mới có thể thay đổi ngân sách nhóm.",
        { selector: "p" },
      ),
    ).toBeVisible();
    await waitFor(() => expect(state.reads).toBeGreaterThan(reads));
    expect(
      within(screen.getByRole("region", { name: vi.limits })).getByText(
        exactText("2.000.000\u00a0₫"),
      ),
    ).toBeVisible();
  });

  it.each([
    [403, "access-denied", "Tài khoản này không thể sử dụng nhóm."],
    [401, "unauthenticated", "Đăng nhập để xem nhóm của bạn."],
    [404, "group-not-found", "Không tìm thấy nhóm"],
  ])(
    "follows the page handling for a %i from the save",
    async (status, type, message) => {
      renderPage();
      server.use(
        http.patch(`${api}/groups/:id`, () =>
          HttpResponse.json(problemBody(type, status), { status }),
        ),
      );
      const user = userEvent.setup();
      const dialog = await openDialog(user, vi.set);
      await enter(user, dialog, vi.amount, "4000000");
      await user.click(within(dialog).getByRole("button", { name: vi.save }));
      expect(await screen.findByText(message)).toBeVisible();
      expect(screen.queryByRole("dialog")).toBeNull();
    },
  );

  it("reports a failure that returns after the dialog was closed", async () => {
    renderPage();
    let release = () => {};
    let markStarted = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    const started = new Promise<void>((resolve) => {
      markStarted = resolve;
    });
    server.use(
      http.patch(`${api}/groups/:id`, async () => {
        markStarted();
        await pending;
        return HttpResponse.json(problemBody("internal-error", 500), {
          status: 500,
        });
      }),
    );
    const user = userEvent.setup();
    const dialog = await openDialog(user, vi.set);
    await enter(user, dialog, vi.amount, "4000000");
    await user.click(within(dialog).getByRole("button", { name: vi.save }));
    await started;
    await user.click(within(dialog).getByRole("button", { name: "Hủy" }));
    await act(async () => {
      release();
    });
    expect(
      await screen.findByText("Không thể lưu số tiền. Hãy thử lại.", {
        selector: "p",
      }),
    ).toBeVisible();
  });
});

async function groupJson() {
  const { groupDetails } = await import("../../tests/support/groups");
  return groupDetails();
}
