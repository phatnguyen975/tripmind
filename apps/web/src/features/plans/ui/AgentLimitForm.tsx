import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, inputBaseClasses } from "@/shared/ui";
import {
  agentLimitKeys,
  changeAgentUsageLimit,
  type AgentUsageLimit,
  type AgentUsageLimitPair,
} from "../api/agentUsageLimitsApi";
import { agentLimitsMessages } from "../locales/agentLimitsMessages";
import {
  describeAgentLimitProblem,
  readDailyLimitEntry,
} from "../model/agentUsageLimits";
import { PauseLimitDialog } from "./PauseLimitDialog";

/** What the last submission came to. */
type Result =
  | { kind: "refused"; message: "errorRequired" | "errorInvalid" }
  | { kind: "saved"; from: number; to: number }
  | { kind: "unchanged"; value: number }
  | { kind: "alreadySet"; value: number }
  | { kind: "stale"; value: number; revision: number }
  | { kind: "failed" };

export interface AgentLimitFormProps {
  client: HttpClient;
  accountId: string | undefined;
  limit: AgentUsageLimit;
  onAccessLost: (reason: "signedOut" | "forbidden") => void;
}

/** Saves a new daily limit for one scope and reports what came of it. */
export function AgentLimitForm({
  client,
  accountId,
  limit,
  onAccessLost,
}: AgentLimitFormProps) {
  const { locale } = useLocale();
  const copy = agentLimitsMessages[locale];
  const queryClient = useQueryClient();
  const inputId = useId();
  const hintId = useId();
  const errorId = useId();
  const field = useRef<HTMLInputElement>(null);
  const status = useRef<HTMLParagraphElement>(null);
  const alert = useRef<HTMLParagraphElement>(null);
  const save = useRef<HTMLButtonElement>(null);
  // Set at once, so that a second Enter cannot send before the next render.
  const sending = useRef(false);
  // `null` shows the stored value; typed text stays until it is saved.
  const [entry, setEntry] = useState<string | null>(null);
  const [result, setResult] = useState<Result | null>(null);
  const [confirmingPause, setConfirmingPause] = useState(false);

  useEffect(() => {
    if (!result) return;
    if (result.kind === "refused") field.current?.focus();
    else if (result.kind === "stale" || result.kind === "failed") {
      alert.current?.focus();
    } else status.current?.focus();
  }, [result]);

  /** Shows the stored setting on its card. */
  const show = async (next: AgentUsageLimit) => {
    const queryKey = agentLimitKeys.limits(accountId);
    // A read still on its way is older, and would put the old value back.
    await queryClient.cancelQueries({ queryKey });
    queryClient.setQueryData<AgentUsageLimitPair>(
      queryKey,
      (pair) => pair && { ...pair, [next.scope]: next },
    );
  };
  const refreshHistory = () =>
    void queryClient.invalidateQueries({
      queryKey: agentLimitKeys.changes(accountId),
    });

  const change = useMutation({
    mutationFn: ({ value, revision }: Submission) =>
      changeAgentUsageLimit(
        client,
        limit.scope,
        { dailyLimit: value, revision },
        new AbortController().signal,
      ),
    onSuccess: async (next, { from, revision }) => {
      await show(next);
      setEntry(null);
      // The same revision means that nothing was recorded.
      if (next.revision === revision) {
        setResult({ kind: "unchanged", value: next.dailyLimit });
        return;
      }
      refreshHistory();
      setResult({ kind: "saved", from, to: next.dailyLimit });
    },
    onError: async (error, { value }) => {
      const problem = describeAgentLimitProblem(error, value);
      if (problem.kind === "signedOut" || problem.kind === "forbidden") {
        onAccessLost(problem.kind);
      } else if (
        problem.kind === "invalidInput" &&
        problem.pointers.includes("/dailyLimit")
      ) {
        setResult({ kind: "refused", message: "errorInvalid" });
      } else if (problem.kind === "conflict") {
        const { dailyLimit, revision } = problem.currentLimit;
        await show(problem.currentLimit);
        refreshHistory();
        setResult({ kind: "stale", value: dailyLimit, revision });
      } else if (problem.kind === "alreadyAtValue") {
        await show(problem.currentLimit);
        setEntry(null);
        refreshHistory();
        setResult({
          kind: "alreadySet",
          value: problem.currentLimit.dailyLimit,
        });
      } else {
        setResult({ kind: "failed" });
      }
    },
    onSettled: () => {
      sending.current = false;
    },
  });

  const send = (value: number) => {
    sending.current = true;
    change.mutate({
      value,
      from: limit.dailyLimit,
      revision: limit.revision,
    });
  };

  const shown = entry ?? String(limit.dailyLimit);
  const submit = (event: FormEvent) => {
    event.preventDefault();
    if (sending.current) return;
    setEntry(shown);
    const read = readDailyLimitEntry(shown);
    if (read.kind !== "valid") {
      const message =
        read.kind === "required" ? "errorRequired" : "errorInvalid";
      setResult({ kind: "refused", message });
      return;
    }
    setResult(null);
    // Pausing a running scope is confirmed first. 0 again changes nothing.
    if (read.value === 0 && limit.dailyLimit !== 0) setConfirmingPause(true);
    else send(read.value);
  };

  const scope = copy[`scope.${limit.scope}`];
  const fieldError = result?.kind === "refused" ? copy[result.message] : null;
  const statusText =
    result?.kind === "saved"
      ? copy.saved
          .replace("{from}", String(result.from))
          .replace("{to}", String(result.to))
      : result?.kind === "unchanged"
        ? copy.unchanged
            .replace("{scope}", scope)
            .replace("{n}", String(result.value))
        : result?.kind === "alreadySet"
          ? copy.alreadySet
              .replace("{scope}", scope.toLocaleLowerCase(locale))
              .replace("{n}", String(result.value))
          : "";
  const alertText =
    result?.kind === "stale"
      ? copy.stale
          .replace("{scope}", scope.toLocaleLowerCase(locale))
          .replace("{n}", String(result.value))
          .replace("{rev}", String(result.revision))
      : result?.kind === "failed"
        ? copy.saveError
        : null;

  return (
    <div className="space-y-2 pt-2">
      <form
        noValidate
        onSubmit={submit}
        // The one column follows the card, however wide the field would be.
        className="grid grid-cols-[minmax(0,1fr)] gap-1.5"
      >
        <label htmlFor={inputId} className="text-sm font-bold">
          {copy.inputLabel}
        </label>
        <p id={hintId} className="text-sm text-[var(--muted)]">
          {copy.inputHint}
        </p>
        <div className="w-32 max-w-full">
          <input
            ref={field}
            id={inputId}
            type="text"
            inputMode="numeric"
            autoComplete="off"
            value={shown}
            onChange={(event) => setEntry(event.target.value)}
            aria-invalid={fieldError ? true : undefined}
            aria-describedby={fieldError ? `${hintId} ${errorId}` : hintId}
            className={inputBaseClasses}
          />
        </div>
        {fieldError ? (
          <p id={errorId} className="text-sm font-medium text-[var(--error)]">
            {fieldError}
          </p>
        ) : null}
        <div>
          {/* Not `disabled`, which would drop keyboard focus. */}
          <Button
            ref={save}
            type="submit"
            variant="primary"
            aria-disabled={change.isPending || undefined}
          >
            {change.isPending ? copy.saving : copy[`save.${limit.scope}`]}
          </Button>
        </div>
      </form>
      {/* Always present, so that its message is announced. */}
      <p
        ref={status}
        role="status"
        tabIndex={-1}
        className={`text-sm font-semibold ${result?.kind === "saved" ? "text-[var(--success)]" : "text-[var(--text)]"}`}
      >
        {statusText}
      </p>
      {alertText ? (
        <p
          ref={alert}
          role="alert"
          tabIndex={-1}
          className="rounded-[var(--radius-control)] border-s-4 border-[var(--error)] bg-[var(--error-surface)] p-3 text-sm font-medium text-[var(--error)]"
        >
          {alertText}
        </p>
      ) : null}
      <PauseLimitDialog
        scope={limit.scope}
        open={confirmingPause}
        onCancel={() => setConfirmingPause(false)}
        onConfirm={() => {
          setConfirmingPause(false);
          send(0);
        }}
        returnFocus={save}
      />
    </div>
  );
}

interface Submission {
  value: number;
  /** The value shown when the form was sent. */
  from: number;
  revision: number;
}
