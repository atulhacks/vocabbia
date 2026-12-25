-- name: SeeUpdate :execrows
-- No rows means this update was handled before.
INSERT INTO telegram_updates (update_id) VALUES ($1) ON CONFLICT DO NOTHING;

-- name: ForgetOldUpdates :exec
DELETE FROM telegram_updates WHERE seen_at < now() - interval '1 day';

-- name: GetVisitor :one
SELECT workspace_id, settings FROM telegram_accounts WHERE telegram_user_id = $1;

-- name: SaveVisitor :exec
INSERT INTO telegram_accounts (telegram_user_id, workspace_id, chat_id) VALUES (@telegram_id, @workspace_id, @telegram_id);

-- name: SetMemory :exec
-- Only what changed is sent, so two things happening at once do not undo each other. A null forgets.
UPDATE telegram_accounts SET settings = jsonb_strip_nulls(settings || @changes::jsonb) WHERE telegram_user_id = $1;

-- name: ListLibrary :many
SELECT * FROM voices WHERE kind = 'library' AND deleted_at IS NULL AND status = 'ready' ORDER BY lower(name), id;

-- name: GetLibraryVoice :one
SELECT * FROM voices WHERE id = $1 AND kind = 'library' AND deleted_at IS NULL;

-- name: ListStarPlans :many
SELECT p.id, p.name, p.monthly_credits, p.max_voices, r.amount AS stars
  FROM plans p JOIN plan_prices r ON r.plan_id = p.id AND r.provider = 'telegram_stars' AND r.is_active
 WHERE p.is_active ORDER BY r.amount;

-- name: CreateBill :one
-- A bill nobody has paid. Its id is what Telegram brings back with the money.
INSERT INTO subscriptions (workspace_id, plan_id, provider, status, provider_status)
VALUES ($1, $2, 'telegram_stars', 'pending', 'waiting') RETURNING id;

-- name: FreshBill :one
SELECT id FROM subscriptions
 WHERE workspace_id = $1 AND plan_id = $2 AND provider = 'telegram_stars' AND status = 'pending'
   AND created_at > now() - interval '30 minutes'
 ORDER BY id DESC LIMIT 1;

-- name: DropOldBills :exec
UPDATE subscriptions SET status = 'cancelled', updated_at = now()
 WHERE provider = 'telegram_stars' AND status = 'pending' AND created_at < now() - interval '2 hours';

-- name: GetStarSubscription :one
SELECT * FROM subscriptions WHERE id = $1 AND provider = 'telegram_stars';

-- name: StarsGoOn :exec
-- The first payment's id is the one Telegram wants for stopping or starting renewal.
UPDATE subscriptions SET provider_subscription_id = coalesce(provider_subscription_id, @charge::text),
       provider_status = 'active', cancel_at_period_end = false, updated_at = now()
 WHERE id = $1;

-- name: SetStarRenewal :exec
UPDATE subscriptions SET cancel_at_period_end = NOT @goes_on::boolean, updated_at = now(),
       provider_status = CASE WHEN @goes_on THEN 'active' ELSE 'cancelled' END
 WHERE id = $1 AND provider = 'telegram_stars' AND provider_subscription_id IS NOT NULL;

-- name: StarsStopped :exec
UPDATE subscriptions SET provider_status = 'cancelled', cancel_at_period_end = true, updated_at = now()
 WHERE provider = 'telegram_stars' AND provider_subscription_id = @charge::text;

-- name: StarsToStop :many
-- Plans that are over here but still renewing at Telegram, because another plan took their place.
SELECT s.provider_subscription_id::text FROM subscriptions s
 WHERE s.workspace_id = $1 AND s.provider = 'telegram_stars' AND s.provider_status = 'active'
   AND s.provider_subscription_id IS NOT NULL AND s.status = 'expired'
   AND EXISTS (SELECT 1 FROM subscriptions o WHERE o.workspace_id = s.workspace_id AND o.status IN ('active','past_due'));

-- name: GetStarPayment :one
SELECT * FROM payments WHERE provider = 'telegram_stars' AND provider_payment_id = @charge::text;

-- name: SaveStarPayment :exec
-- Without a period_end it opened nothing, so it has to go back.
INSERT INTO payments (workspace_id, subscription_id, provider, provider_payment_id, currency, amount, status, period_end)
VALUES ($1, $2, 'telegram_stars', @charge::text, 'XTR', $3, 'captured', $4);

-- name: RefundStarPayment :one
UPDATE payments SET refunded = amount, status = 'refunded'
 WHERE provider = 'telegram_stars' AND provider_payment_id = @charge::text RETURNING *;

-- name: LatestStarPayment :one
SELECT provider_payment_id FROM payments
 WHERE subscription_id = $1 AND provider = 'telegram_stars' AND status = 'captured' ORDER BY id DESC LIMIT 1;
