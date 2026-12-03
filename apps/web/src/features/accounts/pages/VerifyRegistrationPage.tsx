import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useMemo, useState } from "react";
import { useForm } from "react-hook-form";
import toast from "react-hot-toast";
import { Navigate, useNavigate } from "react-router";
import { ApiError, type HttpClient, type SessionPayload } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  FormField,
  inputBaseClasses,
  PasswordField,
  Spinner,
} from "@/shared/ui";
import {
  useResendRegistrationMutation,
  useVerifyRegistrationMutation,
} from "../api/accountsApi";
import { getAccountMessages } from "../locales/messages";
import {
  createVerificationSchema,
  type VerificationFormValues,
} from "../model/registrationSchema";
import {
  clearPendingRegistration,
  getRegistrationMemoryDraft,
  loadPendingRegistration,
  savePendingRegistration,
  type StoredRegistrationState,
} from "../model/registrationStorage";

export interface VerifyRegistrationPageProps {
  httpClient: HttpClient;
  onSignedIn: (payload: SessionPayload) => void;
}

function computeRemainingSeconds(isoTimestamp: string | undefined): number {
  if (!isoTimestamp) return 0;
  const target = Date.parse(isoTimestamp);
  if (Number.isNaN(target)) return 0;
  return Math.max(0, Math.ceil((target - Date.now()) / 1000));
}

export function VerifyRegistrationPage({
  httpClient,
  onSignedIn,
}: VerifyRegistrationPageProps) {
  const { locale, t } = useLocale();
  const msg = getAccountMessages(locale);
  const navigate = useNavigate();

  const [pendingState, setPendingState] =
    useState<StoredRegistrationState | null>(() => loadPendingRegistration());
  const [memoryDraft] = useState(() => getRegistrationMemoryDraft());
  const [cooldownSeconds, setCooldownSeconds] = useState(() =>
    computeRemainingSeconds(pendingState?.resendAvailableAt),
  );
  const [expiredRegistration, setExpiredRegistration] = useState(false);

  const requirePassword = !memoryDraft?.password;

  useEffect(() => {
    document.title = `${msg.verifyTitle} · TripMind`;
  }, [msg.verifyTitle]);

  useEffect(() => {
    if (pendingState?.delivery === "unavailable") {
      toast.error(msg.deliveryUnavailable, { id: "delivery-unavailable" });
    }
  }, [msg.deliveryUnavailable, pendingState?.delivery]);

  useEffect(() => {
    if (cooldownSeconds <= 0) return;
    const timer = window.setInterval(() => {
      setCooldownSeconds((prev) => (prev <= 1 ? 0 : prev - 1));
    }, 1000);
    return () => window.clearInterval(timer);
  }, [cooldownSeconds]);

  const schema = useMemo(
    () =>
      createVerificationSchema(
        {
          codeRequired: msg.codeRequired,
          codeTooLong: msg.codeTooLong,
          passwordRequired: msg.passwordRequired,
          passwordWeak: msg.passwordWeak,
        },
        { requirePassword },
      ),
    [
      msg.codeRequired,
      msg.codeTooLong,
      msg.passwordRequired,
      msg.passwordWeak,
      requirePassword,
    ],
  );

  const {
    register,
    handleSubmit,
    setError,
    setFocus,
    formState: { errors },
  } = useForm<VerificationFormValues>({
    resolver: zodResolver(schema),
    shouldFocusError: false,
    defaultValues: { code: "", password: "" },
  });

  const verifyMutation = useVerifyRegistrationMutation(
    httpClient,
    (payload) => {
      clearPendingRegistration();
      onSignedIn(payload);
    },
  );

  const resendMutation = useResendRegistrationMutation(
    httpClient,
    (payload) => {
      const nextState: StoredRegistrationState = {
        registrationRef: payload.registrationRef,
        expiresAt: payload.expiresAt,
        resendAvailableAt: payload.resendAvailableAt,
        delivery: payload.delivery,
      };
      savePendingRegistration(nextState);
      setPendingState(nextState);
      setCooldownSeconds(computeRemainingSeconds(payload.resendAvailableAt));
      if (payload.delivery === "unavailable") {
        toast.error(msg.deliveryUnavailable, { id: "delivery-unavailable" });
      } else {
        toast.success(msg.resendSuccess, { id: "resend-success" });
      }
    },
  );

  if (!pendingState) {
    return <Navigate to="/register" replace />;
  }

  const handleRestartRegistration = () => {
    clearPendingRegistration();
    navigate("/register", { replace: true });
  };

  const handleResend = async () => {
    try {
      await resendMutation.mutateAsync(pendingState.registrationRef);
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 429) {
          if (err.retryAfterSeconds && err.retryAfterSeconds > 0) {
            setCooldownSeconds(err.retryAfterSeconds);
          }
          toast.error(msg.rateLimited);
          return;
        }
        if (
          err.status === 422 &&
          err.problem.type === "urn:tripmind:problem:registration-unavailable"
        ) {
          setExpiredRegistration(true);
          toast.error(msg.registrationExpired);
          return;
        }
      }
      toast.error(msg.serviceError);
    }
  };

  const onSubmit = async (values: VerificationFormValues) => {
    const password = memoryDraft?.password ?? values.password ?? "";
    try {
      await verifyMutation.mutateAsync({
        method: "password",
        registrationRef: pendingState.registrationRef,
        code: values.code.trim(),
        password,
      });
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 422 && err.problem.errors?.length) {
          let firstField: keyof VerificationFormValues | null = null;
          for (const fieldErr of err.problem.errors) {
            const fieldName =
              fieldErr.pointer === "/code"
                ? "code"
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
        if (
          err.status === 422 &&
          err.problem.type === "urn:tripmind:problem:registration-unavailable"
        ) {
          setExpiredRegistration(true);
          toast.error(msg.registrationExpired);
          return;
        }
        if (err.status === 422) {
          toast.error(msg.verificationRejected);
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
    <div className="grid gap-5">
      <div className="space-y-1 text-sm text-[var(--muted)]">
        <p>
          {memoryDraft?.email ? (
            <>
              {msg.verifySubtitleWithEmail}{" "}
              <strong className="font-semibold text-[var(--text)]">
                {memoryDraft.email}
              </strong>
              .
            </>
          ) : (
            msg.verifySubtitleGeneric
          )}
        </p>
        <p>{msg.verifyExpiryHint}</p>
      </div>

      <form
        onSubmit={(e) => {
          void handleSubmit(onSubmit, (fieldErrors) => {
            const first = fieldErrors.code
              ? "code"
              : fieldErrors.password
                ? "password"
                : null;
            if (first) setFocus(first);
          })(e);
        }}
        noValidate
        className="grid gap-4"
      >
        <FormField
          id="verify-code"
          label={msg.codeLabel}
          required
          error={errors.code?.message}
        >
          {(controlProps) => (
            <input
              type="text"
              inputMode="numeric"
              autoComplete="one-time-code"
              placeholder={msg.codePlaceholder}
              className={inputBaseClasses}
              {...controlProps}
              {...register("code")}
            />
          )}
        </FormField>

        {requirePassword ? (
          <PasswordField
            id="verify-password"
            label={msg.passwordLabel}
            required
            autoComplete="current-password"
            hint={msg.passwordGuidance}
            showLabel={t("common.showPassword")}
            hideLabel={t("common.hidePassword")}
            error={errors.password?.message}
            {...register("password")}
          />
        ) : null}

        <div className="grid gap-2.5 pt-2">
          <Button
            type="submit"
            variant="primary"
            disabled={verifyMutation.isPending}
            className="w-full"
          >
            {verifyMutation.isPending ? (
              <Spinner label={msg.verifying} />
            ) : (
              msg.verifySubmit
            )}
          </Button>

          <Button
            type="button"
            variant="secondary"
            disabled={cooldownSeconds > 0 || resendMutation.isPending}
            onClick={() => {
              void handleResend();
            }}
            className="w-full"
          >
            {resendMutation.isPending ? (
              <Spinner label={msg.resending} />
            ) : cooldownSeconds > 0 ? (
              `${msg.resendWaitPrefix} ${cooldownSeconds}s`
            ) : (
              msg.resendButton
            )}
          </Button>
        </div>
      </form>

      <div className="flex flex-wrap items-center justify-between gap-2 text-sm">
        {expiredRegistration ? (
          <Button
            type="button"
            variant="secondary"
            onClick={handleRestartRegistration}
            className="w-full"
          >
            {msg.restartRegistration}
          </Button>
        ) : (
          <button
            type="button"
            onClick={handleRestartRegistration}
            className="cursor-pointer font-semibold text-[var(--route)] underline-offset-4 hover:underline"
          >
            {msg.changeEmailLink}
          </button>
        )}
      </div>
    </div>
  );
}
