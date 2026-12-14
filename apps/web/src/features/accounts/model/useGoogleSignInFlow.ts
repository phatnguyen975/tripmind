import { useState } from "react";
import toast from "react-hot-toast";
import { useNavigate } from "react-router";
import { ApiError, type HttpClient, type SessionPayload } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { signInWithGoogle } from "../api/accountsApi";
import { getAccountMessages } from "../locales/messages";
import {
  clearGoogleContinuation,
  setGoogleContinuation,
} from "../model/googleContinuationStore";
import type { GoogleCredential } from "./googleIdentityClient";
import { savePendingRegistration } from "../model/registrationStorage";

export interface UseGoogleSignInFlowOptions {
  httpClient: HttpClient;
  onSignedIn: (payload: SessionPayload) => void;
}

/**
 * Coordinates the GIS popup attempt, backend exchange, and outcome transitions
 * for SignInPage and RegisterPage.
 */
export function useGoogleSignInFlow({
  httpClient,
  onSignedIn,
}: UseGoogleSignInFlowOptions) {
  const { locale } = useLocale();
  const msg = getAccountMessages(locale);
  const navigate = useNavigate();
  const [isPending, setIsPending] = useState(false);

  const completeGoogleSignIn = async (credential: GoogleCredential) => {
    if (isPending) return;
    setIsPending(true);
    try {
      const response = await signInWithGoogle(httpClient, credential);

      if (response.outcome === "signedIn") {
        clearGoogleContinuation();
        onSignedIn(response);
        return;
      }

      if (response.outcome === "contactEmailRequired") {
        setGoogleContinuation({
          purpose: "contactEmail",
          continuationToken: response.continuationToken,
          expiresAt: response.expiresAt,
        });
        navigate("/google/contact-email");
        return;
      }

      if (response.outcome === "existingSignInRequired") {
        setGoogleContinuation({
          purpose: "linking",
          continuationToken: response.continuationToken,
          expiresAt: response.expiresAt,
        });
        navigate("/google/link");
        return;
      }

      if (response.outcome === "verificationRequired") {
        setGoogleContinuation({
          purpose: "verification",
          continuationToken: response.continuationToken,
          expiresAt: response.continuationExpiresAt,
        });
        savePendingRegistration({
          method: "google",
          registrationRef: response.registrationRef,
          expiresAt: response.expiresAt,
          resendAvailableAt: response.resendAvailableAt,
          delivery: response.delivery,
        });
        navigate("/register/verify");
      }
    } catch (err) {
      clearGoogleContinuation();
      if (err instanceof ApiError) {
        if (
          err.status === 401 ||
          err.problem.type === "urn:tripmind:problem:google-proof-rejected"
        ) {
          toast.error(msg.googleProofRejected);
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
        if (err.status === 422) {
          toast.error(msg.googleProofRejected);
          return;
        }
        if (err.status === 429) {
          toast.error(msg.rateLimited);
          return;
        }
      }
      toast.error(msg.serviceError);
    } finally {
      setIsPending(false);
    }
  };

  return { isPending, completeGoogleSignIn };
}
