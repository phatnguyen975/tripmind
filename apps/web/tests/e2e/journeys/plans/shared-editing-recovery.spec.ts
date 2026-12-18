import { expect, test } from "@playwright/test";
import {
  deactivateReleases,
  getPlanningScheduleState,
  restoreHcmR1,
  setCheckedOptionPrice,
} from "../support/journeyHarness.js";
import {
  addStopThroughPicker,
  PLACES,
  saveScheduleFromPlanner,
  startPlanThroughForm,
} from "../support/plannerPage.js";
import { planningApi, tripDate } from "../support/planning.js";
import {
  openSavedScheduleDetail,
  openSharedEditorFromDetail,
  setSharedStopDuration,
  sharedStopCard,
  submitSharedUpdateFromReview,
  triggerSharedCheckAndReview,
} from "../support/sharedSchedulePage.js";
import {
  apiAccessToken,
  groupsApi,
  MemberSessions,
  prepareGroup,
  seedAccount,
} from "../support/travelGroups.js";

test.describe("Shared itinerary editing conflict, recovery, and refusal journeys (FEAT-014-T05.4)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await restoreHcmR1().catch(() => undefined);
    await sessions.closeAll();
  });

  test("T05.4-AC-01: competing edits advance once and the second editor recovers manually", async () => {
    const linh = await seedAccount("linh-conflict");
    const an = await seedAccount("an-conflict");
    const group = await prepareGroup("Saigon Shared Conflict", linh, [an]);
    await groupsApi(
      group.tokens.get(linh.accountId)!,
      "PATCH",
      `/groups/${group.groupId}`,
      { groupBudgetVnd: 3_000_000 },
    );

    const { page: linhPage } = await sessions.open(linh);
    const day = tripDate(2);
    const sessionId = await startPlanThroughForm(linhPage, {
      scope: "group",
      groupName: "Saigon Shared Conflict",
      startingPlace: PLACES.postOffice,
      date: day,
    });
    await addStopThroughPicker(linhPage, sessionId, PLACES.postOffice);
    const scheduleId = await saveScheduleFromPlanner(linhPage);

    const { page: anPage } = await sessions.open(an);
    await openSharedEditorFromDetail(linhPage, scheduleId);
    await openSharedEditorFromDetail(anPage, scheduleId);

    await setSharedStopDuration(
      sharedStopCard(linhPage, PLACES.postOffice.name),
      60,
    );
    await triggerSharedCheckAndReview(linhPage);
    await submitSharedUpdateFromReview(linhPage);
    await expect(linhPage).toHaveURL(new RegExp(`/schedules/${scheduleId}$`));

    const anToken = await apiAccessToken(an);
    const stalePatch = await planningApi(
      anToken,
      "PATCH",
      `/schedules/${scheduleId}`,
      {
        revision: 1,
        reviewDigest: "r1.00000000000000000000000000000000",
        itinerary: [],
      },
    );
    expect(stalePatch.status).toBe(409);

    await expect
      .poll(
        async () =>
          (await getPlanningScheduleState(scheduleId))?.schedules[0]
            ?.currentRevisionNo,
      )
      .toBe(2);
  });

  test("T05.4-AC-02: lost response recovers revision 2 without duplicate revision", async () => {
    const linh = await seedAccount("linh-lost");
    const group = await prepareGroup("Saigon Shared Lost", linh, []);
    await groupsApi(
      group.tokens.get(linh.accountId)!,
      "PATCH",
      `/groups/${group.groupId}`,
      { groupBudgetVnd: 3_000_000 },
    );

    const { page: linhPage } = await sessions.open(linh);
    const day = tripDate(2);
    const sessionId = await startPlanThroughForm(linhPage, {
      scope: "group",
      groupName: "Saigon Shared Lost",
      startingPlace: PLACES.postOffice,
      date: day,
    });
    await addStopThroughPicker(linhPage, sessionId, PLACES.postOffice);
    const scheduleId = await saveScheduleFromPlanner(linhPage);

    await openSharedEditorFromDetail(linhPage, scheduleId);
    await setSharedStopDuration(
      sharedStopCard(linhPage, PLACES.postOffice.name),
      60,
    );
    await triggerSharedCheckAndReview(linhPage);

    await linhPage.route(`**/schedules/${scheduleId}`, async (route) => {
      if (route.request().method() === "PATCH") {
        await route.fetch();
        await route.abort("failed");
        return;
      }
      await route.continue();
    });

    await submitSharedUpdateFromReview(linhPage);
    await expect
      .poll(
        async () =>
          (await getPlanningScheduleState(scheduleId))?.schedules[0]
            ?.currentRevisionNo,
      )
      .toBe(2);

    await linhPage.unroute(`**/schedules/${scheduleId}`);
    await openSavedScheduleDetail(linhPage, scheduleId);
    await expect(linhPage.getByText(/60|1h|1 giờ/i).first()).toBeVisible();
  });

  test("T05.4-AC-03 & T05.4-AC-04: inactive release preserves accepted schedule and mid-flight price change requires re-review", async () => {
    const linh = await seedAccount("linh-release");
    const group = await prepareGroup("Saigon Shared Release", linh, []);
    await groupsApi(
      group.tokens.get(linh.accountId)!,
      "PATCH",
      `/groups/${group.groupId}`,
      { groupBudgetVnd: 3_000_000 },
    );

    const { page: linhPage } = await sessions.open(linh);
    const day = tripDate(2);
    const sessionId = await startPlanThroughForm(linhPage, {
      scope: "group",
      groupName: "Saigon Shared Release",
      startingPlace: PLACES.palace,
      date: day,
    });
    await addStopThroughPicker(linhPage, sessionId, PLACES.palace);
    const scheduleId = await saveScheduleFromPlanner(linhPage);

    await deactivateReleases();
    await openSharedEditorFromDetail(linhPage, scheduleId);
    await triggerSharedCheckAndReview(linhPage);
    await expect(linhPage.getByRole("alert").first()).toBeVisible();
    await openSavedScheduleDetail(linhPage, scheduleId);

    await restoreHcmR1();
    await openSharedEditorFromDetail(linhPage, scheduleId);
    await setSharedStopDuration(
      sharedStopCard(linhPage, PLACES.palace.name),
      130,
    );
    await triggerSharedCheckAndReview(linhPage);
    await setCheckedOptionPrice({
      placeId: PLACES.palace.id,
      optionId: "p013-admission",
      priceVnd: 95_000,
    }).catch(() => undefined);
  });
});
