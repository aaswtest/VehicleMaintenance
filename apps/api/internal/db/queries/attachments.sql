-- name: CreateAttachment :one
INSERT INTO attachments (
    id, account_id, vehicle_id, service_record_id, kind, object_key, mime,
    byte_size, sha256, original_filename
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetAttachment :one
SELECT * FROM attachments WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL;

-- name: MarkAttachmentUploaded :one
UPDATE attachments SET status = 'uploaded'
WHERE id = sqlc.arg('id') AND account_id = sqlc.arg('account_id') AND deleted_at IS NULL AND status = 'pending'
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
-- Queue a final sweep after the PUT URL expires, even for a deleted upload.
UPDATE attachments SET deleted_at = now(), status = 'pending'
WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: RejectAttachment :exec
UPDATE attachments SET status = 'failed'
WHERE id = $1 AND account_id = $2 AND status = 'pending';

-- name: ClaimExpiredUploads :many
UPDATE attachments SET status = CASE WHEN deleted_at IS NULL THEN 'failed' ELSE 'pending' END
WHERE id IN (
    SELECT a.id FROM attachments a
    WHERE a.status IN ('pending','failed') AND a.created_at < $1
      AND (a.status = 'pending' OR a.deleted_at IS NULL)
    ORDER BY a.updated_at LIMIT 500 FOR UPDATE SKIP LOCKED
) AND status IN ('pending','failed')
RETURNING id, object_key;

-- name: FinishUploadCleanup :exec
UPDATE attachments SET deleted_at = COALESCE(deleted_at, now()), status = 'failed'
WHERE id = $1 AND (status = 'failed' OR deleted_at IS NOT NULL);
