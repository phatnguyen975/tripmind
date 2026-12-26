import {
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
  type ChangeEvent,
  type FormEvent,
} from "react";
import { Link, useLocation } from "react-router";
import type { HttpClient, SessionPayload } from "@/shared/api";
import { formatDateTime, useLocale } from "@/shared/i18n";
import { Button, Panel, Spinner } from "@/shared/ui";
import {
  previewBusinessInvitation,
  useActivateBusinessAccountMutation,
} from "../api/businessInvitationsApi";
import { businessActivationMessages } from "../locales/businessInvitationsMessages";
import {
  classifyBusinessActivationProblem,
  createBusinessActivationPasswordSchema,
  readBusinessInvitationToken,
  stripBusinessInvitationTokenFromUrl,
  validateBusinessAvatarFile,
  type BusinessInvitationPreview,
} from "../model/businessActivationSchema";

export interface BusinessInvitationActivatePageProps {
  httpClient: HttpClient;
  isAuthenticated: boolean;
  onActivated: (payload: SessionPayload) => void;
}

type PreviewState =
  | { status: "missing" }
  | { status: "loading" }
  | { status: "ready"; preview: BusinessInvitationPreview }
  | { status: "expired" }
  | { status: "unusable" }
  | { status: "error" };

function evaluatePasswordRules(password: string) {
  const length = Array.from(password).length;
  return {
    length: length >= 8 && length <= 128,
    uppercase: /\p{Lu}/u.test(password),
    lowercase: /\p{Ll}/u.test(password),
    digit: /\p{Nd}/u.test(password),
    special: /[\p{P}\p{S}]/u.test(password),
  };
}

function EyeIcon({ open }: { open: boolean }) {
  if (open) {
    return (
      <svg
        aria-hidden="true"
        viewBox="0 0 24 24"
        className="h-5 w-5"
        fill="none"
        stroke="currentColor"
        strokeWidth="1.8"
      >
        <path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7Z" />
        <circle cx="12" cy="12" r="3" />
      </svg>
    );
  }
  return (
    <svg
      aria-hidden="true"
      viewBox="0 0 24 24"
      className="h-5 w-5"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
    >
      <path d="M3 3l18 18" />
      <path d="M10.6 10.6a2 2 0 0 0 2.8 2.8" />
      <path d="M9.9 5.1A10.6 10.6 0 0 1 12 5c6.5 0 10 7 10 7a18.5 18.5 0 0 1-4 4.8" />
      <path d="M6.6 6.6A18.5 18.5 0 0 0 2 12s3.5 7 10 7a10.6 10.6 0 0 0 4.1-.8" />
    </svg>
  );
}

export function BusinessInvitationActivatePage({
  httpClient,
  isAuthenticated,
  onActivated,
}: BusinessInvitationActivatePageProps) {
  const { locale } = useLocale();
  const msg = businessActivationMessages[locale];
  const location = useLocation();

  const [token] = useState<string | null>(() =>
    readBusinessInvitationToken(location.search),
  );
  const [previewState, setPreviewState] = useState<PreviewState>(() =>
    token ? { status: "loading" } : { status: "missing" },
  );
  const [retryCount, setRetryCount] = useState(0);

  const [password, setPassword] = useState("");
  const [showPassword, setShowPassword] = useState(false);
  const [passwordError, setPasswordError] = useState<string | null>(null);

  const [avatarFile, setAvatarFile] = useState<File | null>(null);
  const [avatarPreviewUrl, setAvatarPreviewUrl] = useState<string | null>(null);
  const [avatarError, setAvatarError] = useState<string | null>(null);
  const [formError, setFormError] = useState<string | null>(null);

  const headingRef = useRef<HTMLHeadingElement | null>(null);
  const passwordInputRef = useRef<HTMLInputElement | null>(null);
  const avatarInputRef = useRef<HTMLInputElement | null>(null);

  const passwordId = useId();
  const passwordErrorId = useId();
  const checklistId = useId();
  const avatarId = useId();
  const avatarErrorId = useId();

  useEffect(() => {
    document.title = msg.documentTitle;
    headingRef.current?.focus();
  }, [msg.documentTitle]);

  useEffect(() => {
    if (typeof window === "undefined") return;
    const cleaned = stripBusinessInvitationTokenFromUrl(
      window.location.pathname,
      window.location.search,
      window.location.hash,
    );
    const current = `${window.location.pathname}${window.location.search}${window.location.hash}`;
    if (cleaned !== current) {
      window.history.replaceState(window.history.state, "", cleaned);
    }
  }, []);

  useEffect(() => {
    if (!token) {
      return;
    }

    const controller = new AbortController();

    previewBusinessInvitation(httpClient, token, controller.signal)
      .then((preview) => {
        if (!controller.signal.aborted) {
          setPreviewState({ status: "ready", preview });
        }
      })
      .catch((error) => {
        if (controller.signal.aborted) return;
        const kind = classifyBusinessActivationProblem(error);
        if (kind === "expired") {
          setPreviewState({ status: "expired" });
        } else if (kind === "unusable") {
          setPreviewState({ status: "unusable" });
        } else {
          setPreviewState({ status: "error" });
        }
      });

    return () => controller.abort();
  }, [httpClient, token, retryCount]);

  useEffect(() => {
    return () => {
      if (avatarPreviewUrl && avatarPreviewUrl.startsWith("blob:")) {
        URL.revokeObjectURL(avatarPreviewUrl);
      }
    };
  }, [avatarPreviewUrl]);

  const mutation = useActivateBusinessAccountMutation(httpClient, onActivated);

  const passwordRules = useMemo(
    () => evaluatePasswordRules(password),
    [password],
  );

  const passwordSchema = useMemo(
    () =>
      createBusinessActivationPasswordSchema({
        passwordRequired: msg.passwordRequired,
        passwordWeak: msg.passwordWeak,
      }),
    [msg.passwordRequired, msg.passwordWeak],
  );

  const handleAvatarChange = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0] ?? null;
    setFormError(null);
    if (!file) {
      return;
    }

    const validationError = validateBusinessAvatarFile(file);
    if (validationError) {
      setAvatarFile(null);
      if (avatarPreviewUrl && avatarPreviewUrl.startsWith("blob:")) {
        URL.revokeObjectURL(avatarPreviewUrl);
      }
      setAvatarPreviewUrl(null);
      setAvatarError(
        validationError === "invalid-type"
          ? msg.avatarInvalidType
          : msg.avatarTooLarge,
      );
      event.target.value = "";
      return;
    }

    setAvatarError(null);
    if (avatarPreviewUrl && avatarPreviewUrl.startsWith("blob:")) {
      URL.revokeObjectURL(avatarPreviewUrl);
    }
    setAvatarFile(file);
    setAvatarPreviewUrl(
      typeof URL.createObjectURL === "function"
        ? URL.createObjectURL(file)
        : null,
    );
  };

  const handleRemoveAvatar = () => {
    if (avatarPreviewUrl && avatarPreviewUrl.startsWith("blob:")) {
      URL.revokeObjectURL(avatarPreviewUrl);
    }
    setAvatarFile(null);
    setAvatarPreviewUrl(null);
    setAvatarError(null);
    setFormError(null);
    if (avatarInputRef.current) {
      avatarInputRef.current.value = "";
    }
  };

  const handleSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!token || mutation.isPending) return;

    setFormError(null);
    const parsed = passwordSchema.safeParse({ password });
    if (!parsed.success) {
      setPasswordError(parsed.error.issues[0]?.message ?? msg.passwordWeak);
      passwordInputRef.current?.focus();
      return;
    }
    setPasswordError(null);

    if (avatarError) {
      avatarInputRef.current?.focus();
      return;
    }

    try {
      await mutation.mutateAsync({
        token,
        password,
        avatar: avatarFile,
      });
    } catch (error) {
      const kind = classifyBusinessActivationProblem(error);
      if (kind === "expired") {
        setPreviewState({ status: "expired" });
      } else if (kind === "unusable") {
        setPreviewState({ status: "unusable" });
      } else if (kind === "avatar-unavailable") {
        setFormError(msg.avatarUnavailableError);
      } else if (kind === "avatar-too-large") {
        setAvatarError(msg.avatarServerTooLargeError);
        avatarInputRef.current?.focus();
      } else if (kind === "invalid-input") {
        setPasswordError(msg.passwordWeak);
        passwordInputRef.current?.focus();
      } else {
        setFormError(msg.genericActivationError);
      }
    }
  };

  const nextActionHref = isAuthenticated ? "/account" : "/signin";
  const nextActionLabel = isAuthenticated ? msg.goToAccount : msg.goToSignIn;

  if (previewState.status === "loading") {
    return (
      <section className="mx-auto max-w-[29rem] py-8">
        <Panel className="flex items-center justify-center gap-3 p-8">
          <Spinner />
          <p className="text-sm text-[var(--muted)]">{msg.loadingPreview}</p>
        </Panel>
      </section>
    );
  }

  if (
    previewState.status === "missing" ||
    previewState.status === "expired" ||
    previewState.status === "unusable" ||
    previewState.status === "error"
  ) {
    const title =
      previewState.status === "missing"
        ? msg.missingTitle
        : previewState.status === "expired"
          ? msg.expiredTitle
          : previewState.status === "unusable"
            ? msg.unusableTitle
            : msg.previewErrorTitle;
    const body =
      previewState.status === "missing"
        ? msg.missingBody
        : previewState.status === "expired"
          ? msg.expiredBody
          : previewState.status === "unusable"
            ? msg.unusableBody
            : msg.previewErrorBody;

    return (
      <section className="mx-auto max-w-[29rem] py-8">
        <Panel className="space-y-4 p-6">
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-[var(--font-title)] font-bold text-[var(--text)] focus:outline-none"
          >
            {title}
          </h1>
          <p className="text-sm text-[var(--muted)]">{body}</p>
          <div className="flex flex-wrap gap-3 pt-2">
            {previewState.status === "error" ? (
              <Button type="button" onClick={() => setRetryCount((c) => c + 1)}>
                {msg.retryPreview}
              </Button>
            ) : (
              <Link
                to={nextActionHref}
                className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-md)] bg-[var(--accent)] px-4 py-2 text-sm font-semibold text-white hover:opacity-95"
              >
                {nextActionLabel}
              </Link>
            )}
          </div>
        </Panel>
      </section>
    );
  }

  const { preview } = previewState;

  return (
    <section className="mx-auto max-w-[29rem] py-8">
      <Panel className="space-y-6 p-6">
        <header className="space-y-1">
          <h1
            id="page-heading"
            ref={headingRef}
            tabIndex={-1}
            className="text-2xl font-bold tracking-tight text-[var(--text)] focus:outline-none sm:text-3xl"
          >
            {msg.pageTitle}
          </h1>
          <p className="text-sm text-[var(--muted)]">{msg.pageSubtitle}</p>
        </header>

        <div className="rounded-[var(--radius-control)] bg-[var(--bg)] px-4 py-3.5">
          <h2 className="mb-2.5 text-sm font-semibold text-[var(--text)]">
            {msg.summaryHeading}
          </h2>
          <dl className="grid gap-1.5 text-sm">
            <div className="flex flex-wrap gap-1.5">
              <dt className="font-bold text-[var(--text)]">
                {msg.displayNameLabel}:
              </dt>
              <dd className="font-normal text-[var(--muted)]">
                {preview.displayName}
              </dd>
            </div>
            <div className="flex flex-wrap gap-1.5">
              <dt className="font-bold text-[var(--text)]">
                {msg.emailLabel}:
              </dt>
              <dd className="font-normal text-[var(--muted)]">
                {preview.email}
              </dd>
            </div>
            <div className="flex flex-wrap gap-1.5">
              <dt className="font-bold text-[var(--text)]">
                {msg.expiresAtLabel}:
              </dt>
              <dd className="font-normal text-[var(--muted)]">
                {formatDateTime(preview.expiresAt, locale)}
              </dd>
            </div>
          </dl>
        </div>

        {formError ? (
          <div
            role="alert"
            className="rounded-[var(--radius-md)] border border-[var(--danger)] bg-[var(--danger-soft)] p-3 text-sm text-[var(--danger)]"
          >
            {formError}
          </div>
        ) : null}

        <form onSubmit={handleSubmit} noValidate className="space-y-5">
          <div className="space-y-2">
            <label
              htmlFor={passwordId}
              className="block text-sm font-medium text-[var(--text)]"
            >
              {msg.passwordLabel}{" "}
              <span aria-hidden="true" className="text-[var(--error)]">
                *
              </span>
            </label>
            <div className="relative">
              <input
                id={passwordId}
                ref={passwordInputRef}
                type={showPassword ? "text" : "password"}
                autoComplete="new-password"
                placeholder={msg.passwordPlaceholder}
                required
                value={password}
                onChange={(e) => {
                  setPassword(e.target.value);
                  if (passwordError) setPasswordError(null);
                }}
                aria-invalid={passwordError ? "true" : undefined}
                aria-describedby={
                  passwordError
                    ? `${passwordErrorId} ${checklistId}`
                    : checklistId
                }
                className="min-h-[44px] w-full rounded-[var(--radius-md)] border border-[var(--border)] bg-[var(--surface)] px-3 py-2 pr-11 text-sm text-[var(--text)] focus:border-[var(--accent)] focus:outline-none"
              />
              <button
                type="button"
                aria-label={showPassword ? msg.hidePassword : msg.showPassword}
                aria-pressed={showPassword}
                onClick={() => setShowPassword((prev) => !prev)}
                className="absolute top-1/2 right-1 flex h-10 w-10 -translate-y-1/2 cursor-pointer items-center justify-center border-0 bg-transparent text-[var(--muted)] transition-colors hover:text-[var(--text)] focus:outline-none"
              >
                <EyeIcon open={showPassword} />
              </button>
            </div>
            {passwordError ? (
              <p
                id={passwordErrorId}
                role="alert"
                className="text-xs text-[var(--danger)]"
              >
                {passwordError}
              </p>
            ) : null}

            <div id={checklistId} className="space-y-1 pt-1">
              <p className="text-xs font-medium text-[var(--muted)]">
                {msg.checklistLabel}
              </p>
              <ul className="grid gap-1 rounded-[var(--radius-control)] bg-[var(--bg)] px-3.5 py-2.5 text-[0.85rem]">
                {(
                  [
                    ["length", msg.rules.length, passwordRules.length],
                    ["uppercase", msg.rules.uppercase, passwordRules.uppercase],
                    ["lowercase", msg.rules.lowercase, passwordRules.lowercase],
                    ["digit", msg.rules.digit, passwordRules.digit],
                    ["special", msg.rules.special, passwordRules.special],
                  ] as const
                ).map(([key, label, met]) => (
                  <li
                    key={key}
                    data-testid={`password-rule-${key}`}
                    data-met={met ? "true" : "false"}
                    className={
                      met
                        ? "font-semibold text-[var(--success)]"
                        : "text-[var(--muted)]"
                    }
                  >
                    <span aria-hidden="true">{met ? "✓ " : "○ "}</span>
                    {label}
                  </li>
                ))}
              </ul>
            </div>
          </div>

          <div className="space-y-2">
            <label
              htmlFor={avatarId}
              className="block text-sm font-medium text-[var(--text)]"
            >
              {msg.avatarLabel}
            </label>
            <div className="flex flex-wrap items-center gap-4 rounded-[var(--radius-control)] border border-dashed border-[var(--line)] p-3.5">
              {avatarPreviewUrl ? (
                <img
                  src={avatarPreviewUrl}
                  alt={preview.displayName}
                  className="h-[5.25rem] w-[5.25rem] shrink-0 rounded-full border border-[var(--line)] bg-[var(--soft)] object-cover"
                />
              ) : (
                <div
                  aria-hidden="true"
                  className="grid h-[5.25rem] w-[5.25rem] shrink-0 place-items-center rounded-full border border-[var(--line)] bg-[var(--soft)] text-xl font-bold text-[var(--route)]"
                >
                  {preview.displayName.trim().charAt(0).toUpperCase() || "B"}
                </div>
              )}
              <div className="min-w-0 flex-1 space-y-2">
                <input
                  id={avatarId}
                  ref={avatarInputRef}
                  type="file"
                  accept="image/jpeg,image/png,image/webp"
                  onChange={handleAvatarChange}
                  aria-invalid={avatarError ? "true" : undefined}
                  aria-describedby={avatarError ? avatarErrorId : undefined}
                  className="block w-full cursor-pointer text-xs text-[var(--muted)] file:mr-3 file:min-h-[36px] file:cursor-pointer file:rounded-[var(--radius-sm)] file:border file:border-[var(--border)] file:bg-[var(--surface)] file:px-3 file:py-1 file:text-xs file:font-medium file:text-[var(--text)]"
                />
                <p className="text-xs text-[var(--muted)]">{msg.avatarHint}</p>
                {avatarFile ? (
                  <button
                    type="button"
                    onClick={handleRemoveAvatar}
                    className="min-h-[36px] cursor-pointer text-xs font-medium text-[var(--danger)] underline"
                  >
                    {msg.removeAvatar}
                  </button>
                ) : null}
              </div>
            </div>
            {avatarError ? (
              <p
                id={avatarErrorId}
                role="alert"
                className="text-xs text-[var(--danger)]"
              >
                {avatarError}
              </p>
            ) : null}
          </div>

          <Button
            type="submit"
            variant="primary"
            disabled={mutation.isPending}
            className="w-full cursor-pointer disabled:cursor-not-allowed"
          >
            {mutation.isPending ? msg.submittingButton : msg.submitButton}
          </Button>
        </form>
      </Panel>
    </section>
  );
}
