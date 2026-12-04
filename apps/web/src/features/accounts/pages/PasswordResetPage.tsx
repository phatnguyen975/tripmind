import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useMemo, useRef, useState } from "react";
import { useForm } from "react-hook-form";
import toast from "react-hot-toast";
import { Link, useLocation, useNavigate } from "react-router";
import { ApiError, type HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, PasswordField, Spinner } from "@/shared/ui";
import { usePasswordRecoveryCompletionMutation } from "../api/accountsApi";
import { getAccountMessages } from "../locales/messages";
import { formatRecoveryRateLimit } from "../model/passwordRecoveryFeedback";
import {
  createPasswordResetSchema,
  type PasswordResetFormValues,
} from "../model/passwordRecoverySchema";
import { readResetToken, removeResetToken } from "../model/resetToken";

export interface PasswordResetPageProps {
  httpClient: HttpClient;
  onResetComplete: () => void;
}

/**
 * Public reset form. The opaque token is read once into memory, removed from
 * the visible URL, and submitted with the replacement password. Unusable
 * links share one recovery state so the page does not disclose why they fail.
 */
export function PasswordResetPage({
  httpClient,
  onResetComplete,
}: PasswordResetPageProps) {
  const { locale, t } = useLocale();
  const msg = getAccountMessages(locale);
  const location = useLocation();
  const navigate = useNavigate();
  const [token, setToken] = useState(() => readResetToken(location.search));
  const submittingRef = useRef(false);

  useEffect(() => {
    document.title = `${msg.recoveryResetTitle} · TripMind`;
  }, [msg.recoveryResetTitle]);

  useEffect(() => {
    const nextSearch = removeResetToken(location.search);
    if (nextSearch !== location.search) {
      navigate(`${location.pathname}${nextSearch}`, { replace: true });
    }
  }, [location.pathname, location.search, navigate]);

  const schema = useMemo(
    () =>
      createPasswordResetSchema({
        passwordRequired: msg.passwordRequired,
        passwordWeak: msg.passwordWeak,
      }),
    [msg.passwordRequired, msg.passwordWeak],
  );

  const {
    register,
    handleSubmit,
    setError,
    setFocus,
    formState: { errors },
  } = useForm<PasswordResetFormValues>({
    resolver: zodResolver(schema),
    shouldFocusError: false,
    defaultValues: { newPassword: "" },
  });

  const completionMutation = usePasswordRecoveryCompletionMutation(
    httpClient,
    () => {
      setToken(null);
      onResetComplete();
    },
  );

  const onSubmit = async (values: PasswordResetFormValues) => {
    if (!token || submittingRef.current) return;
    submittingRef.current = true;
    try {
      await completionMutation.mutateAsync({
        resetToken: token,
        newPassword: values.newPassword,
      });
    } catch (err) {
      if (err instanceof ApiError) {
        const fieldErrors = err.problem.errors ?? [];
        const tokenRejected = fieldErrors.some(
          (fieldErr) => fieldErr.pointer === "/resetToken",
        );
        if (
          (err.status === 422 &&
            err.problem.type === "urn:tripmind:problem:recovery-rejected") ||
          (err.status === 422 && tokenRejected)
        ) {
          setToken(null);
          return;
        }
        if (err.status === 422 && fieldErrors.length) {
          let firstField: keyof PasswordResetFormValues | null = null;
          for (const fieldErr of fieldErrors) {
            if (fieldErr.pointer !== "/newPassword") continue;
            if (!firstField) firstField = "newPassword";
            setError("newPassword", {
              type: "server",
              message: fieldErr.message,
            });
          }
          if (firstField) {
            setFocus(firstField);
            return;
          }
        }
        if (err.status === 429) {
          toast.error(formatRecoveryRateLimit(msg, err.retryAfterSeconds));
          return;
        }
      }
      toast.error(msg.recoveryServiceError);
    } finally {
      submittingRef.current = false;
    }
  };

  if (!token) {
    return <PasswordResetUnusableLink />;
  }

  return (
    <form
      aria-busy={completionMutation.isPending}
      onSubmit={(e) => {
        void handleSubmit(onSubmit, (fieldErrors) => {
          if (fieldErrors.newPassword) setFocus("newPassword");
        })(e);
      }}
      noValidate
      className="grid gap-4"
    >
      <PasswordField
        id="reset-new-password"
        label={msg.newPasswordLabel}
        required
        autoComplete="new-password"
        hint={msg.passwordGuidance}
        showLabel={t("common.showPassword")}
        hideLabel={t("common.hidePassword")}
        error={errors.newPassword?.message}
        {...register("newPassword")}
      />

      <div className="pt-2">
        <Button
          type="submit"
          variant="primary"
          disabled={completionMutation.isPending}
          className="w-full"
        >
          {completionMutation.isPending ? (
            <Spinner label={msg.recoveryResetting} />
          ) : (
            msg.recoveryResetSubmit
          )}
        </Button>
      </div>
    </form>
  );
}

function PasswordResetUnusableLink() {
  const { locale } = useLocale();
  const msg = getAccountMessages(locale);
  const statusRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    statusRef.current?.focus();
  }, []);

  return (
    <div className="grid gap-5">
      <div
        ref={statusRef}
        role="status"
        aria-labelledby="reset-link-invalid-title"
        tabIndex={-1}
        className="rounded-[var(--radius-control)] border-s-4 border-[var(--error)] bg-[var(--error-surface)] p-3 text-sm font-medium text-[var(--error)]"
      >
        <p id="reset-link-invalid-title" className="font-semibold">
          {msg.recoveryLinkInvalidTitle}
        </p>
        <p className="mt-1">{msg.recoveryLinkInvalidMessage}</p>
      </div>

      <Link
        to="/forgot-password"
        className="inline-flex min-h-[44px] items-center justify-center rounded-[var(--radius-control)] border border-[var(--action)] px-4 py-2 text-center font-semibold text-[var(--action)] underline-offset-4 hover:bg-[var(--soft)]"
      >
        {msg.recoveryRequestNewLink}
      </Link>
    </div>
  );
}
