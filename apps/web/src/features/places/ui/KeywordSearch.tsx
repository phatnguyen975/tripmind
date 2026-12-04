import { Search } from "lucide-react";
import { useState, type FormEvent } from "react";
import { inputBaseClasses } from "@/shared/ui";
import { Button } from "@/shared/ui";
import type { PlaceMessages } from "../locales/messages";
import { MAX_KEYWORD_LENGTH } from "../model/discoveryQuery";

export interface KeywordSearchProps {
  /** Keyword in the page address. The field follows it when it changes. */
  value: string;
  messages: PlaceMessages;
  onSearch: (keyword: string) => void;
}

export function KeywordSearch({
  value: addressValue,
  messages,
  onSearch,
}: KeywordSearchProps) {
  const [value, setValue] = useState(addressValue);
  const [syncedValue, setSyncedValue] = useState(addressValue);
  // Follow the address (back, reload, clear) without remounting, so the
  // submit button keeps focus after a search.
  if (addressValue !== syncedValue) {
    setSyncedValue(addressValue);
    setValue(addressValue);
  }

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
