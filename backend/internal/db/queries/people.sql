-- name: UpdateGoogleUser :one
UPDATE users SET name = @name, image = @image, updated_at = now() WHERE google_id = @google_id::text RETURNING id;

-- name: SaveUser :one
-- Joins an earlier account with the same address. Returns nothing if that account belongs to a
-- different Google account, which happens when an address is given to someone new.
INSERT INTO users (name, email, email_verified, image, google_id)
VALUES (@name, @email, true, @image, @google_id::text)
ON CONFLICT (lower(email)) DO UPDATE
   SET google_id = excluded.google_id, image = excluded.image, email_verified = true, updated_at = now()
 WHERE users.google_id IS NULL OR users.google_id = excluded.google_id
RETURNING id, (xmax = 0)::boolean AS created;

-- name: AddOwner :exec
INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'owner');

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3);

-- name: FindSession :one
SELECT u.name, u.email, u.image, m.workspace_id
  FROM sessions s JOIN users u ON u.id = s.user_id JOIN workspace_members m ON m.user_id = u.id
 WHERE s.token_hash = $1 AND s.expires_at > now()
 ORDER BY m.created_at LIMIT 1;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: ForgetOldSessions :exec
DELETE FROM sessions WHERE expires_at < now();
