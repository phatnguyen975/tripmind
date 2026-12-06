import { render, screen, within } from "@testing-library/react";
import { MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { groupId, serveGroupPage } from "../../tests/support/groups";

function renderGroupPage(options: Parameters<typeof serveGroupPage>[0] = {}) {
  serveGroupPage(options);
  return render(
    <MemoryRouter initialEntries={[`/groups/${groupId}`]}>
      <AppProviders>
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

async function limitsCard(name: "Giới hạn chi tiêu" | "Spending limits") {
  return await screen.findByRole("region", { name });
}

function valueOf(card: HTMLElement, label: string) {
  const term = within(card).getByText(label, { selector: "dt" });
  const value = term.nextElementSibling;
  if (!value || value.tagName !== "DD") throw new Error(`no value: ${label}`);
  return value;
}

describe("spending limits card", () => {
  it("shows the three limits in Vietnamese without naming who set the lowest cap", async () => {
    renderGroupPage({
      limits: {
        groupBudgetVnd: 4000000,
        myCapVnd: null,
        effectiveCapVnd: 600000,
      },
    });
    const card = await limitsCard("Giới hạn chi tiêu");
    expect(valueOf(card, "Ngân sách nhóm").textContent).toBe(
      "4.000.000\u00a0₫",
    );
    expect(valueOf(card, "Giới hạn cá nhân của bạn")).toHaveTextContent(
      "Chưa đặt",
    );
    const lowest = valueOf(card, "Giới hạn chung thấp nhất");
    expect(lowest.textContent).toBe("600.000 ₫");
    expect(card).toHaveTextContent("Không hiển thị ai đặt.");
    expect(card).not.toHaveTextContent("Linh");
    expect(card).not.toHaveTextContent("Minh");
  });

  it("formats amounts in the English locale", async () => {
    renderGroupPage({
      locale: "en",
      limits: {
        groupBudgetVnd: 4000000,
        myCapVnd: 800000,
        effectiveCapVnd: 600000,
      },
    });
    const card = await limitsCard("Spending limits");
    expect(valueOf(card, "Group budget").textContent).toBe("₫4,000,000");
    expect(valueOf(card, "Your personal cap").textContent).toBe("₫800,000");
    expect(valueOf(card, "Group's lowest cap").textContent).toBe("₫600,000");
    expect(card).toHaveTextContent("Who set it is not shown.");
  });

  it("shows empty text and no amount when every limit is null", async () => {
    renderGroupPage();
    const card = await limitsCard("Giới hạn chi tiêu");
    expect(valueOf(card, "Ngân sách nhóm").textContent).toBe("Chưa đặt");
    expect(valueOf(card, "Giới hạn cá nhân của bạn").textContent).toBe(
      "Chưa đặt",
    );
    expect(valueOf(card, "Giới hạn chung thấp nhất").textContent).toBe(
      "Chưa ai đặt giới hạn",
    );
    expect(card.textContent).not.toMatch(/₫/);
  });

  it("shows only the personal cap when only that is set", async () => {
    renderGroupPage({
      limits: { groupBudgetVnd: null, myCapVnd: 800000, effectiveCapVnd: null },
    });
    const card = await limitsCard("Giới hạn chi tiêu");
    expect(valueOf(card, "Giới hạn cá nhân của bạn").textContent).toBe(
      "800.000 ₫",
    );
    expect(valueOf(card, "Ngân sách nhóm").textContent).toBe("Chưa đặt");
    expect(valueOf(card, "Giới hạn chung thấp nhất").textContent).toBe(
      "Chưa ai đặt giới hạn",
    );
  });

  it("shows the lowest cap exactly as the server returns it", async () => {
    renderGroupPage({
      limits: {
        groupBudgetVnd: 2000000,
        myCapVnd: 700000,
        effectiveCapVnd: 900000,
      },
    });
    const card = await limitsCard("Giới hạn chi tiêu");
    expect(valueOf(card, "Giới hạn chung thấp nhất").textContent).toBe(
      "900.000 ₫",
    );
  });

  it("is a labelled region with a level-2 heading beside Members", async () => {
    renderGroupPage();
    const card = await limitsCard("Giới hạn chi tiêu");
    expect(
      within(card).getByRole("heading", {
        level: 2,
        name: "Giới hạn chi tiêu",
      }),
    ).toBeVisible();
    expect(
      screen.getByRole("heading", { level: 2, name: "Thành viên" }),
    ).toBeVisible();
    expect(within(card).queryByRole("button")).toBeNull();
  });
});
