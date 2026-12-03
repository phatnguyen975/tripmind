import { describe, expect, it } from "vitest";
import { parseEnv } from "@/app/config/env";

describe("parseEnv", () => {
  it("defaults VITE_API_BASE_URL to local backend in dev or test", () => {
    const env = parseEnv({ DEV: true, MODE: "test" });
    expect(env.apiBaseUrl).toBe("http://127.0.0.1:8080");
  });

  it("accepts a valid configured VITE_API_BASE_URL and strips trailing slash", () => {
    const env = parseEnv({
      VITE_API_BASE_URL: "https://api.tripmind.example/",
      DEV: false,
      MODE: "production",
    });
    expect(env.apiBaseUrl).toBe("https://api.tripmind.example");
  });

  it("rejects malformed VITE_API_BASE_URL", () => {
    expect(() =>
      parseEnv({
        VITE_API_BASE_URL: "not-a-valid-url",
        DEV: true,
        MODE: "development",
      }),
    ).toThrow(/VITE_API_BASE_URL/);
  });

  it("requires VITE_API_BASE_URL in production mode", () => {
    expect(() => parseEnv({ DEV: false, MODE: "production" })).toThrow(
      /VITE_API_BASE_URL/,
    );
  });
});
