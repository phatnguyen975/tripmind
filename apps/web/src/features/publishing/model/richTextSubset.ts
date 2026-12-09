/**
 * The supported moment rich-text subset, as the publishing contract's
 * `rich-text/document.yaml` defines it. The renderer shows only this subset
 * and the editor configuration produces only it. This module stays free of
 * Tiptap so the feed can render content without loading the editor.
 */

export const supportedNodes = [
  "doc",
  "paragraph",
  "text",
  "heading",
  "bulletList",
  "orderedList",
  "listItem",
  "blockquote",
  "hardBreak",
] as const;

export const supportedMarks = ["bold", "italic", "strike", "link"] as const;

export const headingLevels = [2, 3] as const;

/** Lists nest at most this many levels deep, counting the outermost list. */
export const maxListDepth = 3;

/** The largest `start` an ordered list may have. */
export const maxOrderedListStart = 10_000;

/** Added to every rendered link, whatever the stored `rel` and `target`. */
export const linkRel = "noopener noreferrer nofollow ugc";

// The contract's link pattern: http or https in any case, then no spaces or
// control characters, as the server checks it.
const safeHref = /^https?:\/\/[^\s\p{Cc}]+$/iu;
const maxHrefLength = 2048;

/** Whether a link address may be shown as a link. */
export function isSafeHref(href: unknown): href is string {
  return (
    typeof href === "string" &&
    href.length <= maxHrefLength &&
    safeHref.test(href)
  );
}
