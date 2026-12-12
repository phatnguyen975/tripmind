import { useEffect, useId, useRef, useState } from "react";
import { Link, useNavigate } from "react-router";
import type { HttpClient } from "@/shared/api";
import { formatVnd, useLocale } from "@/shared/i18n";
import { Button, FeedbackBanner, FormSummary } from "@/shared/ui";
import type { PlanningMode } from "../api/planningSchemas";
import { startPlanningSession, type PlanningGroup } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import {
  describePlanningProblem,
  type PlanningProblem,
} from "../model/planningProblem";
import {
  defaultTripForm,
  fieldForPointer,
  serverErrorKey,
  validateTrip,
  type TripError,
  type TripField,
  type TripFormValues,
} from "../model/tripForm";
import { Fieldset } from "./Fieldset";
import { PlanningModeChoice } from "./PlanningModeChoice";
import { TripFields } from "./TripFields";

type Notice =
  | "sessionLimit"
  | "unavailable"
  | "groupBudgetRequired"
  | "groupNotFound"
  | "startError";

interface Props {
  client: HttpClient;
  groups: PlanningGroup[];
  /** A group from the address; it is preselected when it is one of `groups`. */
  preselectGroupId: string | null;
  onSessionProblem: (problem: PlanningProblem) => void;
  /** Whether the creator can choose Agent Mode. */
  agentMode: boolean;
}

const checkboxClass = "h-5 w-5 accent-[var(--action)]";

export function NewPlanForm({
  client,
  groups,
  preselectGroupId,
  onSessionProblem,
  agentMode,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const navigate = useNavigate();
  const groupHintId = useId();
  const groupErrorId = useId();
  const [values, setValues] = useState<TripFormValues>(() => {
    const preselected = groups.some(
      (group) => group.groupId === preselectGroupId,
    );
    return {
      ...defaultTripForm(),
      ...(preselected ? { scope: "group", groupId: preselectGroupId } : {}),
    };
  });
  const [mode, setMode] = useState<PlanningMode>("manual");
  const [errors, setErrors] = useState<TripError[]>([]);
  const [notice, setNotice] = useState<Notice | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [focusRequest, setFocusRequest] = useState(0);
  const form = useRef<HTMLFormElement>(null);

  useEffect(() => {
    if (focusRequest === 0 || errors.length === 0) return;
    form.current
      ?.querySelector<HTMLElement>(`#${CSS.escape(errors[0]!.field)}`)
      ?.focus();
  }, [focusRequest, errors]);

  const errorFor = (field: TripField) => {
    const error = errors.find((item) => item.field === field);
    return error ? copy[error.message] : undefined;
  };
  const update = (patch: Partial<TripFormValues>) =>
    setValues((current) => ({ ...current, ...patch }));

  const submit = async () => {
    if (submitting) return;
    setNotice(null);
    const result = validateTrip(values, new Date());
    setErrors(result.errors);
    if (!result.request) {
      setFocusRequest((current) => current + 1);
      return;
    }
    setSubmitting(true);
    try {
      // Creating an Agent session starts no run.
      const session = await startPlanningSession(
        client,
        mode === "agent" ? { ...result.request, mode } : result.request,
        locale,
      );
      navigate(`/plans/${encodeURIComponent(session.sessionId)}`);
    } catch (error) {
      const problem = describePlanningProblem(error);
      switch (problem.kind) {
        case "invalidInput": {
          const fieldErrors = problem.errors.flatMap((item) => {
            const field = fieldForPointer(item.pointer, values.sameHours);
            return field ? [{ field, message: serverErrorKey(field) }] : [];
          });
          if (fieldErrors.length === 0) {
            setNotice("startError");
            break;
          }
          setErrors(fieldErrors);
          setFocusRequest((current) => current + 1);
          break;
        }
        case "openSessionLimit":
          setNotice("sessionLimit");
          break;
        case "unavailable":
          setNotice("unavailable");
          break;
        case "groupBudgetRequired":
          setNotice("groupBudgetRequired");
          break;
        case "groupNotFound":
          setNotice("groupNotFound");
          break;
        case "accessDenied":
        case "unauthenticated":
          onSessionProblem(problem);
          break;
        default:
          setNotice("startError");
      }
    } finally {
      setSubmitting(false);
    }
  };

  const noticeText: Record<Notice, string> = {
    sessionLimit: copy.sessionLimit,
    unavailable: copy.unavailableNotice,
    groupBudgetRequired: copy.groupBudgetRequired,
    groupNotFound: copy.groupNotFound,
    startError: copy.startError,
  };

  return (
    <form
      ref={form}
      noValidate
      className="space-y-6"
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
      {notice && (
        <FeedbackBanner
          tone="error"
          message={noticeText[notice]}
          action={
            notice === "sessionLimit" ? (
              <Link
                to="/plans?tab=drafts"
                className="font-semibold text-[var(--route)] underline underline-offset-4"
              >
                {copy.viewDrafts}
              </Link>
            ) : undefined
          }
        />
      )}

      {agentMode && <PlanningModeChoice value={mode} onChange={setMode} />}

      <Fieldset legend={copy.scopeLegend}>
        <div className="flex flex-wrap gap-x-6 gap-y-2">
          {(["individual", "group"] as const).map((scope) => (
            <label
              key={scope}
              className="inline-flex min-h-[44px] items-center gap-2"
            >
              <input
                type="radio"
                name="scope"
                value={scope}
                checked={values.scope === scope}
                onChange={() => update({ scope })}
                className={checkboxClass}
              />
              {scope === "individual" ? copy.scopeIndividual : copy.scopeGroup}
            </label>
          ))}
        </div>
      </Fieldset>

      {values.scope === "group" &&
        (groups.length === 0 ? (
          // Holds the group error's focus target when there is no group.
          <div id="group" tabIndex={-1} className="space-y-2">
            <p>{copy.noGroups}</p>
            {errorFor("group") && (
              <p className="text-sm font-medium text-[var(--error)]">
                {errorFor("group")}
              </p>
            )}
            <Link
              to="/groups"
              className="inline-flex min-h-11 items-center font-semibold text-[var(--route)] underline underline-offset-4"
            >
              {copy.goGroups}
            </Link>
          </div>
        ) : (
          <fieldset
            role="radiogroup"
            aria-describedby={
              errorFor("group") ? `${groupHintId} ${groupErrorId}` : groupHintId
            }
            aria-invalid={errorFor("group") ? true : undefined}
            className="space-y-2"
          >
            <legend className="text-sm font-semibold">
              {copy.groupLegend}
            </legend>
            {groups.map((group, index) => {
              const budgetId = `group-budget-${group.groupId}`;
              const budget =
                group.budget.kind === "set"
                  ? copy.groupBudget.replace(
                      "{amount}",
                      formatVnd(group.budget.vnd, locale),
                    )
                  : group.budget.kind === "none"
                    ? copy.groupNoBudget
                    : null;
              return (
                <label
                  key={group.groupId}
                  className="flex min-h-[44px] items-start gap-3 rounded-[var(--radius-control)] border border-[var(--line)] p-3"
                >
                  <input
                    id={index === 0 ? "group" : undefined}
                    type="radio"
                    name="group"
                    value={group.groupId}
                    checked={values.groupId === group.groupId}
                    onChange={() => update({ groupId: group.groupId })}
                    aria-describedby={budget ? budgetId : undefined}
                    className={`${checkboxClass} mt-0.5`}
                  />
                  <span className="min-w-0 break-words">
                    <span className="block font-semibold">{group.name}</span>
                    {budget && (
                      <span
                        id={budgetId}
                        className="block text-sm text-[var(--muted)]"
                      >
                        {budget}
                      </span>
                    )}
                  </span>
                </label>
              );
            })}
            <p id={groupHintId} className="text-sm text-[var(--muted)]">
              {copy.groupHint}
            </p>
            {errorFor("group") && (
              <p
                id={groupErrorId}
                className="text-sm font-medium text-[var(--error)]"
              >
                {errorFor("group")}
              </p>
            )}
          </fieldset>
        ))}

      <TripFields
        client={client}
        values={values}
        setValues={setValues}
        errorFor={errorFor}
        showBudget={values.scope === "individual"}
      />

      <Button type="submit" variant="primary" disabled={submitting}>
        {submitting ? copy.starting : copy.startPlan}
      </Button>
    </form>
  );
}
