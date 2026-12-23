-- name: CreateAccount :one
INSERT INTO accounts (email, password_hash, apple_subject, display_name, distance_unit, currency, locale)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetAccountByID :one
SELECT * FROM accounts WHERE id = $1;

-- name: GetAccountByEmail :one
SELECT * FROM accounts WHERE email = $1;

-- name: GetAccountByAppleSubject :one
SELECT * FROM accounts WHERE apple_subject = $1;

-- name: UpdateAccountProfile :one
UPDATE accounts
SET display_name   = COALESCE(sqlc.narg('display_name'), display_name),
    distance_unit  = COALESCE(sqlc.narg('distance_unit'), distance_unit),
    currency       = COALESCE(sqlc.narg('currency'), currency),
    locale         = COALESCE(sqlc.narg('locale'), locale)
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: SetAccountPasswordHash :exec
UPDATE accounts SET password_hash = $2 WHERE id = $1;

-- name: LinkAppleSubject :one
UPDATE accounts SET apple_subject = $2 WHERE id = $1 AND apple_subject IS NULL RETURNING *;

-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (account_id, token_hash, expires_at, user_agent, session_id)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetRefreshTokenByHash :one
SELECT * FROM refresh_tokens WHERE token_hash = $1;

-- Serialize refresh, replay revocation and logout by account. Read the token
-- in a separate statement after acquiring this lock for a fresh snapshot.
-- name: LockRefreshAccount :one
SELECT * FROM accounts WHERE id = (
    SELECT account_id FROM refresh_tokens WHERE token_hash = $1
) FOR UPDATE;

-- name: LockAccountSessions :one
SELECT id FROM accounts WHERE id = $1 FOR UPDATE;

-- name: RotateRefreshToken :execrows
UPDATE refresh_tokens SET rotated_to = $2, revoked_at = now()
WHERE id = $1 AND revoked_at IS NULL AND rotated_to IS NULL;

-- name: RevokeRefreshSession :exec
UPDATE refresh_tokens SET revoked_at = now()
WHERE session_id = $1 AND account_id = $2 AND revoked_at IS NULL;

-- name: RevokeRefreshTokensForAccount :exec
UPDATE refresh_tokens SET revoked_at = now() WHERE account_id = $1 AND revoked_at IS NULL;

-- name: DeleteExpiredRefreshTokens :exec
DELETE FROM refresh_tokens WHERE expires_at < now() - interval '30 days';

-- name: EnsureEntitlement :one
INSERT INTO entitlements (account_id)
VALUES ($1)
ON CONFLICT (account_id) DO UPDATE SET account_id = EXCLUDED.account_id
RETURNING *;

-- name: GetEntitlement :one
SELECT * FROM entitlements WHERE account_id = $1;

-- name: UpsertEntitlement :one
INSERT INTO entitlements (account_id, tier, source, external_ref, unlocked_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (account_id) DO UPDATE
SET tier         = EXCLUDED.tier,
    source       = EXCLUDED.source,
    external_ref = EXCLUDED.external_ref,
    unlocked_at  = EXCLUDED.unlocked_at
RETURNING *;

-- Operator listing for `garage admin list`. The casts are explicit so sqlc emits
-- plain non-pointer types rather than nullable ones for the COALESCE results.
--
-- name: ListAccountsWithEntitlement :many
SELECT
    a.id,
    a.email,
    a.display_name,
    a.created_at,
    COALESCE(e.tier, 'free')::text   AS tier,
    COALESCE(e.source, 'none')::text AS source,
    (SELECT count(*) FROM vehicles v
      WHERE v.account_id = a.id AND v.deleted_at IS NULL)::bigint AS vehicle_count
FROM accounts a
LEFT JOIN entitlements e ON e.account_id = a.id
ORDER BY a.created_at;

-- Existence check for the auth middleware.
--
-- Returns a single boolean rather than the account row: this runs on every
-- authenticated request and nothing in the middleware needs the columns.
--
-- name: AccountExists :one
SELECT EXISTS(SELECT 1 FROM accounts WHERE id = $1);

-- name: RecordCheckout :exec
INSERT INTO checkout_sessions (id, account_id, price_id)
VALUES ($1, $2, $3)
ON CONFLICT (id) DO NOTHING;

-- name: FulfillCheckout :execrows
-- Mark paid and grant in one statement. Concurrent retries cannot re-grant
-- a previously processed payment, even after an operator revokes access.
WITH paid AS (
    UPDATE checkout_sessions SET fulfilled_at = now()
    WHERE checkout_sessions.id = $1 AND checkout_sessions.account_id = $2 AND price_id = $3 AND fulfilled_at IS NULL
    RETURNING account_id, id
)
INSERT INTO entitlements (account_id, tier, source, external_ref, unlocked_at)
SELECT account_id, 'lifetime', 'stripe', id, now() FROM paid
ON CONFLICT (account_id) DO UPDATE SET
    tier = EXCLUDED.tier, source = EXCLUDED.source,
    external_ref = EXCLUDED.external_ref, unlocked_at = EXCLUDED.unlocked_at;
