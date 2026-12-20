import { X } from "lucide-react";
import { Popover } from "radix-ui";
import { useId, useRef, type ReactNode } from "react";
import { getAppEnv } from "@/app/config/env";
import { releaseRevisionMessages } from "@/app/locales/releaseRevisionMessages";
import { useSession } from "@/app/providers/SessionContext";
import { useReleaseRevision } from "@/features/release-revision";
import { useLocale } from "@/shared/i18n";
import { StatusChip, useMediaQuery, type StatusTone } from "@/shared/ui";

function Row({ term, children }: { term: string; children: ReactNode }) {
  return (
    <div className="grid gap-1">
      <dt className="text-xs font-semibold text-[var(--muted)]">{term}</dt>
      <dd className="m-0 break-all">{children}</dd>
    </div>
  );
}

/**
 * The footer's build label, with a popover that compares this web build's
 * revision with the backend's (FEAT-013, AC-019).
 */
export function ReleaseRevisionIndicator() {
  const { t, locale } = useLocale();
  const text = releaseRevisionMessages[locale];
  const { httpClient } = useSession();
  const { appRevision, appShortRevision, appBuiltAt } = getAppEnv();
  const { status, backend } = useReleaseRevision({
    client: httpClient,
    webRevision: appRevision,
  });
  const wide = useMediaQuery("(min-width: 40rem)");
  const titleId = useId();
  const triggerRef = useRef<HTMLButtonElement>(null);

  const parity: { label: string; tone: StatusTone } = {
    matched: { label: text.matched, tone: "success" as const },
    mismatch: { label: text.mismatch, tone: "error" as const },
    unavailable: { label: text.unavailable, tone: "pending" as const },
    loading: { label: t("common.loading"), tone: "neutral" as const },
  }[status ?? "loading"];
  const builtAt = backend ? backend.builtAt : appBuiltAt;

  return (
    <Popover.Root>
      <Popover.Trigger
        ref={triggerRef}
        className="inline-flex min-h-11 max-w-full min-w-11 cursor-pointer flex-wrap items-center justify-center gap-x-2 gap-y-1 rounded-[var(--radius-control)] border border-[var(--line)]/65 bg-[var(--bg)] px-2.5 py-1 text-[var(--text)]"
      >
        <span className="text-[var(--muted)]">{text.build}</span>{" "}
        <code className="font-mono">{appShortRevision}</code>
        {status === "mismatch" && (
          <>
            {" "}
            <StatusChip label={text.mismatchBadge} tone="error" />
          </>
        )}
      </Popover.Trigger>

      <Popover.Content
        side="top"
        align={wide ? "end" : "start"}
        sideOffset={8}
        collisionPadding={16}
        aria-labelledby={titleId}
        // A click outside would otherwise leave the focus where it landed.
        onCloseAutoFocus={(event) => {
          event.preventDefault();
          triggerRef.current?.focus();
        }}
        className="z-50 max-h-[var(--radix-popover-content-available-height)] w-[min(24rem,calc(100vw-2*var(--gutter)))] overflow-y-auto rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-4 text-[var(--text)] shadow-[var(--overlay-shadow)]"
      >
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h2
            id={titleId}
            className="m-0 min-w-0 grow basis-32 text-base font-bold break-words"
          >
            {text.title}
          </h2>
          <Popover.Close
            aria-label={text.close}
            className="ml-auto inline-flex size-11 shrink-0 cursor-pointer items-center justify-center rounded-[var(--radius-control)] hover:bg-[var(--soft)]"
          >
            <X size={20} aria-hidden="true" />
          </Popover.Close>
        </div>
        <dl className="m-0 grid gap-3">
          <Row term={text.parity}>
            <StatusChip label={parity.label} tone={parity.tone} />
          </Row>
          <Row term={text.webRevision}>
            <code className="font-mono text-xs">{appRevision}</code>
          </Row>
          <Row term={text.backendRevision}>
            <code className="font-mono text-xs">
              {backend?.revision ??
                (status === "unavailable"
                  ? text.backendUnreadable
                  : t("common.loading"))}
            </code>
          </Row>
          <Row term={text.builtAt}>
            <span className="font-mono">{builtAt ?? text.unbuilt}</span>
          </Row>
        </dl>
      </Popover.Content>
    </Popover.Root>
  );
}
