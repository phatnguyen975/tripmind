import {
  useCallback,
  useEffect,
  useEffectEvent,
  useRef,
  useState,
} from "react";
import toast from "react-hot-toast";
import { ApiError, type HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, Spinner } from "@/shared/ui";
import { prepareGoogleSignIn } from "../api/accountsApi";
import { getAccountMessages } from "../locales/messages";
import {
  loadGisApi,
  requestGooglePopupCredential,
  type GoogleButtonText,
  type GoogleCredential,
  type GooglePromptFn,
} from "../model/googleIdentityClient";

export interface GoogleAuthButtonProps {
  httpClient: HttpClient;
  googleClientId?: string;
  googlePrompt?: GooglePromptFn;
  providerText?: GoogleButtonText;
  buttonLabel: string;
  loadingLabel: string;
  isPending: boolean;
  disabled?: boolean;
  onCredential: (credential: GoogleCredential) => Promise<void>;
}

type Preparation = "loading" | "ready" | "retry";

export function GoogleAuthButton({
  httpClient,
  googleClientId,
  googlePrompt,
  providerText = "continue_with",
  buttonLabel,
  loadingLabel,
  isPending,
  disabled = false,
  onCredential,
}: GoogleAuthButtonProps) {
  const { locale } = useLocale();
  const msg = getAccountMessages(locale);
  const clientId = googleClientId?.trim();
  const layoutRef = useRef<HTMLDivElement>(null);
  const hostRef = useRef<HTMLDivElement>(null);
  const [prepared, setPrepared] = useState<{
    status: Preparation;
    locale: typeof locale;
  }>({ status: "loading", locale });
  const preparation = prepared.locale === locale ? prepared.status : "loading";
  const [revision, setRevision] = useState(0);
  const [promptPending, setPromptPending] = useState(false);
  const useProviderButton = Boolean(clientId && !googlePrompt);

  const prepareAgain = useCallback(() => {
    setPrepared({ status: "loading", locale });
    setRevision((current) => current + 1);
  }, [locale]);

  function reportPreparationError(error: unknown) {
    if (error instanceof ApiError && error.status === 429) {
      toast.error(msg.rateLimited);
    } else if (
      error instanceof ApiError &&
      error.problem.type === "urn:tripmind:problem:origin-not-allowed"
    ) {
      toast.error(msg.originNotAllowed);
    } else {
      toast.error(msg.googleUnavailable);
    }
  }

  const submitCredential = useEffectEvent((credential: GoogleCredential) => {
    if (disabled || isPending) return;
    return onCredential(credential);
  });
  const reportRetryError = useEffectEvent(reportPreparationError);

  useEffect(() => {
    const host = hostRef.current;
    const layout = layoutRef.current;
    if (!host || !layout || !clientId || !useProviderButton) return;

    let disposed = false;
    let exchanged = false;
    let expiryTimer: number | undefined;
    let stopObserving: (() => void) | undefined;
    async function prepareButton(
      element: HTMLDivElement,
      container: HTMLDivElement,
      googleId: string,
    ) {
      try {
        const gis = await loadGisApi(locale);
        if (disposed) return;
        if (!gis) throw new Error("Google Identity Services unavailable");
        const attempt = await prepareGoogleSignIn(httpClient);
        if (disposed) return;

        const expiresAt = Date.parse(attempt.expiresAt);
        if (expiresAt <= Date.now()) {
          throw new Error("Google sign-in attempt expired");
        }
        gis.initialize({
          client_id: googleId,
          nonce: attempt.nonce,
          ux_mode: "popup",
          use_fedcm_for_button: true,
          callback: ({ credential }) => {
            if (disposed || exchanged || !credential) return;
            if (Date.now() >= expiresAt) {
              prepareAgain();
              return;
            }
            const exchange = submitCredential({
              attemptRef: attempt.attemptRef,
              idToken: credential,
            });
            if (!exchange) return;
            exchanged = true;
            window.clearTimeout(expiryTimer);
            void exchange.finally(() => {
              if (!disposed) prepareAgain();
            });
          },
        });
        const root = document.documentElement;
        let previousWidth = 0;
        let previousTheme: "outline" | "outline_dark" | undefined;
        const renderButton = () => {
          if (disposed || exchanged || Date.now() >= expiresAt) return;
          const measuredWidth =
            container.getBoundingClientRect().width || container.clientWidth;
          const width = Math.min(Math.floor(measuredWidth), 400);
          const theme =
            getComputedStyle(root).colorScheme === "dark"
              ? "outline_dark"
              : "outline";
          if (!width || (width === previousWidth && theme === previousTheme))
            return;
          previousWidth = width;
          previousTheme = theme;
          const compact = width < 200;
          const renderVariant = (
            type: "standard" | "icon",
            text: GoogleButtonText,
          ) => {
            element.replaceChildren();
            gis.renderButton(element, {
              theme,
              type,
              size: "large",
              shape: "rectangular",
              logo_alignment: "center",
              text,
              width: type === "icon" ? undefined : String(width),
              locale,
            });
          };
          const buttonOverflows = () => {
            const rendered = element.querySelector<HTMLElement>(
              '[role="button"], button',
            );
            return rendered
              ? rendered.getBoundingClientRect().width > width + 1
              : false;
          };
          if (compact) {
            renderVariant("icon", providerText);
          } else {
            renderVariant("standard", providerText);
            if (buttonOverflows() && providerText === "continue_with") {
              renderVariant("standard", "signin_with");
            }
            if (buttonOverflows()) {
              renderVariant("icon", providerText);
            }
          }
        };
        renderButton();
        let renderFrame: number | undefined;
        const scheduleRender = () => {
          if (renderFrame !== undefined) return;
          renderFrame = window.requestAnimationFrame(() => {
            renderFrame = undefined;
            renderButton();
          });
        };
        const resizeObserver = new ResizeObserver(scheduleRender);
        resizeObserver.observe(container);
        const themeObserver = new MutationObserver(scheduleRender);
        themeObserver.observe(root, {
          attributes: true,
          attributeFilter: ["data-theme"],
        });
        const colorScheme = window.matchMedia("(prefers-color-scheme: dark)");
        colorScheme.addEventListener("change", scheduleRender);
        stopObserving = () => {
          resizeObserver.disconnect();
          themeObserver.disconnect();
          colorScheme.removeEventListener("change", scheduleRender);
          if (renderFrame !== undefined)
            window.cancelAnimationFrame(renderFrame);
        };
        setPrepared({ status: "ready", locale });
        expiryTimer = window.setTimeout(() => {
          element.replaceChildren();
          setPrepared({ status: "retry", locale });
        }, expiresAt - Date.now());
      } catch (error) {
        if (disposed) return;
        element.replaceChildren();
        setPrepared({ status: "retry", locale });
        if (revision > 0) reportRetryError(error);
      }
    }
    void prepareButton(host, layout, clientId);

    return () => {
      disposed = true;
      window.clearTimeout(expiryTimer);
      stopObserving?.();
      host.replaceChildren();
    };
  }, [
    clientId,
    httpClient,
    locale,
    prepareAgain,
    providerText,
    revision,
    useProviderButton,
  ]);

  const pending =
    isPending ||
    promptPending ||
    (useProviderButton && preparation === "loading");
  const showProvider = useProviderButton && preparation === "ready" && !pending;

  async function start() {
    if (!clientId) {
      toast.error(msg.googleUnconfigured);
      return;
    }
    if (!googlePrompt) {
      prepareAgain();
      return;
    }
    setPromptPending(true);
    try {
      const result = await requestGooglePopupCredential(httpClient, {
        googleClientId: clientId,
        promptForCredential: googlePrompt,
      });
      if (result.status === "credential") {
        await onCredential({
          attemptRef: result.attemptRef,
          idToken: result.idToken,
        });
      }
      if (result.status === "unavailable") toast.error(msg.googleUnavailable);
    } catch (error) {
      reportPreparationError(error);
    } finally {
      setPromptPending(false);
    }
  }

  return (
    <div ref={layoutRef} className="w-full min-w-0 [contain:inline-size]">
      {useProviderButton && (
        <div
          ref={hostRef}
          hidden={preparation === "ready" && pending}
          inert={disabled || pending}
          className={`mx-auto grid w-fit max-w-full min-w-0 place-items-center rounded-sm ring-offset-2 ring-offset-[var(--surface)] transition-shadow duration-[var(--motion)] [color-scheme:light] [&>*]:max-w-full [&_iframe]:max-w-none ${
            showProvider && !disabled
              ? "hover:ring-2 hover:ring-[var(--route)] focus-within:ring-2 focus-within:ring-[var(--focus)]"
              : ""
          }`}
        />
      )}
      {pending && (
        <div
          role="status"
          className="flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3.5 py-2 text-[var(--text)]"
        >
          <Spinner label={loadingLabel} />
        </div>
      )}
      {!pending && !showProvider && (
        <Button
          type="button"
          variant="secondary"
          disabled={disabled}
          onClick={() => void start()}
          className="w-full"
        >
          {buttonLabel}
        </Button>
      )}
    </div>
  );
}
