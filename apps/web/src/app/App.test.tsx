import { render, screen, waitFor } from "@testing-library/react";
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

    await waitFor(() => {
      expect(
        screen.getByRole("heading", { level: 1, name: /Đăng nhập/i }),
      ).toBeVisible();
    });

    expect(screen.getByRole("banner")).toBeInTheDocument();
    expect(screen.getByRole("main")).toBeInTheDocument();
    expect(screen.getByRole("contentinfo")).toBeInTheDocument();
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
  });
});
