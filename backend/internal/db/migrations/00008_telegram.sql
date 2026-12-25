-- +goose Up
-- Telegram sends an update again when it thinks we missed it. A day of ids is enough to notice.
CREATE UNLOGGED TABLE telegram_updates (
  update_id bigint PRIMARY KEY,
  seen_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX telegram_updates_seen_ix ON telegram_updates (seen_at);

-- Prices in Telegram Stars. Telegram pays bots about $0.013 for a Star, so with ₹90 to a dollar
-- these bring in what the same plan brings in on the website.
INSERT INTO plan_prices (plan_id, provider, currency, amount) VALUES
  ('starter', 'telegram_stars', 'XTR',  430),
  ('creator', 'telegram_stars', 'XTR', 1290),
  ('studio',  'telegram_stars', 'XTR', 3850)
ON CONFLICT DO NOTHING;
