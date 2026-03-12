-- name: CreateNode :one
INSERT INTO nodes (id, user_id, parent_id, name, kind)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: CreateBlob :one
INSERT INTO blobs (hash, size_bytes, storage_path)
VALUES ($1, $2, $3)
ON CONFLICT (hash) DO UPDATE SET hash = EXCLUDED.hash
RETURNING *;

-- name: CreateFileRevision :one
INSERT INTO file_revisions (id, node_id, blob_hash, contributor_user_id, message)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: AddFileRevisionParent :exec
INSERT INTO file_revision_parents (revision_id, parent_revision_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: ListFileRevisions :many
SELECT fr.*
FROM file_revisions fr
WHERE fr.node_id = $1
ORDER BY fr.created_at DESC;
