-- +goose Up
-- Everything people write to us, not only reports of misuse.
ALTER TABLE abuse_reports RENAME TO messages;
ALTER TABLE messages RENAME COLUMN reporter_email TO email;
ALTER TABLE messages ADD COLUMN topic text NOT NULL DEFAULT 'misuse' CHECK (topic IN ('misuse','payment','privacy','help'));
ALTER TABLE messages ADD COLUMN name text NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN link text NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN workspace_id uuid REFERENCES workspaces ON DELETE SET NULL; -- when they were signed in
ALTER TABLE messages ADD COLUMN sender bytea;             -- a hash of the address it came from, to stop floods
ALTER TABLE messages ADD COLUMN note text NOT NULL DEFAULT '';
ALTER TABLE messages ADD COLUMN told_at timestamptz;      -- when the team was told
CREATE INDEX messages_workspace_ix ON messages (workspace_id);
CREATE INDEX messages_created_ix ON messages (created_at);

-- What is wrong right now. A row goes away when the problem does.
CREATE TABLE alerts (
  name    text PRIMARY KEY,
  title   text NOT NULL,
  since   timestamptz NOT NULL DEFAULT now(),
  told_at timestamptz
);
