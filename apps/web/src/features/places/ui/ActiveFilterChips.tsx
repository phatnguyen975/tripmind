import { X } from "lucide-react";
import type { SupportedLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { formatMessage, type PlaceMessages } from "../locales/messages";
import type { DiscoveryQuery } from "../model/discoveryQuery";
import { placeTypeLabel } from "../model/placePresentation";
import type { PlaceFilterOptions } from "../model/placeSchema";

export interface ActiveFilterChipsProps {
  query: DiscoveryQuery;
  options: PlaceFilterOptions | undefined;
  messages: PlaceMessages;
  locale: SupportedLocale;
  onChange: (next: DiscoveryQuery) => void;
  onClear: () => void;
}

interface Chip {
  key: string;
  label: string;
  remove: () => DiscoveryQuery;
}

export function ActiveFilterChips({
  query,
  options,
  messages,
  locale,
  onChange,
  onClear,
}: ActiveFilterChipsProps) {
  const chips: Chip[] = [
    ...query.types.map((code) => {
      const type = options?.types.find((entry) => entry.code === code);
      return {
        key: `type:${code}`,
        label: placeTypeLabel({ code, labelVi: type?.labelVi ?? code }, locale),
        remove: () => ({
          ...query,
          types: query.types.filter((entry) => entry !== code),
        }),
      };
    }),
    ...query.districts.map((district) => ({
      key: `district:${district}`,
      label: district,
      remove: () => ({
        ...query,
        districts: query.districts.filter((entry) => entry !== district),
      }),
    })),
    ...query.priceLevels.map((level) => ({
      key: `priceLevel:${level}`,
      label: formatMessage(messages.priceLevelN, { n: level }),
      remove: () => ({
        ...query,
        priceLevels: query.priceLevels.filter((entry) => entry !== level),
      }),
    })),
  ];
  if (query.weekday) {
    chips.push({
      key: "weekday",
      label: messages.days[query.weekday],
      remove: () => ({ ...query, weekday: null }),
    });
  }
  if (query.time) {
    chips.push({
      key: "time",
      label: query.time,
      remove: () => ({ ...query, time: null }),
    });
  }

  if (chips.length === 0) return null;

  return (
    <div className="flex flex-wrap items-center gap-2">
      <ul
        aria-label={messages.activeFilters}
        className="flex flex-wrap items-center gap-2"
      >
        {chips.map((chip) => (
          <li
            key={chip.key}
            className="inline-flex items-center gap-1 rounded-[var(--radius-pill)] border border-[var(--line)] bg-[var(--soft)] py-0.5 ps-3 pe-1 text-sm font-semibold"
          >
            {chip.label}
            <button
              type="button"
              aria-label={formatMessage(messages.removeFilter, {
                name: chip.label,
              })}
              onClick={() => onChange(chip.remove())}
              className="inline-flex h-8 w-8 cursor-pointer items-center justify-center rounded-full text-[var(--muted)] transition-colors hover:text-[var(--text)]"
            >
              <X size={16} aria-hidden="true" />
            </button>
          </li>
        ))}
      </ul>
      <Button
        variant="ghost"
        onClick={onClear}
        className="text-sm text-[var(--route)] hover:bg-transparent hover:underline"
      >
        {messages.clearFilters}
      </Button>
    </div>
  );
}
