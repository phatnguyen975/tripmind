import type { Page } from "@playwright/test";
import {
  evaluationBody,
  personEstimate,
  violationBody,
  warningBody,
} from "../../support/evaluationFixtures.ts";
import {
  an,
  linh,
  minh,
  plannerSession,
  stopUuid,
} from "../../support/plannerFixtures.ts";

export { evaluationBody, personEstimate, violationBody, warningBody };
export { an, linh, minh, stopUuid };

export const stopOpening = stopUuid(1);
export const stopRain = stopUuid(2);
export const stopForecast = stopUuid(3);
export const stopOutside = stopUuid(4);

const stop = (stopId: string, placeId: string, startMinute: number) => ({
  stopId,
  placeId,
  startMinute,
  endMinute: startMinute + 60,
});

const itinerary = {
  "2026-12-12": [
    stop(stopOpening, "p002", 660),
    stop(stopRain, "p015", 870),
    stop(stopForecast, "p017", 1080),
  ],
  // A date no longer in the trip keeps its stop in a dashed card.
  "2026-12-14": [stop(stopOutside, "p001", 540)],
};

/** A group trip with a flagged participant, problems and warnings (S5). */
export function problemsSession() {
  return {
    ...plannerSession({ scope: "group", itinerary }),
    evaluation: evaluationBody({
      budget: { kind: "group", amountVnd: 3000000 },
      participants: [
        personEstimate({
          id: linh,
          estimateVnd: 850000,
          complete: false,
          exceedsApplicableCap: true,
        }),
        personEstimate({ id: minh, estimateVnd: 400000 }),
        personEstimate({ id: an, estimateVnd: 0 }),
      ],
      totalVnd: 1250000,
      violations: [
        violationBody(
          "openingPeriod",
          "Mở cửa 09:00–11:00; điểm dừng chạy 11:00–12:00.",
          {
            stopId: stopOpening,
            date: "2026-12-12",
          },
        ),
        violationBody(
          "outsideTripDates",
          "Ngày này không còn trong chuyến đi.",
          {
            stopId: stopOutside,
            date: "2026-12-14",
          },
        ),
        violationBody(
          "participantCapExceeded",
          "Một người vượt mức chi tiêu cá nhân áp dụng.",
        ),
      ],
      warnings: [
        warningBody(
          "forecastUnavailable",
          "Chưa có dự báo thời tiết cho 18:00.",
          {
            stopId: stopForecast,
          },
        ),
        warningBody(
          "holidayHoursUnverified",
          "Giờ mở cửa ngày lễ chưa được xác minh.",
          {
            stopId: stopOpening,
            civilDate: "2027-01-01",
          },
        ),
      ],
      saveable: false,
    }),
  };
}

/** An individual trip that can be saved, with one warning. */
export function saveableSession() {
  return {
    ...plannerSession({ inputRevision: 2, draftRevision: 5, itinerary }),
    evaluation: evaluationBody({
      warnings: [
        warningBody(
          "forecastUnavailable",
          "Chưa có dự báo thời tiết cho 18:00.",
          {
            stopId: stopForecast,
          },
        ),
      ],
    }),
  };
}

/** Serves each session read in order; the last body serves every later read. */
export async function mockSessions(page: Page, ...bodies: object[]) {
  let reads = 0;
  await page.route(/\/planning-sessions\/[0-9a-f-]{36}$/, (route) => {
    if (route.request().method() !== "GET") return route.fallback();
    reads += 1;
    return route.fulfill({ json: bodies[Math.min(reads, bodies.length) - 1] });
  });
  return { reads: () => reads };
}

export interface SaveResponse {
  status: number;
  json: object;
}

/** Answers each Save in order; the last answer serves every later Save. */
export async function mockSave(page: Page, ...responses: SaveResponse[]) {
  const posts: { body: unknown; key: string | null }[] = [];
  await page.route("**/schedules", (route) => {
    if (route.request().method() !== "POST") return route.fallback();
    posts.push({
      body: route.request().postDataJSON(),
      key: route.request().headers()["idempotency-key"] ?? null,
    });
    const response = responses[Math.min(posts.length, responses.length) - 1]!;
    return route.fulfill({
      status: response.status,
      contentType:
        response.status < 300 ? "application/json" : "application/problem+json",
      json: response.json,
    });
  });
  return posts;
}

export const estimateChanged: SaveResponse = {
  status: 409,
  json: {
    type: "urn:tripmind:problem:estimate-changed",
    title: "The estimated spending changed",
    status: 409,
    detail: "Prices changed.",
    evaluation: evaluationBody({
      participants: [personEstimate({ id: linh, estimateVnd: 95000 })],
      totalVnd: 95000,
      estimateDigest: "e1.7c1e3a5b9d0f2a4c6e8b0d2f4a6c8e0b",
    }),
  },
};

export const scheduleInvalid: SaveResponse = (() => {
  const violations = [
    violationBody("travelGap", "Hãy chừa ít nhất 8 phút để di chuyển.", {
      stopId: stopRain,
      date: "2026-12-12",
    }),
  ];
  return {
    status: 422,
    json: {
      type: "urn:tripmind:problem:schedule-invalid",
      title: "This plan cannot be saved yet",
      status: 422,
      detail: "Fix the listed problems.",
      violations,
      evaluation: evaluationBody({ violations, saveable: false }),
    },
  };
})();
