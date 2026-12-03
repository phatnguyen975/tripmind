import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";
import { LocaleProvider, useLocale } from "@/shared/i18n";

function LocaleProbe() {
  const { locale, setLocale, t } = useLocale();
  return (
    <div>
      <span data-testid="locale">{locale}</span>
      <span data-testid="label">{t("common.skipToContent")}</span>
      <button type="button" onClick={() => setLocale("en")}>
        Switch EN
      </button>
      <button type="button" onClick={() => setLocale("vi")}>
        Switch VI
      </button>
    </div>
  );
}

describe("LocaleProvider", () => {
  beforeEach(() => {
    localStorage.clear();
    document.documentElement.lang = "";
  });

  it("defaults to Vietnamese and updates documentElement.lang", () => {
    render(
      <LocaleProvider>
        <LocaleProbe />
      </LocaleProvider>,
    );
    expect(screen.getByTestId("locale")).toHaveTextContent("vi");
    expect(document.documentElement.lang).toBe("vi");
    expect(screen.getByTestId("label")).toHaveTextContent("Đến nội dung chính");
  });

  it("switches to English, persists in localStorage, and updates lang", async () => {
    const user = userEvent.setup();
    render(
      <LocaleProvider>
        <LocaleProbe />
      </LocaleProvider>,
    );

    await user.click(screen.getByRole("button", { name: "Switch EN" }));

    expect(screen.getByTestId("locale")).toHaveTextContent("en");
    expect(document.documentElement.lang).toBe("en");
    expect(localStorage.getItem("tripmind-locale")).toBe("en");
    expect(screen.getByTestId("label")).toHaveTextContent(
      "Skip to main content",
    );
  });
});
