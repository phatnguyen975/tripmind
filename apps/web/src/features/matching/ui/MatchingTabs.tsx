import { useRef, type KeyboardEvent } from "react";
import { useLocale } from "@/shared/i18n";
import { matchingMessages } from "../locales/messages";

export type MatchingTabId = "candidates" | "blocked";

export interface MatchingTabsProps {
  activeTab: MatchingTabId;
  onSelectTab: (tab: MatchingTabId) => void;
}

const TAB_ORDER: MatchingTabId[] = ["candidates", "blocked"];

export function MatchingTabs({ activeTab, onSelectTab }: MatchingTabsProps) {
  const { locale } = useLocale();
  const msg = matchingMessages[locale].tabs;
  const tabRefs = useRef<Record<MatchingTabId, HTMLButtonElement | null>>({
    candidates: null,
    blocked: null,
  });

  const handleKeyDown = (
    event: KeyboardEvent<HTMLButtonElement>,
    currentIndex: number,
  ) => {
    let nextIndex: number;
    if (event.key === "ArrowRight") {
      nextIndex = (currentIndex + 1) % TAB_ORDER.length;
    } else if (event.key === "ArrowLeft") {
      nextIndex = (currentIndex - 1 + TAB_ORDER.length) % TAB_ORDER.length;
    } else if (event.key === "Home") {
      nextIndex = 0;
    } else if (event.key === "End") {
      nextIndex = TAB_ORDER.length - 1;
    } else {
      return;
    }
    event.preventDefault();
    const nextTab = TAB_ORDER[nextIndex]!;
    onSelectTab(nextTab);
    tabRefs.current[nextTab]?.focus();
  };

  return (
    <div
      role="tablist"
      aria-label={msg.label}
      className="flex gap-1 border-b border-[var(--line)]/60"
    >
      {TAB_ORDER.map((tab, index) => {
        const selected = activeTab === tab;
        const label = tab === "candidates" ? msg.candidates : msg.blocked;
        return (
          <button
            key={tab}
            ref={(el) => {
              tabRefs.current[tab] = el;
            }}
            id={`matching-tab-${tab}`}
            type="button"
            role="tab"
            aria-selected={selected}
            aria-controls={`matching-panel-${tab}`}
            tabIndex={selected ? 0 : -1}
            onClick={() => onSelectTab(tab)}
            onKeyDown={(event) => handleKeyDown(event, index)}
            className={`min-h-[44px] cursor-pointer border-b-2 px-4 text-sm font-semibold transition-colors duration-[var(--motion)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus)] ${
              selected
                ? "border-[var(--route)] text-[var(--route)]"
                : "border-transparent text-[var(--muted)] hover:text-[var(--text)]"
            }`}
          >
            {label}
          </button>
        );
      })}
    </div>
  );
}
