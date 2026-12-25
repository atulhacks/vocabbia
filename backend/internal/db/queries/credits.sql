-- name: ReserveCredits :one
-- Holds credits before any paid work. False means no active plan or too few credits.
SELECT reserve_credits(@id::uuid, @workspace_id::uuid, @amount::bigint, @lasts::interval)::boolean;

-- name: SettleCredits :one
-- Finishes a hold. Zero used gives everything back. False means it was already finished.
SELECT settle_credits(@id::uuid, @used::bigint)::boolean;

-- name: StartPeriod :one
-- Starts a paid period. False means this payment or code was already counted.
SELECT start_period(@subscription_id::uuid, @starts_at::timestamptz, @ends_at::timestamptz,
                    @reference::text, @keep::boolean)::boolean;

-- name: GetBalance :one
SELECT available, reserved FROM credit_balances WHERE workspace_id = $1;
