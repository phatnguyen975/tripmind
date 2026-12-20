import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { Link, MemoryRouter } from "react-router";
import { describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  an,
  api,
  groupDetails,
  groupId,
  linh,
  minh,
  serveGroupPage,
  serveTripParticipants,
  tripParticipants,
} from "../../tests/support/groups";
import { server } from "../../tests/support/server";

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

const tripCard = (name: "Chuyến đi nhóm" | "Group trip" = "Chuyến đi nhóm") =>
  screen.findByRole("region", { name });

/** The card once its participants read has settled out of the loading state. */
async function loadedTripCard(
  name: "Chuyến đi nhóm" | "Group trip" = "Chuyến đi nhóm",
) {
  const card = await tripCard(name);
  await waitFor(() => expect(within(card).queryByRole("status")).toBeNull());
  return card;
}

const problem = (type: string, status: number) => ({
  type: `urn:tripmind:problem:${type}`,
  title: "Problem",
  status,
  detail: "Problem",
});

describe("Group trip card", () => {
  it("lists eligible participants as selected by default without selection controls", async () => {
    serveTripParticipants(
      tripParticipants({
        limits: {
          groupBudgetVnd: 3000000,
          myCapVnd: 900000,
          effectiveCapVnd: null,
        },
        eligibleParticipants: [
          linh,
          minh,
          {
            ...minh,
            memberId: "d1e2f3a4-0000-4000-8000-000000000003",
            displayName: "An",
          },
        ],
      }),
    );
    renderGroupPage();
    const card = await loadedTripCard();
    const items = within(card).getAllByRole("listitem");
    expect(items.map((item) => item.textContent)).toEqual([
      "✓LinhĐược chọn sẵnNgười tổ chức",
      "✓MinhĐược chọn sẵn",
      "✓AnĐược chọn sẵn",
    ]);
    expect(within(card).getAllByText("Người tổ chức")).toHaveLength(1);
    expect(card).toHaveTextContent("Mọi thành viên đều khả dụng.");
    expect(card.textContent).toContain(
      "Áp dụng: ngân sách 3.000.000 ₫ · giới hạn chung không có",
    );
    expect(within(card).queryByRole("checkbox")).toBeNull();
    expect(card.querySelector("input")).toBeNull();
    expect(within(card).queryByRole("button")).toBeNull();
    expect(card.textContent).not.toContain("900.000");
  });

  it("lists an unavailable member with a chip and no reason", async () => {
    serveTripParticipants(
      tripParticipants({
        eligibleParticipants: [linh, minh],
        unavailableMembers: [an],
      }),
    );
    renderGroupPage();
    const card = await loadedTripCard();
    expect(
      within(card).getByRole("heading", {
        level: 3,
        name: "Không khả dụng cho chuyến đi",
      }),
    ).toBeVisible();
    expect(within(card).getAllByText("Được chọn sẵn")).toHaveLength(2);
    expect(within(card).getByText("An").parentElement?.textContent).toBe(
      "AnKhông khả dụng",
    );
    expect(card).not.toHaveTextContent("Mọi thành viên đều khả dụng.");
  });

  it("shows an unavailable member as selected again on a later read", async () => {
    serveTripParticipants(tripParticipants({ unavailableMembers: [an] }));
    const user = userEvent.setup();
    serveGroupPage();
    render(
      <MemoryRouter initialEntries={[`/groups/${groupId}`]}>
        <AppProviders>
          <Link to="/groups">Away</Link>
          <Link to={`/groups/${groupId}`}>Back</Link>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    let card = await loadedTripCard();
    expect(within(card).getByText("An")).toBeVisible();
    expect(card).not.toHaveTextContent("Mọi thành viên đều khả dụng.");
    serveTripParticipants(
      tripParticipants({
        eligibleParticipants: [
          linh,
          minh,
          { ...minh, memberId: an.memberId, displayName: "An" },
        ],
      }),
    );
    await user.click(screen.getByRole("link", { name: "Away" }));
    await user.click(screen.getByRole("link", { name: "Back" }));
    await screen.findByRole("heading", { name: "Cuối tuần Sài Gòn" });
    card = await loadedTripCard();
    expect(await within(card).findAllByText("Được chọn sẵn")).toHaveLength(3);
    expect(card).toHaveTextContent("Mọi thành viên đều khả dụng.");
  });

  it("formats the applying limits in English and uses empty text for null", async () => {
    serveTripParticipants(
      tripParticipants({
        limits: {
          groupBudgetVnd: 3000000,
          myCapVnd: null,
          effectiveCapVnd: 600000,
        },
      }),
    );
    renderGroupPage({ locale: "en" });
    const card = await loadedTripCard("Group trip");
    expect(card.textContent).toContain(
      "Applies: budget ₫3,000,000 · lowest cap ₫600,000",
    );
  });

  it("uses empty text when the budget and the lowest cap are null", async () => {
    serveTripParticipants(tripParticipants());
    renderGroupPage({ locale: "en" });
    const card = await loadedTripCard("Group trip");
    expect(card.textContent).toContain(
      "Applies: budget not set · lowest cap none",
    );
  });

  it("keeps the rest of the page and retries when the read fails with 500", async () => {
    let calls = 0;
    server.use(
      http.get(`${api}/groups/:id/trip-participants`, () => {
        calls++;
        return calls === 1
          ? HttpResponse.json(problem("internal-error", 500), { status: 500 })
          : HttpResponse.json(tripParticipants());
      }),
    );
    const user = userEvent.setup();
    renderGroupPage({
      limits: {
        groupBudgetVnd: 4000000,
        myCapVnd: null,
        effectiveCapVnd: 600000,
      },
    });
    const card = await tripCard();
    await within(card).findByText("Không tải được người tham gia chuyến đi.");
    expect(
      screen.getByRole("heading", { name: "Cuối tuần Sài Gòn" }),
    ).toBeVisible();
    expect(
      screen.getByRole("heading", { level: 2, name: "Thành viên" }),
    ).toBeVisible();
    expect(
      screen.getByRole("region", { name: "Giới hạn chi tiêu" }),
    ).toBeVisible();
    await user.click(within(card).getByRole("button", { name: "Thử lại" }));
    expect(await within(card).findAllByText("Được chọn sẵn")).toHaveLength(2);
    expect(calls).toBe(2);
  });

  it("shows a loading state inside the card while the read is pending", async () => {
    let release = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get(`${api}/groups/:id/trip-participants`, async () => {
        await pending;
        return HttpResponse.json(tripParticipants());
      }),
    );
    renderGroupPage();
    const card = await tripCard();
    expect(within(card).getByRole("status")).toHaveTextContent(
      "Đang tải người tham gia chuyến đi…",
    );
    expect(
      screen.getByRole("region", { name: "Giới hạn chi tiêu" }),
    ).toBeVisible();
    await act(async () => {
      release();
    });
    expect(await within(card).findAllByText("Được chọn sẵn")).toHaveLength(2);
  });

  it.each([
    [
      "an extra personal cap field",
      {
        ...tripParticipants(),
        eligibleParticipants: [{ ...linh, personalCapVnd: 1000 }],
      },
    ],
    [
      "selectedByDefault false",
      tripParticipants({
        eligibleParticipants: [{ ...linh, selectedByDefault: false }],
      }),
    ],
    [
      "an extra field on an unavailable member",
      tripParticipants({ unavailableMembers: [{ ...an, reason: "x" }] }),
    ],
    ["an extra top-level field", { ...tripParticipants(), extra: true }],
  ])("treats %s as malformed", async (_name, body) => {
    serveTripParticipants(body);
    renderGroupPage();
    const card = await tripCard();
    await within(card).findByText("Không tải được người tham gia chuyến đi.");
    expect(within(card).getByRole("button", { name: "Thử lại" })).toBeVisible();
    expect(
      screen.getByRole("heading", { level: 2, name: "Thành viên" }),
    ).toBeVisible();
  });

  it("signs the session out locally on a 401", async () => {
    serveTripParticipants(problem("unauthenticated", 401), 401);
    renderGroupPage();
    expect(
      await screen.findByText("Đăng nhập để xem nhóm của bạn."),
    ).toBeVisible();
    expect(screen.queryByRole("region", { name: "Chuyến đi nhóm" })).toBeNull();
    expect(
      screen.queryByRole("heading", { level: 2, name: "Thành viên" }),
    ).toBeNull();
  });

  it("hides group data on a 403 access-denied", async () => {
    serveTripParticipants(problem("access-denied", 403), 403);
    renderGroupPage();
    expect(
      await screen.findByText("Tài khoản này không thể sử dụng nhóm."),
    ).toBeVisible();
    expect(
      screen.queryByRole("heading", { level: 2, name: "Thành viên" }),
    ).toBeNull();
  });

  it("shows Group not found on a 404", async () => {
    serveTripParticipants(problem("group-not-found", 404), 404);
    renderGroupPage();
    expect(
      await screen.findByRole("heading", { name: "Không tìm thấy nhóm" }),
    ).toBeVisible();
    expect(
      screen.queryByRole("heading", { level: 2, name: "Thành viên" }),
    ).toBeNull();
  });

  it("reads the participants of the opened group only, with the identifier encoded", async () => {
    const requested: string[] = [];
    server.use(
      http.get(`${api}/groups/:id/trip-participants`, ({ request }) => {
        requested.push(new URL(request.url).pathname);
        return HttpResponse.json(tripParticipants());
      }),
    );
    renderGroupPage();
    await tripCard();
    expect(requested).toEqual([`/groups/${groupId}/trip-participants`]);
  });

  it("does not show a late response from the previous group", async () => {
    const second = "5e7a9c1b-3d5f-4b7a-8c9e-1f3a5c7e9b20";
    let release = () => {};
    const pending = new Promise<void>((resolve) => {
      release = resolve;
    });
    let started = () => {};
    const requested = new Promise<void>((resolve) => {
      started = resolve;
    });
    serveGroupPage();
    server.use(
      http.get(`${api}/groups/:id`, ({ params }) =>
        HttpResponse.json({
          ...groupDetails(),
          groupId: params.id,
          name: params.id === groupId ? "Old group" : "New group",
        }),
      ),
      http.get(`${api}/groups/:id/trip-participants`, async ({ params }) => {
        if (params.id === groupId) {
          started();
          await pending;
          return HttpResponse.json(
            tripParticipants({
              eligibleParticipants: [{ ...linh, displayName: "OldPerson" }],
            }),
          );
        }
        return HttpResponse.json(
          tripParticipants({
            eligibleParticipants: [{ ...linh, displayName: "NewPerson" }],
          }),
        );
      }),
    );
    render(
      <MemoryRouter initialEntries={[`/groups/${groupId}`]}>
        <AppProviders>
          <Link to={`/groups/${second}`}>Open another</Link>
          <AppRoutes />
        </AppProviders>
      </MemoryRouter>,
    );
    await requested;
    await userEvent.click(screen.getByRole("link", { name: "Open another" }));
    expect(await screen.findByText("NewPerson")).toBeVisible();
    await act(async () => {
      release();
    });
    expect(screen.queryByText("OldPerson")).toBeNull();
  });
});

describe("Group trip planning entry points", () => {
  it.each([
    ["vi", "Chuyến đi nhóm", "Lập kế hoạch nhóm", "Lịch trình của nhóm"],
    ["en", "Group trip", "Plan a group trip", "Group schedules"],
  ] as const)(
    "links to a new group plan and the group's schedules in %s",
    async (locale, title, plan, schedules) => {
      renderGroupPage({ locale, isOrganizer: false });
      const card = await tripCard(title);
      expect(within(card).getByRole("link", { name: plan })).toHaveAttribute(
        "href",
        `/plans/new?group=${groupId}`,
      );
      expect(
        within(card).getByRole("link", { name: schedules }),
      ).toHaveAttribute("href", `/plans?tab=saved&group=${groupId}`);
    },
  );
});
