import { expect, it } from "vitest";
import { adminAccess } from "./adminAccess";

it.each([
  ["restoring", undefined, null, "restoring"],
  ["unauthenticated", undefined, null, "signedOut"],
  ["authenticated", "admin", "unauthenticated", "signedOut"],
  ["authenticated", "member", null, "denied"],
  ["authenticated", "business", null, "denied"],
  ["authenticated", "admin", "accessDenied", "denied"],
  ["authenticated", "admin", null, "granted"],
  ["authenticated", "admin", "error", "granted"],
  ["authenticated", "admin", "invalidListQuery", "granted"],
] as const)("reads %s %s with %s as %s", (status, role, problem, access) => {
  expect(adminAccess(status, role, problem)).toBe(access);
});
