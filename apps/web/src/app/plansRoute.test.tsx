import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import type { ReactNode } from "react";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { useSession } from "@/app/providers/SessionContext";
import {
  api,
  problem,
  serveDrafts,
  serveGroups,
  serveSession,
  type Role,
} from "../../tests/support/plans";
import { server } from "../../tests/support/server";

function renderApp(path: string, extra?: ReactNode) {
  localStorage.clear();
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
        {extra}
      </AppProviders>
    </MemoryRouter>,
  );
}

function SignInAgain() {
  const { applySignedIn, status } = useSession();
  return (
    <button
      disabled={status !== "authenticated"}
      onClick={() =>
        applySignedIn({
          outcome: "signedIn",
          accessToken: "fresh",
          expiresIn: 3600,
          account: {
            id: "member-2",
            role: "member",
            displayName: "Minh",
            avatarUrl: null,
          },
        })
      }
    >
      Sign in again
    </button>
  );
}

const mainNav = () =>
  screen.getByRole("navigation", { name: "Điều hướng chính" });

describe("Plans header link", () => {
  it("follows My places for an active member", async () => {
    serveSession("member");
    serveDrafts([]);
    renderApp("/places");
    const plans = await screen.findByRole("link", { name: "Kế hoạch" });
    expect(plans).toHaveAttribute("href", "/plans");
    const links = Array.from(mainNav().querySelectorAll("a")).map(
      (link) => link.textContent,
    );
    expect(links.indexOf("Kế hoạch")).toBe(
      links.indexOf("Địa điểm của tôi") + 1,
    );
  });

  it.each<Role | null>([null, "business", "administrator"])(
    "is absent for a %s session",
    async (role) => {
      serveSession(role);
      renderApp("/places");
      await screen.findByRole("link", { name: "Khám phá" });
      await waitFor(() =>
        expect(screen.queryByRole("link", { name: "Kế hoạch" })).toBeNull(),
      );
    },
  );
});

describe.each(["/plans", "/plans/new"])("State pages at %s", (path) => {
  it("asks a signed-out visitor to sign in without planning requests", async () => {
    let requested = false;
    serveSession(null);
    server.use(
      http.get(`${api}/planning-sessions`, () => {
        requested = true;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
      http.get(`${api}/groups`, () => {
        requested = true;
        return HttpResponse.json({ items: [], nextCursor: null });
      }),
    );
    renderApp(path);
    expect(
      await screen.findByRole("heading", {
        name: "Hãy đăng nhập để lập kế hoạch",
      }),
    ).toBeVisible();
    expect(screen.getByRole("link", { name: "Đăng nhập" })).toHaveAttribute(
      "href",
      "/signin",
    );
    expect(requested).toBe(false);
  });

  it("shows the ineligible page to a business account", async () => {
    serveSession("business");
    renderApp(path);
    expect(
      await screen.findByRole("heading", {
        name: "Tài khoản này không lập được kế hoạch",
      }),
    ).toBeVisible();
    expect(screen.queryByRole("link", { name: "Kế hoạch" })).toBeNull();
  });

  it("shows the ineligible page after an access denial", async () => {
    serveSession("member");
    server.use(
      http.get(`${api}/planning-sessions`, () => problem("access-denied", 403)),
      http.get(`${api}/groups`, () => problem("access-denied", 403)),
    );
    renderApp(path);
    expect(
      await screen.findByRole("heading", {
        name: "Tài khoản này không lập được kế hoạch",
      }),
    ).toBeVisible();
    expect(screen.queryByRole("link", { name: "Kế hoạch" })).toBeNull();
  });

  it("shows the service error with Try again and loads after a retry", async () => {
    serveSession("member");
    let failures = 1;
    server.use(
      http.get(`${api}/planning-sessions`, () =>
        failures-- > 0
          ? problem("internal-error", 500)
          : HttpResponse.json({ items: [], nextCursor: null }),
      ),
      http.get(`${api}/groups`, () =>
        failures-- > 0
          ? problem("internal-error", 500)
          : HttpResponse.json({ items: [], nextCursor: null }),
      ),
    );
    renderApp(path);
    expect(
      await screen.findByRole("heading", { name: "Không tải được trang" }),
    ).toBeVisible();
    await userEvent.click(screen.getByRole("button", { name: "Thử lại" }));
    await waitFor(() =>
      expect(
        screen.queryByRole("heading", { name: "Không tải được trang" }),
      ).toBeNull(),
    );
    expect(screen.queryByRole("heading", { level: 1 })).toBeVisible();
  });

  it("returns to sign-in after a final 401", async () => {
    serveSession("member");
    server.use(
      http.get(`${api}/planning-sessions`, () =>
        problem("invalid-access-token", 401),
      ),
      http.get(`${api}/groups`, () => problem("invalid-access-token", 401)),
    );
    renderApp(path);
    expect(
      await screen.findByRole("heading", { name: "Đăng nhập" }),
    ).toBeVisible();
  });
});

describe("Plans denial", () => {
  it("hides the link after a mid-session denial until an eligible sign-in", async () => {
    serveSession("member");
    server.use(
      http.get(`${api}/planning-sessions`, ({ request }) =>
        request.headers.get("Authorization") === "Bearer fresh"
          ? HttpResponse.json({ items: [], nextCursor: null })
          : problem("access-denied", 403),
      ),
    );
    serveGroups([]);
    renderApp("/plans", <SignInAgain />);
    expect(
      await screen.findByRole("heading", {
        name: "Tài khoản này không lập được kế hoạch",
      }),
    ).toBeVisible();
    expect(screen.queryByRole("link", { name: "Kế hoạch" })).toBeNull();
    await userEvent.click(
      screen.getByRole("button", { name: "Sign in again" }),
    );
    expect(await screen.findByRole("link", { name: "Kế hoạch" })).toBeVisible();
    expect(
      await screen.findByRole("heading", { name: "Kế hoạch của tôi" }),
    ).toBeVisible();
  });
});

describe("Plans page titles and focus", () => {
  it("keeps focus at the document start on the first load", async () => {
    serveSession("member");
    serveDrafts([]);
    renderApp("/plans");
    await screen.findByRole("heading", { name: "Kế hoạch của tôi" });
    await waitFor(() =>
      expect(document.title).toBe("Kế hoạch của tôi · TripMind"),
    );
    expect(
      screen.getByRole("heading", { name: "Kế hoạch của tôi" }),
    ).not.toHaveFocus();
  });

  it("focuses the heading and sets the title after navigating from the header", async () => {
    serveSession("member");
    serveDrafts([]);
    serveGroups([]);
    renderApp("/places");
    await userEvent.click(
      await screen.findByRole("link", { name: "Kế hoạch" }),
    );
    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: "Kế hoạch của tôi", level: 1 }),
      ).toHaveFocus(),
    );
    expect(document.title).toBe("Kế hoạch của tôi · TripMind");
    await userEvent.click(
      screen.getAllByRole("link", { name: "Lập kế hoạch mới" })[0]!,
    );
    await waitFor(() =>
      expect(
        screen.getByRole("heading", { name: "Lập kế hoạch mới", level: 1 }),
      ).toHaveFocus(),
    );
    expect(document.title).toBe("Lập kế hoạch mới · TripMind");
  });

  it("keeps focus on a tab link when switching tabs", async () => {
    serveSession("member");
    serveDrafts([]);
    serveGroups([]);
    renderApp("/places");
    await userEvent.click(
      await screen.findByRole("link", { name: "Kế hoạch" }),
    );
    const tabs = await screen.findByRole("navigation", { name: "Kế hoạch" });
    const saved = within(tabs).getByRole("link", { name: "Đã lưu" });
    saved.focus();
    await userEvent.keyboard("{Enter}");
    await waitFor(() => expect(saved).toHaveAttribute("aria-current", "page"));
    expect(saved).toHaveFocus();
  });
});
