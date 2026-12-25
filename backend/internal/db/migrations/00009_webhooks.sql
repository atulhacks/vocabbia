-- +goose Up
-- Work that goes on after the request is over. Only this is worth telling a customer's server about.
ALTER TABLE jobs ADD COLUMN background boolean NOT NULL DEFAULT false;

-- Since when nothing has got through. After five days we stop trying.
ALTER TABLE webhook_endpoints ADD COLUMN failing_since timestamptz;

-- Why the latest try did not work, in words for the developer.
ALTER TABLE webhook_deliveries ADD COLUMN problem text NOT NULL DEFAULT '';
ALTER TABLE webhook_deliveries ADD COLUMN tried_at timestamptz;
ALTER TABLE webhook_deliveries ADD COLUMN gave_up boolean NOT NULL DEFAULT false;
CREATE INDEX webhook_deliveries_old_ix ON webhook_deliveries (created_at);

-- Which addresses are safe is decided in internal/webhook, which developers can relax on their own
-- computers.
ALTER TABLE webhook_endpoints DROP CONSTRAINT webhook_endpoints_url_check;
ALTER TABLE webhook_endpoints ADD CONSTRAINT webhook_endpoints_url_check CHECK (url ~ '^https?://');
