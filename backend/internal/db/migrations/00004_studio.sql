-- +goose Up

-- People sign in with Google. Its id never changes, even if their email address does.
ALTER TABLE users ADD COLUMN google_id text UNIQUE;

CREATE TABLE sessions (
  token_hash bytea PRIMARY KEY,                -- SHA-256 of a random token kept in a cookie
  user_id    uuid NOT NULL REFERENCES users ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_user_ix ON sessions (user_id);
CREATE INDEX sessions_expires_ix ON sessions (expires_at);

-- The colours someone chose for their own voice. Library voices get theirs from their id.
ALTER TABLE voices ADD COLUMN look text NOT NULL DEFAULT '';

-- Removed work disappears at once and is wiped a day later, so removing can be undone.
ALTER TABLE jobs ADD COLUMN removed_at timestamptz;
CREATE INDEX jobs_removed_ix ON jobs (removed_at) WHERE removed_at IS NOT NULL;
