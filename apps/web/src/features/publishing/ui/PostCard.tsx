import { MessageCircle } from "lucide-react";
import { useId, useState, type Ref } from "react";
import { Link } from "react-router";
import { formatDateTime, useLocale } from "@/shared/i18n";
import type { Post } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";
import { cardActionAttribute } from "../model/cardAction";
import { countText, formatCount } from "../model/counts";
import { RichText } from "./RichText";

const actionClass =
  "inline-flex min-h-11 min-w-11 items-center justify-center gap-2 rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3 font-semibold text-[var(--text)] no-underline hover:bg-[var(--soft)]";

function Avatar({ name, url }: { name: string; url: string | null }) {
  // A missing or broken picture falls back to the default avatar.
  const [failed, setFailed] = useState(false);
  if (url && !failed) {
    return (
      <img
        src={url}
        alt=""
        referrerPolicy="no-referrer"
        loading="lazy"
        onError={() => setFailed(true)}
        className="h-10 w-10 shrink-0 rounded-full border border-[var(--line)] object-cover"
      />
    );
  }
  return (
    <span
      aria-hidden="true"
      className="grid h-10 w-10 shrink-0 place-items-center rounded-full border border-[var(--line)] bg-[var(--route)] font-bold text-[var(--on-route)]"
    >
      {name.trim().charAt(0).toUpperCase()}
    </span>
  );
}

interface Props {
  post: Post;
  /** 2 on the feed, 1 on the post page, where the author name is the page heading. */
  headingLevel: 1 | 2;
  headingRef?: Ref<HTMLHeadingElement>;
}

/**
 * One post: its author, publication time, edited marker, content and
 * action row. The card is an article named by its author heading.
 */
export function PostCard({ post, headingLevel, headingRef }: Props) {
  const { locale } = useLocale();
  const copy = publishingMessages[locale];
  const headingId = useId();
  const name = post.author.displayName;
  const Heading = headingLevel === 1 ? "h1" : "h2";

  return (
    <article
      aria-labelledby={headingId}
      className="min-w-0 space-y-4 rounded-[var(--radius-surface)] border border-[var(--line)]/40 bg-[var(--surface)] p-5"
    >
      <div className="flex items-start gap-3">
        <Avatar name={name} url={post.author.avatarUrl} />
        <div className="min-w-0">
          <Heading
            id={headingId}
            ref={headingRef}
            tabIndex={headingRef ? -1 : undefined}
            className="text-base font-bold break-words"
          >
            {name}
          </Heading>
          <p className="text-sm text-[var(--muted)]">
            <time dateTime={post.publishedAt}>
              {formatDateTime(post.publishedAt, locale)}
            </time>
            {post.editedAt !== null && (
              <>
                {" · "}
                <span>
                  {copy.edited.replace(
                    "{time}",
                    formatDateTime(post.editedAt, locale),
                  )}
                </span>
              </>
            )}
          </p>
        </div>
      </div>

      <RichText content={post.content} cardHeadingLevel={headingLevel} />

      <div className="flex flex-wrap items-center gap-2">
        <Link
          to={`/moments/${encodeURIComponent(post.postId)}`}
          aria-label={countText(copy.commentLabel, post.commentCount, locale, {
            name,
          })}
          {...{ [cardActionAttribute]: "" }}
          className={actionClass}
        >
          <MessageCircle size={20} aria-hidden="true" />
          <span>{formatCount(post.commentCount, locale)}</span>
        </Link>
      </div>
    </article>
  );
}
