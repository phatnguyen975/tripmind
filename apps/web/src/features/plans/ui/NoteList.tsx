import type { ReactNode } from "react";
import { useLocale } from "@/shared/i18n";
import { plansMessages } from "../locales/messages";
import { formatLocalDate } from "../model/formatLocalDate";
import type { ReviewNote } from "../model/evaluationReview";

const surfaces = {
  violation: "border-[var(--error)] bg-[var(--error-surface)]",
  warning: "border-[var(--pending)] bg-[var(--pending-surface)]",
} as const;

/**
 * A backend message on its own surface. The text is the returned `message`,
 * with the civil date when the condition falls on another calendar date.
 */
export function NoteItem({
  note,
  kind,
  action,
}: {
  note: ReviewNote;
  kind: keyof typeof surfaces;
  action?: ReactNode;
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  return (
    <li
      data-tone={kind}
      className={`space-y-1 rounded-[var(--radius-control)] border-s-4 p-3 text-sm ${surfaces[kind]}`}
    >
      <p className="font-medium text-[var(--text)]">{note.message}</p>
      {note.civilDate && (
        <p className="text-[var(--muted)]">
          {copy.reviewWarningDate.replace(
            "{date}",
            formatLocalDate(note.civilDate, locale),
          )}
        </p>
      )}
      {action}
    </li>
  );
}

/** The violations and warnings of one stop, under its controls. */
export function StopNoteList({
  violations,
  warnings,
}: {
  violations: ReviewNote[];
  warnings: ReviewNote[];
}) {
  if (violations.length + warnings.length === 0) return null;
  return (
    <ul className="space-y-2">
      {violations.map((note, index) => (
        <NoteItem key={`v${index}`} note={note} kind="violation" />
      ))}
      {warnings.map((note, index) => (
        <NoteItem key={`w${index}`} note={note} kind="warning" />
      ))}
    </ul>
  );
}
