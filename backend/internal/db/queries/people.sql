-- name: UpdateGoogleUser :one
UPDATE users SET name = @name, image = @image, updated_at = now() WHERE google_id = @google_id::text RETURNING id;

-- name: SaveUser :one
-- Joins an earlier account with the same address. Returns nothing if that account belongs to a
-- different Google account, which happens when an address is given to someone new.
INSERT INTO users (name, email, email_verified, image, google_id)
VALUES (@name, @email::text, true, @image, @google_id::text)
ON CONFLICT (lower(email)) DO UPDATE
   SET google_id = excluded.google_id, image = excluded.image, email_verified = true, updated_at = now()
 WHERE users.google_id IS NULL OR users.google_id = excluded.google_id
RETURNING id, (xmax = 0)::boolean AS created;

-- name: AddOwner :exec
INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'owner');

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3);

-- name: FindSession :one
SELECT u.name, u.email, u.image, u.role, m.workspace_id,
       EXISTS (SELECT 1 FROM subscriptions b WHERE b.workspace_id = m.workspace_id
                  AND b.status = 'active' AND b.current_period_end > now()) AS active,
       EXISTS (SELECT 1 FROM subscriptions b WHERE b.workspace_id = m.workspace_id
                  AND b.current_period_start IS NOT NULL) AS returning
  FROM sessions s JOIN users u ON u.id = s.user_id JOIN workspace_members m ON m.user_id = u.id
 WHERE s.token_hash = $1 AND s.expires_at > now()
 ORDER BY m.created_at LIMIT 1;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: ForgetOldSessions :exec
DELETE FROM sessions WHERE expires_at < now();

-- name: LockTelegramPerson :exec
-- Signing in twice at once must not make two accounts.
SELECT pg_advisory_xact_lock(8262544, hashint8(@telegram_id::bigint));

-- name: GetTelegramAccount :one
SELECT workspace_id, user_id FROM telegram_accounts WHERE telegram_user_id = $1;

-- name: UpdatePerson :exec
UPDATE users SET name = $2, image = $3, updated_at = now() WHERE id = $1;

-- name: CreatePerson :one
INSERT INTO users (name, image) VALUES ($1, $2) RETURNING id;

-- name: SaveTelegramAccount :exec
-- A private chat with the bot has the same id as the person.
INSERT INTO telegram_accounts (telegram_user_id, workspace_id, user_id, chat_id)
VALUES (@telegram_id, @workspace_id, @user_id::uuid, @telegram_id)
ON CONFLICT (telegram_user_id) DO UPDATE SET user_id = excluded.user_id;
