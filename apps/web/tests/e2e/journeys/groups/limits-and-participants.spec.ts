import { expect, test, type Page } from "@playwright/test";
import { getJourneyEnv } from "../support/journeyHarness.js";
import {
  groupsApi,
  MemberSessions,
  prepareGroup,
  readGroupState,
  seedAccount,
  type GroupState,
} from "../support/travelGroups.js";

async function groupState(groupId: string): Promise<GroupState> {
  const state = await readGroupState(groupId);
  expect(state.status).toBe(200);
  return state.body as GroupState;
}

/** Saves an amount through the dialog opened by the named button. */
async function saveAmount(page: Page, trigger: string, amount: string) {
  await page.getByRole("button", { name: trigger }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("textbox", { name: "Số tiền (₫)" }).fill(amount);
  await dialog.getByRole("button", { name: "Lưu" }).click();
  await expect(dialog).toBeHidden();
}

/**
 * Collects every Travel Groups JSON body the page receives. Call the returned
 * function to wait until each captured body has been read.
 */
function captureGroupBodies(page: Page): () => Promise<unknown[]> {
  const pending: Promise<unknown>[] = [];
  const { apiUrl } = getJourneyEnv();
  page.on("response", (response) => {
    if (!response.url().startsWith(`${apiUrl}/groups`)) return;
    if (!response.headers()["content-type"]?.includes("json")) return;
    pending.push(response.json().catch(() => null));
  });
  return () => Promise.all(pending);
}

/** Waits for the trip participants response the group page requests. */
function participantsResponse(page: Page) {
  return page.waitForResponse((response) =>
    response.url().endsWith("/trip-participants"),
  );
}

/** True when one of the bodies is a trip participants response. */
function hasParticipants(bodies: unknown[]): boolean {
  return bodies.some(
    (body) =>
      body !== null &&
      typeof body === "object" &&
      "eligibleParticipants" in body,
  );
}

/** Lists every key under which a value appears anywhere in the bodies. */
function keysHolding(bodies: unknown[], value: number): string[] {
  const keys: string[] = [];
  const visit = (node: unknown, key: string) => {
    if (node === value) keys.push(key);
    if (node && typeof node === "object") {
      for (const [k, v] of Object.entries(node)) visit(v, k);
    }
  };
  bodies.forEach((body) => visit(body, ""));
  return keys;
}

test.describe("Budget, caps and eligible participants across member sessions (FEAT-003-T09.4)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("T09.4-AC-01: Linh sets and changes the budget and Minh sees the change", async () => {
    const [linh, minh] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
    ]);
    const { groupId } = await prepareGroup("Saigon Weekend", linh, [minh]);
    const organizer = await sessions.open(linh);
    const member = await sessions.open(minh);

    await organizer.page.goto(`/groups/${groupId}`);
    await saveAmount(organizer.page, "Đặt ngân sách", "4000000");
    await expect(
      organizer.page
        .getByText(/^Đã lưu ngân sách nhóm 4\.000\.000\s₫\.$/)
        .first(),
    ).toBeVisible();
    expect((await groupState(groupId)).budgetVnd).toBe(4000000);
    await saveAmount(organizer.page, "Đổi ngân sách", "3500000");
    expect((await groupState(groupId)).budgetVnd).toBe(3500000);

    await member.page.goto(`/groups/${groupId}`);
    const limits = member.page.getByRole("region", {
      name: "Giới hạn chi tiêu",
    });
    await expect(limits.getByText(/^3\.500\.000\s₫$/)).toBeVisible();
    await expect(limits.getByRole("button", { name: /ngân sách/ })).toHaveCount(
      0,
    );
  });

  test("T09.4-AC-02: Minh sets, changes and clears his own cap", async () => {
    const [linh, minh] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
    ]);
    const { groupId } = await prepareGroup("Saigon Weekend", linh, [minh]);
    const { page } = await sessions.open(minh);
    await page.goto(`/groups/${groupId}`);
    const limits = page.getByRole("region", { name: "Giới hạn chi tiêu" });
    const minhCap = async () =>
      (await groupState(groupId)).members.find(
        (m) => m.accountId === minh.accountId,
      )?.personalCapVnd;

    await saveAmount(page, "Đặt giới hạn", "900000");
    await expect(limits.getByText(/^900\.000\s₫$/).first()).toBeVisible();
    expect(await minhCap()).toBe(900000);

    await saveAmount(page, "Đổi giới hạn", "700000");
    await expect(limits.getByText(/^700\.000\s₫$/).first()).toBeVisible();
    expect(await minhCap()).toBe(700000);

    await page.getByRole("button", { name: "Đổi giới hạn" }).click();
    await page
      .getByRole("dialog")
      .getByRole("button", { name: "Xóa giới hạn của tôi" })
      .click();
    await expect(
      page.getByText("Đã xóa giới hạn cá nhân của bạn.").first(),
    ).toBeVisible();
    await expect(
      limits.getByRole("button", { name: "Đặt giới hạn" }),
    ).toBeVisible();
    expect(await minhCap()).toBeNull();
  });

  test("T09.4-AC-03 & AC-04: Linh sees an unattributed effective cap and Minh's trip card selects every member", async () => {
    const [linh, minh, an] = await Promise.all([
      seedAccount("Linh"),
      seedAccount("Minh"),
      seedAccount("An"),
    ]);
    const { groupId, tokens } = await prepareGroup("Saigon Weekend", linh, [
      minh,
      an,
    ]);
    const member = await sessions.open(minh);
    await member.page.goto(`/groups/${groupId}`);
    await saveAmount(member.page, "Đặt giới hạn", "800000");
    const anCap = await groupsApi(
      tokens.get(an.accountId) ?? "",
      "PUT",
      `/groups/${groupId}/my-cap`,
      { personalCapVnd: 600000 },
    );
    expect(anCap.status).toBe(200);

    // AC-03: Linh's view carries only her own cap and the lowest cap.
    const organizer = await sessions.open(linh);
    const linhCapture = captureGroupBodies(organizer.page);
    const linhParticipants = participantsResponse(organizer.page);
    await organizer.page.goto(`/groups/${groupId}`);
    const linhLimits = organizer.page.getByRole("region", {
      name: "Giới hạn chi tiêu",
    });
    await expect(linhLimits.getByText(/^600\.000\s₫$/)).toBeVisible();
    await expect(
      linhLimits.getByRole("button", { name: "Đặt giới hạn" }),
    ).toBeVisible();
    await expect(
      linhLimits.getByText("Không hiển thị ai đặt.", { exact: false }),
    ).toBeVisible();
    await expect(linhLimits.getByText(/Minh|An/)).toHaveCount(0);
    await linhParticipants;
    const linhBodies = await linhCapture();
    expect(hasParticipants(linhBodies)).toBe(true);
    expect(keysHolding(linhBodies, 800000)).toEqual([]);
    expect(new Set(keysHolding(linhBodies, 600000))).toEqual(
      new Set(["effectiveCapVnd"]),
    );

    // AC-04: with a budget of 3,000,000 VND, Minh's trip card.
    await saveAmount(organizer.page, "Đặt ngân sách", "3000000");
    const minhCapture = captureGroupBodies(member.page);
    const minhParticipants = participantsResponse(member.page);
    await member.page.reload();
    const trip = member.page.getByRole("region", { name: "Chuyến đi nhóm" });
    for (const name of ["Linh", "Minh", "An"]) {
      await expect(
        trip.getByRole("listitem").filter({ hasText: name }),
      ).toContainText("Được chọn sẵn");
    }
    await expect(trip.getByText("Mọi thành viên đều khả dụng.")).toBeVisible();
    await expect(
      trip.getByText(
        /^Áp dụng: ngân sách 3\.000\.000\s₫ · giới hạn chung 600\.000\s₫$/,
      ),
    ).toBeVisible();
    const minhLimits = member.page.getByRole("region", {
      name: "Giới hạn chi tiêu",
    });
    await expect(minhLimits.getByText(/^800\.000\s₫$/)).toBeVisible();
    await minhParticipants;
    const minhBodies = await minhCapture();
    expect(hasParticipants(minhBodies)).toBe(true);
    expect(new Set(keysHolding(minhBodies, 800000))).toEqual(
      new Set(["myCapVnd"]),
    );
    expect(new Set(keysHolding(minhBodies, 600000))).toEqual(
      new Set(["effectiveCapVnd"]),
    );
  });
});
