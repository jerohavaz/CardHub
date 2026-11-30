
-- ============================================================
-- Request Creation
-- ============================================================

-- name: CreateEmailChange :one
-- Creates a request only for an active account whose current
-- email address still matches the expected address.
INSERT INTO email_change_requests (
    user_id,
    current_email,
    new_email,
    expires_at
)
SELECT
    id,
    lower(sqlc.arg(current_email)::text),
    lower(sqlc.arg(new_email)::text),
    sqlc.arg(expires_at)::timestamptz
FROM users
WHERE id = sqlc.arg(user_id)::uuid
  AND is_active
  AND lower(email) = lower(sqlc.arg(current_email)::text)
RETURNING *;


-- ============================================================
-- Request Retrieval and Locking
-- ============================================================

-- name: GetEmailChange :one
SELECT *
FROM email_change_requests
WHERE id = sqlc.arg(id)::uuid;

-- name: LockEmailChange :one
-- Prevents concurrent modifications of the same request
-- until the surrounding transaction completes.
SELECT *
FROM email_change_requests
WHERE id = sqlc.arg(id)::uuid
FOR UPDATE;


-- ============================================================
-- Request Cancellation
-- ============================================================

-- name: CancelPendingEmailChanges :exec
-- Cancels all unfinished requests for a user, including expired
-- requests, before a new email change request is created.
UPDATE email_change_requests
SET cancelled_at = NOW()
WHERE user_id = sqlc.arg(user_id)::uuid
  AND completed_at IS NULL
  AND cancelled_at IS NULL;


-- ============================================================
-- Request Authorization
-- ============================================================

-- name: AuthorizeEmailChange :execrows
-- Authorizes a pending request after verification of the
-- current email address. Authorization is single-use.
UPDATE email_change_requests
SET authorized_at = clock_timestamp()
WHERE id = sqlc.arg(id)::uuid
  AND user_id = sqlc.arg(user_id)::uuid
  AND authorized_at IS NULL
  AND completed_at IS NULL
  AND cancelled_at IS NULL
  AND expires_at > clock_timestamp();


-- ============================================================
-- Request Completion
-- ============================================================

-- name: CompleteEmailChange :execrows
-- Completes an authorized request after verification of the
-- new email address. Rejects expired or finalized requests.
UPDATE email_change_requests
SET completed_at = clock_timestamp()
WHERE id = sqlc.arg(id)::uuid
  AND user_id = sqlc.arg(user_id)::uuid
  AND authorized_at IS NOT NULL
  AND completed_at IS NULL
  AND cancelled_at IS NULL
  AND expires_at > clock_timestamp();
