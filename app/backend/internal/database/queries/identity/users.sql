
-- ============================================================
-- User Retrieval
-- ============================================================

-- name: GetUserByID :one
SELECT *
FROM users
WHERE id = sqlc.arg(id)::uuid;

-- name: GetUserByEmail :one
-- Performs a case-insensitive lookup using the email index.
SELECT *
FROM users
WHERE lower(email) = lower(sqlc.arg(email)::text);


-- ============================================================
-- User Locking
-- ============================================================

-- name: LockUserByID :one
-- Locks an existing user before transactional account changes.
SELECT *
FROM users
WHERE id = sqlc.arg(id)::uuid
FOR UPDATE;

-- name: LockUserByEmail :one
-- Locks an existing user during passwordless authentication.
-- Does not acquire a row lock when the user does not yet exist.
SELECT *
FROM users
WHERE lower(email) = lower(sqlc.arg(email)::text)
FOR UPDATE;


-- ============================================================
-- Account Creation
-- ============================================================

-- name: InsertVerifiedUser :exec
-- Creates an account after successful email verification.
-- Existing accounts remain unchanged, allowing registration
-- and sign-in to share the same authentication flow.
INSERT INTO users (
    email,
    email_verified_at
)
VALUES (
    lower(sqlc.arg(email)::text),
    NOW()
)
ON CONFLICT (lower(email)) DO NOTHING;


-- ============================================================
-- Username Onboarding
-- ============================================================

-- name: ClaimUsername :one
-- Assigns a username during initial account onboarding.
-- Existing usernames cannot be overwritten by this operation.
UPDATE users
SET
    username = sqlc.narg(username)::text,
    updated_at = NOW()
WHERE id = sqlc.arg(id)::uuid
  AND is_active
  AND username IS NULL
RETURNING *;


-- ============================================================
-- Email Management
-- ============================================================

-- name: UpdateUserEmail :one
-- Updates the verified email address of an active account.
-- Requires the current address to match the expected value,
-- preventing stale email change requests from modifying it.
UPDATE users
SET
    email = lower(sqlc.arg(new_email)::text),
    email_verified_at = NOW(),
    updated_at = NOW()
WHERE id = sqlc.arg(id)::uuid
  AND is_active
  AND lower(email) = lower(sqlc.arg(current_email)::text)
RETURNING *;
