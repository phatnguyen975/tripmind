import { afterEach, describe, expect, it, vi } from "vitest";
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

describe("parseEnv build revision (FEAT-013-T03.1)", () => {
  const SHA = "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903";
  const BUILT_AT = "2026-12-19T12:20:00Z";
  const local: RawViteEnv = { DEV: true, MODE: "test" };
  const failureOf = (raw: RawViteEnv): string => {
    try {
      parseEnv(raw);
    } catch (error) {
      return (error as Error).message;
    }
    return "";
  };

  it("returns the trimmed full SHA and its first 8 characters", () => {
    const env = parseEnv({ ...local, VITE_APP_REVISION: `  ${SHA}\n` });
    expect(env.appRevision).toBe(SHA);
    expect(env.appShortRevision).toBe("07f990ef");
  });

  it("accepts the dev marker", () => {
    const env = parseEnv({ ...local, VITE_APP_REVISION: "dev" });
    expect(env.appRevision).toBe("dev");
    expect(env.appShortRevision).toBe("dev");
  });

  it.each<[string, RawViteEnv]>([
    ["development", { DEV: true, MODE: "development" }],
    ["test", { DEV: false, MODE: "test" }],
    [
      "production",
      {
        DEV: false,
        MODE: "production",
        VITE_API_BASE_URL: "https://api.tripmind.example",
      },
    ],
  ])("defaults unset and blank build settings in %s mode", (_mode, raw) => {
    const unset = parseEnv(raw);
    const blank = parseEnv({
      ...raw,
      VITE_APP_REVISION: "   ",
      VITE_APP_BUILT_AT: "   ",
    });
    for (const env of [unset, blank]) {
      expect(env.appRevision).toBe("dev");
      expect(env.appShortRevision).toBe("dev");
      expect(env.appBuiltAt).toBeNull();
    }
  });

  it.each([BUILT_AT, "2026-12-19T12:20:00.123Z"])(
    "returns the build time %s unchanged",
    (builtAt) => {
      const env = parseEnv({ ...local, VITE_APP_BUILT_AT: builtAt });
      expect(env.appBuiltAt).toBe(builtAt);
    },
  );

  it.each([
    ["uppercase", SHA.toUpperCase()],
    ["39 characters", SHA.slice(0, 39)],
    ["41 characters", `${SHA}a`],
    ["non-hexadecimal", `g${SHA.slice(1)}`],
    ["another word", "latest"],
    ["capitalised dev", "DEV"],
  ])("rejects a revision that is %s without echoing it", (_case, value) => {
    const message = failureOf({ ...local, VITE_APP_REVISION: value });
    expect(message).toContain("VITE_APP_REVISION");
    expect(message).not.toContain(value);
  });

  it.each([
    ["a UTC offset", "2026-12-19T19:20:00+07:00"],
    ["a space separator", "2026-12-19 12:20:00Z"],
    ["no seconds", "2026-12-19T12:20Z"],
    ["an impossible date", "2026-02-30T12:20:00Z"],
    ["free text", "yesterday"],
  ])("rejects a build time with %s without echoing it", (_case, value) => {
    const message = failureOf({ ...local, VITE_APP_BUILT_AT: value });
    expect(message).toContain("VITE_APP_BUILT_AT");
    expect(message).not.toContain(value);
  });
});

describe("getAppEnv build settings (FEAT-013-T03.1)", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
  });

  it("passes the build revision and time from import.meta.env", async () => {
    const sha = "07f990eff2e17a8e1ce24cb2ddcb896e39bc8903";
    vi.stubEnv("VITE_APP_REVISION", sha);
    vi.stubEnv("VITE_APP_BUILT_AT", "2026-12-19T12:20:00Z");
    vi.resetModules();
    const { getAppEnv } = await import("@/app/config/env");
    expect(getAppEnv().appRevision).toBe(sha);
    expect(getAppEnv().appBuiltAt).toBe("2026-12-19T12:20:00Z");
  });
});
