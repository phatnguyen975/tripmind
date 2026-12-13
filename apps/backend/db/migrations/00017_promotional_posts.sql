-- +goose Up
ALTER TABLE posts
    ADD CONSTRAINT posts_promotion_creation_key CHECK (kind <> 'promotion' OR create_key IS NOT NULL);

CREATE TABLE post_moderation_events (
    id uuid PRIMARY KEY,
    post_id uuid NOT NULL,
    revision_no bigint NOT NULL,
    admin_id uuid NOT NULL REFERENCES accounts (id),
    decision text NOT NULL CHECK (decision IN ('approve', 'reject', 'remove')),
    recorded_at timestamptz NOT NULL,
    reason text,
    FOREIGN KEY (post_id, revision_no) REFERENCES post_revisions (post_id, revision_no),
    CONSTRAINT post_moderation_events_reason_check CHECK (
        (decision IN ('reject', 'remove') AND reason IS NOT NULL AND char_length(btrim(reason)) BETWEEN 1 AND 500)
        OR (decision = 'approve' AND (reason IS NULL OR char_length(btrim(reason)) BETWEEN 1 AND 500))
    )
);

CREATE INDEX post_moderation_events_history_idx
    ON post_moderation_events (post_id, recorded_at DESC, id DESC);

CREATE TABLE post_revision_images (
    post_id uuid NOT NULL,
    revision_no bigint NOT NULL,
    position smallint NOT NULL CHECK (position BETWEEN 0 AND 3),
    image_id uuid NOT NULL,
    url text NOT NULL CHECK (char_length(btrim(url)) > 0),
    PRIMARY KEY (post_id, revision_no, position),
    UNIQUE (post_id, revision_no, image_id),
    FOREIGN KEY (post_id, revision_no) REFERENCES post_revisions (post_id, revision_no)
);

CREATE INDEX posts_moderation_queue_idx
    ON posts (created_at ASC, id ASC) WHERE kind = 'promotion' AND state = 'pending_review';

CREATE INDEX posts_admin_promotions_idx
    ON posts (created_at DESC, id DESC) WHERE kind = 'promotion';

CREATE INDEX posts_author_promotions_idx
    ON posts (author_id, created_at DESC, id DESC) WHERE kind = 'promotion';

-- +goose Down
LOCK TABLE posts, post_moderation_events, post_revision_images IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM post_moderation_events)
        OR EXISTS (SELECT 1 FROM post_revision_images)
        OR EXISTS (SELECT 1 FROM posts WHERE kind = 'promotion') THEN
        RAISE EXCEPTION 'promotional data exists; retain the schema and use a forward migration or restore';
    END IF;
END
$$;
-- +goose StatementEnd
DROP INDEX posts_author_promotions_idx;
DROP INDEX posts_admin_promotions_idx;
DROP INDEX posts_moderation_queue_idx;
DROP TABLE post_revision_images;
DROP INDEX post_moderation_events_history_idx;
DROP TABLE post_moderation_events;
ALTER TABLE posts DROP CONSTRAINT posts_promotion_creation_key;
