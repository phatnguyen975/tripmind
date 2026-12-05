import { expect, test } from "@playwright/test";
import {
  checkDbAccount,
  getJourneyEnv,
  runAdminSetup,
  uniqueEmail,
  uniquePassword,
} from "../support/journeyHarness.js";

test.describe("Initial administrator setup against PostgreSQL (FEAT-001-T12.8)", () => {
  test("T12.8-AC1..AC4: provisions two admins once under concurrency, signs them in, skips later setup, and exposes no public endpoint", async ({
    request,
  }) => {
    const { apiUrl } = getJourneyEnv();
    const admin1 = {
      email: uniqueEmail("admin1"),
      displayName: "Initial Admin One",
      password: uniquePassword(),
    };
    const admin2 = {
      email: uniqueEmail("admin2"),
      displayName: "Initial Admin Two",
      password: uniquePassword(),
    };
    const laterAdmin = {
      email: uniqueEmail("admin3"),
      displayName: "Skipped Admin Three",
      password: uniquePassword(),
    };

    // T12.8-AC4: Public HTTP API exposes no administrator setup operation
    const publicSetupRes = await request.post(
      `${apiUrl}/accounts/admin/setup`,
      {
        data: { administrators: [admin1] },
      },
    );
    expect(publicSetupRes.status()).toBe(404);

    // T12.8-AC1: Two concurrent setup invocations provision the pair once
    const [first, second] = await Promise.all([
      runAdminSetup([admin1, admin2]),
      runAdminSetup([admin1, admin2]),
    ]);
    expect([first.provisioned, second.provisioned].sort()).toEqual([
      false,
      true,
    ]);

    const db1 = await checkDbAccount(admin1.email);
    const db2 = await checkDbAccount(admin2.email);
    expect(db1.exists).toBe(true);
    expect(db1.role).toBe("admin");
    expect(db1.status).toBe("active");
    expect(db2.exists).toBe(true);
    expect(db2.role).toBe("admin");
    expect(db2.status).toBe("active");

    // T12.8-AC2: Both configured administrators sign in via HTTP API with admin role
    for (const [idx, admin] of [admin1, admin2].entries()) {
      const signInRes = await request.post(`${apiUrl}/accounts/session`, {
        headers: {
          Origin: "http://127.0.0.1:4173",
          "X-Journey-Client-IP": `127.0.1.${idx + 1}`,
        },
        data: { email: admin.email, password: admin.password },
      });
      expect(signInRes.status()).toBe(200);
      const body = (await signInRes.json()) as {
        account: { role: string };
      };
      expect(body.account.role).toBe("admin");
    }

    // T12.8-AC3: Later setup invocation with different config is skipped
    const later = await runAdminSetup([laterAdmin]);
    expect(later.provisioned).toBe(false);
    const dbLater = await checkDbAccount(laterAdmin.email);
    expect(dbLater.exists).toBe(false);
  });
});
