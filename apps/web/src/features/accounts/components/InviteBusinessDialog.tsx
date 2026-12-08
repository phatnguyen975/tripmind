import { X } from "lucide-react";
import { Dialog } from "radix-ui";
import { useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner } from "@/shared/ui";
import { useCreateBusinessInvitationMutation } from "../api/businessInvitationsApi";
import { businessInvitationMessages } from "../locales/businessInvitationsMessages";
import {
  describeBusinessInvitationProblem,
  validateProvisionBusinessInput,
  type BusinessInvitationSummary,
  type ProvisionBusinessErrors,
} from "../model/businessInvitationsSchema";

export interface InviteBusinessDialogProps {
  httpClient: HttpClient;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onCreated: (summary: BusinessInvitationSummary) => void;
}

export function InviteBusinessDialog({
  httpClient,
  open,
  onOpenChange,
  onCreated,
}: InviteBusinessDialogProps) {
  const { locale } = useLocale();
  const copy = businessInvitationMessages[locale];
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [fieldErrors, setFieldErrors] = useState<ProvisionBusinessErrors>({});
  const [submitError, setSubmitError] = useState<string | null>(null);

  const nameRef = useRef<HTMLInputElement>(null);
  const emailRef = useRef<HTMLInputElement>(null);

  const mutation = useCreateBusinessInvitationMutation(httpClient);

  const resetForm = () => {
    setDisplayName("");
    setEmail("");
    setFieldErrors({});
    setSubmitError(null);
  };

  const handleOpenChange = (next: boolean) => {
    if (mutation.isPending) return;
    if (!next) {
      resetForm();
    }
    onOpenChange(next);
  };

  const focusFirstError = (errors: ProvisionBusinessErrors) => {
    if (errors.displayName) {
      nameRef.current?.focus();
    } else if (errors.email) {
      emailRef.current?.focus();
    }
  };

  const handleSubmit = async (event: React.FormEvent) => {
    event.preventDefault();
    setSubmitError(null);

    const validation = validateProvisionBusinessInput({ displayName, email });
    if (validation.displayName || validation.email) {
      setFieldErrors(validation);
      focusFirstError(validation);
      return;
    }

    setFieldErrors({});
    try {
      const created = await mutation.mutateAsync({ displayName, email });
      resetForm();
      onOpenChange(false);
      onCreated(created);
    } catch (error) {
      const problem = describeBusinessInvitationProblem(error);
      if (problem.kind === "invalidInput") {
        setFieldErrors(problem.fieldErrors);
        focusFirstError(problem.fieldErrors);
      } else if (problem.kind === "emailInUse") {
        setSubmitError(copy.emailInUseError);
      } else {
        setSubmitError(copy.genericSubmitError);
      }
    }
  };

  return (
    <Dialog.Root open={open} onOpenChange={handleOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-black/50 backdrop-blur-xs" />
        <Dialog.Content
          aria-modal="true"
          className="fixed top-1/2 left-1/2 z-50 w-[min(92vw,30rem)] -translate-x-1/2 -translate-y-1/2 rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-6 shadow-xl focus:outline-none"
        >
          <div className="flex items-center justify-between gap-3">
            <Dialog.Title className="text-lg font-bold text-[var(--text)]">
              {copy.inviteModalTitle}
            </Dialog.Title>
            <Dialog.Close asChild>
              <button
                type="button"
                aria-label={copy.inviteModalClose}
                disabled={mutation.isPending}
                className="inline-flex h-11 w-11 cursor-pointer items-center justify-center rounded-full border-0 bg-transparent text-[var(--muted)] transition-colors hover:bg-[var(--soft)] hover:text-[var(--text)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--route)]"
              >
                <X className="h-5 w-5" aria-hidden="true" />
              </button>
            </Dialog.Close>
          </div>

          <form onSubmit={handleSubmit} noValidate className="mt-4 space-y-4">
            {submitError ? (
              <FeedbackBanner tone="error" message={submitError} />
            ) : null}

            <div className="space-y-1.5">
              <label
                htmlFor="invite-display-name"
                className="block text-sm font-semibold text-[var(--text)]"
              >
                {copy.displayNameLabel}{" "}
                <span className="text-[var(--error)]" aria-hidden="true">
                  {copy.requiredIndicator}
                </span>
              </label>
              <input
                ref={nameRef}
                id="invite-display-name"
                type="text"
                required
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                placeholder={copy.displayNamePlaceholder}
                aria-invalid={fieldErrors.displayName ? "true" : undefined}
                aria-describedby={
                  fieldErrors.displayName
                    ? "invite-display-name-error"
                    : undefined
                }
                className="min-h-[44px] w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3 py-2 text-sm text-[var(--text)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--route)]"
              />
              {fieldErrors.displayName ? (
                <p
                  id="invite-display-name-error"
                  className="text-xs font-medium text-[var(--error)]"
                >
                  {copy.fieldErrors.displayName[fieldErrors.displayName]}
                </p>
              ) : null}
            </div>

            <div className="space-y-1.5">
              <label
                htmlFor="invite-email"
                className="block text-sm font-semibold text-[var(--text)]"
              >
                {copy.emailLabel}{" "}
                <span className="text-[var(--error)]" aria-hidden="true">
                  {copy.requiredIndicator}
                </span>
              </label>
              <input
                ref={emailRef}
                id="invite-email"
                type="email"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder={copy.emailPlaceholder}
                aria-invalid={fieldErrors.email ? "true" : undefined}
                aria-describedby={
                  fieldErrors.email ? "invite-email-error" : undefined
                }
                className="min-h-[44px] w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3 py-2 text-sm text-[var(--text)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--route)]"
              />
              {fieldErrors.email ? (
                <p
                  id="invite-email-error"
                  className="text-xs font-medium text-[var(--error)]"
                >
                  {copy.fieldErrors.email[fieldErrors.email]}
                </p>
              ) : null}
            </div>

            <div className="flex flex-wrap justify-end gap-2 pt-2">
              <Dialog.Close asChild>
                <Button
                  type="button"
                  variant="secondary"
                  disabled={mutation.isPending}
                >
                  {copy.cancelButton}
                </Button>
              </Dialog.Close>
              <Button
                type="submit"
                variant="primary"
                disabled={mutation.isPending}
              >
                {mutation.isPending
                  ? copy.submittingInvite
                  : copy.submitInviteButton}
              </Button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
