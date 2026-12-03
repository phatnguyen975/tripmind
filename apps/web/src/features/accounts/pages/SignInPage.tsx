import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useMemo } from "react";
import { useForm } from "react-hook-form";
import toast from "react-hot-toast";
import { Link } from "react-router";
import { ApiError, type HttpClient, type SessionPayload } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  FormField,
  inputBaseClasses,
  PasswordField,
  Spinner,
} from "@/shared/ui";
import { linkMyGoogleIdentity, useSignInMutation } from "../api/accountsApi";
import { GoogleAuthSection } from "../components/GoogleAuthSection";
import { getAccountMessages } from "../locales/messages";
import {
  clearGoogleContinuation,
  getGoogleContinuation,
  isGoogleLinkingActive,
} from "../model/googleContinuationStore";
import type { GooglePromptFn } from "../model/googleIdentityClient";
import {
  createSignInSchema,
  type SignInFormValues,
} from "../model/signInSchema";
import { useGoogleSignInFlow } from "../model/useGoogleSignInFlow";

export interface SignInPageProps {
  httpClient: HttpClient;
  notice?: "signedOut" | "sessionExpired" | "passwordReset" | null;
  googleClientId?: string;
  googlePrompt?: GooglePromptFn;
  onSignedIn: (payload: SessionPayload) => void;
}

export function SignInPage({
  httpClient,
  notice,
  googleClientId,
  googlePrompt,
  onSignedIn,
}: SignInPageProps) {
  const { locale, t } = useLocale();
  const msg = getAccountMessages(locale);

  useEffect(() => {
    document.title = `${msg.signInTitle} · TripMind`;
  }, [msg.signInTitle]);

  useEffect(() => {
    if (notice === "signedOut") {
      toast.success(msg.signedOutNotice, { id: "session-notice" });
    } else if (notice === "sessionExpired") {
      toast.error(msg.sessionExpiredNotice, { id: "session-notice" });
    } else if (notice === "passwordReset") {
      toast.success(msg.passwordResetNotice, { id: "session-notice" });
    }
  }, [
    msg.passwordResetNotice,
    msg.sessionExpiredNotice,
    msg.signedOutNotice,
    notice,
  ]);

  const schema = useMemo(
    () =>
      createSignInSchema({
        emailRequired: msg.emailRequired,
        emailInvalid: msg.emailInvalid,
        passwordRequired: msg.passwordRequired,
      }),
    [msg.emailInvalid, msg.emailRequired, msg.passwordRequired],
  );

  const {
    register,
    handleSubmit,
    setError,
    setFocus,
    formState: { errors },
  } = useForm<SignInFormValues>({
    resolver: zodResolver(schema),
    shouldFocusError: false,
    defaultValues: { email: "", password: "" },
  });

  const linkingActive = isGoogleLinkingActive();
  const signInMutation = useSignInMutation(httpClient, async (payload) => {
    if (linkingActive) {
      const linkingContinuation = getGoogleContinuation("linking");
      if (linkingContinuation) {
        try {
          await linkMyGoogleIdentity(
            httpClient,
            linkingContinuation.continuationToken,
            payload.accessToken,
          );
          clearGoogleContinuation();
          toast.success(msg.googleLinkComplete, { id: "google-link-result" });
        } catch (err) {
          clearGoogleContinuation();
          if (err instanceof ApiError && err.status === 409) {
            toast.error(msg.googleLinkConflict, { id: "google-link-result" });
          } else {
            toast.error(msg.googleLinkFailed, { id: "google-link-result" });
          }
        }
      } else {
        clearGoogleContinuation();
      }
    }
    onSignedIn(payload);
  });
  const googleSignIn = useGoogleSignInFlow({
    httpClient,
    googleClientId,
    googlePrompt,
    onSignedIn,
  });

  const onSubmit = async (values: SignInFormValues) => {
    try {
      await signInMutation.mutateAsync(values);
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 422 && err.problem.errors?.length) {
          let firstField: keyof SignInFormValues | null = null;
          for (const fieldErr of err.problem.errors) {
            const fieldName =
              fieldErr.pointer === "/email"
                ? "email"
                : fieldErr.pointer === "/password"
                  ? "password"
                  : null;
            if (fieldName) {
              if (!firstField) firstField = fieldName;
              setError(fieldName, {
                type: "server",
                message: fieldErr.message,
              });
            }
          }
          if (firstField) setFocus(firstField);
          return;
        }
        if (err.status === 401) {
          toast.error(msg.signInRejected);
          return;
        }
        if (err.status === 403) {
          toast.error(msg.originNotAllowed);
          return;
        }
        if (err.status === 429) {
          toast.error(msg.rateLimited);
          return;
        }
      }
      toast.error(msg.serviceError);
    }
  };

  return (
    <form
      onSubmit={(e) => {
        void handleSubmit(onSubmit, (fieldErrors) => {
          const first = fieldErrors.email
            ? "email"
            : fieldErrors.password
              ? "password"
              : null;
          if (first) setFocus(first);
        })(e);
      }}
      noValidate
      className="grid gap-4"
    >
      {linkingActive ? (
        <div className="rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--soft)] p-3.5 text-sm text-[var(--text)]">
          <p>{msg.googleLinkingNotice}</p>
        </div>
      ) : null}

      <FormField
        id="signin-email"
        label={msg.emailLabel}
        required
        error={errors.email?.message}
      >
        {(controlProps) => (
          <input
            type="email"
            autoComplete="email"
            placeholder={msg.emailPlaceholder}
            className={inputBaseClasses}
            {...controlProps}
            {...register("email")}
          />
        )}
      </FormField>

      <PasswordField
        id="signin-password"
        label={msg.passwordLabel}
        required
        autoComplete="current-password"
        showLabel={t("common.showPassword")}
        hideLabel={t("common.hidePassword")}
        error={errors.password?.message}
        {...register("password")}
      />

      <div className="text-right">
        <Link
          to="/forgot-password"
          className="text-sm font-semibold text-[var(--route)] underline-offset-4 hover:underline"
        >
          {msg.forgotPasswordLink}
        </Link>
      </div>

      <div className="pt-2">
        <Button
          type="submit"
          variant="primary"
          disabled={signInMutation.isPending || googleSignIn.isPending}
          className="w-full"
        >
          {signInMutation.isPending ? (
            <Spinner label={msg.signingIn} />
          ) : (
            msg.signInSubmit
          )}
        </Button>
      </div>

      <GoogleAuthSection
        orLabel={msg.orDivider}
        buttonLabel={msg.continueWithGoogle}
        loadingLabel={msg.continuingWithGoogle}
        isPending={googleSignIn.isPending}
        disabled={signInMutation.isPending}
        onContinueWithGoogle={() => {
          void googleSignIn.startGoogleSignIn();
        }}
      />

      <p className="pt-1 text-center text-sm text-[var(--muted)]">
        {msg.noAccountPrompt}{" "}
        <Link
          to="/register"
          className="font-semibold text-[var(--route)] underline-offset-4 hover:underline"
        >
          {msg.createAccountLink}
        </Link>
      </p>
    </form>
  );
}
