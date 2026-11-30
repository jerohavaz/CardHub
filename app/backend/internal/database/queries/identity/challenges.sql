-- name: LockAuthEmail :exec
SELECT pg_advisory_xact_lock(hashtextextended('cardwise:auth:' || sqlc.arg(email)::text, 0));

-- name: CreateAuthChallenge :one
INSERT INTO auth_challenges (id, email, purpose, email_change_request_id, code_mac, expires_at)
VALUES (sqlc.arg(id)::uuid, lower(sqlc.arg(email)::text), sqlc.arg(purpose)::text,
        sqlc.narg(email_change_request_id)::uuid, sqlc.arg(code_mac)::bytea, sqlc.arg(expires_at)::timestamptz)
RETURNING *;

-- name: GetAuthChallenge :one
SELECT * FROM auth_challenges WHERE id = sqlc.arg(id)::uuid;

-- name: LockAuthChallenge :one
SELECT * FROM auth_challenges WHERE id = sqlc.arg(id)::uuid FOR UPDATE;

-- name: CountRecentChallenges :one
SELECT count(*) FROM auth_challenges WHERE lower(email) = lower(sqlc.arg(email)::text) AND created_at >= sqlc.arg(since)::timestamptz;

-- name: CountRecentFailedAttempts :one
SELECT COALESCE(sum(failed_attempts), 0)::bigint FROM auth_challenges
WHERE lower(email) = lower(sqlc.arg(email)::text) AND created_at >= sqlc.arg(since)::timestamptz;

-- name: LastChallengeCreatedAt :one
SELECT created_at FROM auth_challenges
WHERE lower(email) = lower(sqlc.arg(email)::text) AND purpose = sqlc.arg(purpose)::text
ORDER BY created_at DESC LIMIT 1;

-- name: InvalidatePendingSignIn :exec
UPDATE auth_challenges SET invalidated_at = NOW()
WHERE lower(email) = lower(sqlc.arg(email)::text) AND purpose = 'sign_in' AND consumed_at IS NULL AND invalidated_at IS NULL;

-- name: InvalidatePendingEmailChange :exec
UPDATE auth_challenges SET invalidated_at = NOW()
WHERE email_change_request_id = sqlc.arg(request_id)::uuid AND purpose = sqlc.arg(purpose)::text
AND consumed_at IS NULL AND invalidated_at IS NULL;

-- name: InvalidateChallenge :exec
UPDATE auth_challenges SET invalidated_at = NOW()
WHERE id = sqlc.arg(id)::uuid AND consumed_at IS NULL AND invalidated_at IS NULL;

-- name: RecordChallengeFailure :execrows
UPDATE auth_challenges SET failed_attempts = failed_attempts + 1
WHERE id = sqlc.arg(id)::uuid AND consumed_at IS NULL AND invalidated_at IS NULL
AND expires_at > clock_timestamp() AND failed_attempts < sqlc.arg(max_attempts)::integer;

-- name: ConsumeChallenge :execrows
UPDATE auth_challenges SET consumed_at = clock_timestamp()
WHERE id = sqlc.arg(id)::uuid AND consumed_at IS NULL AND invalidated_at IS NULL
AND expires_at > clock_timestamp() AND failed_attempts < sqlc.arg(max_attempts)::integer;
