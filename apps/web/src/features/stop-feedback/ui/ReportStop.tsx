import { useEffect, useRef, useState, type ReactNode } from "react";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { stopFeedbackMessages } from "../locales/messages";
import { ReportStopDialog, type ReportStopTarget } from "./ReportStopDialog";

export type ReportStopProps = ReportStopTarget & {
  /** The button's id, by which the page finds it again after a reload. */
  controlId: string;
  /**
   * Reads the schedule again and then moves focus back to the stop. False
   * when the read failed and nothing changed.
   */
  reload: () => Promise<boolean>;
  /** Shows a confirmation above the schedule and announces it. */
  announce: (message: ReactNode) => void;
};

function ReportRecorded() {
  const { locale } = useLocale();
  return <>{stopFeedbackMessages[locale].success}</>;
}

/** The Report button of one stop and the modal it opens. */
export function ReportStop({
  controlId,
  reload,
  announce,
  ...target
}: ReportStopProps) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale];
  const button = useRef<HTMLButtonElement>(null);
  const [open, setOpen] = useState(false);
  const restoreFocus = useRef(false);

  // After the modal is gone: the page behind an open one cannot take focus.
  useEffect(() => {
    if (open || !restoreFocus.current) return;
    restoreFocus.current = false;
    button.current?.focus();
  }, [open]);

  const dismiss = () => {
    restoreFocus.current = true;
    setOpen(false);
  };

  return (
    <>
      <Button
        ref={button}
        id={controlId}
        aria-label={copy.reportStop.replace("{place}", target.placeName)}
        onClick={() => setOpen(true)}
      >
        {copy.report}
      </Button>
      {open && (
        <ReportStopDialog
          {...target}
          onDismiss={dismiss}
          onReported={() => {
            announce(<ReportRecorded />);
            dismiss();
          }}
          onReload={async () => {
            const read = await reload();
            // The page places the focus: the stop may have moved or gone.
            if (read) setOpen(false);
            return read;
          }}
        />
      )}
    </>
  );
}
