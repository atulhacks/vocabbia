-- +goose Up
-- One row for each customer, with everything the admin panel lists and searches.
CREATE VIEW customers AS
SELECT w.id, w.name, w.status, w.tester, w.created_at,
       coalesce(u.email, '')::text AS email, coalesce(u.image, '')::text AS image, coalesce(u.role, 'customer')::text AS role,
       coalesce(t.telegram_user_id, 0)::bigint AS telegram_id,
       coalesce(s.plan_id, '')::text AS plan, coalesce(p.name, '')::text AS plan_name, coalesce(p.monthly_credits, 0)::bigint AS monthly_credits,
       coalesce(s.provider, '')::text AS provider, coalesce(s.live, false)::boolean AS live,
       coalesce(s.cancel_at_period_end, false)::boolean AS cancelled,
       coalesce(s.provider = 'razorpay' AND s.provider_status IN ('pending','halted'), false)::boolean AS failing,
       coalesce(s.paid_until, s.access_until, s.current_period_end) AS plan_until,
       coalesce(b.available, 0)::bigint AS credits
  FROM workspaces w
  LEFT JOIN LATERAL (SELECT u.email, u.image, u.role FROM workspace_members m JOIN users u ON u.id = m.user_id
                      WHERE m.workspace_id = w.id ORDER BY m.created_at LIMIT 1) u ON true
  LEFT JOIN LATERAL (SELECT telegram_user_id FROM telegram_accounts WHERE workspace_id = w.id ORDER BY created_at LIMIT 1) t ON true
  LEFT JOIN subscriptions s ON s.workspace_id = w.id AND s.status = 'active' AND s.current_period_end > now()
  LEFT JOIN plans p ON p.id = s.plan_id
  LEFT JOIN credit_balances b ON b.workspace_id = w.id
 WHERE w.status <> 'deleted';

-- The panel adds up everyone's days, and looks at the latest failures.
CREATE INDEX usage_daily_day_ix ON usage_daily (day);
CREATE INDEX jobs_created_ix ON jobs (created_at);
CREATE INDEX payments_created_ix ON payments (created_at);

-- Credits given or taken by hand. False means there were too few to take.
-- +goose StatementBegin
CREATE FUNCTION adjust_credits(p_workspace uuid, p_delta bigint, p_reference text)
RETURNS boolean LANGUAGE plpgsql AS $$
BEGIN
  UPDATE credit_balances SET available = available + p_delta, updated_at = now()
   WHERE workspace_id = p_workspace AND available + p_delta >= 0;
  IF NOT FOUND THEN RETURN false; END IF;
  INSERT INTO credit_ledger (workspace_id, delta, reason, reference_type, reference_id)
  VALUES (p_workspace, p_delta, 'adjustment', 'admin', p_reference);
  RETURN true;
END $$;
-- +goose StatementEnd
