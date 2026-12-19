import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, StatusChip } from "@/shared/ui";
import type { ReportReason } from "../api/stopReportSchemas";
import { createStopReport, stopReportsQueryKeys } from "../api/stopReportsApi";
import { stopFeedbackMessages } from "../locales/messages";
import { listReportReasons } from "../model/reportReasons";
import { describeStopReportProblem } from "../model/stopReportProblem";
import { useOwnReports } from "../model/useOwnReports";

export interface ReportStopTarget {
  client: HttpClient;
  accountId: string;
  scheduleId: string;
  /** The schedule's current revision, as the member sees it. */
  revision: number;
  stopId: string;
  placeName: string;
  /** The schedule is missing or the member may no longer read it. */
  onNotFound: () => void;
  /** A request found that the session or its access has ended. */
  onSessionProblem: (kind: "unauthenticated" | "accessDenied") => void;
}

export type ReportStopDialogProps = ReportStopTarget & {
  /** Close without reloading. */
  onDismiss: () => void;
  onReported: () => void;
  onReload: () => Promise<boolean>;
};

/** The modal that reports one stop for one of four reasons. */
export function ReportStopDialog({
  client,
  accountId,
  scheduleId,
  revision,
  stopId,
  placeName,
  onNotFound,
  onSessionProblem,
  onDismiss,
  onReported,
  onReload,
}: ReportStopDialogProps) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale];
  const id = useId();
  const dialog = useRef<HTMLDialogElement>(null);
  const title = useRef<HTMLHeadingElement>(null);
  const failure = useRef<HTMLDivElement>(null);
  const [reason, setReason] = useState<ReportReason | null>(null);
  const [reload, setReload] = useState<"idle" | "pending" | "failed">("idle");
  // Set before React redraws the button, so two presses send one report.
  const sending = useRef(false);
  const queryClient = useQueryClient();

  useLayoutEffect(() => {
    const node = dialog.current!;
    node.showModal();
    title.current?.focus();
    return () => node.close();
  }, []);

  const own = useOwnReports({ client, accountId, scheduleId, revision });
  const reported = new Set(
    own.data
      ?.filter((report) => report.stop.stopId === stopId)
      .map((report) => report.reason),
  );

  // The listed reports and the member's own are both under this key.
  const readReportsAgain = () =>
    void queryClient.invalidateQueries({
      queryKey: stopReportsQueryKeys.schedule(accountId, scheduleId),
    });

  const submission = useMutation({
    mutationFn: (chosen: ReportReason) =>
      createStopReport(
        client,
        scheduleId,
        { revision, stopId, reason: chosen },
        { locale },
      ),
    gcTime: 0,
    onSuccess: () => {
      readReportsAgain();
      onReported();
    },
    onError: (error) => {
      sending.current = false;
      const { kind } = describeStopReportProblem(error);
      if (kind === "duplicate") readReportsAgain();
      if (kind === "scheduleNotFound") onNotFound();
      if (kind === "unauthenticated" || kind === "accessDenied") {
        onSessionProblem(kind);
      }
    },
  });

  const busy = submission.isPending || reload === "pending";
  const problem = submission.error
    ? describeStopReportProblem(submission.error)
    : null;
  const close = () => {
    if (!busy) onDismiss();
  };

  // Submit and Reload are disabled while their request runs, and a duplicate
  // keeps Submit disabled: the message takes the focus they held.
  useEffect(() => {
    if (submission.error && reload !== "pending") failure.current?.focus();
  }, [submission.error, reload]);

  const reloadSchedule = async () => {
    setReload("pending");
    if (await onReload()) readReportsAgain();
    else setReload("failed");
  };

  let alert = null;
  if (problem?.kind === "staleRevision") {
    alert = (
      <FeedbackBanner
        ref={failure}
        tabIndex={-1}
        tone="error"
        message={reload === "failed" ? copy.reloadError : copy.staleError}
        action={
          <Button
            disabled={reload === "pending"}
            onClick={() => void reloadSchedule()}
          >
            {copy.reloadLatest}
          </Button>
        }
      />
    );
  } else if (problem) {
    const message = {
      duplicate: copy.duplicateError,
      invalidInput: copy.invalidInputError,
      // These leave the modal.
      scheduleNotFound: null,
      unauthenticated: null,
      accessDenied: null,
      invalidListQuery: copy.submitError,
      reportNotFound: copy.submitError,
      error: copy.submitError,
    }[problem.kind];
    alert = (
      <FeedbackBanner
        ref={failure}
        tabIndex={-1}
        tone="error"
        message={message}
      />
    );
  }

  return (
    <dialog
      ref={dialog}
      id="report-dialog"
      aria-labelledby={`${id}-title`}
      onCancel={(event) => {
        event.preventDefault();
        close();
      }}
      // A browser may close it anyway, on a second Escape.
      onClose={() => {
        const node = dialog.current;
        if (!node || node.open) return;
        // Closing during a request would let a new modal send it again.
        if (busy || sending.current) node.showModal();
        else onDismiss();
      }}
      className="m-auto max-h-[calc(100dvh-2rem)] w-[min(32rem,calc(100vw-1.5rem))] overflow-y-auto rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-4 text-base font-normal text-[var(--text)] backdrop:bg-black/50 sm:p-5"
    >
      <form
        className="space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!reason || reported.has(reason) || sending.current) return;
          sending.current = true;
          submission.mutate(reason);
        }}
      >
        <h2
          id={`${id}-title`}
          ref={title}
          tabIndex={-1}
          className="text-xl font-bold break-words"
        >
          {copy.dialogTitle.replace("{place}", placeName)}
        </h2>
        {alert}
        <fieldset className="min-w-0 space-y-2">
          <legend className="mb-2 text-sm font-semibold">
            {copy.chooseReason}
          </legend>
          {listReportReasons(locale).map((option) => {
            const disabled = reported.has(option.reason);
            const name = `${id}-${option.reason}`;
            return (
              <label
                key={option.reason}
                className={`flex min-h-11 items-start gap-3 rounded-[var(--radius-control)] border p-3 ${
                  disabled
                    ? "cursor-not-allowed border-dashed border-[var(--line)] text-[var(--muted)]"
                    : "cursor-pointer border-[var(--line)] has-[:checked]:border-[var(--action)] has-[:checked]:bg-[var(--soft)]"
                }`}
              >
                <input
                  type="radio"
                  name={`${id}-reason`}
                  value={option.reason}
                  checked={reason === option.reason}
                  disabled={disabled}
                  onChange={() => setReason(option.reason)}
                  aria-labelledby={`${name}-label`}
                  aria-describedby={`${name}-description`}
                  className="mt-1 size-5 shrink-0 accent-[var(--action)]"
                />
                <span className="min-w-0 [overflow-wrap:anywhere]">
                  <span id={`${name}-label`} className="block font-semibold">
                    {option.label}
                    {disabled && (
                      <>
                        {" "}
                        <StatusChip label={copy.reported} />
                      </>
                    )}
                  </span>
                  <span id={`${name}-description`} className="block text-sm">
                    {option.description}
                  </span>
                </span>
              </label>
            );
          })}
        </fieldset>
        <div className="flex flex-wrap justify-end gap-2">
          <Button disabled={busy} onClick={close}>
            {copy.cancel}
          </Button>
          <Button
            type="submit"
            variant="primary"
            disabled={!reason || reported.has(reason) || busy}
          >
            {copy.submit}
          </Button>
        </div>
      </form>
    </dialog>
  );
}
