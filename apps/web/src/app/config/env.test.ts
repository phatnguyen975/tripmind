import { describe, expect, it } from "vitest";
import { parseEnv, type RawViteEnv } from "@/app/config/env";

describe("parseEnv", () => {
  it("defaults VITE_API_BASE_URL to local backend in dev or test", () => {
    const env = parseEnv({ DEV: true, MODE: "test" });
    expect(env.apiBaseUrl).toBe("http://localhost:8080");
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

  it("treats VITE_GOOGLE_CLIENT_ID as optional and trims non-empty values", () => {
    const omitted = parseEnv({ DEV: true, MODE: "test" });
    expect(omitted.googleClientId).toBeUndefined();

    const blank = parseEnv({
      VITE_GOOGLE_CLIENT_ID: "   ",
      DEV: true,
      MODE: "test",
    });
    expect(blank.googleClientId).toBeUndefined();

    const configured = parseEnv({
      VITE_GOOGLE_CLIENT_ID: "  123456-abc.apps.googleusercontent.com  ",
      DEV: false,
      MODE: "production",
      VITE_API_BASE_URL: "https://api.tripmind.example",
    });
    expect(configured.googleClientId).toBe(
      "123456-abc.apps.googleusercontent.com",
    );
  });
});

describe("parseEnv map tile endpoint (T05.4-A)", () => {
  const OSM = "https://tile.openstreetmap.org/{z}/{x}/{y}.png";

  it("defaults VITE_MAP_TILE_URL to the OpenStreetMap standard tiles", () => {
    expect(parseEnv({ DEV: true, MODE: "test" }).mapTileUrl).toBe(OSM);
    expect(
      parseEnv({ VITE_MAP_TILE_URL: "   ", DEV: true, MODE: "test" })
        .mapTileUrl,
    ).toBe(OSM);
  });

  it("accepts and trims a configured tile endpoint", () => {
    const env = parseEnv({
      VITE_MAP_TILE_URL: "  https://tiles.example.org/{z}/{x}/{y}.png  ",
      DEV: true,
      MODE: "test",
    });
    expect(env.mapTileUrl).toBe("https://tiles.example.org/{z}/{x}/{y}.png");
  });

  it.each([
    ["a value that is not a URL", "tiles"],
    ["a URL without the tile placeholders", "https://tiles.example.org/a.png"],
    ["a URL missing one placeholder", "https://tiles.example.org/{z}/{x}.png"],
    ["a non-HTTP URL", "ftp://tiles.example.org/{z}/{x}/{y}.png"],
  ])("rejects %s", (_name, value) => {
    expect(() =>
      parseEnv({ VITE_MAP_TILE_URL: value, DEV: true, MODE: "test" }),
    ).toThrow(/VITE_MAP_TILE_URL/);
  });
});

describe("parseEnv Agent Mode switch", () => {
  const production = {
    VITE_API_BASE_URL: "https://api.tripmind.example",
    DEV: false,
    MODE: "production",
  };

  it("is on for `true` or in development, and off otherwise", () => {
    const agentMode = (raw: RawViteEnv) => parseEnv(raw).agentMode;
    expect({
      enabled: agentMode({ ...production, VITE_AGENT_MODE: "true" }),
      development: agentMode({ DEV: true, MODE: "development" }),
      unset: agentMode(production),
      disabled: agentMode({ ...production, VITE_AGENT_MODE: "false" }),
      otherValue: agentMode({ ...production, VITE_AGENT_MODE: "1" }),
    }).toEqual({
      enabled: true,
      development: true,
      unset: false,
      disabled: false,
      otherValue: false,
    });
  });

  it("is turned on explicitly for Vitest", () => {
    expect(import.meta.env.VITE_AGENT_MODE).toBe("true");
  });
});
