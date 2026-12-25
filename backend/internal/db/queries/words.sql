-- name: GetWords :one
-- Everyone has one list of words. The provider keeps a copy, which it reads while it speaks.
SELECT provider_dict_id, items FROM pronunciation_dicts WHERE workspace_id = $1 AND name = 'words';

-- name: SaveWords :exec
INSERT INTO pronunciation_dicts (workspace_id, name, provider_dict_id, items) VALUES ($1, 'words', @provider_dict_id::text, $2)
ON CONFLICT (workspace_id, name) DO UPDATE SET provider_dict_id = excluded.provider_dict_id, items = excluded.items, updated_at = now();

-- name: ShareVoice :one
INSERT INTO voice_shares (voice_id, code) VALUES ($1, $2)
ON CONFLICT (voice_id) DO UPDATE SET code = voice_shares.code RETURNING code;

-- name: GetShare :one
SELECT code, (SELECT count(*) FROM voice_guests g WHERE g.voice_id = s.voice_id)::int AS guests FROM voice_shares s WHERE s.voice_id = $1;

-- name: StopSharing :exec
DELETE FROM voice_shares WHERE voice_id = $1;

-- name: FindShare :one
SELECT sqlc.embed(v), w.name AS owner FROM voice_shares s JOIN voices v ON v.id = s.voice_id JOIN workspaces w ON w.id = v.workspace_id
 WHERE s.code = $1 AND v.deleted_at IS NULL AND v.status = 'ready' AND w.status = 'active';

-- name: AddGuest :exec
INSERT INTO voice_guests (workspace_id, voice_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: RemoveGuest :execrows
DELETE FROM voice_guests WHERE workspace_id = $1 AND voice_id = $2;

-- name: SetAccents :one
UPDATE voices SET accents = $2 WHERE id = $1 RETURNING *;

-- name: Totals :one
SELECT w.created_at,
       coalesce((SELECT sum(jobs) FROM usage_daily u WHERE u.workspace_id = w.id AND u.kind = 'speech'), 0)::bigint AS clips,
       coalesce((SELECT sum(credits) FROM usage_daily u WHERE u.workspace_id = w.id AND u.kind = 'speech'), 0)::bigint AS characters,
       coalesce((SELECT sum(credits) FROM usage_daily u WHERE u.workspace_id = w.id AND u.kind = 'transcription'), 0)::bigint AS seconds,
       (SELECT count(*) FROM voices v WHERE v.workspace_id = w.id AND v.deleted_at IS NULL AND v.status = 'ready')::int AS voices
  FROM workspaces w WHERE w.id = $1;
