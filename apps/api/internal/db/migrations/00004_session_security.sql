-- +goose Up
-- Preserve the throttle key across refresh token rotation.
ALTER TABLE refresh_tokens ADD COLUMN session_id uuid NOT NULL DEFAULT gen_random_uuid();

-- Only a Checkout Session created by this application can grant access.
CREATE TABLE checkout_sessions (
    id text PRIMARY KEY,
    account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    price_id text NOT NULL,
    fulfilled_at timestamptz
);

-- +goose Down
DROP TABLE checkout_sessions;
ALTER TABLE refresh_tokens DROP COLUMN session_id;
