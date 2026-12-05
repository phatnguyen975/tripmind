import type {
  FieldValues,
  Path,
  UseFormSetError,
  UseFormSetFocus,
} from "react-hook-form";
import type { FieldError } from "@/shared/api";

/**
 * Applies RFC 9457 field validation errors to React Hook Form fields and moves
 * focus to the first matched field. Returns true when at least one field matched.
 */
export function applyProblemFieldErrors<T extends FieldValues>(
  errors: readonly FieldError[] | undefined,
  pointerMap: Readonly<Record<string, Path<T>>>,
  setError: UseFormSetError<T>,
  setFocus: UseFormSetFocus<T>,
): boolean {
  if (!errors?.length) return false;
  let firstField: Path<T> | null = null;
  for (const fieldErr of errors) {
    const fieldName = pointerMap[fieldErr.pointer];
    if (!fieldName) continue;
    if (!firstField) firstField = fieldName;
    setError(fieldName, { type: "server", message: fieldErr.message });
  }
  if (!firstField) return false;
  setFocus(firstField);
  return true;
}
