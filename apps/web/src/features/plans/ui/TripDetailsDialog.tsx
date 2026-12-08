import { Dialog } from "radix-ui";
import { useEffect, useRef, useState } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, FormSummary } from "@/shared/ui";
import type { PlanningSession } from "../api/planningSchemas";
import { startingPlaceName } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import {
  fieldForPointer,
  serverErrorKey,
  tripFormFromSession,
  validateTripChange,
  type TripChanges,
  type TripError,
  type TripField,
  type TripFormValues,
} from "../model/tripForm";
import type { WriteOutcome } from "../model/useDraftWrites";
import { TripFields } from "./TripFields";

type Notice = "writeError" | "writeUnavailable" | "writeRejected";

interface Props {
  session: PlanningSession;
  client: HttpClient;
  /** The planner's editing controls are disabled. */
  disabled: boolean;
  onSubmit: (changes: TripChanges) => Promise<WriteOutcome>;
}

/**
 * Edit details: the trip's dates, daily hours, starting point and, for an
 * individual trip, the budget. Only changed inputs are sent.
 */
export function TripDetailsDialog({
  session,
  client,
  disabled,
  onSubmit,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const [open, setOpen] = useState(false);
  const [values, setValues] = useState<TripFormValues>(() =>
    tripFormFromSession(session.inputs, ""),
  );
  const [errors, setErrors] = useState<TripError[]>([]);
  const [notice, setNotice] = useState<Notice | null>(null);
  const [saving, setSaving] = useState(false);
  const [focusRequest, setFocusRequest] = useState(0);
  // Set when a write closes the dialog: focus then goes where the planner
  // needs it, or nowhere in particular, instead of back to the trigger.
  const handOff = useRef<{ focusKey: string | null } | null>(null);
  const content = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (focusRequest === 0 || errors.length === 0) return;
    content.current
      ?.querySelector<HTMLElement>(`#${CSS.escape(errors[0]!.field)}`)
      ?.focus();
  }, [focusRequest, errors]);

  const changeOpen = (next: boolean) => {
    if (saving) return;
    if (next) {
      // Each opening starts from the latest stored inputs.
      setValues(
        tripFormFromSession(
          session.inputs,
          startingPlaceName(session.inputs.startingPlace, locale),
        ),
      );
      setErrors([]);
      setNotice(null);
    }
    setOpen(next);
  };

  const closeAfterWrite = (focusKey: string | null) => {
    handOff.current = { focusKey };
    setOpen(false);
  };

  const showErrors = (next: TripError[]) => {
    setErrors(next);
    setFocusRequest((current) => current + 1);
  };

  const submit = async () => {
    if (saving) return;
    setNotice(null);
    const result = validateTripChange(values, session.inputs, new Date());
    if (!result.changes) {
      showErrors(result.errors);
      return;
    }
    setErrors([]);
    if (Object.keys(result.changes).length === 0) {
      setOpen(false);
      return;
    }
    setSaving(true);
    const outcome = await onSubmit(result.changes);
    setSaving(false);
    switch (outcome.kind) {
      case "stored":
        closeAfterWrite("edit-trip");
        break;
      case "stale":
        closeAfterWrite("load-latest");
        break;
      case "rejected": {
        const fieldErrors = outcome.errors.flatMap((item) => {
          const field = fieldForPointer(item.pointer, values.sameHours);
          return field ? [{ field, message: serverErrorKey(field) }] : [];
        });
        if (fieldErrors.length > 0) showErrors(fieldErrors);
        else setNotice("writeRejected");
        break;
      }
      case "failed":
        setNotice(outcome.unavailable ? "writeUnavailable" : "writeError");
        break;
      default:
        closeAfterWrite(null);
    }
  };

  const errorFor = (field: TripField) => {
    const error = errors.find((item) => item.field === field);
    return error ? copy[error.message] : undefined;
  };

  return (
    <Dialog.Root open={open} onOpenChange={changeOpen}>
      <Dialog.Trigger asChild>
        <Button data-focus-key="edit-trip" disabled={disabled}>
          {copy.editTrip}
        </Button>
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
        <Dialog.Content
          ref={content}
          aria-describedby={undefined}
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            content.current
              ?.querySelector<HTMLInputElement>("#start-date")
              ?.focus();
          }}
          onCloseAutoFocus={(event) => {
            const closed = handOff.current;
            if (!closed) return;
            handOff.current = null;
            event.preventDefault();
            const { focusKey } = closed;
            if (focusKey === null) return;
            // The target may stay disabled for a few frames while the write
            // settles, so keep trying briefly.
            let frames = 0;
            const focusTarget = () => {
              const target = document.querySelector<HTMLButtonElement>(
                `[data-focus-key="${focusKey}"]`,
              );
              if (target && !target.disabled) target.focus();
              else if (frames++ < 20) window.requestAnimationFrame(focusTarget);
            };
            window.requestAnimationFrame(focusTarget);
          }}
          onEscapeKeyDown={(event) => {
            const target = event.target as HTMLElement | null;
            // Escape first closes an open starting point list.
            if (saving || target?.getAttribute("aria-expanded") === "true") {
              event.preventDefault();
            }
          }}
          className="fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-2rem)] w-[min(44rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 flex-col overflow-y-auto rounded-[var(--radius-surface)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-[var(--overlay-shadow)]"
        >
          <div className="flex items-start justify-between gap-3">
            <Dialog.Title className="text-xl font-bold">
              {copy.editTripTitle}
            </Dialog.Title>
            <Dialog.Close asChild>
              <Button aria-label={copy.close} variant="ghost" disabled={saving}>
                ×
              </Button>
            </Dialog.Close>
          </div>
          <form
            noValidate
            className="mt-5 space-y-6"
            onSubmit={(event) => {
              event.preventDefault();
              void submit();
            }}
          >
            <FormSummary
              title={copy.fixErrors.replace("{count}", String(errors.length))}
              errors={errors.map((error) => ({
                id: error.field,
                message: copy[error.message],
              }))}
            />
            {notice && <FeedbackBanner tone="error" message={copy[notice]} />}
            <TripFields
              client={client}
              values={values}
              setValues={setValues}
              errorFor={errorFor}
              showBudget={session.inputs.scope === "individual"}
            />
            <div className="flex flex-wrap justify-end gap-2">
              <Button type="submit" variant="primary" disabled={saving}>
                {saving ? copy.savingDetails : copy.saveDetails}
              </Button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
