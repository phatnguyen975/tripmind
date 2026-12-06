import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse } from "msw";
import { MemoryRouter } from "react-router";
import { afterEach, describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import { groupId } from "../../tests/support/groups";
import {
  joinedGroup,
  joinToken,
  LocationProbe,
  pendingKey,
  previewBody,
  recordRequests,
  serveInvitationJoin,
  serveSessionRestore,
} from "../../tests/support/join";

function renderJoin(entry = `/join#${joinToken}`) {
  return render(
    <MemoryRouter initialEntries={[entry]}>
      <AppProviders>
        <LocationProbe />
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const location = () => screen.getByTestId("location");
const text = {
  prompt: "Tham gia Saigon Weekend?",
  members: "Nhóm hiện có 3 thành viên.",
  note: "Khi tham gia, các thành viên sẽ thấy tên hiển thị của bạn. Bạn có thể đặt giới hạn chi tiêu riêng sau đó.",
  join: "Tham gia nhóm",
  notNow: "Để sau",
  loading: "Đang mở lời mời…",
  joined: "Bạn đã tham gia Saigon Weekend.",
  already: "Bạn đã ở trong Saigon Weekend.",
  none: "Không có lời mời nào để mở",
  groupsTitle: "Nhóm của bạn",
};

let recorder: ReturnType<typeof recordRequests> | undefined;
afterEach(() => recorder?.stop());

async function openPreview() {
  return screen.findByRole(
    "heading",
    { level: 1, name: text.prompt },
    { timeout: 4000 },
  );
}

describe("previewing an invitation", () => {
  it("sends the token in the body, shows the group and keeps the invitation pending", async () => {
    recorder = recordRequests();
    serveSessionRestore("member");
    const state = serveInvitationJoin();
    renderJoin();
    const heading = await openPreview();
    expect(state.previews).toEqual([{ token: joinToken }]);
    expect(state.accepts).toEqual([]);
    expect(screen.getByText(text.members)).toBeVisible();
    expect(screen.getByText(text.note)).toBeVisible();
    expect(screen.getByRole("button", { name: text.join })).toBeEnabled();
    expect(screen.getByRole("button", { name: text.notNow })).toBeEnabled();
    expect(sessionStorage.getItem(pendingKey)).toBe(joinToken);
    expect(location()).toHaveTextContent(/^\/join$/);
    expect(recorder.urls.join("\n")).not.toContain(joinToken);
    expect(heading).toHaveFocus();
    expect(document.title).toBe(`${text.prompt} · TripMind`);
  });

  it("shows a loading state while the preview is requested", async () => {
    serveSessionRestore("member");
    serveInvitationJoin({
      preview: () =>
        new Promise((resolve) =>
          setTimeout(() => resolve(HttpResponse.json(previewBody)), 150),
        ),
    });
    renderJoin();
    expect(await screen.findByText(text.loading)).toBeVisible();
    await openPreview();
    expect(screen.queryByText(text.loading)).toBeNull();
  });

  it("treats a preview with an extra field as a service error and shows no group", async () => {
    serveSessionRestore("member");
    const state = serveInvitationJoin({
      preview: () => HttpResponse.json({ ...previewBody, organizer: "Linh" }),
    });
    renderJoin();
    await waitFor(() => expect(state.previews).toHaveLength(1));
    await waitFor(() =>
      expect(screen.queryByText(text.loading)).not.toBeInTheDocument(),
    );
    expect(screen.queryByText(/Saigon Weekend/)).toBeNull();
    expect(screen.queryByRole("button", { name: text.join })).toBeNull();
  });

  it("sends exactly one preview even when the page renders twice", async () => {
    serveSessionRestore("member");
    const state = serveInvitationJoin();
    renderJoin();
    await openPreview();
    expect(state.previews).toHaveLength(1);
  });
});

describe("joining from the preview", () => {
  it("joins once, clears the token, opens the group and confirms it once", async () => {
    recorder = recordRequests();
    serveSessionRestore("member");
    const state = serveInvitationJoin();
    const user = userEvent.setup();
    renderJoin();
    await openPreview();
    await user.click(screen.getByRole("button", { name: text.join }));
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Saigon Weekend",
      }),
    ).toHaveFocus();
    expect(state.accepts).toEqual([{ token: joinToken }]);
    expect(sessionStorage.getItem(pendingKey)).toBeNull();
    expect(location()).toHaveTextContent(new RegExp(`^/groups/${groupId}$`));
    expect(screen.getByText(text.joined)).toBeVisible();
    expect(screen.getByText("3 thành viên")).toBeVisible();
    await waitFor(() =>
      expect(screen.getByTestId("group-announcer")).toHaveTextContent(
        text.joined,
      ),
    );
    expect(screen.getAllByText(text.joined)).toHaveLength(2);
    expect(recorder.urls.join("\n")).not.toContain(joinToken);
  });

  it("shows the group on the member's list without a reload", async () => {
    serveSessionRestore("member");
    const state = serveInvitationJoin();
    const user = userEvent.setup();
    renderJoin();
    await openPreview();
    await user.click(screen.getByRole("button", { name: text.join }));
    await screen.findByText(text.joined);
    await user.click(screen.getByRole("link", { name: text.groupsTitle }));
    const list = await screen.findByRole("heading", {
      level: 1,
      name: text.groupsTitle,
    });
    expect(list).toBeVisible();
    expect(
      await screen.findByRole("link", { name: "Saigon Weekend" }),
    ).toBeVisible();
    expect(state.lists).toBeGreaterThan(0);
  });

  it("disables Join group while the request runs and sends it once", async () => {
    serveSessionRestore("member");
    const state = serveInvitationJoin({
      accept: () =>
        new Promise((resolve) =>
          setTimeout(
            () =>
              resolve(
                HttpResponse.json(joinedGroup(), {
                  status: 201,
                  headers: { Location: `/groups/${groupId}` },
                }),
              ),
            150,
          ),
        ),
    });
    const user = userEvent.setup();
    renderJoin();
    await openPreview();
    const button = screen.getByRole("button", { name: text.join });
    await user.click(button);
    await waitFor(() => expect(button).toBeDisabled());
    await user.click(button);
    await screen.findByText(text.joined);
    expect(state.accepts).toHaveLength(1);
  });

  it("says the member is already in the group on 200 and keeps the existing cap", async () => {
    serveSessionRestore("member");
    const state = serveInvitationJoin({
      group: joinedGroup(800000),
      accept: () =>
        HttpResponse.json(joinedGroup(800000), {
          status: 200,
          headers: { Location: `/groups/${groupId}` },
        }),
    });
    const user = userEvent.setup();
    renderJoin();
    await openPreview();
    await user.click(screen.getByRole("button", { name: text.join }));
    expect(await screen.findByText(text.already)).toBeVisible();
    expect(screen.queryByText(text.joined)).toBeNull();
    expect(state.accepts).toHaveLength(1);
    const limits = await screen.findByRole("region", {
      name: "Giới hạn chi tiêu",
    });
    expect(within(limits).getAllByText("800.000 ₫").length).toBeGreaterThan(0);
    expect(sessionStorage.getItem(pendingKey)).toBeNull();
  });
});

describe("declining the invitation", () => {
  it("clears the token without a request, opens the list and then has no invitation to open", async () => {
    recorder = recordRequests();
    serveSessionRestore("member");
    const state = serveInvitationJoin();
    const user = userEvent.setup();
    const first = renderJoin();
    await openPreview();
    await user.click(screen.getByRole("button", { name: text.notNow }));
    expect(
      await screen.findByRole("heading", { level: 1, name: text.groupsTitle }),
    ).toBeVisible();
    expect(location()).toHaveTextContent(/^\/groups$/);
    expect(sessionStorage.getItem(pendingKey)).toBeNull();
    expect(state.accepts).toEqual([]);
    expect(recorder.urls.filter((url) => url.includes("/acceptance"))).toEqual(
      [],
    );
    first.unmount();
    renderJoin("/join");
    expect(
      await screen.findByRole("heading", { level: 1, name: text.none }),
    ).toBeVisible();
  });
});
