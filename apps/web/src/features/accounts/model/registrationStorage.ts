import { z } from "zod";

const REGISTRATION_STORAGE_KEY = "tripmind-pending-registration";

const storedRegistrationSchema = z.object({
  method: z.enum(["password", "google"]).default("password"),
  registrationRef: z.string().min(1).max(512),
  expiresAt: z.string().min(1),
  resendAvailableAt: z.string().min(1),
  delivery: z.enum(["queued", "unavailable"]).optional(),
});

export type StoredRegistrationState = z.infer<typeof storedRegistrationSchema>;

export interface RegistrationMemoryDraft {
  email: string;
  password: string;
}

let memoryDraft: RegistrationMemoryDraft | null = null;

/**
 * Persists only the opaque registration reference and non-secret timer metadata
 * in sessionStorage so the same tab can recover after a reload without storing
 * passwords or email addresses.
 */
export function savePendingRegistration(
  state: Omit<StoredRegistrationState, "method"> & {
    method?: "password" | "google";
  },
): void {
  try {
    const normalized: StoredRegistrationState = {
      ...state,
      method: state.method ?? "password",
    };
    sessionStorage.setItem(
      REGISTRATION_STORAGE_KEY,
      JSON.stringify(normalized),
    );
  } catch {
    // Ignore storage quota or private-mode errors
  }
}

export function loadPendingRegistration(): StoredRegistrationState | null {
  try {
    const raw = sessionStorage.getItem(REGISTRATION_STORAGE_KEY);
    if (!raw) return null;
    const parsed = storedRegistrationSchema.safeParse(JSON.parse(raw));
    return parsed.success ? parsed.data : null;
  } catch {
    return null;
  }
}

export function clearPendingRegistration(): void {
  memoryDraft = null;
  try {
    sessionStorage.removeItem(REGISTRATION_STORAGE_KEY);
  } catch {
    // Ignore storage errors
  }
}

export function setRegistrationMemoryDraft(
  draft: RegistrationMemoryDraft,
): void {
  memoryDraft = { ...draft };
}

export function getRegistrationMemoryDraft(): RegistrationMemoryDraft | null {
  return memoryDraft;
}

export function clearRegistrationMemoryDraft(): void {
  memoryDraft = null;
}
