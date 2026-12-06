import { useQueryClient } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse } from "msw";
import { MemoryRouter, useNavigate } from "react-router";
import { afterEach, describe, expect, it } from "vitest";
import { AppRoutes } from "@/app/App";
import { AppProviders } from "@/app/providers/AppProviders";
import {
  joinedGroup,
  joinToken,
  LocationProbe,
  otherJoinToken,
  pendingKey,
  previewBody,
  problemResponse,
  recordRequests,
  secretDetail,
  serveInvitationJoin,
  serveSessionRestore,
} from "../../tests/support/join";
import { groupId } from "../../tests/support/groups";

// The Group page and the join resume are in other files; this one covers a
// new invitation fragment arriving on a /join page that is already open.
const otherPreview = { groupName: "Ăn đêm Quận 4", memberCount: 5 };

function Controls() {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  return (
    <>
      <button onClick={() => navigate(`/join#${otherJoinToken}`)}>
        Open second link
      </button>
      <button onClick={() => navigate("/join#short")}>
        Open malformed link
      </button>
      <output data-testid="query-keys">
        {JSON.stringify(
          queryClient
            .getQueryCache()
            .getAll()
            .map((query) => query.queryKey),
        )}
      </output>
    </>
  );
}

function renderJoin(entry = `/join#${joinToken}`) {
  return render(
    <MemoryRouter initialEntries={[entry]}>
      <AppProviders>
        <LocationProbe />
        <Controls />
        <AppRoutes />
      </AppProviders>
    </MemoryRouter>,
  );
}

const text = {
  prompt: "Tham gia Saigon Weekend?",
  otherPrompt: "Tham gia Ăn đêm Quận 4?",
  otherMembers: "Nhóm hiện có 5 thành viên.",
  join: "Tham gia nhóm",
  loading: "Đang mở lời mời…",
  unusable: "Không dùng được link mời này",
  rateLimited: "Bạn đã thử quá nhiều lần",
  retry: "Thử lại",
  joined: "Bạn đã tham gia Saigon Weekend.",
  errorCopy: "TripMind chưa hoàn tất yêu cầu. Nội dung bạn nhập vẫn được giữ.",
};
const slow = { timeout: 4000 };

const byToken = (body: { token: string }) =>
  body.token === otherJoinToken
    ? HttpResponse.json(otherPreview)
    : HttpResponse.json(previewBody);

let recorder: ReturnType<typeof recordRequests> | undefined;
afterEach(() => recorder?.stop());

describe("following a new invitation on an open /join page", () => {
  it("previews the new token, shows its group and joins with it", async () => {
    recorder = recordRequests();
    serveSessionRestore("member");
    const state = serveInvitationJoin({ preview: byToken });
    const user = userEvent.setup();
    renderJoin();
    await screen.findByRole("heading", { level: 1, name: text.prompt }, slow);

    await user.click(screen.getByRole("button", { name: "Open second link" }));
    const heading = await screen.findByRole(
      "heading",
      { level: 1, name: text.otherPrompt },
      slow,
    );
    expect(heading).toHaveFocus();
    expect(screen.getByText(text.otherMembers)).toBeVisible();
    expect(screen.queryByText(/Saigon Weekend/)).toBeNull();
    expect(state.previews).toEqual([
      { token: joinToken },
      { token: otherJoinToken },
    ]);
    expect(screen.getByTestId("location")).toHaveTextContent(/^\/join$/);
    expect(sessionStorage.getItem(pendingKey)).toBe(otherJoinToken);

    await user.click(screen.getByRole("button", { name: text.join }));
    await waitFor(() =>
      expect(state.accepts).toEqual([{ token: otherJoinToken }]),
    );
  });

  it.each([
    [
      "a 404 invitation-unusable",
      () => problemResponse("invitation-unusable", 404),
    ],
    ["a 429", () => problemResponse("rate-limited", 429, { retryAfter: "30" })],
    ["a 500", () => problemResponse("internal-error", 500)],
  ])(
    "previews a usable new token after the first preview failed with %s",
    async (_name, failure) => {
      serveSessionRestore("member");
      const state = serveInvitationJoin({
        preview: (body) =>
          body.token === otherJoinToken
            ? HttpResponse.json(otherPreview)
            : failure(),
      });
      const user = userEvent.setup();
      renderJoin();
      await waitFor(() => expect(state.previews).toHaveLength(1), slow);
      await waitFor(() =>
        expect(screen.queryByText(text.loading)).not.toBeInTheDocument(),
      );

      await user.click(
        screen.getByRole("button", { name: "Open second link" }),
      );
      expect(
        await screen.findByRole(
          "heading",
          { level: 1, name: text.otherPrompt },
          slow,
        ),
      ).toBeVisible();
      expect(screen.queryByText(text.unusable)).toBeNull();
      expect(screen.queryByText(secretDetail)).toBeNull();
      expect(screen.getByRole("button", { name: text.join })).toBeEnabled();
      expect(state.previews).toEqual([
        { token: joinToken },
        { token: otherJoinToken },
      ]);
      expect(sessionStorage.getItem(pendingKey)).toBe(otherJoinToken);
    },
  );

  it("drops the inline error of a failed join and previews the new token", async () => {
    serveSessionRestore("member");
    const state = serveInvitationJoin({
      preview: byToken,
      accept: () => problemResponse("internal-error", 500),
    });
    const user = userEvent.setup();
    renderJoin();
    await screen.findByRole("heading", { level: 1, name: text.prompt }, slow);
    await user.click(screen.getByRole("button", { name: text.join }));
    expect(await screen.findByRole("alert")).toHaveTextContent(text.errorCopy);

    await user.click(screen.getByRole("button", { name: "Open second link" }));
    await screen.findByRole(
      "heading",
      { level: 1, name: text.otherPrompt },
      slow,
    );
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByRole("button", { name: text.join })).toBeEnabled();
    expect(state.previews).toHaveLength(2);
  });

  it("sends one preview per captured token and keeps the tokens out of keys, URLs and the title", async () => {
    recorder = recordRequests();
    serveSessionRestore("member");
    const state = serveInvitationJoin({ preview: byToken });
    const user = userEvent.setup();
    renderJoin();
    await screen.findByRole("heading", { level: 1, name: text.prompt }, slow);
    await user.click(screen.getByRole("button", { name: "Open second link" }));
    await screen.findByRole(
      "heading",
      { level: 1, name: text.otherPrompt },
      slow,
    );
    // The fragment is gone from the address; give a stray refetch time to fire.
    await new Promise((resolve) => setTimeout(resolve, 200));
    expect(state.previews).toHaveLength(2);
    const urls = recorder.urls.join("\n");
    expect(urls).not.toContain(joinToken);
    expect(urls).not.toContain(otherJoinToken);
    const keys = screen.getByTestId("query-keys").textContent ?? "";
    expect(keys).not.toContain(joinToken);
    expect(keys).not.toContain(otherJoinToken);
    expect(document.title).not.toContain(joinToken);
    expect(document.title).not.toContain(otherJoinToken);
  });

  it("shows the unusable-link state with no request when the new fragment is malformed", async () => {
    serveSessionRestore("member");
    const state = serveInvitationJoin({ preview: byToken });
    const user = userEvent.setup();
    renderJoin();
    await screen.findByRole("heading", { level: 1, name: text.prompt }, slow);

    await user.click(
      screen.getByRole("button", { name: "Open malformed link" }),
    );
    expect(
      await screen.findByRole("heading", { level: 1, name: text.unusable }),
    ).toBeVisible();
    expect(screen.queryByText(/Saigon Weekend/)).toBeNull();
    expect(state.previews).toHaveLength(1);
    expect(sessionStorage.getItem(pendingKey)).toBeNull();
  });

  describe("a join that is still in flight when the new link arrives", () => {
    const later = (response: () => Response) => async () => {
      await new Promise((resolve) => setTimeout(resolve, 500));
      return response();
    };
    const settle = () => new Promise((resolve) => setTimeout(resolve, 900));

    async function openSecondWhileJoining(accept: () => Promise<Response>) {
      serveSessionRestore("member");
      const state = serveInvitationJoin({ preview: byToken, accept });
      const user = userEvent.setup();
      renderJoin();
      await screen.findByRole("heading", { level: 1, name: text.prompt }, slow);
      await user.click(screen.getByRole("button", { name: text.join }));
      await user.click(
        screen.getByRole("button", { name: "Open second link" }),
      );
      await screen.findByRole(
        "heading",
        { level: 1, name: text.otherPrompt },
        slow,
      );
      await settle();
      return { state, user };
    }

    it("ignores a late unusable answer: the new link keeps its preview and its token", async () => {
      await openSecondWhileJoining(
        later(() => problemResponse("invitation-unusable", 404)),
      );
      expect(
        screen.getByRole("heading", { level: 1, name: text.otherPrompt }),
      ).toBeVisible();
      expect(screen.queryByText(text.unusable)).toBeNull();
      expect(sessionStorage.getItem(pendingKey)).toBe(otherJoinToken);
      expect(screen.getByRole("button", { name: text.join })).toBeEnabled();
    });

    it("ignores a late rate-limit answer and joins the new link only when the member chooses it", async () => {
      const { state, user } = await openSecondWhileJoining(
        later(() => problemResponse("rate-limited", 429, { retryAfter: "30" })),
      );
      expect(
        screen.getByRole("heading", { level: 1, name: text.otherPrompt }),
      ).toBeVisible();
      expect(screen.queryByText(text.rateLimited)).toBeNull();
      expect(screen.queryByRole("button", { name: text.retry })).toBeNull();
      expect(state.accepts).toEqual([{ token: joinToken }]);

      await user.click(screen.getByRole("button", { name: text.join }));
      await waitFor(() =>
        expect(state.accepts).toEqual([
          { token: joinToken },
          { token: otherJoinToken },
        ]),
      );
    });

    it("ignores a late server error on the new link's preview", async () => {
      await openSecondWhileJoining(
        later(() => problemResponse("internal-error", 500)),
      );
      expect(screen.queryByRole("alert")).toBeNull();
      expect(screen.getByRole("button", { name: text.join })).toBeEnabled();
    });

    it("takes the member to the joined group and keeps the new link pending", async () => {
      await openSecondWhileJoining(
        later(() =>
          HttpResponse.json(joinedGroup(), {
            status: 201,
            headers: { Location: `/groups/${groupId}` },
          }),
        ),
      );
      expect(screen.getByTestId("location")).toHaveTextContent(
        new RegExp(`^/groups/${groupId}$`),
      );
      expect((await screen.findAllByText(text.joined))[0]).toBeVisible();
      expect(sessionStorage.getItem(pendingKey)).toBe(otherJoinToken);
    });
  });
});
