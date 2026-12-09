import type { SupportedLocale } from "@/shared/i18n";
import type { CountForms } from "../locales/messages";

const languageTag = (locale: SupportedLocale) =>
  locale === "vi" ? "vi-VN" : "en-US";

/** A count as the active locale writes it, such as 1.234 or 1,234. */
export function formatCount(count: number, locale: SupportedLocale): string {
  return new Intl.NumberFormat(languageTag(locale)).format(count);
}

/**
 * Fills a count-dependent text with the plural form for the locale and the
 * formatted count. Other `{name}` placeholders are filled from `values`.
 */
export function countText(
  forms: CountForms,
  count: number,
  locale: SupportedLocale,
  values: Record<string, string> = {},
): string {
  const rule = new Intl.PluralRules(languageTag(locale)).select(count);
  const form = rule === "one" ? forms.one : forms.other;
  const filled: Record<string, string> = {
    ...values,
    count: formatCount(count, locale),
  };
  // One pass, so a display name that contains "{count}" stays as written.
  return form.replace(
    /\{(\w+)\}/g,
    (placeholder, key: string) => filled[key] ?? placeholder,
  );
}
