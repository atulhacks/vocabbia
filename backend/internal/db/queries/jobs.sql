-- name: LockSlots :exec
SELECT pg_advisory_xact_lock(8262543);

-- name: DropExpiredSlots :exec
DELETE FROM speech_slots WHERE expires_at < now();

-- name: CountSlots :one
SELECT count(*)::int AS total, (count(*) FILTER (WHERE lane = 'job'))::int AS jobs,
       (count(*) FILTER (WHERE workspace_id = $1))::int AS own
  FROM speech_slots;

-- name: TakeSlot :exec
INSERT INTO speech_slots (holder, workspace_id, lane, expires_at)
VALUES ($1, $2, $3, now() + interval '5 minutes');

-- name: FreeSlot :exec
DELETE FROM speech_slots WHERE holder = $1;

-- name: CreateJob :one
-- Returns nothing when this idempotency key was already used.
INSERT INTO jobs (id, workspace_id, api_key_id, kind, source, status, voice_id, title, input,
                  idempotency_key, request_hash, background, started_at)
VALUES (@id, @workspace_id, @api_key_id, @kind, @source, @status, @voice_id, @title, @input,
        @idempotency_key, @request_hash, @status = 'queued', CASE WHEN @status = 'running' THEN now() END)
ON CONFLICT (workspace_id, idempotency_key) DO NOTHING
RETURNING id;

-- name: GetJobByIdempotencyKey :one
SELECT * FROM jobs WHERE workspace_id = $1 AND idempotency_key = $2;

-- name: GetJob :one
SELECT * FROM jobs WHERE id = $1 AND workspace_id = $2 AND removed_at IS NULL;

-- name: GetJobForWork :one
SELECT * FROM jobs WHERE id = $1;

-- name: ListJobs :many
-- The words are looked for in what was said and in what was heard.
SELECT * FROM jobs
 WHERE workspace_id = $1 AND removed_at IS NULL AND (sqlc.narg(before)::uuid IS NULL OR id < sqlc.narg(before))
   AND (@kind::text = '' OR kind = @kind)
   AND (@source::text = '' OR source = @source)
   AND (@search::text = '' OR strpos(lower(title || ' ' || coalesce(input->>'text', '') || ' ' || coalesce(result->>'text', '')), lower(@search)) > 0)
 ORDER BY id DESC LIMIT $2;

-- name: StartJob :execrows
UPDATE jobs SET status = 'running', started_at = coalesce(started_at, now())
 WHERE id = $1 AND status IN ('queued', 'running');

-- name: SetJobProgress :exec
UPDATE jobs SET result = $2 WHERE id = $1 AND status = 'running';

-- name: SetTranscript :exec
UPDATE jobs SET title = $2, result = $3 WHERE id = $1 AND status = 'running';

-- name: CancelJob :execrows
UPDATE jobs SET status = 'cancelled', finished_at = now(), credits_used = 0, idempotency_key = NULL
 WHERE id = $1 AND workspace_id = $2 AND status = 'queued';

-- name: SucceedJob :one
UPDATE jobs SET status = 'succeeded', finished_at = now(), credits_used = $2, output_asset_id = $3
 WHERE id = $1 AND status IN ('queued', 'running')
RETURNING *;

-- name: FailJob :one
-- The idempotency key is given up, so the same request can be tried again.
UPDATE jobs SET status = 'failed', finished_at = now(), credits_used = 0, error_code = $2, idempotency_key = NULL
 WHERE id = $1 AND status IN ('queued', 'running') RETURNING *;

-- name: AttachAudio :exec
UPDATE jobs SET output_asset_id = $2 WHERE id = $1;

-- name: CountUsage :exec
INSERT INTO usage_daily (workspace_id, day, kind, source, jobs, credits)
VALUES ($1, (now() AT TIME ZONE 'UTC')::date, $2, $3, 1, $4)
ON CONFLICT (workspace_id, day, kind, source)
DO UPDATE SET jobs = usage_daily.jobs + 1, credits = usage_daily.credits + excluded.credits;

-- name: ListUsage :many
SELECT (day::timestamp AT TIME ZONE 'UTC')::timestamptz AS day, sum(jobs)::bigint AS jobs, sum(credits)::bigint AS credits
  FROM usage_daily WHERE workspace_id = $1 AND day > (now() AT TIME ZONE 'UTC')::date - @days::int
   AND (@source::text = '' OR source = @source)
 GROUP BY day ORDER BY day;

-- name: StaleReservations :many
SELECT id FROM credit_reservations WHERE status = 'held' AND expires_at < now() LIMIT 200;

-- name: CreateAsset :one
INSERT INTO assets (workspace_id, kind, storage_key, content_type, bytes, duration_ms, delete_after)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id;

-- name: GetAsset :one
SELECT * FROM assets WHERE id = $1 AND workspace_id = $2;

-- name: ExpiredAssets :many
SELECT id, storage_key FROM assets WHERE delete_after < now() LIMIT 200;

-- name: DeleteAsset :exec
DELETE FROM assets WHERE id = $1;

-- name: RemoveJob :execrows
-- Work in progress stays: its credits are still held.
UPDATE jobs SET removed_at = now()
 WHERE id = $1 AND workspace_id = $2 AND removed_at IS NULL AND status NOT IN ('queued', 'running');

-- name: RestoreJob :execrows
UPDATE jobs SET removed_at = NULL WHERE id = $1 AND workspace_id = $2 AND removed_at > now() - interval '1 day';

-- name: WipeRemovedJobs :exec
-- What was written and heard goes. The row stays, because credits point to it.
WITH wiped AS (
  UPDATE jobs SET input = '{}', result = NULL, title = ''
   WHERE removed_at < now() - interval '1 day' AND input <> '{}'
  RETURNING output_asset_id)
UPDATE assets SET delete_after = now() WHERE id IN (SELECT output_asset_id FROM wiped);

-- name: LatestVoiceAudio :one
SELECT output_asset_id::uuid FROM jobs
 WHERE workspace_id = $1 AND voice_id = $2 AND output_asset_id IS NOT NULL AND removed_at IS NULL
 ORDER BY id DESC LIMIT 1;
