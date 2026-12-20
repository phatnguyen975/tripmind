import { X } from "lucide-react";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { Link } from "react-router";
import { ApiError, type HttpClient } from "@/shared/api";
import { useLocale } from "@/shared/i18n";
import {
  Button,
  FeedbackBanner,
  FormField,
  inputBaseClasses,
  Spinner,
} from "@/shared/ui";
import {
  useMyInterestsQuery,
  useReplaceMyInterestsMutation,
} from "../api/accountsApi";
import { getAccountMessages } from "../locales/messages";
import {
  addInterestTag,
  areInterestTagsEqual,
  MAX_INTEREST_TAGS,
  type InterestTagError,
} from "../model/interestSchema";

export interface InterestsPanelProps {
  accountId: string;
  httpClient: HttpClient;
}

/**
 * Private interest editor for the member account destination. Draft changes
 * stay local until the member saves a complete replacement list.
 */
export function InterestsPanel({ accountId, httpClient }: InterestsPanelProps) {
  const { locale } = useLocale();
  const msg = getAccountMessages(locale);
  const matchingMsg =
    locale === "vi"
      ? {
          message:
            "Thẻ sở thích được dùng để bật tính năng tìm bạn đồng hành. Nếu xóa hết thẻ, việc chấm điểm ứng viên sẽ tạm dừng.",
          link: "Mở Bạn đồng hành",
        }
      : {
          message:
            "Interest tags power companion matching. Clearing all tags pauses candidate scoring.",
          link: "Open Companions",
        };
  const interestsQuery = useMyInterestsQuery(httpClient, accountId);
  const [draft, setDraft] = useState<string[] | null>(null);
  const [tagInput, setTagInput] = useState("");
  const [tagError, setTagError] = useState<string | null>(null);
  const [saveError, setSaveError] = useState<string | null>(null);
  const [retrySave, setRetrySave] = useState(false);
  const [saved, setSaved] = useState(false);
  const tagInputRef = useRef<HTMLInputElement>(null);
  const submittingRef = useRef(false);
  const draftRef = useRef<string[] | null>(null);

  useEffect(() => {
    draftRef.current = draft;
  }, [draft]);

  const savedTags = interestsQuery.data?.interestTags ?? [];
  const tags = draft ?? savedTags;
  const dirty = draft !== null && !areInterestTagsEqual(draft, savedTags);
  const limitReached = tags.length >= MAX_INTEREST_TAGS;

  const saveMutation = useReplaceMyInterestsMutation(httpClient, accountId);

  const clearStatus = () => {
    setTagError(null);
    setSaveError(null);
    setRetrySave(false);
    setSaved(false);
  };

  const handleAdd = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    clearStatus();
    const result = addInterestTag(tags, tagInput);
    if ("error" in result) {
      setTagError(tagErrorMessage(result.error, msg));
      tagInputRef.current?.focus();
      return;
    }
    setDraft(result.tags);
    setTagInput("");
  };

  const handleRemove = (tag: string) => {
    clearStatus();
    setDraft(tags.filter((value) => value !== tag));
  };

  const handleDiscard = () => {
    clearStatus();
    setDraft(null);
    setTagInput("");
  };

  const handleSave = async () => {
    if (!dirty || submittingRef.current) return;
    const submitted = tags;
    submittingRef.current = true;
    setTagError(null);
    setSaveError(null);
    setRetrySave(false);
    setSaved(false);
    try {
      await saveMutation.mutateAsync(submitted);
      const latestDraft = draftRef.current;
      if (
        latestDraft !== null &&
        areInterestTagsEqual(latestDraft, submitted)
      ) {
        setDraft(null);
        setSaved(true);
      }
    } catch (error) {
      if (error instanceof ApiError) {
        if (error.status === 401 || error.status === 403) {
          setSaveError(msg.interestAccessDenied);
          return;
        }
        if (error.status === 422) {
          const fieldError = error.problem.errors?.find(
            (problem) =>
              problem.pointer === "/interestTags" ||
              problem.pointer.startsWith("/interestTags/"),
          );
          if (fieldError) {
            setTagError(fieldError.message);
            tagInputRef.current?.focus();
            return;
          }
          setSaveError(msg.interestValidationError);
          return;
        }
      }
      setSaveError(msg.interestServiceError);
      setRetrySave(true);
    } finally {
      submittingRef.current = false;
    }
  };

  const accessDenied =
    interestsQuery.error instanceof ApiError &&
    (interestsQuery.error.status === 401 ||
      interestsQuery.error.status === 403);

  return (
    <div className="space-y-5">
      <div className="space-y-1">
        <h2 className="text-lg font-bold text-[var(--text)]">
          {msg.interestsHeading}
        </h2>
        <p className="text-sm text-[var(--muted)]">{msg.interestsIntro}</p>
      </div>

      <FeedbackBanner
        tone="info"
        message={matchingMsg.message}
        action={
          <Link
            to="/companions"
            className="inline-flex min-h-[44px] min-w-[44px] items-center justify-center rounded-[var(--radius-control)] border border-[var(--line)] bg-[var(--surface)] px-3.5 py-2 font-semibold text-[var(--text)] no-underline hover:bg-[var(--soft)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus)]"
          >
            {matchingMsg.link}
          </Link>
        }
      />

      {interestsQuery.isPending ? (
        <FeedbackBanner tone="loading" message={msg.interestsLoading} />
      ) : null}

      {interestsQuery.isError && accessDenied ? (
        <FeedbackBanner tone="error" message={msg.interestAccessDenied} />
      ) : null}

      {interestsQuery.isError && !accessDenied ? (
        <FeedbackBanner
          tone="error"
          message={msg.interestServiceError}
          action={
            <Button
              type="button"
              variant="secondary"
              onClick={() => void interestsQuery.refetch()}
            >
              {msg.interestsRetry}
            </Button>
          }
        />
      ) : null}

      {interestsQuery.isSuccess ? (
        <>
          {tags.length === 0 ? (
            <p className="text-sm text-[var(--muted)]">{msg.interestsEmpty}</p>
          ) : (
            <ul
              aria-label={msg.interestsHeading}
              className="flex flex-wrap gap-2"
            >
              {tags.map((tag) => (
                <li
                  key={tag}
                  className="inline-flex min-h-[44px] items-center gap-1 rounded-full border border-[var(--line)] bg-[var(--soft)] ps-3 text-sm font-medium text-[var(--text)]"
                >
                  <span className="max-w-[16rem] break-words">{tag}</span>
                  <button
                    type="button"
                    aria-label={`${msg.interestRemove} ${tag}`}
                    onClick={() => handleRemove(tag)}
                    className="grid h-11 w-11 shrink-0 cursor-pointer place-items-center rounded-full text-[var(--muted)] transition-colors duration-[var(--motion)] hover:bg-[var(--surface)] hover:text-[var(--text)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--focus)]"
                  >
                    <X aria-hidden="true" size={18} />
                  </button>
                </li>
              ))}
            </ul>
          )}

          <form
            onSubmit={handleAdd}
            noValidate
            className="flex flex-wrap items-end gap-2"
          >
            <div className="min-w-[12rem] flex-1">
              <FormField
                id="interest-tag"
                label={msg.interestTagLabel}
                hint={limitReached ? msg.interestLimit : undefined}
                error={tagError ?? undefined}
              >
                {(controlProps) => (
                  <input
                    {...controlProps}
                    ref={tagInputRef}
                    type="text"
                    autoComplete="off"
                    placeholder={msg.interestTagPlaceholder}
                    value={tagInput}
                    onChange={(event) => setTagInput(event.target.value)}
                    className={inputBaseClasses}
                  />
                )}
              </FormField>
            </div>
            <Button type="submit" variant="secondary">
              {msg.interestTagAdd}
            </Button>
          </form>

          <div className="flex flex-wrap items-center gap-2 border-t border-[var(--line)]/40 pt-4">
            <Button
              type="button"
              variant="primary"
              disabled={!dirty || saveMutation.isPending}
              onClick={() => void handleSave()}
            >
              {saveMutation.isPending ? (
                <Spinner label={msg.interestsSaving} />
              ) : (
                msg.interestsSave
              )}
            </Button>
            <Button
              type="button"
              variant="secondary"
              disabled={!dirty || saveMutation.isPending}
              onClick={handleDiscard}
            >
              {msg.interestsDiscard}
            </Button>
            {dirty ? (
              <p
                role="status"
                className="text-sm font-medium text-[var(--muted)]"
              >
                {msg.interestsUnsaved}
              </p>
            ) : null}
          </div>

          {saved ? (
            <FeedbackBanner tone="success" message={msg.interestsSaved} />
          ) : null}

          {saveError ? (
            <FeedbackBanner
              tone="error"
              message={saveError}
              action={
                retrySave ? (
                  <Button
                    type="button"
                    variant="secondary"
                    disabled={saveMutation.isPending}
                    onClick={() => void handleSave()}
                  >
                    {msg.interestsRetry}
                  </Button>
                ) : undefined
              }
            />
          ) : null}
        </>
      ) : null}
    </div>
  );
}

function tagErrorMessage(
  error: InterestTagError,
  messages: ReturnType<typeof getAccountMessages>,
) {
  switch (error) {
    case "required":
      return messages.interestTagRequired;
    case "tooLong":
      return messages.interestTagTooLong;
    case "duplicate":
      return messages.interestTagDuplicate;
    case "limit":
      return messages.interestLimit;
  }
}
