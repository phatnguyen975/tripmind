import type { HttpClient } from "@/shared/api";
import type { SupportedLocale } from "@/shared/i18n";
import { prepareGoogleSignIn } from "../api/accountsApi";

const GIS_SCRIPT_SRC = "https://accounts.google.com/gsi/client";

export type GooglePromptOutcome =
  | { status: "credential"; idToken: string }
  | { status: "dismissed" }
  | { status: "unavailable" };

export interface GoogleCredential {
  attemptRef: string;
  idToken: string;
}

export type GooglePopupResult =
  | ({ status: "credential" } & GoogleCredential)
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

export type GoogleButtonText =
  "continue_with" | "signin_with" | "signup_with" | "signin";

interface GoogleAccountsIdApi {
  initialize: (config: {
    client_id: string;
    nonce: string;
    use_fedcm_for_button?: boolean;
    ux_mode?: "popup" | "redirect";
    callback: (response: GisCredentialResponse) => void;
  }) => void;
  renderButton: (
    host: HTMLElement,
    options: {
      theme: "outline" | "outline_dark";
      type: "standard" | "icon";
      size: "large";
      text: GoogleButtonText;
      shape: "rectangular";
      logo_alignment: "center";
      width?: string;
      locale: SupportedLocale;
    },
  ) => void;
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

let gisScriptLoad: {
  locale: SupportedLocale;
  script: HTMLScriptElement;
  promise: Promise<GoogleAccountsIdApi | null>;
} | null = null;

export async function loadGisApi(
  locale: SupportedLocale,
): Promise<GoogleAccountsIdApi | null> {
  if (typeof window === "undefined" || typeof document === "undefined") {
    return null;
  }
  const existing = window.google?.accounts?.id;
  if (!gisScriptLoad && existing) return existing;

  const previous = gisScriptLoad;
  if (previous?.locale === locale) {
    const api = await previous.promise;
    if (api) return api;
    if (gisScriptLoad !== previous) return loadGisApi(locale);
  }

  // The SDK uses a page-wide client. Finish the previous script load before
  // loading another locale to keep late scripts from replacing the callback.
  const script = document.createElement("script");
  script.src = `${GIS_SCRIPT_SRC}?hl=${locale}`;
  script.async = true;
  const promise = Promise.resolve(previous?.promise).then(
    () =>
      new Promise<GoogleAccountsIdApi | null>((resolve) => {
        previous?.script.remove();
        script.onload = () => resolve(window.google?.accounts?.id ?? null);
        script.onerror = () => {
          script.remove();
          resolve(null);
        };
        document.head.appendChild(script);
      }),
  );
  gisScriptLoad = { locale, script, promise };
  return promise;
}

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

  const promptFn = options?.promptForCredential;
  if (!promptFn) {
    return { status: "unavailable" };
  }
  const attempt = await prepareGoogleSignIn(httpClient);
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
