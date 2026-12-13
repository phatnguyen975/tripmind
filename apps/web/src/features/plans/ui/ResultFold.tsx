import {
  useId,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { useLocale } from "@/shared/i18n";
import { Button } from "@/shared/ui";
import { plansMessages } from "../locales/messages";

interface Props {
  /** A result is shown in place of the proposal. */
  folded: boolean;
  /** The run lets the creator change the selection again. */
  reselectable: boolean;
  /** Takes focus when the content folds away with no control to hold it. */
  fallbackFocus: RefObject<HTMLElement | null>;
  children: ReactNode;
}

/**
 * Keeps the proposal mounted beside a finished result, out of the way until
 * the creator asks to reselect.
 */
export function ResultFold({
  folded,
  reselectable,
  fallbackFocus,
  children,
}: Props) {
  const { locale } = useLocale();
  const [open, setOpen] = useState(false);
  const contentId = useId();
  const content = useRef<HTMLDivElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  // The next finished result folds the proposal again.
  if (!folded && open) setOpen(false);
  const hidden = folded && !(open && reselectable);

  useLayoutEffect(() => {
    if (hidden && content.current!.contains(document.activeElement)) {
      (toggle.current ?? fallbackFocus.current)?.focus();
    }
  }, [hidden, fallbackFocus]);

  return (
    <div className="space-y-4">
      {folded && reselectable && (
        <Button
          ref={toggle}
          aria-expanded={open}
          aria-controls={contentId}
          onClick={() => setOpen(!open)}
        >
          {plansMessages[locale].proposalReopen}
        </Button>
      )}
      <div id={contentId} ref={content} hidden={hidden}>
        {children}
      </div>
    </div>
  );
}
