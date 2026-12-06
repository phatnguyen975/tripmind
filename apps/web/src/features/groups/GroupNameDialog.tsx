import { zodResolver } from "@hookform/resolvers/zod";
import { Dialog } from "radix-ui";
import { useEffect, useRef, useState } from "react";
import { useForm, useWatch } from "react-hook-form";
import { z } from "zod";
import { ApiError } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, FormField } from "@/shared/ui";
import { groupMessages } from "./messages";

interface Props<T> {
  mode?: "create" | "rename";
  initialName?: string;
  isCurrent: () => boolean;
  onOpen?: () => void;
  onAttempt?: () => void;
  onSave: (name: string) => Promise<T>;
  onSuccess: (value: T, dialogStillOpen: boolean) => void;
  onDenied: () => void;
  onExpired: () => void;
  onCheck: () => void;
  onBackgroundFailure?: (shownInDialog: boolean) => void;
  onOrganizerRequired?: () => void;
  onNotFound?: () => void;
}

export function GroupNameDialog<T>({
  mode = "create",
  initialName = "",
  isCurrent,
  onOpen,
  onAttempt,
  onSave,
  onSuccess,
  onDenied,
  onExpired,
  onCheck,
  onBackgroundFailure,
  onOrganizerRequired,
  onNotFound,
}: Props<T>) {
  const { locale } = useLocale();
  const copy = groupMessages[locale];
  const [open, setOpen] = useState(false);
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
  const [failed, setFailed] = useState(false);
  const [backgroundFeedback, setBackgroundFeedback] = useState<string | null>(
    null,
  );
  const schema = z.object({
    name: z.string().refine((value) => {
      const length = Array.from(value.trim()).length;
      return length >= 1 && length <= 60;
    }, copy.nameInvalid),
  });
  const {
    register,
    handleSubmit,
    setError,
    setFocus,
    control,
    reset,
    formState: { errors, isSubmitting },
  } = useForm<{ name: string }>({
    resolver: zodResolver(schema),
    defaultValues: { name: initialName },
  });
  const name = useWatch({ control, name: "name" });
  const changeOpen = (next: boolean) => {
    generation.current++;
    openRef.current = next;
    setOpen(next);
    if (next) {
      onOpen?.();
      reset({ name: initialName });
      setFailed(false);
      setBackgroundFeedback(null);
    }
  };
  const submit = async ({ name: value }: { name: string }) => {
    if (pendingRef.current) return;
    pendingRef.current = true;
    onAttempt?.();
    setBackgroundFeedback(null);
    const currentGeneration = generation.current;
    setFailed(false);
    try {
      const result = await onSave(value.trim());
      if (!mountedRef.current || !isCurrent()) return;
      const dialogStillOpen =
        openRef.current && generation.current === currentGeneration;
      if (dialogStillOpen) changeOpen(false);
      else if (openRef.current)
        setBackgroundFeedback(mode === "create" ? copy.created : copy.renamed);
      onSuccess(result, dialogStillOpen);
    } catch (error) {
      if (!mountedRef.current || !isCurrent()) return;
      if (
        error instanceof ApiError &&
        error.status === 403 &&
        error.problem.type === "urn:tripmind:problem:access-denied"
      ) {
        changeOpen(false);
        onDenied();
        return;
      }
      if (error instanceof ApiError && error.status === 401) {
        changeOpen(false);
        onExpired();
        return;
      }
      if (
        error instanceof ApiError &&
        error.status === 403 &&
        error.problem.type === "urn:tripmind:problem:organizer-required" &&
        onOrganizerRequired
      ) {
        changeOpen(false);
        onOrganizerRequired();
        return;
      }
      if (error instanceof ApiError && error.status === 404 && onNotFound) {
        changeOpen(false);
        onNotFound();
        return;
      }
      if (!openRef.current || generation.current !== currentGeneration) {
        if (!(
          error instanceof ApiError &&
          error.status === 422 &&
          error.problem.type === "urn:tripmind:problem:invalid-input"
        )) {
          onBackgroundFailure?.(openRef.current);
          if (openRef.current) setFailed(true);
        }
        return;
      }
      if (
        error instanceof ApiError &&
        error.status === 422 &&
        error.problem.type === "urn:tripmind:problem:invalid-input" &&
        error.problem.errors?.some((item) => item.pointer === "/name")
      ) {
        setError("name", { message: copy.nameInvalid }, { shouldFocus: true });
        return;
      }
      setFailed(true);
    } finally {
      pendingRef.current = false;
    }
  };
  return (
    <Dialog.Root open={open} onOpenChange={changeOpen}>
      <Dialog.Trigger asChild>
        <Button variant={mode === "create" ? "primary" : "secondary"}>
          {mode === "create" ? copy.create : copy.rename}
        </Button>
      </Dialog.Trigger>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-50 bg-black/50" />
        <Dialog.Content
          onOpenAutoFocus={(event) => {
            event.preventDefault();
            setFocus("name");
          }}
          className="fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100dvh-2rem)] w-[min(32rem,calc(100vw-2rem))] -translate-x-1/2 -translate-y-1/2 flex-col overflow-y-auto rounded-[var(--radius-surface)] bg-[var(--surface)] p-6 text-[var(--text)] shadow-[var(--overlay-shadow)]"
        >
          <div className="flex items-start justify-between gap-3">
            <Dialog.Title className="text-xl font-bold">
              {mode === "create" ? copy.create : copy.rename}
            </Dialog.Title>
            <Dialog.Close asChild>
              <Button aria-label={copy.close} variant="ghost">
                ×
              </Button>
            </Dialog.Close>
          </div>
          <Dialog.Description className="mt-2 text-sm text-[var(--muted)]">
            {copy.nameHint}
          </Dialog.Description>
          <form
            onSubmit={(event) => void handleSubmit(submit)(event)}
            noValidate
            className="mt-5 space-y-4"
          >
            <FormField
              id="group-name"
              label={copy.nameLabel}
              required
              hint={`${copy.nameHint} ${Array.from(name.trim()).length}/60`}
              error={errors.name?.message}
            >
              {(props) => (
                <input
                  {...register("name")}
                  {...props}
                  className="min-h-11 w-full rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3 text-[var(--text)]"
                />
              )}
            </FormField>
            {backgroundFeedback && <p>{backgroundFeedback}</p>}
            {failed && (
              <div role="alert">
                <p>{mode === "create" ? copy.createError : copy.renameError}</p>
                {mode === "create" && (
                  <Button onClick={onCheck}>{copy.checkGroups}</Button>
                )}
              </div>
            )}
            <div className="flex flex-wrap justify-end gap-2">
              <Dialog.Close asChild>
                <Button>{copy.cancel}</Button>
              </Dialog.Close>
              <Button type="submit" variant="primary" disabled={isSubmitting}>
                {isSubmitting
                  ? copy.saving
                  : mode === "create"
                    ? copy.create
                    : copy.save}
              </Button>
            </div>
          </form>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
