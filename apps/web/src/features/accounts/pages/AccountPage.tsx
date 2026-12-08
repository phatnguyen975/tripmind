import { useEffect, useRef, useState, type KeyboardEvent } from "react";
import type { HttpClient, SessionAccount } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import { Button, Panel, Spinner, StatusChip } from "@/shared/ui";
import { useSignOutMutation } from "../api/accountsApi";
import { InterestsPanel } from "../components/InterestsPanel";
import { getAccountMessages } from "../locales/messages";

export interface AccountPageProps {
  account: SessionAccount;
  httpClient: HttpClient;
  onSignedOut: () => void;
  welcomeBanner?: string;
}

type AccountTabId = "account" | "interests";

export function AccountPage({
  account,
  httpClient,
  onSignedOut,
  welcomeBanner,
}: AccountPageProps) {
  const { locale } = useLocale();
  const msg = getAccountMessages(locale);
  const [activeTab, setActiveTab] = useState<AccountTabId>("account");
  const tabRefs = useRef<Array<HTMLButtonElement | null>>([]);

  useEffect(() => {
    document.title = `${msg.accountTitle} · TripMind`;
  }, [msg.accountTitle]);

  const signOutMutation = useSignOutMutation(httpClient, onSignedOut);

  const tabs: readonly { id: AccountTabId; label: string }[] =
    account.role === "member"
      ? [
          { id: "account", label: msg.accountInfoTab },
          { id: "interests", label: msg.interestsTab },
        ]
      : [{ id: "account", label: msg.accountInfoTab }];

  const handleTabKeyDown = (
    event: KeyboardEvent<HTMLButtonElement>,
    index: number,
  ) => {
    if (tabs.length <= 1) return;
    let nextIndex: number;
    if (event.key === "ArrowDown") {
      nextIndex = (index + 1) % tabs.length;
    } else if (event.key === "ArrowUp") {
      nextIndex = (index - 1 + tabs.length) % tabs.length;
    } else if (event.key === "Home") {
      nextIndex = 0;
    } else if (event.key === "End") {
      nextIndex = tabs.length - 1;
    } else {
      return;
    }
    event.preventDefault();
    setActiveTab(tabs[nextIndex].id);
    tabRefs.current[nextIndex]?.focus();
  };

  const initial = account.displayName.trim().charAt(0).toUpperCase() || "T";

  return (
    <section className="space-y-6">
      <div className="space-y-1">
        <h1
          id="screen-title"
          tabIndex={-1}
          className="text-[var(--font-title)] leading-tight font-bold tracking-tight text-[var(--text)]"
        >
          {msg.accountTitle}
        </h1>
        <p className="text-[var(--muted)]">{msg.accountIntro}</p>
      </div>

      {welcomeBanner ? (
        <div
          role="status"
          className="rounded-[var(--radius-md)] border border-[var(--success)] bg-[var(--surface)] px-4 py-3 text-sm font-medium text-[var(--success)]"
        >
          {welcomeBanner}
        </div>
      ) : null}

      <div className="grid items-start gap-6 md:grid-cols-[14rem_minmax(0,1fr)]">
        <div
          role="tablist"
          aria-label={msg.accountSections}
          aria-orientation="vertical"
          className="flex flex-row gap-2 overflow-x-auto md:flex-col"
        >
          {tabs.map((tab, index) => {
            const selected = activeTab === tab.id;
            return (
              <button
                key={tab.id}
                ref={(el) => {
                  tabRefs.current[index] = el;
                }}
                type="button"
                role="tab"
                id={`tab-${tab.id}`}
                aria-selected={selected}
                aria-controls={`panel-${tab.id}`}
                tabIndex={selected ? 0 : -1}
                onClick={() => setActiveTab(tab.id)}
                onKeyDown={(e) => handleTabKeyDown(e, index)}
                className={`min-h-[44px] cursor-pointer rounded-[var(--radius-control)] border px-3.5 py-2 text-start text-sm font-semibold transition-colors duration-[var(--motion)] ${
                  selected
                    ? "border-[var(--route)] bg-[var(--soft)] text-[var(--route)]"
                    : "border-transparent bg-transparent text-[var(--text)] hover:bg-[var(--soft)]"
                }`}
              >
                {tab.label}
              </button>
            );
          })}
        </div>

        <Panel
          role="tabpanel"
          id="panel-account"
          aria-labelledby="tab-account"
          hidden={activeTab !== "account"}
          className="space-y-6"
        >
          <div className="flex flex-wrap items-center gap-4">
            {account.avatarUrl ? (
              <img
                src={account.avatarUrl}
                alt={account.displayName}
                className="h-14 w-14 rounded-full border border-[var(--line)] object-cover"
              />
            ) : (
              <div
                aria-hidden="true"
                className="grid h-14 w-14 place-items-center rounded-full bg-[var(--route)] text-xl font-bold text-[var(--on-route)]"
              >
                {initial}
              </div>
            )}

            <div className="space-y-1">
              <p className="text-lg font-bold text-[var(--text)]">
                {account.displayName}
              </p>
              <StatusChip label={msg.roles[account.role]} tone="neutral" />
            </div>
          </div>

          <dl className="grid gap-4 border-t border-[var(--line)]/40 pt-4 sm:grid-cols-2">
            <div>
              <dt className="text-sm font-semibold text-[var(--muted)]">
                {msg.displayNameLabel}
              </dt>
              <dd className="mt-1 font-medium text-[var(--text)]">
                {account.displayName}
              </dd>
            </div>
            <div>
              <dt className="text-sm font-semibold text-[var(--muted)]">
                {msg.roleLabel}
              </dt>
              <dd className="mt-1 font-medium text-[var(--text)]">
                {msg.roles[account.role]}
              </dd>
            </div>
          </dl>

          <div className="border-t border-[var(--line)]/40 pt-4">
            <Button
              variant="destructive"
              disabled={signOutMutation.isPending}
              onClick={() => signOutMutation.mutate()}
            >
              {signOutMutation.isPending ? (
                <Spinner label={msg.signingOut} />
              ) : (
                msg.signOutButton
              )}
            </Button>
          </div>
        </Panel>

        {account.role === "member" ? (
          <Panel
            role="tabpanel"
            id="panel-interests"
            aria-labelledby="tab-interests"
            hidden={activeTab !== "interests"}
          >
            <InterestsPanel accountId={account.id} httpClient={httpClient} />
          </Panel>
        ) : null}
      </div>
    </section>
  );
}
