-- name: ListServiceDefs :many
SELECT * FROM service_defs ORDER BY sort_order, name;

-- name: GetServiceDef :one
SELECT * FROM service_defs WHERE id = $1;

-- name: GetServiceDefByKey :one
SELECT * FROM service_defs WHERE key = $1;
