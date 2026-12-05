import type { HttpClient } from "@/shared/api";
import { prepareGoogleSignIn } from "../api/accountsApi";

const GIS_SCRIPT_SRC = "https://accounts.google.com/gsi/client";

export type GooglePromptOutcome =
  | { status: "credential"; idToken: string }
  | { status: "dismissed" }
  | { status: "unavailable" };

export type GooglePopupResult =
  | { status: "credential"; attemptRef: string; idToken: string }
  | { status: "dismissed" }
  | { status: "unconfigured" }
  | { status: "unavailable" };

export type GooglePromptFn = (options: {
  clientId: string;
  nonce: string;
}) => Promise<GooglePromptOutcome>;

interface GisCredentialResponse {
  credential?: string;
}

interface GisPromptNotification {
  isNotDisplayed?: () => boolean;
  isSkippedMoment?: () => boolean;
  isDismissedMoment?: () => boolean;
}

interface GoogleAccountsIdApi {
  initialize: (config: {
    client_id: string;
    nonce?: string;
    ux_mode?: "popup" | "redirect";
    callback: (response: GisCredentialResponse) => void;
  }) => void;
  prompt: (listener?: (notification: GisPromptNotification) => void) => void;
}

declare global {
  interface Window {
    google?: {
      accounts?: {
        id?: GoogleAccountsIdApi;
      };
    };
  }
}

let gisScriptPromise: Promise<GoogleAccountsIdApi | null> | null = null;

async function loadGisApi(): Promise<GoogleAccountsIdApi | null> {
  if (typeof window === "undefined" || typeof document === "undefined") {
    return null;
  }
  const existing = window.google?.accounts?.id;
  if (existing) {
    return existing;
  }
  if (!gisScriptPromise) {
    gisScriptPromise = new Promise((resolve) => {
      const script = document.createElement("script");
      script.src = GIS_SCRIPT_SRC;
      script.async = true;
      script.defer = true;
      script.onload = () => resolve(window.google?.accounts?.id ?? null);
      script.onerror = () => {
        gisScriptPromise = null;
        resolve(null);
      };
      document.head.appendChild(script);
    });
  }
  return gisScriptPromise;
}

const defaultPromptForCredential: GooglePromptFn = async ({
  clientId,
  nonce,
}) => {
  const gis = await loadGisApi();
  if (!gis) {
    return { status: "unavailable" };
  }

  return new Promise<GooglePromptOutcome>((resolve) => {
    let settled = false;
    const finish = (outcome: GooglePromptOutcome) => {
      if (settled) return;
      settled = true;
      resolve(outcome);
    };

    gis.initialize({
      client_id: clientId,
      nonce,
      ux_mode: "popup",
      callback: (response) => {
        if (response.credential) {
          finish({ status: "credential", idToken: response.credential });
        } else {
          finish({ status: "dismissed" });
        }
      },
    });

    gis.prompt((notification) => {
      if (
        notification.isDismissedMoment?.() ||
        notification.isSkippedMoment?.() ||
        notification.isNotDisplayed?.()
      ) {
        finish({ status: "dismissed" });
      }
    });
  });
};

export interface RequestGooglePopupOptions {
  googleClientId?: string;
  promptForCredential?: GooglePromptFn;
}

/**
 * Coordinates `POST /accounts/session/google/attempts` with the GIS popup callback to
 * obtain a nonce-bound Google ID token without creating a session prematurely.
 */
export async function requestGooglePopupCredential(
  httpClient: HttpClient,
  options?: RequestGooglePopupOptions,
): Promise<GooglePopupResult> {
  const clientId = options?.googleClientId?.trim() || undefined;

  if (!clientId) {
    return { status: "unconfigured" };
  }

  const attempt = await prepareGoogleSignIn(httpClient);
  const promptFn = options?.promptForCredential ?? defaultPromptForCredential;
  const promptResult = await promptFn({ clientId, nonce: attempt.nonce });

  if (promptResult.status === "credential") {
    return {
      status: "credential",
      attemptRef: attempt.attemptRef,
      idToken: promptResult.idToken,
    };
  }
  if (promptResult.status === "unavailable") {
    return { status: "unavailable" };
  }
  return { status: "dismissed" };
}
