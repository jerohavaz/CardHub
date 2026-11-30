-- name: GetUserByID :one
SELECT * FROM users WHERE id = sqlc.arg(id)::uuid;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE lower(email) = lower(sqlc.arg(email)::text);

-- name: LockUserByID :one
SELECT * FROM users WHERE id = sqlc.arg(id)::uuid FOR UPDATE;

-- name: InsertVerifiedUser :exec
INSERT INTO users (email, email_verified_at)
VALUES (lower(sqlc.arg(email)::text), NOW())
ON CONFLICT (lower(email)) DO NOTHING;

-- name: LockUserByEmail :one
SELECT * FROM users WHERE lower(email) = lower(sqlc.arg(email)::text) FOR UPDATE;

-- name: ClaimUsername :one
UPDATE users SET username = sqlc.narg(username)::text, updated_at = NOW()
WHERE id = sqlc.arg(id)::uuid AND is_active AND username IS NULL
RETURNING *;

-- name: UpdateUserEmail :one
UPDATE users SET email = lower(sqlc.arg(new_email)::text), email_verified_at = NOW(), updated_at = NOW()
WHERE id = sqlc.arg(id)::uuid AND is_active AND lower(email) = lower(sqlc.arg(current_email)::text)
RETURNING *;
