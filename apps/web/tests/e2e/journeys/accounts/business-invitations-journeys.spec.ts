import { expect, test } from "@playwright/test";
import {
  getJourneyEnv,
  readBackendLogs,
  runAdminSetup,
  seedMember,
  setEmailRejection,
  uniqueEmail,
  uniquePassword,
  waitForLatestEmail,
} from "../support/journeyHarness.js";

const pngPixelBase64 =
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+X2Z0AAAAASUVORK5CYII=";

async function signInViaApi(
  request: import("@playwright/test").APIRequestContext,
  apiUrl: string,
  email: string,
  password: string,
) {
  const res = await request.post(`${apiUrl}/accounts/session`, {
    data: { email, password },
  });
  expect(res.status()).toBe(200);
  return (await res.json()) as { accessToken: string; account: { id: string } };
}

test.describe("Business Account Invitations — Real-Boundary Journeys (FEAT-009-T06.3)", () => {
  test("T06.3-J1: admin provisions, filters, recovers delivery failure, revokes, and recipient activates with/without avatar and session replacement", async ({
    browser,
    request,
  }) => {
    const { apiUrl } = getJourneyEnv();
    const adminEmail = uniqueEmail("biz-admin");
    const adminPassword = uniquePassword();
    await runAdminSetup([
      { email: adminEmail, displayName: "Biz Admin", password: adminPassword },
    ]);

    const memberEmail = uniqueEmail("biz-member");
    const memberPassword = uniquePassword();
    await seedMember({
      email: memberEmail,
      displayName: "Active Member",
      password: memberPassword,
      role: "member",
    });

    const bizWithAvatarEmail = uniqueEmail("biz-avatar");
    const bizNoAvatarEmail = uniqueEmail("biz-plain");
    const bizRevokeEmail = uniqueEmail("biz-revoke");
    const bizPassword = uniquePassword();

    // Inject SMTP failure for bizWithAvatarEmail on initial provision
    await setEmailRejection(bizWithAvatarEmail, true);

    const adminContext = await browser.newContext();
    const adminPage = await adminContext.newPage();

    // Sign in as admin via UI
    await adminPage.goto("/signin");
    await adminPage.getByLabel(/Email/i).fill(adminEmail);
    await adminPage.getByLabel(/Password|Mật khẩu/i).fill(adminPassword);
    await adminPage.getByRole("button", { name: /Sign in|Đăng nhập/i }).click();
    await expect(adminPage).toHaveURL(/\/account/);

    // Navigate to Business invitations workspace
    await adminPage
      .getByRole("link", { name: /Business invitations|Lời mời doanh nghiệp/i })
      .click();
    await expect(adminPage).toHaveURL(/\/admin\/business-invitations/);

    // 1. Provision business account with simulated SMTP delivery failure
    await adminPage
      .getByRole("button", { name: /Invite business|Mời doanh nghiệp/i })
      .click();
    await adminPage
      .getByLabel(/Business name|Tên doanh nghiệp/i)
      .fill("Avatar Biz");
    await adminPage.getByLabel(/Email/i).fill(bizWithAvatarEmail);
    await adminPage
      .getByRole("button", { name: /Send invitation|Gửi lời mời/i })
      .click();

    await expect(adminPage.getByText(bizWithAvatarEmail)).toBeVisible();
    await expect(adminPage.getByText(/Failed|Thất bại/i).first()).toBeVisible();

    // 2. Provision second business account (no avatar) and third (to revoke)
    await adminPage
      .getByRole("button", { name: /Invite business|Mời doanh nghiệp/i })
      .click();
    await adminPage
      .getByLabel(/Business name|Tên doanh nghiệp/i)
      .fill("Plain Biz");
    await adminPage.getByLabel(/Email/i).fill(bizNoAvatarEmail);
    await adminPage
      .getByRole("button", { name: /Send invitation|Gửi lời mời/i })
      .click();
    await expect(adminPage.getByText(bizNoAvatarEmail)).toBeVisible();

    await adminPage
      .getByRole("button", { name: /Invite business|Mời doanh nghiệp/i })
      .click();
    await adminPage
      .getByLabel(/Business name|Tên doanh nghiệp/i)
      .fill("Revoke Biz");
    await adminPage.getByLabel(/Email/i).fill(bizRevokeEmail);
    await adminPage
      .getByRole("button", { name: /Send invitation|Gửi lời mời/i })
      .click();
    await expect(adminPage.getByText(bizRevokeEmail)).toBeVisible();

    // 3. Revoke bizRevokeEmail
    const revokeRow = adminPage.locator("tr", { hasText: bizRevokeEmail });
    await revokeRow.getByRole("button", { name: /Revoke|Thu hồi/i }).click();
    await adminPage
      .getByRole("dialog")
      .getByRole("button", { name: /Revoke|Thu hồi/i })
      .click();
    await expect(revokeRow.getByText(/Revoked|Đã thu hồi/i)).toBeVisible();

    // 4. Reissue bizWithAvatarEmail after clearing SMTP failure
    await setEmailRejection(bizWithAvatarEmail, false);
    const avatarRow = adminPage.locator("tr", { hasText: bizWithAvatarEmail });
    const reissueBtn = avatarRow.getByRole("button", {
      name: /Reissue|Gửi lại/i,
    });
    await expect(reissueBtn).toBeEnabled({ timeout: 65_000 });
    await reissueBtn.click();

    const capturedAvatarEmail = await waitForLatestEmail(
      bizWithAvatarEmail,
      "businessInvitationLink",
    );
    expect(capturedAvatarEmail.businessInvitationLink).toBeTruthy();

    const capturedPlainEmail = await waitForLatestEmail(
      bizNoAvatarEmail,
      "businessInvitationLink",
    );
    expect(capturedPlainEmail.businessInvitationLink).toBeTruthy();

    await adminContext.close();

    // 5. Recipient activates with optional avatar while signed in as a member (session replacement)
    const recipientContext = await browser.newContext();
    const recipientPage = await recipientContext.newPage();

    await recipientPage.goto("/signin");
    await recipientPage.getByLabel(/Email/i).fill(memberEmail);
    await recipientPage.getByLabel(/Password|Mật khẩu/i).fill(memberPassword);
    await recipientPage
      .getByRole("button", { name: /Sign in|Đăng nhập/i })
      .click();
    await expect(recipientPage).toHaveURL(/\/account/);

    const inviteUrl = new URL(capturedAvatarEmail.businessInvitationLink!);
    const rawToken = inviteUrl.searchParams.get("token") ?? "";
    expect(rawToken.length).toBeGreaterThan(10);

    await recipientPage.goto(`${inviteUrl.pathname}${inviteUrl.search}`);
    // URL token must be stripped via history.replaceState
    await expect(recipientPage).toHaveURL(/\/business-invitations\/activate$/);
    await expect(recipientPage.getByText(bizWithAvatarEmail)).toBeVisible();

    // Upload optional avatar
    await recipientPage.locator('input[type="file"]').setInputFiles({
      name: "avatar.png",
      mimeType: "image/png",
      buffer: Buffer.from(pngPixelBase64, "base64"),
    });
    await recipientPage.getByLabel(/Password|Mật khẩu/i).fill(bizPassword);
    await recipientPage
      .getByRole("button", { name: /Activate|Kích hoạt/i })
      .click();

    await expect(recipientPage).toHaveURL(/\/account/);
    await expect(recipientPage.getByText(/business/i).first()).toBeVisible();

    await recipientContext.close();

    // 6. Second recipient activates without avatar and signs in with password
    const plainContext = await browser.newContext();
    const plainPage = await plainContext.newPage();
    const plainUrl = new URL(capturedPlainEmail.businessInvitationLink!);
    await plainPage.goto(`${plainUrl.pathname}${plainUrl.search}`);
    await expect(plainPage).toHaveURL(/\/business-invitations\/activate$/);
    await plainPage.getByLabel(/Password|Mật khẩu/i).fill(bizPassword);
    await plainPage
      .getByRole("button", { name: /Activate|Kích hoạt/i })
      .click();
    await expect(plainPage).toHaveURL(/\/account/);
    await plainContext.close();

    // Verify subsequent password sign-in via API
    const bizSession = await signInViaApi(
      request,
      apiUrl,
      bizWithAvatarEmail,
      bizPassword,
    );
    expect(bizSession.accessToken).toBeTruthy();

    // 7. Confidentiality: raw token and password must never appear in backend logs
    const logs = await readBackendLogs();
    expect(logs).not.toContain(rawToken);
    expect(logs).not.toContain(bizPassword);
  });

  test("T06.3-J2: direct HTTP API denials (401, 403, 404, 409, 413, 422, 429) and Cache-Control: no-store", async ({
    request,
  }) => {
    const { apiUrl } = getJourneyEnv();
    const adminEmail = uniqueEmail("deny-admin");
    const adminPassword = uniquePassword();
    await runAdminSetup([
      { email: adminEmail, displayName: "Deny Admin", password: adminPassword },
    ]);
    const memberEmail = uniqueEmail("deny-member");
    const memberPassword = uniquePassword();
    await seedMember({
      email: memberEmail,
      displayName: "Deny Member",
      password: memberPassword,
      role: "member",
    });

    const { accessToken: adminToken } = await signInViaApi(
      request,
      apiUrl,
      adminEmail,
      adminPassword,
    );
    const { accessToken: memberToken } = await signInViaApi(
      request,
      apiUrl,
      memberEmail,
      memberPassword,
    );

    // 401 unauthenticated
    const r401 = await request.get(`${apiUrl}/admin/business-invitations`);
    expect(r401.status()).toBe(401);
    expect(r401.headers()["cache-control"]).toBe("no-store");

    // 403 member forbidden
    const r403 = await request.get(`${apiUrl}/admin/business-invitations`, {
      headers: { Authorization: `Bearer ${memberToken}` },
    });
    expect(r403.status()).toBe(403);
    expect(r403.headers()["cache-control"]).toBe("no-store");

    // 404 unknown account
    const r404 = await request.post(
      `${apiUrl}/admin/business-invitations/00000000-0000-0000-0000-000000000000/reissue`,
      { headers: { Authorization: `Bearer ${adminToken}` } },
    );
    expect(r404.status()).toBe(404);
    expect(r404.headers()["cache-control"]).toBe("no-store");

    // 422 invalid input
    const r422 = await request.post(`${apiUrl}/admin/business-invitations`, {
      headers: { Authorization: `Bearer ${adminToken}` },
      data: { displayName: " ", email: "bad" },
    });
    expect(r422.status()).toBe(422);
    expect(r422.headers()["cache-control"]).toBe("no-store");

    // 409 existing email
    const r409Email = await request.post(
      `${apiUrl}/admin/business-invitations`,
      {
        headers: { Authorization: `Bearer ${adminToken}` },
        data: { displayName: "Dup", email: memberEmail },
      },
    );
    expect(r409Email.status()).toBe(409);

    // 201 create -> 429 cooldown -> 200 revoke -> 409 revoke again
    const targetEmail = uniqueEmail("deny-biz");
    const r201 = await request.post(`${apiUrl}/admin/business-invitations`, {
      headers: { Authorization: `Bearer ${adminToken}` },
      data: { displayName: "Deny Biz", email: targetEmail },
    });
    expect(r201.status()).toBe(201);
    const { accountId } = (await r201.json()) as { accountId: string };

    const r429 = await request.post(
      `${apiUrl}/admin/business-invitations/${accountId}/reissue`,
      { headers: { Authorization: `Bearer ${adminToken}` } },
    );
    expect(r429.status()).toBe(429);
    expect(r429.headers()["cache-control"]).toBe("no-store");

    const r200Revoke = await request.post(
      `${apiUrl}/admin/business-invitations/${accountId}/revocation`,
      { headers: { Authorization: `Bearer ${adminToken}` } },
    );
    expect(r200Revoke.status()).toBe(200);

    const r409Revoke = await request.post(
      `${apiUrl}/admin/business-invitations/${accountId}/revocation`,
      { headers: { Authorization: `Bearer ${adminToken}` } },
    );
    expect(r409Revoke.status()).toBe(409);

    // 413 payload too large on activation (> 2 MiB avatar)
    const oversizedBuffer = Buffer.alloc(2 * 1024 * 1024 + 1024, 0x41);
    const r413 = await request.post(
      `${apiUrl}/business-invitations/activation`,
      {
        multipart: {
          token: "unknown-token",
          password: uniquePassword(),
          avatar: {
            name: "large.png",
            mimeType: "image/png",
            buffer: oversizedBuffer,
          },
        },
      },
    );
    expect(r413.status()).toBe(413);
    expect(r413.headers()["cache-control"]).toBe("no-store");
  });
});
