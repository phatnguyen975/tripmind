-- +goose Up
CREATE TABLE posts (
    id uuid PRIMARY KEY,
    author_id uuid NOT NULL REFERENCES accounts (id),
    kind text NOT NULL CHECK (kind IN ('moment', 'promotion')),
    current_revision_no bigint NOT NULL CHECK (current_revision_no > 0),
    state text NOT NULL CHECK (state IN ('pending_review', 'published', 'rejected', 'withdrawn', 'removed')),
    created_at timestamptz NOT NULL,
    -- The original publication time. A moment keeps it across edits, so the
    -- feed order is stable.
    visible_since timestamptz,
    create_key text,
    create_digest bytea,
    -- The public list shows a post exactly while it is published.
    CONSTRAINT posts_visibility CHECK ((visible_since IS NOT NULL) = (state = 'published')),
    -- Promotion states and transitions belong to FEAT-016.
    CONSTRAINT posts_moment_state CHECK (kind <> 'moment' OR state IN ('published', 'withdrawn')),
    -- The author's idempotency key and the SHA-256 digest of the creating
    -- request are both present or both null, and present for every moment.
    CONSTRAINT posts_creation_key_pair CHECK ((create_key IS NULL) = (create_digest IS NULL)),
    CONSTRAINT posts_moment_creation_key CHECK (kind <> 'moment' OR create_key IS NOT NULL),
    CONSTRAINT posts_creation_key_length CHECK (create_key IS NULL OR char_length(create_key) BETWEEN 16 AND 128),
    CONSTRAINT posts_creation_digest_length CHECK (create_digest IS NULL OR octet_length(create_digest) = 32)
);

-- One creating request per author, kind and key. A replay finds the post it
-- created.
CREATE UNIQUE INDEX posts_creation_key_idx
    ON posts (author_id, kind, create_key) WHERE create_key IS NOT NULL;

CREATE TABLE post_revisions (
    post_id uuid NOT NULL REFERENCES posts (id),
    revision_no bigint NOT NULL,
    content jsonb NOT NULL,
    submitted_at timestamptz NOT NULL,
    PRIMARY KEY (post_id, revision_no)
);

-- Serves the public feed, newest first then by ID, with a keyset cursor.
CREATE INDEX posts_feed_idx
    ON posts (visible_since DESC, id) WHERE state = 'published';

-- A post and its first revision commit together: the current-revision key is
-- deferred until commit so the two rows can be inserted in either order.
ALTER TABLE posts
    ADD CONSTRAINT posts_current_revision_fkey
    FOREIGN KEY (id, current_revision_no) REFERENCES post_revisions (post_id, revision_no)
    DEFERRABLE INITIALLY DEFERRED;

-- One active like per post and account. Unliking deletes the row.
CREATE TABLE post_likes (
    post_id uuid NOT NULL REFERENCES posts (id),
    account_id uuid NOT NULL REFERENCES accounts (id),
    PRIMARY KEY (post_id, account_id)
);

CREATE TABLE post_comments (
    id uuid PRIMARY KEY,
    post_id uuid NOT NULL REFERENCES posts (id),
    author_id uuid NOT NULL REFERENCES accounts (id),
    body text,
    created_at timestamptz NOT NULL,
    deleted_at timestamptz,
    create_key text NOT NULL,
    create_digest bytea NOT NULL,
    CONSTRAINT post_comments_body_length CHECK (body IS NULL OR char_length(body) BETWEEN 1 AND 1000),
    -- A deleted comment keeps its row without its text, so a repeated deletion
    -- and a replay of its creating request still find it.
    CONSTRAINT post_comments_tombstone CHECK ((body IS NULL) = (deleted_at IS NOT NULL)),
    CONSTRAINT post_comments_creation_key_length CHECK (char_length(create_key) BETWEEN 16 AND 128),
    CONSTRAINT post_comments_creation_digest_length CHECK (octet_length(create_digest) = 32),
    -- One creating request per author and key.
    CONSTRAINT post_comments_creation_key_key UNIQUE (author_id, create_key)
);

-- Serves one post's comments in discussion order with a keyset cursor.
CREATE INDEX post_comments_list_idx
    ON post_comments (post_id, created_at, id);

-- +goose Down
LOCK TABLE posts, post_revisions, post_likes, post_comments IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM posts)
        OR EXISTS (SELECT 1 FROM post_revisions)
        OR EXISTS (SELECT 1 FROM post_likes)
        OR EXISTS (SELECT 1 FROM post_comments) THEN
        RAISE EXCEPTION 'publishing data exists; retain the schema and use a forward migration or restore';
    END IF;
END
$$;
-- +goose StatementEnd
DROP TABLE post_comments;
DROP TABLE post_likes;
ALTER TABLE posts DROP CONSTRAINT posts_current_revision_fkey;
DROP TABLE post_revisions;
DROP TABLE posts;
