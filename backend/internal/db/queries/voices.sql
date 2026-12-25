-- name: GetVoice :one
-- A voice this workspace may use: its own, one from the library, or one that was shared with it.
SELECT * FROM voices WHERE id = $1 AND deleted_at IS NULL AND (voices.workspace_id = $2 OR voices.workspace_id IS NULL
   OR EXISTS (SELECT 1 FROM voice_guests g WHERE g.voice_id = voices.id AND g.workspace_id = $2));

-- name: ListVoices :many
SELECT sqlc.embed(voices), (f.voice_id IS NOT NULL)::boolean AS favourite
  FROM voices LEFT JOIN voice_favourites f ON f.voice_id = voices.id AND f.workspace_id = @workspace_id::uuid
 WHERE deleted_at IS NULL AND status = 'ready' AND (voices.workspace_id = @workspace_id OR voices.workspace_id IS NULL
        OR EXISTS (SELECT 1 FROM voice_guests g WHERE g.voice_id = voices.id AND g.workspace_id = @workspace_id))
   AND (@owner::text = '' OR @owner = CASE WHEN voices.workspace_id IS NULL THEN 'library'
        WHEN voices.workspace_id = @workspace_id THEN 'mine' ELSE 'shared' END)
   AND (@country::text = '' OR country = @country)
   AND (@accent::text = '' OR accents @> jsonb_build_array(jsonb_build_object('locale', @accent::text)))
   AND (NOT @favourites::boolean OR f.voice_id IS NOT NULL)
   AND (@language::text = '' OR language = @language)
   AND (@gender::text = '' OR gender = @gender)
   AND (@search::text = '' OR strpos(lower(name || ' ' || tagline || ' ' || description), lower(@search)) > 0)
   AND (@after_name::text = '' OR (lower(name), id) > (@after_name, @after_id::uuid))
 ORDER BY lower(name), id LIMIT @page_size;

-- name: LockWorkspace :exec
SELECT 1 FROM workspaces WHERE id = $1 FOR UPDATE;

-- name: CountOwnVoices :one
SELECT count(*)::int FROM voices
 WHERE workspace_id = $1 AND deleted_at IS NULL AND status IN ('creating', 'ready');

-- name: CreateVoice :one
INSERT INTO voices (workspace_id, kind, name, description, language, look, status)
VALUES ($1, 'instant_clone', $2, $3, $4, $5, 'creating') RETURNING *;

-- name: RecordConsent :exec
INSERT INTO voice_consents (voice_id, speaker, speaker_name, statement_version, statement_text,
                            consent_asset_id, accepted_via, accepted_ip)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: VoiceReady :one
UPDATE voices SET status = 'ready', provider_voice_id = $2 WHERE id = $1 AND status = 'creating' RETURNING *;

-- name: VoiceFailed :exec
UPDATE voices SET status = 'failed', deleted_at = now() WHERE id = $1 AND status = 'creating';

-- name: FailStuckVoices :exec
UPDATE voices SET status = 'failed', deleted_at = now()
 WHERE status = 'creating' AND created_at < now() - interval '15 minutes';

-- name: UpdateVoice :one
UPDATE voices SET name = coalesce(sqlc.narg(name), name), description = coalesce(sqlc.narg(description), description),
                  look = coalesce(sqlc.narg(look), look), gender = coalesce(sqlc.narg(gender), gender),
                  tagline = coalesce(sqlc.narg(tagline), tagline)
 WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL AND status = 'ready' RETURNING *;

-- name: StartDeletingVoice :one
UPDATE voices SET status = 'deleting', deleted_at = now()
 WHERE id = $1 AND workspace_id = $2 AND deleted_at IS NULL AND status = 'ready' RETURNING provider_voice_id;

-- name: VoiceDeleted :exec
UPDATE voices SET status = 'deleted' WHERE provider_voice_id = @provider_voice_id::text AND status = 'deleting';

-- name: SaveLibraryVoice :exec
INSERT INTO voices (provider_voice_id, kind, name, tagline, description, language, gender, accents, country, status)
VALUES (@provider_voice_id::text, 'library', @name, @tagline, @description, @language, @gender, @accents, @country, 'ready')
ON CONFLICT (provider, provider_voice_id) DO UPDATE
   SET name = excluded.name, tagline = excluded.tagline, description = excluded.description, language = excluded.language,
       gender = excluded.gender, accents = excluded.accents, country = excluded.country, status = 'ready', deleted_at = NULL
 WHERE voices.kind = 'library';

-- name: RetireLibraryVoices :execrows
-- Library voices the provider no longer lists stop being offered.
UPDATE voices SET status = 'deleted', deleted_at = now()
 WHERE kind = 'library' AND deleted_at IS NULL AND NOT (provider_voice_id = ANY(@listed::text[]));

-- name: AddFavourite :exec
INSERT INTO voice_favourites (workspace_id, voice_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: DropFavourite :exec
DELETE FROM voice_favourites WHERE workspace_id = $1 AND voice_id = $2;

-- name: IsFavourite :one
SELECT EXISTS (SELECT 1 FROM voice_favourites WHERE workspace_id = $1 AND voice_id = $2)::boolean;
