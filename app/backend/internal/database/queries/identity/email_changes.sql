-- name: CreateEmailChange :one
INSERT INTO email_change_requests (user_id, current_email, new_email, expires_at)
SELECT id, lower(sqlc.arg(current_email)::text), lower(sqlc.arg(new_email)::text), sqlc.arg(expires_at)::timestamptz
FROM users WHERE id = sqlc.arg(user_id)::uuid AND is_active AND lower(email) = lower(sqlc.arg(current_email)::text)
RETURNING *;

-- name: GetEmailChange :one
SELECT * FROM email_change_requests WHERE id = sqlc.arg(id)::uuid;

-- name: LockEmailChange :one
SELECT * FROM email_change_requests WHERE id = sqlc.arg(id)::uuid FOR UPDATE;

-- name: CancelPendingEmailChanges :exec
UPDATE email_change_requests SET cancelled_at = NOW()
WHERE user_id = sqlc.arg(user_id)::uuid AND completed_at IS NULL AND cancelled_at IS NULL;

-- name: AuthorizeEmailChange :execrows
UPDATE email_change_requests SET authorized_at = clock_timestamp()
WHERE id = sqlc.arg(id)::uuid AND user_id = sqlc.arg(user_id)::uuid AND authorized_at IS NULL
AND completed_at IS NULL AND cancelled_at IS NULL AND expires_at > clock_timestamp();

-- name: CompleteEmailChange :execrows
UPDATE email_change_requests SET completed_at = clock_timestamp()
WHERE id = sqlc.arg(id)::uuid AND user_id = sqlc.arg(user_id)::uuid AND authorized_at IS NOT NULL
AND completed_at IS NULL AND cancelled_at IS NULL AND expires_at > clock_timestamp();
