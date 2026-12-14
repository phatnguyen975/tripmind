import { describe, expect, it } from "vitest";
import type { AgentAllowance } from "../api/agentAllowanceApi";
import { describeAgentAllowance } from "./agentAllowance";

const nbsp = (text: string) => text.replaceAll(" ", " ");
const enReset = nbsp("00:00 on 21 Dec 2026");
const viReset = nbsp("00:00 ngày 21/12/2026");

const individualAvailable: AgentAllowance = {
  scope: "individual",
  status: "available",
  dailyLimit: 5,
  used: 3,
  remaining: 2,
  accountingDate: "2026-12-20",
  resetAt: "2026-12-21T00:00:00+07:00",
};
const groupAvailable: AgentAllowance = {
  ...individualAvailable,
  scope: "group",
  dailyLimit: 10,
  used: 9,
  remaining: 1,
};
const exhausted = (scope: AgentAllowance["scope"]): AgentAllowance => ({
  ...individualAvailable,
  scope,
  status: "exhausted",
  used: 5,
  remaining: 0,
});
const disabled = (scope: AgentAllowance["scope"]): AgentAllowance => ({
  ...individualAvailable,
  scope,
  status: "disabled",
  dailyLimit: 0,
  used: 0,
  remaining: 0,
});

const en = { locale: "en", groupName: null } as const;
const enGroup = { locale: "en", groupName: "Can Gio day out" } as const;

describe("describeAgentAllowance", () => {
  it("shows runs left with success styling and the reset time", () => {
    expect(describeAgentAllowance(individualAvailable, en)).toEqual({
      tone: "success",
      chip: "Runs left",
      sentence: `2 of 5 individual runs left today. Resets at ${enReset}.`,
      reason: null,
    });
  });

  it("names the group and says its runs are shared", () => {
    expect(describeAgentAllowance(groupAvailable, enGroup)).toEqual({
      tone: "success",
      chip: "Runs left",
      sentence: `1 of 10 shared runs left today for Can Gio day out. Resets at ${enReset}.`,
      reason: null,
    });
  });

  it.each([
    [
      "individual",
      en,
      `You have used all your individual Agent Mode runs today. You can start a new run after ${enReset}.`,
    ],
    [
      "group",
      enGroup,
      `Your group has used all its shared Agent Mode runs today. A new run can start after ${enReset}.`,
    ],
  ] as const)(
    "gives a used-up %s allowance pending styling and a reason with the reset time",
    (scope, options, reason) => {
      const view = describeAgentAllowance(exhausted(scope), options);
      expect(view.tone).toBe("pending");
      expect(view.chip).toBe("Used up today");
      expect(view.sentence).toContain(`Resets at ${enReset}.`);
      expect(view.reason).toBe(reason);
    },
  );

  it.each([
    [
      "individual",
      en,
      "0 of 0 individual runs left today.",
      "An administrator has paused new individual Agent Mode runs. The daily reset does not restore them.",
    ],
    [
      "group",
      enGroup,
      "0 of 0 shared runs left today for Can Gio day out.",
      "An administrator has paused new group Agent Mode runs. The daily reset does not restore them.",
    ],
  ] as const)(
    "gives a paused %s allowance error styling, no reset time and a reason that the reset does not restore runs",
    (scope, options, sentence, reason) => {
      expect(describeAgentAllowance(disabled(scope), options)).toEqual({
        tone: "error",
        chip: "Paused",
        sentence,
        reason,
      });
    },
  );

  it("writes Vietnamese with the Vietnamese reset time", () => {
    expect(
      describeAgentAllowance(exhausted("group"), {
        locale: "vi",
        groupName: "Dã ngoại Cần Giờ",
      }),
    ).toEqual({
      tone: "pending",
      chip: "Hết lượt hôm nay",
      sentence: `Còn 0 trong 5 lượt dùng chung của nhóm Dã ngoại Cần Giờ hôm nay. Đặt lại lúc ${viReset}.`,
      reason: `Nhóm đã dùng hết lượt Agent Mode dùng chung hôm nay. Có thể bắt đầu lượt mới sau ${viReset}.`,
    });
  });
});
