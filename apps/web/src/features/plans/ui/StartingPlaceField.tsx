import { useCallback, useMemo, type Ref } from "react";
import type { HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Combobox, type ComboboxOption } from "@/shared/ui";
import { searchStartingPlaces, startingPlaceName } from "../api/plansApi";
import { plansMessages } from "../locales/messages";

export interface StartingPlaceFieldProps {
  client: HttpClient;
  value: ComboboxOption | null;
  onChange: (option: ComboboxOption | null) => void;
  error?: string;
  inputRef?: Ref<HTMLInputElement>;
}

/** Starting point chosen from FEAT-002 place search over the active release. */
export function StartingPlaceField({
  client,
  value,
  onChange,
  error,
  inputRef,
}: StartingPlaceFieldProps) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const loadOptions = useCallback(
    async (query: string, signal: AbortSignal) =>
      (await searchStartingPlaces(client, query, locale, signal)).map(
        (place) => ({ id: place.id, label: startingPlaceName(place, locale) }),
      ),
    [client, locale],
  );
  const messages = useMemo(
    () => ({
      matches: (count: number) =>
        copy.combobox.matches.replace("{count}", String(count)),
      noMatches: copy.combobox.noMatches,
      searching: copy.combobox.searching,
      loadError: copy.placesUnavailable,
      tryAgain: copy.tryAgain,
    }),
    [copy],
  );
  return (
    <Combobox
      id="starting-place"
      label={copy.startingPlace}
      hint={copy.startingPlaceHint}
      required
      error={error}
      value={value}
      onChange={onChange}
      loadOptions={loadOptions}
      messages={messages}
      inputRef={inputRef}
    />
  );
}
