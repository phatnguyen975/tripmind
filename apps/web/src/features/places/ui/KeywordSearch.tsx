import { Search } from "lucide-react";
import { useState, type FormEvent } from "react";
import { inputBaseClasses } from "@/shared/ui";
import { Button } from "@/shared/ui";
import type { PlaceMessages } from "../locales/messages";
import { MAX_KEYWORD_LENGTH } from "../model/discoveryQuery";

export interface KeywordSearchProps {
  /** Keyword in the page address. Remount with a new key when it changes. */
  initialValue: string;
  messages: PlaceMessages;
  onSearch: (keyword: string) => void;
}

export function KeywordSearch({
  initialValue,
  messages,
  onSearch,
}: KeywordSearchProps) {
  const [value, setValue] = useState(initialValue);

  const handleSubmit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    onSearch(value);
  };

  return (
    <form role="search" onSubmit={handleSubmit} className="space-y-1.5">
      <label htmlFor="place-keyword" className="block text-sm font-semibold">
        {messages.keyword}
      </label>
      <div className="flex gap-2">
        <input
          id="place-keyword"
          type="search"
          name="q"
          value={value}
          maxLength={MAX_KEYWORD_LENGTH}
          autoComplete="off"
          enterKeyHint="search"
          aria-describedby="place-keyword-hint"
          onChange={(event) => setValue(event.target.value)}
          className={inputBaseClasses}
        />
        <Button type="submit" variant="primary">
          <Search size={18} aria-hidden="true" className="shrink-0" />
          <span>{messages.search}</span>
        </Button>
      </div>
      <p id="place-keyword-hint" className="text-sm text-[var(--muted)]">
        {messages.keywordHint}
      </p>
    </form>
  );
}
