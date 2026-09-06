-- Idempotent create: the client generates the id, so a retried request (or a
-- sync push of a row the server already has) converges instead of duplicating.
-- The WHERE clause on the conflict branch means a row belonging to a different
-- account is never overwritten — the statement simply returns nothing.
-- odometer_meters is absent by design: it is derived (§09).
--
-- name: UpsertVehicle :one
INSERT INTO vehicles (
    id, account_id, nickname, vin, platform_key, make, model, model_year, trim,
    engine, body_style, plate, tire_size, purchase_date, purchase_price_cents,
    currency, duty_cycle, status, notes
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19
)
ON CONFLICT (id) DO UPDATE SET
    nickname             = EXCLUDED.nickname,
    vin                  = EXCLUDED.vin,
    platform_key         = EXCLUDED.platform_key,
    make                 = EXCLUDED.make,
    model                = EXCLUDED.model,
    model_year           = EXCLUDED.model_year,
    trim                 = EXCLUDED.trim,
    engine               = EXCLUDED.engine,
    body_style           = EXCLUDED.body_style,
    plate                = EXCLUDED.plate,
    tire_size            = EXCLUDED.tire_size,
    purchase_date        = EXCLUDED.purchase_date,
    purchase_price_cents = EXCLUDED.purchase_price_cents,
    currency             = EXCLUDED.currency,
    duty_cycle           = EXCLUDED.duty_cycle,
    status               = EXCLUDED.status,
    notes                = EXCLUDED.notes,
    deleted_at           = NULL
WHERE vehicles.account_id = EXCLUDED.account_id
RETURNING *;

-- name: UpdateVehicle :one
UPDATE vehicles SET
    nickname             = COALESCE(sqlc.narg('nickname'), nickname),
    vin                  = CASE WHEN sqlc.arg('clear_vin')::boolean THEN NULL ELSE COALESCE(sqlc.narg('vin'), vin) END,
    platform_key         = COALESCE(sqlc.narg('platform_key'), platform_key),
    make                 = COALESCE(sqlc.narg('make'), make),
    model                = COALESCE(sqlc.narg('model'), model),
    model_year           = COALESCE(sqlc.narg('model_year'), model_year),
    trim                 = COALESCE(sqlc.narg('trim'), trim),
    engine               = COALESCE(sqlc.narg('engine'), engine),
    body_style           = COALESCE(sqlc.narg('body_style'), body_style),
    plate                = COALESCE(sqlc.narg('plate'), plate),
    tire_size            = COALESCE(sqlc.narg('tire_size'), tire_size),
    purchase_date        = COALESCE(sqlc.narg('purchase_date'), purchase_date),
    purchase_price_cents = COALESCE(sqlc.narg('purchase_price_cents'), purchase_price_cents),
    currency             = COALESCE(sqlc.narg('currency'), currency),
    duty_cycle           = COALESCE(sqlc.narg('duty_cycle'), duty_cycle),
    status               = COALESCE(sqlc.narg('status'), status),
    notes                = COALESCE(sqlc.narg('notes'), notes)
WHERE id = sqlc.arg('id') AND account_id = sqlc.arg('account_id') AND deleted_at IS NULL
RETURNING *;

-- name: GetVehicle :one
SELECT * FROM vehicles WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL;

-- name: ListVehicles :many
SELECT * FROM vehicles
WHERE account_id = $1 AND deleted_at IS NULL
ORDER BY nickname, created_at;

-- name: SoftDeleteVehicle :one
UPDATE vehicles SET deleted_at = now()
WHERE id = $1 AND account_id = $2 AND deleted_at IS NULL
RETURNING *;

-- name: CountVehicles :one
SELECT count(*) FROM vehicles WHERE account_id = $1 AND deleted_at IS NULL;

-- name: SetVehiclePhoto :one
UPDATE vehicles SET photo_attachment_id = sqlc.narg('photo_attachment_id')
WHERE id = sqlc.arg('id') AND account_id = sqlc.arg('account_id') AND deleted_at IS NULL
RETURNING *;

-- name: SetVehicleVinDecoded :exec
UPDATE vehicles SET vin_decoded = $3 WHERE id = $1 AND account_id = $2;

-- Recomputes the derived current odometer.
--
-- The highest surviving reading wins, not the most recently dated one. An
-- odometer only counts up, and this app's core workflow is backfilling history
-- out of order — entering a 2019 service after today's mileage must not drag the
-- current reading backwards. A genuine correction is made by editing or deleting
-- the offending reading, which re-runs this same recompute.
--
-- name: RecomputeVehicleOdometer :one
UPDATE vehicles v
SET odometer_meters = COALESCE((
        SELECT max(o.odometer_meters)
        FROM odometer_readings o
        WHERE o.vehicle_id = v.id AND o.deleted_at IS NULL
    ), 0)
WHERE v.id = $1
RETURNING *;
