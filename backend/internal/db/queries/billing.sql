-- name: ListPlans :many
SELECT p.id, p.name, p.monthly_credits, p.max_voices, p.max_chars_per_request, p.max_concurrency,
       coalesce((p.features->>'api')::boolean, false)::boolean AS api, r.id AS price_id, r.amount
  FROM plans p JOIN plan_prices r ON r.plan_id = p.id AND r.provider = 'razorpay' AND r.is_active
 WHERE p.is_active ORDER BY r.amount;

-- name: LockPrice :exec
-- Two first customers at once must not make the same plan twice at the provider.
SELECT 1 FROM plan_prices WHERE id = $1 FOR UPDATE;

-- name: GetProviderPlan :one
SELECT provider_plan_id FROM provider_plans WHERE price_id = $1 AND live = $2;

-- name: SaveProviderPlan :exec
INSERT INTO provider_plans (price_id, live, provider_plan_id) VALUES ($1, $2, $3);

-- name: IsTester :one
SELECT tester FROM workspaces WHERE id = $1;

-- name: SetTester :execrows
UPDATE workspaces SET tester = $2 WHERE id = $1;

-- name: CreditsSold :one
-- What every other workspace may use each month, with purchases that are being paid for right now.
-- An access code in its last week is not a monthly promise any more.
SELECT coalesce(sum(p.monthly_credits), 0)::bigint
  FROM subscriptions s JOIN plans p ON p.id = s.plan_id
 WHERE s.workspace_id <> $1
   AND (s.status = 'active' AND s.current_period_end > now()
          AND (s.access_until IS NULL OR s.access_until > now() + interval '7 days')
        OR s.status = 'pending' AND s.created_at > now() - interval '30 minutes');

-- name: LiveSubscription :one
SELECT * FROM subscriptions WHERE workspace_id = $1 AND status IN ('active','past_due');

-- name: OpenCheckouts :many
SELECT * FROM subscriptions
 WHERE workspace_id = $1 AND provider = 'razorpay' AND status = 'pending' ORDER BY id DESC;

-- name: CreateCheckout :exec
INSERT INTO subscriptions (workspace_id, plan_id, provider, provider_subscription_id, status, provider_status, live, checked_at)
VALUES ($1, $2, 'razorpay', @provider_id::text, 'pending', 'created', $3, now());

-- name: FindSubscription :one
SELECT * FROM subscriptions WHERE provider = 'razorpay' AND provider_subscription_id = @provider_id::text;

-- name: NewestCheckout :one
-- The purchase someone has just made, or else the subscription they have.
SELECT provider_subscription_id::text FROM subscriptions
 WHERE workspace_id = $1 AND provider = 'razorpay' AND live = $2 AND status IN ('pending','active')
 ORDER BY status = 'pending' DESC, id DESC LIMIT 1;

-- name: EndSubscription :exec
UPDATE subscriptions SET status = $2, updated_at = now() WHERE id = $1;

-- name: SaveChecked :exec
UPDATE subscriptions SET provider_status = @provider_status::text, checked_at = now(),
       cancel_at_period_end = cancel_at_period_end OR @cancelling::boolean, updated_at = now()
 WHERE id = $1;

-- name: SetPaidUntil :exec
UPDATE subscriptions SET paid_until = @paid_until::timestamptz WHERE id = $1;

-- name: SubscriptionsToCheck :many
-- Purchases in progress every minute, unpaid or closing ones every hour, and the rest once a day.
SELECT provider_subscription_id::text FROM subscriptions
 WHERE provider = 'razorpay' AND live = $1 AND provider_status NOT IN ('cancelled','completed','expired')
   AND checked_at < now() - CASE
         WHEN status = 'pending' AND created_at > now() - interval '1 hour' THEN interval '1 minute'
         WHEN status = 'active' AND provider_status = 'active' AND paid_until > now() THEN interval '1 day'
         ELSE interval '1 hour' END
 ORDER BY checked_at LIMIT 50;

-- name: SavePayment :execrows
INSERT INTO payments (workspace_id, subscription_id, provider, provider_payment_id, currency, amount, status, live, receipt_url, period_end, created_at)
VALUES ($1, $2, 'razorpay', $3, $4, $5, 'captured', $6, $7, $8, $9)
ON CONFLICT (provider, provider_payment_id) DO NOTHING;

-- name: ListPayments :many
SELECT * FROM payments WHERE workspace_id = $1 AND provider = 'razorpay' ORDER BY created_at DESC LIMIT 60;

-- name: SaveRefund :one
UPDATE payments SET refunded = greatest(refunded, least(amount, @refunded::bigint)),
       status = CASE WHEN greatest(refunded, @refunded) >= amount THEN 'refunded' ELSE status END
 WHERE provider = 'razorpay' AND provider_payment_id = $1
RETURNING *;

-- name: SaveEvent :execrows
INSERT INTO payment_events (provider, event_id, type, payload) VALUES ('razorpay', $1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: FinishEvent :exec
UPDATE payment_events SET processed_at = now(), error = NULL WHERE provider = 'razorpay' AND event_id = $1;

-- name: ForgetOldEvents :exec
DELETE FROM payment_events WHERE processed_at < now() - interval '90 days';
