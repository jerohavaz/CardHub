-- name: CreateRefreshSession :execrows
INSERT INTO refresh_sessions (user_id, token_hash, expires_at)
SELECT id, sqlc.arg(token_hash)::text, sqlc.arg(expires_at)::timestamptz
FROM users WHERE id = sqlc.arg(user_id)::uuid AND is_active = TRUE;

-- name: RotateRefreshSession :one
UPDATE refresh_sessions AS s SET token_hash = sqlc.arg(new_token_hash)::text,
expires_at = sqlc.arg(expires_at)::timestamptz
FROM users AS u
WHERE s.token_hash = sqlc.arg(old_token_hash)::text AND s.user_id = u.id AND u.is_active = TRUE
AND s.revoked_at IS NULL AND s.expires_at > NOW() AND sqlc.arg(expires_at)::timestamptz > NOW()
RETURNING s.user_id;

-- name: RevokeRefreshSession :exec
UPDATE refresh_sessions SET revoked_at = NOW()
WHERE token_hash = sqlc.arg(token_hash)::text AND revoked_at IS NULL;

-- name: RevokeAllRefreshSessions :exec
UPDATE refresh_sessions SET revoked_at = NOW()
WHERE user_id = sqlc.arg(user_id)::uuid AND revoked_at IS NULL;
