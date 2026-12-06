import { ChevronRight } from "lucide-react";
import { useMemo, useState, type ReactNode } from "react";
import type { SupportedLocale } from "@/shared/i18n";
import { Button, inputBaseClasses, Select } from "@/shared/ui";
import { formatMessage, type PlaceMessages } from "../locales/messages";
import {
  WEEKDAYS,
  type DiscoveryQuery,
  type Weekday,
} from "../model/discoveryQuery";
import { getOpenNow } from "../model/openNow";
import { placeTypeLabel, priceLevelRange } from "../model/placePresentation";
import type { PlaceFilterOptions } from "../model/placeSchema";
import { PriceLevelDots } from "./PriceLevelDots";

const COLLAPSED_DISTRICT_COUNT = 8;
const ANY_DAY = "any";

export interface FilterFormProps {
  /** Distinguishes control ids when two forms can exist on one page. */
  idPrefix: string;
  values: DiscoveryQuery;
  options: PlaceFilterOptions;
  messages: PlaceMessages;
  locale: SupportedLocale;
  /** The desktop column applies a time on blur or Enter, the dialog on change. */
  commitTimeOn: "change" | "blur";
  onChange: (next: DiscoveryQuery) => void;
}

function toggle<T>(list: readonly T[], value: T): T[] {
  return list.includes(value)
    ? list.filter((entry) => entry !== value)
    : [...list, value];
}

const checkboxClasses = "h-5 w-5 shrink-0 cursor-pointer accent-[var(--route)]";
const checkRowClasses =
  "flex min-h-[44px] cursor-pointer items-center gap-2.5 rounded-[var(--radius-control)] px-1 text-sm";

function CollapsibleFilterGroup({
  id,
  title,
  open,
  onToggle,
  children,
}: {
  id: string;
  title: string;
  open: boolean;
  onToggle: () => void;
  children: ReactNode;
}) {
  return (
    <fieldset>
      <legend className="w-full">
        <button
          type="button"
          aria-expanded={open}
          aria-controls={id}
          onClick={onToggle}
          className="flex min-h-[44px] w-full cursor-pointer items-center justify-between gap-2 rounded-[var(--radius-control)] px-1 text-left text-sm font-bold hover:bg-[var(--soft)] focus-visible:outline-[3px] focus-visible:outline-offset-2 focus-visible:outline-[color:var(--focus)]"
        >
          <span>{title}</span>
          <ChevronRight
            aria-hidden="true"
            className={`h-4 w-4 shrink-0 text-[var(--muted)] transition-transform duration-[var(--motion)] ${open ? "rotate-90" : ""}`}
          />
        </button>
      </legend>
      {open ? (
        <div id={id} className="pt-1">
          {children}
        </div>
      ) : null}
    </fieldset>
  );
}

export function FilterForm({
  idPrefix,
  values,
  options,
  messages,
  locale,
  commitTimeOn,
  onChange,
}: FilterFormProps) {
  const [openGroups, setOpenGroups] = useState({
    type: false,
    district: false,
    priceLevel: false,
    openAt: false,
  });
  const toggleGroup = (key: keyof typeof openGroups) =>
    setOpenGroups((prev) => ({ ...prev, [key]: !prev[key] }));
  const [districtsOpen, setDistrictsOpen] = useState(false);
  const [timeText, setTimeText] = useState(values.time ?? "");
  const [syncedTime, setSyncedTime] = useState(values.time);
  if (values.time !== syncedTime) {
    setSyncedTime(values.time);
    setTimeText(values.time ?? "");
  }

  const types = useMemo(() => {
    const collator = new Intl.Collator(locale);
    return options.types
      .map((type) => ({ code: type.code, label: placeTypeLabel(type, locale) }))
      .sort((left, right) => collator.compare(left.label, right.label));
  }, [options.types, locale]);

  const hiddenDistrictSelected = values.districts.some(
    (district) =>
      options.districts.indexOf(district) >= COLLAPSED_DISTRICT_COUNT,
  );
  const districtsExpanded = districtsOpen || hiddenDistrictSelected;
  const shownDistricts = districtsExpanded
    ? options.districts
    : options.districts.slice(0, COLLAPSED_DISTRICT_COUNT);
  const canCollapse = options.districts.length > COLLAPSED_DISTRICT_COUNT;

  const weekdayOptions = useMemo(
    () => [
      { value: ANY_DAY, label: messages.anyDay },
      ...WEEKDAYS.map((day) => ({ value: day, label: messages.days[day] })),
    ],
    [messages],
  );

  const commitTime = (text: string) => {
    const time = text === "" ? null : text;
    if (time !== values.time) onChange({ ...values, time });
  };

  const id = (name: string) => `${idPrefix}-${name}`;

  return (
    <div className="space-y-3">
      <CollapsibleFilterGroup
        id={id("type-group")}
        title={messages.type}
        open={openGroups.type}
        onToggle={() => toggleGroup("type")}
      >
        {types.map((type) => (
          <label key={type.code} className={checkRowClasses}>
            <input
              type="checkbox"
              value={type.code}
              checked={values.types.includes(type.code)}
              onChange={() =>
                onChange({ ...values, types: toggle(values.types, type.code) })
              }
              className={checkboxClasses}
            />
            <span>{type.label}</span>
          </label>
        ))}
      </CollapsibleFilterGroup>

      <CollapsibleFilterGroup
        id={id("district-group")}
        title={messages.district}
        open={openGroups.district}
        onToggle={() => toggleGroup("district")}
      >
        <div id={id("districts")}>
          {shownDistricts.map((district) => (
            <label key={district} className={checkRowClasses}>
              <input
                type="checkbox"
                value={district}
                checked={values.districts.includes(district)}
                onChange={() =>
                  onChange({
                    ...values,
                    districts: toggle(values.districts, district),
                  })
                }
                className={checkboxClasses}
              />
              <span>{district}</span>
            </label>
          ))}
        </div>
        {canCollapse ? (
          <Button
            variant="ghost"
            aria-expanded={districtsExpanded}
            aria-controls={id("districts")}
            onClick={() => setDistrictsOpen(!districtsExpanded)}
            className="mt-1 text-sm text-[var(--route)]"
          >
            {districtsExpanded
              ? messages.showFewerDistricts
              : formatMessage(messages.showAllDistricts, {
                  n: options.districts.length,
                })}
          </Button>
        ) : null}
      </CollapsibleFilterGroup>

      <CollapsibleFilterGroup
        id={id("price-group")}
        title={messages.priceLevel}
        open={openGroups.priceLevel}
        onToggle={() => toggleGroup("priceLevel")}
      >
        <div className="flex flex-wrap gap-2">
          {options.priceLevels.map((level) => (
            <label
              key={level}
              className="relative inline-flex min-h-[44px] min-w-[44px] cursor-pointer items-center justify-center rounded-[var(--radius-pill)] border border-[var(--line)] bg-[var(--surface)] px-3 text-sm font-bold has-[:checked]:border-[var(--route)] has-[:checked]:bg-[var(--route)] has-[:checked]:text-[var(--on-route)] has-[:focus-visible]:outline-[3px] has-[:focus-visible]:outline-offset-2 has-[:focus-visible]:outline-[color:var(--focus)]"
            >
              <input
                type="checkbox"
                value={level}
                checked={values.priceLevels.includes(level)}
                onChange={() =>
                  onChange({
                    ...values,
                    priceLevels: toggle(values.priceLevels, level),
                  })
                }
                className="sr-only"
              />
              <span
                aria-hidden="true"
                className="inline-flex items-center gap-2"
              >
                <PriceLevelDots level={level} />
                {level}/4
              </span>
              <span className="sr-only">
                {formatMessage(messages.priceLevelN, { n: level })},{" "}
                {priceLevelRange(level, locale)}
              </span>
            </label>
          ))}
        </div>
        <ul
          aria-hidden="true"
          className="mt-2 space-y-0.5 text-xs text-[var(--muted)]"
        >
          {options.priceLevels.map((level) => (
            <li key={level}>
              {level}/4 · {priceLevelRange(level, locale)}
            </li>
          ))}
        </ul>
      </CollapsibleFilterGroup>

      <CollapsibleFilterGroup
        id={id("open-at-group")}
        title={messages.openAt}
        open={openGroups.openAt}
        onToggle={() => toggleGroup("openAt")}
      >
        <div className="space-y-3">
          <div className="space-y-1.5">
            <span
              id={id("weekday-label")}
              className="block text-sm font-semibold"
            >
              {messages.weekday}
            </span>
            <Select<string>
              id={id("weekday")}
              labelledBy={id("weekday-label")}
              variant="field"
              value={values.weekday ?? ANY_DAY}
              options={weekdayOptions}
              onValueChange={(value) =>
                onChange({
                  ...values,
                  weekday: value === ANY_DAY ? null : (value as Weekday),
                })
              }
            />
          </div>
          <div className="space-y-1.5">
            <label htmlFor={id("time")} className="block text-sm font-semibold">
              {messages.time}
            </label>
            <input
              id={id("time")}
              type="time"
              value={timeText}
              aria-describedby={id("time-hint")}
              onChange={(event) => {
                setTimeText(event.target.value);
                if (commitTimeOn === "change") commitTime(event.target.value);
              }}
              onBlur={() => {
                if (commitTimeOn === "blur") commitTime(timeText);
              }}
              onKeyDown={(event) => {
                if (event.key === "Enter") {
                  event.preventDefault();
                  commitTime(timeText);
                }
              }}
              className={inputBaseClasses}
            />
            <p id={id("time-hint")} className="text-sm text-[var(--muted)]">
              {messages.timeHint}
            </p>
          </div>
          <Button
            onClick={() => {
              const now = getOpenNow();
              onChange({ ...values, weekday: now.weekday, time: now.time });
            }}
          >
            {messages.openNow}
          </Button>
        </div>
      </CollapsibleFilterGroup>
    </div>
  );
}
