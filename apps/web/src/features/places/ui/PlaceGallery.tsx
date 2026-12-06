import { ChevronLeft, ChevronRight } from "lucide-react";
import { useEffect, useId, useState, type ReactNode } from "react";
import { formatMessage, type PlaceMessages } from "../locales/messages";
import { DEFAULT_PLACE_IMAGE_URL } from "../model/placePresentation";
import type { PlaceImage } from "../model/placeSchema";

export interface PlaceGalleryProps {
  images: readonly PlaceImage[];
  placeName: string;
  messages: PlaceMessages;
}

const SLIDE_INTERVAL_MS = 3000;

const imageClasses =
  "aspect-[4/3] w-full rounded-[var(--radius-surface)] bg-[var(--soft)] object-cover";

/** The default image stands in for a missing photo and carries no attribution. */
function DefaultFigure({ messages }: { messages: PlaceMessages }) {
  return (
    <figure className="space-y-1">
      <img
        src={DEFAULT_PLACE_IMAGE_URL}
        alt=""
        width={400}
        height={300}
        className={imageClasses}
      />
      <figcaption className="text-sm text-[var(--muted)]">
        {messages.defaultImageLabel}
      </figcaption>
    </figure>
  );
}

/**
 * One approved photo with its attribution. When the photo cannot load it
 * becomes the default image, and the attribution goes with it, because the
 * author and license belong to the photo that is no longer shown.
 */
function PhotoFigure({
  image,
  placeName,
  messages,
  priority,
  overlay,
}: {
  image: PlaceImage;
  placeName: string;
  messages: PlaceMessages;
  priority: boolean;
  overlay?: ReactNode;
}) {
  const [failed, setFailed] = useState(false);
  if (failed) return <DefaultFigure messages={messages} />;

  return (
    <figure className="space-y-1.5">
      <div className="relative">
        <img
          src={image.url}
          alt={placeName}
          width={400}
          height={300}
          loading={priority ? undefined : "lazy"}
          fetchPriority={priority ? "high" : undefined}
          onError={() => setFailed(true)}
          className={imageClasses}
        />
        {overlay}
      </div>
      <figcaption className="text-sm break-words text-[var(--muted)]">
        <span>{formatMessage(messages.photoBy, { author: image.author })}</span>{" "}
        ·{" "}
        {image.licenseUrl ? (
          <a href={image.licenseUrl} rel="noopener noreferrer">
            {image.license}
          </a>
        ) : (
          <span>{image.license}</span>
        )}{" "}
        ·{" "}
        <a href={image.sourcePageUrl} rel="noopener noreferrer">
          {messages.sourcePage}
        </a>
      </figcaption>
    </figure>
  );
}

/** Approved photos in a slideshow when multiple exist, or the default image. */
export function PlaceGallery({
  images,
  placeName,
  messages,
}: PlaceGalleryProps) {
  const headingId = useId();
  const [activeIndex, setActiveIndex] = useState(0);
  const [paused, setPaused] = useState(false);

  const count = images.length;
  const safeIndex = count > 0 ? activeIndex % count : 0;

  useEffect(() => {
    if (count <= 1 || paused) return;
    const timer = window.setInterval(() => {
      setActiveIndex((prev) => (prev + 1) % count);
    }, SLIDE_INTERVAL_MS);
    return () => window.clearInterval(timer);
  }, [count, paused]);

  const prev = () => setActiveIndex((i) => (i - 1 + count) % count);
  const next = () => setActiveIndex((i) => (i + 1) % count);

  return (
    <section
      aria-labelledby={headingId}
      onMouseEnter={() => setPaused(true)}
      onMouseLeave={() => setPaused(false)}
      onFocusCapture={() => setPaused(true)}
      onBlurCapture={() => setPaused(false)}
    >
      <h2 id={headingId} className="sr-only">
        {messages.photos}
      </h2>
      {count > 0 ? (
        <div className="space-y-2">
          <PhotoFigure
            key={`${safeIndex}-${images[safeIndex].url}`}
            image={images[safeIndex]}
            placeName={placeName}
            messages={messages}
            priority={safeIndex === 0}
            overlay={
              count > 1 ? (
                <>
                  <button
                    type="button"
                    aria-label="Previous photo"
                    onClick={prev}
                    className="absolute start-2 top-1/2 inline-flex h-10 w-10 -translate-y-1/2 cursor-pointer items-center justify-center rounded-full border border-[var(--line)] bg-[var(--surface)]/85 text-[var(--text)] shadow-sm backdrop-blur-xs transition-colors hover:bg-[var(--surface)]"
                  >
                    <ChevronLeft className="h-5 w-5" aria-hidden="true" />
                  </button>
                  <button
                    type="button"
                    aria-label="Next photo"
                    onClick={next}
                    className="absolute end-2 top-1/2 inline-flex h-10 w-10 -translate-y-1/2 cursor-pointer items-center justify-center rounded-full border border-[var(--line)] bg-[var(--surface)]/85 text-[var(--text)] shadow-sm backdrop-blur-xs transition-colors hover:bg-[var(--surface)]"
                  >
                    <ChevronRight className="h-5 w-5" aria-hidden="true" />
                  </button>
                </>
              ) : null
            }
          />
          {count > 1 ? (
            <div className="flex items-center justify-center gap-1.5">
              {images.map((_, index) => (
                <button
                  key={index}
                  type="button"
                  aria-label={`${messages.photos} ${index + 1}/${count}`}
                  aria-current={index === safeIndex ? "true" : undefined}
                  onClick={() => setActiveIndex(index)}
                  className="inline-flex min-h-6 min-w-6 cursor-pointer items-center justify-center rounded-full"
                >
                  <span
                    className={`h-2.5 rounded-full transition-all ${
                      index === safeIndex
                        ? "w-6 bg-[var(--route)]"
                        : "w-2.5 bg-[var(--line)] hover:bg-[var(--muted)]"
                    }`}
                  />
                </button>
              ))}
            </div>
          ) : null}
        </div>
      ) : (
        <DefaultFigure messages={messages} />
      )}
    </section>
  );
}
