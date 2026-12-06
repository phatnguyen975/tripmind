import { zodResolver } from "@hookform/resolvers/zod";
import { Dialog } from "radix-ui";
import { useEffect, useId, useRef, useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { z } from "zod";
import { ApiError } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FormField } from "@/shared/ui";
import { formatVnd } from "./formatVnd";
import { groupMessages } from "./messages";
import { parseVndAmount } from "./parseVndAmount";

interface Props<T> {
  /** Names the trigger and the dialog heading. */
  title: string;
  hint: string;
  /** The amount the dialog opens with, or null for an empty field. */
  initialAmount: number | null;
  /** JSON pointer of the request field a 422 problem names. */
  pointer: string;
  isCurrent: () => boolean;
  onOpen?: () => void;
  onAttempt?: () => void;
  onSave: (amount: number) => Promise<T>;
  /** Receives null when the member removed the amount. */
  onSuccess: (value: T, amount: number | null) => void;
  /** Offers a remove action beside Save while an amount is set. */
  remove?: { label: string; onRemove: () => Promise<T> };
  onDenied: () => void;
  onExpired: () => void;
  onNotFound: () => void;
  onOrganizerRequired?: () => void;
  onBackgroundFailure: () => void;
}

const isProblem = (error: unknown, status: number, type: string) =>
  error instanceof ApiError &&
  error.status === status &&
  error.problem.type === `urn:tripmind:problem:${type}`;

export function AmountDialog<T>({
  title,
  hint,
  initialAmount,
  pointer,
  isCurrent,
  onOpen,
  onAttempt,
  onSave,
  onSuccess,
  onDenied,
  onExpired,
  onNotFound,
  onOrganizerRequired,
  onBackgroundFailure,
  remove,
}: Props<T>) {
  const { locale } = useLocale();
  const [busy, setBusy] = useState(false);
  const fieldId = useId();
  const copy = groupMessages[locale];
  const [open, setOpen] = useState(false);
  const [failed, setFailed] = useState(false);
  const openRef = useRef(false);
  const mountedRef = useRef(false);
  const pendingRef = useRef(false);
  const generation = useRef(0);
  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      openRef.current = false;
    };
  }, []);
  const schema = z.object({
    amount: z
      .string()
      .refine((value) => parseVndAmount(value) !== null, copy.errAmount),
  });
  const initialText = initialAmount === null ? "" : String(initialAmount);
  const {
    register,
    handleSubmit,
    setError,
    setFocus,
    control,
    reset,
    formState: { errors, isSubmitting },
  } = useForm<{ amount: string }>({
    resolver: zodResolver(schema),
    defaultValues: { amount: initialText },
  });
  const entered = useWatch({ control, name: "amount" });
  const parsed = parseVndAmount(entered);
  const changeOpen = (next: boolean) => {
    generation.current++;
    openRef.current = next;
    setOpen(next);
    if (next) {
      onOpen?.();
      reset({ amount: initialText });
      setFailed(false);
    }
  };
  const perform = async (amount: number | null) => {
    if (pendingRef.current) return;
    pendingRef.current = true;
    setBusy(true);
    onAttempt?.();
    const currentGeneration = generation.current;
    setFailed(false);
    try {
      const result =
        amount === null ? await remove!.onRemove() : await onSave(amount);
      if (!mountedRef.current || !isCurrent()) return;
      if (openRef.current && generation.current === currentGeneration)
        changeOpen(false);
      onSuccess(result, amount);
    } catch (error) {
      if (!mountedRef.current || !isCurrent()) return;
      const stillOpen =
        openRef.current && generation.current === currentGeneration;
      if (isProblem(error, 403, "access-denied")) {
        changeOpen(false);
        onDenied();
      } else if (error instanceof ApiError && error.status === 401) {
        changeOpen(false);
        onExpired();
      } else if (error instanceof ApiError && error.status === 404) {
        changeOpen(false);
        onNotFound();
      } else if (
        onOrganizerRequired &&
        isProblem(error, 403, "organizer-required")
      ) {
        changeOpen(false);
        onOrganizerRequired();
      } else if (!stillOpen) {
        onBackgroundFailure();
      } else if (
        isProblem(error, 422, "invalid-input") &&
        error instanceof ApiError &&
        error.problem.errors?.some((item) => item.pointer === pointer)
      ) {
        setError("amount", { message: copy.errAmount }, { shouldFocus: true });
      } else {
        setFailed(true);
      }
    } finally {
      pendingRef.current = false;
      if (mountedRef.current) setBusy(false);
    }
  };
  const submit = ({ amount: text }: { amount: string }) => {
    const amount = parseVndAmount(text);
    // Only the remove action may send null; a valid entry always parses.
    if (amount !== null) return perform(amount);
  };
  return (
    <Dialog.Root open={open} onOpenChange={changeOpen}>
      <Dialog.Trigger asChild>
        <Button variant="secondary">{title}</Button>
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
        <Dialog.Content
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            setFocus("amount");
          }}
          aria-describedby={undefined}
          className="fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-2rem)] w-[min(32rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 flex-col overflow-y-auto rounded-[var(--radius-surface)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-[var(--overlay-shadow)]"
        >
          <div className="flex items-start justify-between gap-3">
            <Dialog.Title className="text-xl font-bold">{title}</Dialog.Title>
            <Dialog.Close asChild>
              <Button aria-label={copy.close} variant="ghost">
                ×
              </Button>
            </Dialog.Close>
          </div>
          <form
            onSubmit={(event) => void handleSubmit(submit)(event)}
            noValidate
            className="mt-5 space-y-4"
          >
            <FormField
              id={fieldId}
              label={copy.amount}
              required
              hint={hint}
              error={errors.amount?.message}
            >
              {(props) => (
                <input
                  {...register("amount")}
                  {...props}
                  type="text"
                  inputMode="numeric"
                  autoComplete="off"
                  className="min-h-11 w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3 text-[var(--text)]"
                />
              )}
            </FormField>
            {parsed !== null && (
              <p className="text-sm font-semibold">
                {copy.amountPreview.replace(
                  "{amount}",
                  formatVnd(parsed, locale),
                )}
              </p>
            )}
            {failed && (
              <p role="alert" className="text-[var(--error)]">
                {copy.amountError}
              </p>
            )}
            <div className="flex flex-wrap justify-end gap-2">
              <Dialog.Close asChild>
                <Button>{copy.cancel}</Button>
              </Dialog.Close>
              {remove && initialAmount !== null && (
                <Button disabled={busy} onClick={() => void perform(null)}>
                  {remove.label}
                </Button>
              )}
              <Button
                type="submit"
                variant="primary"
                disabled={isSubmitting || busy}
              >
                {isSubmitting || busy ? copy.saving : copy.save}
              </Button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
