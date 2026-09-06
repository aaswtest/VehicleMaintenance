-- state / confirmed_at / total_cost_cents are absent by design: state moves only
-- through the confirm and unconfirm queries, and the total is derived (§09).
--
-- name: UpsertServiceRecord :one
INSERT INTO service_records (
    id, account_id, vehicle_id, performed_on, odometer_meters, performed_by,
    vendor, labor_cost_cents, currency, notes
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
ON CONFLICT (id) DO UPDATE SET
    performed_on     = EXCLUDED.performed_on,
    odometer_meters  = EXCLUDED.odometer_meters,
    performed_by     = EXCLUDED.performed_by,
    vendor           = EXCLUDED.vendor,
    labor_cost_cents = EXCLUDED.labor_cost_cents,
    currency         = EXCLUDED.currency,
    notes            = EXCLUDED.notes,
    deleted_at       = NULL
WHERE service_records.account_id = EXCLUDED.account_id
RETURNING *;

-- name: UpdateServiceRecord :one
UPDATE service_records SET
    performed_on     = COALESCE(sqlc.narg('performed_on'), performed_on),
    odometer_meters  = CASE WHEN sqlc.arg('clear_odometer')::boolean THEN NULL ELSE COALESCE(sqlc.narg('odometer_meters'), odometer_meters) END,
    performed_by     = COALESCE(sqlc.narg('performed_by'), performed_by),
    vendor           = COALESCE(sqlc.narg('vendor'), vendor),
    labor_cost_cents = COALESCE(sqlc.narg('labor_cost_cents'), labor_cost_cents),
    currency         = COALESCE(sqlc.narg('currency'), currency),
    notes            = COALESCE(sqlc.narg('notes'), notes)
WHERE id = sqlc.arg('id') AND account_id = sqlc.arg('account_id') AND deleted_at IS NULL
RETURNING *;

-- name: GetServiceRecord :one
SELECT * FROM service_records WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL;

-- name: ListServiceRecords :many
SELECT * FROM service_records
WHERE vehicle_id = $1 AND account_id = $2 AND deleted_at IS NULL
ORDER BY performed_on DESC, created_at DESC;

-- name: SoftDeleteServiceRecord :one
UPDATE service_records SET deleted_at = now()
WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: ConfirmServiceRecord :one
UPDATE service_records SET state = 'confirmed', confirmed_at = now()
WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: UnconfirmServiceRecord :one
UPDATE service_records SET state = 'draft', confirmed_at = NULL
WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: RecomputeServiceRecordTotal :one
UPDATE service_records sr
SET total_cost_cents = sr.labor_cost_cents + (
        COALESCE((
            SELECT SUM(pl.unit_cost_cents * pl.quantity_milli)
            FROM part_lines pl
            WHERE pl.service_record_id = sr.id AND pl.deleted_at IS NULL
        ), 0) / 1000
    )::bigint
WHERE sr.id = $1
RETURNING *;

-- --- record <-> maintenance item links ---

-- name: ReplaceServiceRecordItems :exec
DELETE FROM service_record_items WHERE service_record_id = $1;

-- name: AddServiceRecordItem :exec
INSERT INTO service_record_items (service_record_id, maint_item_id, account_id)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: ListServiceRecordItemIDs :many
SELECT maint_item_id FROM service_record_items WHERE service_record_id = $1;

-- name: ListServiceRecordItemsForRecords :many
SELECT service_record_id, maint_item_id
FROM service_record_items
WHERE service_record_id = ANY(sqlc.arg('record_ids')::uuid[]);

-- --- part lines ---

-- name: UpsertPartLine :one
INSERT INTO part_lines (
    id, account_id, service_record_id, description, part_number,
    quantity_milli, unit_cost_cents, currency, position
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
ON CONFLICT (id) DO UPDATE SET
    description     = EXCLUDED.description,
    part_number     = EXCLUDED.part_number,
    quantity_milli  = EXCLUDED.quantity_milli,
    unit_cost_cents = EXCLUDED.unit_cost_cents,
    currency        = EXCLUDED.currency,
    position        = EXCLUDED.position,
    deleted_at      = NULL
WHERE part_lines.account_id = EXCLUDED.account_id
RETURNING *;

-- name: ListPartLines :many
SELECT * FROM part_lines
WHERE service_record_id = $1 AND deleted_at IS NULL
ORDER BY position, created_at;

-- name: ListPartLinesForRecords :many
SELECT * FROM part_lines
WHERE service_record_id = ANY(sqlc.arg('record_ids')::uuid[]) AND deleted_at IS NULL
ORDER BY service_record_id, position, created_at;

-- Tombstones every part line on a record that is not in the incoming set, so a
-- PATCH that omits a line deletes it in a sync-visible way.
--
-- name: SoftDeletePartLinesNotIn :exec
UPDATE part_lines SET deleted_at = now()
WHERE service_record_id = sqlc.arg('service_record_id')
  AND deleted_at IS NULL
  AND NOT (id = ANY(sqlc.arg('keep_ids')::uuid[]));
