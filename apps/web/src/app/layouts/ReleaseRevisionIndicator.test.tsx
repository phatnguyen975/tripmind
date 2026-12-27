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

const build = vi.hoisted(() => ({
  revision: "",
  builtAt: null as string | null,
}));

vi.mock("@/app/config/env", async (importOriginal) => {
  const actual = await importOriginal<typeof import("@/app/config/env")>();
  return {
    ...actual,
    getAppEnv: () => ({
      ...actual.getAppEnv(),
      appRevision: build.revision,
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
    apiVersion: "Phiên bản API",
    web: "Web bundle",
    backend: "Backend API",
    builtAt: "Thời điểm build",
    matched: "Khớp",
    copy: "Sao chép",
    copied: "Đã sao chép",
    copiedAnnounce: "Đã sao chép mã phiên bản.",
    recheck: "Kiểm tra lại API",
    rechecked: "Đã cập nhật trạng thái phiên bản từ API.",
  },
  en: {
    trigger: "Build 07f990ef",
    title: "Deployed revision details",
    close: "Close",
    parity: "Release parity",
    apiVersion: "API version",
    web: "Web bundle",
    backend: "Backend API",
    builtAt: "Built at",
    matched: "Matched",
    copy: "Copy",
    copied: "Copied",
    copiedAnnounce: "Copied revision to clipboard.",
    recheck: "Recheck API",
    rechecked: "Rechecked backend version status.",
  },
} as const;

function serveVersion(
  revision: string,
  builtAt: string | null = API_BUILT_AT,
  apiVersion = "0.1.0",
) {
  server.use(
    http.get(`${api}/version`, () =>
      HttpResponse.json({
        apiVersion,
        revision,
        shortRevision: revision === "dev" ? "dev" : revision.slice(0, 8),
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

/** The value listed under `term` in the dialog, without its Copy button. */
function valueOf(dialog: HTMLElement, term: string) {
  const value = within(dialog)
    .getByText(term)
    .parentElement!.querySelector("dd")!;
  return (value.querySelector("code") ?? value.firstElementChild!).textContent;
}

async function openDialog(user: ReturnType<typeof userEvent.setup>) {
  await user.click(trigger());
  return screen.getByRole("dialog");
}

describe("Footer release revision (FEAT-013-T03.3)", () => {
  beforeEach(() => {
    localStorage.clear();
    build.revision = WEB;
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
      expect(button.className).toContain("border-0");
      expect(button.className).toContain("bg-transparent");
      const code = within(button).getByText("07f990ef");
      expect(code).toHaveClass("font-mono");
      expect(code.className).toContain("bg-[var(--soft)]");
      expect(code.className).toContain("rounded");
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
      const close = within(dialog).getByRole("button", { name: text.close });
      expect(close).toHaveFocus();
      expect(close.className).toContain("rounded-full");
      expect(close.className).toContain("border-0");
      await waitFor(() =>
        expect(valueOf(dialog, text.parity)).toBe(text.matched),
      );
      const apiLabel = within(dialog).getByText(text.apiVersion);
      expect(apiLabel.className).toContain("text-sm");
      expect(valueOf(dialog, text.apiVersion)).toBe("0.1.0");
      const webCode = within(dialog).getAllByText(WEB)[0]!;
      expect(webCode.className).toContain("text-sm");
      expect(webCode.parentElement?.className).toContain("pl-2.5");
      expect(valueOf(dialog, text.web)).toBe(WEB);
      expect(dialog.querySelectorAll("dl > div > div")).toHaveLength(0);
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

  it("shows the web build time when a matching backend has none", async () => {
    serveVersion(WEB, null);
    const user = userEvent.setup();
    renderShell();

    const dialog = await openDialog(user);

    await waitFor(() =>
      expect(valueOf(dialog, copy.vi.parity)).toBe(copy.vi.matched),
    );
    expect(valueOf(dialog, copy.vi.builtAt)).toBe(WEB_BUILT_AT);
  });

  it("does not show the web build time for a different backend", async () => {
    serveVersion("a".repeat(40), null);
    const user = userEvent.setup();
    renderShell();

    const dialog = await openDialog(user);

    await waitFor(() =>
      expect(valueOf(dialog, copy.vi.backend)).toBe("a".repeat(40)),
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

  it("shows matched when API versions match even if backend SHA differs", async () => {
    serveVersion(OTHER, API_BUILT_AT, "0.1.0");
    const user = userEvent.setup();
    renderShell();

    await waitFor(() =>
      expect(trigger()).toHaveAccessibleName(copy.vi.trigger),
    );
    const dialog = await openDialog(user);

    expect(valueOf(dialog, copy.vi.parity)).toBe(copy.vi.matched);
    expect(valueOf(dialog, copy.vi.web)).toBe(WEB);
    expect(valueOf(dialog, copy.vi.backend)).toBe(OTHER);
  });

  it("marks a mismatch on the trigger when API versions differ and shows both revisions", async () => {
    serveVersion(OTHER, API_BUILT_AT, "0.2.0");
    const user = userEvent.setup();
    renderShell();

    await waitFor(() =>
      expect(trigger()).toHaveAccessibleName("Phiên bản 07f990ef Lệch"),
    );
    const dialog = await openDialog(user);

    expect(valueOf(dialog, copy.vi.parity)).toBe("Lệch phiên bản");
    expect(valueOf(dialog, copy.vi.apiVersion)).toContain("0.1.0");
    expect(valueOf(dialog, copy.vi.apiVersion)).toContain("0.2.0");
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

  describe("Copy and Recheck (FEAT-013-T03.4)", () => {
    type User = ReturnType<typeof userEvent.setup>;

    const button = (dialog: HTMLElement, name: string) =>
      within(dialog).getByRole("button", { name });

    async function openSettled(user: User, locale: "vi" | "en" = "vi") {
      renderShell(locale);
      const dialog = await openDialog(user);
      await waitFor(() =>
        expect(valueOf(dialog, copy[locale].parity)).not.toMatch(/…$/),
      );
      return dialog;
    }

    async function expectPolitely(dialog: HTMLElement, message: string) {
      const announced = await within(dialog).findByText(message);
      expect(announced.closest("[aria-live]")).toHaveAttribute(
        "aria-live",
        "polite",
      );
    }

    /** Serves `answers` in turn, repeating the last, and counts the reads. */
    function serveInTurn(...answers: (string | 500)[]) {
      const requests = { count: 0 };
      server.use(
        http.get(`${api}/version`, () => {
          const answer =
            answers[Math.min(requests.count++, answers.length - 1)]!;
          return answer === 500
            ? new HttpResponse(null, { status: 500 })
            : HttpResponse.json({
                apiVersion: "0.1.0",
                revision: answer,
                shortRevision: answer.slice(0, 8),
                builtAt: API_BUILT_AT,
              });
        }),
      );
      return requests;
    }

    it.each(["vi", "en"] as const)(
      "copies the full web revision in %s and says so politely",
      async (locale) => {
        const text = copy[locale];
        serveVersion(OTHER);
        const user = userEvent.setup();
        const dialog = await openSettled(user, locale);

        await user.click(button(dialog, `${text.copy} ${text.web}`));

        expect(await navigator.clipboard.readText()).toBe(WEB);
        await expectPolitely(dialog, text.copiedAnnounce);
      },
    );

    it("copies the full backend revision", async () => {
      serveVersion(OTHER);
      const user = userEvent.setup();
      const dialog = await openSettled(user);

      await user.click(button(dialog, `Sao chép ${copy.vi.backend}`));

      expect(await navigator.clipboard.readText()).toBe(OTHER);
      await expectPolitely(dialog, copy.vi.copiedAnnounce);
    });

    it("copies dev from local builds", async () => {
      build.revision = "dev";
      serveVersion("dev", null);
      const user = userEvent.setup();
      const dialog = await openSettled(user);

      await user.click(button(dialog, `Sao chép ${copy.vi.web}`));
      expect(await navigator.clipboard.readText()).toBe("dev");

      await navigator.clipboard.writeText("");
      await user.click(button(dialog, `Sao chép ${copy.vi.backend}`));
      expect(await navigator.clipboard.readText()).toBe("dev");
    });

    it("labels only the pressed button as copied, for a moment", async () => {
      serveVersion(WEB);
      const user = userEvent.setup();
      const dialog = await openSettled(user);

      await user.click(button(dialog, `Sao chép ${copy.vi.web}`));

      const pressed = button(dialog, `Đã sao chép ${copy.vi.web}`);
      expect(pressed).toHaveAccessibleName(`Đã sao chép ${copy.vi.web}`);
      expect(pressed).not.toHaveTextContent(copy.vi.copied);
      expect(button(dialog, `Sao chép ${copy.vi.backend}`)).toBeInTheDocument();
      await waitFor(
        () => expect(pressed).toHaveAccessibleName(`Sao chép ${copy.vi.web}`),
        { timeout: 2500 },
      );
    });

    it("claims no success when the clipboard refuses the write", async () => {
      serveVersion(WEB);
      const user = userEvent.setup();
      const dialog = await openSettled(user);
      const write = vi
        .spyOn(navigator.clipboard, "writeText")
        .mockRejectedValue(new DOMException("denied", "NotAllowedError"));

      await user.click(button(dialog, `Sao chép ${copy.vi.web}`));
      // Longer than the delay before an announcement is written.
      await new Promise((resolve) => setTimeout(resolve, 200));

      expect(write).toHaveBeenCalledWith(WEB);
      expect(button(dialog, `Sao chép ${copy.vi.web}`)).toBeInTheDocument();
      expect(
        within(dialog).queryByText(copy.vi.copiedAnnounce),
      ).not.toBeInTheDocument();
    });

    it.each([
      [
        "the backend has not answered",
        "Đang tải…",
        async () => {
          await delay("infinite");
          return new HttpResponse(null);
        },
      ],
      [
        "the API is unavailable",
        "API không khả dụng",
        () => new HttpResponse(null, { status: 500 }),
      ],
    ])(
      "disables only the backend Copy while %s",
      async (_case, parity, respond) => {
        server.use(http.get(`${api}/version`, respond));
        const user = userEvent.setup();
        renderShell();

        const dialog = await openDialog(user);

        await waitFor(() =>
          expect(valueOf(dialog, copy.vi.parity)).toBe(parity),
        );
        expect(button(dialog, `Sao chép ${copy.vi.backend}`)).toBeDisabled();
        expect(button(dialog, `Sao chép ${copy.vi.web}`)).toBeEnabled();
        expect(button(dialog, copy.vi.recheck)).toBeEnabled();
      },
    );

    it.each(["vi", "en"] as const)(
      "reads the backend again on Recheck and announces the status in %s",
      async (locale) => {
        const text = copy[locale];
        const requests = serveInTurn(500, WEB);
        const toastError = vi.spyOn(toast, "error");
        const user = userEvent.setup();
        const dialog = await openSettled(user, locale);
        const recheck = button(dialog, text.recheck);

        await user.click(recheck);

        await waitFor(() =>
          expect(valueOf(dialog, text.parity)).toBe(text.matched),
        );
        expect(requests.count).toBe(2);
        expect(recheck).toHaveFocus();
        expect(button(dialog, `${text.copy} ${text.backend}`)).toBeEnabled();
        await expectPolitely(dialog, `${text.rechecked} ${text.matched}`);
        expect(toastError).not.toHaveBeenCalled();
        toastError.mockRestore();
      },
    );

    it("announces the status when a Recheck finds no change", async () => {
      const requests = serveInTurn(WEB);
      const user = userEvent.setup();
      const dialog = await openSettled(user);

      await user.click(button(dialog, copy.vi.recheck));

      await expectPolitely(dialog, `${copy.vi.rechecked} ${copy.vi.matched}`);
      expect(requests.count).toBe(2);
    });
  });
});
