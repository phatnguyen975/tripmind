import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { serveHistory } from "../../tests/support/agentLimits";
import { api, problem, serveSession } from "../../tests/support/publishing";
import { server } from "../../tests/support/server";

const path = "/admin/agent-limits";

function renderApp(initial = path, locale: "vi" | "en" = "en") {
  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);
  return render(
    <MemoryRouter initialEntries={[initial]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const defaultLimit = (scope: "individual" | "group", value: number) => ({
  scope,
  dailyLimit: value,
  defaultLimit: value,
  isDefault: true,
  revision: 1,
  lastChangedAt: null,
});
const defaults = {
  individual: defaultLimit("individual", 5),
  group: defaultLimit("group", 10),
};

/**
 * Serves the limits read and records each request's access token. The page
 * also reads the history, which stays empty here.
 */
function serveLimits(
  respond: () => Response = () => HttpResponse.json(defaults),
) {
  const requests: (string | null)[] = [];
  serveHistory();
  server.use(
    http.get(`${api}/admin/agent-usage-limits`, ({ request }) => {
      requests.push(request.headers.get("Authorization"));
      return respond();
    }),
  );
  return requests;
}

const card = (name: string) => screen.findByRole("region", { name });
const individualCard = () => card("Individual runs per account");
const groupCard = () => card("Shared runs per group");

const expectNoLimitData = () => {
  expect(
    screen.queryByRole("region", { name: /runs per/i }),
  ).not.toBeInTheDocument();
  expect(screen.queryByText(/revision/i)).not.toBeInTheDocument();
};

describe("Admin Agent Mode limits (/admin/agent-limits)", () => {
  it("opens from the administrator navigation with its title and focused heading", async () => {
    serveSession("admin");
    const requests = serveLimits();
    const user = userEvent.setup();
    renderApp("/credits");

    const link = await screen.findByRole("link", { name: "Agent Mode limits" });
    expect(link).toHaveAttribute("href", path);
    await user.click(link);

    const heading = await screen.findByRole("heading", {
      level: 1,
      name: "Agent Mode limits",
    });
    await individualCard();
    expect(heading).toHaveFocus();
    expect(document.title).toBe("Agent Mode limits · TripMind");
    expect(screen.getByText(/runs reset at 00:00/i)).toBeInTheDocument();
    expect(requests).toEqual(["Bearer admin-token"]);
  });

  it("shows the defaults with their note, revision and success chip", async () => {
    serveSession("admin");
    serveLimits();
    renderApp();

    for (const [region, value] of [
      [await individualCard(), "5"],
      [await groupCard(), "10"],
    ] as const) {
      const view = within(region);
      expect(view.getByText(value)).toBeInTheDocument();
      expect(view.getByText("Default").className).toContain("--success");
      expect(
        view.getByText(`Not changed yet; using the default of ${value}.`, {
          exact: false,
        }),
      ).toHaveTextContent("Revision 1");
    }
  });

  it("shows a changed and a paused limit with the last change time", async () => {
    serveSession("admin");
    serveLimits(() =>
      HttpResponse.json({
        individual: {
          ...defaults.individual,
          dailyLimit: 8,
          isDefault: false,
          revision: 2,
          lastChangedAt: "2026-12-20T02:15:00Z",
        },
        group: {
          ...defaults.group,
          dailyLimit: 0,
          isDefault: false,
          revision: 4,
          lastChangedAt: "2026-12-20T17:00:00Z",
        },
      }),
    );
    renderApp();

    const individual = within(await individualCard());
    expect(individual.getByText("8")).toBeInTheDocument();
    expect(individual.getByText("Changed").className).toContain("--pending");
    expect(individual.getByText(/^Last changed/)).toHaveTextContent(
      "Last changed 09:15 on 20 Dec 2026 · Revision 2",
    );

    const group = within(await groupCard());
    expect(group.getByText("0")).toBeInTheDocument();
    expect(group.getByText("Paused").className).toContain("--error");
    expect(group.getByText(/^Last changed/)).toHaveTextContent(
      "Last changed 00:00 on 21 Dec 2026 · Revision 4",
    );
  });

  it("speaks Vietnamese", async () => {
    serveSession("admin");
    serveLimits();
    renderApp(path, "vi");

    const region = await card("Lượt cá nhân mỗi tài khoản");
    expect(within(region).getByText("Mặc định")).toBeInTheDocument();
    expect(
      within(region).getByText(/đang dùng giá trị mặc định 5\./),
    ).toHaveTextContent("Phiên bản 1");
    expect(
      screen.getByRole("link", { name: "Giới hạn Agent Mode" }),
    ).toHaveAttribute("href", path);
    expect(document.title).toBe("Giới hạn Agent Mode · TripMind");
  });

  it("asks a signed-out visitor to sign in without reading limits", async () => {
    serveSession(null);
    const requests = serveLimits();
    renderApp();

    expect(
      await screen.findByRole("heading", { name: "Sign in to continue" }),
    ).toBeInTheDocument();
    const main = within(screen.getByRole("main"));
    expect(main.getByRole("link", { name: "Sign in" })).toHaveAttribute(
      "href",
      "/signin",
    );
    expect(
      screen.queryByRole("link", { name: "Agent Mode limits" }),
    ).not.toBeInTheDocument();
    expectNoLimitData();
    expect(requests).toEqual([]);
  });

  it.each(["member", "business"] as const)(
    "refuses a %s account without reading limits",
    async (role) => {
      serveSession(role);
      const requests = serveLimits();
      renderApp();

      expect(
        await screen.findByRole("heading", {
          name: "Administrator access required",
        }),
      ).toBeInTheDocument();
      expect(screen.getByRole("link", { name: "Go to plans" })).toHaveAttribute(
        "href",
        "/plans",
      );
      expect(
        screen.queryByRole("link", { name: "Agent Mode limits" }),
      ).not.toBeInTheDocument();
      expectNoLimitData();
      expect(requests).toEqual([]);
    },
  );

  it.each([
    ["access-denied", 403, "Administrator access required"],
    ["unauthenticated", 401, "Sign in to continue"],
  ])("shows the access state for a %s read", async (type, status, name) => {
    serveSession("admin");
    serveLimits(() => problem(type, status));
    // The history read is refused too, so no data is on screen beforehand.
    serveHistory([], () => problem(type, status));
    renderApp();

    expect(await screen.findByRole("heading", { name })).toBeInTheDocument();
    // Nothing was replaced, so the skip link still comes first.
    expect(document.body).toHaveFocus();
    expectNoLimitData();
  });

  it("offers a retry after a failed read", async () => {
    serveSession("admin");
    let fail = true;
    serveLimits(() =>
      fail ? problem("internal-error", 500) : HttpResponse.json(defaults),
    );
    const user = userEvent.setup();
    renderApp();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent("Couldn't load the data. Try again.");
    expectNoLimitData();

    fail = false;
    await user.click(within(alert).getByRole("button", { name: "Try again" }));

    expect(await individualCard()).toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("replaces earlier values with the error when a later read fails", async () => {
    serveSession("admin");
    let fail = false;
    serveLimits(() =>
      fail ? problem("internal-error", 500) : HttpResponse.json(defaults),
    );
    const user = userEvent.setup();
    renderApp();
    await individualCard();

    fail = true;
    await user.click(screen.getByRole("link", { name: "Credits" }));
    await user.click(screen.getByRole("link", { name: "Agent Mode limits" }));

    expect(await screen.findByRole("alert")).toBeInTheDocument();
    expectNoLimitData();
  });
});
