import { render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { MemoryRouter, useLocation } from "react-router";
import { beforeEach, describe, expect, it } from "vitest";
import { server } from "../../tests/support/server";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { useSession } from "@/app/providers/SessionContext";

const renewalUrl = "http://127.0.0.1:8080/accounts/session/renewal";

function RouteState() {
  const { pathname } = useLocation();
  const { status } = useSession();
  return (
    <output>
      {pathname} · {status}
    </output>
  );
}

function renderAppAt(path: string) {
  return render(
    <MemoryRouter initialEntries={[path]}>
      <AppProviders>
        <AppRoutes />
        <RouteState />
      </AppProviders>
    </MemoryRouter>,
  );
}

beforeEach(() => {
  localStorage.clear();
  server.use(
    http.post(renewalUrl, () =>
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
});

describe("Credits route (T06.1)", () => {
  it("shows all three source credits during restoration and after a rejected renewal", async () => {
    renderAppAt("/credits");

    const main = within(screen.getByRole("main"));
    const heading = main.getByRole("heading", { level: 1, name: "Ghi công" });
    expect(screen.getByText("/credits · restoring")).toBeVisible();
    expect(heading).toHaveFocus();
    expect(document.title).toBe("Ghi công · TripMind");
    expect(main.getByRole("link", { name: "OpenStreetMap" })).toHaveAttribute(
      "href",
      "https://www.openstreetmap.org/copyright",
    );
    expect(
      main.getByRole("link", { name: "Wikimedia Commons" }),
    ).toHaveAttribute("href", "https://commons.wikimedia.org/");
    expect(main.getByRole("link", { name: "Open-Meteo" })).toHaveAttribute(
      "href",
      "https://open-meteo.com/",
    );
    expect(main.getByText(/Dữ liệu thời tiết từ Open-Meteo/)).toBeVisible();

    expect(await screen.findByText("/credits · unauthenticated")).toBeVisible();
    expect(heading).toBeVisible();
  });

  it("updates the credits and browser title when the visitor switches to English", async () => {
    const user = userEvent.setup();
    renderAppAt("/credits");
    await screen.findByText("/credits · unauthenticated");

    await user.click(screen.getByRole("combobox", { name: /Ngôn ngữ/ }));
    await user.click(screen.getByRole("option", { name: "English" }));

    const main = within(screen.getByRole("main"));
    expect(
      main.getByRole("heading", { level: 1, name: "Credits" }),
    ).toBeVisible();
    expect(document.title).toBe("Credits · TripMind");
    expect(
      main.getByText(/Maps and geographic data from OpenStreetMap/),
    ).toBeVisible();
    expect(main.getByText(/Place photos from Wikimedia Commons/)).toBeVisible();
    expect(main.getByText(/Weather data from Open-Meteo/)).toBeVisible();
    expect(
      main.getByRole("link", { name: "Back to Discover" }),
    ).toHaveAttribute("href", "/places");
  });
});

describe("Shared Credits footer (T06.2)", () => {
  it("links to Credits in English after the signed-out fallback redirects to sign-in", async () => {
    localStorage.setItem("tripmind-locale", "en");
    renderAppAt("/unknown-tripmind-page");

    expect(await screen.findByText("/signin · unauthenticated")).toBeVisible();
    expect(
      screen.getByRole("heading", { level: 1, name: "Sign in" }),
    ).toBeVisible();
    const footer = within(screen.getByRole("contentinfo"));
    expect(footer.getByRole("link", { name: "Credits" })).toHaveAttribute(
      "href",
      "/credits",
    );
  });
});
