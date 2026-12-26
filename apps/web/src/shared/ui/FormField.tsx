import type { ReactNode } from "react";

export interface FormFieldControlProps {
  id: string;
  "aria-invalid"?: boolean;
  "aria-describedby"?: string;
  required?: boolean;
}

export interface FormFieldProps {
  id: string;
  label: string;
  labelAction?: ReactNode;
  required?: boolean;
  hint?: string;
  error?: string;
  children: (props: FormFieldControlProps) => ReactNode;
}

/**
 * Accessible form field wrapper associating label, hint, and error message.
 */
export function FormField({
  id,
  label,
  labelAction,
  required = false,
  hint,
  error,
  children,
}: FormFieldProps) {
  const hintId = hint ? `${id}-hint` : undefined;
  const errorId = error ? `${id}-error` : undefined;
  const describedBy = [hintId, errorId].filter(Boolean).join(" ") || undefined;
  const labelNode = (
    <label htmlFor={id} className="text-sm font-semibold text-[var(--text)]">
      {label}
      {required ? (
        <span aria-hidden="true" className="ms-1 text-[var(--error)]">
          *
        </span>
      ) : null}
    </label>
  );

  return (
    <div className="grid gap-1.5">
      {labelAction ? (
        <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1">
          {labelNode}
          {labelAction}
        </div>
      ) : (
        labelNode
      )}

      {children({
        id,
        required,
        "aria-invalid": error ? true : undefined,
        "aria-describedby": describedBy,
      })}

      {hint ? (
        <span id={hintId} className="text-sm text-[var(--muted)]">
          {hint}
        </span>
      ) : null}

      {error ? (
        <span
          id={errorId}
          role="status"
          className="text-sm font-medium text-[var(--error)]"
        >
          {error}
        </span>
      ) : null}
    </div>
  );
}
