import { describe, expect, it } from "vitest";
import { postSignInPath } from "./postSignIn";

const momentsKey = "tripmind-pending-moments-return";
const placeKey = "tripmind-pending-place-return";

describe("the destination after signing in", () => {
  it.each(["/moments", "/moments/5b7d9f1a-3c5e-4a7b-9d1f-2e4a6c8e0a24"])(
    "returns to the Moments page %s once",
    (path) => {
      sessionStorage.setItem(momentsKey, path);
      expect(postSignInPath()).toBe(path);
      expect(postSignInPath()).toBe("/account");
    },
  );

  it.each(["https://evil.example/moments", "/moments/../account", "/momentsx"])(
    "ignores the stored return %j",
    (path) => {
      sessionStorage.setItem(momentsKey, path);
      expect(postSignInPath()).toBe("/account");
    },
  );

  it("prefers a place return and forgets the Moments one", () => {
    sessionStorage.setItem(placeKey, "/places/p001");
    sessionStorage.setItem(momentsKey, "/moments");
    expect(postSignInPath()).toBe("/places/p001");
    expect(postSignInPath()).toBe("/account");
  });
});
