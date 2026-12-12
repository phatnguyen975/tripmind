import { useId, useState } from "react";
import { useLocale } from "@/shared/i18n";
import { Button, inputBaseClasses } from "@/shared/ui";
import { plansMessages } from "../locales/messages";
import type { CommitOutcome } from "../model/commitOutcome";

/**
 * How many units of one add-on one traveler takes. A value that was entered
 * but not stored, for example after a change elsewhere, stays in the field
 * beside the stored one until the creator saves it.
 */
export function QuantityField({
  person,
  option,
  stored,
  disabled,
  rejected,
  focusKey,
  onCommit,
}: {
  person: string;
  option: string;
  stored: number;
  disabled: boolean;
  rejected: { count: number; key: string };
  focusKey: string;
  onCommit: (quantity: number) => CommitOutcome;
}) {
  const { locale } = useLocale();
  const copy = plansMessages[locale];
  const id = useId();
  // Null shows the stored quantity.
  const [typed, setTyped] = useState<string | null>(null);
  // Set by typing, so only leaving an edited field sends its value.
  const [edited, setEdited] = useState(false);
  const [shown, setShown] = useState({ stored, rejected: rejected.count });
  if (shown.stored !== stored || shown.rejected !== rejected.count) {
    setShown({ stored, rejected: rejected.count });
    // This field's rejected value is dropped, and a stored one is no longer
    // pending. Another control's rejection leaves the value alone.
    const refused =
      shown.rejected !== rejected.count && rejected.key === focusKey;
    if (refused || Number(typed) === stored) setTyped(null);
  }
  const unsaved = typed !== null && Number(typed) !== stored;
  const named = (template: string) =>
    template.replace("{person}", person).replace("{option}", option);

  const reset = () => {
    setTyped(null);
    setEdited(false);
  };

  const commit = () => {
    if (typed === null) return;
    const quantity = Number(typed);
    if (
      quantity === stored ||
      !Number.isSafeInteger(quantity) ||
      quantity < 1
    ) {
      reset();
      return;
    }
    const outcome = onCommit(quantity);
    if (outcome === "refused") reset();
    if (outcome === "accepted") setEdited(false);
  };

  return (
    <div className="space-y-1">
      <div className="flex flex-wrap items-center gap-2">
        <label htmlFor={id} className="text-sm font-semibold">
          {named(copy.quantityFor)}
        </label>
        <input
          id={id}
          type="number"
          inputMode="numeric"
          min={1}
          step={1}
          aria-label={named(copy.quantityName)}
          data-focus-key={focusKey}
          value={typed ?? String(stored)}
          disabled={disabled}
          onChange={(event) => {
            setTyped(event.target.value);
            setEdited(true);
          }}
          onBlur={() => {
            if (edited) commit();
          }}
          onKeyDown={(event) => {
            if (event.key !== "Enter") return;
            event.preventDefault();
            commit();
          }}
          className={`${inputBaseClasses} w-24 min-w-0`}
        />
      </div>
      {unsaved && !edited && !disabled && (
        <div className="flex flex-wrap items-center gap-2">
          <p role="status" className="text-sm font-medium text-[var(--error)]">
            {copy.quantityUnsaved.replace(
              "{quantity}",
              new Intl.NumberFormat(locale === "vi" ? "vi-VN" : "en-US").format(
                stored,
              ),
            )}
          </p>
          <Button aria-label={named(copy.quantitySaveName)} onClick={commit}>
            {copy.quantitySave}
          </Button>
        </div>
      )}
    </div>
  );
}
