-- name: CountWebhooks :one
SELECT count(*)::int FROM webhook_endpoints WHERE workspace_id = $1;

-- name: CreateWebhook :one
INSERT INTO webhook_endpoints (id, workspace_id, url, secret_encrypted, events) VALUES ($1, $2, $3, $4, $5) RETURNING *;

-- name: ListWebhooks :many
SELECT * FROM webhook_endpoints WHERE workspace_id = $1 ORDER BY id;

-- name: GetWebhook :one
SELECT * FROM webhook_endpoints WHERE id = $1 AND workspace_id = $2;

-- name: DeleteWebhook :execrows
DELETE FROM webhook_endpoints WHERE id = $1 AND workspace_id = $2;

-- name: EnableWebhook :execrows
UPDATE webhook_endpoints SET disabled_at = NULL, failing_since = NULL WHERE id = $1 AND workspace_id = $2;

-- name: WebhooksFor :many
SELECT id FROM webhook_endpoints WHERE workspace_id = $1 AND disabled_at IS NULL AND @event::text = ANY(events);

-- name: CreateDelivery :exec
INSERT INTO webhook_deliveries (id, endpoint_id, event_type, payload) VALUES ($1, $2, $3, $4);

-- name: GetDelivery :one
SELECT sqlc.embed(d), sqlc.embed(e)
  FROM webhook_deliveries d JOIN webhook_endpoints e ON e.id = d.endpoint_id WHERE d.id = $1;

-- name: ListDeliveries :many
SELECT * FROM webhook_deliveries WHERE endpoint_id = $1 ORDER BY id DESC LIMIT 20;

-- name: SaveTry :one
UPDATE webhook_deliveries SET attempts = attempts + 1, response_status = $2, problem = $3, tried_at = now(),
       delivered_at = CASE WHEN @delivered::boolean THEN now() END, gave_up = @gave_up
 WHERE id = $1 RETURNING *;

-- name: WebhookWorks :exec
UPDATE webhook_endpoints SET failing_since = NULL WHERE id = $1;

-- name: WebhookFails :exec
-- Gone means the server said it never wants to hear from us again.
UPDATE webhook_endpoints SET failing_since = coalesce(failing_since, now()),
       disabled_at = CASE WHEN @gone::boolean OR failing_since < now() - interval '5 days' THEN now() END
 WHERE id = $1 AND disabled_at IS NULL;

-- name: ForgetOldDeliveries :exec
DELETE FROM webhook_deliveries WHERE created_at < now() - interval '30 days';
