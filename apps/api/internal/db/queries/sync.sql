-- Delta sync. Each query is a keyset scan over (updated_at, id) scoped to the
-- account, and deliberately does NOT filter deleted_at: tombstones must reach
-- the client so a delete propagates. Written as an explicit OR rather than a row
-- comparison so the planner uses the *_sync_idx index.

-- name: SyncVehicles :many
SELECT * FROM vehicles
WHERE account_id = sqlc.arg('account_id')
  AND (updated_at > sqlc.arg('since_updated_at')
       OR (updated_at = sqlc.arg('since_updated_at') AND id > sqlc.arg('since_id')))
ORDER BY updated_at, id
LIMIT sqlc.arg('row_limit');

-- name: SyncOdometerReadings :many
SELECT * FROM odometer_readings
WHERE account_id = sqlc.arg('account_id')
  AND (updated_at > sqlc.arg('since_updated_at')
       OR (updated_at = sqlc.arg('since_updated_at') AND id > sqlc.arg('since_id')))
ORDER BY updated_at, id
LIMIT sqlc.arg('row_limit');

-- name: SyncMaintItems :many
SELECT * FROM maint_items
WHERE account_id = sqlc.arg('account_id')
  AND (updated_at > sqlc.arg('since_updated_at')
       OR (updated_at = sqlc.arg('since_updated_at') AND id > sqlc.arg('since_id')))
ORDER BY updated_at, id
LIMIT sqlc.arg('row_limit');

-- name: SyncServiceRecords :many
SELECT * FROM service_records
WHERE account_id = sqlc.arg('account_id')
  AND (updated_at > sqlc.arg('since_updated_at')
       OR (updated_at = sqlc.arg('since_updated_at') AND id > sqlc.arg('since_id')))
ORDER BY updated_at, id
LIMIT sqlc.arg('row_limit');

-- name: SyncPartLines :many
SELECT * FROM part_lines
WHERE account_id = sqlc.arg('account_id')
  AND (updated_at > sqlc.arg('since_updated_at')
       OR (updated_at = sqlc.arg('since_updated_at') AND id > sqlc.arg('since_id')))
ORDER BY updated_at, id
LIMIT sqlc.arg('row_limit');

-- name: SyncAttachments :many
SELECT * FROM attachments
WHERE account_id = sqlc.arg('account_id')
  AND (updated_at > sqlc.arg('since_updated_at')
       OR (updated_at = sqlc.arg('since_updated_at') AND id > sqlc.arg('since_id')))
ORDER BY updated_at, id
LIMIT sqlc.arg('row_limit');
