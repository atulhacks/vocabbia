-- +goose Up

-- Codes can be made with the admin key, before there are admin accounts to name.
ALTER TABLE access_codes ALTER COLUMN created_by DROP NOT NULL;
ALTER TABLE access_codes ADD COLUMN note text NOT NULL DEFAULT '';

-- A code can last longer than a month. Credits still arrive one 30-day period at a time, until here.
ALTER TABLE subscriptions ADD COLUMN access_until timestamptz;

ALTER TABLE voices ADD COLUMN gender text NOT NULL DEFAULT '';
-- What people type in the search box is matched against this.
CREATE INDEX voices_name_ix ON voices (lower(name), id) WHERE deleted_at IS NULL;

-- Who is talking to the speech provider right now, across every copy of the API and worker.
CREATE TABLE speech_slots (
  holder       uuid PRIMARY KEY,
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  lane         text NOT NULL CHECK (lane IN ('live','job')),
  expires_at   timestamptz NOT NULL            -- so a crashed process cannot keep a slot
);
CREATE INDEX speech_slots_workspace_ix ON speech_slots (workspace_id);

-- Requests per workspace per minute.
CREATE UNLOGGED TABLE request_counts (
  workspace_id uuid NOT NULL,
  minute       timestamptz NOT NULL,
  requests     integer NOT NULL,
  PRIMARY KEY (workspace_id, minute)
);
CREATE INDEX request_counts_minute_ix ON request_counts (minute);
