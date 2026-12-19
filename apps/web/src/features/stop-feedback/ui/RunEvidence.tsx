import { useId, type ReactNode } from "react";
import { useLocale, type SupportedLocale } from "@/shared/i18n";
import { Panel, StatusChip, type StatusTone } from "@/shared/ui";
import type {
  AgentRunEvidence,
  AttemptOutcome,
} from "../api/adminStopReportSchemas";
import { stopFeedbackMessages } from "../locales/messages";
import {
  describeAttemptOutcome,
  describeCount,
  describeDuration,
  describeRunStatus,
} from "../model/runEvidenceLabels";
import { ToolCallsTable } from "./ToolCallsTable";

const statusTones: Record<string, StatusTone> = {
  queued: "pending",
  processing: "pending",
  awaiting_confirmation: "pending",
  completed: "success",
  limited: "error",
  failed: "error",
};

const outcomeTones: Record<AttemptOutcome, StatusTone> = {
  reserved: "pending",
  succeeded: "success",
  rejected: "error",
  interrupted: "pending",
  failed: "error",
};

/** A local trip date, which names a day and not an instant. */
function formatDay(date: string, locale: SupportedLocale): string {
  return new Intl.DateTimeFormat(locale === "vi" ? "vi-VN" : "en-US", {
    dateStyle: "medium",
    timeZone: "UTC",
  }).format(new Date(`${date}T00:00:00Z`));
}

/** The sanitized record of the agent run behind a reported schedule. */
export function RunEvidence({ evidence }: { evidence: AgentRunEvidence }) {
  const { locale } = useLocale();
  const copy = stopFeedbackMessages[locale].admin;
  const titleId = useId();

  return (
    <Panel role="region" aria-labelledby={titleId} className="space-y-5">
      <h2 id={titleId} className="text-xl font-bold break-words">
        {copy.evidenceTitle}
      </h2>
      <dl className="grid gap-3 sm:grid-cols-2">
        <Field label={copy.runId}>
          <code className="font-mono">{evidence.runId}</code>
        </Field>
        <Field label={copy.status}>
          <StatusChip
            tone={
              Object.hasOwn(statusTones, evidence.status)
                ? statusTones[evidence.status]
                : "neutral"
            }
            label={describeRunStatus(locale, evidence.status)}
          />
        </Field>
      </dl>
      <dl className="grid gap-3 sm:grid-cols-3">
        <Field label={copy.toolAttempts}>
          {describeCount(locale, evidence.toolAttemptCount)}
        </Field>
        <Field label={copy.repairRounds}>
          {describeCount(locale, evidence.repairRoundsUsed)}
        </Field>
        <Field label={copy.processingTime}>
          {describeDuration(locale, evidence.processingMs)}
        </Field>
      </dl>

      <Section title={copy.violationsTitle}>
        {(headingId) =>
          evidence.blockedViolations.length === 0 ? (
            <p>{copy.noViolations}</p>
          ) : (
            <ul aria-labelledby={headingId} className="space-y-3">
              {evidence.blockedViolations.map((violation, index) => (
                // Violations have no identity of their own and never move.
                <li key={index} className="space-y-2">
                  <StatusChip
                    tone="error"
                    label={
                      <code className="font-mono [overflow-wrap:anywhere]">
                        {violation.code}
                      </code>
                    }
                  />
                  <dl className="grid gap-2 text-sm sm:grid-cols-3">
                    <Field label={copy.violationDate}>
                      {violation.date
                        ? formatDay(violation.date, locale)
                        : copy.notRecorded}
                    </Field>
                    <Field label={copy.violationPlace}>
                      {violation.placeId ?? copy.notRecorded}
                    </Field>
                    <Field label={copy.violationStop}>
                      {violation.stopId ?? copy.notRecorded}
                    </Field>
                  </dl>
                </li>
              ))}
            </ul>
          )
        }
      </Section>

      <Section title={copy.repairsTitle}>
        {(headingId) =>
          evidence.repairs.length === 0 ? (
            <p>{copy.noRepairs}</p>
          ) : (
            <ul aria-labelledby={headingId} className="space-y-3">
              {evidence.repairs.map((repair) => (
                <li key={repair.eventNo} className="space-y-2">
                  <StatusChip
                    tone={outcomeTones[repair.outcome]}
                    label={`#${repair.round} · ${describeAttemptOutcome(locale, repair.outcome)}`}
                  />
                  <dl className="text-sm">
                    <Field label={copy.columns.duration}>
                      {describeDuration(locale, repair.durationMs)}
                    </Field>
                  </dl>
                </li>
              ))}
            </ul>
          )
        }
      </Section>

      <Section title={copy.toolCallsTitle}>
        {(headingId) =>
          evidence.toolCalls.length === 0 ? (
            <p>{copy.noToolCalls}</p>
          ) : (
            <ToolCallsTable calls={evidence.toolCalls} labelledBy={headingId} />
          )
        }
      </Section>
    </Panel>
  );
}

function Field({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="text-xs font-bold text-[var(--muted)]">{label}</dt>
      <dd className="[overflow-wrap:anywhere]">{children}</dd>
    </div>
  );
}

function Section({
  title,
  children,
}: {
  title: string;
  children: (headingId: string) => ReactNode;
}) {
  const headingId = useId();
  return (
    <div className="space-y-3">
      <h3 id={headingId} className="font-bold break-words">
        {title}
      </h3>
      {children(headingId)}
    </div>
  );
}
