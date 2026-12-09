import Link from "@tiptap/extension-link";
import type { Node as ProseMirrorNode } from "@tiptap/pm/model";
import { Plugin, PluginKey } from "@tiptap/pm/state";
import { Extension, type Attributes } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import {
  headingLevels,
  isSafeHref,
  linkRel,
  maxListDepth,
  maxOrderedListStart,
} from "../model/richTextSubset";

// This module loads Tiptap. Only the editor imports it, so the feed renders
// content without the editor bundle.

const isList = (node: ProseMirrorNode) =>
  node.type.name === "bulletList" || node.type.name === "orderedList";

function listFits(list: ProseMirrorNode, level: number): boolean {
  if (level > maxListDepth) return false;
  let fits = true;
  list.forEach((item) => {
    item.forEach((child, _offset, index) => {
      // An item starts with a paragraph; later children are paragraphs or
      // nested lists.
      if (child.type.name === "paragraph") return;
      if (index > 0 && isList(child) && listFits(child, level + 1)) return;
      fits = false;
    });
  });
  return fits;
}

function blockFits(block: ProseMirrorNode, topLevel: boolean): boolean {
  const name = block.type.name;
  if (name === "paragraph") return true;
  if (isList(block)) return listFits(block, 1);
  if (!topLevel) return false;
  if (name === "heading") return true;
  if (name !== "blockquote") return false;
  let fits = true;
  block.forEach((child) => {
    fits &&= blockFits(child, false);
  });
  return fits;
}

/**
 * Whether a document has the structure the publishing contract accepts:
 * headings and quotes only at the top, quotes holding paragraphs and lists,
 * and lists nested at most three levels.
 */
export function fitsMomentGrammar(doc: ProseMirrorNode): boolean {
  let fits = true;
  doc.forEach((block) => {
    fits &&= blockFits(block, true);
  });
  return fits;
}

const fittedStart = (start: unknown) =>
  typeof start === "number" && Number.isInteger(start)
    ? Math.min(Math.max(start, 1), maxOrderedListStart)
    : 1;

/**
 * Keeps the document within the publishing contract. A change that breaks
 * its structure, such as a heading inside a quote or a fourth list level,
 * is refused. Ordered list attributes the contract refuses, such as a
 * pasted `type="a"` or a typed "99999. ", are fitted instead.
 */
const MomentGrammar = Extension.create({
  name: "momentGrammar",
  addProseMirrorPlugins() {
    return [
      new Plugin({
        key: new PluginKey("momentGrammar"),
        // Only a change that breaks a fitting document is refused, so content
        // loaded into the editor that does not fit never freezes it.
        filterTransaction: (transaction) =>
          !transaction.docChanged ||
          fitsMomentGrammar(transaction.doc) ||
          !fitsMomentGrammar(transaction.before),
        appendTransaction: (transactions, _oldState, state) => {
          if (!transactions.some((item) => item.docChanged)) return null;
          const { tr } = state;
          state.doc.descendants((node, position) => {
            if (node.type.name !== "orderedList") return;
            const start = fittedStart(node.attrs.start);
            if (start !== node.attrs.start || node.attrs.type !== null) {
              tr.setNodeMarkup(position, undefined, {
                ...node.attrs,
                start,
                type: null,
              });
            }
          });
          return tr.docChanged ? tr : null;
        },
      }),
    ];
  },
});

/**
 * Links keep only the attributes the contract accepts, with fixed values:
 * Tiptap's `title`, or a pasted link's own target, rel or class, would make
 * the server reject the moment.
 */
const MomentLink = Link.extend({
  addAttributes() {
    const parent: Attributes = this.parent?.() ?? {};
    return {
      href: parent.href ?? { default: null },
      target: { default: "_blank", parseHTML: () => "_blank" },
      rel: { default: linkRel, parseHTML: () => linkRel },
      class: { default: null, parseHTML: () => null },
    };
  },
}).configure({
  openOnClick: false,
  defaultProtocol: "https",
  isAllowedUri: (url) => isSafeHref(url),
  shouldAutoLink: (url) => isSafeHref(url),
});

/**
 * The editor extensions for moments: StarterKit limited to the supported
 * subset, links limited to http and https, and the contract's structure.
 */
export const momentExtensions = [
  StarterKit.configure({
    heading: { levels: [...headingLevels] },
    code: false,
    codeBlock: false,
    horizontalRule: false,
    underline: false,
    link: false,
  }),
  MomentLink,
  MomentGrammar,
];
