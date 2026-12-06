import { Dialog } from "radix-ui";
import { useEffect, useId, useRef, useState } from "react";
import { ApiError } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { formatDateTime } from "./formatDateTime";
import { groupMessages } from "./messages";

type Days = 1 | 7 | 30;
const choices: Days[] = [1, 7, 30];

interface Issued {
  link: string;
  expiresAt: string;
}

interface Props {
  /** A live link is replaced by the one this dialog creates. */
  live: boolean;
  isCurrent: () => boolean;
  onOpen?: () => void;
  onAttempt?: () => void;
  onIssue: (
    expiresInDays: Days,
  ) => Promise<{ token: string; expiresAt: string }>;
  /** The dialog closed after it had shown a link; the token is discarded. */
  onIssuedClosed: () => void;
  /** The outcome of a request is unknown, so the status must be read again. */
  onUncertain: () => void;
  onDenied: () => void;
  onExpired: () => void;
  onNotFound: () => void;
  onOrganizerRequired: () => void;
}

const isProblem = (error: unknown, status: number, type: string) =>
  error instanceof ApiError &&
  error.status === status &&
  error.problem.type === `urn:tripmind:problem:${type}`;

export function IssueInvitationDialog({
  live,
  isCurrent,
  onOpen,
  onAttempt,
  onIssue,
  onIssuedClosed,
  onUncertain,
  onDenied,
  onExpired,
  onNotFound,
  onOrganizerRequired,
}: Props) {
  const { locale } = useLocale();
  const copy = groupMessages[locale];
  const legendId = useId();
  const errorId = useId();
  const [open, setOpen] = useState(false);
  const [days, setDays] = useState<Days>(7);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<"expiry" | "failed" | null>(null);
  // The token lives only here, in component state, and only while the
  // dialog shows it.
  const [issued, setIssued] = useState<Issued | null>(null);
  const [copied, setCopied] = useState(0);
  const content = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLInputElement>(null);
  const openRef = useRef(false);
  const issuedRef = useRef(false);
  const mountedRef = useRef(false);
  const pendingRef = useRef(false);
  const generation = useRef(0);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      openRef.current = false;
    };
  }, []);
  useEffect(() => {
    if (!issued) return;
    field.current?.focus();
    field.current?.select();
  }, [issued]);
  const changeOpen = (next: boolean) => {
    generation.current++;
    openRef.current = next;
    setOpen(next);
    if (next) {
      onOpen?.();
      setDays(7);
      setError(null);
      setCopied(0);
      return;
    }
    const hadLink = issuedRef.current;
    issuedRef.current = false;
    setIssued(null);
    setCopied(0);
    if (hadLink) onIssuedClosed();
  };
  const perform = async () => {
    if (pendingRef.current) return;
    pendingRef.current = true;
    setBusy(true);
    setError(null);
    onAttempt?.();
    const currentGeneration = generation.current;
    try {
      const result = await onIssue(days);
      if (!mountedRef.current || !isCurrent()) return;
      if (openRef.current && generation.current === currentGeneration) {
        issuedRef.current = true;
        setIssued({
          link: `${window.location.origin}/join#${result.token}`,
          expiresAt: result.expiresAt,
        });
      } else {
        // Closed while the request ran: the link was issued but never shown.
        onUncertain();
      }
    } catch (failure) {
      if (!mountedRef.current || !isCurrent()) return;
      const stillOpen =
        openRef.current && generation.current === currentGeneration;
      if (isProblem(failure, 403, "access-denied")) {
        changeOpen(false);
        onDenied();
      } else if (failure instanceof ApiError && failure.status === 401) {
        changeOpen(false);
        onExpired();
      } else if (failure instanceof ApiError && failure.status === 404) {
        changeOpen(false);
        onNotFound();
      } else if (isProblem(failure, 403, "organizer-required")) {
        changeOpen(false);
        onOrganizerRequired();
      } else if (
        stillOpen &&
        isProblem(failure, 422, "invalid-input") &&
        failure instanceof ApiError &&
        failure.problem.errors?.some(
          (item) => item.pointer === "/expiresInDays",
        )
      ) {
        setError("expiry");
      } else {
        // A lost response may already have issued a link.
        if (stillOpen) setError("failed");
        onUncertain();
      }
    } finally {
      pendingRef.current = false;
      if (mountedRef.current) setBusy(false);
    }
  };
  const copyLink = async () => {
    if (!issued) return;
    try {
      await navigator.clipboard.writeText(issued.link);
      setCopied((count) => count + 1);
    } catch {
      field.current?.focus();
      field.current?.select();
    }
  };
  const label: Record<Days, string> = {
    1: copy.days1,
    7: copy.days7,
    30: copy.days30,
  };
  return (
    <Dialog.Root open={open} onOpenChange={changeOpen}>
      <Dialog.Trigger asChild>
        <Button variant={live ? "secondary" : "primary"}>
          {live ? copy.replaceLink : copy.createLink}
        </Button>
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
        <Dialog.Content
          ref={content}
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            content.current
              ?.querySelector<HTMLInputElement>("input[type=radio]:checked")
              ?.focus();
          }}
          onInteractOutside={(event) => {
            // A link shown once must not vanish on a stray click.
            if (issued) event.preventDefault();
          }}
          aria-describedby={undefined}
          className="fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-2rem)] w-[min(32rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 flex-col overflow-y-auto rounded-[var(--radius-surface)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-[var(--overlay-shadow)]"
        >
          <div className="flex items-start justify-between gap-3">
            <Dialog.Title className="text-xl font-bold">
              {issued ? copy.linkTitle : copy.issueTitle}
            </Dialog.Title>
            <Dialog.Close asChild>
              <Button aria-label={copy.close} variant="ghost">
                ×
              </Button>
            </Dialog.Close>
          </div>
          {issued ? (
            <div className="mt-5 space-y-4">
              <p>{copy.linkOnce}</p>
              <div className="grid gap-1.5">
                <label
                  htmlFor={`${legendId}-link`}
                  className="text-sm font-semibold"
                >
                  {copy.linkLabel}
                </label>
                <input
                  id={`${legendId}-link`}
                  ref={field}
                  readOnly
                  value={issued.link}
                  onFocus={(event) => event.currentTarget.select()}
                  className="min-h-11 w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3 text-[var(--text)]"
                />
              </div>
              <p className="text-sm">
                {copy.linkExpires.replace(
                  "{date}",
                  formatDateTime(issued.expiresAt, locale),
                )}
              </p>
              <p role="status" aria-live="polite" className="min-h-6 text-sm">
                {copied > 0 && <span key={copied}>{copy.linkCopied}</span>}
              </p>
              <div className="flex flex-wrap justify-end gap-2">
                <Button onClick={() => void copyLink()}>{copy.copyLink}</Button>
                <Dialog.Close asChild>
                  <Button variant="primary">{copy.done}</Button>
                </Dialog.Close>
              </div>
            </div>
          ) : (
            <form
              onSubmit={(event) => {
                event.preventDefault();
                void perform();
              }}
              noValidate
              className="mt-5 space-y-4"
            >
              {live && (
                <p className="rounded-[var(--radius-control)] bg-[var(--soft)] p-3">
                  {copy.replaceWarning}
                </p>
              )}
              <fieldset
                role="radiogroup"
                aria-labelledby={legendId}
                aria-invalid={error === "expiry" ? true : undefined}
                aria-describedby={error === "expiry" ? errorId : undefined}
                className="grid gap-2"
              >
                <legend id={legendId} className="mb-1 text-sm font-semibold">
                  {copy.expiry}
                </legend>
                {choices.map((choice) => (
                  <label
                    key={choice}
                    className="flex min-h-11 items-center gap-3"
                  >
                    <input
                      type="radio"
                      name={`${legendId}-expiry`}
                      value={choice}
                      checked={days === choice}
                      onChange={() => setDays(choice)}
                      className="size-5"
                    />
                    {label[choice]}
                  </label>
                ))}
                {error === "expiry" && (
                  <p id={errorId} className="text-sm text-[var(--error)]">
                    {copy.errExpiry}
                  </p>
                )}
              </fieldset>
              {error === "failed" && (
                <p role="alert" className="text-[var(--error)]">
                  {copy.issueError}
                </p>
              )}
              <div className="flex flex-wrap justify-end gap-2">
                <Dialog.Close asChild>
                  <Button>{copy.cancel}</Button>
                </Dialog.Close>
                <Button type="submit" variant="primary" disabled={busy}>
                  {busy ? copy.issuing : copy.issueSubmit}
                </Button>
              </div>
            </form>
          )}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
