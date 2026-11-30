
-- ============================================================
-- Session Creation
-- ============================================================

-- name: CreateRefreshSession :execrows
-- Creates a refresh session only for an existing, active user.
-- Stores the token hash rather than the plaintext refresh token.
INSERT INTO refresh_sessions (
    user_id,
    token_hash,
    expires_at
)
SELECT
    id,
    sqlc.arg(token_hash)::text,
    sqlc.arg(expires_at)::timestamptz
FROM users
WHERE id = sqlc.arg(user_id)::uuid
  AND is_active = TRUE;


-- ============================================================
-- Session Rotation
-- ============================================================

-- name: RotateRefreshSession :one
-- Atomically replaces the existing token hash and expiration.
-- Only active, unexpired and non-revoked sessions belonging
-- to active users are eligible for rotation.
--
-- Matching the previous token hash prevents concurrent requests
-- from successfully rotating the same refresh token twice.
UPDATE refresh_sessions AS s
SET
    token_hash = sqlc.arg(new_token_hash)::text,
    expires_at = sqlc.arg(expires_at)::timestamptz
FROM users AS u
WHERE s.token_hash = sqlc.arg(old_token_hash)::text
  AND s.user_id = u.id
  AND u.is_active = TRUE
  AND s.revoked_at IS NULL
  AND s.expires_at > NOW()
  AND sqlc.arg(expires_at)::timestamptz > NOW()
RETURNING s.user_id;


-- ============================================================
-- Session Revocation
-- ============================================================

-- name: RevokeRefreshSession :exec
-- Revokes an individual refresh session.
-- Repeated logout requests leave the revocation time unchanged.
UPDATE refresh_sessions
SET revoked_at = NOW()
WHERE token_hash = sqlc.arg(token_hash)::text
  AND revoked_at IS NULL;

-- name: RevokeAllRefreshSessions :exec
-- Revokes all non-revoked refresh sessions belonging to a user.
-- Used for global logout and completed email changes.
UPDATE refresh_sessions
SET revoked_at = NOW()
WHERE user_id = sqlc.arg(user_id)::uuid
  AND revoked_at IS NULL;
