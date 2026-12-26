import { zodResolver } from "@hookform/resolvers/zod";
import { useEffect, useMemo } from "react";
import { useForm } from "react-hook-form";
import toast from "react-hot-toast";
import { Link, useNavigate } from "react-router";
import { ApiError, type HttpClient, type SessionPayload } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  FormField,
  inputBaseClasses,
  PasswordField,
  Spinner,
} from "@/shared/ui";
import { useStartRegistrationMutation } from "../api/accountsApi";
import { GoogleAuthSection } from "../components/GoogleAuthSection";
import { applyProblemFieldErrors } from "../model/formErrors";
import { getAccountMessages } from "../locales/messages";
import type { GooglePromptFn } from "../model/googleIdentityClient";
import {
  createRegistrationSchema,
  type RegistrationFormValues,
} from "../model/registrationSchema";
import {
  savePendingRegistration,
  setRegistrationMemoryDraft,
} from "../model/registrationStorage";
import { useGoogleSignInFlow } from "../model/useGoogleSignInFlow";

export interface RegisterPageProps {
  httpClient: HttpClient;
  googleClientId?: string;
  googlePrompt?: GooglePromptFn;
  onSignedIn?: (payload: SessionPayload) => void;
}

export function RegisterPage({
  httpClient,
  googleClientId,
  googlePrompt,
  onSignedIn,
}: RegisterPageProps) {
  const { locale, t } = useLocale();
  const msg = getAccountMessages(locale);
  const navigate = useNavigate();

  useEffect(() => {
    document.title = `${msg.registerTitle} · TripMind`;
  }, [msg.registerTitle]);

  const schema = useMemo(
    () =>
      createRegistrationSchema({
        displayNameRequired: msg.displayNameRequired,
        displayNameTooLong: msg.displayNameTooLong,
        emailRequired: msg.emailRequired,
        emailInvalid: msg.emailInvalid,
        passwordRequired: msg.passwordRequired,
        passwordWeak: msg.passwordWeak,
      }),
    [
      msg.displayNameRequired,
      msg.displayNameTooLong,
      msg.emailInvalid,
      msg.emailRequired,
      msg.passwordRequired,
      msg.passwordWeak,
    ],
  );

  const {
    register,
    handleSubmit,
    setError,
    setFocus,
    formState: { errors },
  } = useForm<RegistrationFormValues>({
    resolver: zodResolver(schema),
    shouldFocusError: false,
    defaultValues: { displayName: "", email: "", password: "" },
  });

  const registerMutation = useStartRegistrationMutation(
    httpClient,
    (payload, variables) => {
      savePendingRegistration({
        registrationRef: payload.registrationRef,
        expiresAt: payload.expiresAt,
        resendAvailableAt: payload.resendAvailableAt,
        delivery: payload.delivery,
      });
      setRegistrationMemoryDraft({
        email: variables.email.trim(),
        password: variables.password,
      });
      navigate("/register/verify");
    },
  );

  const googleSignIn = useGoogleSignInFlow({
    httpClient,
    onSignedIn: (payload) => {
      onSignedIn?.(payload);
    },
  });

  const onSubmit = async (values: RegistrationFormValues) => {
    try {
      await registerMutation.mutateAsync(values);
    } catch (err) {
      if (err instanceof ApiError) {
        if (
          err.status === 422 &&
          applyProblemFieldErrors(
            err.problem.errors,
            {
              "/displayName": "displayName",
              "/email": "email",
              "/password": "password",
            },
            setError,
            setFocus,
          )
        ) {
          return;
        }
        if (err.status === 409) {
          toast.error(msg.registrationUnavailable);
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
    <div className="grid min-w-0 gap-5">
      <form
        onSubmit={(e) => {
          void handleSubmit(onSubmit, (fieldErrors) => {
            const first = fieldErrors.displayName
              ? "displayName"
              : fieldErrors.email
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
        <FormField
          id="register-display-name"
          label={msg.displayNameLabel}
          required
          error={errors.displayName?.message}
        >
          {(controlProps) => (
            <input
              type="text"
              autoComplete="name"
              placeholder={msg.displayNamePlaceholder}
              className={inputBaseClasses}
              {...controlProps}
              {...register("displayName")}
            />
          )}
        </FormField>

        <FormField
          id="register-email"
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
          id="register-password"
          label={msg.passwordLabel}
          required
          autoComplete="new-password"
          placeholder={msg.passwordPlaceholder}
          hint={msg.passwordGuidance}
          showLabel={t("common.showPassword")}
          hideLabel={t("common.hidePassword")}
          error={errors.password?.message}
          {...register("password")}
        />

        <div className="pt-2">
          <Button
            type="submit"
            variant="primary"
            disabled={registerMutation.isPending || googleSignIn.isPending}
            className="w-full"
          >
            {registerMutation.isPending ? (
              <Spinner label={msg.registering} />
            ) : (
              msg.registerSubmit
            )}
          </Button>
        </div>
      </form>

      <GoogleAuthSection
        orLabel={msg.orDivider}
        providerText="signup_with"
        buttonLabel={msg.continueWithGoogle}
        loadingLabel={msg.continuingWithGoogle}
        isPending={googleSignIn.isPending}
        disabled={registerMutation.isPending}
        httpClient={httpClient}
        googleClientId={googleClientId}
        googlePrompt={googlePrompt}
        onCredential={googleSignIn.completeGoogleSignIn}
      />

      <p className="text-center text-sm text-[var(--muted)]">
        {msg.hasAccountPrompt}{" "}
        <Link
          to="/signin"
          className="font-semibold text-[var(--route)] underline-offset-4 hover:underline"
        >
          {msg.signInLink}
        </Link>
      </p>
    </div>
  );
}
