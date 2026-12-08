import { describe, expect, it } from "vitest";
import { plansMessages } from "./messages";

// The Saved tab and the schedule page speak through these keys; the `saved`
// and `schedule` prefixes keep them apart from the planner's messages.
const requiredKeys = [
  "savedEmptyTitle",
  "savedEmptyBody",
  "savedEmptyGroup",
  "savedAtBy",
  "savedFilterLabel",
  "savedFilterAll",
  "savedWithinLimits",
  "savedOverBudget",
  "savedViewSchedule",
  "savedInvalidFilter",
  "savedLoadError",
  "savedLoadedMore",
  "scheduleTitle",
  "scheduleReadOnly",
  "scheduleBudgetAtSave",
  "scheduleCurrentGroupBudget",
  "scheduleOverBudgetGroup",
  "scheduleOverBudgetCap",
  "scheduleWarnings",
  "scheduleSpending",
  "schedulePerson",
  "scheduleEstimate",
  "scheduleItinerary",
  "scheduleOrigin",
  "scheduleSelectionsOf",
  "scheduleNotFoundTitle",
  "scheduleNotFoundBody",
  "scheduleBackToSaved",
  "scheduleDocumentTitle",
  "scheduleIndoor",
  "scheduleOutdoor",
  "scheduleTotal",
  "scheduleRelease",
  "scheduleOverCapFlag",
] as const;

describe("saved schedule messages", () => {
  it.each(["vi", "en"] as const)(
    "defines every key in %s with text",
    (locale) => {
      const messages = plansMessages[locale] as Record<string, unknown>;
      for (const key of requiredKeys) {
        expect(typeof messages[key], `${locale}.${key}`).toBe("string");
        expect(messages[key], `${locale}.${key}`).not.toBe("");
      }
    },
  );
});
