-- name: CreateWorkspace :one
INSERT INTO workspaces (name) VALUES ($1) RETURNING id;

-- name: GetWorkspace :one
SELECT id, name, status FROM workspaces WHERE id = $1;

-- name: GetActivePlan :one
SELECT p.id, p.name, p.monthly_credits, p.max_voices, p.max_chars_per_request, p.max_concurrency,
       p.requests_per_minute, p.priority, coalesce((p.features->>'api')::boolean, false)::boolean AS api,
       s.current_period_start::timestamptz AS period_start, coalesce(s.paid_until, s.current_period_end)::timestamptz AS period_end
  FROM subscriptions s JOIN plans p ON p.id = s.plan_id
 WHERE s.workspace_id = $1 AND s.status = 'active' AND s.current_period_end > now();

-- name: CreateAccessCode :one
INSERT INTO access_codes (code_hash, code_hint, plan_id, duration_days, expires_at, note)
VALUES ($1, $2, $3, $4, $5, $6) RETURNING id, created_at;

-- name: ListAccessCodes :many
SELECT id, code_hint, plan_id, duration_days, note, redeemed_by, redeemed_at, expires_at, revoked_at, created_at,
       coalesce((SELECT w.name FROM workspaces w WHERE w.id = redeemed_by), '')::text AS redeemed_name
  FROM access_codes ORDER BY id DESC LIMIT 200;

-- name: RevokeAccessCode :execrows
UPDATE access_codes SET revoked_at = now() WHERE id = $1 AND redeemed_at IS NULL AND revoked_at IS NULL;

-- name: ClaimAccessCode :one
-- Two people entering the same code at once cannot both win: the row changes only once.
UPDATE access_codes SET redeemed_by = @workspace_id::uuid, redeemed_at = now()
 WHERE code_hash = $1 AND redeemed_at IS NULL AND revoked_at IS NULL
   AND (expires_at IS NULL OR expires_at > now())
RETURNING id, plan_id, duration_days;

-- name: ExpireEndedSubscriptions :exec
-- A cancelled one ends with the month that was paid for, without the extra days.
UPDATE subscriptions SET status = 'expired', updated_at = now()
 WHERE status = 'active'
   AND (current_period_end <= now() AND (access_until IS NULL OR access_until <= now())
        OR cancel_at_period_end AND paid_until <= now())
   AND (sqlc.narg(workspace_id)::uuid IS NULL OR workspace_id = sqlc.narg(workspace_id));

-- name: CreateCodeSubscription :one
INSERT INTO subscriptions (workspace_id, plan_id, provider, provider_subscription_id, status, access_until)
VALUES ($1, $2, 'access_code', $3, 'pending', $4) RETURNING id;

-- name: DueCodeSubscriptions :many
SELECT id, current_period_end::timestamptz AS period_end, access_until::timestamptz AS access_until
  FROM subscriptions
 WHERE status = 'active' AND provider = 'access_code' AND current_period_end <= now() AND access_until > now()
   FOR UPDATE SKIP LOCKED LIMIT 100;

-- name: CreateKey :one
INSERT INTO api_keys (workspace_id, name, key_hash, key_hint, scopes, credit_limit, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id, created_at;

-- name: ListKeys :many
SELECT k.id, k.name, k.key_hint, k.scopes, k.credit_limit, k.last_used_at, k.expires_at, k.created_at,
       (SELECT coalesce(sum(j.credits_used), 0) FROM jobs j WHERE j.api_key_id = k.id AND j.created_at >= @since)::bigint AS used
  FROM api_keys k WHERE k.workspace_id = $1 AND k.revoked_at IS NULL ORDER BY k.id DESC;

-- name: RevokeKey :execrows
UPDATE api_keys SET revoked_at = now() WHERE id = $1 AND workspace_id = $2 AND revoked_at IS NULL;

-- name: FindKey :one
SELECT id, workspace_id, scopes, credit_limit, expires_at FROM api_keys
 WHERE key_hash = $1 AND revoked_at IS NULL;

-- name: TouchKey :exec
UPDATE api_keys SET last_used_at = now()
 WHERE id = $1 AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute');

-- name: KeyCreditsUsed :one
-- What this key has spent, or is spending right now, since the given moment.
SELECT coalesce(sum(coalesce(j.credits_used, r.amount, 0)), 0)::bigint
  FROM jobs j LEFT JOIN credit_reservations r ON r.id = j.id
 WHERE j.api_key_id = $1 AND j.created_at >= $2;

-- name: CountRequest :one
INSERT INTO request_counts (workspace_id, minute, requests)
VALUES ($1, date_trunc('minute', now()), 1)
ON CONFLICT (workspace_id, minute) DO UPDATE SET requests = request_counts.requests + 1
RETURNING requests;

-- name: ForgetOldRequests :exec
DELETE FROM request_counts WHERE minute < now() - interval '10 minutes';
