import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { server } from "../../tests/support/server";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";

const BASE_URL = "http://127.0.0.1:8080";

function renderAppAt(initialPath = "/") {
  return render(
    <MemoryRouter initialEntries={[initialPath]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

function expectCreditsFooter() {
  const footer = within(screen.getByRole("contentinfo"));
  expect(footer.getByRole("link", { name: "Ghi công" })).toHaveAttribute(
    "href",
    "/credits",
  );
}

describe("App shell and session restoration", () => {
  it("restores session on load and directs unauthenticated users to /signin", async () => {
    server.use(
      http.post(`${BASE_URL}/accounts/session/renewal`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:renewal-rejected",
            title: "Sign in again",
            status: 401,
            detail: "No active session",
          },
          { status: 401 },
        ),
      ),
    );

    renderAppAt("/account");

    expect(screen.getByText("Đang khôi phục phiên đăng nhập…")).toBeVisible();
    expectCreditsFooter();

    await waitFor(() => {
      expect(
        screen.getByRole("heading", { level: 1, name: /Đăng nhập/i }),
      ).toBeVisible();
    });

    expect(screen.getByRole("banner")).toBeInTheDocument();
    expect(screen.getByRole("main")).toBeInTheDocument();
    expectCreditsFooter();
    expect(
      screen.getByRole("link", { name: "Đến nội dung chính" }),
    ).toHaveAttribute("href", "#main");
  });

  it("restores authenticated session on reload and renders /account", async () => {
    server.use(
      http.post(`${BASE_URL}/accounts/session/renewal`, () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "restored-token",
          expiresIn: 600,
          account: {
            id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
            role: "member",
            displayName: "Linh",
            email: "linh@example.test",
            avatarUrl: null,
          },
        }),
      ),
    );

    renderAppAt("/");

    await waitFor(() => {
      expect(
        screen.getByRole("heading", { level: 1, name: /Tài khoản/i }),
      ).toBeVisible();
    });
    expect(screen.getAllByText("Linh").length).toBeGreaterThanOrEqual(1);
    expectCreditsFooter();
  });

  it("opens the account menu from the avatar with the profile and navigation", async () => {
    server.use(
      http.post(`${BASE_URL}/accounts/session/renewal`, () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "restored-token",
          expiresIn: 600,
          account: {
            id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
            role: "member",
            displayName: "Linh",
            email: "linh@example.test",
            avatarUrl: null,
          },
        }),
      ),
    );

    const user = userEvent.setup();
    renderAppAt("/account");

    await waitFor(() => {
      expect(
        screen.getByRole("heading", { level: 1, name: /Tài khoản/i }),
      ).toBeVisible();
    });

    const trigger = screen.getByRole("button", {
      name: /Menu tài khoản · Linh/i,
    });
    expect(trigger).not.toHaveTextContent("Linh");

    await user.click(trigger);

    const menu = await screen.findByRole("menu");
    expect(within(menu).getByText("Linh")).toBeVisible();
    expect(within(menu).getByText("linh@example.test")).toBeVisible();
    expect(
      within(menu).getByRole("menuitem", { name: "Tài khoản" }),
    ).toHaveAttribute("href", "/account");
    expect(
      within(menu).getByRole("menuitem", { name: "Đăng xuất" }),
    ).toBeVisible();
  });

  it("renders /signin immediately while renewal is pending and preserves input if renewal rejects", async () => {
    let finishRenewal: () => void = () => {};
    let renewalResponded = false;
    const renewalGate = new Promise<void>((resolve) => {
      finishRenewal = resolve;
    });

    server.use(
      http.post(`${BASE_URL}/accounts/session/renewal`, async () => {
        await renewalGate;
        renewalResponded = true;
        return HttpResponse.json(
          {
            type: "urn:tripmind:problem:renewal-rejected",
            title: "Sign in again",
            status: 401,
            detail: "No active session",
          },
          { status: 401 },
        );
      }),
    );

    const user = userEvent.setup();
    renderAppAt("/");

    expect(
      screen.getByRole("heading", { level: 1, name: /Đăng nhập/i }),
    ).toBeVisible();
    expect(
      screen.queryByText("Đang khôi phục phiên đăng nhập…"),
    ).not.toBeInTheDocument();

    const emailInput = screen.getByLabelText(/Email/i);
    await user.type(emailInput, "linh@example.test");

    finishRenewal();

    await waitFor(() => {
      expect(renewalResponded).toBe(true);
    });
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(emailInput).toHaveValue("linh@example.test");
    expect(
      screen.getByRole("heading", { level: 1, name: /Đăng nhập/i }),
    ).toBeVisible();
  });

  it("renders /signin immediately while renewal is pending and redirects once renewal succeeds", async () => {
    let finishRenewal: () => void = () => {};
    const renewalGate = new Promise<void>((resolve) => {
      finishRenewal = resolve;
    });

    server.use(
      http.post(`${BASE_URL}/accounts/session/renewal`, async () => {
        await renewalGate;
        return HttpResponse.json({
          outcome: "signedIn",
          accessToken: "restored-token",
          expiresIn: 600,
          account: {
            id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
            role: "member",
            displayName: "Linh",
            email: "linh@example.test",
            avatarUrl: null,
          },
        });
      }),
      http.get(`${BASE_URL}/accounts/me/interests`, () =>
        HttpResponse.json({ interests: [] }),
      ),
    );

    renderAppAt("/signin");

    expect(
      screen.getByRole("heading", { level: 1, name: /Đăng nhập/i }),
    ).toBeVisible();
    expect(
      screen.queryByText("Đang khôi phục phiên đăng nhập…"),
    ).not.toBeInTheDocument();

    finishRenewal();

    await waitFor(() => {
      expect(
        screen.getByRole("heading", { level: 1, name: /Tài khoản/i }),
      ).toBeVisible();
    });
  });

  it("lets the user sign in while initial renewal is pending and ignores the late rejected renewal", async () => {
    let finishRenewal: () => void = () => {};
    let renewalResponded = false;
    const renewalGate = new Promise<void>((resolve) => {
      finishRenewal = resolve;
    });

    server.use(
      http.post(`${BASE_URL}/accounts/session/renewal`, async () => {
        await renewalGate;
        renewalResponded = true;
        return HttpResponse.json(
          {
            type: "urn:tripmind:problem:renewal-rejected",
            title: "Sign in again",
            status: 401,
            detail: "No active session",
          },
          { status: 401 },
        );
      }),
      http.post(`${BASE_URL}/accounts/session`, () =>
        HttpResponse.json({
          outcome: "signedIn",
          accessToken: "fresh-token",
          expiresIn: 600,
          account: {
            id: "94de09ab-2aa6-470e-a95b-b085983c7ff2",
            role: "member",
            displayName: "Linh",
            email: "linh@example.test",
            avatarUrl: null,
          },
        }),
      ),
      http.get(`${BASE_URL}/accounts/me/interests`, () =>
        HttpResponse.json({ interests: [] }),
      ),
    );

    const user = userEvent.setup();
    renderAppAt("/signin");

    await user.type(screen.getByLabelText(/Email/i), "linh@example.test");
    await user.type(
      screen.getByLabelText(/^Mật khẩu/i, { selector: "input" }),
      "Example1!",
    );
    await user.click(screen.getByRole("button", { name: "Đăng nhập" }));

    await waitFor(() => {
      expect(
        screen.getByRole("heading", { level: 1, name: /Tài khoản/i }),
      ).toBeVisible();
    });

    finishRenewal();

    await waitFor(() => {
      expect(renewalResponded).toBe(true);
    });
    await new Promise((resolve) => setTimeout(resolve, 0));

    expect(
      screen.getByRole("heading", { level: 1, name: /Tài khoản/i }),
    ).toBeVisible();
  });
});
