import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  change,
  serveHistory,
  serveLimitChange,
  type ChangeRequest,
} from "../../tests/support/agentLimits";
import { api, problem, serveSession } from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

type Scope = "individual" | "group";

const stored = (
  scope: Scope,
  dailyLimit: number,
  revision = 1,
  isDefault = true,
) => ({
  scope,
  dailyLimit,
  defaultLimit: scope === "individual" ? 5 : 10,
  isDefault,
  revision,
  lastChangedAt: isDefault ? null : "2026-12-20T02:15:00Z",
});

/** The server's answer to a change that was applied. */
const applied = ({ scope, body }: ChangeRequest) =>
  HttpResponse.json(
    stored(scope as Scope, body.dailyLimit, body.revision + 1, false),
  );

const stale = (current: ReturnType<typeof stored>) =>
  problem("agent-usage-limit-revision-stale", 409, { currentLimit: current });

/**
 * Opens the page with both limits at their defaults, unless `group` says
 * otherwise. A change that `respond` applies appears at the top of the
 * history, as on the server.
 */
function openPage(
  respond: (request: ChangeRequest) => Response | Promise<Response> = applied,
  locale: "vi" | "en" = "en",
  { group = stored("group", 10) } = {},
) {
  const changes = [change(1, "group")];
  const history = serveHistory(changes);
  server.use(
    http.get(`${api}/admin/agent-usage-limits`, () =>
      HttpResponse.json({
        individual: stored("individual", 5),
        group,
      }),
    ),
  );
  const saves = serveLimitChange(async (request) => {
    const response = await respond(request);
    if (response.ok) {
      const saved = (await response.clone().json()) as { revision: number };
      if (saved.revision > request.body.revision) {
        changes.unshift({
          ...change(0, request.scope as Scope),
          previousLimit: request.scope === "group" ? group.dailyLimit : 5,
          newLimit: request.body.dailyLimit,
        });
      }
    }
    return response;
  });
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  render(
    <MemoryRouter initialEntries={["/admin/agent-limits"]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
  return { saves, history, user: userEvent.setup() };
}

async function card(name = "Individual runs per account") {
  const region = await screen.findByRole("region", { name });
  const view = within(region);
  return {
    view,
    field: view.getByRole("textbox", { name: "Runs per day" }),
    save: () => view.getByRole("button", { name: /^(Save|Saving)/ }),
  };
}

type User = ReturnType<typeof userEvent.setup>;

async function enter(user: User, field: HTMLElement, entry: string) {
  await user.clear(field);
  if (entry) await user.type(field, entry);
}

const historyTable = () =>
  screen.findByRole("region", { name: "Limit change history table" });

describe("Admin Agent Mode limit changes", () => {
  it("labels the field with its rule and offers a save per scope", async () => {
    serveSession("admin");
    openPage();

    for (const [name, value, button] of [
      ["Individual runs per account", "5", "Save individual runs"],
      ["Shared runs per group", "10", "Save group runs"],
    ] as const) {
      const { view, field } = await card(name);
      expect(field).toHaveValue(value);
      expect(field).toHaveAttribute("inputmode", "numeric");
      expect(field).not.toHaveAttribute("aria-invalid");
      expect(field).toHaveAccessibleDescription(
        "A whole number from 0 to 100. Set 0 to pause new runs.",
      );
      expect(view.getByRole("button", { name: button })).toBeInTheDocument();
    }
  });

  it.each([
    ["", "Enter the runs per day."],
    ["abc", "Enter a whole number from 0 to 100."],
    ["2.5", "Enter a whole number from 0 to 100."],
    ["-1", "Enter a whole number from 0 to 100."],
    ["101", "Enter a whole number from 0 to 100."],
  ])("refuses the entry %o in place", async (entry, message) => {
    serveSession("admin");
    const { saves, user } = openPage();
    const { view, field, save } = await card();

    await enter(user, field, entry);
    await user.click(save());

    expect(view.getByText(message)).toBeInTheDocument();
    expect(field).toHaveAttribute("aria-invalid", "true");
    expect(field).toHaveAccessibleDescription(new RegExp(message));
    expect(field).toHaveValue(entry);
    expect(field).toHaveFocus();
    expect(saves).toEqual([]);
  });

  it("treats the server's rejection of the value like a local one", async () => {
    serveSession("admin");
    const { saves, user } = openPage(() =>
      problem("invalid-input", 422, {
        errors: [{ pointer: "/dailyLimit", code: "invalid", message: "No" }],
      }),
    );
    const { view, field, save } = await card();

    await enter(user, field, "8");
    await user.click(save());

    expect(
      await view.findByText("Enter a whole number from 0 to 100."),
    ).toBeInTheDocument();
    expect(field).toHaveAttribute("aria-invalid", "true");
    expect(field).toHaveValue("8");
    expect(field).toHaveFocus();
    expect(saves).toHaveLength(1);
  });

  it("saves on Enter, reports the change and updates the card and history", async () => {
    serveSession("admin");
    const { saves, user } = openPage();
    const { view, field } = await card();
    await historyTable();

    await enter(user, field, "8");
    await user.keyboard("{Enter}");

    const status = view.getByRole("status");
    await waitFor(() =>
      expect(status).toHaveTextContent(
        "Saved: 5 → 8. It applies to the next starts immediately.",
      ),
    );
    expect(status).toHaveFocus();
    expect(saves).toEqual([
      {
        scope: "individual",
        body: { dailyLimit: 8, revision: 1 },
        authorization: "Bearer admin-token",
      },
    ]);
    expect(view.getByText("8", { selector: "strong" })).toBeInTheDocument();
    expect(view.getByText("Changed")).toBeInTheDocument();
    expect(view.getByText(/^Last changed/)).toHaveTextContent("Revision 2");
    expect(field).toHaveValue("8");
    await waitFor(async () => {
      const [, newest] = within(await historyTable()).getAllByRole("row");
      expect(newest).toHaveTextContent("5 → 8");
    });
  });

  it("shows Saving… and ignores repeat submissions while pending", async () => {
    serveSession("admin");
    let release = () => {};
    const gate = new Promise<void>((resolve) => (release = resolve));
    const { saves, user } = openPage(async (request) => {
      await gate;
      return applied(request);
    });
    const { view, field, save } = await card();

    await enter(user, field, "8");
    await user.keyboard("{Enter}");

    await waitFor(() => expect(save()).toHaveTextContent("Saving…"));
    expect(save()).toHaveAttribute("aria-disabled", "true");
    await user.keyboard("{Enter}");
    await user.click(save());
    release();

    await waitFor(() =>
      expect(view.getByRole("status")).toHaveTextContent("Saved: 5 → 8."),
    );
    expect(saves).toHaveLength(1);
    expect(save()).toHaveTextContent("Save individual runs");
    expect(save()).not.toHaveAttribute("aria-disabled");
  });

  it("reports that nothing was recorded for the current value", async () => {
    serveSession("admin");
    const { saves, history, user } = openPage(() =>
      HttpResponse.json(stored("individual", 5)),
    );
    const { view, save } = await card();
    await historyTable();

    await user.click(save());

    const status = view.getByRole("status");
    await waitFor(() =>
      expect(status).toHaveTextContent(
        "Individual is still 5. No change was recorded.",
      ),
    );
    expect(status).toHaveFocus();
    expect(saves).toHaveLength(1);
    expect(history).toHaveLength(1);
  });

  it("alerts a stale revision, refreshes the card and keeps the entry", async () => {
    serveSession("admin");
    let first = true;
    const { saves, history, user } = openPage((request) => {
      if (!first) return applied(request);
      first = false;
      return stale(stored("individual", 7, 3, false));
    });
    const { view, field, save } = await card();
    await historyTable();

    await enter(user, field, "9");
    await user.click(save());

    const alert = await view.findByRole("alert");
    expect(alert).toHaveTextContent(
      "The individual limit was just changed elsewhere: it is now 7 (revision 3). Your entry is kept; review it and save again if you still want to change it.",
    );
    expect(alert).toHaveFocus();
    expect(view.getByText("7", { selector: "strong" })).toBeInTheDocument();
    expect(view.getByText(/^Last changed/)).toHaveTextContent("Revision 3");
    expect(field).toHaveValue("9");
    await waitFor(() => expect(history).toHaveLength(2));

    await user.click(save());

    await waitFor(() =>
      expect(view.getByRole("status")).toHaveTextContent("Saved: 7 → 9."),
    );
    expect(view.queryByRole("alert")).not.toBeInTheDocument();
    expect(saves[1]!.body).toEqual({ dailyLimit: 9, revision: 3 });
  });

  it("shows no alert when the stale value already equals the entry", async () => {
    serveSession("admin");
    const { history, user } = openPage(() =>
      stale(stored("individual", 8, 2, false)),
    );
    const { view, field, save } = await card();
    await historyTable();

    await enter(user, field, "8");
    await user.click(save());

    const status = view.getByRole("status");
    await waitFor(() =>
      expect(status).toHaveTextContent("The individual limit is already 8."),
    );
    expect(status).toHaveFocus();
    expect(view.queryByRole("alert")).not.toBeInTheDocument();
    expect(view.getByText("8", { selector: "strong" })).toBeInTheDocument();
    expect(view.getByText(/^Last changed/)).toHaveTextContent("Revision 2");
    await waitFor(() => expect(history).toHaveLength(2));
  });

  it("keeps the entry and alerts when the save fails", async () => {
    serveSession("admin");
    const { user } = openPage(() => problem("internal-error", 500));
    const { view, field, save } = await card();

    await enter(user, field, "8");
    await user.click(save());

    const alert = await view.findByRole("alert");
    expect(alert).toHaveTextContent(
      "Couldn't save. Your entry is kept; try again.",
    );
    expect(alert).toHaveFocus();
    expect(field).toHaveValue("8");
    expect(view.getByText("5", { selector: "strong" })).toBeInTheDocument();
  });

  it("changes the group limit through its own card", async () => {
    serveSession("admin");
    const { saves, user } = openPage();
    const individual = await card();
    const group = await card("Shared runs per group");

    await enter(user, group.field, "12");
    await user.click(group.save());

    await waitFor(() =>
      expect(group.view.getByRole("status")).toHaveTextContent(
        "Saved: 10 → 12.",
      ),
    );
    expect(saves[0]!.scope).toBe("group");
    expect(individual.view.getByRole("status")).toBeEmptyDOMElement();
    expect(individual.field).toHaveValue("5");
  });

  it("keeps the saved value when a slower earlier read returns after it", async () => {
    serveSession("admin");
    const { user } = openPage();
    await card();
    // The read made on coming back still answers with the old values.
    let release = () => {};
    const gate = new Promise<void>((resolve) => (release = resolve));
    let asked = false;
    let answered = false;
    server.use(
      http.get(`${api}/admin/agent-usage-limits`, async () => {
        asked = true;
        await gate;
        answered = true;
        return HttpResponse.json({
          individual: stored("individual", 5),
          group: stored("group", 10),
        });
      }),
    );
    await user.click(screen.getByRole("link", { name: "Credits" }));
    await user.click(screen.getByRole("link", { name: "Agent Mode limits" }));
    const { view, field } = await card();
    await waitFor(() => expect(asked).toBe(true));

    await enter(user, field, "8");
    await user.keyboard("{Enter}");
    await waitFor(() =>
      expect(view.getByRole("status")).toHaveTextContent("Saved: 5 → 8."),
    );
    release();
    await waitFor(() => expect(answered).toBe(true));
    // Time for the page to take the answer in, if it were going to.
    await new Promise((resolve) => setTimeout(resolve, 100));

    expect(field).toHaveValue("8");
    expect(view.getByText(/^Last changed/)).toHaveTextContent("Revision 2");
  });

  it.each([
    ["access-denied", 403, "Administrator access required"],
    ["unauthenticated", 401, "Sign in to continue"],
  ])("shows the access state for a %s save", async (type, status, heading) => {
    serveSession("admin");
    const { user } = openPage(() => problem(type, status));
    const { field, save } = await card();

    await enter(user, field, "8");
    await user.click(save());

    const title = await screen.findByRole("heading", { name: heading });
    await waitFor(() => expect(title).toHaveFocus());
    expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  });

  it("focuses the sign-in state when a save finds the session ended", async () => {
    serveSession("admin");
    const { user } = openPage(() => problem("unauthenticated", 401));
    const { field, save } = await card();
    // Renewal is refused from now on, so the session is lost.
    serveSession(null);

    await enter(user, field, "8");
    await user.click(save());

    const title = await screen.findByRole("heading", {
      name: "Sign in to continue",
    });
    await waitFor(() => expect(title).toHaveFocus());
  });

  it("speaks Vietnamese", async () => {
    serveSession("admin");
    const { user } = openPage(applied, "vi");
    const view = within(
      await screen.findByRole("region", {
        name: "Lượt cá nhân mỗi tài khoản",
      }),
    );
    const field = view.getByRole("textbox", { name: "Số lượt mỗi ngày" });

    await enter(user, field, "8");
    await user.click(view.getByRole("button", { name: "Lưu lượt cá nhân" }));

    await waitFor(() =>
      expect(view.getByRole("status")).toHaveTextContent(
        "Đã lưu: 5 → 8. Áp dụng ngay cho các lượt bắt đầu tiếp theo.",
      ),
    );
  });
});

/** Types 0 into a card and saves, which asks for confirmation. */
async function saveZero(user: User, name = "Shared runs per group") {
  const target = await card(name);
  await enter(user, target.field, "0");
  await user.click(target.save());
  return target;
}

const dialog = () => screen.findByRole("dialog");
const noDialog = () =>
  waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());

describe("Admin Agent Mode pause confirmation", () => {
  it.each([
    [
      "Individual runs per account",
      "Pause individual Agent Mode runs?",
      "From now on, every new individual Agent Mode run is refused until you set a value above 0. Runs already started continue and Manual Mode stays available. Group runs are not affected.",
      "Pause individual runs",
    ],
    [
      "Shared runs per group",
      "Pause group Agent Mode runs?",
      "From now on, every new group Agent Mode run is refused until you set a value above 0. Runs already started continue and Manual Mode stays available. Individual runs are not affected.",
      "Pause group runs",
    ],
  ])(
    "asks before pausing %s and sends nothing yet",
    async (name, title, body, confirm) => {
      serveSession("admin");
      const { saves, user } = openPage();
      await saveZero(user, name);

      const modal = within(await dialog());
      expect(await dialog()).toHaveAccessibleName(title);
      expect(await dialog()).toHaveAccessibleDescription(body);
      expect(modal.getByRole("button", { name: "Cancel" })).toHaveFocus();
      expect(modal.getByRole("button", { name: "Close" })).toBeInTheDocument();
      expect(modal.getByRole("button", { name: confirm }).className).toContain(
        "--error",
      );
      expect(saves).toEqual([]);
    },
  );

  it.each(["Cancel", "Close", "Escape"])(
    "keeps the value after %s and returns focus to the save action",
    async (way) => {
      serveSession("admin");
      const { saves, user } = openPage();
      const { view, field, save } = await saveZero(user);
      const modal = within(await dialog());

      if (way === "Escape") await user.keyboard("{Escape}");
      else await user.click(modal.getByRole("button", { name: way }));

      await noDialog();
      await waitFor(() => expect(save()).toHaveFocus());
      expect(view.getByText("10", { selector: "strong" })).toBeInTheDocument();
      expect(field).toHaveValue("0");
      expect(view.getByRole("status")).toBeEmptyDOMElement();
      expect(saves).toEqual([]);
    },
  );

  it("saves 0 on confirmation and shows the scope paused", async () => {
    serveSession("admin");
    const { saves, user } = openPage();
    await historyTable();
    const { view } = await saveZero(user);

    await user.click(
      within(await dialog()).getByRole("button", { name: "Pause group runs" }),
    );

    const status = view.getByRole("status");
    await waitFor(() => expect(status).toHaveTextContent("Saved: 10 → 0."));
    expect(status).toHaveFocus();
    await noDialog();
    expect(saves).toEqual([
      {
        scope: "group",
        body: { dailyLimit: 0, revision: 1 },
        authorization: "Bearer admin-token",
      },
    ]);
    expect(view.getByText("Paused")).toBeInTheDocument();
    expect(view.getByText("0", { selector: "strong" })).toBeInTheDocument();
    await waitFor(async () => {
      const [, newest] = within(await historyTable()).getAllByRole("row");
      expect(newest).toHaveTextContent("10 → 0");
    });
  });

  it("asks nothing when the scope is already paused", async () => {
    serveSession("admin");
    const paused = stored("group", 0, 2, false);
    const { saves, user } = openPage(() => HttpResponse.json(paused), "en", {
      group: paused,
    });
    const { view, save } = await card("Shared runs per group");

    await user.click(save());

    await waitFor(() =>
      expect(view.getByRole("status")).toHaveTextContent(
        "Group is still 0. No change was recorded.",
      ),
    );
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(saves).toHaveLength(1);
  });

  it("alerts a stale revision after confirmation and asks again", async () => {
    serveSession("admin");
    const { saves, user } = openPage(() =>
      stale(stored("group", 12, 3, false)),
    );
    const { view, field, save } = await saveZero(user);

    await user.click(
      within(await dialog()).getByRole("button", { name: "Pause group runs" }),
    );

    const alert = await view.findByRole("alert");
    expect(alert).toHaveTextContent("it is now 12 (revision 3)");
    expect(alert).toHaveFocus();
    expect(field).toHaveValue("0");

    await user.click(save());

    expect(await dialog()).toBeInTheDocument();
    expect(saves).toHaveLength(1);
  });

  it("keeps the entry and alerts when pausing fails", async () => {
    serveSession("admin");
    const { user } = openPage(() => problem("internal-error", 500));
    const { view, field } = await saveZero(user);

    await user.click(
      within(await dialog()).getByRole("button", { name: "Pause group runs" }),
    );

    const alert = await view.findByRole("alert");
    expect(alert).toHaveTextContent(
      "Couldn't save. Your entry is kept; try again.",
    );
    expect(alert).toHaveFocus();
    expect(field).toHaveValue("0");
    expect(view.getByText("10", { selector: "strong" })).toBeInTheDocument();
  });

  it("asks in Vietnamese", async () => {
    serveSession("admin");
    const { user } = openPage(applied, "vi");
    const view = within(
      await screen.findByRole("region", { name: "Lượt dùng chung mỗi nhóm" }),
    );

    await enter(
      user,
      view.getByRole("textbox", { name: "Số lượt mỗi ngày" }),
      "0",
    );
    await user.click(view.getByRole("button", { name: "Lưu lượt nhóm" }));

    const modal = within(await dialog());
    expect(await dialog()).toHaveAccessibleName(
      "Tạm khoá lượt Agent Mode nhóm?",
    );
    for (const name of ["Huỷ", "Đóng", "Tạm khoá lượt nhóm"]) {
      expect(modal.getByRole("button", { name })).toBeInTheDocument();
    }
  });
});
