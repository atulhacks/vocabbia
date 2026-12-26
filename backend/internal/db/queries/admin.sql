-- name: FindStaff :one
-- Only people we have let in. Everyone else is told that the address does not exist.
SELECT u.id, u.name, u.role FROM sessions s JOIN users u ON u.id = s.user_id
 WHERE s.token_hash = $1 AND s.expires_at > now() AND u.role IN ('support', 'admin');

-- name: ListStaff :many
SELECT u.id, u.name, coalesce(u.email, '')::text AS email, u.role, m.workspace_id
  FROM users u JOIN workspace_members m ON m.user_id = u.id
 WHERE u.role <> 'customer' ORDER BY u.role, u.name;

-- name: SetRole :execrows
UPDATE users SET role = @role, updated_at = now()
 WHERE id IN (SELECT user_id FROM workspace_members WHERE workspace_id = @workspace_id AND workspace_members.role = 'owner');

-- name: LockAdmins :many
SELECT m.workspace_id FROM users u JOIN workspace_members m ON m.user_id = u.id WHERE u.role = 'admin' FOR UPDATE OF u;

-- name: ListCustomers :many
SELECT sqlc.embed(customers),
       coalesce((SELECT sum(credits) FROM usage_daily d WHERE d.workspace_id = customers.id
                    AND d.day > (now() AT TIME ZONE 'UTC')::date - 30), 0)::bigint AS used
  FROM customers
 WHERE (sqlc.narg(before)::uuid IS NULL OR customers.id < sqlc.narg(before))
   AND (@plan::text = '' OR customers.plan = @plan)
   AND (@state::text = '' OR CASE @state
         WHEN 'paying' THEN provider IN ('razorpay', 'telegram_stars')
         WHEN 'code' THEN provider = 'access_code'
         WHEN 'none' THEN customers.plan = ''
         WHEN 'failing' THEN failing
         WHEN 'suspended' THEN status = 'suspended'
         ELSE false END)
   AND (@search::text = '' OR strpos(lower(name || ' ' || email), lower(@search)) > 0
        OR telegram_id::text = @search OR 'ws_' || customers.id::text = lower(@search)
        OR customers.id IN (SELECT workspace_id FROM payments WHERE provider_payment_id = @search OR 'pay_' || payments.id::text = lower(@search)))
 ORDER BY customers.id DESC LIMIT @page_size;

-- name: GetCustomer :one
SELECT * FROM customers WHERE id = $1;

-- name: SetWorkspaceStatus :execrows
UPDATE workspaces SET status = $2 WHERE id = $1 AND status IN ('active', 'suspended') AND status <> $2;

-- name: AdjustCredits :one
SELECT adjust_credits(@workspace_id::uuid, @delta::bigint, @reference::text)::boolean;

-- name: CustomerJobs :many
-- What was said or heard is left out on purpose: it is nobody's business but the customer's.
SELECT id, kind, source, status, credits_used, coalesce(error_code, '')::text AS error, created_at
  FROM jobs WHERE workspace_id = $1 ORDER BY created_at DESC, id DESC LIMIT 20;

-- name: CustomerVoices :many
SELECT v.id, v.name, v.language, v.created_at, coalesce(c.speaker, '')::text AS speaker, coalesce(c.speaker_name, '')::text AS speaker_name,
       c.accepted_at, (SELECT count(*) FROM voice_guests g WHERE g.voice_id = v.id)::int AS guests
  FROM voices v LEFT JOIN voice_consents c ON c.voice_id = v.id
 WHERE v.workspace_id = $1 AND v.deleted_at IS NULL AND v.status = 'ready' ORDER BY v.id DESC LIMIT 60;

-- name: CustomerCredits :many
-- Speech is added up in the usage, so this shows only the other movements.
SELECT id, delta, reason, reference_type, created_at FROM credit_ledger
 WHERE workspace_id = $1 AND reason <> 'usage' ORDER BY id DESC LIMIT 20;

-- name: CustomerKeys :one
SELECT (SELECT count(*) FROM api_keys k WHERE k.workspace_id = $1 AND k.revoked_at IS NULL)::int AS keys,
       (SELECT count(*) FROM webhook_endpoints e WHERE e.workspace_id = $1)::int AS webhooks;

-- name: AllPayments :many
SELECT sqlc.embed(p), w.name AS customer, coalesce(s.plan_id, '')::text AS plan
  FROM payments p JOIN workspaces w ON w.id = p.workspace_id LEFT JOIN subscriptions s ON s.id = p.subscription_id
 WHERE (sqlc.narg(before)::uuid IS NULL OR p.id < sqlc.narg(before))
   AND (sqlc.narg(workspace_id)::uuid IS NULL OR p.workspace_id = sqlc.narg(workspace_id))
   AND (@provider::text = '' OR p.provider = @provider)
   AND (NOT @refunded::boolean OR p.refunded > 0)
   AND (@search::text = '' OR p.provider_payment_id = @search OR 'pay_' || p.id::text = lower(@search) OR strpos(lower(w.name), lower(@search)) > 0)
 ORDER BY p.id DESC LIMIT @page_size;

-- name: GetPayment :one
SELECT * FROM payments WHERE id = $1;

-- name: TelegramPayer :one
SELECT telegram_user_id FROM telegram_accounts WHERE workspace_id = $1 ORDER BY created_at LIMIT 1;

-- name: Note :exec
INSERT INTO audit_log (actor_id, action, target_type, target_id, details) VALUES (sqlc.narg(actor_id), @action, @target_type, @target_id, @details);

-- name: ListNotes :many
SELECT a.id, a.action, a.target_type, a.target_id, a.details, a.created_at, coalesce(u.name, '')::text AS actor,
       coalesce((SELECT w.name FROM workspaces w WHERE a.target_type = 'workspace' AND w.id::text = a.target_id), '')::text AS customer
  FROM audit_log a LEFT JOIN users u ON u.id = a.actor_id
 WHERE (@before::bigint = 0 OR a.id < @before)
   AND (@target::text = '' OR a.target_type = 'workspace' AND a.target_id = @target)
 ORDER BY a.id DESC LIMIT @page_size;

-- name: MoneyNow :many
-- What each way to pay brings in every month. Money that is only a test counts while everything is a test.
SELECT s.provider, s.plan_id AS plan, count(*)::bigint AS customers, sum(r.amount)::bigint AS monthly
  FROM subscriptions s JOIN plan_prices r ON r.plan_id = s.plan_id AND r.provider = s.provider AND r.is_active
 WHERE s.status = 'active' AND s.current_period_end > now() AND NOT s.cancel_at_period_end
   AND (s.provider <> 'razorpay' OR s.live = @live::boolean)
 GROUP BY s.provider, s.plan_id;

-- name: MoneyIn :many
-- The last thirty days, and the thirty before them.
SELECT currency, (created_at > now() - interval '30 days')::boolean AS recent, sum(amount - refunded)::bigint AS amount, sum(refunded)::bigint AS refunded
  FROM payments WHERE created_at > now() - interval '60 days' AND (provider <> 'razorpay' OR live = @live::boolean)
 GROUP BY 1, 2;

-- name: PeopleNow :one
SELECT count(*)::bigint AS everyone,
       (count(*) FILTER (WHERE created_at > now() - interval '30 days'))::bigint AS recent,
       (count(*) FILTER (WHERE created_at <= now() - interval '30 days' AND created_at > now() - interval '60 days'))::bigint AS before,
       (count(*) FILTER (WHERE provider = 'access_code'))::bigint AS on_codes,
       (count(*) FILTER (WHERE failing))::bigint AS failing,
       (count(*) FILTER (WHERE status = 'suspended'))::bigint AS suspended
  FROM customers;

-- name: HealthNow :one
SELECT (SELECT count(*) FROM jobs WHERE created_at > now() - interval '1 day')::bigint AS jobs,
       (SELECT count(*) FROM jobs WHERE created_at > now() - interval '1 day' AND status = 'failed')::bigint AS failed,
       (SELECT count(*) FROM jobs WHERE status IN ('queued', 'running'))::bigint AS waiting,
       (SELECT count(*) FROM payment_events WHERE processed_at IS NULL AND received_at < now() - interval '15 minutes')::bigint AS notices;

-- name: AllUsage :many
SELECT (day::timestamp AT TIME ZONE 'UTC')::timestamptz AS day, source, sum(jobs)::bigint AS jobs, sum(credits)::bigint AS credits
  FROM usage_daily WHERE day > (now() AT TIME ZONE 'UTC')::date - @days::int GROUP BY day, source ORDER BY day;
