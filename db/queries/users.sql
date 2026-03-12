-- name: CreateUser :one
INSERT INTO users (id, username, instance_domain)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetUserByID :one
SELECT *
FROM users
WHERE id = $1;

-- name: GetUserByHandle :one
SELECT *
FROM users
WHERE username = $1 AND instance_domain = $2;
