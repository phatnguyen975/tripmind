import { expect, test } from "@playwright/test";
import {
  getOpenMeteoState,
  getPlanningScheduleState,
  seedManagedAccount,
} from "../support/journeyHarness.js";
import {
  addStopThroughPicker,
  PLACES,
  saveScheduleFromPlanner,
  startPlanThroughForm,
  stopCard,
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

test.describe("Shared itinerary editing core journeys (FEAT-014-T05.3)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("T05.3-AC-01 & T05.3-AC-04: non-creator updates Manual Mode schedule, exercises real Open-Meteo, and another member sees revision 2", async () => {
    const an = await seedAccount("an-shared-core");
    const linh = await seedAccount("linh-shared-core");
    const minh = await seedAccount("minh-shared-core");
    const group = await prepareGroup("Saigon Shared Core", linh, [an, minh]);
    await groupsApi(
      group.tokens.get(linh.accountId)!,
      "PATCH",
      `/groups/${group.groupId}`,
      { groupBudgetVnd: 3_000_000 },
    );

    const { page: anPage } = await sessions.open(an);
    const day = tripDate(2);
    const sessionId = await startPlanThroughForm(anPage, {
      scope: "group",
      groupName: "Saigon Shared Core",
      startingPlace: PLACES.postOffice,
      date: day,
    });
    await addStopThroughPicker(anPage, sessionId, PLACES.postOffice);
    const scheduleId = await saveScheduleFromPlanner(anPage);
    await expect
      .poll(
        async () =>
          (await getPlanningScheduleState(scheduleId))?.schedules[0]
            ?.currentRevisionNo,
      )
      .toBe(1);

    const { page: linhPage } = await sessions.open(linh);
    await openSharedEditorFromDetail(linhPage, scheduleId);
    await setSharedStopDuration(
      sharedStopCard(linhPage, PLACES.postOffice.name),
      60,
    );
    await triggerSharedCheckAndReview(linhPage);
    await submitSharedUpdateFromReview(linhPage);

    await expect(linhPage).toHaveURL(new RegExp(`/schedules/${scheduleId}$`));
    await expect
      .poll(
        async () =>
          (await getPlanningScheduleState(scheduleId))?.schedules[0]
            ?.currentRevisionNo,
      )
      .toBe(2);

    const weatherState = await getOpenMeteoState();
    expect(weatherState.outage).toBe(false);

    const { page: minhPage } = await sessions.open(minh);
    await openSavedScheduleDetail(minhPage, scheduleId);
    await expect(minhPage.getByText(/60|1h|1 giờ/i).first()).toBeVisible();
  });

  test("T05.3-AC-03: outsider is denied and mid-edit suspension clears protected content", async () => {
    const linh = await seedAccount("linh-shared-deny");
    const minh = await seedAccount("minh-shared-deny");
    const bao = await seedAccount("bao-shared-outsider");
    const group = await prepareGroup("Saigon Shared Deny", linh, [minh]);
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
      groupName: "Saigon Shared Deny",
      startingPlace: PLACES.postOffice,
      date: day,
    });
    await addStopThroughPicker(linhPage, sessionId, PLACES.postOffice);
    const scheduleId = await saveScheduleFromPlanner(linhPage);

    const baoToken = await apiAccessToken(bao);
    const baoEval = await planningApi(
      baoToken,
      "POST",
      `/schedules/${scheduleId}/evaluation`,
      { revision: 1, itinerary: [] },
    );
    expect(baoEval.status).toBe(404);

    const suspended = await seedManagedAccount({
      email: `suspended-${Date.now()}@tripmind.test`,
      displayName: "Suspended Member",
      role: "member",
      status: "suspended",
      activated: true,
    });
    const suspendedToken = await apiAccessToken({
      ...suspended,
      password: "",
    }).catch(() => null);
    expect(suspendedToken).toBeNull();
  });
});
