import { Check, Copy, X } from "lucide-react";
import { Popover } from "radix-ui";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { getAppEnv } from "@/app/config/env";
import { releaseRevisionMessages } from "@/app/locales/releaseRevisionMessages";
import { useSession } from "@/app/providers/SessionContext";
import {
  useReleaseRevision,
  type ReleaseParity,
  type ReleaseRevision,
} from "@/features/release-revision";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  LiveAnnouncer,
  StatusChip,
  useMediaQuery,
  type Announcement,
  type StatusTone,
} from "@/shared/ui";

function Row({ term, children }: { term: string; children: ReactNode }) {
  return (
    <div className="grid gap-1">
      <dt className="text-sm font-semibold text-[var(--muted)]">{term}</dt>
      <dd className="m-0 break-all">{children}</dd>
    </div>
  );
}

/** A full revision with a compact icon button that copies it, if available. */
function Revision({
  shown,
  buttonLabel,
  term,
  copied = false,
  onCopy,
}: {
  shown: string;
  buttonLabel: string;
  term: string;
  copied?: boolean;
  onCopy: (() => void) | undefined;
}) {
  return (
    <div className="flex items-center justify-between gap-1.5 rounded-[var(--radius-control)] bg-[var(--bg)] py-0 pr-0.5 pl-2.5">
      <code className="min-w-0 grow font-mono text-sm break-all text-[var(--text)]">
        {shown}
      </code>
      <button
        type="button"
        // Both icon buttons read "Copy" / "Copied"; include the term in the name.
        aria-label={`${buttonLabel} ${term}`}
        title={buttonLabel}
        disabled={!onCopy}
        onClick={onCopy}
        className="inline-flex size-11 shrink-0 cursor-pointer items-center justify-center rounded-full border-0 bg-transparent text-[var(--muted)] transition-colors duration-[var(--motion)] hover:bg-[var(--soft)] hover:text-[var(--text)] disabled:cursor-not-allowed disabled:opacity-45"
      >
        {copied ? (
          <Check
            size={18}
            aria-hidden="true"
            className="text-[var(--success)]"
          />
        ) : (
          <Copy size={18} aria-hidden="true" />
        )}
      </button>
    </div>
  );
}

/**
 * The popover's body. It unmounts on close, so no confirmation or
 * announcement is left over for the next opening.
 */
function RevisionDetails({ status, backend, recheck }: ReleaseRevision) {
  const { t, locale } = useLocale();
  const text = releaseRevisionMessages[locale];
  const { apiVersion, appRevision, appBuiltAt } = getAppEnv();
  const [copied, setCopied] = useState<{ revision: "web" | "backend" }>();
  const [announcement, setAnnouncement] = useState<Announcement | null>(null);

  useEffect(() => {
    if (!copied) return;
    const timer = window.setTimeout(() => setCopied(undefined), 1500);
    return () => window.clearTimeout(timer);
  }, [copied]);

  const announce = (message: string) =>
    setAnnouncement((last) => ({ id: (last?.id ?? 0) + 1, message }));

  const copy = async (revision: "web" | "backend", sha: string) => {
    try {
      await navigator.clipboard.writeText(sha);
    } catch {
      // The revision stays on screen to be selected; nothing was copied.
      return;
    }
    setCopied({ revision });
    announce(text.copiedAnnouncement);
  };

  const parityOf = (value: ReleaseParity | null) =>
    (
      ({
        matched: { label: text.matched, tone: "success" },
        mismatch: { label: text.mismatch, tone: "error" },
        unavailable: { label: text.unavailable, tone: "pending" },
        loading: { label: t("common.loading"), tone: "neutral" },
      }) satisfies Record<string, { label: string; tone: StatusTone }>
    )[value ?? "loading"];
  const parity = parityOf(status);
  // The host gives the backend no build time. The web's own time stands in for
  // it, except when the two are different builds.
  const builtAt =
    backend?.builtAt ??
    (backend && backend.revision !== appRevision ? null : appBuiltAt);

  const checkAgain = async () => {
    const found = await recheck();
    if (found) {
      announce(`${text.recheckedAnnouncement} ${parityOf(found).label}`);
    }
  };

  const apiVersionLabel =
    backend && backend.apiVersion !== apiVersion
      ? `${apiVersion} (web) · ${backend.apiVersion} (API)`
      : apiVersion;

  return (
    <>
      <div className="grid gap-3.5">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <dl className="m-0 grid gap-1">
            <dt className="text-sm font-semibold text-[var(--muted)]">
              {text.parity}
            </dt>
            <dd className="m-0 break-all">
              <StatusChip label={parity.label} tone={parity.tone} />
            </dd>
          </dl>
          <dl className="m-0 grid gap-1 text-right">
            <dt className="text-sm font-semibold text-[var(--muted)]">
              {text.apiVersion}
            </dt>
            <dd className="m-0 break-all">
              <code className="font-mono text-sm text-[var(--text)]">
                {apiVersionLabel}
              </code>
            </dd>
          </dl>
        </div>
        <dl className="m-0 grid gap-3.5">
          <Row term={text.webRevision}>
            <Revision
              shown={appRevision}
              term={text.webRevision}
              copied={copied?.revision === "web"}
              buttonLabel={copied?.revision === "web" ? text.copied : text.copy}
              onCopy={() => void copy("web", appRevision)}
            />
          </Row>
          <Row term={text.backendRevision}>
            <Revision
              shown={
                backend?.revision ??
                (status === "unavailable"
                  ? text.backendUnreadable
                  : t("common.loading"))
              }
              term={text.backendRevision}
              copied={copied?.revision === "backend"}
              buttonLabel={
                copied?.revision === "backend" ? text.copied : text.copy
              }
              onCopy={
                backend
                  ? () => void copy("backend", backend.revision)
                  : undefined
              }
            />
          </Row>
          <Row term={text.builtAt}>
            <span className="font-mono text-sm text-[var(--text)]">
              {builtAt ?? text.unbuilt}
            </span>
          </Row>
        </dl>
      </div>
      <div className="mt-4 border-t border-[var(--line)]/40 pt-3">
        <Button className="w-full text-sm" onClick={() => void checkAgain()}>
          {text.recheck}
        </Button>
      </div>
      <LiveAnnouncer announcement={announcement} />
    </>
  );
}

/**
 * The footer's build label, with a popover that compares this web build's
 * revision with the backend's (FEAT-013, AC-019).
 */
export function ReleaseRevisionIndicator() {
  const { locale } = useLocale();
  const text = releaseRevisionMessages[locale];
  const { httpClient } = useSession();
  const { apiVersion, appShortRevision } = getAppEnv();
  const { status, backend, recheck } = useReleaseRevision({
    client: httpClient,
    webApiVersion: apiVersion,
  });
  const wide = useMediaQuery("(min-width: 40rem)");
  const titleId = useId();
  const triggerRef = useRef<HTMLButtonElement>(null);

  return (
    <Popover.Root>
      <Popover.Trigger
        ref={triggerRef}
        className="inline-flex min-h-11 max-w-full min-w-11 cursor-pointer flex-wrap items-center justify-center gap-x-1.5 gap-y-1 rounded-[var(--radius-control)] border-0 bg-transparent px-1 leading-none font-semibold text-[var(--route)] hover:opacity-80"
      >
        <span className="inline-flex items-center underline underline-offset-4">
          {text.build}
        </span>{" "}
        <code className="inline-flex items-center rounded bg-[var(--soft)] px-1.5 py-1 font-mono text-xs leading-none font-semibold text-[var(--text)] no-underline">
          {appShortRevision}
        </code>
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
        className="z-50 max-h-[var(--radix-popover-content-available-height)] w-[min(22rem,calc(100vw-2*var(--gutter)))] overflow-y-auto rounded-[var(--radius-surface)] border border-[var(--line)] bg-[var(--surface)] p-4 text-[var(--text)] shadow-[var(--overlay-shadow)]"
      >
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2 border-b border-[var(--line)]/40 pb-3">
          <h2
            id={titleId}
            className="m-0 min-w-0 grow basis-32 text-base font-bold break-words"
          >
            {text.title}
          </h2>
          <Popover.Close
            aria-label={text.close}
            className="ml-auto inline-flex size-11 shrink-0 cursor-pointer items-center justify-center rounded-full border-0 bg-transparent text-[var(--muted)] transition-colors duration-[var(--motion)] hover:bg-[var(--soft)] hover:text-[var(--text)]"
          >
            <X size={20} aria-hidden="true" />
          </Popover.Close>
        </div>
        <RevisionDetails status={status} backend={backend} recheck={recheck} />
      </Popover.Content>
    </Popover.Root>
  );
}
