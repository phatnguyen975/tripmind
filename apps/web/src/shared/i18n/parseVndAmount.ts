export const MIN_VND_AMOUNT = 1000;
export const MAX_VND_AMOUNT = 1000000000;

const plainDigits = /^\d+$/;
const groupedDigits = /^\d{1,3}([.,\s])\d{3}(?:\1\d{3})*$/;

/**
 * Reads an amount typed by a member. Surrounding spaces and one ₫ sign are
 * ignored; the rest must be plain digits or digit groups of three joined by a
 * single kind of separator. Returns a whole number from 1,000 to
 * 1,000,000,000, or null for any other entry.
 */
export function parseVndAmount(text: string): number | null {
  let value = text.trim();
  if (value.startsWith("₫")) value = value.slice(1).trim();
  else if (value.endsWith("₫")) value = value.slice(0, -1).trim();
  if (!plainDigits.test(value) && !groupedDigits.test(value)) return null;
  const amount = Number(value.replace(/\D/g, ""));
  return Number.isSafeInteger(amount) &&
    amount >= MIN_VND_AMOUNT &&
    amount <= MAX_VND_AMOUNT
    ? amount
    : null;
}
