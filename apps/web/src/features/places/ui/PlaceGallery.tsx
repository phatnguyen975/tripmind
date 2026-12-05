import { useId, useState } from "react";
import { formatMessage, type PlaceMessages } from "../locales/messages";
import { DEFAULT_PLACE_IMAGE_URL } from "../model/placePresentation";
import type { PlaceImage } from "../model/placeSchema";

export interface PlaceGalleryProps {
  images: readonly PlaceImage[];
  placeName: string;
  messages: PlaceMessages;
}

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
}: {
  image: PlaceImage;
  placeName: string;
  messages: PlaceMessages;
  priority: boolean;
}) {
  const [failed, setFailed] = useState(false);
  if (failed) return <DefaultFigure messages={messages} />;

  return (
    <figure className="space-y-1">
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

/** Approved photos in their recorded order, or the default image. */
export function PlaceGallery({
  images,
  placeName,
  messages,
}: PlaceGalleryProps) {
  const headingId = useId();

  return (
    <section aria-labelledby={headingId}>
      <h2 id={headingId} className="sr-only">
        {messages.photos}
      </h2>
      <div
        className={`grid gap-3 ${images.length > 1 ? "min-[520px]:grid-cols-2" : ""}`}
      >
        {images.length > 0 ? (
          images.map((image, index) => (
            <PhotoFigure
              key={`${index}-${image.url}`}
              image={image}
              placeName={placeName}
              messages={messages}
              priority={index === 0}
            />
          ))
        ) : (
          <DefaultFigure messages={messages} />
        )}
      </div>
    </section>
  );
}
