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

// The review panel and the Save dialog of the planner (FEAT-004-T09).
const reviewKeys = [
  "reviewTitle",
  "reviewRecheck",
  "reviewPerPerson",
  "reviewIncomplete",
  "reviewOverCap",
  "reviewTotal",
  "reviewOfBudget",
  "reviewMeterLabel",
  "reviewOverBudget",
  "reviewProblemsHeading",
  "reviewNoProblems",
  "reviewWarningsHeading",
  "reviewWarningDate",
  "reviewRelease",
  "reviewGoToStop",
  "reviewUnavailable",
  "reviewRecheckError",
  "reviewProblemsAnnounced",
  "reviewSave",
  "reviewHintProblems",
  "reviewHintUnavailable",
  "reviewHintWriting",
  "reviewHintStale",
  "saveDialogTitle",
  "saveDialogBody",
  "saveDialogGroup",
  "saveDialogConfirm",
  "saveDialogSaving",
  "saveDialogUnavailable",
  "saveDialogError",
  "saveDialogKeyReused",
  "saveDialogCancel",
  "saveChangedTitle",
  "saveChangedBody",
  "saveChangedConfirm",
  "saveInvalidAnnounced",
  "saveNotice",
  "saveNoticeGroup",
  "summaryBarLabel",
  "summaryProblems",
  "summaryNoProblems",
  "summaryUnavailable",
  "summaryView",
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

describe("review and Save messages", () => {
  it.each(["vi", "en"] as const)(
    "defines every key in %s with text",
    (locale) => {
      const messages = plansMessages[locale] as Record<string, unknown>;
      for (const key of reviewKeys) {
        expect(typeof messages[key], `${locale}.${key}`).toBe("string");
        expect(messages[key], `${locale}.${key}`).not.toBe("");
      }
    },
  );

  it("keeps the same placeholders in both languages", () => {
    const placeholders = (text: unknown) =>
      String(text)
        .match(/\{\w+\}/g)
        ?.sort()
        .join() ?? "";
    const vi = plansMessages.vi as Record<string, unknown>;
    const en = plansMessages.en as Record<string, unknown>;
    for (const key of reviewKeys) {
      expect(placeholders(vi[key]), key).toBe(placeholders(en[key]));
    }
  });
});

// The proposal of the Agent run route (FEAT-006-T09.2).
const proposalKeys = [
  "proposalTitle",
  "proposalLoading",
  "proposalReadFailed",
  "proposalTraveler",
  "proposalIndoor",
  "proposalOutdoor",
  "proposalScore",
  "proposalNoScore",
  "proposalDetails",
  "proposalDetailsFor",
  "proposalDetailsBody",
  "proposalSummary",
  "proposalOutlineTitle",
  "proposalOutlineHint",
  "proposal.period.morning",
  "proposal.period.afternoon",
  "proposal.period.evening",
  "proposal.period.night",
  "proposalShortTitle",
  "proposalEmptyTitle",
  "proposalUnconfirmableTitle",
  "proposalShortBody",
  "proposalUnconfirmableBody",
  "proposalOpenPlanner",
] as const;

describe("proposal messages", () => {
  it.each(["vi", "en"] as const)(
    "defines every key in %s with text and matching placeholders",
    (locale) => {
      const messages = plansMessages[locale] as Record<string, unknown>;
      const other = plansMessages.vi as Record<string, unknown>;
      for (const key of proposalKeys) {
        expect(typeof messages[key], `${locale}.${key}`).toBe("string");
        expect(messages[key], `${locale}.${key}`).not.toBe("");
        expect(String(messages[key]).match(/\{\w+\}/g), key).toEqual(
          String(other[key]).match(/\{\w+\}/g),
        );
      }
    },
  );
});

// Pin, remove and restore on the proposal (FEAT-006-T09.3).
const selectionKeys = [
  "selectionPin",
  "selectionPinFor",
  "selectionRemove",
  "selectionRemoveFor",
  "selectionRestore",
  "selectionRestoreFor",
  "selectionPinned",
  "selectionRemoved",
  "selectionKeepOne",
  "selectionTitle",
  "selectionPinnedList",
  "selectionRemovedList",
  "selectionExcluded",
  "selectionStale",
  "selectionNotEditable",
  "selectionInputsChanged",
  "selectionRunLimit",
  "selectionSessionClosed",
  "selectionFailed",
] as const;

describe("selection messages", () => {
  it.each(["vi", "en"] as const)(
    "defines every key in %s with text and matching placeholders",
    (locale) => {
      const messages = plansMessages[locale] as Record<string, unknown>;
      const other = plansMessages.vi as Record<string, unknown>;
      for (const key of selectionKeys) {
        expect(typeof messages[key], `${locale}.${key}`).toBe("string");
        expect(messages[key], `${locale}.${key}`).not.toBe("");
        expect(String(messages[key]).match(/\{\w+\}/g), key).toEqual(
          String(other[key]).match(/\{\w+\}/g),
        );
      }
    },
  );
});

// Confirmation of the saved selection (FEAT-006-T09.4).
const confirmKeys = [
  "confirmAction",
  "confirmSending",
  "confirmJump",
  "confirmDone",
  "confirmStale",
  "confirmNotConfirmable",
  "confirmInputsChanged",
  "confirmStartNew",
  "confirmSessionClosed",
  "confirmBusy",
  "confirmFailed",
  "selectionConfirmed",
  "selectionUnconfirmed",
] as const;

describe("confirmation messages", () => {
  it.each(["vi", "en"] as const)(
    "defines every key in %s with text and matching placeholders",
    (locale) => {
      const messages = plansMessages[locale] as Record<string, unknown>;
      const other = plansMessages.vi as Record<string, unknown>;
      for (const key of confirmKeys) {
        expect(typeof messages[key], `${locale}.${key}`).toBe("string");
        expect(messages[key], `${locale}.${key}`).not.toBe("");
        expect(String(messages[key]).match(/\{\w+\}/g), key).toEqual(
          String(other[key]).match(/\{\w+\}/g),
        );
      }
    },
  );
});

// Trip details and planning steps above the proposal.
const journeyKeys = [
  "tripBriefTravelers",
  "journeyTitle",
  "journey.proposal",
  "journey.build",
  "journey.review",
] as const;

describe("trip journey messages", () => {
  it.each(["vi", "en"] as const)(
    "defines every key in %s with text and matching placeholders",
    (locale) => {
      const messages = plansMessages[locale] as Record<string, unknown>;
      const other = plansMessages.vi as Record<string, unknown>;
      for (const key of journeyKeys) {
        expect(typeof messages[key], `${locale}.${key}`).toBe("string");
        expect(messages[key], `${locale}.${key}`).not.toBe("");
        expect(String(messages[key]).match(/\{\w+\}/g), key).toEqual(
          String(other[key]).match(/\{\w+\}/g),
        );
      }
    },
  );
});

// Saved progress, recovery and superseded runs (FEAT-006-T10.4).
const progressKeys = [
  "agentProgressLabel",
  "agentPaused",
  "agentCheckAgain",
  "agentSuperseded",
  "agentSupersededLink",
] as const;

describe("run progress messages", () => {
  it.each(["vi", "en"] as const)(
    "defines every key in %s with text and matching placeholders",
    (locale) => {
      const messages = plansMessages[locale] as Record<string, unknown>;
      const other = plansMessages.vi as Record<string, unknown>;
      for (const key of progressKeys) {
        expect(typeof messages[key], `${locale}.${key}`).toBe("string");
        expect(messages[key], `${locale}.${key}`).not.toBe("");
        expect(String(messages[key]).match(/\{\w+\}/g), key).toEqual(
          String(other[key]).match(/\{\w+\}/g),
        );
      }
    },
  );
});

// The result of a run and its limit notices (FEAT-006-T10.5).
const resultKeys = [
  "resultTitle",
  "resultLoading",
  "resultReadFailed",
  "resultValid",
  "resultInvalid",
  "resultUnchecked",
  "resultPreviewNote",
  "resultEarlier",
  "resultViolations",
  "resultWarnings",
  "resultSpendingTitle",
  "resultSpendingNote",
  "resultTotal",
  "resultNoStops",
  "resultStopPlace",
  "resultReviewSave",
  "resultEdit",
  "proposalReopen",
  "agent.limit.toolLimit",
  "agent.limit.processingLimit",
  "agent.limit.repairLimit",
  "agent.limit.providerLimit",
  "agent.limit.other",
] as const;

describe("result messages", () => {
  it.each(["vi", "en"] as const)(
    "defines every key in %s with text and matching placeholders",
    (locale) => {
      const messages = plansMessages[locale] as Record<string, unknown>;
      const other = plansMessages.vi as Record<string, unknown>;
      for (const key of resultKeys) {
        expect(typeof messages[key], `${locale}.${key}`).toBe("string");
        expect(messages[key], `${locale}.${key}`).not.toBe("");
        expect(String(messages[key]).match(/\{\w+\}/g), key).toEqual(
          String(other[key]).match(/\{\w+\}/g),
        );
      }
    },
  );
});

// The adoption of a checked result (FEAT-006-T10.6).
const adoptionKeys = [
  "adoptAction",
  "adoptTitle",
  "adoptBody",
  "adoptCancel",
  "adoptConfirm",
  "adoptSending",
  "adoptApplied",
  "adoptDraftChanged",
  "adoptReviewDraft",
  "adoptResultChanged",
  "adoptNotEditable",
  "adoptSessionClosed",
  "adoptFailed",
  "adoptUnconfirmed",
] as const;

describe("adoption messages", () => {
  it.each(["vi", "en"] as const)(
    "defines every key in %s with text and matching placeholders",
    (locale) => {
      const messages = plansMessages[locale] as Record<string, unknown>;
      const other = plansMessages.vi as Record<string, unknown>;
      for (const key of adoptionKeys) {
        expect(typeof messages[key], `${locale}.${key}`).toBe("string");
        expect(messages[key], `${locale}.${key}`).not.toBe("");
        expect(String(messages[key]).match(/\{\w+\}/g), key).toEqual(
          String(other[key]).match(/\{\w+\}/g),
        );
      }
    },
  );
});
