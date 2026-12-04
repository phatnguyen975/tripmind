import { render, screen, waitFor } from "@testing-library/react";
import { http, HttpResponse } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it } from "vitest";
import { server } from "../../../tests/support/server";
import { AppShell } from "@/app/layouts/AppShell";
import { AppProviders } from "@/app/providers/AppProviders";

function renderShellAt(path: string, locale?: "en") {
  localStorage.clear();
  if (locale) localStorage.setItem("tripmind-locale", locale);
  server.use(
    http.post("http://127.0.0.1:8080/accounts/session/renewal", () =>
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
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <Routes>
          <Route element={<AppShell />}>
            <Route path="/places" element={<p>Discover stub</p>} />
            <Route path="/places/:placeId" element={<p>Details stub</p>} />
            <Route path="/signin" element={<p>Sign in stub</p>} />
          </Route>
        </Routes>
      </AppProviders>
    </MemoryRouter>,
  );
}

describe("Shared header Discover link (T04.2-A)", () => {
  it("is available to a visitor without a session and marks /places as current", async () => {
    renderShellAt("/places");

    const nav = screen.getByRole("navigation", { name: "Điều hướng chính" });
    const link = await screen.findByRole("link", { name: "Khám phá" });
    expect(nav).toContainElement(link);
    expect(link).toHaveAttribute("href", "/places");
    expect(link).toHaveAttribute("aria-current", "page");
    await waitFor(() =>
      expect(screen.getByText("Discover stub")).toBeVisible(),
    );
  });

  it("marks /places/{placeId} as current", () => {
    renderShellAt("/places/p001");

    expect(screen.getByRole("link", { name: "Khám phá" })).toHaveAttribute(
      "aria-current",
      "page",
    );
  });

  it("is not current on other pages and is localized in English", () => {
    renderShellAt("/signin", "en");

    const link = screen.getByRole("link", { name: "Discover" });
    expect(link).not.toHaveAttribute("aria-current");
    expect(
      screen.getByRole("navigation", { name: "Main navigation" }),
    ).toContainElement(link);
  });
});
