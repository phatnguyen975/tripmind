import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  change,
  historyUrl,
  serveHistory,
} from "../../tests/support/agentLimits";
import { api, problem, serveSession } from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

const limit = (scope: "individual" | "group", value: number) => ({
  scope,
  dailyLimit: value,
  defaultLimit: value,
  isDefault: true,
  revision: 1,
  lastChangedAt: null,
});

/** Seven changes: four individual and three group, newest first. */
const changes = [1, 2, 3, 4, 5, 6, 7].map((n) =>
  change(n, n % 2 === 0 ? "group" : "individual"),
);

function renderApp(locale: "vi" | "en" = "en") {
  server.use(
    http.get(`${api}/admin/agent-usage-limits`, () =>
      HttpResponse.json({
        individual: limit("individual", 5),
        group: limit("group", 10),
      }),
    ),
  );
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={["/admin/agent-limits"]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const panel = () => screen.findByRole("region", { name: "Change history" });
const table = () =>
  screen.findByRole("region", { name: "Limit change history table" });
const filter = () => screen.getByRole("combobox", { name: /^Scope/ });
const showMore = () => screen.queryByRole("button", { name: "Show more" });

/** The administrator named by each row, top to bottom. */
async function admins() {
  const rows = within(await table()).getAllByRole("row");
  return rows.slice(1).map((row) => /Admin \d/.exec(row.textContent!)![0]);
}
const named = (...numbers: number[]) => numbers.map((n) => `Admin ${n}`);

async function choose(user: ReturnType<typeof userEvent.setup>, name: string) {
  await user.click(filter());
  await user.click(await screen.findByRole("option", { name }));
}

describe("Admin Agent Mode limit history", () => {
  it("lists changes in response order with scope, change, administrator and time", async () => {
    serveSession("admin");
    const requests = serveHistory(changes.slice(0, 2));
    renderApp();

    const view = within(await table());
    expect(
      view.getAllByRole("columnheader").map((cell) => cell.textContent),
    ).toEqual(["Time", "Scope", "Change", "Administrator"]);
    const [, newest, older] = view.getAllByRole("row");
    for (const part of [
      "09:15 on 20 Dec 2026",
      "Individual",
      "21 → 20",
      "Admin 1",
    ]) {
      expect(newest).toHaveTextContent(part);
    }
    for (const part of ["19 Dec 2026", "Group", "22 → 21", "Admin 2"]) {
      expect(older).toHaveTextContent(part);
    }
    expect(showMore()).not.toBeInTheDocument();
    expect(requests).toEqual([
      {
        scope: null,
        cursor: null,
        limit: "5",
        authorization: "Bearer admin-token",
      },
    ]);
  });

  it("appends the next five with the returned cursor until there is none", async () => {
    serveSession("admin");
    const requests = serveHistory(changes);
    const user = userEvent.setup();
    renderApp();

    expect(await admins()).toEqual(named(1, 2, 3, 4, 5));
    await user.click(showMore()!);

    await within(await table()).findByText("Admin 7");
    expect(await admins()).toEqual(named(1, 2, 3, 4, 5, 6, 7));
    expect(showMore()).not.toBeInTheDocument();
    expect(requests.map(({ scope, cursor }) => [scope, cursor])).toEqual([
      [null, null],
      [null, "c5"],
    ]);
  });

  it("moves focus to the first change that Show more reveals", async () => {
    serveSession("admin");
    serveHistory(
      [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11].map((n) => change(n, "group")),
    );
    const user = userEvent.setup();
    renderApp();
    await table();
    const headerOfRow = async (n: number) =>
      within(within(await table()).getAllByRole("row")[n]!).getByRole(
        "rowheader",
      );

    // With more to come the action stays, and on the last page it goes.
    for (const first of [6, 11]) {
      await user.click(showMore()!);
      await waitFor(async () => expect(await headerOfRow(first)).toHaveFocus());
    }
    expect(showMore()).not.toBeInTheDocument();
  });

  it("moves focus to the table when the last page brings no change", async () => {
    serveSession("admin");
    serveHistory(changes, ({ cursor }) =>
      cursor === null
        ? undefined
        : HttpResponse.json({ items: [], nextCursor: null }),
    );
    const user = userEvent.setup();
    renderApp();
    await table();

    await user.click(showMore()!);

    await waitFor(() => expect(showMore()).not.toBeInTheDocument());
    const region = await table();
    await waitFor(() => expect(region).toHaveFocus());
  });

  it("leaves focus alone if the reader has moved on while more loads", async () => {
    serveSession("admin");
    serveHistory(changes);
    const user = userEvent.setup();
    renderApp();
    await table();
    let release = () => {};
    const gate = new Promise<void>((resolve) => (release = resolve));
    server.use(
      http.get(historyUrl, async () => {
        await gate;
        return HttpResponse.json({
          items: [change(6, "group"), change(7, "individual")],
          nextCursor: null,
        });
      }),
    );

    await user.click(showMore()!);
    const field = screen.getAllByRole("textbox")[0]!;
    await user.click(field);
    release();

    await within(await table()).findByText("Admin 7");
    expect(field).toHaveFocus();
  });

  it("filters by scope from the first page and discards earlier pages", async () => {
    serveSession("admin");
    const many = [1, 2, 3, 4, 5, 6, 7, 8, 9].map((n) =>
      change(n, n <= 6 ? "group" : "individual"),
    );
    const requests = serveHistory(many);
    const user = userEvent.setup();
    renderApp();
    await table();
    await user.click(showMore()!);
    await within(await table()).findByText("Admin 9");

    await choose(user, "Individual");
    await within(await table()).findByText("Admin 7");
    expect(await admins()).toEqual(named(7, 8, 9));
    expect(filter()).toHaveFocus();

    await choose(user, "Group");
    await within(await table()).findByText("Admin 1");
    await user.click(showMore()!);
    await within(await table()).findByText("Admin 6");

    await choose(user, "All");
    await within(await table()).findByText("Admin 1");
    expect(await admins()).toEqual(named(1, 2, 3, 4, 5));
    expect(requests.map(({ scope, cursor }) => [scope, cursor])).toEqual([
      [null, null],
      [null, "c5"],
      ["individual", null],
      ["group", null],
      ["group", "c5"],
      [null, null],
    ]);
  });

  it("offers every scope again when a filter matches nothing", async () => {
    serveSession("admin");
    serveHistory([change(1, "individual")]);
    const user = userEvent.setup();
    renderApp();
    await table();

    await choose(user, "Group");
    const view = within(await panel());
    expect(
      await view.findByText("No changes for this scope yet."),
    ).toBeInTheDocument();
    expect(filter()).toHaveTextContent("Group");

    await user.click(view.getByRole("button", { name: "Show all scopes" }));

    await waitFor(() => expect(filter()).toHaveFocus());
    expect(await admins()).toEqual(named(1));
    expect(filter()).toHaveTextContent("All");
  });

  it("states that both limits use their defaults when nothing was ever changed", async () => {
    serveSession("admin");
    serveHistory([]);
    renderApp();

    const view = within(await panel());
    expect(
      await view.findByText("No changes yet. Both limits use their defaults."),
    ).toBeInTheDocument();
    expect(view.queryByRole("combobox")).not.toBeInTheDocument();
    expect(view.queryByRole("table")).not.toBeInTheDocument();
    expect(view.queryByRole("button")).not.toBeInTheDocument();
  });

  it("offers a retry after a failed read and keeps the limit cards", async () => {
    serveSession("admin");
    let fail = true;
    serveHistory(changes.slice(0, 1), () =>
      fail ? problem("internal-error", 500) : undefined,
    );
    const user = userEvent.setup();
    renderApp();

    const alert = await within(await panel()).findByRole("alert");
    expect(alert).toHaveTextContent("Couldn't load the data. Try again.");
    expect(
      screen.getByRole("region", { name: "Individual runs per account" }),
    ).toBeInTheDocument();

    fail = false;
    await user.click(within(alert).getByRole("button", { name: "Try again" }));

    expect(await admins()).toEqual(named(1));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("keeps the loaded rows when the next page fails and loads it again", async () => {
    serveSession("admin");
    let fail = true;
    serveHistory(changes, ({ cursor }) =>
      cursor !== null && fail ? problem("internal-error", 500) : undefined,
    );
    const user = userEvent.setup();
    renderApp();
    await table();

    await user.click(showMore()!);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Couldn't load the data. Try again.",
    );
    expect(await admins()).toEqual(named(1, 2, 3, 4, 5));

    fail = false;
    await user.click(showMore()!);

    await within(await table()).findByText("Admin 7");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it.each([
    ["access-denied", 403, "Administrator access required"],
    ["unauthenticated", 401, "Sign in to continue"],
  ])(
    "shows the access state for a %s history read",
    async (type, status, name) => {
      serveSession("admin");
      serveHistory([], () => problem(type, status));
      renderApp();

      expect(await screen.findByRole("heading", { name })).toBeInTheDocument();
      expect(
        screen.queryByRole("region", { name: /runs per|history/i }),
      ).not.toBeInTheDocument();
    },
  );

  it("focuses the access state when a later history read is refused", async () => {
    serveSession("admin");
    serveHistory(changes, ({ cursor }) =>
      cursor === null ? undefined : problem("access-denied", 403),
    );
    const user = userEvent.setup();
    renderApp();
    await table();

    await user.click(showMore()!);

    const title = await screen.findByRole("heading", {
      name: "Administrator access required",
    });
    await waitFor(() => expect(title).toHaveFocus());
  });

  it.each([null, "member", "business"] as const)(
    "reads no history for a %s viewer",
    async (role) => {
      serveSession(role);
      const requests = serveHistory(changes);
      renderApp();

      await screen.findByRole("heading", {
        name: role ? "Administrator access required" : "Sign in to continue",
      });
      expect(
        screen.queryByRole("region", { name: "Change history" }),
      ).not.toBeInTheDocument();
      expect(requests).toEqual([]);
    },
  );

  it("speaks Vietnamese", async () => {
    serveSession("admin");
    serveHistory(changes.slice(0, 1));
    renderApp("vi");

    const region = await screen.findByRole("region", {
      name: "Bảng lịch sử thay đổi giới hạn",
    });
    expect(
      screen.getByRole("heading", { level: 2, name: "Lịch sử thay đổi" }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("combobox", { name: /^Phạm vi/ }),
    ).toHaveTextContent("Tất cả");
    const row = within(region).getAllByRole("row")[1];
    expect(row).toHaveTextContent("09:15 ngày 20/12/2026");
    expect(row).toHaveTextContent("Cá nhân");
  });
});
