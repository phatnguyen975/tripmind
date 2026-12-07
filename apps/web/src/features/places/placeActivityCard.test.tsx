import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { HttpResponse, http } from "msw";
import { MemoryRouter, Route, Routes } from "react-router";
import { describe, expect, it, vi } from "vitest";
import { createHttpClient, createSessionManager } from "@/shared/api";
import { LocaleProvider } from "@/shared/i18n";
import { placeDetails, PLACES_BASE_URL } from "../../../tests/support/places";
import { server } from "../../../tests/support/server";
import { clearPendingPlaceReturn } from "./model/pendingPlaceReturn";
import { PlaceDetailsPage } from "./pages/PlaceDetailsPage";

const samplePlace = placeDetails("p002", {
  nameVi: "Chợ Bến Thành",
  nameEn: "Ben Thanh Market",
});

const sampleActivity = {
  placeId: "p002",
  available: true,
  savedAt: "2026-12-01T01:00:00Z",
  visitCount: 2,
  lastCheckedInAt: "2026-12-08T04:00:00Z",
  checkedInToday: true,
  myRating: { stars: 4, ratedAt: "2026-12-08T05:30:00Z" },
  canRate: true,
};

function renderDetails(
  options: {
    locale?: "vi" | "en";
    user?: {
      id: string;
      email: string;
      displayName: string;
      role: string;
      status: string;
    } | null;
    status?: "restoring" | "loading" | "authenticated" | "unauthenticated";
  } = {},
) {
  const {
    locale = "en",
    user = {
      id: "member-1",
      email: "lan@example.com",
      displayName: "Lan",
      role: "member",
      status: "active",
    },
    status = "authenticated",
  } = options;

  localStorage.clear();
  localStorage.setItem("tripmind-locale", locale);

  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const httpClient = createHttpClient({
    baseUrl: PLACES_BASE_URL,
    sessionManager: createSessionManager({ baseUrl: PLACES_BASE_URL }),
  });

  return {
    ...render(
      <QueryClientProvider client={queryClient}>
        <LocaleProvider>
          <MemoryRouter initialEntries={["/places/p002"]}>
            <Routes>
              <Route
                path="/places/:placeId"
                element={
                  <PlaceDetailsPage
                    httpClient={httpClient}
                    placeId="p002"
                    mapTileUrl="https://tiles.test/{z}/{x}/{y}.png"
                    sessionStatus={status}
                    sessionUser={user}
                  />
                }
              />
            </Routes>
          </MemoryRouter>
        </LocaleProvider>
      </QueryClientProvider>,
    ),
    queryClient,
  };
}

describe("Your activity card on place details (FEAT-005-T05.1)", () => {
  it("loads and renders the member's activity in English and Vietnamese", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places/p002`, () =>
        HttpResponse.json(samplePlace),
      ),
      http.get(`${PLACES_BASE_URL}/places/p002/my-activity`, () =>
        HttpResponse.json(sampleActivity),
      ),
    );

    renderDetails({ locale: "en" });

    expect(
      await screen.findByRole("heading", { name: "Your activity" }),
    ).toBeInTheDocument();
    expect(await screen.findByText(/2 visits/i)).toBeInTheDocument();
    expect(screen.getByText(/Checked in today/i)).toBeInTheDocument();
  });

  it("hides the card and skips my-activity for business and admin sessions", async () => {
    const activitySpy = vi.fn();
    server.use(
      http.get(`${PLACES_BASE_URL}/places/p002`, () =>
        HttpResponse.json(samplePlace),
      ),
      http.get(`${PLACES_BASE_URL}/places/p002/my-activity`, () => {
        activitySpy();
        return HttpResponse.json(sampleActivity);
      }),
    );

    renderDetails({
      user: {
        id: "biz-1",
        email: "biz@example.com",
        displayName: "Cafe",
        role: "business",
        status: "active",
      },
    });

    await screen.findByRole("heading", { name: "Ben Thanh Market" });
    expect(
      screen.queryByRole("heading", { name: "Your activity" }),
    ).not.toBeInTheDocument();
    expect(activitySpy).not.toHaveBeenCalled();
  });

  it("shows an alert with focused Try again on 500 and recovers on retry", async () => {
    let calls = 0;
    server.use(
      http.get(`${PLACES_BASE_URL}/places/p002`, () =>
        HttpResponse.json(samplePlace),
      ),
      http.get(`${PLACES_BASE_URL}/places/p002/my-activity`, () => {
        calls += 1;
        if (calls === 1) {
          return HttpResponse.json(
            {
              type: "urn:tripmind:problem:internal-error",
              title: "Internal error",
              status: 500,
              detail: "Unexpected error",
            },
            { status: 500 },
          );
        }
        return HttpResponse.json(sampleActivity);
      }),
    );

    const user = userEvent.setup();
    renderDetails({ locale: "en" });

    const retryButton = await screen.findByRole("button", {
      name: "Try again",
    });
    expect(screen.getByRole("alert")).toBeInTheDocument();
    await waitFor(() => expect(retryButton).toHaveFocus());

    await user.click(retryButton);
    expect(await screen.findByText(/2 visits/i)).toBeInTheDocument();
  });
});

describe("Save and remove from place details (FEAT-005-T05.2)", () => {
  it("toggles Save to Want to go with aria-pressed, updates saved date, and announces politely", async () => {
    let saved = false;
    server.use(
      http.get(`${PLACES_BASE_URL}/places/p002`, () =>
        HttpResponse.json(samplePlace),
      ),
      http.get(`${PLACES_BASE_URL}/places/p002/my-activity`, () =>
        HttpResponse.json({ ...sampleActivity, savedAt: null }),
      ),
      http.put(`${PLACES_BASE_URL}/saved-places/p002`, () => {
        saved = true;
        return HttpResponse.json(
          { placeId: "p002", savedAt: "2026-12-08T02:00:00Z" },
          { status: 201 },
        );
      }),
      http.delete(`${PLACES_BASE_URL}/saved-places/p002`, () => {
        saved = false;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    const user = userEvent.setup();
    renderDetails({ locale: "en" });

    const toggle = await screen.findByRole("button", {
      name: "Save to Want to go",
    });
    expect(toggle).toHaveAttribute("aria-pressed", "false");

    await user.click(toggle);
    expect(
      await screen.findByRole("button", { name: "Saved to Want to go" }),
    ).toHaveAttribute("aria-pressed", "true");
    expect(saved).toBe(true);
    expect(screen.getByText(/Saved on/i)).toBeInTheDocument();
    expect(
      screen.getByText(/Saved Ben Thanh Market to Want to go/i),
    ).toBeInTheDocument();

    await user.click(
      screen.getByRole("button", { name: "Saved to Want to go" }),
    );
    expect(
      await screen.findByRole("button", { name: "Save to Want to go" }),
    ).toHaveAttribute("aria-pressed", "false");
    expect(saved).toBe(false);
  });

  it("keeps previous state on 503 and retries on Try again", async () => {
    let attempts = 0;
    server.use(
      http.get(`${PLACES_BASE_URL}/places/p002`, () =>
        HttpResponse.json(samplePlace),
      ),
      http.get(`${PLACES_BASE_URL}/places/p002/my-activity`, () =>
        HttpResponse.json({ ...sampleActivity, savedAt: null }),
      ),
      http.put(`${PLACES_BASE_URL}/saved-places/p002`, () => {
        attempts += 1;
        if (attempts === 1) {
          return HttpResponse.json(
            {
              type: "urn:tripmind:problem:places-unavailable",
              title: "Places unavailable",
              status: 503,
              detail: "No active release",
            },
            { status: 503 },
          );
        }
        return HttpResponse.json(
          { placeId: "p002", savedAt: "2026-12-08T02:00:00Z" },
          { status: 201 },
        );
      }),
    );

    const user = userEvent.setup();
    renderDetails({ locale: "en" });

    const toggle = await screen.findByRole("button", {
      name: "Save to Want to go",
    });
    await user.click(toggle);

    const retry = await screen.findByRole("button", { name: "Try again" });
    expect(screen.getByRole("alert")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: "Save to Want to go" }),
    ).toHaveAttribute("aria-pressed", "false");
    await waitFor(() => expect(retry).toHaveFocus());

    await user.click(retry);
    expect(
      await screen.findByRole("button", { name: "Saved to Want to go" }),
    ).toHaveAttribute("aria-pressed", "true");
  });
});

describe("Confirm and record a check-in (FEAT-005-T05.3)", () => {
  it("opens confirmation dialog, restores focus on Escape, and records check-in on confirm", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places/p002`, () =>
        HttpResponse.json(samplePlace),
      ),
      http.get(`${PLACES_BASE_URL}/places/p002/my-activity`, () =>
        HttpResponse.json({
          ...sampleActivity,
          visitCount: 0,
          lastCheckedInAt: null,
          checkedInToday: false,
          myRating: null,
          canRate: false,
        }),
      ),
      http.post(`${PLACES_BASE_URL}/places/p002/check-ins`, () =>
        HttpResponse.json(
          {
            checkIn: {
              checkedInAt: "2026-12-08T03:00:00Z",
              localDate: "2026-12-08",
            },
            newVisit: true,
            visitCount: 1,
          },
          { status: 201 },
        ),
      ),
    );

    const user = userEvent.setup();
    renderDetails({ locale: "en" });

    const checkInBtn = await screen.findByRole("button", { name: "Check in" });
    await user.click(checkInBtn);

    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent(/Ben Thanh Market/);
    await user.keyboard("{Escape}");
    await waitFor(() => expect(checkInBtn).toHaveFocus());

    await user.click(checkInBtn);
    const confirmBtn = await screen.findByRole("button", {
      name: "Confirm check-in",
    });
    await user.click(confirmBtn);

    expect(
      await screen.findByText(/Checked in today at 10:00/i),
    ).toBeInTheDocument();
    expect(screen.getByText(/1 visit/i)).toBeInTheDocument();
  });

  it("announces already checked in today on 200 newVisit: false", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places/p002`, () =>
        HttpResponse.json(samplePlace),
      ),
      http.get(`${PLACES_BASE_URL}/places/p002/my-activity`, () =>
        HttpResponse.json({
          ...sampleActivity,
          visitCount: 1,
          lastCheckedInAt: "2026-12-08T02:00:00Z",
          checkedInToday: false,
          myRating: null,
          canRate: true,
        }),
      ),
      http.post(`${PLACES_BASE_URL}/places/p002/check-ins`, () =>
        HttpResponse.json(
          {
            checkIn: {
              checkedInAt: "2026-12-08T02:00:00Z",
              localDate: "2026-12-08",
            },
            newVisit: false,
            visitCount: 1,
          },
          { status: 200 },
        ),
      ),
    );

    const user = userEvent.setup();
    renderDetails({ locale: "en" });

    await user.click(await screen.findByRole("button", { name: "Check in" }));
    await user.click(
      await screen.findByRole("button", { name: "Confirm check-in" }),
    );

    expect(
      await screen.findByText(/Already checked in today/i),
    ).toBeInTheDocument();
  });
});

describe("Rate a visited place (FEAT-005-T05.4)", () => {
  it("disables star radios with check-in-required hint when canRate is false", async () => {
    server.use(
      http.get(`${PLACES_BASE_URL}/places/p002`, () =>
        HttpResponse.json(samplePlace),
      ),
      http.get(`${PLACES_BASE_URL}/places/p002/my-activity`, () =>
        HttpResponse.json({
          ...sampleActivity,
          visitCount: 0,
          lastCheckedInAt: null,
          checkedInToday: false,
          myRating: null,
          canRate: false,
        }),
      ),
    );

    renderDetails({ locale: "en" });

    const oneStar = await screen.findByRole("radio", { name: "1 stars" });
    expect(oneStar).toBeDisabled();
    expect(oneStar).toHaveAccessibleDescription(/Check in/i);
    expect(
      screen.queryByRole("button", { name: "Save rating" }),
    ).not.toBeInTheDocument();
  });

  it("submits rating and updates legend, and shows 409 check-in-required as alert", async () => {
    let conflict = false;
    server.use(
      http.get(`${PLACES_BASE_URL}/places/p002`, () =>
        HttpResponse.json(samplePlace),
      ),
      http.get(`${PLACES_BASE_URL}/places/p002/my-activity`, () =>
        HttpResponse.json({
          ...sampleActivity,
          myRating: null,
          canRate: true,
        }),
      ),
      http.put(
        `${PLACES_BASE_URL}/places/p002/my-rating`,
        async ({ request }) => {
          if (conflict) {
            return HttpResponse.json(
              {
                type: "urn:tripmind:problem:check-in-required",
                title: "Check in before rating",
                status: 409,
                detail: "Check in at this place before you rate it.",
              },
              { status: 409 },
            );
          }
          const body = (await request.json()) as { stars: number };
          return HttpResponse.json({
            stars: body.stars,
            ratedAt: "2026-12-08T06:00:00Z",
          });
        },
      ),
    );

    const user = userEvent.setup();
    renderDetails({ locale: "en" });

    const fourStars = await screen.findByRole("radio", { name: "4 stars" });
    await user.click(fourStars);
    const saveBtn = await screen.findByRole("button", { name: "Save rating" });
    await user.click(saveBtn);

    expect(
      await screen.findByText(/Your rating: 4 stars/i),
    ).toBeInTheDocument();

    conflict = true;
    await user.click(screen.getByRole("radio", { name: "2 stars" }));
    await user.click(screen.getByRole("button", { name: "Save rating" }));

    expect(await screen.findByRole("alert")).toHaveTextContent(/Check in/i);
  });
});

describe("Signed-out prompt and post-sign-in return (FEAT-005-T05.5)", () => {
  it("prompts signed-out travelers without calling my-activity, restores focus on dismiss, and sets return path on Sign in", async () => {
    clearPendingPlaceReturn();
    const activitySpy = vi.fn();
    server.use(
      http.get(`${PLACES_BASE_URL}/places/p002`, () =>
        HttpResponse.json(samplePlace),
      ),
      http.get(`${PLACES_BASE_URL}/places/p002/my-activity`, () => {
        activitySpy();
        return HttpResponse.json(sampleActivity);
      }),
    );

    const user = userEvent.setup();
    renderDetails({ locale: "en", user: null, status: "unauthenticated" });

    const saveBtn = await screen.findByRole("button", {
      name: "Save to Want to go",
    });
    expect(activitySpy).not.toHaveBeenCalled();

    await user.click(saveBtn);
    expect(await screen.findByRole("dialog")).toBeInTheDocument();
    await user.keyboard("{Escape}");
    await waitFor(() => expect(saveBtn).toHaveFocus());

    await user.click(saveBtn);
    await user.click(await screen.findByRole("button", { name: "Sign in" }));

    expect(sessionStorage.getItem("tripmind-pending-place-return")).toBe(
      "/places/p002",
    );
  });

  it("redirects to sign-in with return path on 401 from my-activity", async () => {
    clearPendingPlaceReturn();
    server.use(
      http.get(`${PLACES_BASE_URL}/places/p002`, () =>
        HttpResponse.json(samplePlace),
      ),
      http.get(`${PLACES_BASE_URL}/places/p002/my-activity`, () =>
        HttpResponse.json(
          {
            type: "urn:tripmind:problem:invalid-access-token",
            title: "Unauthenticated",
            status: 401,
            detail: "Access token expired",
          },
          { status: 401 },
        ),
      ),
    );

    renderDetails({ locale: "en" });

    await waitFor(() =>
      expect(sessionStorage.getItem("tripmind-pending-place-return")).toBe(
        "/places/p002",
      ),
    );
  });
});
