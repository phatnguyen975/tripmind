import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay, http, HttpResponse } from "msw";
import { useState } from "react";
import toast from "react-hot-toast";
import { MemoryRouter, Route, Routes } from "react-router";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { AppShell } from "@/app/layouts/AppShell";
import { AppProviders } from "@/app/providers/AppProviders";
import { server } from "../../../tests/support/server";

const build = vi.hoisted(() => ({ builtAt: null as string | null }));

vi.mock("@/app/config/env", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/app/config/env")>();
  return {
    ...actual,
    getAppEnv: () => ({
      ...actual.getAppEnv(),
      appRevision: "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903",
      appShortRevision: "07f990ef",
      appBuiltAt: build.builtAt,
    }),
  };
});

const api = "http://127.0.0.1:8080";
const WEB = "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903";
const OTHER = "e5f6a7b8c9d0e1f2a3b4c5d6e7f8a9b0c1d2e3f4";
const WEB_BUILT_AT = "2026-12-19T12:20:00Z";
const API_BUILT_AT = "2026-12-19T13:00:00Z";

const copy = {
  vi: {
    trigger: "Phiên bản 07f990ef",
    title: "Thông tin phiên bản triển khai",
    close: "Đóng",
    parity: "Trạng thái khớp",
    web: "Web bundle",
    backend: "Backend API (GET /version)",
    builtAt: "Thời điểm build",
    matched: "Khớp",
  },
  en: {
    trigger: "Build 07f990ef",
    title: "Deployed revision details",
    close: "Close",
    parity: "Release parity",
    web: "Web bundle",
    backend: "Backend API (GET /version)",
    builtAt: "Built at",
    matched: "Matched",
  },
} as const;

function serveVersion(revision: string, builtAt: string | null = API_BUILT_AT) {
  server.use(
    http.get(`${api}/version`, () =>
      HttpResponse.json({
        revision,
        shortRevision: revision.slice(0, 8),
        builtAt,
      }),
    ),
  );
}

function Page() {
  const [presses, setPresses] = useState(0);
  return (
    <button type="button" onClick={() => setPresses(presses + 1)}>
      Page action {presses}
    </button>
  );
}

function renderShell(locale: "vi" | "en" = "vi") {
  localStorage.setItem("tripmind-locale", locale);
  render(
    <MemoryRouter initialEntries={["/page"]}>
      <AppProviders>
        <Routes>
          <Route element={<AppShell />}>
            <Route path="/page" element={<Page />} />
          </Route>
        </Routes>
      </AppProviders>
    </MemoryRouter>,
  );
}

const footer = () => within(screen.getByRole("contentinfo"));
const trigger = (name: string | RegExp = /07f990ef/) =>
  footer().getByRole("button", { name });

/** The value listed under `term` in the dialog. */
function valueOf(dialog: HTMLElement, term: string) {
  return within(dialog).getByText(term).parentElement!.querySelector("dd")!
    .textContent;
}

async function openDialog(user: ReturnType<typeof userEvent.setup>) {
  await user.click(trigger());
  return screen.getByRole("dialog");
}

describe("Footer release revision (FEAT-013-T03.3)", () => {
  beforeEach(() => {
    localStorage.clear();
    build.builtAt = WEB_BUILT_AT;
    server.use(
      http.post(`${api}/accounts/session/renewal`, () =>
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

  it.each(["vi", "en"] as const)(
    "shows the web revision in %s before the backend answers",
    (locale) => {
      server.use(http.get(`${api}/version`, () => delay("infinite")));

      renderShell(locale);

      const button = trigger(copy[locale].trigger);
      expect(button).toHaveAttribute("aria-expanded", "false");
      expect(within(button).getByText("07f990ef")).toHaveClass("font-mono");
    },
  );

  it.each(["vi", "en"] as const)(
    "opens a named dialog with both builds in %s and focuses Close",
    async (locale) => {
      const text = copy[locale];
      serveVersion(WEB);
      const user = userEvent.setup();
      renderShell(locale);

      await user.click(trigger());

      const dialog = screen.getByRole("dialog", { name: text.title });
      expect(trigger()).toHaveAttribute("aria-expanded", "true");
      expect(
        within(dialog).getByRole("button", { name: text.close }),
      ).toHaveFocus();
      await waitFor(() =>
        expect(valueOf(dialog, text.parity)).toBe(text.matched),
      );
      expect(valueOf(dialog, text.web)).toBe(WEB);
      expect(valueOf(dialog, text.backend)).toBe(WEB);
      expect(valueOf(dialog, text.builtAt)).toBe(API_BUILT_AT);
      expect(trigger()).toHaveAccessibleName(text.trigger);
    },
  );

  it("says a build is unbuilt when it has no build time", async () => {
    build.builtAt = null;
    serveVersion(WEB, null);
    const user = userEvent.setup();
    renderShell();

    const dialog = await openDialog(user);

    await waitFor(() =>
      expect(valueOf(dialog, copy.vi.parity)).toBe(copy.vi.matched),
    );
    expect(valueOf(dialog, copy.vi.builtAt)).toBe("Chưa đóng gói (dev)");
  });

  it("shows that it is still loading while the backend has not answered", async () => {
    server.use(http.get(`${api}/version`, () => delay("infinite")));
    const user = userEvent.setup();
    renderShell();

    const dialog = await openDialog(user);

    expect(valueOf(dialog, copy.vi.parity)).toBe("Đang tải…");
    expect(valueOf(dialog, copy.vi.backend)).toBe("Đang tải…");
  });

  it("marks a mismatch on the trigger and shows both revisions", async () => {
    serveVersion(OTHER);
    const user = userEvent.setup();
    renderShell();

    await waitFor(() =>
      expect(trigger()).toHaveAccessibleName("Phiên bản 07f990ef Lệch"),
    );
    const dialog = await openDialog(user);

    expect(valueOf(dialog, copy.vi.parity)).toBe("Lệch phiên bản");
    expect(valueOf(dialog, copy.vi.web)).toBe(WEB);
    expect(valueOf(dialog, copy.vi.backend)).toBe(OTHER);
  });

  it("reports an unavailable API only in the dialog, without a toast", async () => {
    server.use(
      http.get(`${api}/version`, () => new HttpResponse(null, { status: 500 })),
    );
    const toastError = vi.spyOn(toast, "error");
    const user = userEvent.setup();
    renderShell();

    const dialog = await openDialog(user);

    await waitFor(() =>
      expect(valueOf(dialog, copy.vi.parity)).toBe("API không khả dụng"),
    );
    expect(valueOf(dialog, copy.vi.backend)).toBe("Không thể đọc");
    expect(valueOf(dialog, copy.vi.builtAt)).toBe(WEB_BUILT_AT);
    expect(trigger()).toHaveAccessibleName(copy.vi.trigger);
    expect(toastError).not.toHaveBeenCalled();
    toastError.mockRestore();

    await user.click(screen.getByRole("button", { name: "Page action 0" }));
    expect(
      screen.getByRole("button", { name: "Page action 1" }),
    ).toBeInTheDocument();
  });

  it.each(["Escape", "the Close button", "a click outside"] as const)(
    "closes on %s and returns focus to the trigger",
    async (way) => {
      serveVersion(WEB);
      const user = userEvent.setup();
      renderShell();
      await openDialog(user);

      if (way === "Escape") await user.keyboard("{Escape}");
      else if (way === "the Close button") {
        await user.click(screen.getByRole("button", { name: "Đóng" }));
      } else {
        await user.click(screen.getByRole("button", { name: "Page action 0" }));
      }

      await waitFor(() => expect(trigger()).toHaveFocus());
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      expect(trigger()).toHaveAttribute("aria-expanded", "false");
    },
  );
});
