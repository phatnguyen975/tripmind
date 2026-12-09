import { describe, expect, it } from "vitest";
import { publishingMessages } from "../locales/messages";
import { countText, formatCount } from "./counts";

const en = publishingMessages.en;
const vi = publishingMessages.vi;

describe("count texts", () => {
  it("uses the singular and plural forms in English", () => {
    expect(countText(en.likeLabel, 1, "en", { name: "Lan" })).toBe(
      "Like Lan's moment, 1 like",
    );
    expect(countText(en.likeLabel, 0, "en", { name: "Lan" })).toBe(
      "Like Lan's moment, 0 likes",
    );
    expect(countText(en.commentLabel, 2, "en", { name: "Lan" })).toBe(
      "Comment on Lan's moment, 2 comments",
    );
  });

  it("writes Vietnamese counts with one form", () => {
    expect(countText(vi.likeLabel, 1, "vi", { name: "Lan" })).toBe(
      "Thích khoảnh khắc của Lan, 1 lượt thích",
    );
    expect(countText(vi.toComments, 3, "vi")).toBe(
      "Đến phần bình luận, 3 bình luận",
    );
  });

  it("formats large counts for the locale", () => {
    expect(formatCount(1234, "en")).toBe("1,234");
    expect(formatCount(1234, "vi")).toBe("1.234");
    expect(countText(en.likeLabel, 1234, "en", { name: "Lan" })).toBe(
      "Like Lan's moment, 1,234 likes",
    );
  });

  it("keeps a display name that looks like a placeholder as written", () => {
    expect(countText(en.likeLabel, 2, "en", { name: "{count}" })).toBe(
      "Like {count}'s moment, 2 likes",
    );
  });
});
