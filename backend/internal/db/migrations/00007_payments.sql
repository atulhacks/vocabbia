-- +goose Up
-- Razorpay says when each month ends (paid_until). Access lasts a few days longer, while a payment
-- that failed is tried again, so current_period_end is later than paid_until.
ALTER TABLE subscriptions ADD COLUMN paid_until timestamptz;
ALTER TABLE subscriptions ADD COLUMN provider_status text;             -- the provider's own word for it
ALTER TABLE subscriptions ADD COLUMN live boolean NOT NULL DEFAULT true; -- false: bought with test money
ALTER TABLE subscriptions ADD COLUMN checked_at timestamptz;           -- last compared with the provider
CREATE INDEX subscriptions_check_ix ON subscriptions (checked_at)
  WHERE provider = 'razorpay' AND provider_status NOT IN ('cancelled','completed','expired');

-- Razorpay keeps plans of its own, separately for test and live money.
CREATE TABLE provider_plans (
  price_id         uuid NOT NULL REFERENCES plan_prices ON DELETE CASCADE,
  live             boolean NOT NULL,
  provider_plan_id text NOT NULL,
  PRIMARY KEY (price_id, live)
);
ALTER TABLE plan_prices DROP COLUMN provider_plan_id;

ALTER TABLE payments ADD COLUMN live boolean NOT NULL DEFAULT true;
ALTER TABLE payments ADD COLUMN refunded bigint NOT NULL DEFAULT 0 CHECK (refunded BETWEEN 0 AND amount);
ALTER TABLE payments ADD COLUMN receipt_url text;
ALTER TABLE payments ADD COLUMN period_end timestamptz;                -- the end of the month it paid for

-- While payments run on test money, only these workspaces may buy. Otherwise a published test card
-- would be a way to use Vocabbia for free.
ALTER TABLE workspaces ADD COLUMN tester boolean NOT NULL DEFAULT false;

-- As before, and with p_keep the credits that are left move into the new period. That is for
-- changing plans halfway through a month that was already paid for.
-- +goose StatementBegin
CREATE FUNCTION start_period(p_subscription uuid, p_start timestamptz, p_end timestamptz,
                             p_reference text, p_keep boolean)
RETURNS boolean LANGUAGE plpgsql AS $$
DECLARE v_ws uuid; v_credits bigint; v_left bigint;
BEGIN
  SELECT s.workspace_id, p.monthly_credits INTO STRICT v_ws, v_credits
    FROM subscriptions s JOIN plans p ON p.id = s.plan_id WHERE s.id = p_subscription;
  INSERT INTO credit_balances (workspace_id) VALUES (v_ws) ON CONFLICT DO NOTHING;
  SELECT available INTO v_left FROM credit_balances WHERE workspace_id = v_ws FOR UPDATE;

  INSERT INTO credit_ledger (workspace_id, delta, reason, reference_type, reference_id)
  VALUES (v_ws, v_credits, 'grant', 'period', p_reference)
  ON CONFLICT (reason, reference_type, reference_id) DO NOTHING;
  IF NOT FOUND THEN RETURN false; END IF;

  IF p_keep THEN
    v_credits := v_credits + v_left;
  ELSIF v_left > 0 THEN
    INSERT INTO credit_ledger (workspace_id, delta, reason, reference_type, reference_id)
    VALUES (v_ws, -v_left, 'expiry', 'period', p_reference);
  END IF;
  UPDATE credit_balances SET available = v_credits, updated_at = now() WHERE workspace_id = v_ws;
  UPDATE subscriptions SET status = 'active', current_period_start = p_start,
                           current_period_end = p_end, updated_at = now()
   WHERE id = p_subscription;
  RETURN true;
END $$;
-- +goose StatementEnd

-- The copy of Vocabbia that is still running while this one starts uses the shorter form.
CREATE OR REPLACE FUNCTION start_period(p_subscription uuid, p_start timestamptz, p_end timestamptz,
                                        p_reference text)
RETURNS boolean LANGUAGE sql AS 'SELECT start_period(p_subscription, p_start, p_end, p_reference, false)';
