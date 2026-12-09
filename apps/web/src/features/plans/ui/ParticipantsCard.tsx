import { useEffect, useId, useRef, useState } from "react";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import type {
  ParticipantChoices,
  PlanningSession,
} from "../api/planningSchemas";
import { plansMessages } from "../locales/messages";
import type { WriteOutcome } from "../model/useDraftWrites";

const checkboxClass = "h-5 w-5 accent-[var(--action)]";

/** A message from the catalog, or the server's messages for a rejection. */
type CardError =
  | "participantsRequired"
  | "writeRejected"
  | "writeError"
  | "writeUnavailable"
  | { text: string };

interface Props {
  session: PlanningSession;
  choices: ParticipantChoices;
  /** The planner's editing controls are disabled. */
  disabled: boolean;
  onSubmit: (participantIds: string[]) => Promise<WriteOutcome>;
}

/** The members shown, in the order their IDs are sent. */
function memberRows(choices: ParticipantChoices, stored: Set<string>) {
  return [
    ...choices.eligibleMembers.map((member) => ({
      id: member.memberId,
      name: member.displayName,
      note: member.isOrganizer ? ("organizer" as const) : null,
      enabled: true,
    })),
    // A selected member who became ineligible can still be deselected.
    ...choices.unavailableMembers.map((member) => ({
      id: member.memberId,
      name: member.displayName,
      note: stored.has(member.memberId)
        ? ("removeToSave" as const)
        : ("unavailable" as const),
      enabled: stored.has(member.memberId),
    })),
  ];
}

/**
 * Participants of a group trip. Every participant attends every stop, and
 * removing someone discards their option selections.
 */
export function ParticipantsCard({
  session,
  choices,
  disabled,
  onSubmit,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const id = useId();
  const container = useRef<HTMLDivElement>(null);
  const handledFocus = useRef(0);
  const storedIds = session.inputs.participants.map(
    (participant) => participant.participantId,
  );
  const [selected, setSelected] = useState(() => new Set(storedIds));
  const [error, setError] = useState<CardError | null>(null);
  const [focusRequest, setFocusRequest] = useState(0);
  // The boxes follow each stored change of the inputs; a rejected change
  // keeps the entered selection.
  const [shownRevision, setShownRevision] = useState(session.inputRevision);
  if (shownRevision !== session.inputRevision) {
    setShownRevision(session.inputRevision);
    setSelected(new Set(storedIds));
    setError(null);
  }

  // The button is disabled while the write runs, so focus returns to it
  // once the controls are enabled again. A stored change is focused by the
  // planner.
  useEffect(() => {
    if (disabled || handledFocus.current === focusRequest) return;
    handledFocus.current = focusRequest;
    container.current
      ?.querySelector<HTMLElement>('[data-focus-key="participants"]')
      ?.focus();
  }, [focusRequest, disabled]);

  const rows = memberRows(choices, new Set(storedIds));

  const toggle = (memberId: string, checked: boolean) => {
    setSelected((current) => {
      const next = new Set(current);
      if (checked) next.add(memberId);
      else next.delete(memberId);
      return next;
    });
  };

  const submit = async () => {
    const ids = rows.filter((row) => selected.has(row.id)).map((row) => row.id);
    if (ids.length === 0) {
      setError("participantsRequired");
      return;
    }
    const unchanged =
      ids.length === storedIds.length &&
      ids.every((memberId) => storedIds.includes(memberId));
    if (unchanged) {
      setError(null);
      return;
    }
    setError(null);
    const outcome = await onSubmit(ids);
    if (outcome.kind === "rejected") {
      const messages = outcome.errors.map((item) => item.message);
      setError(
        messages.length > 0 ? { text: messages.join(" ") } : "writeRejected",
      );
      setFocusRequest((current) => current + 1);
    } else if (outcome.kind === "failed") {
      setError(outcome.unavailable ? "writeUnavailable" : "writeError");
      setFocusRequest((current) => current + 1);
    }
  };

  return (
    <div ref={container} className="border-t border-[var(--line)] pt-3">
      <fieldset
        className="min-w-0 space-y-2"
        aria-describedby={`${id}-hint${error ? ` ${id}-error` : ""}`}
      >
        <legend className="font-semibold">{copy.participants}</legend>
        <p id={`${id}-hint`} className="text-sm text-[var(--muted)]">
          {copy.participantsHint}
        </p>
        <div className="flex flex-col gap-1">
          {rows.map((row) => (
            <label
              key={row.id}
              className="inline-flex min-h-[44px] items-center gap-2"
            >
              <input
                type="checkbox"
                name="participant"
                value={row.id}
                checked={selected.has(row.id)}
                disabled={disabled || !row.enabled}
                onChange={(event) => toggle(row.id, event.target.checked)}
                className={checkboxClass}
              />
              <span>
                {row.note === "unavailable"
                  ? copy.unavailableMember.replace("{name}", row.name)
                  : row.name}
                {row.note === "organizer" && (
                  <>
                    {" "}
                    <span className="text-sm text-[var(--muted)]">
                      · {copy.organizer}
                    </span>
                  </>
                )}
                {row.note === "removeToSave" && (
                  <>
                    {" "}
                    <span className="text-sm font-medium text-[var(--error)]">
                      · {copy.removeToSave}
                    </span>
                  </>
                )}
              </span>
            </label>
          ))}
        </div>
        {error && (
          <p
            id={`${id}-error`}
            role="alert"
            className="text-sm font-medium text-[var(--error)]"
          >
            {typeof error === "string" ? copy[error] : error.text}
          </p>
        )}
        <Button
          data-focus-key="participants"
          // A long label wraps inside the card instead of widening the page,
          // as it does at 320 CSS px with enlarged text.
          className="max-w-full text-center [overflow-wrap:anywhere]"
          disabled={disabled}
          onClick={() => void submit()}
        >
          {copy.updateParticipants}
        </Button>
      </fieldset>
    </div>
  );
}
