-- last_done_on / last_done_meters are absent by design: both are derived from
-- confirmed service records (§09).
--
-- name: UpsertMaintItem :one
INSERT INTO maint_items (
    id, account_id, vehicle_id, service_def_id, name, interval_months,
    interval_meters, severe_only, source, notes
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (id) DO UPDATE SET
    service_def_id  = EXCLUDED.service_def_id,
    name            = EXCLUDED.name,
    interval_months = EXCLUDED.interval_months,
    interval_meters = EXCLUDED.interval_meters,
    severe_only     = EXCLUDED.severe_only,
    source          = EXCLUDED.source,
    notes           = EXCLUDED.notes,
    deleted_at      = NULL
WHERE maint_items.account_id = EXCLUDED.account_id
RETURNING *;

-- name: UpdateMaintItem :one
UPDATE maint_items SET
    name            = COALESCE(sqlc.narg('name'), name),
    interval_months = CASE WHEN sqlc.arg('clear_interval_months')::boolean THEN NULL ELSE COALESCE(sqlc.narg('interval_months'), interval_months) END,
    interval_meters = CASE WHEN sqlc.arg('clear_interval_meters')::boolean THEN NULL ELSE COALESCE(sqlc.narg('interval_meters'), interval_meters) END,
    severe_only     = COALESCE(sqlc.narg('severe_only'), severe_only),
    -- An edit to a pack-sourced interval becomes an override so the pack
    -- baseline can still be recovered in Phase 2.
    source          = COALESCE(sqlc.narg('source'), source),
    notes           = COALESCE(sqlc.narg('notes'), notes)
WHERE id = sqlc.arg('id') AND account_id = sqlc.arg('account_id') AND deleted_at IS NULL
RETURNING *;

-- name: GetMaintItem :one
SELECT * FROM maint_items WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL;

-- name: ListMaintItems :many
SELECT * FROM maint_items
WHERE vehicle_id = $1 AND account_id = $2 AND deleted_at IS NULL
ORDER BY created_at;

-- name: ListMaintItemsForVehicles :many
SELECT * FROM maint_items
WHERE vehicle_id = ANY(sqlc.arg('vehicle_ids')::uuid[]) AND account_id = sqlc.arg('account_id') AND deleted_at IS NULL
ORDER BY vehicle_id, created_at;

-- name: SoftDeleteMaintItem :one
UPDATE maint_items SET deleted_at = now()
WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL
RETURNING *;

-- Recomputes the derived "last done" pair from the newest confirmed record that
-- satisfies each item. Scalar subqueries rather than a join, so that an item
-- whose last record was deleted is correctly reset to NULL.
--
-- name: RecomputeMaintItemsLastDone :exec
UPDATE maint_items m SET
    last_done_on = (
        SELECT sr.performed_on
        FROM service_records sr
        JOIN service_record_items sri ON sri.service_record_id = sr.id
        WHERE sri.maint_item_id = m.id AND sr.state = 'confirmed' AND sr.deleted_at IS NULL
        ORDER BY sr.performed_on DESC, sr.created_at DESC
        LIMIT 1
    ),
    last_done_meters = (
        SELECT sr.odometer_meters
        FROM service_records sr
        JOIN service_record_items sri ON sri.service_record_id = sr.id
        WHERE sri.maint_item_id = m.id AND sr.state = 'confirmed' AND sr.deleted_at IS NULL
        ORDER BY sr.performed_on DESC, sr.created_at DESC
        LIMIT 1
    )
WHERE m.id = ANY(sqlc.arg('ids')::uuid[]);
