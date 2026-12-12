import { z } from "zod";

const DEFAULT_DEV_API_BASE_URL = "http://localhost:8080";
const DEFAULT_MAP_TILE_URL = "https://tile.openstreetmap.org/{z}/{x}/{y}.png";

const envSchema = z.object({
  apiBaseUrl: z
    .string()
    .url("VITE_API_BASE_URL must be a valid URL.")
    .transform((value) => value.replace(/\/+$/, "")),
  googleClientId: z.string().min(1).optional(),
  mapTileUrl: z
    .string()
    .refine(
      (value) =>
        URL.canParse(value) &&
        /^https?:$/.test(new URL(value).protocol) &&
        ["{z}", "{x}", "{y}"].every((placeholder) =>
          value.includes(placeholder),
        ),
      "VITE_MAP_TILE_URL must be an http(s) URL containing {z}, {x} and {y}.",
    ),
});

export interface AppEnv {
  apiBaseUrl: string;
  googleClientId?: string;
  /** Tile URL template of the base map. OpenStreetMap standard tiles by default. */
  mapTileUrl: string;
  /** Whether Agent Mode entry points are available. */
  agentMode: boolean;
}

export interface RawViteEnv {
  VITE_API_BASE_URL?: string;
  VITE_GOOGLE_CLIENT_ID?: string;
  VITE_MAP_TILE_URL?: string;
  VITE_AGENT_MODE?: string;
  DEV?: boolean;
  MODE?: string;
}

/**
 * Validates public build-time environment variables.
 */
export function parseEnv(raw: RawViteEnv): AppEnv {
  const isDevOrTest = Boolean(raw.DEV) || raw.MODE === "test";
  const candidate =
    raw.VITE_API_BASE_URL?.trim() ||
    (isDevOrTest ? DEFAULT_DEV_API_BASE_URL : "");

  if (!candidate) {
    throw new Error("VITE_API_BASE_URL is required in non-development builds.");
  }

  const rawGoogleClientId = raw.VITE_GOOGLE_CLIENT_ID?.trim();
  const parsed = envSchema.safeParse({
    apiBaseUrl: candidate,
    googleClientId: rawGoogleClientId || undefined,
    mapTileUrl: raw.VITE_MAP_TILE_URL?.trim() || DEFAULT_MAP_TILE_URL,
  });
  if (!parsed.success) {
    throw new Error(
      `Invalid environment: ${parsed.error.issues[0]?.message ?? "invalid value"}`,
    );
  }

  const agentMode = Boolean(raw.DEV) || raw.VITE_AGENT_MODE?.trim() === "true";
  return { ...parsed.data, agentMode };
}

let cachedEnv: AppEnv | null = null;

/**
 * Returns the validated runtime environment configuration.
 */
export function getAppEnv(): AppEnv {
  if (!cachedEnv) {
    cachedEnv = parseEnv({
      VITE_API_BASE_URL: import.meta.env.VITE_API_BASE_URL,
      VITE_GOOGLE_CLIENT_ID: import.meta.env.VITE_GOOGLE_CLIENT_ID,
      VITE_MAP_TILE_URL: import.meta.env.VITE_MAP_TILE_URL,
      VITE_AGENT_MODE: import.meta.env.VITE_AGENT_MODE,
      DEV: import.meta.env.DEV,
      MODE: import.meta.env.MODE,
    });
  }
  return cachedEnv;
}
