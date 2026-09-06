-- name: UpsertOdometerReading :one
INSERT INTO odometer_readings (id, account_id, vehicle_id, recorded_on, odometer_meters, source, service_record_id, note)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (id) DO UPDATE SET
    recorded_on       = EXCLUDED.recorded_on,
    odometer_meters   = EXCLUDED.odometer_meters,
    source            = EXCLUDED.source,
    service_record_id = EXCLUDED.service_record_id,
    note              = EXCLUDED.note,
    deleted_at        = NULL
WHERE odometer_readings.account_id = EXCLUDED.account_id
RETURNING *;

-- name: GetOdometerReading :one
SELECT * FROM odometer_readings WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL;

-- name: ListOdometerReadings :many
SELECT * FROM odometer_readings
WHERE vehicle_id = $1 AND account_id = $2 AND deleted_at IS NULL
ORDER BY recorded_on DESC, created_at DESC;

-- name: SoftDeleteOdometerReading :one
UPDATE odometer_readings SET deleted_at = now()
WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL
RETURNING *;

-- Removes the reading a service record contributed, used when that record is
-- deleted or moved back to draft.
--
-- name: SoftDeleteReadingsForServiceRecord :exec
UPDATE odometer_readings SET deleted_at = now()
WHERE service_record_id = $1 AND deleted_at IS NULL;
