-- name: CreateExample :one
INSERT INTO examples (name) VALUES (sqlc.arg(name)::text) RETURNING *;

-- name: GetExample :one
SELECT * FROM examples WHERE id = sqlc.arg(id)::uuid;
