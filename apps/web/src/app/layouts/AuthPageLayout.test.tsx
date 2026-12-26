import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AuthPageLayout } from "@/app/layouts/AuthPageLayout";
import { LocaleProvider } from "@/shared/i18n";

describe("AuthPageLayout", () => {
  it("uses a compact form panel width separated cleanly from the intro copy", () => {
    const { container } = render(
      <LocaleProvider>
        <MemoryRouter initialEntries={["/signin"]}>
          <AuthPageLayout title="Đăng nhập" subtitle="Chào mừng bạn quay lại.">
            <form>
              <button type="submit">Đăng nhập</button>
            </form>
          </AuthPageLayout>
        </MemoryRouter>
      </LocaleProvider>,
    );

    const grid = container.firstElementChild as HTMLElement;
    const heading = screen.getByRole("heading", { level: 1 });
    const panel = heading.closest("div");
    const introBody = container.querySelector("section p");

    expect(grid.className).toContain("lg:gap-20");
    expect(introBody?.className).toContain("max-w-[42ch]");
    expect(panel?.className).toContain("max-w-[29rem]");
    expect(panel?.className).not.toContain("max-w-[34rem]");
    expect(panel?.className).toContain("lg:justify-self-end");
    expect(heading).toHaveFocus();
    expect(heading.className).toContain("focus:outline-none");
  });
});
