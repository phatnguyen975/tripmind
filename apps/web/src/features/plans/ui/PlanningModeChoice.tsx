import { useId } from "react";
import { useLocale } from "@/shared/i18n";
import type { PlanningMode } from "../api/planningSchemas";
import { plansMessages } from "../locales/messages";
import { Fieldset } from "./Fieldset";

interface Props {
  value: PlanningMode;
  onChange: (mode: PlanningMode) => void;
}

/** How the new session builds its itinerary. */
export function PlanningModeChoice({ value, onChange }: Props) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const id = useId();
  const options = [
    { mode: "manual", name: copy.modeManual, hint: copy.modeManualHint },
    { mode: "agent", name: copy.modeAgent, hint: copy.modeAgentHint },
  ] as const;

  return (
    <Fieldset legend={copy.modeLegend}>
      <div className="flex flex-wrap gap-3">
        {options.map(({ mode, name, hint }) => (
          <label
            key={mode}
            className="flex min-h-[44px] min-w-0 flex-[1_1_15rem] items-start gap-3 rounded-[var(--radius-control)] border border-[var(--line)] p-3"
          >
            <input
              type="radio"
              name="mode"
              value={mode}
              checked={value === mode}
              onChange={() => onChange(mode)}
              // The hint describes the choice; it is not part of its name.
              aria-labelledby={`${id}-${mode}`}
              aria-describedby={`${id}-${mode}-hint`}
              className="mt-0.5 h-5 w-5 shrink-0 accent-[var(--action)]"
            />
            <span className="min-w-0 break-words">
              <span id={`${id}-${mode}`} className="block font-semibold">
                {name}
              </span>
              <span
                id={`${id}-${mode}-hint`}
                className="block text-sm text-[var(--muted)]"
              >
                {hint}
              </span>
            </span>
          </label>
        ))}
      </div>
    </Fieldset>
  );
}
