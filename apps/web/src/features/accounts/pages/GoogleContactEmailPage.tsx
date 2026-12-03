import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useMemo } from "react";
import { useForm } from "react-hook-form";
import toast from "react-hot-toast";
import { Link, Navigate, useNavigate } from "react-router";
import { ApiError, type HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FormField, inputBaseClasses, Spinner } from "@/shared/ui";
import { useGoogleContactEmailMutation } from "../api/accountsApi";
import { getAccountMessages } from "../locales/messages";
import {
  clearGoogleContinuation,
  getGoogleContinuation,
  setGoogleContinuation,
} from "../model/googleContinuationStore";
import {
  createGoogleContactEmailSchema,
  type GoogleContactEmailFormValues,
} from "../model/googleSchema";
import { savePendingRegistration } from "../model/registrationStorage";

export interface GoogleContactEmailPageProps {
  httpClient: HttpClient;
}

export function GoogleContactEmailPage({
  httpClient,
}: GoogleContactEmailPageProps) {
  const { locale } = useLocale();
  const msg = getAccountMessages(locale);
  const navigate = useNavigate();

  const continuation = getGoogleContinuation("contactEmail");

  useEffect(() => {
    document.title = `${msg.googleContactTitle} · TripMind`;
  }, [msg.googleContactTitle]);

  const schema = useMemo(
    () =>
      createGoogleContactEmailSchema({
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
  } = useForm<GoogleContactEmailFormValues>({
    resolver: zodResolver(schema),
    shouldFocusError: false,
    defaultValues: { email: "" },
  });

  const contactMutation = useGoogleContactEmailMutation(
    httpClient,
    (payload) => {
      if (payload.outcome === "existingSignInRequired") {
        setGoogleContinuation({
          purpose: "linking",
          continuationToken: payload.continuationToken,
          expiresAt: payload.expiresAt,
        });
        navigate("/google/link", { replace: true });
        return;
      }

      setGoogleContinuation({
        purpose: "verification",
        continuationToken: payload.continuationToken,
        expiresAt: payload.continuationExpiresAt,
      });
      savePendingRegistration({
        method: "google",
        registrationRef: payload.registrationRef,
        expiresAt: payload.expiresAt,
        resendAvailableAt: payload.resendAvailableAt,
        delivery: payload.delivery,
      });
      navigate("/register/verify", { replace: true });
    },
  );

  if (!continuation && !contactMutation.isSuccess) {
    return <Navigate to="/signin" replace />;
  }

  const onSubmit = async (values: GoogleContactEmailFormValues) => {
    const activeContinuation = getGoogleContinuation("contactEmail");
    if (!activeContinuation) {
      toast.error(msg.googleProofRejected);
      navigate("/signin", { replace: true });
      return;
    }

    try {
      await contactMutation.mutateAsync({
        email: values.email,
        continuationToken: activeContinuation.continuationToken,
      });
    } catch (err) {
      if (err instanceof ApiError) {
        if (err.status === 422 && err.problem.errors?.length) {
          const emailErr = err.problem.errors.find(
            (item) => item.pointer === "/email",
          );
          if (emailErr) {
            setError("email", { type: "server", message: emailErr.message });
            setFocus("email");
            return;
          }
          clearGoogleContinuation();
          toast.error(msg.googleProofRejected);
          navigate("/signin", { replace: true });
          return;
        }
        if (
          err.status === 401 ||
          err.problem.type === "urn:tripmind:problem:google-proof-rejected"
        ) {
          clearGoogleContinuation();
          toast.error(msg.googleProofRejected);
          navigate("/signin", { replace: true });
          return;
        }
        if (err.status === 403) {
          toast.error(
            err.problem.type === "urn:tripmind:problem:origin-not-allowed"
              ? msg.originNotAllowed
              : msg.googleAccessDenied,
          );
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
      <p className="text-sm text-[var(--muted)]">{msg.googleContactSubtitle}</p>

      <form
        onSubmit={(e) => {
          void handleSubmit(onSubmit, (fieldErrors) => {
            if (fieldErrors.email) setFocus("email");
          })(e);
        }}
        noValidate
        className="grid gap-4"
      >
        <FormField
          id="google-contact-email"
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

        <div className="pt-2">
          <Button
            type="submit"
            variant="primary"
            disabled={contactMutation.isPending}
            className="w-full"
          >
            {contactMutation.isPending ? (
              <Spinner label={msg.googleContactSubmitting} />
            ) : (
              msg.googleContactSubmit
            )}
          </Button>
        </div>
      </form>

      <p className="text-center text-sm text-[var(--muted)]">
        <Link
          to="/signin"
          onClick={() => clearGoogleContinuation()}
          className="font-semibold text-[var(--route)] underline-offset-4 hover:underline"
        >
          {msg.signInLink}
        </Link>
      </p>
    </div>
  );
}
