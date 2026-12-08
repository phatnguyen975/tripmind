import {
  useCallback,
  useEffect,
  useImperativeHandle,
  useRef,
  useState,
  type KeyboardEvent,
  type Ref,
} from "react";
import { Button } from "./Button";
import { inputBaseClasses } from "./PasswordField";

export interface ComboboxOption {
  id: string;
  label: string;
}

export interface ComboboxMessages {
  matches: (count: number) => string;
  noMatches: string;
  searching: string;
  loadError: string;
  tryAgain: string;
}

export interface ComboboxProps {
  id: string;
  label: string;
  hint?: string;
  error?: string;
  required?: boolean;
  /** The committed option, or null while the text matches no choice. */
  value: ComboboxOption | null;
  onChange: (option: ComboboxOption | null) => void;
  /** Reads the options for the typed text; an aborted read is ignored. */
  loadOptions: (
    query: string,
    signal: AbortSignal,
  ) => Promise<ComboboxOption[]>;
  messages: ComboboxMessages;
  inputRef?: Ref<HTMLInputElement>;
}

type Results =
  | { status: "idle" }
  | { status: "loading"; query: string }
  | { status: "ready"; query: string; options: ComboboxOption[] }
  | { status: "error"; query: string };

const SEARCH_DELAY_MS = 150;

/**
 * Editable combobox with a list popup, following the WAI-ARIA combobox
 * pattern. Focus stays in the text field; the active option is exposed with
 * `aria-activedescendant`. Typing reads options from `loadOptions`, and only
 * the latest read may update the list.
 */
export function Combobox({
  id,
  label,
  hint,
  error,
  required = false,
  value,
  onChange,
  loadOptions,
  messages,
  inputRef,
}: ComboboxProps) {
  const listboxId = `${id}-listbox`;
  const labelId = `${id}-label`;
  const hintId = hint ? `${id}-hint` : undefined;
  const errorId = error ? `${id}-error` : undefined;
  const describedBy = [hintId, errorId].filter(Boolean).join(" ") || undefined;

  const [text, setText] = useState(value?.label ?? "");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const [results, setResults] = useState<Results>({ status: "idle" });
  const latest = useRef(0);
  const controller = useRef<AbortController | null>(null);
  const timer = useRef<number | undefined>(undefined);
  const field = useRef<HTMLInputElement>(null);
  useImperativeHandle(inputRef, () => field.current as HTMLInputElement, []);

  const search = useCallback(
    (query: string, delay: number) => {
      const request = ++latest.current;
      controller.current?.abort();
      window.clearTimeout(timer.current);
      setResults({ status: "loading", query });
      setActive(-1);
      timer.current = window.setTimeout(() => {
        const abort = new AbortController();
        controller.current = abort;
        loadOptions(query, abort.signal).then(
          (options) => {
            if (request === latest.current) {
              setResults({ status: "ready", query, options });
            }
          },
          () => {
            if (request === latest.current && !abort.signal.aborted) {
              setResults({ status: "error", query });
            }
          },
        );
      }, delay);
    },
    [loadOptions],
  );

  useEffect(
    () => () => {
      latest.current++;
      controller.current?.abort();
      window.clearTimeout(timer.current);
    },
    [],
  );

  const options = results.status === "ready" ? results.options : [];
  const expanded = open && options.length > 0;
  const activeOption = expanded && active >= 0 ? options[active] : undefined;
  const optionId = (index: number) => `${id}-option-${index}`;

  const commit = (option: ComboboxOption) => {
    setText(option.label);
    setOpen(false);
    setActive(-1);
    onChange(option);
  };

  const close = () => {
    setOpen(false);
    setActive(-1);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    const count = options.length;
    switch (event.key) {
      case "ArrowDown":
      case "ArrowUp": {
        event.preventDefault();
        if (!open) {
          setOpen(true);
          if (results.status === "idle") search(text, 0);
          return;
        }
        if (count === 0) return;
        const step = event.key === "ArrowDown" ? 1 : -1;
        setActive((current) =>
          current < 0
            ? step === 1
              ? 0
              : count - 1
            : (current + step + count) % count,
        );
        return;
      }
      case "Home":
      case "End":
        // Without an active option, Home and End move the text cursor.
        if (!activeOption) return;
        event.preventDefault();
        setActive(event.key === "Home" ? 0 : count - 1);
        return;
      case "Enter":
        if (!activeOption) return;
        event.preventDefault();
        commit(activeOption);
        return;
      case "Escape":
        if (!open) return;
        event.preventDefault();
        close();
        return;
    }
  };

  const status =
    results.status === "loading"
      ? messages.searching
      : results.status === "ready" && open
        ? results.options.length === 0
          ? messages.noMatches
          : messages.matches(results.options.length)
        : "";

  return (
    <div className="grid gap-1.5">
      <label
        id={labelId}
        htmlFor={id}
        className="text-sm font-semibold text-[var(--text)]"
      >
        {label}
        {required ? (
          <span aria-hidden="true" className="ms-1 text-[var(--error)]">
            *
          </span>
        ) : null}
      </label>
      <div className="relative">
        <input
          ref={field}
          id={id}
          type="text"
          role="combobox"
          autoComplete="off"
          aria-autocomplete="list"
          aria-expanded={expanded}
          aria-controls={listboxId}
          aria-activedescendant={activeOption ? optionId(active) : undefined}
          aria-invalid={error ? true : undefined}
          aria-describedby={describedBy}
          aria-required={required || undefined}
          value={text}
          onChange={(event) => {
            const next = event.target.value;
            setText(next);
            setOpen(true);
            if (value) onChange(null);
            search(next, SEARCH_DELAY_MS);
          }}
          onKeyDown={onKeyDown}
          onBlur={close}
          className={inputBaseClasses}
        />
        <ul
          id={listboxId}
          role="listbox"
          aria-labelledby={labelId}
          hidden={!expanded}
          className="absolute inset-x-0 top-full z-40 mt-1 max-h-72 overflow-y-auto rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] p-1 shadow-[var(--overlay-shadow)]"
        >
          {expanded &&
            options.map((option, index) => (
              <li
                key={option.id}
                id={optionId(index)}
                role="option"
                aria-selected={index === active}
                // Keep focus in the field so the choice commits from there.
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => commit(option)}
                className={`flex min-h-[44px] cursor-pointer items-center rounded-[0.35rem] px-3 py-2 break-words text-[var(--text)] ${
                  index === active ? "bg-[var(--soft)] font-semibold" : ""
                }`}
              >
                {option.label}
              </li>
            ))}
        </ul>
      </div>
      {hint ? (
        <span id={hintId} className="text-sm text-[var(--muted)]">
          {hint}
        </span>
      ) : null}
      {error ? (
        <span id={errorId} className="text-sm font-medium text-[var(--error)]">
          {error}
        </span>
      ) : null}
      {results.status === "error" ? (
        <div role="alert" className="flex flex-wrap items-center gap-2 text-sm">
          <span>{messages.loadError}</span>
          <Button
            onClick={() => {
              field.current?.focus();
              setOpen(true);
              search(results.query, 0);
            }}
          >
            {messages.tryAgain}
          </Button>
        </div>
      ) : null}
      <span role="status" className="sr-only">
        {status}
      </span>
    </div>
  );
}
