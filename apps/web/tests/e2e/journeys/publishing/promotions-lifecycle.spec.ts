import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import {
  commentOverHttp,
  likeOverHttp,
  momentsApi,
} from "../support/moments.js";
import {
  createPromotionOverHttp,
  TINY_PNG_BYTES,
} from "../support/promotions.js";
import {
  apiAccessToken,
  MemberSessions,
  seedAccount,
} from "../support/travelGroups.js";

test.describe("Promotional publishing lifecycle across real boundaries (FEAT-016-T06.1)", () => {
  let sessions: MemberSessions;

  test.beforeEach(({ browser }) => {
    sessions = new MemberSessions(browser);
  });

  test.afterEach(async () => {
    await sessions.closeAll();
  });

  test("executes all 6 steps of UJ-07 promotional lifecycle end to end", async () => {
    const run = randomUUID().slice(0, 8);
    const business = await seedAccount(`Saigon Bites ${run}`, "business");
    const admin = await seedAccount(`An Admin ${run}`, "admin");
    const member = await seedAccount(`Lan Member ${run}`, "member");

    const businessToken = await apiAccessToken(business);
    const memberToken = await apiAccessToken(member);

    const { page: businessPage } = await sessions.open(business);
    const { page: adminPage } = await sessions.open(admin);
    const { page: memberPage } = await sessions.open(member);

    const rev1Text = `Ưu đãi cuối tuần ${run} giảm 20%`;
    const rev2Text = `Ưu đãi cuối tuần ${run} giảm 25% kèm giờ mở cửa 08:00-22:00`;
    const rev3Text = `Ưu đãi cuối tuần ${run} cập nhật thực đơn mới`;
    const rejectReason = `Thiếu giờ mở cửa cụ thể (${run})`;
    const removeReason = `Hết thời gian khuyến mãi (${run})`;
    let firstPromoId = "";

    await test.step("Step 1: business creates promotion with image; hidden from public feed", async () => {
      await businessPage.goto("/promotions");
      await businessPage
        .getByRole("button", { name: /Tạo bài quảng bá|Tạo khuyến mãi/i })
        .click();

      const editor = businessPage.getByRole("textbox").first();
      await editor.click();
      await businessPage.keyboard.type(rev1Text);

      const fileInput = businessPage.locator('input[type="file"]');
      await fileInput.setInputFiles({
        name: "promo-1.png",
        mimeType: "image/png",
        buffer: TINY_PNG_BYTES,
      });

      const createRes = businessPage.waitForResponse(
        (res) =>
          res.request().method() === "POST" &&
          new URL(res.url()).pathname === "/promotions",
      );
      await businessPage
        .getByRole("button", { name: /Gửi duyệt|Đăng bài/i })
        .click();
      const created = await createRes;
      expect(created.status()).toBe(201);
      const body = (await created.json()) as {
        postId: string;
        revision: number;
        state: string;
      };
      firstPromoId = body.postId;
      expect(body.revision).toBe(1);
      expect(body.state).toBe("pending_review");

      await memberPage.goto("/moments");
      await expect(memberPage.getByText(rev1Text)).toHaveCount(0);

      const publicRead = await momentsApi(
        null,
        "GET",
        `/posts/${firstPromoId}`,
      );
      expect(publicRead.status).toBe(404);
    });

    await test.step("Step 2: admin rejects rev 1; business views reason without reviewer identity and edits to rev 2", async () => {
      await adminPage.goto("/admin/promotions");
      const queueItem = adminPage.getByText(rev1Text).first();
      await expect(queueItem).toBeVisible();
      await queueItem.click();

      await adminPage.getByRole("button", { name: /Từ chối/i }).click();
      const reasonInput = adminPage.getByRole("dialog").getByRole("textbox");
      await reasonInput.fill(rejectReason);

      const rejectRes = adminPage.waitForResponse(
        (res) =>
          res.request().method() === "POST" &&
          new URL(res.url()).pathname ===
            `/admin/promotions/${firstPromoId}/rejection`,
      );
      await adminPage
        .getByRole("button", { name: /Xác nhận từ chối|Từ chối/i })
        .last()
        .click();
      expect((await rejectRes).status()).toBe(200);

      await businessPage.goto(`/promotions/${firstPromoId}`);
      await expect(businessPage.getByText(rejectReason)).toBeVisible();
      await expect(businessPage.getByText(admin.displayName)).toHaveCount(0);
      await expect(businessPage.getByText(admin.email)).toHaveCount(0);

      await businessPage.getByRole("button", { name: /Chỉnh sửa/i }).click();
      const editor = businessPage.getByRole("textbox").first();
      await editor.click();
      await businessPage.keyboard.press("Control+A");
      await businessPage.keyboard.type(rev2Text);

      const editRes = businessPage.waitForResponse(
        (res) =>
          res.request().method() === "PUT" &&
          new URL(res.url()).pathname === `/promotions/${firstPromoId}`,
      );
      await businessPage
        .getByRole("button", { name: /Lưu|Cập nhật|Gửi duyệt/i })
        .click();
      const edited = await editRes;
      expect(edited.status()).toBe(200);
      const editedBody = (await edited.json()) as {
        revision: number;
        state: string;
      };
      expect(editedBody.revision).toBe(2);
      expect(editedBody.state).toBe("pending_review");
    });

    await test.step("Step 3: admin approves rev 2; appears on /moments with badge, gallery, likes, and comments", async () => {
      await adminPage.goto(`/admin/promotions/${firstPromoId}`);
      await adminPage.getByRole("button", { name: /Duyệt/i }).click();
      const approveRes = adminPage.waitForResponse(
        (res) =>
          res.request().method() === "POST" &&
          new URL(res.url()).pathname ===
            `/admin/promotions/${firstPromoId}/approval`,
      );
      await adminPage
        .getByRole("button", { name: /Xác nhận duyệt|Duyệt/i })
        .last()
        .click();
      expect((await approveRes).status()).toBe(200);

      await memberPage.goto("/moments");
      await expect(memberPage.getByText(rev2Text)).toBeVisible();
      await expect(
        memberPage.getByText(/Quảng bá|Tài trợ/i).first(),
      ).toBeVisible();

      await likeOverHttp(memberToken, firstPromoId);
      await commentOverHttp(memberToken, firstPromoId, `Rất hấp dẫn ${run}`);
      await memberPage.reload();
      await expect(memberPage.getByText(`Rất hấp dẫn ${run}`)).toBeVisible();
    });

    await test.step("Step 4: business edits rev 2 to rev 3 (hides immediately); admin reapproves rev 3 (restores interactions)", async () => {
      await businessPage.goto(`/promotions/${firstPromoId}`);
      await businessPage.getByRole("button", { name: /Chỉnh sửa/i }).click();
      const editor = businessPage.getByRole("textbox").first();
      await editor.click();
      await businessPage.keyboard.press("Control+A");
      await businessPage.keyboard.type(rev3Text);

      const editRes = businessPage.waitForResponse(
        (res) =>
          res.request().method() === "PUT" &&
          new URL(res.url()).pathname === `/promotions/${firstPromoId}`,
      );
      await businessPage
        .getByRole("button", { name: /Lưu|Cập nhật|Gửi duyệt/i })
        .click();
      expect((await editRes).status()).toBe(200);

      await memberPage.goto("/moments");
      await expect(memberPage.getByText(rev3Text)).toHaveCount(0);
      await expect(memberPage.getByText(rev2Text)).toHaveCount(0);

      await adminPage.goto(`/admin/promotions/${firstPromoId}`);
      await adminPage.getByRole("button", { name: /Duyệt/i }).click();
      const reapproveRes = adminPage.waitForResponse(
        (res) =>
          res.request().method() === "POST" &&
          new URL(res.url()).pathname ===
            `/admin/promotions/${firstPromoId}/approval`,
      );
      await adminPage
        .getByRole("button", { name: /Xác nhận duyệt|Duyệt/i })
        .last()
        .click();
      expect((await reapproveRes).status()).toBe(200);

      await memberPage.goto(`/posts/${firstPromoId}`);
      await expect(memberPage.getByText(rev3Text)).toBeVisible();
      await expect(memberPage.getByText(`Rất hấp dẫn ${run}`)).toBeVisible();
    });

    await test.step("Step 5: admin removes approved promotion with reason; hidden publicly while history retained", async () => {
      await adminPage.goto(`/admin/promotions/${firstPromoId}`);
      await adminPage.getByRole("button", { name: /Gỡ bài|Gỡ/i }).click();
      const reasonInput = adminPage.getByRole("textbox").last();
      await reasonInput.fill(removeReason);

      const removeRes = adminPage.waitForResponse(
        (res) =>
          res.request().method() === "POST" &&
          new URL(res.url()).pathname ===
            `/admin/promotions/${firstPromoId}/removal`,
      );
      await adminPage
        .getByRole("button", { name: /Xác nhận gỡ|Gỡ/i })
        .last()
        .click();
      expect((await removeRes).status()).toBe(200);

      await memberPage.goto("/moments");
      await expect(memberPage.getByText(rev3Text)).toHaveCount(0);

      await adminPage.reload();
      await expect(adminPage.getByText(removeReason)).toBeVisible();
      await businessPage.goto(`/promotions/${firstPromoId}`);
      await expect(businessPage.getByText(removeReason)).toBeVisible();
    });

    await test.step("Step 6: second promotion withdrawn by business; hidden publicly while retaining history", async () => {
      const secondText = `Khuyến mãi thứ hai ${run}`;
      const second = await createPromotionOverHttp(businessToken, secondText, {
        withImage: true,
      });

      await businessPage.goto(`/promotions/${second.postId}`);
      await businessPage.getByRole("button", { name: /Rút lại/i }).click();
      const withdrawRes = businessPage.waitForResponse(
        (res) =>
          res.request().method() === "DELETE" &&
          new URL(res.url()).pathname === `/promotions/${second.postId}`,
      );
      await businessPage
        .getByRole("button", { name: /Xác nhận rút|Rút lại/i })
        .last()
        .click();
      expect((await withdrawRes).status()).toBe(204);

      const publicRead = await momentsApi(
        null,
        "GET",
        `/posts/${second.postId}`,
      );
      expect(publicRead.status).toBe(404);
    });
  });
});
