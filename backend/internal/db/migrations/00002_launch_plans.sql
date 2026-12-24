-- +goose Up
-- Proposed launch plans from PLAN.md. Admins can change them later without a migration.
-- Telegram Stars prices are added in phase 4, from real payout rates.
INSERT INTO plans (id, name, monthly_credits, max_voices, max_chars_per_request,
                   max_concurrency, requests_per_minute, priority, features) VALUES
  ('starter', 'Starter',  40000,  3,  5000, 1,  20, 30, '{"api": false}'),
  ('creator', 'Creator', 150000, 10, 20000, 2,  60, 20, '{"api": true}'),
  ('studio',  'Studio',  500000, 30, 50000, 3, 120, 10, '{"api": true}')
ON CONFLICT (id) DO NOTHING;

INSERT INTO plan_prices (plan_id, provider, currency, amount) VALUES
  ('starter', 'razorpay', 'INR',  49900),
  ('creator', 'razorpay', 'INR', 149900),
  ('studio',  'razorpay', 'INR', 449900)
ON CONFLICT DO NOTHING;
