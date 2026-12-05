import { lazy, Suspense } from "react";
import { useLocale } from "@/shared/i18n";
import { Spinner } from "@/shared/ui";
import { getPlaceMessages } from "../locales/messages";
import type { PlaceDetailsPageProps } from "./PlaceDetailsPage";

// The details page, its map and their messages load when a place is opened,
// so the entry chunk of every other route does not carry them.
const PlaceDetailsPage = lazy(() =>
  import("./PlaceDetailsPage").then((module) => ({
    default: module.PlaceDetailsPage,
  })),
);

/** Place details, loaded on demand. Shows the loading state of the page itself meanwhile. */
export function PlaceDetailsEntry(props: PlaceDetailsPageProps) {
  const { locale } = useLocale();
  const messages = getPlaceMessages(locale);
  return (
    <Suspense
      fallback={
        <div className="mx-auto w-full max-w-[94rem] flex-1 self-start">
          <p role="status">
            <Spinner label={messages.detailsLoading} />
          </p>
        </div>
      }
    >
      <PlaceDetailsPage {...props} />
    </Suspense>
  );
}
