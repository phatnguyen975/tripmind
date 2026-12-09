import type { Dispatch, SetStateAction } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { FormField, inputBaseClasses } from "@/shared/ui";
import { plansMessages } from "../locales/messages";
import { formatLocalDate } from "../model/formatLocalDate";
import {
  addDays,
  hcmToday,
  MAX_TRIP_DAYS,
  parseDayCount,
  type HoursRow,
  type TripField,
  type TripFormValues,
} from "../model/tripForm";
import { Fieldset } from "./Fieldset";
import { StartingPlaceField } from "./StartingPlaceField";

const checkboxClass = "h-5 w-5 accent-[var(--action)]";

interface Props {
  client: HttpClient;
  values: TripFormValues;
  setValues: Dispatch<SetStateAction<TripFormValues>>;
  errorFor: (field: TripField) => string | undefined;
  /** The individual budget, which a group trip never enters. */
  showBudget: boolean;
}

/**
 * The trip's dates, daily hours, starting point and budget, shared by the
 * New plan form and the trip details dialog.
 */
export function TripFields({
  client,
  values,
  setValues,
  errorFor,
  showBudget,
}: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const today = hcmToday(new Date());
  const count = parseDayCount(values.dayCount);
  const rows = values.sameHours ? 1 : (count ?? 1);
  const update = (patch: Partial<TripFormValues>) =>
    setValues((current) => ({ ...current, ...patch }));
  const updateRow = (index: number, patch: Partial<HoursRow>) =>
    setValues((current) => ({
      ...current,
      hours: current.hours.map((row, at) =>
        at === index ? { ...row, ...patch } : row,
      ),
    }));

  return (
    <>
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
            <div className="mt-2 flex flex-wrap items-center gap-2">
              <label className="inline-flex min-h-[44px] items-center gap-2">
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
                <span className="text-sm text-[var(--muted)]">
                  {copy.plusDay}
                </span>
              )}
            </div>
          </Fieldset>
        );
      })}

      <StartingPlaceField
        client={client}
        value={values.startingPlace}
        onChange={(startingPlace) => update({ startingPlace })}
        error={errorFor("starting-place")}
      />

      {showBudget && (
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
    </>
  );
}
