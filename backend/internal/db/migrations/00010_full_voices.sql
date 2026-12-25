-- +goose Up
-- What a voice can do: the accents it speaks, which are its own, and where it is from.
ALTER TABLE voices ADD COLUMN accents jsonb NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(accents) = 'array');
ALTER TABLE voices ADD COLUMN country text NOT NULL DEFAULT '';
CREATE INDEX voices_accents_ix ON voices USING gin (accents jsonb_path_ops) WHERE deleted_at IS NULL;

-- Someone who makes a voice can hand it on with a link. Taking the link back takes the voice back.
CREATE TABLE voice_shares (
  voice_id   uuid PRIMARY KEY REFERENCES voices ON DELETE CASCADE,
  code       text NOT NULL UNIQUE,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE voice_guests (
  workspace_id uuid NOT NULL REFERENCES workspaces ON DELETE CASCADE,
  voice_id     uuid NOT NULL REFERENCES voice_shares ON DELETE CASCADE,
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (workspace_id, voice_id)
);
CREATE INDEX voice_guests_voice_ix ON voice_guests (voice_id);
