import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { Link, useNavigate } from "react-router";
import type { HttpClient } from "@/shared/api";
import { formatVnd, useLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  FormField,
  FormSummary,
  inputBaseClasses,
} from "@/shared/ui";
import { startPlanningSession, type PlanningGroup } from "../api/plansApi";
import { plansMessages } from "../locales/messages";
import { formatLocalDate } from "../model/formatLocalDate";
import {
  describePlanningProblem,
  type PlanningProblem,
} from "../model/planningProblem";
import {
  addDays,
  defaultTripForm,
  fieldForPointer,
  hcmToday,
  MAX_TRIP_DAYS,
  parseDayCount,
  serverErrorKey,
  validateTrip,
  type HoursRow,
  type TripError,
  type TripField,
  type TripFormValues,
} from "../model/tripForm";
import { StartingPlaceField } from "./StartingPlaceField";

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
}

const checkboxClass = "h-5 w-5 accent-[var(--action)]";

export function NewPlanForm({
  client,
  groups,
  preselectGroupId,
  onSessionProblem,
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

  const today = hcmToday(new Date());
  const count = parseDayCount(values.dayCount);
  const rows = values.sameHours ? 1 : (count ?? 1);
  const errorFor = (field: TripField) => {
    const error = errors.find((item) => item.field === field);
    return error ? copy[error.message] : undefined;
  };
  const update = (patch: Partial<TripFormValues>) =>
    setValues((current) => ({ ...current, ...patch }));
  const updateRow = (index: number, patch: Partial<HoursRow>) =>
    setValues((current) => ({
      ...current,
      hours: current.hours.map((row, at) =>
        at === index ? { ...row, ...patch } : row,
      ),
    }));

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
      const session = await startPlanningSession(
        client,
        result.request,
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

      <div className="grid grid-cols-1 items-start gap-4 sm:grid-cols-2">
        <FormField
          id="start-date"
          label={copy.startDate}
          hint={copy.startDateHint}
          error={errorFor("start-date")}
          required
        >
          {(control) => (
            <input
              {...control}
              type="date"
              min={today}
              max={addDays(today, 365)}
              value={values.startDate}
              onChange={(event) => update({ startDate: event.target.value })}
              className={`${inputBaseClasses} min-w-0`}
            />
          )}
        </FormField>
        <FormField
          id="day-count"
          label={copy.dayCount}
          hint={copy.dayCountHint}
          error={errorFor("day-count")}
          required
        >
          {(control) => (
            <input
              {...control}
              type="number"
              inputMode="numeric"
              min={1}
              max={MAX_TRIP_DAYS}
              value={values.dayCount}
              onChange={(event) => update({ dayCount: event.target.value })}
              className={`${inputBaseClasses} min-w-0`}
            />
          )}
        </FormField>
      </div>

      <label className="inline-flex min-h-[44px] items-center gap-2 font-semibold">
        <input
          type="checkbox"
          checked={values.sameHours}
          onChange={(event) => {
            const sameHours = event.target.checked;
            setValues((current) => ({
              ...current,
              sameHours,
              // Each date starts from the shared hours.
              hours: sameHours
                ? current.hours
                : current.hours.map(() => ({ ...current.hours[0]! })),
            }));
          }}
          className={checkboxClass}
        />
        {copy.sameHours}
      </label>

      {Array.from({ length: rows }, (_, index) => {
        const legend = values.sameHours
          ? copy.dailyHours
          : copy.dayLabel
              .replace("{n}", String(index + 1))
              .replace(
                " · {date}",
                /^\d{4}-\d{2}-\d{2}$/.test(values.startDate)
                  ? ` · ${formatLocalDate(addDays(values.startDate, index), locale)}`
                  : "",
              );
        const row = values.hours[index]!;
        return (
          <Fieldset key={index} legend={legend}>
            <div className="grid grid-cols-1 items-start gap-4 sm:grid-cols-2">
              <FormField
                id={`opens-${index}`}
                label={copy.opensAt}
                error={errorFor(`opens-${index}`)}
              >
                {(control) => (
                  <input
                    {...control}
                    type="time"
                    value={row.opensAt}
                    onChange={(event) =>
                      updateRow(index, { opensAt: event.target.value })
                    }
                    className={`${inputBaseClasses} min-w-0`}
                  />
                )}
              </FormField>
              <FormField
                id={`closes-${index}`}
                label={copy.closesAt}
                error={errorFor(`closes-${index}`)}
              >
                {(control) => (
                  <input
                    {...control}
                    type="time"
                    value={row.closesAt}
                    onChange={(event) =>
                      updateRow(index, { closesAt: event.target.value })
                    }
                    className={`${inputBaseClasses} min-w-0`}
                  />
                )}
              </FormField>
            </div>
            <label className="mt-2 inline-flex min-h-[44px] flex-wrap items-center gap-2">
              <input
                type="checkbox"
                checked={row.nextDay}
                onChange={(event) =>
                  updateRow(index, { nextDay: event.target.checked })
                }
                className={checkboxClass}
              />
              {copy.nextDay}
            </label>
            {row.nextDay && (
              <span className="ms-2 text-sm text-[var(--muted)]">
                {copy.plusDay}
              </span>
            )}
          </Fieldset>
        );
      })}

      <StartingPlaceField
        client={client}
        value={values.startingPlace}
        onChange={(startingPlace) => update({ startingPlace })}
        error={errorFor("starting-place")}
      />

      {values.scope === "individual" && (
        <FormField
          id="budget"
          label={copy.budget}
          hint={copy.budgetHint}
          error={errorFor("budget")}
          required
        >
          {(control) => (
            <input
              {...control}
              type="text"
              inputMode="numeric"
              autoComplete="off"
              value={values.budget}
              onChange={(event) => update({ budget: event.target.value })}
              className={`${inputBaseClasses} min-w-0`}
            />
          )}
        </FormField>
      )}

      <Button type="submit" variant="primary" disabled={submitting}>
        {submitting ? copy.starting : copy.startPlan}
      </Button>
    </form>
  );
}

function Fieldset({
  legend,
  children,
}: {
  legend: string;
  children: ReactNode;
}) {
  return (
    <fieldset className="min-w-0 space-y-2">
      <legend className="text-sm font-semibold">{legend}</legend>
      {children}
    </fieldset>
  );
}
