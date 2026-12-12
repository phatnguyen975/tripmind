import { useLocale } from "@/shared/i18n";
import { plansMessages } from "../locales/messages";
import type { JourneyStep } from "../model/journeyStep";

const steps: JourneyStep[] = ["proposal", "build", "review"];

/** The three planning steps, filled through the current one. */
export function JourneySteps({ current }: { current: JourneyStep }) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const reached = steps.indexOf(current);
  return (
    <ol aria-label={copy.journeyTitle} className="grid grid-cols-3">
      {steps.map((step, index) => (
        <li
          key={step}
          aria-current={step === current ? "step" : undefined}
          className={`min-w-0 border-t-[3px] px-1 py-2 text-sm break-words ${
            index <= reached ? "border-[var(--route)]" : "border-[var(--line)]"
          } ${
            step === current
              ? "font-bold text-[var(--route)]"
              : "text-[var(--muted)]"
          }`}
        >
          {index + 1}. {copy[`journey.${step}`]}
        </li>
      ))}
    </ol>
  );
}
