-- name: CreateAttachment :one
INSERT INTO attachments (
    id, account_id, vehicle_id, service_record_id, kind, object_key, mime,
    byte_size, sha256, original_filename
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetAttachment :one
SELECT * FROM attachments WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL;

-- name: MarkAttachmentUploaded :one
UPDATE attachments SET status = 'uploaded', byte_size = COALESCE(sqlc.narg('byte_size'), byte_size)
WHERE id = sqlc.arg('id') AND account_id = sqlc.arg('account_id') AND deleted_at IS NULL
RETURNING *;

-- name: ListAttachmentsForVehicle :many
SELECT * FROM attachments
WHERE vehicle_id = $1 AND account_id = $2 AND deleted_at IS NULL
ORDER BY created_at DESC;

-- name: ListAttachmentsForServiceRecord :many
SELECT * FROM attachments
WHERE service_record_id = $1 AND account_id = $2 AND deleted_at IS NULL
ORDER BY created_at DESC;

-- name: SoftDeleteAttachment :one
UPDATE attachments SET deleted_at = now()
WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL
RETURNING *;
