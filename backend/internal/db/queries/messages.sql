-- name: CountMessages :one
SELECT (count(*) FILTER (WHERE sender = @sender::bytea))::int AS own, count(*)::int AS everyone
  FROM messages WHERE created_at > now() - interval '1 hour';

-- name: SaveMessage :one
INSERT INTO messages (topic, name, email, details, link, voice_id, workspace_id, sender)
VALUES (@topic, @name, @email, @details, @link, @voice_id, @workspace_id, @sender) RETURNING id;

-- name: ListMessages :many
SELECT m.id, m.topic, m.name, m.email, m.details, m.link, m.status, m.note, m.created_at, m.resolved_at, m.voice_id,
       m.workspace_id, coalesce(w.name, '')::text AS customer,
       v.workspace_id AS owner_id, coalesce(v.name, '')::text AS voice, coalesce(o.name, '')::text AS owner
  FROM messages m LEFT JOIN workspaces w ON w.id = m.workspace_id
  LEFT JOIN voices v ON v.id = m.voice_id LEFT JOIN workspaces o ON o.id = v.workspace_id
 WHERE (sqlc.narg(before)::uuid IS NULL OR m.id < sqlc.narg(before))
   AND (@status::text = '' OR (m.status = 'open') = (@status = 'open'))
 ORDER BY m.id DESC LIMIT @page_size;

-- name: CloseMessage :execrows
UPDATE messages SET status = @status, note = @note, resolved_at = CASE WHEN @status = 'open' THEN NULL ELSE now() END WHERE id = @id;

-- name: UntoldMessages :many
SELECT id, topic, name, details FROM messages WHERE told_at IS NULL AND status = 'open' ORDER BY id LIMIT 10 FOR UPDATE SKIP LOCKED;

-- name: MessageTold :exec
UPDATE messages SET told_at = now() WHERE id = $1;

-- name: CountOpenMessages :one
SELECT count(*)::bigint FROM messages WHERE status = 'open';

-- name: WhomToTell :many
SELECT DISTINCT t.chat_id FROM telegram_accounts t JOIN users u ON u.id = t.user_id WHERE u.role = 'admin' AND t.blocked_at IS NULL;

-- name: LockAlerts :one
-- Every copy of the API watches, but only one at a time speaks.
SELECT pg_try_advisory_xact_lock(8262545)::boolean;

-- name: SeeAlert :one
INSERT INTO alerts (name, title) VALUES ($1, $2) ON CONFLICT (name) DO UPDATE SET title = excluded.title RETURNING *;

-- name: AlertTold :exec
UPDATE alerts SET told_at = now() WHERE name = $1;

-- name: ClearAlerts :many
DELETE FROM alerts WHERE NOT (name = ANY(@still::text[])) RETURNING *;

-- name: Trouble :one
SELECT (SELECT count(*) FROM jobs WHERE created_at > now() - interval '15 minutes')::bigint AS jobs,
       (SELECT count(*) FROM jobs WHERE created_at > now() - interval '15 minutes' AND status = 'failed')::bigint AS failed,
       (SELECT count(*) FROM jobs WHERE status = 'queued' AND created_at < now() - interval '10 minutes')::bigint AS late,
       (SELECT count(*) FROM payment_events WHERE processed_at IS NULL AND received_at < now() - interval '15 minutes')::bigint AS notices;

-- name: EraseWorkspace :execrows
-- Payments and credits stay, because the law wants accounts kept. Nothing in them says who it was.
WITH people AS (
  UPDATE users SET name = 'Deleted', email = NULL, email_verified = false, image = NULL, google_id = NULL, updated_at = now()
   WHERE id IN (SELECT user_id FROM workspace_members WHERE workspace_members.workspace_id = $1) RETURNING id),
 sessions_gone AS (DELETE FROM sessions WHERE user_id IN (SELECT id FROM people)),
 telegram_gone AS (DELETE FROM telegram_accounts WHERE telegram_accounts.workspace_id = $1),
 links_gone AS (DELETE FROM link_codes WHERE link_codes.workspace_id = $1),
 keys_gone AS (UPDATE api_keys SET revoked_at = coalesce(revoked_at, now()), name = '' WHERE api_keys.workspace_id = $1),
 hooks_gone AS (DELETE FROM webhook_endpoints WHERE webhook_endpoints.workspace_id = $1),
 words_gone AS (DELETE FROM pronunciation_dicts WHERE pronunciation_dicts.workspace_id = $1),
 yes_gone AS (UPDATE voice_consents SET speaker_name = 'Deleted', accepted_ip = NULL
                 WHERE voice_id IN (SELECT voices.id FROM voices WHERE voices.workspace_id = $1)),
 hearts_gone AS (DELETE FROM voice_favourites WHERE voice_favourites.workspace_id = $1),
 guests_gone AS (DELETE FROM voice_guests WHERE voice_guests.workspace_id = $1),
 work_gone AS (UPDATE jobs SET input = '{}', result = NULL, title = '', removed_at = coalesce(removed_at, now()) WHERE jobs.workspace_id = $1),
 files_gone AS (UPDATE assets SET delete_after = now() WHERE assets.workspace_id = $1)
UPDATE workspaces SET status = 'deleted', name = 'Deleted' WHERE workspaces.id = $1 AND status <> 'deleted';

-- name: OwnVoices :many
SELECT id FROM voices WHERE workspace_id = $1 AND deleted_at IS NULL AND status = 'ready';
