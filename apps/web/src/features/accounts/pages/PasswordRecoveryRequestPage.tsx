import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useMemo, useRef } from "react";
import { useForm } from "react-hook-form";
import toast from "react-hot-toast";
import { Link, useNavigate } from "react-router";
import { ApiError, type HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FormField, inputBaseClasses, Spinner } from "@/shared/ui";
import { usePasswordRecoveryRequestMutation } from "../api/accountsApi";
import { getAccountMessages } from "../locales/messages";
import { formatRecoveryRateLimit } from "../model/passwordRecoveryFeedback";
import {
  createPasswordRecoveryRequestSchema,
  type PasswordRecoveryRequestFormValues,
} from "../model/passwordRecoverySchema";

export interface PasswordRecoveryRequestPageProps {
  httpClient: HttpClient;
}

/**
 * Public recovery request form. Every accepted submission continues to the
 * same acknowledgement, so the page never reveals whether an address is
 * eligible for recovery.
 */
export function PasswordRecoveryRequestPage({
  httpClient,
}: PasswordRecoveryRequestPageProps) {
  const { locale } = useLocale();
  const msg = getAccountMessages(locale);
  const navigate = useNavigate();
  const submittingRef = useRef(false);

  useEffect(() => {
    document.title = `${msg.recoveryRequestTitle} · TripMind`;
  }, [msg.recoveryRequestTitle]);

  const schema = useMemo(
    () =>
      createPasswordRecoveryRequestSchema({
        emailRequired: msg.emailRequired,
        emailInvalid: msg.emailInvalid,
      }),
    [msg.emailInvalid, msg.emailRequired],
  );

  const {
    register,
    handleSubmit,
    setError,
    setFocus,
    formState: { errors },
  } = useForm<PasswordRecoveryRequestFormValues>({
    resolver: zodResolver(schema),
    shouldFocusError: false,
    defaultValues: { email: "" },
  });

  const requestMutation = usePasswordRecoveryRequestMutation(httpClient, () => {
    navigate("/forgot-password/sent");
  });

  const onSubmit = async (values: PasswordRecoveryRequestFormValues) => {
    if (submittingRef.current) return;
    submittingRef.current = true;
    try {
      await requestMutation.mutateAsync(values);
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 422 && err.problem.errors?.length) {
          let firstField: keyof PasswordRecoveryRequestFormValues | null = null;
          for (const fieldErr of err.problem.errors) {
            if (fieldErr.pointer !== "/email") continue;
            if (!firstField) firstField = "email";
            setError("email", {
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

  return (
    <div className="grid gap-5">
      <form
        aria-busy={requestMutation.isPending}
        onSubmit={(e) => {
          void handleSubmit(onSubmit, (fieldErrors) => {
            if (fieldErrors.email) setFocus("email");
          })(e);
        }}
        noValidate
        className="grid gap-4"
      >
        <FormField
          id="recovery-email"
          label={msg.emailLabel}
          required
          error={errors.email?.message}
        >
          {(controlProps) => (
            <input
              type="email"
              autoComplete="email"
              maxLength={254}
              placeholder={msg.emailPlaceholder}
              className={inputBaseClasses}
              {...controlProps}
              {...register("email")}
            />
          )}
        </FormField>

        <div className="pt-2">
          <Button
            type="submit"
            variant="primary"
            disabled={requestMutation.isPending}
            className="w-full"
          >
            {requestMutation.isPending ? (
              <Spinner label={msg.recoveryRequestSubmitting} />
            ) : (
              msg.recoveryRequestSubmit
            )}
          </Button>
        </div>
      </form>

      <p className="text-center text-sm text-[var(--muted)]">
        <Link
          to="/signin"
          className="font-semibold text-[var(--route)] underline-offset-4 hover:underline"
        >
          {msg.recoveryBackToSignIn}
        </Link>
      </p>
    </div>
  );
}
