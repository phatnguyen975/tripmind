import { describe, expect, it } from "vitest";
import { agentAllowanceMessages } from "./agentAllowanceMessages";

const requiredKeys = [
  "title",
  "chip.available",
  "chip.exhausted",
  "chip.disabled",
  "remaining.individual",
  "remaining.group",
  "resetAt",
  "reason.exhausted.individual",
  "reason.exhausted.group",
  "reason.disabled.individual",
  "reason.disabled.group",
  "manualHint",
  "manualLink",
  "refresh",
  "refreshed",
  "readFailed",
  "rejected.exhausted.individual",
  "rejected.exhausted.group",
  "rejected.disabled.individual",
  "rejected.disabled.group",
].sort();

const refusals = [
  "rejected.exhausted.individual",
  "rejected.exhausted.group",
  "rejected.disabled.individual",
  "rejected.disabled.group",
] as const;

const placeholders = (text: string) =>
  (text.match(/\{\w+\}/g) ?? []).sort().join();

describe("agent allowance messages", () => {
  it.each(["vi", "en"] as const)("defines every key in %s", (locale) => {
    const messages: Record<string, string> = agentAllowanceMessages[locale];
    expect(Object.keys(messages).sort()).toEqual(requiredKeys);
    for (const key of requiredKeys) {
      expect(messages[key], `${locale}.${key}`).not.toBe("");
    }
  });

  it("keeps the same placeholders in both languages", () => {
    const vi: Record<string, string> = agentAllowanceMessages.vi;
    const en: Record<string, string> = agentAllowanceMessages.en;
    const expected: Record<string, string> = {
      "remaining.individual": "{l},{r}",
      "remaining.group": "{g},{l},{r}",
      resetAt: "{time}",
      "reason.exhausted.individual": "{time}",
      "reason.exhausted.group": "{time}",
      "rejected.exhausted.individual": "{time}",
      "rejected.exhausted.group": "{time}",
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

  it("says in both refusal alerts that the draft is unchanged", () => {
    for (const key of refusals) {
      expect(agentAllowanceMessages.en[key]).toContain(
        "Your draft is unchanged.",
      );
      expect(agentAllowanceMessages.vi[key]).toContain(
        "Bản nháp của bạn không thay đổi.",
      );
    }
  });

  it("follows the approved English copy", () => {
    expect(agentAllowanceMessages.en).toMatchObject({
      title: "Agent Mode runs today",
      "chip.available": "Runs left",
      "chip.exhausted": "Used up today",
      "chip.disabled": "Paused",
      manualHint: "You can still edit the draft in the editor below or",
      manualLink: "create a manual plan",
      refresh: "Refresh runs left",
      refreshed: "Runs left updated.",
      "rejected.exhausted.individual":
        "Couldn't start: individual runs are used up today. Your draft is unchanged. A new run can start after {time}.",
      "rejected.exhausted.group":
        "Couldn't start: the group's shared runs are used up today. Your draft is unchanged. A new run can start after {time}.",
      "rejected.disabled.individual":
        "Couldn't start: new individual runs are paused. Your draft is unchanged.",
      "rejected.disabled.group":
        "Couldn't start: the group's new shared runs are paused. Your draft is unchanged.",
      readFailed: "Couldn't read the runs left.",
    });
  });

  it("follows the approved Vietnamese copy", () => {
    expect(agentAllowanceMessages.vi).toMatchObject({
      title: "Lượt Agent Mode hôm nay",
      "chip.available": "Còn lượt",
      "chip.exhausted": "Hết lượt hôm nay",
      "chip.disabled": "Đang tạm khoá",
      manualLink: "tạo kế hoạch thủ công",
      refresh: "Làm mới số lượt",
      refreshed: "Đã cập nhật số lượt.",
      "rejected.exhausted.individual":
        "Không thể bắt đầu: bạn đã dùng hết lượt cá nhân hôm nay. Bản nháp của bạn không thay đổi. Có thể bắt đầu lượt mới sau {time}.",
      "rejected.exhausted.group":
        "Không thể bắt đầu: nhóm đã dùng hết lượt dùng chung hôm nay. Bản nháp của bạn không thay đổi. Có thể bắt đầu lượt mới sau {time}.",
      "rejected.disabled.individual":
        "Không thể bắt đầu: lượt Agent Mode cá nhân mới đang bị tạm khoá. Bản nháp của bạn không thay đổi.",
      "rejected.disabled.group":
        "Không thể bắt đầu: lượt Agent Mode nhóm mới đang bị tạm khoá. Bản nháp của bạn không thay đổi.",
      readFailed: "Không đọc được số lượt còn lại.",
    });
  });
});
