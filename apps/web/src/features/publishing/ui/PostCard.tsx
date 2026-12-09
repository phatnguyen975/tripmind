import { Heart, MessageCircle } from "lucide-react";
import { useId, useState, type Ref } from "react";
import { Link } from "react-router";
import { formatDateTime, useLocale } from "@/shared/i18n";
import { Button, Tooltip } from "@/shared/ui";
import type { Post } from "../api/publishingSchemas";
import { publishingMessages } from "../locales/messages";
import { cardActionAttribute } from "../model/cardAction";
import { countText, formatCount } from "../model/counts";
import type { PostActions } from "../model/postActions";
import { useLike } from "../model/useLike";
import { RichText } from "./RichText";

const actionClass =
  "inline-flex min-h-11 min-w-11 cursor-pointer items-center justify-center gap-2 rounded-[var(--radius-control)] border px-3 font-semibold no-underline";
const restingClass =
  "border-[var(--line)] bg-[var(--surface)] text-[var(--text)] hover:bg-[var(--soft)]";
// A liked post keeps a light surface with the action color, so its count
// keeps its contrast in both themes.
const likedClass =
  "border-[var(--action)] bg-[var(--soft)] text-[var(--action)]";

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
  actions: PostActions;
  /**
   * On the post page, the comment button goes to the comments on the page
   * instead of opening the post.
   */
  onComment?: () => void;
}

/**
 * One post: its author, publication time, edited marker, content and
 * action row. The card is an article named by its author heading.
 */
export function PostCard({
  post,
  headingLevel,
  headingRef,
  actions,
  onComment,
}: Props) {
  const { locale } = useLocale();
  const copy = publishingMessages[locale];
  const headingId = useId();
  const name = post.author.displayName;
  const Heading = headingLevel === 1 ? "h1" : "h2";
  const {
    button: likeButton,
    retryButton,
    pressed,
    busy,
    notice,
    toggle,
  } = useLike(post, actions);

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
        <Tooltip label={copy.like}>
          <button
            ref={likeButton}
            type="button"
            aria-pressed={pressed}
            aria-label={countText(copy.likeLabel, post.likeCount, locale, {
              name,
            })}
            // Inert while a change is sent, without losing focus.
            aria-disabled={busy || undefined}
            onClick={toggle}
            {...{ [cardActionAttribute]: "" }}
            className={`${actionClass} ${pressed ? likedClass : restingClass}`}
          >
            <Heart
              size={20}
              aria-hidden="true"
              fill={pressed ? "currentColor" : "none"}
            />
            <span>{formatCount(post.likeCount, locale)}</span>
          </button>
        </Tooltip>
        <Tooltip label={copy.comment}>
          {onComment ? (
            <button
              type="button"
              aria-label={countText(copy.toComments, post.commentCount, locale)}
              onClick={onComment}
              className={`${actionClass} ${restingClass}`}
            >
              <MessageCircle size={20} aria-hidden="true" />
              <span>{formatCount(post.commentCount, locale)}</span>
            </button>
          ) : (
            <Link
              to={`/moments/${encodeURIComponent(post.postId)}`}
              aria-label={countText(
                copy.commentLabel,
                post.commentCount,
                locale,
                { name },
              )}
              className={`${actionClass} ${restingClass}`}
            >
              <MessageCircle size={20} aria-hidden="true" />
              <span>{formatCount(post.commentCount, locale)}</span>
            </Link>
          )}
        </Tooltip>
      </div>

      {notice && (
        <div
          role="alert"
          className="flex flex-wrap items-center gap-3 font-medium text-[var(--error)]"
        >
          <p>
            {notice.kind === "failed" ? copy.actionFailed : copy.ineligible}
          </p>
          {notice.kind === "failed" && (
            <Button ref={retryButton} onClick={notice.retry}>
              {copy.tryAgain}
            </Button>
          )}
        </div>
      )}
    </article>
  );
}
