-- name: Beat :exec
INSERT INTO heartbeats (name, beat_at) VALUES ($1, now())
ON CONFLICT (name) DO UPDATE SET beat_at = now();

-- name: IsBeating :one
SELECT EXISTS (
  SELECT 1 FROM heartbeats WHERE name = @name AND beat_at > now() - @within::interval
)::boolean;
