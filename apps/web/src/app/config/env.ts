import { z } from "zod";

const DEFAULT_DEV_API_BASE_URL = "http://127.0.0.1:8080";

const envSchema = z.object({
  apiBaseUrl: z
    .string()
    .url("VITE_API_BASE_URL must be a valid URL.")
    .transform((value) => value.replace(/\/+$/, "")),
  googleClientId: z.string().min(1).optional(),
});

export interface AppEnv {
  apiBaseUrl: string;
  googleClientId?: string;
}

export interface RawViteEnv {
  VITE_API_BASE_URL?: string;
  VITE_GOOGLE_CLIENT_ID?: string;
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
  });
  if (!parsed.success) {
    throw new Error(
      `Invalid VITE_API_BASE_URL: ${parsed.error.issues[0]?.message ?? "invalid URL"}`,
    );
  }

  return parsed.data;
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
      DEV: import.meta.env.DEV,
      MODE: import.meta.env.MODE,
    });
  }
  return cachedEnv;
}
