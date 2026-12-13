import { EditorContent, useEditor, useEditorState } from "@tiptap/react";
import {
  Bold,
  Heading2,
  Heading3,
  Italic,
  Link2,
  List,
  ListOrdered,
  Pilcrow,
  Quote,
  Strikethrough,
} from "lucide-react";
import { useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import type { SupportedLocale } from "@/shared/i18n";
import type { RichTextDocument } from "../api/publishingSchemas";
import {
  MOMENT_TEXT_LIMIT as limit,
  momentTextLength,
} from "../model/momentTextLength";
import { isSafeHref } from "../model/richTextSubset";
import { momentExtensions } from "./momentExtensions";

const copy = {
  en: {
    label: "Moment text",
    toolbar: "Formatting",
    link: "Link address",
    apply: "Apply",
    cancel: "Cancel",
    names: [
      "Paragraph",
      "Heading",
      "Subheading",
      "Bold",
      "Italic",
      "Strikethrough",
      "Quote",
      "Bulleted list",
      "Numbered list",
      "Link",
    ],
    required: "Write something before publishing.",
    tooLong: "Use at most 5,000 characters.",
    invalid:
      "The content uses unsupported formatting. Links must start with http:// or https://.",
  },
  vi: {
    label: "Nội dung khoảnh khắc",
    toolbar: "Định dạng",
    link: "Địa chỉ liên kết",
    apply: "Áp dụng",
    cancel: "Hủy",
    names: [
      "Đoạn văn",
      "Tiêu đề",
      "Tiêu đề phụ",
      "Đậm",
      "Nghiêng",
      "Gạch ngang",
      "Trích dẫn",
      "Danh sách dấu chấm",
      "Danh sách đánh số",
      "Liên kết",
    ],
    required: "Hãy viết nội dung trước khi đăng.",
    tooLong: "Dùng tối đa 5.000 ký tự.",
    invalid:
      "Nội dung có định dạng không được hỗ trợ. Liên kết phải bắt đầu bằng http:// hoặc https://.",
  },
};

export interface MomentEditorProps {
  locale: SupportedLocale;
  initialContent?: RichTextDocument;
  readOnly?: boolean;
  error?: "required" | "tooLong" | "invalid";
  showCounter?: boolean;
  onChange: (content: RichTextDocument) => void;
}

export default function MomentEditor({
  locale,
  initialContent,
  readOnly = false,
  error,
  showCounter = true,
  onChange,
}: MomentEditorProps) {
  const text = copy[locale];
  const id = useId();
  const host = useRef<HTMLDivElement>(null);
  const [tab, setTab] = useState(0);
  const [link, setLink] = useState<string | null>(null);
  const [invalidLink, setInvalidLink] = useState(false);
  const editor = useEditor({
    extensions: momentExtensions,
    content: initialContent,
    onUpdate: ({ editor }) => {
      const content = editor.getJSON();
      onChange({ ...content, type: "doc" });
    },
  });
  const count =
    useEditorState({
      editor,
      selector: ({ editor }) =>
        editor ? momentTextLength(editor.getJSON()) : 0,
    }) ?? 0;
  useEffect(() => {
    if (editor && editor.isEditable === readOnly) {
      editor.setEditable(!readOnly, false);
    }
  }, [editor, readOnly]);
  const issue = error ?? (count > limit ? "tooLong" : undefined);
  useLayoutEffect(() => {
    if (!editor) return;
    const focusEditor = () => {
      host.current
        ?.querySelector<HTMLElement>("[contenteditable=true]")
        ?.focus();
    };
    focusEditor();
    const active = document.activeElement;
    // Suspense can reconnect the editor view after its parent's layout effect.
    const frame = requestAnimationFrame(() => {
      if (
        document.activeElement === active ||
        document.activeElement === document.body
      ) {
        focusEditor();
      }
    });
    return () => cancelAnimationFrame(frame);
  }, [editor]);
  useEffect(() => {
    editor?.setOptions({
      editorProps: {
        attributes: {
          role: "textbox",
          "aria-multiline": "true",
          "aria-labelledby": `${id}-label`,
          "aria-describedby": issue ? `${id}-count ${id}-error` : `${id}-count`,
          "aria-invalid": String(Boolean(issue)),
          "aria-readonly": String(readOnly),
          class:
            "min-h-28 break-words rounded-b-md p-3 outline-offset-[-2px] focus-visible:outline-2 [&_ol]:list-decimal [&_ul]:list-disc [&_li]:ms-5 [&_a]:underline [&_blockquote]:border-s-2 [&_blockquote]:ps-3 [&_h2]:text-xl [&_h3]:text-lg",
        },
      },
    });
  }, [editor, id, issue, readOnly]);
  if (!editor) return null;
  const commands = [
    () => editor.chain().focus().setParagraph().run(),
    () => editor.chain().focus().toggleHeading({ level: 2 }).run(),
    () => editor.chain().focus().toggleHeading({ level: 3 }).run(),
    () => editor.chain().focus().toggleBold().run(),
    () => editor.chain().focus().toggleItalic().run(),
    () => editor.chain().focus().toggleStrike().run(),
    () => editor.chain().focus().toggleBlockquote().run(),
    () => editor.chain().focus().toggleBulletList().run(),
    () => editor.chain().focus().toggleOrderedList().run(),
    () => {
      setInvalidLink(false);
      setLink(String(editor.getAttributes("link").href ?? ""));
    },
  ];
  return (
    <div className="space-y-2">
      <p id={`${id}-label`} className="font-semibold">
        {text.label}
      </p>
      <div className="rounded-md border border-[var(--line)]">
        <div
          role="toolbar"
          aria-label={text.toolbar}
          className="flex flex-wrap gap-1 border-b border-[var(--line)] p-1"
          onKeyDown={(event) => {
            if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
            event.preventDefault();
            const buttons = Array.from(
              event.currentTarget.querySelectorAll("button"),
            );
            const current = buttons.indexOf(event.target as HTMLButtonElement);
            const next =
              (current +
                (event.key === "ArrowRight" ? 1 : -1) +
                buttons.length) %
              buttons.length;
            buttons[next]?.focus();
          }}
        >
          {[
            Pilcrow,
            Heading2,
            Heading3,
            Bold,
            Italic,
            Strikethrough,
            Quote,
            List,
            ListOrdered,
            Link2,
          ].map((Icon, index) => (
            <button
              key={text.names[index]}
              type="button"
              tabIndex={tab === index ? 0 : -1}
              onFocus={() => setTab(index)}
              onClick={commands[index]}
              aria-label={text.names[index]}
              className="inline-grid min-h-11 min-w-11 cursor-pointer place-items-center rounded hover:bg-[var(--soft)] focus-visible:outline-2 disabled:cursor-default"
            >
              <Icon size={18} aria-hidden="true" />
            </button>
          ))}
        </div>
        {link !== null && (
          <div className="flex flex-wrap gap-2 p-2">
            <input
              autoFocus
              aria-label={text.link}
              value={link}
              onChange={(event) => setLink(event.target.value)}
            />
            <button
              type="button"
              disabled={readOnly}
              onClick={() => {
                const href = link.trim();
                if (href && !isSafeHref(href)) {
                  setInvalidLink(true);
                  return;
                }
                const chain = editor.chain().focus().extendMarkRange("link");
                if (href) chain.setLink({ href }).run();
                else chain.unsetLink().run();
                setLink(null);
              }}
            >
              {text.apply}
            </button>
            <button
              type="button"
              onClick={() => {
                setLink(null);
                editor.commands.focus();
              }}
            >
              {text.cancel}
            </button>
            {invalidLink && <p role="alert">{text.invalid}</p>}
          </div>
        )}
        <EditorContent ref={host} editor={editor} />
      </div>
      {showCounter && (
        <p id={`${id}-count`}>
          {count}/{limit.toLocaleString(locale)}
        </p>
      )}
      {issue && (
        <p id={`${id}-error`} role="alert" className="text-[var(--error)]">
          {text[issue]}
        </p>
      )}
    </div>
  );
}
