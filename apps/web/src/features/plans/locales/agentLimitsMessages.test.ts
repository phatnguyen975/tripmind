import { describe, expect, it } from "vitest";
import { agentLimitsMessages } from "./agentLimitsMessages";

const requiredKeys = [
  "navLink",
  "documentTitle",
  "title",
  "intro",
  "loading",
  "loadError",
  "tryAgain",
  "scopeTitle.individual",
  "scopeTitle.group",
  "scope.individual",
  "scope.group",
  "current",
  "perDay",
  "status.default",
  "status.changed",
  "status.paused",
  "revision",
  "lastChanged",
  "neverChanged",
  "inputLabel",
  "inputHint",
  "save.individual",
  "save.group",
  "saving",
  "errorRequired",
  "errorInvalid",
  "saved",
  "unchanged",
  "alreadySet",
  "stale",
  "saveError",
  "pauseTitle.individual",
  "pauseTitle.group",
  "pauseBody.individual",
  "pauseBody.group",
  "pauseConfirm.individual",
  "pauseConfirm.group",
  "cancel",
  "close",
  "historyTitle",
  "filterLabel",
  "filterAll",
  "colTime",
  "colScope",
  "colChange",
  "colAdmin",
  "historyRegion",
  "historyEmpty",
  "historyEmptyFiltered",
  "showAllScopes",
  "showMore",
  "deniedTitle",
  "deniedBody",
  "deniedAction",
  "signInTitle",
  "signInBody",
  "signInAction",
].sort();

const placeholders = (text: string) =>
  (text.match(/\{\w+\}/g) ?? []).sort().join();

describe("agent limit messages", () => {
  it.each(["vi", "en"] as const)("defines every key in %s", (locale) => {
    const messages: Record<string, string> = agentLimitsMessages[locale];
    expect(Object.keys(messages).sort()).toEqual(requiredKeys);
    for (const key of requiredKeys) {
      expect(messages[key], `${locale}.${key}`).not.toBe("");
    }
  });

  it("keeps the same placeholders in both languages", () => {
    const vi: Record<string, string> = agentLimitsMessages.vi;
    const en: Record<string, string> = agentLimitsMessages.en;
    const expected: Record<string, string> = {
      revision: "{n}",
      lastChanged: "{time}",
      neverChanged: "{n}",
      saved: "{from},{to}",
      unchanged: "{n},{scope}",
      alreadySet: "{n},{scope}",
      stale: "{n},{rev},{scope}",
    };
    for (const key of requiredKeys) {
      expect(placeholders(vi[key] ?? "missing {x}"), `vi.${key}`).toBe(
        expected[key] ?? "",
      );
      expect(placeholders(en[key] ?? "missing {x}"), `en.${key}`).toBe(
        expected[key] ?? "",
      );
    }
  });
});
