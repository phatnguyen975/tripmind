import { Suspense, useState } from "react";
import { useLocale } from "@/shared/i18n";
import { Spinner } from "@/shared/ui";
import { getPlaceMessages } from "../locales/messages";
import { LoadBoundary } from "../ui/LoadBoundary";
import { PlaceLoadNotice } from "../ui/PlaceLoadNotice";
import { createReloadableLazy } from "../ui/reloadableLazy";
import type { PlaceDetailsPageProps } from "./PlaceDetailsPage";

// The details page, its map and their messages load when a place is opened,
// so the entry chunk of every other route does not carry them.
const acquirePage = createReloadableLazy<PlaceDetailsPageProps>(
  () => import("./PlaceDetailsPage"),
);

/**
 * Place details, loaded on demand. Shows the loading state of the page itself
 * meanwhile, and a notice with a reload action when its code cannot be loaded.
 */
export function PlaceDetailsEntry(props: PlaceDetailsPageProps) {
  const { locale } = useLocale();
  const messages = getPlaceMessages(locale);
  // Reloading starts the boundary again with a page component that loads its
  // code again. The first use after a failed load gets such a component too.
  const [{ Page, attempt }, setLoad] = useState(() => ({
    Page: acquirePage(),
    attempt: 0,
  }));
  const reload = () => {
    const next = acquirePage();
    setLoad((load) => ({ Page: next, attempt: load.attempt + 1 }));
  };
  return (
    <LoadBoundary
      key={attempt}
      fallback={<PlaceLoadNotice messages={messages} onReload={reload} />}
    >
      <Suspense
        fallback={
          <div className="mx-auto w-full max-w-[94rem] flex-1 self-start">
            <p role="status">
              <Spinner label={messages.detailsLoading} />
            </p>
          </div>
        }
      >
        <Page {...props} />
      </Suspense>
    </LoadBoundary>
  );
}
