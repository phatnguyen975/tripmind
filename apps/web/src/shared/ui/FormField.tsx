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
  required = false,
  hint,
  error,
  children,
}: FormFieldProps) {
  const hintId = hint ? `${id}-hint` : undefined;
  const errorId = error ? `${id}-error` : undefined;
  const describedBy = [hintId, errorId].filter(Boolean).join(" ") || undefined;

  return (
    <div className="grid gap-1.5">
      <label htmlFor={id} className="text-sm font-semibold text-[var(--text)]">
        {label}
        {required ? (
          <span aria-hidden="true" className="ms-1 text-[var(--error)]">
            *
          </span>
        ) : null}
      </label>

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
